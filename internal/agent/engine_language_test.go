package agent

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpenKodo/kodo/internal/config"
	"github.com/OpenKodo/kodo/internal/gateway"
	"github.com/OpenKodo/kodo/internal/store"
)

func TestIndonesianSystemPromptImmutabilityAndCacheKey(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ws := t.TempDir()
	cfg := config.Default()
	cfg.Workspace = ws
	cfg.UI.Language = "en"

	e := NewEngine(cfg, nil)
	e.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer e.CloseAll()

	th := e.ActiveThread()
	enKey := th.CacheKey
	if strings.Contains(th.Messages[0].Content, "Bahasa Indonesia") {
		t.Fatal("English thread should not contain Bahasa Indonesia directive")
	}

	// Empty thread updates Messages[0] and CacheKey deterministically when language changes before Turn 1.
	e.Config.UI.Language = "id"
	e.SaveConfig()
	if !strings.Contains(th.Messages[0].Content, "Bahasa Indonesia") {
		t.Fatalf("expected empty thread system prompt to include Bahasa Indonesia directive, got %q", th.Messages[0].Content)
	}
	if th.CacheKey == enKey {
		t.Fatal("expected CacheKey to change when initial system prompt language changes")
	}
	idPrompt := th.Messages[0].Content
	idKey := th.CacheKey

	// Once a thread has turns, switching UI language must NOT mutate Messages[0] or CacheKey.
	th.Turns = append(th.Turns, &Turn{UserPrompt: "Halo"})
	th.Messages = append(th.Messages, gateway.Message{Role: "user", Content: "Halo"})
	e.Config.UI.Language = "en"
	e.SaveConfig()
	if th.Messages[0].Content != idPrompt {
		t.Fatal("active thread Messages[0] must remain immutable after language switch")
	}
	if th.CacheKey != idKey {
		t.Fatal("active thread CacheKey must remain immutable after language switch")
	}

	// New threads created while UI.Language == "id" initialize with the Indonesian prompt and distinct CacheKey.
	e.Config.UI.Language = "id"
	nt := e.NewThreadInWorkspace("ID Thread", ws, false)
	if !strings.Contains(nt.Messages[0].Content, "Bahasa Indonesia") {
		t.Fatalf("expected new Indonesian thread to contain directive, got %q", nt.Messages[0].Content)
	}
	if nt.CacheKey == computeCacheKey(nt.ID, frozenSystemPrompt) {
		t.Fatal("expected Indonesian thread CacheKey to differ from English frozenSystemPrompt key")
	}
}
