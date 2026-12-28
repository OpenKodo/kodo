package kodoui

import (
	"fmt"
	"strings"
)

// isZH reports whether the user selected Simplified Chinese ("zh") in Settings -> General.
func (a *App) isZH() bool {
	return a != nil && a.Engine != nil && a.Engine.Config != nil && a.Engine.Config.UI.Language == "zh"
}

// tr returns zh when Simplified Chinese is active, otherwise en.
func (a *App) tr(en, zh string) string {
	if a.isZH() && zh != "" {
		return zh
	}
	return en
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
