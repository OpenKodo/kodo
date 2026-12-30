package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/OpenKodo/kodo/internal/agent"
	"github.com/OpenKodo/kodo/internal/config"
	kodoui "github.com/OpenKodo/kodo/internal/ui"
	"github.com/OpenKodo/kodo/internal/update"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	// Remove backups left by a previous self-update (including Windows DLLs).
	update.CleanupOld()

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "--version", "-v":
			attachParentConsole()
			fmt.Printf("kodo %s\n", update.DisplayVersion(update.Version))
			return
		case "update":
			attachParentConsole()
			os.Exit(runUpdate(os.Args[2:]))
		case "help", "--help", "-h":
			attachParentConsole()
			printUsage()
			return
		}
	}

	mygo.App.SetVersion(update.Version)

	cfg := config.Load()

	var win *mygo.Window
	engine := agent.NewEngine(cfg, func() {
		if win != nil {
			win.Invalidate()
		}
	})
	defer engine.CloseAll()
	appUI := kodoui.NewApp(engine)

	// Register deep-link URL schemes (openkodo://connect?code=... and kodo://connect?code=...)
	// so browser sign-in jumps directly back into Kodo and persists for 30 days!
	_ = mygo.App.RegisterURLScheme("openkodo")
	_ = mygo.App.RegisterURLScheme("kodo")
	mygo.App.OnOpenURL(func(rawURL string) {
		if engine.CompleteOpenKodoDeepLink(rawURL) && win != nil && !win.IsDestroyed() {
			win.Update(func() {
				win.Show()
				win.Focus()
			})
		}
	})

	mygo.App.WhenReady(func() {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:                "Kodo",
			Width:                1320,
			Height:               840,
			// 700 holds the 3-pane layout minimum (sidebar 216 + divider 1 + chat 480).
			// A larger minimum makes tiling compositors that ignore size hints
			// (e.g. Hyprland) stretch a wider surface into a narrower tile and squish the UI.
			MinWidth:             700,
			MinHeight:            620,
			StateKey:             "kodo-main-window",
			TitleBarStyle:        mygo.TitleBarHidden,
			TitleBarHeight:       44,
			TrafficLightPosition: &mygo.Point{X: 14, Y: 13},
			Content:              ui.View(appUI.Render),
		})
		appUI.AttachWindow(win)
		if cfg.AutoUpdate && !update.IsDevVersion(update.Version) {
			appUI.CheckForUpdates(true)
		}
		engine.RefreshQuota()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func printUsage() {
	fmt.Printf(`Kodo %s — Native GPU AI Agent IDE

Usage:
  kodo                       Launch the Kodo desktop app
  kodo update [--check]      Check GitHub Releases and install the latest version
  kodo version               Print the installed version
  kodo help                  Show this help
`, update.DisplayVersion(update.Version))
}

// runUpdate implements `kodo update [--check]`, pulling from the public
// OpenKodo/kodo GitHub Releases.
func runUpdate(args []string) int {
	checkOnly := false
	for _, arg := range args {
		switch strings.TrimSpace(arg) {
		case "--check", "-c":
			checkOnly = true
		case "--help", "-h":
			fmt.Println("Usage: kodo update [--check]")
			return 0
		default:
			fmt.Fprintf(os.Stderr, "kodo update: unknown flag %q\n", arg)
			return 2
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()

	client := update.NewClient()
	rel, newer, err := client.Check(ctx, update.Version)
	if errors.Is(err, update.ErrDevBuild) {
		if rel != nil {
			fmt.Printf("Kodo %s is a development build; skipping self-update (latest GitHub release: v%s).\n", update.DisplayVersion(update.Version), rel.Version())
		} else {
			fmt.Printf("Kodo %s is a development build; skipping self-update.\n", update.DisplayVersion(update.Version))
		}
		return 0
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "kodo update: %v\n", err)
		return 1
	}
	current := update.DisplayVersion(update.Version)
	if !newer {
		fmt.Printf("Kodo %s is up to date (latest GitHub release: v%s).\n", current, rel.Version())
		return 0
	}
	if checkOnly {
		if rel.HTMLURL != "" {
			fmt.Printf("Update available: %s -> v%s\n%s\n", current, rel.Version(), rel.HTMLURL)
		} else {
			fmt.Printf("Update available: %s -> v%s\n", current, rel.Version())
		}
		return 0
	}

	fmt.Printf("Updating Kodo %s -> v%s from GitHub Releases…\n", current, rel.Version())
	printedPct := -1
	printedProgress := false
	err = client.Install(ctx, rel, func(downloaded, total int64) {
		if total <= 0 {
			return
		}
		pct := int(downloaded * 100 / total)
		if pct == printedPct || (pct%10 != 0 && pct != 100) {
			return
		}
		printedPct = pct
		printedProgress = true
		fmt.Printf("\rDownloading… %3d%%", pct)
	})
	if printedProgress {
		fmt.Println()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "kodo update: %v\n", err)
		return 1
	}
	fmt.Printf("Installed Kodo v%s. Restart Kodo to use the new version.\n", rel.Version())
	return 0
}
