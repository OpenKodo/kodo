package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DesktopDeviceResp matches POST /api/desktop/device on openkodo-server.
type DesktopDeviceResp struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	Interval        int    `json:"interval"`
	ExpiresIn       int    `json:"expires_in"`
}

// DesktopSignInPayload matches the body returned by POST /api/desktop/token and POST /api/desktop/handoff/exchange.
type DesktopSignInPayload struct {
	Status           string `json:"status"`
	APIKey           string `json:"api_key"`
	BaseURL          string `json:"base_url"`
	AnthropicBaseURL string `json:"anthropic_base_url"`
	Plan             string `json:"plan"`
	User             struct {
		Email string `json:"email"`
	} `json:"user"`
}

// WebOriginFromBaseURL derives the OpenKodo web console origin from an API BaseURL
// (e.g. "https://api.openkodo.ai/v1" -> "https://openkodo.ai", "http://127.0.0.1:8080/v1" -> "http://127.0.0.1:8080").
func WebOriginFromBaseURL(baseURL string) string {
	raw := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if raw == "" {
		return "https://openkodo.ai"
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "https://openkodo.ai"
	}
	host := strings.TrimPrefix(u.Host, "api.")
	return u.Scheme + "://" + host
}

// StartDesktopDeviceFlow initiates a browser sign-in via POST <webOrigin>/api/desktop/device.
func StartDesktopDeviceFlow(ctx context.Context, webOrigin string) (*DesktopDeviceResp, error) {
	origin := strings.TrimRight(WebOriginFromBaseURL(webOrigin), "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+"/api/desktop/device", strings.NewReader("{}"))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "kodo-desktop/0.4")

	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out DesktopDeviceResp
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	if out.DeviceCode == "" || out.VerificationURI == "" {
		return nil, errors.New("incomplete device authorization response")
	}
	if out.Interval <= 0 {
		out.Interval = 2
	}
	return &out, nil
}

// PollDesktopToken checks POST <webOrigin>/api/desktop/token once.
// Returns (payload, pending, expired, err).
func PollDesktopToken(ctx context.Context, webOrigin, deviceCode string) (*DesktopSignInPayload, bool, bool, error) {
	origin := strings.TrimRight(WebOriginFromBaseURL(webOrigin), "/")
	rawReq, _ := json.Marshal(map[string]string{"device_code": deviceCode})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+"/api/desktop/token", bytes.NewReader(rawReq))
	if err != nil {
		return nil, false, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "kodo-desktop/0.4")

	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, false, false, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))

	if resp.StatusCode == http.StatusAccepted {
		return nil, true, false, nil
	}
	if resp.StatusCode == http.StatusGone {
		return nil, false, true, nil
	}
	if resp.StatusCode >= 300 {
		var envelope struct {
			Status string `json:"status"`
			Error  struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(body, &envelope)
		if envelope.Status == "pending" {
			return nil, true, false, nil
		}
		if envelope.Status == "expired" {
			return nil, false, true, nil
		}
		msg := strings.TrimSpace(envelope.Error.Message)
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		return nil, false, false, fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
	}
	var payload DesktopSignInPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, false, false, err
	}
	if payload.Status == "pending" && payload.APIKey == "" {
		return nil, true, false, nil
	}
	if strings.TrimSpace(payload.APIKey) == "" {
		return nil, false, false, errors.New("server returned empty api_key")
	}
	return &payload, false, false, nil
}

// ExchangeDesktopHandoff redeems an openkodo://connect?code=... one-time code via POST <webOrigin>/api/desktop/handoff/exchange.
func ExchangeDesktopHandoff(ctx context.Context, webOrigin, code string) (*DesktopSignInPayload, error) {
	origin := strings.TrimRight(WebOriginFromBaseURL(webOrigin), "/")
	rawReq, _ := json.Marshal(map[string]string{"code": strings.TrimSpace(code)})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+"/api/desktop/handoff/exchange", bytes.NewReader(rawReq))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "kodo-desktop/0.4")

	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var payload DesktopSignInPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	if strings.TrimSpace(payload.APIKey) == "" {
		return nil, errors.New("handoff exchange returned empty api_key")
	}
	return &payload, nil
}

// ParseConnectDeepLink extracts the handoff code (or direct token) from openkodo://connect?code=... or kodo://connect?code=...
func ParseConnectDeepLink(rawURL string) (code string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "openkodo" && scheme != "kodo" {
		return "", false
	}
	c := strings.TrimSpace(u.Query().Get("code"))
	if c == "" {
		c = strings.TrimSpace(u.Query().Get("token"))
	}
	return c, c != ""
}

// ---------------------------------------------------------------------------
// OpenKodo Image (/v1/images/generations) & Video (/v1/videos) Studio Client
// ---------------------------------------------------------------------------

type ImageGenRequest struct {
	Model      string
	Prompt     string
	Size       string // e.g. "1024x1024", "1536x1024", "1024x1536"
	OutputPath string
}

type VideoGenRequest struct {
	Model      string
	Prompt     string
	Seconds    int    // e.g. 5 or 10
	Resolution string // e.g. "720p" or "1080p"
	Sound      bool
	OutputPath string
}

// GenerateImage calls POST <baseURL>/images/generations and writes the decoded image to reqSpec.OutputPath.
func (c *Client) GenerateImage(ctx context.Context, baseURL, apiKey string, reqSpec ImageGenRequest) (string, error) {
	base := strings.TrimRight(firstNonEmpty(baseURL, c.BaseURL), "/")
	key := strings.TrimSpace(firstNonEmpty(apiKey, c.APIKey))
	if key == "" {
		return "", errors.New("missing OpenKodo / provider API key — sign in with OpenKodo first")
	}
	if strings.TrimSpace(reqSpec.Model) == "" {
		return "", errors.New("image model ID is required")
	}
	size := strings.TrimSpace(reqSpec.Size)
	if size == "" {
		size = "1024x1024"
	}
	payload, _ := json.Marshal(map[string]any{
		"model":  reqSpec.Model,
		"prompt": reqSpec.Prompt,
		"n":      1,
		"size":   size,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/images/generations", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	httpClient := &http.Client{Timeout: 4 * time.Minute}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("image generation HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		Data []struct {
			B64JSON string `json:"b64_json"`
			URL     string `json:"url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Data) == 0 {
		return "", errors.New("image endpoint returned 0 images")
	}

	var imgBytes []byte
	if b64 := strings.TrimSpace(parsed.Data[0].B64JSON); b64 != "" {
		if idx := strings.Index(b64, ","); idx >= 0 && strings.HasPrefix(b64, "data:") {
			b64 = b64[idx+1:]
		}
		imgBytes, err = base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return "", fmt.Errorf("failed decoding image base64: %w", err)
		}
	} else if imgURL := strings.TrimSpace(parsed.Data[0].URL); imgURL != "" {
		dlURL := imgURL
		if strings.HasPrefix(dlURL, "/") {
			dlURL = WebOriginFromBaseURL(base) + dlURL
		}
		dlReq, derr := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
		if derr != nil {
			return "", derr
		}
		// Authenticate /v1/images/content/{token} downloads on the same gateway host
		if strings.Contains(dlURL, "/images/content/") || strings.HasPrefix(dlURL, WebOriginFromBaseURL(base)) || strings.HasPrefix(dlURL, base) {
			dlReq.Header.Set("Authorization", "Bearer "+key)
		}
		dlResp, derr := httpClient.Do(dlReq)
		if derr != nil {
			return "", derr
		}
		defer dlResp.Body.Close()
		if dlResp.StatusCode >= 300 {
			return "", fmt.Errorf("image download HTTP %d", dlResp.StatusCode)
		}
		imgBytes, err = io.ReadAll(io.LimitReader(dlResp.Body, 64<<20))
		if err != nil {
			return "", err
		}
	} else {
		return "", errors.New("image response contained neither b64_json nor url")
	}

	if err := os.MkdirAll(filepath.Dir(reqSpec.OutputPath), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(reqSpec.OutputPath, imgBytes, 0o644); err != nil {
		return "", err
	}
	return reqSpec.OutputPath, nil
}

// GenerateVideo calls POST <baseURL>/videos, polls GET <baseURL>/videos/{id} until completed,
// and streams GET <baseURL>/videos/{id}/content into reqSpec.OutputPath.
func (c *Client) GenerateVideo(ctx context.Context, baseURL, apiKey string, reqSpec VideoGenRequest, onProgress func(status string)) (string, error) {
	base := strings.TrimRight(firstNonEmpty(baseURL, c.BaseURL), "/")
	key := strings.TrimSpace(firstNonEmpty(apiKey, c.APIKey))
	if key == "" {
		return "", errors.New("missing OpenKodo / provider API key — sign in with OpenKodo first")
	}
	if strings.TrimSpace(reqSpec.Model) == "" {
		return "", errors.New("video model ID is required")
	}
	secs := reqSpec.Seconds
	if secs <= 0 {
		secs = 5
	}
	res := strings.TrimSpace(reqSpec.Resolution)
	if res == "" {
		res = "720p"
	}
	payload, _ := json.Marshal(map[string]any{
		"model":      reqSpec.Model,
		"prompt":     reqSpec.Prompt,
		"seconds":    secs,
		"duration":   secs,
		"resolution": res,
		"sound":      reqSpec.Sound,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/videos", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	httpClient := &http.Client{Timeout: 10 * time.Minute}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("video submit HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var submitResp struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		URL    string `json:"url"`
	}
	if err := json.Unmarshal(body, &submitResp); err != nil {
		return "", err
	}
	jobID := strings.TrimSpace(submitResp.ID)
	if jobID == "" {
		return "", errors.New("video endpoint returned no job id")
	}
	if onProgress != nil {
		onProgress(firstNonEmpty(submitResp.Status, "queued"))
	}

	// Poll GET <base>/videos/{id} until completed/succeeded (immediately proceeds if already completed)
	curStatus := strings.ToLower(strings.TrimSpace(submitResp.Status))
	pollInterval := 2 * time.Second
	if strings.Contains(base, "127.0.0.1") || strings.Contains(base, "localhost") {
		pollInterval = 60 * time.Millisecond
	}
	for curStatus != "completed" && curStatus != "succeeded" && curStatus != "success" {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(pollInterval):
		}
		stReq, serr := http.NewRequestWithContext(ctx, http.MethodGet, base+"/videos/"+url.PathEscape(jobID), nil)
		if serr != nil {
			return "", serr
		}
		stReq.Header.Set("Authorization", "Bearer "+key)
		stReq.Header.Set("Accept", "application/json")
		stResp, serr := httpClient.Do(stReq)
		if serr != nil {
			return "", serr
		}
		stBody, _ := io.ReadAll(io.LimitReader(stResp.Body, 1<<20))
		stResp.Body.Close()
		if stResp.StatusCode >= 300 {
			return "", fmt.Errorf("video status HTTP %d: %s", stResp.StatusCode, strings.TrimSpace(string(stBody)))
		}
		var stParsed struct {
			Status string `json:"status"`
			Error  any    `json:"error"`
		}
		_ = json.Unmarshal(stBody, &stParsed)
		curStatus = strings.ToLower(strings.TrimSpace(stParsed.Status))
		if onProgress != nil && curStatus != "" {
			onProgress(curStatus)
		}
		if curStatus == "failed" || curStatus == "error" || curStatus == "canceled" {
			return "", fmt.Errorf("video render %s: %v", curStatus, stParsed.Error)
		}
	}

	// Download MP4 stream from GET <base>/videos/{id}/content
	dlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/videos/"+url.PathEscape(jobID)+"/content", nil)
	if err != nil {
		return "", err
	}
	dlReq.Header.Set("Authorization", "Bearer "+key)
	dlResp, err := httpClient.Do(dlReq)
	if err != nil {
		return "", err
	}
	defer dlResp.Body.Close()
	if dlResp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(dlResp.Body, 4096))
		return "", fmt.Errorf("video content HTTP %d: %s", dlResp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	if err := os.MkdirAll(filepath.Dir(reqSpec.OutputPath), 0o755); err != nil {
		return "", err
	}
	tmpFile := reqSpec.OutputPath + ".part"
	f, err := os.Create(tmpFile)
	if err != nil {
		return "", err
	}
	_, copyErr := io.Copy(f, io.LimitReader(dlResp.Body, 256<<20))
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(tmpFile)
		return "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpFile)
		return "", closeErr
	}
	if err := os.Rename(tmpFile, reqSpec.OutputPath); err != nil {
		return "", err
	}
	return reqSpec.OutputPath, nil
}
