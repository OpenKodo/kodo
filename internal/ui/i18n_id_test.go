package kodoui

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/OpenKodo/kodo/internal/agent"
	"github.com/OpenKodo/kodo/internal/config"
	"github.com/OpenKodo/kodo/internal/store"
	"github.com/egoist/mygo/ui"
)

var printfVerbRe = regexp.MustCompile(`%%|%[-+# 0]*[0-9]*(?:\.[0-9]+)?[bcdeEfFgGoOpqstvxX]`)

func TestIndonesianLocalizationCoverageAndFormatVerbs(t *testing.T) {
	if len(indonesianUI) == 0 {
		t.Fatal("indonesianUI dictionary must not be empty")
	}
	for en, id := range indonesianUI {
		if strings.TrimSpace(id) == "" {
			t.Fatalf("empty Bahasa Indonesia translation for %q", en)
		}
		wantVerbs := printfVerbRe.FindAllString(en, -1)
		gotVerbs := printfVerbRe.FindAllString(id, -1)
		if !slices.Equal(wantVerbs, gotVerbs) {
			t.Fatalf("printf verbs mismatch for %q: want=%v got=%v (%q)", en, wantVerbs, gotVerbs, id)
		}
	}

	for _, sec := range settingsSections {
		if strings.TrimSpace(sec.LabelZH) == "" {
			t.Fatalf("missing zh label for settings section %q", sec.ID)
		}
		if id, ok := indonesianUI[sec.Label]; !ok || strings.TrimSpace(id) == "" {
			t.Fatalf("missing Bahasa Indonesia label for settings section %q", sec.Label)
		}
	}

	styles := contextCategoryStyles(false)
	for cat, st := range styles {
		if strings.TrimSpace(st.LabelZH) == "" {
			t.Fatalf("missing zh label for context category %q", cat)
		}
		if id, ok := indonesianUI[st.Label]; !ok || strings.TrimSpace(id) == "" {
			t.Fatalf("missing Bahasa Indonesia label for context category %q", st.Label)
		}
	}
}

func TestIndonesianLiveUISwitchAndChinesePreservation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cfg := config.Default()
	cfg.Workspace = t.TempDir()
	engine := agent.NewEngine(cfg, nil)
	engine.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer engine.CloseAll()

	th := engine.ActiveThread()
	th.Turns = nil
	th.Messages = nil

	app := NewApp(engine)
	tt := ui.NewTester(app.Render, 1360, 840)
	tt.Frame()

	// Switch to Bahasa Indonesia via Settings -> General
	app.SettingsOpen = true
	app.SettingsSection = "general"
	tt.Frame()
	if err := tt.Click("Bahasa Indonesia"); err != nil {
		t.Fatalf("failed clicking Bahasa Indonesia segment: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Umum") || !tt.HasText("Penyedia & Model") || !tt.HasText("Pintasan Kirim Pesan") {
		t.Fatal("expected Settings UI to switch to Bahasa Indonesia live")
	}
	app.SettingsOpen = false
	tt.Frame()
	if !tt.HasText("Mau mulai dari mana?") {
		t.Fatal("expected Home Hero heading to render in Bahasa Indonesia")
	}

	// Verify dynamic format helpers preserve en, zh, and id independently
	if got := app.trf("Archived (%d)", "已归档 (%d)", 3); got != "Diarsipkan (3)" {
		t.Fatalf("expected Indonesian trf output, got %q", got)
	}
	if got := app.tr3("Prepared prompt with a.png", "已将生成素材带入对话输入框", "Prompt disiapkan dengan a.png"); got != "Prompt disiapkan dengan a.png" {
		t.Fatalf("expected Indonesian tr3 output, got %q", got)
	}

	// Ensure Simplified Chinese remains completely intact
	app.SettingsOpen = true
	app.SettingsSection = "general"
	tt.Frame()
	if err := tt.Click("简体中文"); err != nil {
		t.Fatalf("failed clicking 简体中文 segment: %v", err)
	}
	tt.Frame()
	if !tt.HasText("通用设置") || !tt.HasText("模型与供应商") {
		t.Fatal("expected Simplified Chinese Settings UI to remain intact")
	}
	if got := app.trf("Archived (%d)", "已归档 (%d)", 3); got != "已归档 (3)" {
		t.Fatalf("expected Chinese trf output, got %q", got)
	}
	if got := app.tr3("Prepared prompt with a.png", "已将生成素材带入对话输入框", "Prompt disiapkan dengan a.png"); got != "已将生成素材带入对话输入框" {
		t.Fatalf("expected Chinese tr3 output, got %q", got)
	}
	app.SettingsOpen = false
	tt.Frame()
	if !tt.HasText("今天想构建或修复什么？") {
		t.Fatal("expected Home Hero heading to remain intact in Simplified Chinese")
	}
}
