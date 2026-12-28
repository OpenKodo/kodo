package kodoui

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/OpenKodo/kodo/internal/tools"
	"github.com/egoist/mygo/ui"
)

type paletteItem struct {
	Category string
	Title    string
	Meta     string
	Shortcut string
	Icon     *ui.SVG
	Action   func()
}

func (a *App) buildPaletteItems(c *ui.Context) []paletteItem {
	t := a.Engine.ActiveThread()
	ws := a.Engine.Config.Workspace
	if t != nil && t.Workspace != "" {
		ws = t.Workspace
	}
	q := strings.ToLower(strings.TrimSpace(a.CmdQuery))
	matches := func(texts ...string) bool {
		if q == "" {
			return true
		}
		for _, s := range texts {
			if strings.Contains(strings.ToLower(s), q) {
				return true
			}
		}
		return false
	}

	var items []paletteItem

	// 1. QUICK ACTIONS (Concise command palette titles so right-aligned shortcut keycaps form a clean column)
	qCat := a.tr("QUICK ACTIONS", "快捷操作")
	actions := []paletteItem{
		{Category: qCat, Title: a.tr("New Session…", "新建会话…"), Shortcut: "⌘N", Icon: IconPlus, Action: func() {
			a.NewSessionSSH = false
			a.NewSessionOpen = true
		}},
		{Category: qCat, Title: a.tr("Open Local Project Folder…", "打开本地项目文件夹…"), Icon: IconFolder, Action: func() {
			a.PickDirectoryNative(a.tr("Open Project Folder", "打开项目文件夹"), ws, func(chosen string) {
				nt := a.Engine.NewThreadInWorkspace("New Session", chosen, a.Engine.Config.AutoWorktree)
				a.NavigateToThread(nt.ID)
				a.PendingToast = a.tr("Opened ", "已打开 ") + filepath.Base(chosen)
			})
		}},
		{Category: qCat, Title: a.tr("New Isolated Git Worktree", "新建隔离 Git Worktree 会话"), Icon: IconGitBranch, Action: func() {
			nt := a.Engine.NewThread(a.tl("Parallel Worktree", "Paralel Çalışma Ağacı"), true)
			a.NavigateToThread(nt.ID)
			c.Toast(a.tl("Spawned worktree ", "Çalışma ağacı başlatıldı: ") + nt.Branch)
		}},
		{Category: qCat, Title: a.tr("Toggle Changes Diff", "切换代码变更对比面板"), Shortcut: "⌘D", Icon: IconGitDiff, Action: func() {
			a.ToggleDock(DockChanges)
		}},
		{Category: qCat, Title: a.tr("Open Git Stage & Commit", "打开 Git 暂存与提交面板"), Icon: IconGitCommit, Action: func() {
			a.OpenDock(DockCommit)
		}},
		{Category: qCat, Title: a.tr("Toggle Interactive Terminal", "切换交互式终端面板"), Shortcut: "⌘J", Icon: IconTerminal, Action: func() {
			a.ToggleDock(DockTerminal)
		}},
		{Category: qCat, Title: a.tr("Inspect & Prune Context Window", "查看并定点清理上下文窗口"), Shortcut: "⌘⌥C", Icon: IconContext, Action: func() {
			a.OpenDock(DockContext)
		}},
		{Category: qCat, Title: a.tr("Open AI Image & Video Media Studio", "打开图像与视频生成媒体工坊"), Icon: IconVideo, Action: func() {
			a.PreviewMode = "media"
			a.OpenDock(DockPreview)
		}},
		{Category: qCat, Title: a.tr("Open File Explorer", "打开工作区文件管理器"), Icon: IconFolder, Action: func() {
			a.OpenDock(DockFiles)
		}},
		{Category: qCat, Title: a.tr("Open Web & Artifact Preview", "打开网页与产物预览"), Icon: IconGlobe, Action: func() {
			a.OpenDock(DockPreview)
		}},
		{Category: qCat, Title: a.tr("Sync Live /models Catalog", "同步接口最新 /models 模型列表"), Icon: IconRefresh, Action: func() {
			a.Engine.SyncAllProviderModels()
			c.Toast(a.tr("Syncing /models across enabled providers…", "正在同步各供应商 /models 模型列表…"))
		}},
		{Category: qCat, Title: a.tr("Compact Conversation Context", "压缩当前对话上下文"), Icon: IconBolt, Action: func() {
			if t != nil {
				a.Engine.CompactThread(t.ID)
				c.Toast(a.tr("Compacting context…", "正在压缩上下文…"))
			}
		}},
		{Category: qCat, Title: a.tr("Toggle Light / Dark Theme", "切换浅色 / 深色主题"), Icon: IconSun, Action: func() {
			a.Dark = !a.Dark
			a.Engine.Config.DarkTheme = a.Dark
			a.Engine.SaveConfig()
		}},
	}
	if !a.Engine.Config.IsOpenKodoSignedIn() {
		actions = append([]paletteItem{{
			Category: qCat,
			Title:    a.tr("Sign in with OpenKodo (30-Day Browser Login)", "一键登录 OpenKodo（浏览器授权 30 天有效）"),
			Icon:     IconKey,
			Action: func() {
				a.StartOpenKodoSignIn(c)
			},
		}}, actions...)
	}
	for _, act := range actions {
		if matches(act.Title, act.Meta, act.Category) {
			items = append(items, act)
		}
	}

	// 2. MODELS & PROVIDERS (All enabled providers & models!)
	for _, g := range a.Engine.Config.EnabledProviderGroups() {
		prov := g.Provider
		for _, m := range g.Models {
			ref := prov.ID + ":" + m.ID
			mName := m.Name
			pName := prov.Name
			if !matches(mName, m.ID, pName, "model") {
				continue
			}
			items = append(items, paletteItem{
				Category: a.tl("MODELS", "MODELLER"),
				Title:    a.tl("Switch Model → ", "Model Değiştir → ") + mName,
				Meta:     pName,
				Icon:     IconCpu,
				Action: func() {
					tid := ""
					if t != nil {
						tid = t.ID
					}
					a.Engine.SetThreadModelOverride(tid, ref)
					c.Toast(a.tl("Model: ", "Model: ") + mName)
				},
			})
		}
	}

	// 3. SESSIONS
	a.Engine.Snapshot(func() {
		for _, th := range a.Engine.Threads {
			if th.Archived {
				continue
			}
			threadID := th.ID
			title := th.Title
			br := th.Branch
			if !matches(title, br, "session") {
				continue
			}
			items = append(items, paletteItem{
				Category: a.tl("SESSIONS", "OTURUMLAR"),
				Title:    title,
				Meta:     filepath.Base(th.Workspace) + " · " + br,
				Icon:     IconMessage,
				Action: func() {
					a.NavigateToThread(threadID)
				},
			})
		}
	})

	// 4. WORKSPACE FILES (when user types a query or up to 8 top files)
	fileLimit := 6
	if q != "" {
		fileLimit = 14
	}
	for _, f := range tools.ListWorkspaceFilesDetailed(ws, q, fileLimit) {
		rel := f.RelPath
		if !matches(rel, "file") {
			continue
		}
		items = append(items, paletteItem{
			Category: a.tl("FILES", "DOSYALAR"),
			Title:    rel,
			Meta:     a.tl("Open in Files Dock & @attach", "Dosyalar Panelinde Aç ve @ ile ekle"),
			Icon:     IconFileCode,
			Action: func() {
				a.SelectedExplorerFile = rel
				a.OpenDock(DockFiles)
				if !slices.Contains(a.AttachedFiles, rel) {
					a.AttachedFiles = append(a.AttachedFiles, rel)
				}
			},
		})
	}

	// 5. SETTINGS DEEP LINKS
	for _, sec := range settingsSections {
		secID := sec.ID
		secLbl := sec.Label
		if !matches(secLbl, sec.Keywords, "settings") {
			continue
		}
		trLabel := sec.Label
		switch sec.ID {
		case "general":
			trLabel = "Genel"
		case "providers":
			trLabel = "Sağlayıcılar ve Modeller"
		case "router":
			trLabel = "Bağlam ve KV Önbelleği"
		case "agents":
			trLabel = "Alt Ajanlar"
		case "appearance":
			trLabel = "Görünüm ve Sohbet"
		case "projects":
			trLabel = "Projeler ve SSH"
		case "mcp":
			trLabel = "MCP Sunucuları"
		case "skills":
			trLabel = "Beceriler ve İstemler"
		case "memory":
			trLabel = "Yerel Bellek"
		case "usage":
			trLabel = "Tokenlar ve Kısayollar"
		}
		items = append(items, paletteItem{
			Category: a.tl("SETTINGS", "AYARLAR"),
			Title:    a.tl("Settings → ", "Ayarlar → ") + a.tl(sec.Label, trLabel),
			Shortcut: "⌘,",
			Icon:     sec.Icon,
			Action: func() {
				a.SettingsSection = secID
				a.SettingsOpen = true
			},
		})
	}

	return items
}

// renderCommandPalette renders the unified 640px cmdk 5-in-1 Command Palette (`⌘K`).
func (a *App) renderCommandPalette(c *ui.Context, p Palette) {
	if !a.CmdOpen {
		return
	}
	items := a.buildPaletteItems(c)
	if a.CmdSelected >= len(items) {
		a.CmdSelected = 0
	}

	ui.DialogBase(c, &a.CmdOpen, func(backdrop ui.Element, panel ui.Element) {
		dim := float32(0.16)
		if p.Dark {
			dim = 0.44
		}
		backdrop.Background(ui.RGBA(0, 0, 0, dim))
		panel.Width(580).Background(p.Card).Border(1, p.BorderStrong).Radius(12).Clip().
			Shadow(0, 16, 44, 0, ui.RGBA(0, 0, 0, dim+0.14))

		ui.Column(c).FillWidth().Children(func() {
			// Flush top cmdk search bar (zero nested input box border, zero duplicate top ESC!)
			ui.Row(c).FillWidth().Height(44).Padding(0, 14).
				BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
				AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Icon(c, IconSearch).Size(14.5, 14.5).TextColor(p.MutedForeground)
					in := ui.TextInputBase(c, &a.CmdQuery).Grow(1).MinWidth(0).
						FontSize(13.5).TextColor(p.Foreground).
						Placeholder(a.tr("Search actions, models, sessions, files, or settings…", "搜索快捷操作、模型、会话、文件或设置…")).
						PlaceholderColor(p.Faint).AutoFocus()
					in.OnTextKey(func(k ui.TextKey) bool {
						if len(items) == 0 {
							return false
						}
						switch k.Key {
						case ui.KeyDown:
							a.CmdSelected = (a.CmdSelected + 1) % len(items)
							return true
						case ui.KeyUp:
							a.CmdSelected = (a.CmdSelected - 1 + len(items)) % len(items)
							return true
						case ui.KeyEnter:
							act := items[a.CmdSelected].Action
							a.CmdOpen = false
							a.CmdQuery = ""
							if act != nil {
								act()
							}
							return true
						}
						return false
					})
				})

			// Grouped results list (422px height frames all 11 QUICK ACTIONS with crisp bottom padding and zero orphaned MODELS header!)
			kbMoved := a.CmdSelected != a.CmdLastSel
			a.CmdLastSel = a.CmdSelected
			ui.Scroll(c).FillWidth().MaxHeight(422).Padding(6).Children(func() {
				ui.Column(c).FillWidth().Gap(2).Children(func() {
					if len(items) == 0 {
						ui.Text(c, a.tr("No matching commands, models, files, or settings.", "未找到匹配的指令、模型、文件或设置。")).
							FontSize(12.5).TextColor(p.MutedForeground).Padding(16)
					}
					lastCat := ""
					for idx, it := range items {
						entry := it
						if entry.Category != lastCat {
							lastCat = entry.Category
							ui.Text(c, lastCat).FontSize(10).FontWeight(600).TextColor(p.Faint).Padding(6, 10, 2, 10)
						}
						isSel := idx == a.CmdSelected
						bg := ui.Transparent
						if isSel {
							bg = p.Muted
						}
						r := ui.Row(c).FillWidth().Height(34).Padding(0, 10).Radius(7).Background(bg).
							Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(12).Cursor(ui.CursorPointer)
						if r.Hovered() {
							r.Background(p.Muted)
						}
						if isSel && kbMoved {
							r.ScrollIntoView()
						}
						r.Children(func() {
							ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(9).Children(func() {
								ui.Icon(c, entry.Icon).Size(13.5, 13.5).TextColor(p.MutedForeground)
								ui.Text(c, a.displayThreadTitle(entry.Title)).FontSize(12.5).FontWeight(500).TextColor(p.Foreground).MaxLines(1)
							})
							ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(10).Children(func() {
								if entry.Meta != "" {
									ui.Text(c, entry.Meta).FontSize(11).TextColor(p.Faint).SingleLine()
								}
								if entry.Shortcut != "" {
									kbdBadge(c, p, entry.Shortcut)
								}
							})
						})
						if r.Clicked() {
							a.CmdOpen = false
							a.CmdQuery = ""
							if entry.Action != nil {
								entry.Action()
							}
						}
					}
				})
			})

			// Keyboard navigation footer
			ui.Row(c).FillWidth().Height(28).Padding(0, 14).Background(p.Canvas).
				BorderWidth(1, 0, 0, 0).BorderColor(p.Border).
				Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.tl("↑↓ navigate · ↵ select · esc close", "↑↓ gezin · ↵ seç · esc kapat")).Font(monoFont).FontSize(10.5).TextColor(p.Faint)
					ui.Textf(c, a.tl("%d results", "%d sonuç"), len(items)).Font(monoFont).FontSize(10.5).TextColor(p.Faint)
				})
		})
	})
}

// renderNewSessionDialog provides clean Local / Isolated Git Worktree / Remote SSH session creation (`⌘N`).
func (a *App) renderNewSessionDialog(c *ui.Context, p Palette) {
	modalShell(c, p, &a.NewSessionOpen, 480, a.tl("New Workspace Session", "Yeni Çalışma Alanı Oturumu"), nil, func() {
		mode := "local"
		if a.NewSessionSSH {
			mode = "ssh"
		}
		segmentedControlFill(c, p, []segmentOption{
			{ID: "local", Label: a.tl("Local / Git Worktree", "Yerel / Git Çalışma Ağacı")},
			{ID: "ssh", Label: a.tl("Remote SSH", "Uzak SSH")},
		}, mode, func(m string) {
			a.NewSessionSSH = (m == "ssh")
		})

		styledInputFocus(c, p, &a.NewSessionTitle, a.tl("Session title (optional, auto-named from Turn 1)…", "Oturum başlığı (isteğe bağlı, 1. Turdan otomatik adlandırılır)…"))

		if a.NewSessionSSH {
			styledInput(c, p, &a.NewSSHHost, a.tl("SSH Host (e.g. root@prod-api or devbox)…", "SSH Sunucusu (örn. root@prod-api veya devbox)…"))
			styledInput(c, p, &a.NewSSHDir, a.tl("Remote Workspace Directory (e.g. /srv/app)…", "Uzak Çalışma Alanı Dizini (örn. /srv/app)…"))

			if len(a.Engine.Config.SSHHosts) > 0 {
				ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
					for _, saved := range a.Engine.Config.SSHHosts {
						sh := saved
						if toolbarPill(c, p, IconServer, sh.Host, false, false).Clicked() {
							a.NewSSHHost = sh.Host
							a.NewSSHDir = sh.RemoteDir
						}
					}
				})
			}

			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if ghostBtn(c, p, a.tl("Cancel", "İptal")).Clicked() {
					a.NewSessionOpen = false
				}
				if primaryBtn(c, p, a.tl("Connect SSH Session", "SSH Oturumuna Bağlan")).Clicked() && strings.TrimSpace(a.NewSSHHost) != "" {
					nt := a.Engine.NewSSHThread(a.NewSessionTitle, a.NewSSHHost, a.NewSSHDir)
					a.NavigateToThread(nt.ID)
					a.NewSessionOpen = false
				}
			})
			return
		}

		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				styledInput(c, p, &a.NewSessionDir, a.tl("Local project directory path…", "Yerel proje dizini yolu…"))
			})
			if secondaryBtn(c, p, a.tl("Browse…", "Gözat…")).Clicked() {
				a.PickDirectoryNative(a.tl("Choose Project Directory", "Proje Dizini Seç"), firstStr(a.NewSessionDir, a.Engine.Config.Workspace), func(chosen string) {
					a.NewSessionDir = chosen
				})
			}
		})
		recents := a.Engine.RecentWorkspaces()
		if len(recents) > 0 {
			ui.Row(c).FillWidth().Gap(5).Wrap().Children(func() {
				for _, dir := range recents {
					d := dir
					if toolbarPill(c, p, IconFolder, filepath.Base(d), a.NewSessionDir == d, false).Clicked() {
						a.NewSessionDir = d
					}
				}
			})
		}

		ui.Row(c).FillWidth().Padding(8, 10).Radius(8).Background(p.Canvas).Border(1, p.Border).
			Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Gap(1).Children(func() {
					ui.Text(c, a.tl("Isolate in Dedicated Git Worktree", "Özel Git Çalışma Ağacında İzole Et")).FontSize(12).FontWeight(500).TextColor(p.Foreground)
					ui.Text(c, a.tl("Creates a clean kodo/<branch> worktree for conflict-free parallel coding", "Çakışmasız paralel kodlama için temiz bir kodo/<branch> çalışma ağacı oluşturur")).FontSize(10.5).TextColor(p.MutedForeground)
				})
				ui.Switch(c, &a.NewSessionIsolate)
			})

		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			if ghostBtn(c, p, a.tl("Cancel", "İptal")).Clicked() {
				a.NewSessionOpen = false
			}
			if primaryBtn(c, p, a.tl("Create Session", "Oturum Oluştur")).Clicked() {
				nt := a.Engine.NewThreadInWorkspace(a.NewSessionTitle, a.NewSessionDir, a.NewSessionIsolate)
				a.NavigateToThread(nt.ID)
				a.NewSessionOpen = false
			}
		})
	})
}
