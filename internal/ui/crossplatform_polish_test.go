package kodoui

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/OpenKodo/kodo/internal/agent"
	"github.com/OpenKodo/kodo/internal/config"
	"github.com/OpenKodo/kodo/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestOSAwareShortcutFormatting(t *testing.T) {
	if got := formatShortcutForOS("darwin", false, "K"); got != "⌘K" {
		t.Fatalf("darwin shortcut: want ⌘K, got %q", got)
	}
	if got := formatShortcutForOS("darwin", true, "B"); got != "⌘⌥B" {
		t.Fatalf("darwin alt shortcut: want ⌘⌥B, got %q", got)
	}
	if got := formatShortcutForOS("windows", false, "K"); got != "Ctrl+K" {
		t.Fatalf("windows shortcut: want Ctrl+K, got %q", got)
	}
	if got := formatShortcutForOS("windows", true, "C"); got != "Ctrl+Alt+C" {
		t.Fatalf("windows alt shortcut: want Ctrl+Alt+C, got %q", got)
	}
	if got := formatShortcutForOS("linux", false, "J"); got != "Ctrl+J" {
		t.Fatalf("linux shortcut: want Ctrl+J, got %q", got)
	}
	if got := kbdModEnterForOS("darwin"); got != "⌘ + Enter" {
		t.Fatalf("darwin enter shortcut: want ⌘ + Enter, got %q", got)
	}
	if got := kbdModEnterForOS("windows"); got != "Ctrl + Enter" {
		t.Fatalf("windows enter shortcut: want Ctrl + Enter, got %q", got)
	}
}

func TestTitleBarInsetAwareness(t *testing.T) {
	// macOS traffic lights reported dynamically by mygo
	macTB := ui.TitleBar{Height: 44, Left: 72, Right: 0, Bottom: 28}
	if got := titleBarLeftInsetFor(macTB, "darwin", 12, 76); got != 80 {
		t.Fatalf("macOS left inset: want 80 (72+8), got %.1f", got)
	}
	if got := titleBarRightInsetFor(macTB, 12); got != 12 {
		t.Fatalf("macOS right inset: want base 12, got %.1f", got)
	}
	if got := titleBarTopSpacerFor(macTB, "darwin"); got != 38 {
		t.Fatalf("macOS top spacer: want 38, got %.1f", got)
	}

	// Headless macOS fallback (zero TitleBar metrics in tests)
	if got := titleBarLeftInsetFor(ui.TitleBar{}, "darwin", 12, 76); got != 76 {
		t.Fatalf("macOS fallback left inset: want 76, got %.1f", got)
	}

	// Windows / Linux hidden-titlebar caption buttons on top-right
	winTB := ui.TitleBar{Height: 44, Left: 0, Right: 138, Bottom: 44}
	if got := titleBarLeftInsetFor(winTB, "windows", 12, 76); got != 12 {
		t.Fatalf("windows left inset: want base 12, got %.1f", got)
	}
	if got := titleBarRightInsetFor(winTB, 12); got != 148 {
		t.Fatalf("windows right inset: want 148 (138+10), got %.1f", got)
	}
	if got := titleBarTopSpacerFor(winTB, "windows"); got != 10 {
		t.Fatalf("windows top spacer: want 10, got %.1f", got)
	}
}

func TestRefinedCodeBlockHeaderAndPlatformShortcutsUI(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cfg := config.Default()
	engine := agent.NewEngine(cfg, nil)
	engine.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer engine.CloseAll()

	th := engine.ActiveThread()
	th.Turns = []*agent.Turn{
		{
			UserPrompt:    "Show a Go snippet and an SVG preview",
			Model:         "kodo-coder",
			TierLabel:     "Kodo Coder",
			Latency:       1200 * time.Millisecond,
			TTFT:          180 * time.Millisecond,
			LiveTPS:       145,
			PromptTokens:  12400,
			CachedTokens:  10800,
			OutputTokens:  180,
			AssistantText: "```Go\nfunc Ping() string { return \"ok\" }\n```\n\n```svg\n<svg viewBox=\"0 0 16 16\"><circle cx=\"8\" cy=\"8\" r=\"6\"/></svg>\n```",
		},
	}

	app := NewApp(engine)
	tt := ui.NewTester(app.Render, 1320, 840)
	tt.Frame()

	// Lowercase normalized language label + Copy + Preview controls in fenced code block header
	if !tt.HasText("go") || !tt.HasText("svg") || !tt.HasText("Preview") {
		t.Fatalf("expected refined fenced code block header with normalized language labels and Preview action")
	}

	// Command Palette renders OS-native shortcut labels
	app.CmdOpen = true
	tt.Frame()
	wantNew := kbdMod("N")
	if !tt.HasText(wantNew) {
		t.Fatalf("expected OS-native shortcut %q (GOOS=%s) in Command Palette", wantNew, runtime.GOOS)
	}
	app.CmdOpen = false

	// Settings General renders OS-native Send Message shortcut
	app.SettingsOpen = true
	app.SettingsSection = "general"
	tt.Frame()
	if !tt.HasText(kbdModEnter()) {
		t.Fatalf("expected %q in Settings -> General", kbdModEnter())
	}
	app.SettingsSection = "usage"
	tt.Frame()
	if !tt.HasText(kbdMod("K")) || !tt.HasText(kbdModAlt("B")) {
		t.Fatalf("expected OS-native shortcuts %q and %q in Settings -> Tokens & Shortcuts", kbdMod("K"), kbdModAlt("B"))
	}

	// Custom Auto-Compaction Threshold (40%–98%) reflects arbitrary config values and supports stepping & presets
	cfg.AutoCompactThreshold = 87
	app.SettingsSection = "router"
	tt.Frame()
	if app.CompactThresholdDraft != "87" {
		t.Fatalf("expected CompactThresholdDraft synced to custom config value 87, got %q", app.CompactThresholdDraft)
	}
	if err := tt.Click("+"); err != nil {
		t.Fatalf("failed clicking '+' stepper on Auto-Compaction Threshold: %v", err)
	}
	tt.Frame()
	if cfg.AutoCompactThreshold != 92 || app.CompactThresholdDraft != "92" {
		t.Fatalf("expected threshold stepped to 92, got cfg=%d draft=%q", cfg.AutoCompactThreshold, app.CompactThresholdDraft)
	}
	if err := tt.Click("50%"); err != nil {
		t.Fatalf("failed clicking '50%%' preset on Auto-Compaction Threshold: %v", err)
	}
	tt.Frame()
	if cfg.AutoCompactThreshold != 50 || app.CompactThresholdDraft != "50" {
		t.Fatalf("expected threshold updated to 50 via preset, got cfg=%d draft=%q", cfg.AutoCompactThreshold, app.CompactThresholdDraft)
	}
}

func TestWindowsCaptionButtonsNeverOverlapTopToolbars(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cfg := config.Default()
	engine := agent.NewEngine(cfg, nil)
	engine.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer engine.CloseAll()

	app := NewApp(engine)
	const winW = 1320
	const captionW = 138
	const maxAllowedRight = winW - captionW

	tt := ui.NewTester(app.Render, winW, 840)
	tt.SetTitleBar(ui.TitleBar{Height: 44, Left: 0, Right: captionW, Bottom: 44})

	// 1. Main Session Strip with Dock closed: rightmost dock launcher must stay left of Windows caption buttons.
	app.DockOpen = false
	tt.Frame()
	agentsBtn, ok := tt.Find("Agents Dock")
	if !ok {
		t.Fatal("expected Agents Dock launcher in top session strip")
	}
	if rightEdge := agentsBtn.X + agentsBtn.W; rightEdge > maxAllowedRight {
		t.Fatalf("top session strip overlapped Windows caption buttons: rightEdge=%.1f > %.1f", rightEdge, float32(maxAllowedRight))
	}

	// 2. Side-by-Side Workbench Dock open (even when set to minimum 340px width): Close Dock must stay clear of caption buttons.
	closeDockLabel := "Close Dock (" + kbdModAlt("B") + ")"
	app.DockWidth = 340
	app.OpenDock(DockChanges)
	tt.Frame()
	closeDockBtn, ok := tt.Find(closeDockLabel)
	if !ok {
		t.Fatalf("expected %q button in Workbench Dock header", closeDockLabel)
	}
	if rightEdge := closeDockBtn.X + closeDockBtn.W; rightEdge > maxAllowedRight {
		t.Fatalf("workbench dock header overlapped Windows caption buttons: rightEdge=%.1f > %.1f", rightEdge, float32(maxAllowedRight))
	}

	// 3. Maximized Workbench Dock: Close Dock must also stay clear of Windows caption buttons.
	app.DockMaximized = true
	tt.Frame()
	closeMaxBtn, ok := tt.Find(closeDockLabel)
	if !ok {
		t.Fatalf("expected %q button in maximized Workbench Dock header", closeDockLabel)
	}
	if rightEdge := closeMaxBtn.X + closeMaxBtn.W; rightEdge > maxAllowedRight {
		t.Fatalf("maximized workbench dock header overlapped Windows caption buttons: rightEdge=%.1f > %.1f", rightEdge, float32(maxAllowedRight))
	}
}

func TestNarrowTiledWindowDockAutoStacksWithoutOverflow(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cfg := config.Default()
	engine := agent.NewEngine(cfg, nil)
	engine.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer engine.CloseAll()

	app := NewApp(engine)
	closeDockLabel := "Close Dock (" + kbdModAlt("B") + ")"

	// 1. Hyprland 774x938 half-screen Wayland tile (#19 / #20): opening Dock must auto-stack cleanly without off-screen overflow.
	ttLinux := ui.NewTester(app.Render, 774, 938)
	app.OpenDock(DockChanges)
	ttLinux.Frame()
	closeBtn, ok := ttLinux.Find(closeDockLabel)
	if !ok || closeBtn.W <= 0 {
		t.Fatalf("expected visible %q button in 774px tiled Dock header, got ok=%v rect=%+v", closeDockLabel, ok, closeBtn)
	}
	if rightEdge := closeBtn.X + closeBtn.W; rightEdge > 774 {
		t.Fatalf("774px tiled Dock Close button overflowed window right edge: %.1f > 774", rightEdge)
	}
	if err := ttLinux.Click(closeDockLabel); err != nil {
		t.Fatalf("failed clicking %q in 774px tiled window: %v", closeDockLabel, err)
	}
	ttLinux.Frame()
	if app.DockOpen {
		t.Fatal("expected DockOpen=false after clicking Close Dock in 774px tiled window")
	}

	// 2. Minimum 700x620 window on Windows with 138px caption buttons: Close Dock must stay <= 562px.
	ttWin := ui.NewTester(app.Render, 700, 620)
	ttWin.SetTitleBar(ui.TitleBar{Height: 44, Left: 0, Right: 138, Bottom: 44})
	app.OpenDock(DockTerminal)
	ttWin.Frame()
	closeWinBtn, ok := ttWin.Find(closeDockLabel)
	if !ok || closeWinBtn.W <= 0 {
		t.Fatalf("expected visible %q button in 700px Windows Dock header, got ok=%v rect=%+v", closeDockLabel, ok, closeWinBtn)
	}
	if rightEdge := closeWinBtn.X + closeWinBtn.W; rightEdge > 700-138 {
		t.Fatalf("700px Windows Dock Close button overlapped caption buttons: %.1f > 562", rightEdge)
	}
}
