package kodoui

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

var codeKeywords = map[string]bool{
	"func": true, "return": true, "if": true, "else": true, "for": true, "range": true,
	"switch": true, "case": true, "default": true, "break": true, "continue": true,
	"type": true, "struct": true, "interface": true, "package": true, "import": true,
	"var": true, "const": true, "go": true, "defer": true, "select": true, "chan": true, "map": true,
	"fn": true, "let": true, "mut": true, "pub": true, "use": true, "impl": true, "match": true, "async": true, "await": true,
	"function": true, "export": true, "from": true, "class": true, "new": true, "try": true, "catch": true, "throw": true,
	"def": true, "elif": true, "with": true, "as": true, "yield": true, "lambda": true,
	"SELECT": true, "FROM": true, "WHERE": true, "INSERT": true, "INTO": true, "VALUES": true, "ON": true, "CONFLICT": true, "DO": true, "NOTHING": true,
	"true": true, "false": true, "nil": true, "null": true, "None": true, "undefined": true,
}

var codeTypes = map[string]bool{
	"string": true, "int": true, "int64": true, "uint8": true, "float32": true, "float64": true,
	"bool": true, "byte": true, "rune": true, "error": true, "any": true, "Context": true,
	"number": true, "boolean": true, "void": true, "Promise": true, "Result": true, "Option": true, "String": true, "Vec": true,
}

func renderHighlightedCodeLine(c *ui.Context, p Palette, line string) {
	if line == "" {
		ui.Text(c, " ").Font(monoFont).FontSize(11.5)
		return
	}
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "--") {
		ui.Text(c, line).Font(monoFont).FontSize(11.5).TextColor(p.SyntaxComment).Wrap().Selectable()
		return
	}

	var spans []ui.Span
	runes := []rune(line)
	n := len(runes)
	i := 0
	var plain strings.Builder
	flush := func() {
		if plain.Len() > 0 {
			spans = append(spans, ui.Span{Text: plain.String(), Font: monoFont, Size: 11.5, Color: p.Foreground})
			plain.Reset()
		}
	}

	for i < n {
		r := runes[i]

		// Inline // comment
		if r == '/' && i+1 < n && runes[i+1] == '/' {
			flush()
			spans = append(spans, ui.Span{Text: string(runes[i:]), Font: monoFont, Size: 11.5, Color: p.SyntaxComment})
			break
		}

		// String literal ("..." or '...' or `...`)
		if r == '"' || r == '\'' || r == '`' {
			flush()
			quote := r
			j := i + 1
			for j < n {
				if runes[j] == '\\' && j+1 < n {
					j += 2
					continue
				}
				if runes[j] == quote {
					j++
					break
				}
				j++
			}
			spans = append(spans, ui.Span{Text: string(runes[i:j]), Font: monoFont, Size: 11.5, Color: p.SyntaxString})
			i = j
			continue
		}

		// Number literal
		if unicode.IsDigit(r) && (i == 0 || !unicode.IsLetter(runes[i-1]) && runes[i-1] != '_') {
			flush()
			j := i + 1
			for j < n && (unicode.IsDigit(runes[j]) || runes[j] == '.' || runes[j] == 'x' || runes[j] == '_') {
				j++
			}
			spans = append(spans, ui.Span{Text: string(runes[i:j]), Font: monoFont, Size: 11.5, Color: p.SyntaxNumber})
			i = j
			continue
		}

		// Identifier / Keyword / Type
		if unicode.IsLetter(r) || r == '_' {
			j := i + 1
			for j < n && (unicode.IsLetter(runes[j]) || unicode.IsDigit(runes[j]) || runes[j] == '_') {
				j++
			}
			word := string(runes[i:j])
			if codeKeywords[word] {
				flush()
				spans = append(spans, ui.Span{Text: word, Font: monoFont, Size: 11.5, Weight: 500, Color: p.SyntaxKeyword})
			} else if codeTypes[word] {
				flush()
				spans = append(spans, ui.Span{Text: word, Font: monoFont, Size: 11.5, Color: p.SyntaxType})
			} else {
				plain.WriteString(word)
			}
			i = j
			continue
		}

		plain.WriteRune(r)
		i++
	}
	flush()

	if len(spans) == 0 {
		ui.Text(c, line).Font(monoFont).FontSize(11.5).TextColor(p.Foreground).Wrap().Selectable()
		return
	}
	ui.RichText(c, spans...).Font(monoFont).FontSize(11.5).TextColor(p.Foreground).Wrap().Selectable()
}
