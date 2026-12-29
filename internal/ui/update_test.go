package kodoui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OpenKodo/kodo/internal/agent"
	"github.com/OpenKodo/kodo/internal/config"
	"github.com/OpenKodo/kodo/internal/update"
	"github.com/egoist/mygo/ui"
)

func setUpdateVersion(t *testing.T, v string) {
	t.Helper()
	prev := update.Version
	update.Version = v
	t.Cleanup(func() { update.Version = prev })
}

func TestUpdateSettingsAndPalette(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	setUpdateVersion(t, "0.5.1")

	var apiHits atomic.Int32
	var apiServed atomic.Bool
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiHits.Add(1)
		<-release
		apiServed.Store(true)
		rel := update.Release{
			TagName: "v0.5.1",
			HTMLURL: "https://github.com/OpenKodo/kodo/releases/tag/v0.5.1",
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rel)
	}))
	defer srv.Close()
	defer unblock()

	cfg := config.Default()
	if !cfg.AutoUpdate {
		t.Fatal("expected AutoUpdate enabled by default")
	}
	done := make(chan struct{}, 8)
	engine := agent.NewEngine(cfg, func() {
		if !apiServed.Load() {
			return
		}
		select {
		case done <- struct{}{}:
		default:
		}
	})
	defer engine.CloseAll()
	app := NewApp(engine)
	app.UpdateClient = &update.Client{HTTP: srv.Client(), APIBase: srv.URL}
	tt := ui.NewTester(app.Render, 1400, 1400)

	app.SettingsOpen = true
	app.SettingsSection = "general"
	tt.Frame()
	if !tt.HasText("Kodo Version") || !tt.HasText("v0.5.1") {
		t.Fatal("expected Updates section to show current version v0.5.1")
	}
	if !tt.HasText("Automatic Updates") || !tt.HasText("Check Now") {
		t.Fatal("expected Updates section controls to render")
	}

	// Turning automatic updates off persists to config, and back on triggers
	// the injected loopback client (never live GitHub or os.Executable).
	if err := tt.Click("Off"); err != nil {
		t.Fatalf("click Off: %v", err)
	}
	tt.Frame()
	if engine.Config.AutoUpdate {
		t.Fatal("expected AutoUpdate false after clicking Off")
	}
	if err := tt.Click("On"); err != nil {
		unblock()
		t.Fatalf("click On: %v", err)
	}
	unblock()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for background update check")
	}
	tt.Frame()
	if !engine.Config.AutoUpdate {
		t.Fatal("expected AutoUpdate true after clicking On")
	}
	if apiHits.Load() == 0 {
		t.Fatal("expected local mock update server to be called")
	}
	if app.UpdatePhase != "uptodate" {
		t.Fatalf("UpdatePhase = %q, want uptodate", app.UpdatePhase)
	}

	// Available release renders install action.
	app.UpdatePhase = "available"
	app.UpdateLatest = "9.9.9"
	app.UpdateRelease = &update.Release{TagName: "v9.9.9"}
	app.UpdateReleaseURL = "https://github.com/OpenKodo/kodo/releases/tag/v9.9.9"
	tt.Frame()
	if !tt.HasText("Update available: v9.9.9") || !tt.HasText("Install v9.9.9") {
		t.Fatal("expected available update state and Install button")
	}

	// Installed release renders restart action.
	app.UpdatePhase = "installed"
	app.UpdateInstalled = "9.9.9"
	tt.Frame()
	if !tt.HasText("v9.9.9 installed") || !tt.HasText("Restart to Apply") {
		t.Fatal("expected installed update state and Restart button")
	}

	// Error state surfaces the failure reason.
	app.UpdatePhase = "error"
	app.UpdateError = "github unreachable"
	tt.Frame()
	if !tt.HasText("Update failed") || !tt.HasText("github unreachable") {
		t.Fatal("expected update error state to render")
	}

	// Palette exposes update actions for the current phase.
	app.SettingsOpen = false
	app.CmdOpen = true
	app.UpdatePhase = "installed"
	tt.Frame()
	if !tt.HasText("Check for Updates") {
		t.Fatal("expected palette Check for Updates action")
	}
	if !tt.HasText("Restart to Apply Update v9.9.9") {
		t.Fatal("expected palette restart-to-apply action when an update is installed")
	}
	app.UpdatePhase = "available"
	tt.Frame()
	if !tt.HasText("Install Kodo Update v9.9.9") {
		t.Fatal("expected palette install action when an update is available")
	}
}

func TestUpdateRecheckPreservesInstalledState(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	setUpdateVersion(t, "0.5.1")

	var apiServed atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiServed.Store(true)
		rel := update.Release{
			TagName: "v0.6.0",
			HTMLURL: "https://github.com/OpenKodo/kodo/releases/tag/v0.6.0",
			Assets: []update.Asset{
				{Name: "kodo-0.6.0-linux-amd64.tar.gz", DownloadURL: "https://example.com/a.tar.gz"},
				{Name: "kodo-0.6.0-linux-arm64.tar.gz", DownloadURL: "https://example.com/b.tar.gz"},
				{Name: "Kodo-0.6.0-macos-arm64.zip", DownloadURL: "https://example.com/c.zip"},
				{Name: "Kodo-0.6.0-macos-amd64.zip", DownloadURL: "https://example.com/d.zip"},
				{Name: "kodo-0.6.0-windows-amd64.zip", DownloadURL: "https://example.com/e.zip"},
				{Name: "kodo-0.6.0-windows-arm64.zip", DownloadURL: "https://example.com/f.zip"},
				{Name: update.ChecksumAssetName, DownloadURL: "https://example.com/sums.txt"},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rel)
	}))
	defer srv.Close()

	done := make(chan struct{}, 8)
	engine := agent.NewEngine(config.Default(), func() {
		if !apiServed.Load() {
			return
		}
		select {
		case done <- struct{}{}:
		default:
		}
	})
	defer engine.CloseAll()
	app := NewApp(engine)
	app.UpdateClient = &update.Client{HTTP: srv.Client(), APIBase: srv.URL}
	app.UpdatePhase = "installed"
	app.UpdateInstalled = "0.6.0"

	if !app.CheckForUpdates(false) {
		t.Fatal("expected manual re-check to start")
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for re-check")
	}
	if app.UpdatePhase != "installed" {
		t.Fatalf("UpdatePhase = %q after re-check, want installed", app.UpdatePhase)
	}
	tt := ui.NewTester(app.Render, 1400, 1400)
	app.SettingsOpen = true
	app.SettingsSection = "general"
	tt.Frame()
	if !tt.HasText("Restart to Apply") {
		t.Fatal("expected Restart to Apply button preserved after re-check")
	}
}

func TestUpdateDevBuildSkipsAutoCheck(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	setUpdateVersion(t, "dev")

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "should not be called", http.StatusInternalServerError)
	}))
	defer srv.Close()

	engine := agent.NewEngine(config.Default(), nil)
	defer engine.CloseAll()
	app := NewApp(engine)
	app.UpdateClient = &update.Client{HTTP: srv.Client(), APIBase: srv.URL}

	if app.CheckForUpdates(true) {
		t.Fatal("expected CheckForUpdates(true) to return false for dev build")
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP requests for dev build auto-check, got %d", hits.Load())
	}
}

func TestUpdateIndonesianLocalization(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	setUpdateVersion(t, "0.5.1")

	cfg := config.Default()
	cfg.UI.Language = "id"
	engine := agent.NewEngine(cfg, nil)
	defer engine.CloseAll()
	app := NewApp(engine)
	app.SettingsOpen = true
	app.SettingsSection = "general"
	app.UpdatePhase = "installed"
	app.UpdateInstalled = "0.6.0"

	tt := ui.NewTester(app.Render, 1400, 1400)
	tt.Frame()
	if !tt.HasText("Versi Kodo") || !tt.HasText("Pembaruan Otomatis") || !tt.HasText("Mulai Ulang untuk Menerapkan") {
		t.Fatal("expected Bahasa Indonesia labels in Settings > General > Updates")
	}
	if !tt.HasText("v0.6.0 terpasang") {
		t.Fatal("expected formatted Bahasa Indonesia installed status")
	}
}
