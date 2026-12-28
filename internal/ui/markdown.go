package kodoui

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// currentUILanguage mirrors the active UI language for rendering helpers that do
// not have access to the App instance (set on each Render).
var currentUILanguage = "en"

func uiText(en, tr string) string {
	if currentUILanguage == "tr" && tr != "" {
		return tr
	}
	return en
}

var mdMediaRe = regexp.MustCompile(`^!?\[([^\]]*)\]\(([^)]+)\)$`)
var gluedStepSentenceRe = regexp.MustCompile(`([a-z]{3,})\.([A-Z][a-z]+ )`)

// healLegacyStepBoundaries splits glued multi-step prose from legacy transcripts
// (e.g. "reproduce.Interesting — let me..." -> "reproduce.\n\nInteresting — let me...")
// while strictly preserving fenced code blocks, inline `code`, file extensions, and method calls.
func healLegacyStepBoundaries(src string) string {
	if !strings.Contains(src, ".") {
		return src
	}
	lines := strings.Split(src, "\n")
	inFence := false
	for li, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence || !strings.Contains(line, ".") {
			continue
		}
		// Only transform prose segments outside inline `backticks`
		parts := strings.Split(line, "`")
		changed := false
		for pi := 0; pi < len(parts); pi += 2 {
			replaced := gluedStepSentenceRe.ReplaceAllString(parts[pi], "$1.\n\n$2")
			if replaced != parts[pi] {
				parts[pi] = replaced
				changed = true
			}
		}
		if changed {
			lines[li] = strings.Join(parts, "`")
		}
	}
	return strings.Join(lines, "\n")
}

func buildEditorialMarkdownTheme(p Palette, baseSize float32) *markdown.Theme {
	if baseSize < 12 {
		baseSize = 14.5
	}
	// Calm steel-blue inline code pills paired with crisp high-legibility body ink
	codeBg := ui.RGBA(36, 82, 184, 0.075)
	inlineCodeFg := ui.Hex("#204db5")
	proseFg := p.Foreground
	tableHeader := p.Canvas
	if p.Dark {
		codeBg = ui.RGBA(138, 180, 248, 0.125)
		inlineCodeFg = ui.Hex("#8ab4f8")
		proseFg = p.Foreground
		tableHeader = p.Canvas
	}
	return &markdown.Theme{
		FontSize:            baseSize,
		CodeFont:            monoFont,
		LineHeight:          1.68,
		CodeLineHeight:      1.56,
		Text:                proseFg,
		Muted:               p.MutedForeground,
		Link:                p.Unread,
		Strong:              p.Foreground,
		StrongWeight:        600,
		Code:                inlineCodeFg,
		CodeBackground:      codeBg,
		CodeSize:            0.91,
		InlineCodeSize:      0.92,
		BlockSpacing:        0.88,
		ItemSpacing:         0.38,
		ListIndent:          1.50,
		QuoteBar:            p.BorderStrong,
		QuoteText:           p.MutedForeground,
		QuoteBarWidth:       2.5,
		Rule:                p.Border,
		CodeBlockBackground: p.Canvas,
		CodeBlockBorder:     ui.Transparent,
		CodeBlockRadius:     10,
		CodeBlockPadding:    0.92,
		TableBorder:         p.Border,
		TableHeader:         tableHeader,
		TableCellPadding:    [2]float32{0.78, 0.52},
		TableMaxColumn:      28,
		Checkbox:            p.Primary,
	}
}

// mdStreamChunk separates standalone video/image/SVG embed lines so GPU Video & Lightbox cards
// render seamlessly between CommonMark/GFM sections handled by mygo/ui/markdown.
type mdStreamChunk struct {
	isMedia bool
	alt     string
	media   string
	md      string
}

func splitMarkdownMediaChunks(src string) []mdStreamChunk {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var out []mdStreamChunk
	var buf strings.Builder
	inFence := false

	flushMD := func() {
		s := strings.TrimSpace(buf.String())
		if s != "" {
			out = append(out, mdStreamChunk{md: s})
		}
		buf.Reset()
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
		}
		if !inFence {
			if m := mdMediaRe.FindStringSubmatch(trimmed); len(m) == 3 {
				isBang := strings.HasPrefix(trimmed, "!")
				target := strings.TrimSpace(m[2])
				if isBang || isVideoPath(target) || isImagePath(target) {
					flushMD()
					out = append(out, mdStreamChunk{isMedia: true, alt: m[1], media: target})
					continue
				}
			}
		}
		buf.WriteString(line)
		buf.WriteByte('\n')
	}
	flushMD()
	return out
}

func renderMarkdownStreamExt(
	c *ui.Context,
	p Palette,
	media *MediaCache,
	workspace string,
	content string,
	baseSize float32,
	streaming bool,
	onPreview func(lang, code string),
	onImageClick func(src, alt string),
	onOpenFile func(relPath string),
) {
	if baseSize < 12 {
		baseSize = 14.5
	}
	healed := healLegacyStepBoundaries(content)
	chunks := splitMarkdownMediaChunks(healed)
	if len(chunks) == 0 {
		return
	}

	mdTh := buildEditorialMarkdownTheme(p, baseSize)
	opts := &markdown.Options{
		Theme:  mdTh,
		Reveal: &markdown.Reveal{Unit: markdown.AtOnce},
		CodeLink: func(code string) (string, bool) {
			if workspace == "" || strings.ContainsAny(code, " \t\n") {
				return "", false
			}
			cleanPath := code
			if colon := strings.IndexByte(cleanPath, ':'); colon > 0 {
				cleanPath = cleanPath[:colon]
			}
			if !strings.Contains(cleanPath, "/") && !strings.Contains(cleanPath, ".") {
				return "", false
			}
			cand := cleanPath
			if !filepath.IsAbs(cand) {
				cand = filepath.Join(workspace, cand)
			}
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				rel := cleanPath
				if filepath.IsAbs(cleanPath) {
					if r, err := filepath.Rel(workspace, cleanPath); err == nil && !strings.HasPrefix(r, "..") {
						rel = r
					}
				}
				return "kodo-file://" + rel, true
			}
			return "", false
		},
		OnLink: func(dest string) {
			if strings.HasPrefix(dest, "kodo-file://") && onOpenFile != nil {
				onOpenFile(strings.TrimPrefix(dest, "kodo-file://"))
			}
		},
		CodeBlock: func(c *ui.Context, b *markdown.CodeBlockView) {
			lang := strings.TrimSpace(b.Language)
			dispLang := lang
			if dispLang == "" {
				dispLang = uiText("code", "kod")
			}
			box := ui.Column(c).FillWidth().Direction(ui.LeftToRight).
				Background(p.Canvas).Radius(10).AlignSelf(ui.Stretch).Clip()
			box.Children(func() {
				ui.Row(c).FillWidth().Padding(7, 10, 2, 14).
					Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Text(c, dispLang).Font(monoFont).FontSize(11).TextColor(p.MutedForeground).Unselectable()
						ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
							l := strings.ToLower(lang)
							if onPreview != nil && !b.Open && (l == "html" || l == "svg" || l == "mermaid") {
								prevBtn := ui.Row(c).Height(22).Padding(0, 8).Radius(5).Background(p.Card).
									Border(1, p.Border).AlignItems(ui.Center).Gap(4).Cursor(ui.CursorPointer).Children(func() {
										ui.Icon(c, IconPlay).Size(9.5, 9.5).TextColor(p.Foreground)
										ui.Text(c, uiText("Preview", "Önizleme")).Font(monoFont).FontSize(10).TextColor(p.Foreground)
									})
								if prevBtn.Clicked() {
									onPreview(lang, strings.TrimRight(b.Code(), "\n"))
								}
							}
							b.CopyButton(c)
						})
					})
				b.Body(c)
			})
		},
	}

	ui.Column(c).FillWidth().Gap(12).Children(func() {
		for ci, ch := range chunks {
			if ch.isMedia {
				renderMediaBlockExt(c, p, media, workspace, ch.alt, ch.media, onImageClick)
				continue
			}
			isLast := ci == len(chunks)-1
			if streaming && isLast {
				markdown.Stream(c, ch.md, opts).FillWidth()
			} else {
				markdown.View(c, ch.md, opts).FillWidth()
			}
		}
	})
}

func renderMediaBlockExt(c *ui.Context, p Palette, media *MediaCache, workspace, alt, src string, onImageClick func(src, alt string)) {
	if media == nil {
		return
	}
	entry := media.Get(workspace, src)
	label := alt
	if label == "" {
		label = filepath.Base(src)
	}

	ui.Column(c).FillWidth().Background(p.Card).Border(1, p.Border).Radius(10).Clip().Children(func() {
		switch entry.kind {
		case mediaLoading:
			ui.Row(c).FillWidth().Padding(14, 16).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Spinner(c).Size(14, 14)
				ui.Text(c, uiText("Loading media: ", "Medya yükleniyor: ")+label).Font(monoFont).FontSize(11).TextColor(p.MutedForeground)
			})
		case mediaError:
			ui.Box(c).FillWidth().Padding(10, 12).Children(func() {
				ui.Textf(c, uiText("Media unavailable (%s): %s", "Medya kullanılamıyor (%s): %s"), label, entry.errMsg).Font(monoFont).FontSize(11).TextColor(p.MutedForeground).Wrap()
			})
		case mediaBitmap:
			imgBox := ui.Box(c).FillWidth().Padding(8).Background(p.Background).AlignItems(ui.Center).Cursor(ui.CursorPointer).Children(func() {
				ui.Image(c, entry.bitmap).MaxWidth(680).MaxHeight(380)
			})
			if imgBox.Clicked() && onImageClick != nil {
				onImageClick(src, label)
			}
			ui.Row(c).FillWidth().Padding(5, 10).Background(p.Canvas).BorderWidth(1, 0, 0, 0).BorderColor(p.Border).
				Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Text(c, uiText("IMAGE · ", "GÖRSEL · ")+label).Font(monoFont).FontSize(10).TextColor(p.MutedForeground)
					ui.Text(c, uiText("Click to zoom · ", "Yakınlaştırmak için tıkla · ")+filepath.Base(src)).Font(monoFont).FontSize(10).TextColor(p.Faint)
				})
		case mediaSVG:
			ui.Box(c).FillWidth().Padding(10).Background(p.Background).AlignItems(ui.Center).Children(func() {
				ui.Image(c, entry.svg).MaxWidth(680).MaxHeight(360)
			})
			ui.Row(c).FillWidth().Padding(5, 10).Background(p.Canvas).BorderWidth(1, 0, 0, 0).BorderColor(p.Border).
				Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "SVG · "+label).Font(monoFont).FontSize(10).TextColor(p.MutedForeground)
				})
		case mediaVideo:
			vp := entry.player
			ui.Box(c).FillWidth().Height(320).Background(p.Background).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Video(c, vp).Fill()
			})
			ui.Row(c).FillWidth().Padding(6, 10).Background(p.Canvas).BorderWidth(1, 0, 0, 0).BorderColor(p.Border).
				Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						playLbl := uiText("Play", "Oynat")
						if vp.Playing() {
							playLbl = uiText("Pause", "Duraklat")
						}
						if ui.Button(c, playLbl).Clicked() {
							if vp.Playing() {
								vp.Pause()
							} else {
								vp.Play()
							}
						}
						muteLbl := uiText("Mute", "Sessize Al")
						if vp.Muted() {
							muteLbl = uiText("Unmute", "Sesi Aç")
						}
						if ui.Button(c, muteLbl).Clicked() {
							vp.SetMuted(!vp.Muted())
						}
					})
					dur := vp.Duration()
					pos := vp.Position()
					ui.Text(c, fmt.Sprintf(uiText("VIDEO · %s · %s / %s", "VİDEO · %s · %s / %s"), label, pos.Truncate(1e9), dur.Truncate(1e9))).
						Font(monoFont).FontSize(10).TextColor(p.MutedForeground)
				})
		}
	})
}
