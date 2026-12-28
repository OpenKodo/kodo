package kodoui

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// styledInput renders a refined, vertically centered single-line input with soft border,
// smooth focus halo, full-row click-to-focus, and optional leading icon.
func styledInput(c *ui.Context, p Palette, value *string, placeholder string) ui.Element {
	return styledInputOpts(c, p, nil, value, placeholder, false, false)
}

func styledInputFocus(c *ui.Context, p Palette, value *string, placeholder string) ui.Element {
	return styledInputOpts(c, p, nil, value, placeholder, true, false)
}

func searchInput(c *ui.Context, p Palette, value *string, placeholder string) ui.Element {
	return styledInputOpts(c, p, IconSearch, value, placeholder, false, true)
}

func searchInputFocus(c *ui.Context, p Palette, value *string, placeholder string) ui.Element {
	return styledInputOpts(c, p, IconSearch, value, placeholder, true, true)
}

func styledInputOpts(c *ui.Context, p Palette, leadIcon *ui.SVG, value *string, placeholder string, autoFocus bool, clearable bool) ui.Element {
	bg := p.Card
	borderCol := p.Border
	if p.Dark {
		bg = p.Muted
	}
	// CRITICAL: Use ui.Row(c) + AlignItems(ui.Center) so text, placeholder, and icons are dead-center vertically!
	// (Previously ui.Box(c) defaulted to column direction, gluing text to the top border!)
	wrap := ui.Row(c).FillWidth().Height(34).Padding(0, 11).Radius(8).
		Background(bg).AlignItems(ui.Center).Gap(7).Cursor(ui.CursorText)
	if placeholder != "" {
		wrap.Label(placeholder)
	}
	focused := wrap.FocusWithin()
	if focused {
		if p.Dark {
			borderCol = ui.RGBA(255, 255, 255, 0.30)
			wrap.Shadow(0, 0, 0, 2.5, ui.RGBA(255, 255, 255, 0.06))
		} else {
			borderCol = ui.Hex("#a1a1aa")
			wrap.Shadow(0, 0, 0, 2.5, ui.RGBA(24, 24, 27, 0.06))
		}
	} else if wrap.Hovered() {
		borderCol = p.BorderStrong
	} else if !p.Dark {
		wrap.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.025))
	}
	wrap.Border(1, borderCol)

	var in ui.Element
	clearClicked := false
	wrap.Children(func() {
		if leadIcon != nil {
			icCol := p.Faint
			if focused {
				icCol = p.MutedForeground
			}
			ui.Icon(c, leadIcon).Size(13.5, 13.5).TextColor(icCol).Shrink(0)
		}
		in = ui.TextInputBase(c, value).Grow(1).MinWidth(0).FontSize(13).TextColor(p.Foreground).
			Placeholder(placeholder).PlaceholderColor(p.Faint)
		if placeholder != "" {
			in.Label(placeholder)
		}
		if autoFocus {
			in.AutoFocus()
		}
		if clearable && value != nil && *value != "" {
			clr := ui.Box(c).Size(18, 18).Radius(5).Shrink(0).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			if clr.Hovered() {
				clr.Background(p.Muted)
			}
			clr.Children(func() {
				ui.Icon(c, IconX).Size(10.5, 10.5).TextColor(p.MutedForeground)
			})
			if clr.Clicked() {
				clearClicked = true
			}
		}
	})
	if clearClicked && value != nil {
		*value = ""
		in.Focus()
	} else if wrap.Clicked() {
		in.Focus()
	}
	return in
}

// primaryBtn renders the single affirmative action in a flow (never wraps mid-word!).
func primaryBtn(c *ui.Context, p Palette, label string) ui.Element {
	el := ui.Row(c).Height(32).Padding(0, 13).Radius(8).Shrink(0).
		Background(p.Primary).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	if el.Hovered() {
		el.Opacity(0.9)
	}
	return el.Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.PrimaryText).SingleLine()
	})
}

// secondaryBtn renders a soft bordered secondary action with subtle tactile lift.
func secondaryBtn(c *ui.Context, p Palette, label string) ui.Element {
	bg := p.Card
	borderCol := p.Border
	if p.Dark {
		borderCol = p.BorderStrong
	}
	el := ui.Row(c).Height(32).Padding(0, 12).Radius(8).Shrink(0).
		Border(1, borderCol).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	if el.Hovered() {
		bg = p.Muted
		borderCol = p.BorderStrong
	} else if !p.Dark {
		el.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.03))
	}
	return el.Background(bg).Border(1, borderCol).Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.Foreground).SingleLine()
	})
}

// ghostBtn renders a quiet back-out action (Cancel, Close, Deny — no border, no color).
func ghostBtn(c *ui.Context, p Palette, label string) ui.Element {
	bg := ui.Transparent
	fg := p.MutedForeground
	el := ui.Row(c).Height(32).Padding(0, 11).Radius(8).Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	if el.Hovered() {
		bg = p.Muted
		fg = p.Foreground
	}
	return el.Background(bg).Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(fg).SingleLine()
	})
}

func dangerBtn(c *ui.Context, p Palette, label string) ui.Element {
	bg := p.DestructiveBg
	el := ui.Row(c).Height(32).Padding(0, 12).Radius(8).Shrink(0).
		Border(1, p.Destructive).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	if el.Hovered() {
		el.Opacity(0.88)
	}
	return el.Background(bg).Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.Destructive).SingleLine()
	})
}

// iconBtn renders a uniform 28x28 quiet icon button across Sidebar, Title Strip, Composer, and Dock.
func iconBtn(c *ui.Context, p Palette, icon *ui.SVG, iconSize float32, active bool, tip string) ui.Element {
	bg := ui.Transparent
	fg := p.MutedForeground
	if active {
		bg = p.Muted
		fg = p.Foreground
	}
	btn := ui.Box(c).Size(28, 28).Radius(6).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	if btn.Hovered() {
		bg = p.Muted
		fg = p.Foreground
	}
	if tip != "" {
		btn.Tooltip(tip).Label(tip)
	}
	return btn.Background(bg).Children(func() {
		ui.Icon(c, icon).Size(iconSize, iconSize).TextColor(fg)
	})
}

// toolbarPill renders a compact 26px chip button with optional leading vector icon and trailing chevron.
func toolbarPill(c *ui.Context, p Palette, icon *ui.SVG, label string, active bool, chevron bool) ui.Element {
	bg := ui.Transparent
	fg := p.MutedForeground
	border := ui.Transparent
	if active {
		bg = p.Muted
		fg = p.Foreground
		border = p.BorderStrong
	}
	btn := ui.Row(c).Height(26).Padding(0, 8).Radius(6).Shrink(0).
		AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
	if btn.Hovered() {
		bg = p.Muted
		fg = p.Foreground
	}
	return btn.Background(bg).Border(1, border).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(12.5, 12.5).TextColor(fg)
		}
		if label != "" {
			ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(fg).SingleLine()
		}
		if chevron {
			ui.Icon(c, IconChevronDown).Size(10.5, 10.5).TextColor(p.Faint)
		}
	})
}

type segmentOption struct {
	ID    string
	Label string
}

// segmentedControl renders a crisp auto-sized pill switcher (never truncates segment labels!).
func segmentedControl(c *ui.Context, p Palette, opts []segmentOption, activeID string, onSelect func(string)) {
	segmentedControlOpts(c, p, opts, activeID, false, onSelect)
}

func segmentedControlFill(c *ui.Context, p Palette, opts []segmentOption, activeID string, onSelect func(string)) {
	segmentedControlOpts(c, p, opts, activeID, true, onSelect)
}

func segmentedControlOpts(c *ui.Context, p Palette, opts []segmentOption, activeID string, fill bool, onSelect func(string)) {
	trackBg := p.Muted
	if !p.Dark {
		trackBg = ui.Hex("#f2f2f5")
	}
	row := ui.Row(c).Height(30).Padding(2.5).Radius(8).Background(trackBg).AlignItems(ui.Center).Gap(2)
	if fill {
		row.FillWidth()
	} else {
		row.Shrink(0)
	}
	row.Children(func() {
		for _, opt := range opts {
			isAct := opt.ID == activeID
			bg := ui.Transparent
			fg := p.MutedForeground
			weight := 400
			if isAct {
				bg = p.Card
				fg = p.Foreground
				weight = 500
			}
			seg := ui.Row(c).FillHeight().Padding(0, 11).Radius(6).
				Background(bg).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			if fill {
				seg.Grow(1)
			} else {
				seg.Shrink(0)
			}
			if isAct {
				if p.Dark {
					seg.Border(1, p.BorderStrong)
				} else {
					seg.Shadow(0, 1, 2.5, 0, ui.RGBA(0, 0, 0, 0.07))
				}
			}
			seg.Children(func() {
				ui.Text(c, opt.Label).FontSize(12).FontWeight(weight).TextColor(fg).SingleLine()
			})
			if seg.Clicked() && onSelect != nil {
				onSelect(opt.ID)
			}
		}
	})
}

// popoverMenuRow renders a crisp icon-annotated action row inside an anchoredPopover menu.
func popoverMenuRow(c *ui.Context, p Palette, icon *ui.SVG, label string, danger bool) ui.Element {
	fg := p.Foreground
	icCol := p.MutedForeground
	hoverBg := p.Muted
	if danger {
		fg = p.Destructive
		icCol = p.Destructive
		hoverBg = p.DestructiveBg
	}
	r := ui.Row(c).FillWidth().Height(30).Padding(0, 9).Radius(6).
		AlignItems(ui.Center).Gap(8).Cursor(ui.CursorPointer)
	if r.Hovered() {
		r.Background(hoverBg)
	}
	return r.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13).TextColor(icCol).Shrink(0)
		}
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(fg).SingleLine()
	})
}

// anchoredPopover renders a non-blocking, borderless-backdrop popover attached above or below anchor.
func anchoredPopover(c *ui.Context, p Palette, anchor ui.Element, open *bool, width float32, above bool, alignEnd bool, body func()) {
	if !*open {
		return
	}
	ui.PopoverBase(c, anchor, open, func(panel ui.Element) {
		at, self := ui.AnchorBottomStart, ui.AnchorTopStart
		if above && alignEnd {
			at, self = ui.AnchorTopEnd, ui.AnchorBottomEnd
		} else if above {
			at, self = ui.AnchorTopStart, ui.AnchorBottomStart
		} else if alignEnd {
			at, self = ui.AnchorBottomEnd, ui.AnchorTopEnd
		}
		panel.AttachTo(anchor, at, self)
		if above {
			panel.Margin(0, 0, 6, 0)
		} else {
			panel.Margin(6, 0, 0, 0)
		}
		borderCol := ui.RGBA(15, 15, 22, 0.13)
		shadowAlpha := float32(0.18)
		if p.Dark {
			borderCol = p.BorderStrong
			shadowAlpha = 0.52
		}
		panel.Width(width).Background(p.Card).Border(1, borderCol).Radius(10).Clip().
			Shadow(0, 12, 32, -2, ui.RGBA(0, 0, 0, shadowAlpha))
		body()
	})
}

// popoverSearchHeader renders the flush top `34px` search bar inside Model, Slash, @, and Tools popovers.
func popoverSearchHeader(c *ui.Context, p Palette, query *string, placeholder string, onKey func(ui.TextKey) bool) ui.Element {
	var input ui.Element
	row := ui.Row(c).FillWidth().Height(35).Padding(0, 11).
		BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
		AlignItems(ui.Center).Gap(8).Cursor(ui.CursorText).Children(func() {
			ui.Icon(c, IconSearch).Size(13, 13).TextColor(p.Faint)
			input = ui.TextInputBase(c, query).Grow(1).MinWidth(0).FontSize(12.5).TextColor(p.Foreground).
				Placeholder(placeholder).PlaceholderColor(p.Faint).AutoFocus()
			if onKey != nil {
				input.OnTextKey(onKey)
			}
			if *query != "" {
				clr := ui.Box(c).Size(18, 18).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Children(func() {
					ui.Icon(c, IconX).Size(10.5, 10.5).TextColor(p.Faint)
				})
				if clr.Clicked() {
					*query = ""
				}
			}
		})
	if row.Clicked() {
		input.Focus()
	}
	return input
}

// providerBadge renders a crisp monochrome vector SVG mark for each built-in or custom LLM provider.
func providerBadge(c *ui.Context, p Palette, provType string, size float32) {
	if provType == "openkodo" {
		mark := MarkLight
		if p.Dark {
			mark = MarkDark
		}
		ui.Box(c).Size(size, size).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			ui.Image(c, mark).Size(size-2, size-2)
		})
		return
	}
	ic := ProvCustom
	switch strings.ToLower(provType) {
	case "deepseek":
		ic = ProvDeepSeek
	case "anthropic":
		ic = ProvAnthropic
	case "openai":
		ic = ProvOpenAI
	case "gemini":
		ic = ProvGemini
	case "openrouter":
		ic = ProvOpenRouter
	case "moonshot":
		ic = ProvMoonshot
	case "zai":
		ic = ProvZAI
	case "ollama":
		ic = ProvOllama
	}
	icSz := size - 4
	if icSz < 12 {
		icSz = 12
	}
	ui.Box(c).Size(size, size).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
		ui.Icon(c, ic).Size(icSz, icSz).TextColor(p.ForegroundSoft)
	})
}

// compactSwitch renders a calm, proportional 28x16 desktop toggle switch.
func compactSwitch(c *ui.Context, p Palette, val *bool) bool {
	on := val != nil && *val
	trackBg := p.BorderStrong
	if on {
		if p.Dark {
			trackBg = ui.Hex("#e4e4ea")
		} else {
			trackBg = ui.Hex("#3f3f46")
		}
	}
	just := ui.Start
	if on {
		just = ui.End
	}
	sw := ui.Row(c).Size(28, 16).Padding(2).Radius(8).Shrink(0).
		Background(trackBg).AlignItems(ui.Center).Justify(just).Cursor(ui.CursorPointer)
	if sw.Hovered() {
		sw.Opacity(0.9)
	}
	thumbCol := ui.Hex("#ffffff")
	if p.Dark && on {
		thumbCol = ui.Hex("#121215")
	}
	sw.Children(func() {
		ui.Box(c).Size(12, 12).Radius(6).Background(thumbCol)
	})
	if sw.Clicked() && val != nil {
		*val = !*val
		return true
	}
	return false
}

// kbdBadge renders a subtle native macOS keycap pill (e.g. ⌘N, ⌘D, ESC, 1, 2, 3).
func kbdBadge(c *ui.Context, p Palette, keys string) {
	ui.Box(c).Height(20).MinWidth(20).Padding(0, 5.5).Radius(5).Shrink(0).
		Background(p.Canvas).Border(1, p.Border).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, keys).Font(monoFont).FontSize(10).FontWeight(500).TextColor(p.MutedForeground).SingleLine()
		})
}

// circularGauge paints a crisp vector progress ring for the Composer's Context & KV Prefix Cache gauge.
func circularGauge(c *ui.Context, p Palette, ratio float32, ringColor ui.Color, size float32) {
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	ui.Box(c).Size(size, size).Shrink(0).Draw(func(painter *ui.Painter, r ui.Rect) {
		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		rad := (min(r.W, r.H) / 2) - 1.75
		if rad <= 1 {
			return
		}
		// Background track circle (24 segments)
		var track ui.Path
		const segs = 28
		for i := 0; i <= segs; i++ {
			ang := -math.Pi/2 + float64(i)*2*math.Pi/segs
			px := cx + rad*float32(math.Cos(ang))
			py := cy + rad*float32(math.Sin(ang))
			if i == 0 {
				track.MoveTo(px, py)
			} else {
				track.LineTo(px, py)
			}
		}
		painter.StrokePath(&track, 1.75, p.BorderStrong)

		if ratio > 0.01 {
			var arc ui.Path
			arcSegs := int(math.Ceil(float64(ratio) * segs))
			if arcSegs < 2 {
				arcSegs = 2
			}
			for i := 0; i <= arcSegs; i++ {
				frac := float64(i) / float64(arcSegs) * float64(ratio)
				ang := -math.Pi/2 + frac*2*math.Pi
				px := cx + rad*float32(math.Cos(ang))
				py := cy + rad*float32(math.Sin(ang))
				if i == 0 {
					arc.MoveTo(px, py)
				} else {
					arc.LineTo(px, py)
				}
			}
			painter.StrokePath(&arc, 1.85, ringColor)
		}
	})
}

// settingsGroup renders a calm editorial Settings card on a soft canvas.
// Section headers use quiet uppercase typography without repetitive subtitle clutter, while cards float cleanly.
func (a *App) settingsGroup(c *ui.Context, p Palette, title, subtitle string, rows func()) {
	cardBorder := p.Border
	if !p.Dark {
		cardBorder = ui.RGBA(15, 15, 22, 0.07)
	}
	ui.Column(c).FillWidth().Gap(7).Children(func() {
		if title != "" {
			ui.Column(c).FillWidth().Padding(0, 4).Gap(2.5).Children(func() {
				ui.Text(c, a.upper(title)).FontSize(10.5).FontWeight(600).TextColor(p.MutedForeground).SingleLine()
				if subtitle != "" {
					ui.Text(c, subtitle).FontSize(11.5).TextColor(p.Faint).Wrap()
				}
			})
		}
		card := ui.Column(c).FillWidth().Background(p.Card).Border(1, cardBorder).Radius(12).Clip()
		if !p.Dark {
			card.Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.025))
		}
		card.Children(func() {
			rows()
		})
	})
}

func settingsRow(c *ui.Context, p Palette, label, desc string, isLast bool, control func()) {
	bw := float32(1)
	if isLast {
		bw = 0
	}
	divCol := p.Border
	if !p.Dark {
		divCol = ui.RGBA(15, 15, 22, 0.055)
	}
	ui.Row(c).FillWidth().Padding(14, 18).
		BorderWidth(0, 0, bw, 0).BorderColor(divCol).
		Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(18).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2.5).Children(func() {
				ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(p.Foreground)
				if desc != "" {
					ui.Text(c, desc).FontSize(11.5).TextColor(p.MutedForeground).Wrap()
				}
			})
			if control != nil {
				ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(8).Children(control)
			}
		})
}

// modalShell wraps confirmation/trace dialogs in a clean, subtly dimmed dialog surface.
func modalShell(c *ui.Context, p Palette, open *bool, width float32, title string, headerRight func(), body func()) {
	if !*open {
		return
	}
	ui.DialogBase(c, open, func(backdrop ui.Element, panel ui.Element) {
		dim := float32(0.22)
		if p.Dark {
			dim = 0.45
		}
		backdrop.Background(ui.RGBA(0, 0, 0, dim))
		panel.Width(width).Padding(18, 20).Background(p.Card).
			Border(1, p.BorderStrong).Radius(12).
			Shadow(0, 14, 38, 0, ui.RGBA(0, 0, 0, dim+0.12))
		ui.Column(c).FillWidth().Gap(14).Children(func() {
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(p.Foreground)
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					if headerRight != nil {
						headerRight()
					}
					closeBtn := iconBtn(c, p, IconX, 13, false, uiText("Close (Esc)", "Kapat (Esc)"))
					if closeBtn.Clicked() {
						*open = false
					}
				})
			})
			body()
		})
	})
}

func formatRelativeTime(ts time.Time) string {
	if ts.IsZero() {
		return uiText("Now", "Şimdi")
	}
	d := time.Since(ts)
	switch {
	case d < time.Minute:
		return uiText("Now", "Şimdi")
	case d < time.Hour:
		return itoa(int(d.Minutes())) + uiText("m", "dk")
	case d < 24*time.Hour:
		return itoa(int(d.Hours())) + uiText("h", "sa")
	case d < 48*time.Hour:
		return uiText("Yesterday", "Dün")
	default:
		return ts.Format(uiText("Jan 2", "2 Oca"))
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := false
	if n < 0 {
		neg = true
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
