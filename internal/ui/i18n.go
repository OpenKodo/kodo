package kodoui

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"
)

// formatShortcutForOS formats a primary-modifier shortcut using native OS conventions:
// macOS uses "⌘" / "⌘⌥" while Windows and Linux use "Ctrl+" / "Ctrl+Alt+".
func formatShortcutForOS(goos string, withAlt bool, key string) string {
	if goos == "darwin" {
		if withAlt {
			return "⌘⌥" + key
		}
		return "⌘" + key
	}
	if withAlt {
		return "Ctrl+Alt+" + key
	}
	return "Ctrl+" + key
}

func kbdMod(key string) string {
	return formatShortcutForOS(runtime.GOOS, false, key)
}

func kbdModAlt(key string) string {
	return formatShortcutForOS(runtime.GOOS, true, key)
}

func kbdModEnterForOS(goos string) string {
	if goos == "darwin" {
		return "⌘ + Enter"
	}
	return "Ctrl + Enter"
}

func kbdModEnter() string {
	return kbdModEnterForOS(runtime.GOOS)
}

// titleBarLeftInsetFor computes safe left padding in a hidden-titlebar top strip
// so macOS traffic lights (or platform-reported left controls) never collide with UI actions.
func titleBarLeftInsetFor(tb ui.TitleBar, goos string, base, darwinMin float32) float32 {
	if tb.Left > 0 {
		if pad := tb.Left + 8; pad > base {
			return pad
		}
		return base
	}
	if goos == "darwin" && darwinMin > base {
		return darwinMin
	}
	return base
}

func titleBarLeftInset(c *ui.Context, base, darwinMin float32) float32 {
	return titleBarLeftInsetFor(c.TitleBar(), runtime.GOOS, base, darwinMin)
}

// titleBarRightInsetFor computes safe right padding in a hidden-titlebar top strip
// so Windows/Linux minimize/maximize/close window controls never overlap top-right actions.
func titleBarRightInsetFor(tb ui.TitleBar, base float32) float32 {
	if tb.Right > 0 {
		if pad := tb.Right + 10; pad > base {
			return pad
		}
	}
	return base
}

func titleBarRightInset(c *ui.Context, base float32) float32 {
	return titleBarRightInsetFor(c.TitleBar(), base)
}

// titleBarTopSpacerFor returns the vertical clearance above the Settings left navigation rail.
func titleBarTopSpacerFor(tb ui.TitleBar, goos string) float32 {
	if tb.Left > 0 {
		if h := tb.Bottom + 8; h > 38 {
			return h
		}
		return 38
	}
	if goos == "darwin" {
		return 38
	}
	return 10
}

func titleBarTopSpacer(c *ui.Context) float32 {
	return titleBarTopSpacerFor(c.TitleBar(), runtime.GOOS)
}

func (a *App) uiLanguage() string {
	if a != nil && a.Engine != nil && a.Engine.Config != nil {
		if lang := strings.TrimSpace(a.Engine.Config.UI.Language); lang != "" {
			return lang
		}
	}
	return "en"
}

// isZH reports whether the user selected Simplified Chinese ("zh") in Settings -> General.
func (a *App) isZH() bool {
	return a.uiLanguage() == "zh"
}

// isID reports whether the user selected Bahasa Indonesia ("id") in Settings -> General.
func (a *App) isID() bool {
	return a.uiLanguage() == "id"
}

// tr returns the localized UI string for the active interface language ("en", "zh", or "id").
func (a *App) tr(en, zh string) string {
	switch a.uiLanguage() {
	case "zh":
		if zh != "" {
			return zh
		}
	case "id":
		if id, ok := indonesianUI[en]; ok && id != "" {
			return id
		}
	}
	return en
}

// tr3 selects between explicit English, Simplified Chinese, and Bahasa Indonesia strings.
func (a *App) tr3(en, zh, id string) string {
	switch a.uiLanguage() {
	case "zh":
		if zh != "" {
			return zh
		}
	case "id":
		if id != "" {
			return id
		}
	}
	return en
}

// trf formats a localized printf-style template while preserving both zh and id translations.
func (a *App) trf(enFmt, zhFmt string, args ...any) string {
	return fmt.Sprintf(a.tr(enFmt, zhFmt), args...)
}

// formatIntCommas formats an integer with standard thousands separators (e.g. 84000 -> "84,000").
func formatIntCommas(n int) string {
	if n < 0 {
		return "-" + formatIntCommas(-n)
	}
	s := itoa(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
	}
	for i := rem; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// formatContextCount renders token capacities cleanly (e.g. 1000000 -> "1M", 128000 -> "128k", 850 -> "850").
func formatContextCount(tokens int) string {
	if tokens >= 1000000 {
		m := float64(tokens) / 1000000.0
		if tokens%1000000 == 0 {
			return fmt.Sprintf("%dM", tokens/1000000)
		}
		return fmt.Sprintf("%.1fM", m)
	}
	if tokens >= 1000 {
		return fmt.Sprintf("%dk", tokens/1000)
	}
	return itoa(tokens)
}
