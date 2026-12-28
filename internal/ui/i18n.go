package kodoui

import (
	"fmt"
	"strings"
)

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
