package kodoui

import (
	"github.com/egoist/mygo/ui"
)

// Exact OpenKodo Brand Mark SVG (Ember #FF6A3D dot only)
const openKodoMarkDarkSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><path d="M19 16v32M19 33l17-17M19 33l19 15" stroke="#F4F1EA" stroke-width="5.5" stroke-linecap="round" stroke-linejoin="round" fill="none"/><circle cx="47" cy="17" r="5.5" fill="#FF6A3D"/></svg>`
const openKodoMarkLightSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><path d="M19 16v32M19 33l17-17M19 33l19 15" stroke="#111417" stroke-width="5.5" stroke-linecap="round" stroke-linejoin="round" fill="none"/><circle cx="47" cy="17" r="5.5" fill="#FF6A3D"/></svg>`

var (
	MarkDark  = ui.MustParseSVG([]byte(openKodoMarkDarkSVG))
	MarkLight = ui.MustParseSVG([]byte(openKodoMarkLightSVG))
)

// Palette mirrors OpenKodo's canonical STYLEGUIDE.md tokens with strict Dark/Light parity.
type Palette struct {
	Dark            bool
	Background      ui.Color
	Canvas          ui.Color
	Card            ui.Color
	Sidebar         ui.Color
	SidebarAccent   ui.Color
	Border          ui.Color
	BorderStrong    ui.Color
	Foreground      ui.Color
	ForegroundSoft  ui.Color
	Muted           ui.Color
	MutedForeground ui.Color
	Faint           ui.Color
	Primary         ui.Color
	PrimaryText     ui.Color
	Ember           ui.Color

	// Semantic State Tokens (Color strictly reserved for state)
	Working       ui.Color
	Question      ui.Color
	QuestionBg    ui.Color
	Unread        ui.Color
	Success       ui.Color
	SuccessBg     ui.Color
	Destructive   ui.Color
	DestructiveBg ui.Color
	DiffAdded     ui.Color
	DiffAddedBg   ui.Color
	DiffRemoved   ui.Color
	DiffRemovedBg ui.Color

	// Syntax Highlighting Tokens (Calibrated for monochrome quiet chrome)
	SyntaxKeyword ui.Color
	SyntaxString  ui.Color
	SyntaxComment ui.Color
	SyntaxNumber  ui.Color
	SyntaxType    ui.Color

	// SecuritySurface (host-owned trust boundary)
	SecurityBg     ui.Color
	SecurityBorder ui.Color
}

func DarkPalette() Palette {
	return Palette{
		Dark:            true,
		Background:      ui.Hex("#141519"), // Warm calm obsidian slate — zero stark halation
		Canvas:          ui.Hex("#1b1d23"), // Soft elevated surface for code & cards
		Card:            ui.Hex("#22252d"), // Crisp interactive cards & active pills
		Sidebar:         ui.Hex("#101115"), // Grounded sidebar rail
		SidebarAccent:   ui.Hex("#23262f"),
		Border:          ui.RGBA(255, 255, 255, 0.085),
		BorderStrong:    ui.RGBA(255, 255, 255, 0.16),
		Foreground:      ui.Hex("#e6e8ee"), // Warm off-white ink — comfortable for hours of reading
		ForegroundSoft:  ui.Hex("#cfd2dc"),
		Muted:           ui.Hex("#181a20"),
		MutedForeground: ui.Hex("#979ba8"),
		Faint:           ui.Hex("#6a6e7b"),
		Primary:         ui.Hex("#e6e8ee"),
		PrimaryText:     ui.Hex("#141519"),
		Ember:           ui.Hex("#ff6a3d"),

		Working:       ui.Hex("#eab308"),
		Question:      ui.Hex("#f97316"),
		QuestionBg:    ui.RGBA(249, 115, 22, 0.13),
		Unread:        ui.Hex("#60a5fa"),
		Success:       ui.Hex("#4ade80"),
		SuccessBg:     ui.RGBA(74, 222, 128, 0.11),
		Destructive:   ui.Hex("#f87171"),
		DestructiveBg: ui.RGBA(248, 113, 113, 0.12),
		DiffAdded:     ui.Hex("#86cfa3"),
		DiffAddedBg:   ui.RGBA(134, 207, 163, 0.12),
		DiffRemoved:   ui.Hex("#e5838a"),
		DiffRemovedBg: ui.RGBA(229, 131, 138, 0.13),

		SyntaxKeyword: ui.Hex("#a5b4e8"),
		SyntaxString:  ui.Hex("#8ac6a0"),
		SyntaxComment: ui.Hex("#737784"),
		SyntaxNumber:  ui.Hex("#dba77a"),
		SyntaxType:    ui.Hex("#85b7d9"),

		SecurityBg:     ui.Hex("#1d1f25"),
		SecurityBorder: ui.RGBA(249, 115, 22, 0.30),
	}
}

func LightPalette() Palette {
	return Palette{
		Dark:            false,
		Background:      ui.Hex("#fcfcfd"), // Warm alabaster paper — eliminates 1000-nit pure-white #FFFFFF glare!
		Canvas:          ui.Hex("#f4f5f7"), // Soft borderless surface tint
		Card:            ui.Hex("#ffffff"), // Elevated interactive surface
		Sidebar:         ui.Hex("#f5f6f8"),
		SidebarAccent:   ui.Hex("#ffffff"),
		Border:          ui.Hex("#e5e7ec"),
		BorderStrong:    ui.Hex("#d2d5df"),
		Foreground:      ui.Hex("#1e2025"), // Soft deep charcoal — eliminates harsh #121215 contrast strain!
		ForegroundSoft:  ui.Hex("#2c2f37"), // Calibrated long-form prose ink
		Muted:           ui.Hex("#eceef2"),
		MutedForeground: ui.Hex("#636773"),
		Faint:           ui.Hex("#9094a1"),
		Primary:         ui.Hex("#1e2025"),
		PrimaryText:     ui.Hex("#ffffff"),
		Ember:           ui.Hex("#ff6a3d"),

		Working:       ui.Hex("#ca8a04"),
		Question:      ui.Hex("#ea580c"),
		QuestionBg:    ui.RGBA(234, 88, 12, 0.08),
		Unread:        ui.Hex("#2563eb"),
		Success:       ui.Hex("#15803d"),
		SuccessBg:     ui.RGBA(21, 128, 61, 0.09),
		Destructive:   ui.Hex("#dc2626"),
		DestructiveBg: ui.RGBA(220, 38, 38, 0.07),
		DiffAdded:     ui.Hex("#166534"),
		DiffAddedBg:   ui.RGBA(22, 101, 52, 0.07),
		DiffRemoved:   ui.Hex("#991b1b"),
		DiffRemovedBg: ui.RGBA(153, 27, 27, 0.07),

		// Low-saturation editorial code palette (zero garish neon!)
		SyntaxKeyword: ui.Hex("#475589"),
		SyntaxString:  ui.Hex("#276749"),
		SyntaxComment: ui.Hex("#8c909c"),
		SyntaxNumber:  ui.Hex("#9c5627"),
		SyntaxType:    ui.Hex("#2b6285"),

		SecurityBg:     ui.Hex("#ffffff"),
		SecurityBorder: ui.RGBA(234, 88, 12, 0.28),
	}
}

// ResolveUIFontFamily returns Kodo's optical UI & prose font stack.
// "system-ui" invokes Apple's native optical SF Pro + .PingFangSC UI cascade on macOS without overriding CoreText kerning.
func ResolveUIFontFamily(preset string) string {
	switch preset {
	case "editorial":
		return "Avenir Next, Helvetica Neue, system-ui"
	case "developer":
		return "Inter, system-ui"
	default:
		return "system-ui"
	}
}

// ResolveCodeFontFamily defaults to "Menlo, monospace" for comfortable long-session code & inline span legibility,
// with Apple SF Mono ("monospace") and JetBrains Mono also selectable.
func ResolveCodeFontFamily(preset string) string {
	switch preset {
	case "sf-mono":
		return "monospace"
	case "jetbrains":
		return "JetBrains Mono, Menlo, monospace"
	default:
		return "Menlo, monospace"
	}
}

func BuildMyGoThemeExt(p Palette, uiFontPreset string, baseFontSize float32) *ui.Theme {
	var t *ui.Theme
	if p.Dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	if baseFontSize < 12 {
		baseFontSize = 14.0
	}
	t.Background = p.Background
	t.Surface = p.Card
	t.SurfaceHover = p.SidebarAccent
	t.SurfacePressed = p.Muted
	t.Border = p.Border
	t.Text = p.Foreground
	t.TextMuted = p.MutedForeground
	t.Accent = p.Primary
	t.AccentHover = p.ForegroundSoft
	t.AccentText = p.PrimaryText
	t.Danger = p.Destructive
	t.Warning = p.Working
	t.Success = p.Success
	t.Focus = p.Faint
	t.Radius = 6
	t.Spacing = 4
	t.FontSize = 13
	t.Font = ResolveUIFontFamily(uiFontPreset)
	return t
}
