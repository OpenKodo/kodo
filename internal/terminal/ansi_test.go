package terminal

import (
	"strings"
	"testing"
)

// The exact prompt bytes captured from a real zsh PTY, including the keypad
// mode switches (\x1b=, \x1b>) and line-editing backspaces that previously
// leaked into the UI as literal "=" and ">" text.
const realPrompt = "\x1b[1m\x1b[7m%\x1b[27m\x1b[1m\x1b[0m     " +
	"\x1b[0m\x1b[27m\x1b[24m\x1b[01;32m➜  \x1b[36mkodo\x1b[00m " +
	"\x1b=l\bls\b\b\x1b[32ml\x1b[32ms\x1b[39m\x1b>"

func joined(spans []ANSISpan) string {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

func TestParseANSINoControlLeak(t *testing.T) {
	got := joined(ParseANSI(realPrompt))
	if strings.ContainsRune(got, 0x1b) {
		t.Errorf("ESC byte leaked into rendered text: %q", got)
	}
	if strings.ContainsRune(got, '\b') {
		t.Errorf("backspace leaked into rendered text: %q", got)
	}
	if strings.Contains(got, "=") {
		t.Errorf("keypad sequence rendered as literal '=': %q", got)
	}
	if strings.Contains(got, ">") {
		t.Errorf("keypad sequence rendered as literal '>': %q", got)
	}
	if !strings.Contains(got, "ls") {
		t.Errorf("expected typed command 'ls' to survive, got %q", got)
	}
}

func TestParseANSIEmulatesBackspace(t *testing.T) {
	// Backspace moves the cursor; a following char overwrites at that position.
	if got := joined(ParseANSI("ab\bc")); got != "ac" {
		t.Errorf("overwrite after backspace wrong: got %q, want %q", got, "ac")
	}
	// Trailing backspaces only reposition the cursor and must not drop text.
	if got := joined(ParseANSI("ls\b\b")); got != "ls" {
		t.Errorf("trailing backspace dropped text: got %q, want %q", got, "ls")
	}
	// Leading backspace must not underflow.
	if got := joined(ParseANSI("\b\bxy")); got != "xy" {
		t.Errorf("leading backspace wrong: got %q, want %q", got, "xy")
	}
}

func TestParseANSIColorsAndBold(t *testing.T) {
	spans := ParseANSI("\x1b[1;32mPASS\x1b[0m ok \x1b[31mFAIL\x1b[0m")
	if len(spans) == 0 {
		t.Fatal("no spans")
	}
	if spans[0].Text != "PASS" || spans[0].Color != 32 || !spans[0].Bold {
		t.Errorf("first span wrong: %+v", spans[0])
	}
	var rest strings.Builder
	for _, s := range spans[1:] {
		rest.WriteString(s.Text)
	}
	if rest.String() != " ok FAIL" {
		t.Errorf("trailing text wrong: %q", rest.String())
	}
}

func TestSanitizeDropsOSCAndCSI(t *testing.T) {
	raw := "\x1b]0;window title\x07hello\x1b[2J\x1b[H world"
	if got := PlainText(raw); got != "hello world" {
		t.Errorf("got %q, want %q", got, "hello world")
	}
}

func TestPlainTextResolvesPrompt(t *testing.T) {
	got := PlainText(realPrompt)
	if strings.ContainsRune(got, 0x1b) || strings.ContainsRune(got, '\b') {
		t.Errorf("control chars in plain text: %q", got)
	}
	if !strings.Contains(got, "kodo") || !strings.Contains(got, "ls") {
		t.Errorf("expected prompt content, got %q", got)
	}
}

func TestSanitizeKeepsNewlinesAndTabs(t *testing.T) {
	if got := Sanitize("a\nb\tc", true); got != "a\nb\tc" {
		t.Errorf("got %q", got)
	}
}

func TestParseANSIUnterminatedCSI(t *testing.T) {
	// A truncated sequence must not panic or swallow earlier text.
	if got := joined(ParseANSI("ok\x1b[32")); got != "ok" {
		t.Errorf("got %q, want %q", got, "ok")
	}
}

func TestParseANSICarriageReturnAndZshPromptSP(t *testing.T) {
	// zsh PROMPT_SP emits inverted "%" + spaces + "\r \r" + CSI K before printing the real prompt!
	zshStartup := "\x1b[1m\x1b[7m%\x1b[27m\x1b[1m\x1b[0m           \r \r\x1b[0K\x1b[38;5;32mkodo\x1b[0m $ "
	got := PlainText(zshStartup)
	if strings.Contains(got, "%") {
		t.Fatalf("expected zsh PROMPT_SP '%%' marker overwritten by \\r + \\x1b[0K, got %q", got)
	}
	if got != "kodo $ " {
		t.Fatalf("expected clean 'kodo $ ', got %q", got)
	}
}
