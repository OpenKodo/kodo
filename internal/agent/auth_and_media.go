package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/OpenKodo/kodo/internal/config"
	"github.com/OpenKodo/kodo/internal/gateway"
	"github.com/OpenKodo/kodo/internal/worktree"
)

// OpenKodoAuthStatus snapshots the 30-day browser login session & live device-flow handshake state.
type OpenKodoAuthStatus struct {
	SignedIn      bool
	Email         string
	Plan          string
	DaysRemaining int
	ExpiredNotice bool
	Pending       bool
	UserCode      string
	VerifyURI     string
	Error         string
}

func (e *Engine) AuthStatus() OpenKodoAuthStatus {
	e.mu.RLock()
	defer e.mu.RUnlock()
	plan := e.Config.AuthPlan
	if plan == "" {
		plan = e.Quota.Plan
	}
	return OpenKodoAuthStatus{
		SignedIn:      e.Config.IsOpenKodoSignedIn(),
		Email:         e.Config.AuthEmail,
		Plan:          plan,
		DaysRemaining: e.Config.AuthDaysRemaining(),
		ExpiredNotice: e.Config.AuthExpiredNotice,
		Pending:       e.authPending,
		UserCode:      e.authUserCode,
		VerifyURI:     e.authVerifyURI,
		Error:         e.authError,
	}
}

// StartOpenKodoBrowserLogin initiates the 1-click app -> browser (/activate?code=...) -> 30-day token handshake.
func (e *Engine) StartOpenKodoBrowserLogin(openBrowser func(uri string)) {
	e.CancelOpenKodoBrowserLogin()

	e.mu.Lock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	e.authCancel = cancel
	e.authPending = true
	e.authUserCode = ""
	e.authVerifyURI = ""
	e.authError = ""
	baseURL := e.Config.BaseURL
	if p, ok := e.Config.ProviderByID("openkodo"); ok && p.BaseURL != "" {
		baseURL = p.BaseURL
	}
	webOrigin := gateway.WebOriginFromBaseURL(baseURL)
	e.mu.Unlock()
	e.notify()

	go func() {
		dev, err := gateway.StartDesktopDeviceFlow(ctx, webOrigin)
		if err != nil {
			e.mu.Lock()
			if ctx.Err() == nil {
				e.authPending = false
				e.authError = err.Error()
			}
			e.mu.Unlock()
			e.notify()
			return
		}

		e.mu.Lock()
		e.authUserCode = dev.UserCode
		e.authVerifyURI = dev.VerificationURI
		e.mu.Unlock()
		e.notify()

		if openBrowser != nil && dev.VerificationURI != "" {
			openBrowser(dev.VerificationURI)
		}

		pollDur := time.Duration(max(1, dev.Interval)) * time.Second
		if strings.Contains(webOrigin, "127.0.0.1") || strings.Contains(webOrigin, "localhost") {
			pollDur = 60 * time.Millisecond
		}
		ticker := time.NewTicker(pollDur)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			payload, pending, expired, perr := gateway.PollDesktopToken(ctx, webOrigin, dev.DeviceCode)
			if pending {
				continue
			}
			if expired {
				e.mu.Lock()
				e.authPending = false
				e.authError = "Sign-in code expired. Click Sign in with OpenKodo to try again."
				e.mu.Unlock()
				e.notify()
				return
			}
			if perr != nil {
				if ctx.Err() != nil {
					return
				}
				e.mu.Lock()
				e.authPending = false
				e.authError = perr.Error()
				e.mu.Unlock()
				e.notify()
				return
			}
			if payload != nil {
				e.applyDesktopSignInPayload(payload)
				return
			}
		}
	}()
}

func (e *Engine) CancelOpenKodoBrowserLogin() {
	e.mu.Lock()
	if e.authCancel != nil {
		e.authCancel()
		e.authCancel = nil
	}
	e.authPending = false
	e.authUserCode = ""
	e.authVerifyURI = ""
	e.mu.Unlock()
	e.notify()
}

// CompleteOpenKodoDeepLink handles openkodo://connect?code=... callbacks directly from the browser.
func (e *Engine) CompleteOpenKodoDeepLink(rawURL string) bool {
	code, ok := gateway.ParseConnectDeepLink(rawURL)
	if !ok {
		return false
	}
	e.mu.RLock()
	baseURL := e.Config.BaseURL
	if p, pok := e.Config.ProviderByID("openkodo"); pok && p.BaseURL != "" {
		baseURL = p.BaseURL
	}
	webOrigin := gateway.WebOriginFromBaseURL(baseURL)
	e.mu.RUnlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		payload, err := gateway.ExchangeDesktopHandoff(ctx, webOrigin, code)
		if err != nil {
			e.mu.Lock()
			e.authPending = false
			e.authError = "Deep-link sign-in failed: " + err.Error()
			e.mu.Unlock()
			e.notify()
			return
		}
		e.applyDesktopSignInPayload(payload)
	}()
	return true
}

func (e *Engine) applyDesktopSignInPayload(payload *gateway.DesktopSignInPayload) {
	if payload == nil {
		return
	}
	e.mu.Lock()
	if e.authCancel != nil {
		e.authCancel()
		e.authCancel = nil
	}
	e.authPending = false
	e.authUserCode = ""
	e.authVerifyURI = ""
	e.authError = ""
	e.Config.ApplyDesktopSignIn(payload.APIKey, payload.BaseURL, payload.User.Email, payload.Plan)
	_ = e.Config.Save()
	e.Gateway = gateway.NewClient(e.Config.BaseURL, e.Config.UsageURL, e.Config.APIKey)
	if payload.Plan != "" {
		e.Quota.Plan = payload.Plan
	}
	e.Quota.Connected = true
	e.mu.Unlock()

	e.RefreshQuota()
	e.notify()
}

func (e *Engine) SignOutOpenKodo() {
	e.CancelOpenKodoBrowserLogin()
	e.mu.Lock()
	e.Config.SignOutOpenKodo()
	_ = e.Config.Save()
	e.Gateway = gateway.NewClient(e.Config.BaseURL, e.Config.UsageURL, "")
	e.Quota.Connected = false
	e.mu.Unlock()
	e.notify()
}

// ---------------------------------------------------------------------------
// First-Class OpenKodo Image & Video Generation (IDE Tools + Media Studio)
// ---------------------------------------------------------------------------

func (e *Engine) resolveMediaEndpointLocked(kind, requestedModel string) (baseURL, apiKey, modelID, modelName string, err error) {
	e.Config.EnsureProviders()
	req := strings.TrimSpace(requestedModel)
	if strings.Contains(req, ":") {
		parts := strings.SplitN(req, ":", 2)
		if p, ok := e.Config.ProviderByID(parts[0]); ok {
			for _, m := range p.Models {
				if m.ID == parts[1] {
					return p.BaseURL, firstNonEmptyStr(p.APIKey, e.Config.APIKey), m.ID, m.Name, nil
				}
			}
			return p.BaseURL, firstNonEmptyStr(p.APIKey, e.Config.APIKey), parts[1], parts[1], nil
		}
	}

	candidates := e.Config.ActiveModelsByKind(kind)
	if req != "" {
		for _, c := range candidates {
			if strings.EqualFold(c.Model.ID, req) || strings.EqualFold(c.Model.Name, req) {
				return c.Provider.BaseURL, firstNonEmptyStr(c.Provider.APIKey, e.Config.APIKey), c.Model.ID, c.Model.Name, nil
			}
		}
		// Allow explicit model ID on OpenKodo gateway even before catalog sync finishes
		if p, ok := e.Config.ProviderByID("openkodo"); ok {
			return p.BaseURL, firstNonEmptyStr(p.APIKey, e.Config.APIKey), req, req, nil
		}
	}
	if len(candidates) > 0 {
		c := candidates[0]
		return c.Provider.BaseURL, firstNonEmptyStr(c.Provider.APIKey, e.Config.APIKey), c.Model.ID, c.Model.Name, nil
	}
	return "", "", "", "", fmt.Errorf("no %s model available in synced /models catalog (sync OpenKodo models or specify model ID)", kind)
}

func sanitizeRelativeMediaPath(ws, relOut, defaultExt string) (absOut, cleanRel string, err error) {
	rel := strings.TrimSpace(relOut)
	if rel == "" {
		prefix := "image"
		if defaultExt == ".mp4" {
			prefix = "video"
		}
		rel = filepath.Join("assets", "generated", fmt.Sprintf("%s-%d%s", prefix, time.Now().Unix()%100000, defaultExt))
	}
	if filepath.Ext(rel) == "" {
		rel += defaultExt
	}
	cleanRel = filepath.Clean(rel)
	if filepath.IsAbs(cleanRel) || strings.HasPrefix(cleanRel, "..") {
		return "", "", fmt.Errorf("output_path %q must be relative inside workspace", relOut)
	}
	return filepath.Join(ws, cleanRel), filepath.ToSlash(cleanRel), nil
}

// ExecuteGenerateImageTool handles the built-in `generate_image` agent tool.
func (e *Engine) ExecuteGenerateImageTool(ctx context.Context, ws, rawArgs string) (string, string, error) {
	var args struct {
		Prompt     string `json:"prompt"`
		OutputPath string `json:"output_path"`
		Model      string `json:"model"`
		Size       string `json:"size"`
	}
	if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
		return "", "", err
	}
	if strings.TrimSpace(args.Prompt) == "" {
		return "", "", fmt.Errorf("prompt is required")
	}
	e.mu.RLock()
	baseURL, apiKey, modelID, modelName, err := e.resolveMediaEndpointLocked("image", args.Model)
	gw := e.Gateway
	e.mu.RUnlock()
	if err != nil {
		return "", "", err
	}

	absOut, cleanRel, err := sanitizeRelativeMediaPath(ws, args.OutputPath, ".png")
	if err != nil {
		return "", "", err
	}
	_, err = gw.GenerateImage(ctx, baseURL, apiKey, gateway.ImageGenRequest{
		Model:      modelID,
		Prompt:     args.Prompt,
		Size:       args.Size,
		OutputPath: absOut,
	})
	if err != nil {
		return "", "", err
	}
	msg := fmt.Sprintf("Generated image saved to `%s` using %s (`%s`). You can embed it in UI code or preview it with Markdown `![%s](%s)`.",
		cleanRel, modelName, modelID, truncateOneLineCtx(args.Prompt, 36), cleanRel)
	return msg, cleanRel, nil
}

// ExecuteGenerateVideoTool handles the built-in `generate_video` agent tool.
func (e *Engine) ExecuteGenerateVideoTool(ctx context.Context, ws, rawArgs string, onProgress func(string)) (string, string, error) {
	var args struct {
		Prompt     string `json:"prompt"`
		OutputPath string `json:"output_path"`
		Model      string `json:"model"`
		Seconds    int    `json:"seconds"`
		Resolution string `json:"resolution"`
	}
	if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
		return "", "", err
	}
	if strings.TrimSpace(args.Prompt) == "" {
		return "", "", fmt.Errorf("prompt is required")
	}
	e.mu.RLock()
	baseURL, apiKey, modelID, modelName, err := e.resolveMediaEndpointLocked("video", args.Model)
	gw := e.Gateway
	e.mu.RUnlock()
	if err != nil {
		return "", "", err
	}

	absOut, cleanRel, err := sanitizeRelativeMediaPath(ws, args.OutputPath, ".mp4")
	if err != nil {
		return "", "", err
	}
	_, err = gw.GenerateVideo(ctx, baseURL, apiKey, gateway.VideoGenRequest{
		Model:      modelID,
		Prompt:     args.Prompt,
		Seconds:    args.Seconds,
		Resolution: args.Resolution,
		OutputPath: absOut,
	}, onProgress)
	if err != nil {
		return "", "", err
	}
	msg := fmt.Sprintf("Generated MP4 video saved to `%s` using %s (`%s`). You can wire it into `<video src=%q>` or preview it inline with Markdown `![%s](%s)`.",
		cleanRel, modelName, modelID, cleanRel, truncateOneLineCtx(args.Prompt, 36), cleanRel)
	return msg, cleanRel, nil
}

// runMediaTurn executes a direct Composer prompt when the user selects an Image or Video model directly!
func (e *Engine) runMediaTurn(ctx context.Context, t *Thread, turn *Turn, spec config.ModelSpec, opts gateway.ChatOptions, gw *gateway.Client) {
	start := time.Now()
	kind := spec.EffectiveKind()
	ext := ".png"
	if kind == "video" {
		ext = ".mp4"
	}
	absOut, cleanRel, err := sanitizeRelativeMediaPath(t.Workspace, "", ext)
	if err == nil {
		e.mu.Lock()
		if kind == "video" {
			t.LivePhase = e.msg(fmt.Sprintf("Rendering video via %s…", spec.Name), fmt.Sprintf("%s ile video işleniyor…", spec.Name))
		} else {
			t.LivePhase = e.msg(fmt.Sprintf("Generating image via %s…", spec.Name), fmt.Sprintf("%s ile görsel üretiliyor…", spec.Name))
		}
		e.mu.Unlock()
		e.notify()

		if kind == "video" {
			_, err = gw.GenerateVideo(ctx, opts.BaseURL, opts.APIKey, gateway.VideoGenRequest{
				Model:      spec.ID,
				Prompt:     turn.UserPrompt,
				Seconds:    5,
				Resolution: "720p",
				OutputPath: absOut,
			}, func(st string) {
				e.mu.Lock()
				t.LivePhase = e.msg(fmt.Sprintf("Video render (%s) · %s…", st, spec.Name), fmt.Sprintf("Video işleme (%s) · %s…", st, spec.Name))
				e.mu.Unlock()
				e.notify()
			})
		} else {
			_, err = gw.GenerateImage(ctx, opts.BaseURL, opts.APIKey, gateway.ImageGenRequest{
				Model:      spec.ID,
				Prompt:     turn.UserPrompt,
				Size:       "1024x1024",
				OutputPath: absOut,
			})
		}
	}

	files, adds, dels := worktree.DiffSummary(t.Workspace)
	e.mu.Lock()
	turn.Latency = time.Since(start)
	t.ChangedFiles = files
	t.AddLines = adds
	t.DelLines = dels
	if err != nil {
		if ctx.Err() == nil {
			turn.Error = err.Error()
		}
	} else {
		alt := strings.ReplaceAll(truncateOneLineCtx(turn.UserPrompt, 48), "]", "")
		md := fmt.Sprintf("Generated **%s** asset in workspace at `%s`:\n\n![%s](%s)", spec.Name, cleanRel, alt, cleanRel)
		turn.AssistantText = md
		turn.Segments = []TurnSegment{
			{
				Kind: "tools",
				Traces: []TraceItem{{
					Verb:      "generate_" + kind,
					Target:    cleanRel,
					Meta:      fmt.Sprintf("%dms", turn.Latency.Milliseconds()),
					Output:    "Saved to " + cleanRel,
					Timestamp: time.Now(),
				}},
			},
			{Kind: "text", Text: md},
		}
		turn.ChangedFiles = files
		t.Messages = append(t.Messages, gateway.Message{
			Role:    "assistant",
			Content: md,
		})
	}
	t.Status = StatusIdle
	t.LivePhase = ""
	t.cancel = nil
	e.persistLocked()
	e.mu.Unlock()
	e.notify()
}
