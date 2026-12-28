package kodoui

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/OpenKodo/kodo/internal/terminal"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// AttachWindow binds the mygo.Window so Kodo can host native embedded WebViews
// for both the Built-in Controllable Browser tab and Live Interactive Artifacts.
func (a *App) AttachWindow(win *mygo.Window) {
	a.win = win
	a.Engine.Browser = a
}

func (a *App) ensureBrowserWV() *mygo.WebView {
	if a.browserWV != nil && !a.browserWV.IsDestroyed() {
		return a.browserWV
	}
	if a.win == nil {
		return nil
	}
	url := strings.TrimSpace(a.BrowserURL)
	if url == "" {
		url = "https://openkodo.ai"
		a.BrowserURL = url
	}
	wv, err := a.win.NewWebView(mygo.WebViewOptions{URL: url})
	if err != nil {
		return nil
	}
	a.browserWV = wv
	return wv
}

func (a *App) ensureArtifactWV() *mygo.WebView {
	if a.artifactWV != nil && !a.artifactWV.IsDestroyed() {
		return a.artifactWV
	}
	if a.win == nil {
		return nil
	}
	wv, err := a.win.NewWebView(mygo.WebViewOptions{BackgroundColor: "#0a0a0a"})
	if err != nil {
		return nil
	}
	a.artifactWV = wv
	return wv
}

// OpenURL implements agent.BrowserBridge so the AI agent can drive Kodo's built-in browser live.
func (a *App) OpenURL(rawURL string) error {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return fmt.Errorf("%s", a.tl("empty URL", "boş URL"))
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		rawURL = "https://" + rawURL
	}
	a.BrowserURL = rawURL
	a.PreviewMode = "browser"
	a.OpenDock(DockPreview)
	wv := a.ensureBrowserWV()
	if wv == nil {
		return fmt.Errorf("%s", a.tl("window not attached", "pencere bağlı değil"))
	}
	err := wv.Page().LoadURL(rawURL)
	if a.Engine.OnInvalidate != nil {
		a.Engine.OnInvalidate()
	}
	return err
}

// ReadPageText implements agent.BrowserBridge to return the rendered DOM text of the open page.
func (a *App) ReadPageText(ctx context.Context) (string, error) {
	wv := a.ensureBrowserWV()
	if wv == nil {
		return "", fmt.Errorf("%s", a.tl("browser not initialized", "tarayıcı başlatılmadı"))
	}
	val, err := wv.Page().EvalContext(ctx, `JSON.stringify({title: document.title, url: location.href, text: (document.body ? document.body.innerText : '').slice(0, 6000)})`)
	if err != nil {
		return "", err
	}
	return fmt.Sprint(val), nil
}

// CaptureScreenshot implements agent.BrowserBridge using mygo.WebView.CapturePage() so the agent
// can visually inspect its own rendered UI layout and fix spacing/contrast/overlap bugs directly.
func (a *App) CaptureScreenshot(_ context.Context) (string, string, error) {
	wv := a.ensureBrowserWV()
	if wv == nil {
		return "", "", fmt.Errorf("%s", a.tl("browser not initialized", "tarayıcı başlatılmadı"))
	}
	pngBytes, err := wv.CapturePage()
	if err != nil {
		return "", "", err
	}
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".kodo", "screenshots")
	_ = os.MkdirAll(dir, 0o700)
	outPath := filepath.Join(dir, fmt.Sprintf("shot-%d.png", time.Now().UnixMilli()))
	if err := os.WriteFile(outPath, pngBytes, 0o600); err != nil {
		return "", "", err
	}
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
	return outPath, uri, nil
}

// OpenLiveArtifact opens an interactive HTML, SVG, or Mermaid artifact in Kodo's embedded WebView preview.
func (a *App) OpenLiveArtifact(lang, code string) {
	a.ArtifactLang = lang
	a.ArtifactCode = code
	a.PreviewMode = "artifact"
	a.OpenDock(DockPreview)
	wv := a.ensureArtifactWV()
	if wv == nil {
		return
	}
	html := code
	lower := strings.ToLower(strings.TrimSpace(lang))
	switch lower {
	case "mermaid":
		html = fmt.Sprintf(`<!doctype html><html><head><meta charset="utf-8"><script src="https://cdn.jsdelivr.net/npm/mermaid@11/dist/mermaid.min.js"></script><style>body{margin:0;padding:24px;background:#0a0a0a;color:#f0f0f0;font-family:system-ui,sans-serif;display:flex;justify-content:center}</style></head><body><div class="mermaid">%s</div><script>mermaid.initialize({startOnLoad:true,theme:'dark'});</script></body></html>`, code)
	case "svg":
		html = fmt.Sprintf(`<!doctype html><html><head><meta charset="utf-8"><style>body{margin:0;padding:24px;background:#0a0a0a;display:flex;justify-content:center;align-items:center;min-height:100vh}</style></head><body>%s</body></html>`, code)
	}
	wv.Page().LoadHTML(html, "https://kodo.local/")
}

func (a *App) renderMemoryModal(c *ui.Context, p Palette) {
	if a.Engine.Memory == nil {
		return
	}
	entries := a.Engine.Memory.List()
	modalShell(c, p, &a.MemoryModalOpen, 540, a.tl(fmt.Sprintf("Local Memory (%d)", len(entries)), fmt.Sprintf("Yerel Bellek (%d)", len(entries))), func() {
		ui.Text(c, "~/.kodo/MEMORY.md").Font(monoFont).FontSize(10.5).TextColor(p.Faint)
	}, func() {
		ui.Row(c).FillWidth().Gap(6).Children(func() {
			var in ui.Element
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				in = styledInput(c, p, &a.NewMemoryText, a.tl("Add durable preference or project rule…", "Kalıcı tercih veya proje kuralı ekle…"))
			})
			addNow := in.Submitted()
			if primaryBtn(c, p, a.tl("Save", "Kaydet")).Clicked() {
				addNow = true
			}
			if addNow && strings.TrimSpace(a.NewMemoryText) != "" {
				a.Engine.Memory.Add("global", a.NewMemoryText)
				a.NewMemoryText = ""
				c.Toast(a.tl("Saved to local memory", "Yerel belleğe kaydedildi"))
			}
		})

		ui.Scroll(c).FillWidth().Height(280).Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				if len(entries) == 0 {
					ui.Text(c, a.tl("No stored memories yet. Kodo also saves memories automatically via save_memory.", "Henüz kayıtlı bellek yok. Kodo ayrıca save_memory ile bellekleri otomatik kaydeder.")).
						FontSize(12).TextColor(p.MutedForeground).Padding(8)
				}
				for _, e := range entries {
					ui.Row(c).FillWidth().Padding(9, 11).Radius(8).Background(p.Canvas).Border(1, p.Border).
						Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
								ui.Text(c, e.Scope).Font(monoFont).FontSize(10).TextColor(p.Faint)
								ui.Text(c, e.Content).FontSize(12).TextColor(p.ForegroundSoft).Wrap()
							})
							if ghostBtn(c, p, a.tl("Delete", "Sil")).Clicked() {
								a.Engine.Memory.Delete(e.ID)
								c.Toast(a.tl("Deleted memory", "Bellek silindi"))
							}
						})
				}
			})
		})
	})
}

func renderColoredPTY(c *ui.Context, p Palette, raw string) {
	ansiSpans := terminal.ParseANSI(raw)
	uiSpans := make([]ui.Span, 0, len(ansiSpans))
	for _, s := range ansiSpans {
		sp := ui.Span{Text: s.Text, Font: monoFont, Size: 11}
		if s.Bold {
			sp.Weight = 600
		}
		switch s.Color {
		case 31, 91:
			sp.Color = p.Destructive
		case 32, 92:
			sp.Color = p.Success
		case 33, 93:
			sp.Color = p.Working
		case 34, 94:
			sp.Color = p.Unread
		case 35, 95:
			sp.Color = ui.Hex("#c084fc")
		case 36, 96:
			sp.Color = ui.Hex("#22d3ee")
		case 90:
			sp.Color = p.Faint
		}
		uiSpans = append(uiSpans, sp)
	}
	if len(uiSpans) == 0 {
		ui.Text(c, raw).Font(monoFont).FontSize(11).TextColor(p.ForegroundSoft).Wrap().Selectable()
		return
	}
	ui.RichText(c, uiSpans...).Font(monoFont).FontSize(11).TextColor(p.ForegroundSoft).Wrap().Selectable()
}
