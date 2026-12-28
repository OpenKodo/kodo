package agent

import (
	"strings"
	"testing"

	"github.com/OpenKodo/kodo/internal/config"
	"github.com/OpenKodo/kodo/internal/gateway"
)

func TestLanguageAwareSystemPromptAndSync(t *testing.T) {
	cfg := config.Default()
	cfg.UI.Language = "en"
	e := &Engine{Config: cfg}
	if got := e.systemPrompt(); got != frozenSystemPrompt {
		t.Fatalf("expected frozen prompt for English, got %q", got)
	}
	if got := e.subagentLanguageInstruction(); got != "" {
		t.Fatalf("expected no sub-agent language instruction for English, got %q", got)
	}

	cfg.UI.Language = "tr"
	got := e.systemPrompt()
	if !strings.HasPrefix(got, frozenSystemPrompt) {
		t.Fatalf("Turkish prompt must keep the frozen prefix intact")
	}
	if !strings.Contains(got, "Turkish language policy") {
		t.Fatalf("expected Turkish language policy in system prompt")
	}
	if !strings.Contains(e.subagentLanguageInstruction(), "Türkçe") {
		t.Fatalf("expected Turkish instruction for sub-agents")
	}

	th := &Thread{Messages: []gateway.Message{{Role: "system", Content: frozenSystemPrompt}}}
	e.syncSystemPromptLocked(th)
	if th.Messages[0].Content != got {
		t.Fatalf("expected thread system message synced to Turkish prompt")
	}

	cfg.UI.Language = "en"
	e.syncSystemPromptLocked(th)
	if th.Messages[0].Content != frozenSystemPrompt {
		t.Fatalf("expected thread system message synced back to English prompt")
	}
}
