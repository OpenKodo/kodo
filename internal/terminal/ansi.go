package terminal

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

type ANSISpan struct {
	Text  string
	Color int // 0=default, 30-37 standard, 90-97 bright
	Bold  bool
}

// Sanitize removes escape sequences that cannot be rendered as color, while
// optionally preserving SGR (\x1b[...m) sequences and backspaces for ParseANSI.
// Unknown two-byte sequences such as \x1b= (keypad transmit) and \x1b> are
// dropped; leaving them in place made them render as literal "=" / ">" text.
func Sanitize(raw string, keepSGR bool) string {
	var b strings.Builder
	b.Grow(len(raw))
	n := len(raw)
	for i := 0; i < n; {
		c := raw[i]
		switch {
		case c == 0x1b: // ESC
			if i+1 >= n {
				i++
				continue
			}
			switch next := raw[i+1]; next {
			case '[': // CSI
				end := i + 2
				for end < n && !(raw[end] >= 0x40 && raw[end] <= 0x7e) {
					end++
				}
				if end >= n { // unterminated CSI: drop the rest
					i = n
					continue
				}
				if (raw[end] == 'm' || raw[end] == 'K') && keepSGR {
					b.WriteString(raw[i : end+1])
				}
				i = end + 1
			case ']': // OSC ... BEL or ST
				end := i + 2
				for end < n && raw[end] != 0x07 {
					if raw[end] == 0x1b && end+1 < n && raw[end+1] == '\\' {
						end++
						break
					}
					end++
				}
				i = end + 1
			case '(', ')', '*', '+': // charset designation: consumes one more byte
				i += 3
			default: // two-byte ESC sequence (e.g. \x1b=, \x1b>)
				i += 2
			}
		case c == '\r':
			if keepSGR {
				b.WriteByte(c)
			}
			i++
		case c == '\b':
			if keepSGR {
				b.WriteByte(c)
			}
			i++
		case c < 0x20 && c != '\n' && c != '\t':
			i++
		case c == 0x7f: // DEL
			i++
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

// cell is one screen position in the rendered line buffer.
type cell struct {
	ch    rune
	color int
	bold  bool
}

// ParseANSI parses SGR color codes (\x1b[32m, \x1b[1;31m, \x1b[0m) into GPU-renderable spans.
// Backspaces are emulated by moving the cursor, so shell line-editing redraws
// (e.g. "l\bls\b\b") collapse to the final visible text instead of leaking
// control characters and duplicated characters into the UI.
func ParseANSI(raw string) []ANSISpan {
	src := Sanitize(raw, true)

	var spans []ANSISpan
	var cells []cell
	cur := 0 // cursor position within cells
	curColor := 0
	curBold := false

	emit := func() {
		if len(cells) == 0 {
			return
		}
		var buf strings.Builder
		color, bold := cells[0].color, cells[0].bold
		for _, cl := range cells {
			if cl.color != color || cl.bold != bold {
				spans = append(spans, ANSISpan{Text: buf.String(), Color: color, Bold: bold})
				buf.Reset()
				color, bold = cl.color, cl.bold
			}
			buf.WriteRune(cl.ch)
		}
		if buf.Len() > 0 {
			spans = append(spans, ANSISpan{Text: buf.String(), Color: color, Bold: bold})
		}
		cells = cells[:0]
		cur = 0
	}

	put := func(ch rune) {
		if cur < len(cells) {
			cells[cur] = cell{ch: ch, color: curColor, bold: curBold}
		} else {
			for len(cells) < cur {
				cells = append(cells, cell{ch: ' ', color: curColor, bold: curBold})
			}
			cells = append(cells, cell{ch: ch, color: curColor, bold: curBold})
		}
		cur++
	}

	n := len(src)
	for i := 0; i < n; {
		c := src[i]
		switch {
		case c == 0x1b && i+1 < n && src[i+1] == '[':
			end := i + 2
			for end < n && !(src[end] >= 0x40 && src[end] <= 0x7e) {
				end++
			}
			if end >= n {
				i = n
				continue
			}
			if src[end] == 'm' {
				applySGR(src[i+2:end], &curColor, &curBold)
			} else if src[end] == 'K' {
				// Erase in Line (CSI 0K / CSI K / CSI 2K) used by zsh PROMPT_SP & line editing
				param := strings.TrimSpace(src[i+2 : end])
				switch param {
				case "2":
					cells = cells[:0]
					cur = 0
				case "1":
					for k := 0; k <= cur && k < len(cells); k++ {
						cells[k] = cell{ch: ' ', color: curColor, bold: curBold}
					}
				default:
					if cur < len(cells) {
						cells = cells[:cur]
					}
				}
			}
			i = end + 1
		case c == '\r':
			// CRLF advances line on the following '\n'; standalone '\r' moves cursor to column 0!
			if i+1 < n && src[i+1] == '\n' {
				i++
			} else {
				cur = 0
				i++
			}
		case c == '\b':
			if cur > 0 {
				cur--
			}
			i++
		case c == '\n':
			emit()
			spans = append(spans, ANSISpan{Text: "\n", Color: 0})
			i++
		case c == '\t':
			put(' ')
			i++
		default:
			r, size := decodeRune(src[i:])
			put(r)
			i += size
		}
	}
	emit()
	return spans
}

// applySGR interprets SGR parameters, updating the active color/bold state
// while properly skipping 256-color (38;5;N / 48;5;N) and TrueColor (38;2;R;G;B / 48;2;R;G;B) sub-parameters.
func applySGR(params string, curColor *int, curBold *bool) {
	if params == "" || params == "0" {
		*curColor = 0
		*curBold = false
		return
	}
	parts := strings.Split(params, ";")
	for i := 0; i < len(parts); i++ {
		code, err := strconv.Atoi(parts[i])
		if err != nil {
			continue
		}
		if code == 38 || code == 48 {
			if i+1 < len(parts) {
				mode, _ := strconv.Atoi(parts[i+1])
				if mode == 5 && i+2 < len(parts) {
					i += 2
					continue
				}
				if mode == 2 && i+4 < len(parts) {
					i += 4
					continue
				}
			}
			continue
		}
		switch {
		case code == 0:
			*curColor = 0
			*curBold = false
		case code == 1:
			*curBold = true
		case code == 22:
			*curBold = false
		case code == 39:
			*curColor = 0
		case (code >= 30 && code <= 37) || (code >= 90 && code <= 97):
			*curColor = code
		}
	}
}

// decodeRune decodes the first UTF-8 rune, returning the replacement character
// for invalid input so binary bytes can never corrupt the renderer.
func decodeRune(s string) (rune, int) {
	return utf8.DecodeRuneInString(s)
}

// PlainText renders raw terminal output as visible text: escape sequences are
// dropped and backspaces are resolved. Used for anything that is not drawn as
// colored spans (e.g. the "Fix in Chat" prompt payload).
func PlainText(raw string) string {
	var b strings.Builder
	for _, sp := range ParseANSI(raw) {
		b.WriteString(sp.Text)
	}
	return b.String()
}
