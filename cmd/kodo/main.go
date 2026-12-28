package main

import (
	"log"

	"github.com/OpenKodo/kodo/internal/agent"
	"github.com/OpenKodo/kodo/internal/config"
	kodoui "github.com/OpenKodo/kodo/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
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
			MinWidth:             960,
			MinHeight:            620,
			StateKey:             "kodo-main-window",
			TitleBarStyle:        mygo.TitleBarHidden,
			TitleBarHeight:       44,
			TrafficLightPosition: &mygo.Point{X: 14, Y: 13},
			Content:              ui.View(appUI.Render),
		})
		appUI.AttachWindow(win)
		engine.RefreshQuota()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
