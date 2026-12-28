package kodoui

import (
	"fmt"
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// uiLanguage returns the active interface language code ("en", "zh" or "tr").
func (a *App) uiLanguage() string {
	if a == nil || a.Engine == nil || a.Engine.Config == nil {
		return "en"
	}
	return a.Engine.Config.UI.Language
}

// isZH reports whether the user selected Simplified Chinese ("zh") in Settings -> General.
func (a *App) isZH() bool { return a.uiLanguage() == "zh" }

// isTR reports whether the user selected Turkish ("tr") in Settings -> General.
func (a *App) isTR() bool { return a.uiLanguage() == "tr" }

// tr returns the active language's text: Turkish from turkishUI when "tr" is
// active (falling back to English for missing keys), Simplified Chinese when
// "zh" is active and a translation is provided, otherwise English.
func (a *App) tr(en, zh string) string {
	switch a.uiLanguage() {
	case "tr":
		if tr, ok := turkishUI[en]; ok && tr != "" {
			return tr
		}
		return en
	case "zh":
		if zh != "" {
			return zh
		}
		return en
	default:
		return en
	}
}

// tl returns the Turkish text when Turkish UI is active, otherwise English.
// It is used for strings added after the original en/zh catalog.
func (a *App) tl(en, tr string) string {
	if a.isTR() && tr != "" {
		return tr
	}
	return en
}

// upper returns an uppercase label using Turkish casing rules when Turkish is
// active (so "Güvenlik" becomes "GÜVENLİK", not "GÜVENLIK").
func (a *App) upper(s string) string {
	if a.isTR() {
		return cases.Upper(language.Turkish).String(s)
	}
	return strings.ToUpper(s)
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
