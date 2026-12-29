package kodoui

import (
	"context"
	"errors"
	"time"

	"github.com/OpenKodo/kodo/internal/update"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// CheckForUpdates checks GitHub Releases for a newer Kodo version in the
// background. When autoInstall is true, a newer release is downloaded,
// checksum-verified, and installed automatically; the user restarts Kodo to
// apply it. Returns true if a check started. Safe to call from the UI thread.
func (a *App) CheckForUpdates(autoInstall bool) bool {
	if a.UpdatePhase == "checking" || a.UpdatePhase == "downloading" {
		return false
	}
	if autoInstall && update.IsDevVersion(update.Version) {
		return false
	}
	client := a.UpdateClient
	if client == nil {
		client = update.NewClient()
		a.UpdateClient = client
	}
	effectiveCurrent := update.Version
	if a.UpdateInstalled != "" && (update.IsDevVersion(effectiveCurrent) || update.CompareVersions(a.UpdateInstalled, effectiveCurrent) > 0) {
		effectiveCurrent = a.UpdateInstalled
	}
	hadInstalled := a.UpdateInstalled != ""
	a.UpdatePhase = "checking"
	a.UpdateError = ""
	a.UpdateProgress = 0
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		rel, newer, err := client.Check(ctx, effectiveCurrent)
		if errors.Is(err, update.ErrDevBuild) {
			a.DispatchUI(func() {
				if rel != nil {
					a.UpdateRelease = rel
					a.UpdateReleaseURL = rel.HTMLURL
				}
				if hadInstalled {
					a.UpdatePhase = "installed"
					return
				}
				a.UpdatePhase = "dev"
			})
			return
		}
		if err != nil {
			a.DispatchUI(func() {
				if hadInstalled {
					a.UpdatePhase = "installed"
					a.UpdateError = err.Error()
					return
				}
				a.UpdatePhase = "error"
				a.UpdateError = err.Error()
			})
			return
		}
		if !newer {
			a.DispatchUI(func() {
				if rel != nil {
					a.UpdateRelease = rel
					a.UpdateReleaseURL = rel.HTMLURL
				}
				if hadInstalled {
					a.UpdatePhase = "installed"
					return
				}
				a.UpdatePhase = "uptodate"
			})
			return
		}
		a.DispatchUI(func() {
			a.UpdateRelease = rel
			a.UpdateLatest = rel.Version()
			a.UpdateReleaseURL = rel.HTMLURL
			a.UpdatePhase = "available"
			if autoInstall {
				a.installUpdate(true)
				return
			}
			a.PendingToast = a.trf("Kodo v%s is available", "发现新版本 Kodo v%s", rel.Version())
		})
	}()
	return true
}

// InstallUpdate downloads and installs the checked release in the background.
// It installs over the current executable (or stages a macOS bundle swap for
// exit); the new version runs after restart.
func (a *App) InstallUpdate() {
	a.installUpdate(false)
}

func (a *App) installUpdate(silent bool) {
	if a.UpdatePhase == "downloading" || a.UpdatePhase == "checking" {
		return
	}
	rel := a.UpdateRelease
	if rel == nil {
		return
	}
	client := a.UpdateClient
	if client == nil {
		client = update.NewClient()
		a.UpdateClient = client
	}
	version := rel.Version()
	a.UpdateLatest = version
	a.UpdatePhase = "downloading"
	a.UpdateProgress = 0
	a.UpdateError = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		lastPct := -1
		err := client.InstallGUI(ctx, rel, func(downloaded, total int64) {
			if total <= 0 {
				return
			}
			pct := int(downloaded * 100 / total)
			if pct == lastPct {
				return
			}
			lastPct = pct
			a.DispatchUI(func() {
				if a.UpdatePhase == "downloading" {
					a.UpdateProgress = pct
				}
			})
		})
		a.DispatchUI(func() {
			if err != nil {
				a.UpdatePhase = "error"
				a.UpdateError = err.Error()
				if !silent {
					a.PendingToast = a.tr("Update failed: ", "更新失败：") + err.Error()
				}
				return
			}
			a.UpdatePhase = "installed"
			a.UpdateInstalled = version
			a.UpdateProgress = 100
			a.PendingToast = a.trf("Kodo v%s installed — restart to apply", "已安装 Kodo v%s，请重启应用以生效", version)
		})
	}()
}

// RestartToApplyUpdate relaunches Kodo after an update has been installed.
// On macOS app bundles with a deferred swap helper, Quit lets the helper swap
// the bundle cleanly and reopen Kodo. In headless tests (no window), it is a no-op.
func (a *App) RestartToApplyUpdate() {
	if a.UpdatePhase != "installed" {
		return
	}
	if a.win == nil || a.win.IsDestroyed() {
		return
	}
	if update.PrepareStagedRelaunch() {
		mygo.App.Quit()
		return
	}
	mygo.App.Relaunch()
}

// updateStatus returns the localized title and description for the current
// update phase, shown in Settings → General → Updates.
func (a *App) updateStatus() (title, desc string) {
	switch a.UpdatePhase {
	case "checking":
		return a.tr("Checking for updates…", "正在检查更新…"),
			a.tr("Contacting GitHub Releases (OpenKodo/kodo).", "正在连接 GitHub Releases（OpenKodo/kodo）。")
	case "dev":
		return a.tr("Development build", "开发构建"),
			a.tr("Automatic updates are disabled for local builds.", "本地开发构建已禁用自动更新。")
	case "uptodate":
		return a.tr("Kodo is up to date", "已是最新版本"),
			a.trf("%s is the latest GitHub release.", "%s 已是 GitHub 上的最新版本。", update.DisplayVersion(update.Version))
	case "available":
		return a.trf("Update available: v%s", "发现新版本：v%s", a.UpdateLatest),
			a.tr("Downloaded from GitHub Releases (OpenKodo/kodo) when installed.", "安装时将从 GitHub Releases（OpenKodo/kodo）下载。")
	case "downloading":
		if a.UpdateProgress >= 100 {
			return a.trf("Downloading v%s… %d%%", "正在下载 v%s… %d%%", a.UpdateLatest, a.UpdateProgress),
				a.tr("Verifying SHA-256 checksum and installing…", "正在校验 SHA-256 校验值并安装…")
		}
		if a.UpdateProgress > 0 {
			return a.trf("Downloading v%s… %d%%", "正在下载 v%s… %d%%", a.UpdateLatest, a.UpdateProgress),
				a.tr("Downloading release archive from GitHub Releases…", "正在从 GitHub Releases 下载发布包…")
		}
		return a.trf("Downloading v%s…", "正在下载 v%s…", a.UpdateLatest),
			a.tr("Downloading release archive from GitHub Releases…", "正在从 GitHub Releases 下载发布包…")
	case "installed":
		return a.trf("v%s installed", "已安装 v%s", a.UpdateInstalled),
			a.tr("Restart Kodo to use the new version.", "重启 Kodo 以使用新版本。")
	case "error":
		return a.tr("Update failed", "更新失败"),
			a.UpdateError
	default:
		return a.tr("Not checked yet", "尚未检查"),
			a.tr("Updates come from GitHub Releases (OpenKodo/kodo).", "更新来源于 GitHub Releases（OpenKodo/kodo）。")
	}
}

// renderSettingsUpdates renders the Updates group in Settings → General.
func (a *App) renderSettingsUpdates(c *ui.Context, p Palette) {
	cfg := a.Engine.Config
	statusTitle, statusDesc := a.updateStatus()

	settingsGroup(c, p, a.tr("Updates", "软件更新"),
		a.tr("Kodo updates itself from GitHub Releases (OpenKodo/kodo).", "Kodo 通过 GitHub Releases（OpenKodo/kodo）自动更新。"),
		func() {
			settingsRow(c, p, a.tr("Kodo Version", "Kodo 版本"),
				a.tr("Current installed version.", "当前已安装的版本。"), false, func() {
					ui.Text(c, update.DisplayVersion(update.Version)).Font(monoFont).FontSize(12).FontWeight(600).TextColor(p.MutedForeground)
				})
			settingsRow(c, p, a.tr("Automatic Updates", "自动更新"),
				a.tr("Check GitHub Releases on launch and install newer versions in the background.", "启动时检查 GitHub Releases，并在后台自动安装新版本。"),
				false, func() {
					cur := "off"
					if cfg.AutoUpdate {
						cur = "on"
					}
					segmentedControl(c, p, []segmentOption{
						{ID: "on", Label: a.tr("On", "开启")},
						{ID: "off", Label: a.tr("Off", "关闭")},
					}, cur, func(v string) {
						cfg.AutoUpdate = v == "on"
						a.Engine.SaveConfig()
						if cfg.AutoUpdate && a.UpdatePhase != "installed" && a.UpdatePhase != "downloading" && a.UpdatePhase != "checking" {
							a.CheckForUpdates(true)
						}
					})
				})
			settingsRow(c, p, statusTitle, statusDesc, true, func() {
				busy := a.UpdatePhase == "checking" || a.UpdatePhase == "downloading"
				checkLabel := a.tr("Check Now", "立即检查")
				if a.UpdatePhase == "checking" {
					checkLabel = a.tr("Checking…", "检查中…")
				} else if a.UpdatePhase == "downloading" {
					checkLabel = a.tr("Downloading…", "下载中…")
				}
				if busy {
					btn := ghostBtn(c, p, checkLabel)
					btn.Cursor(ui.CursorDefault).Opacity(0.6)
				} else if secondaryBtn(c, p, checkLabel).Clicked() {
					a.CheckForUpdates(false)
				}
				if a.UpdatePhase == "available" && a.UpdateRelease != nil {
					if primaryBtn(c, p, a.trf("Install v%s", "安装 v%s", a.UpdateLatest)).Clicked() {
						a.InstallUpdate()
					}
				}
				if a.UpdatePhase == "installed" {
					if primaryBtn(c, p, a.tr("Restart to Apply", "重启以应用")).Clicked() {
						a.RestartToApplyUpdate()
					}
				}
				if a.UpdateReleaseURL != "" && (a.UpdatePhase == "available" || a.UpdatePhase == "installed" || a.UpdatePhase == "uptodate") {
					if secondaryBtn(c, p, a.tr("Release Notes", "发布说明")).Clicked() {
						a.OpenExternalBrowser(c, a.UpdateReleaseURL)
					}
				}
			})
		})
}
