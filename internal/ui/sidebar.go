package kodoui

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/OpenKodo/kodo/internal/agent"
	"github.com/OpenKodo/kodo/internal/gateway"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderSidebar(c *ui.Context, p Palette, active *agent.Thread) {
	ui.Column(c).Fill().Background(p.Sidebar).
		BorderWidth(0, 1, 0, 0).BorderColor(p.Border).Children(func() {

			// 1. Top 44px Header Bar (macOS traffic-light gutter + Back/Forward + Search + Select + New Session)
			leftPad := float32(12)
			if runtime.GOOS == "darwin" {
				leftPad = 76
			}
			ui.Row(c).FillWidth().Height(44).Padding(0, 10, 0, leftPad).
				AlignItems(ui.Center).Justify(ui.SpaceBetween).DragWindow().Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(2).Children(func() {
						if iconBtn(c, p, IconSidebar, 14, false, a.tr("Hide sidebar (⌘B)", "隐藏侧边栏 (⌘B)")).Clicked() {
							a.ShowSidebar = false
						}
						backBtn := iconBtn(c, p, IconChevronLeft, 14, false, a.tr("Previous session (⌘[)", "上一个会话 (⌘[)"))
						if !a.CanNavBack() {
							backBtn.Opacity(0.35)
						} else if backBtn.Clicked() {
							a.NavBack()
						}
						fwdBtn := iconBtn(c, p, IconChevronRight, 14, false, a.tr("Next session (⌘])", "下一个会话 (⌘])"))
						if !a.CanNavForward() {
							fwdBtn.Opacity(0.35)
						} else if fwdBtn.Clicked() {
							a.NavForward()
						}
					})

					ui.Row(c).AlignItems(ui.Center).Gap(2).Children(func() {
						if iconBtn(c, p, IconSearch, 13.5, a.ShowSidebarSearch, a.tr("Filter sessions", "筛选会话")).Clicked() {
							a.ShowSidebarSearch = !a.ShowSidebarSearch
							if !a.ShowSidebarSearch {
								a.SidebarFilter = ""
							}
						}
						if iconBtn(c, p, IconFolder, 13.5, false, a.tr("Open project folder…", "打开项目文件夹…")).Clicked() {
							curWS := a.Engine.Config.Workspace
							if active != nil && active.Workspace != "" {
								curWS = active.Workspace
							}
							a.PickDirectoryNative(a.tr("Open Project Folder", "打开项目文件夹"), curWS, func(chosen string) {
								nt := a.Engine.NewThreadInWorkspace("New Session", chosen, a.Engine.Config.AutoWorktree)
								a.NavigateToThread(nt.ID)
								a.PendingToast = a.tr("Opened ", "已打开 ") + filepath.Base(chosen)
							})
						}
						if iconBtn(c, p, IconPlus, 14.5, false, a.tr("New session (⌘N)", "新建会话 (⌘N)")).Clicked() {
							ws := a.Engine.Config.Workspace
							if active != nil && active.Host == "local" && !active.IsolatedWorktree {
								ws = active.Workspace
							}
							t := a.Engine.NewThreadInWorkspace("New Session", ws, a.Engine.Config.AutoWorktree)
							a.NavigateToThread(t.ID)
						}
					})
				})

			// 2. Sidebar Mode Switcher: [Projects | Recent | Active] (only shown when >1 session exists so empty Home stays serene!)
			var threadCount int
			a.Engine.Snapshot(func() {
				threadCount = len(a.Engine.Threads)
			})
			if threadCount > 1 {
				ui.Box(c).FillWidth().Padding(2, 10, 6, 10).Children(func() {
					segmentedControlFill(c, p, []segmentOption{
						{ID: "projects", Label: a.tr("Projects", "项目")},
						{ID: "simple", Label: a.tr("Recent", "最近")},
						{ID: "triage", Label: a.tr("Active", "活跃")},
					}, a.Engine.Config.UI.SidebarMode, func(mode string) {
						a.Engine.Config.UI.SidebarMode = mode
						_ = a.Engine.Config.Save()
					})
				})
			}

			// 3. Optional Search & Batch Select Bar
			if a.ShowSidebarSearch {
				ui.Column(c).FillWidth().Padding(0, 10, 6, 10).Gap(5).Children(func() {
					searchInputFocus(c, p, &a.SidebarFilter, a.tr("Search sessions or branches…", "搜索会话或分支…"))
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						selLbl := a.tr("Batch select", "批量选择")
						if a.SidebarSelectMode {
							selLbl = a.tr("Done selecting", "完成选择")
						}
						if toolbarPill(c, p, IconCheck, selLbl, a.SidebarSelectMode, false).Clicked() {
							a.SidebarSelectMode = !a.SidebarSelectMode
							a.SelectedThreads = map[string]bool{}
						}
						if toolbarPill(c, p, IconFolder, a.tr("Open folder…", "打开目录…"), false, false).Clicked() {
							a.PickDirectoryNative(a.tr("Open Project Folder", "打开项目文件夹"), a.Engine.Config.Workspace, func(chosen string) {
								nt := a.Engine.NewThreadInWorkspace("New Session", chosen, a.Engine.Config.AutoWorktree)
								a.NavigateToThread(nt.ID)
								a.PendingToast = a.tr("Opened ", "已打开 ") + filepath.Base(chosen)
							})
						}
					})
				})
			}

			// Batch action strip when threads are checked
			if a.SidebarSelectMode && len(a.SelectedThreads) > 0 {
				ui.Row(c).FillWidth().Padding(6, 10).Background(p.Muted).
					BorderWidth(1, 0, 1, 0).BorderColor(p.Border).
					Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Textf(c, a.tl("%d selected", "%d seçildi"), len(a.SelectedThreads)).FontSize(11).FontWeight(600).TextColor(p.Foreground)
						ui.Row(c).Gap(4).Children(func() {
							if toolbarPill(c, p, IconArchive, a.tl("Archive", "Arşivle"), false, false).Clicked() {
								for id := range a.SelectedThreads {
									a.Engine.SetArchiveThread(id, true)
								}
								a.SelectedThreads = map[string]bool{}
								a.SidebarSelectMode = false
							}
							if toolbarPill(c, p, IconTrash, a.tl("Delete", "Sil"), false, false).Clicked() {
								for id := range a.SelectedThreads {
									a.Engine.DeleteThread(id)
								}
								a.SelectedThreads = map[string]bool{}
								a.SidebarSelectMode = false
							}
						})
					})
			}

			// 4. Workspace Filter Chips (only shown when user opens search/filter bar & >1 workspace exists — keeps default sidebar ultra-calm!)
			var allThreads []*agent.Thread
			var archivedThreads []*agent.Thread
			a.Engine.Snapshot(func() {
				for _, th := range a.Engine.Threads {
					if th.Archived {
						archivedThreads = append(archivedThreads, th)
					} else {
						allThreads = append(allThreads, th)
					}
				}
			})

			workspaces := collectDistinctWorkspaces(allThreads)
			if a.ShowSidebarSearch && len(workspaces) > 1 {
				ui.Row(c).FillWidth().Padding(0, 10, 6, 10).Gap(4).Wrap().Children(func() {
					if a.workspaceFilterChip(c, p, a.tl("All", "Tümü"), a.SidebarWorkspaceFilter == "").Clicked() {
						a.SidebarWorkspaceFilter = ""
					}
					for _, ws := range workspaces {
						lbl := filepath.Base(ws)
						if lbl == "" || lbl == "." {
							lbl = ws
						}
						if a.workspaceFilterChip(c, p, lbl, a.SidebarWorkspaceFilter == ws).Clicked() {
							if a.SidebarWorkspaceFilter == ws {
								a.SidebarWorkspaceFilter = ""
							} else {
								a.SidebarWorkspaceFilter = ws
							}
						}
					}
				})
			}

			// Filter threads by search query & workspace filter
			q := strings.ToLower(strings.TrimSpace(a.SidebarFilter))
			var visible []*agent.Thread
			for _, th := range allThreads {
				rootWS := projectGroupKey(th, a.Engine.Config.Workspace)
				if a.SidebarWorkspaceFilter != "" && rootWS != a.SidebarWorkspaceFilter {
					continue
				}
				if q != "" && !strings.Contains(strings.ToLower(th.Title), q) &&
					!strings.Contains(strings.ToLower(th.Branch), q) &&
					!strings.Contains(strings.ToLower(filepath.Base(th.Workspace)), q) {
					continue
				}
				visible = append(visible, th)
			}

			// 5. Main Scrollable Session List (ZERO spatial teleportation: Project folders NEVER vanish when a session starts working!)
			ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Padding(4, 8).Children(func() {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					mode := a.Engine.Config.UI.SidebarMode
					switch mode {
					case "simple":
						var pinned, rest []*agent.Thread
						for _, th := range visible {
							if th.Pinned {
								pinned = append(pinned, th)
							} else {
								rest = append(rest, th)
							}
						}
						if len(pinned) > 0 {
							a.renderSidebarSection(c, p, a.tr("Pinned", "置顶"), len(pinned), p.Faint, pinned, active, false)
						}
						a.renderTimeGroupedSessions(c, p, rest, active)
					case "triage":
						var needsInput, working, unread, done []*agent.Thread
						for _, th := range visible {
							switch th.Status {
							case agent.StatusApproval:
								needsInput = append(needsInput, th)
							case agent.StatusWorking:
								working = append(working, th)
							case agent.StatusUnread:
								unread = append(unread, th)
							default:
								done = append(done, th)
							}
						}
						if len(needsInput) > 0 {
							a.renderSidebarSection(c, p, a.tr("Needs input", "待确认"), len(needsInput), p.Question, needsInput, active, false)
						}
						if len(working) > 0 {
							a.renderSidebarSection(c, p, a.tr("Working", "执行中"), len(working), p.Working, working, active, false)
						}
						if len(unread) > 0 {
							a.renderSidebarSection(c, p, a.tr("Unread", "未读"), len(unread), p.Unread, unread, active, false)
						}
						if len(done) > 0 {
							a.renderSidebarSection(c, p, a.tr("Settled", "已完成"), len(done), p.Faint, done, active, false)
						}
					default: // "projects": Pinned + Needs-Input attention banner at top, while Project Folders keep stable membership!
						var pinned, needsInput, projectThreads []*agent.Thread
						for _, th := range visible {
							if th.Pinned {
								pinned = append(pinned, th)
							} else {
								if th.Status == agent.StatusApproval {
									needsInput = append(needsInput, th)
								}
								projectThreads = append(projectThreads, th)
							}
						}
						if len(pinned) > 0 {
							a.renderSidebarSection(c, p, a.tr("Pinned", "置顶"), len(pinned), p.Faint, pinned, active, false)
						}
						if len(needsInput) > 0 {
							// Remove needsInput items from project list ONLY if project still has other threads; otherwise keep project anchored!
							countsByProj := map[string]int{}
							for _, pt := range projectThreads {
								countsByProj[projectGroupKey(pt, a.Engine.Config.Workspace)]++
							}
							var filteredProj []*agent.Thread
							for _, pt := range projectThreads {
								k := projectGroupKey(pt, a.Engine.Config.Workspace)
								if pt.Status == agent.StatusApproval && countsByProj[k] > 1 {
									countsByProj[k]--
									continue
								}
								filteredProj = append(filteredProj, pt)
							}
							a.renderSidebarSection(c, p, a.tr("Needs input", "待确认"), len(needsInput), p.Question, needsInput, active, false)
							a.renderProjectGroupedSessions(c, p, filteredProj, active)
						} else {
							a.renderProjectGroupedSessions(c, p, projectThreads, active)
						}
					}

					if len(visible) == 0 {
						ui.Column(c).FillWidth().Padding(24, 12).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Text(c, a.tr("No matching sessions", "未找到匹配的会话")).FontSize(12).TextColor(p.MutedForeground)
						})
					}
				})
			})

			// 6. Bottom Archived Drawer Pill (if any archived threads exist)
			if len(archivedThreads) > 0 {
				ui.Box(c).FillWidth().Padding(4, 10).Children(func() {
					archAnchor := ui.Row(c).FillWidth().Height(28).Padding(0, 8).Radius(6).
						AlignItems(ui.Center).Justify(ui.SpaceBetween).Cursor(ui.CursorPointer)
					if archAnchor.Hovered() || a.ArchivedPopoverOpen {
						archAnchor.Background(p.Muted)
					}
					archAnchor.Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Icon(c, IconArchive).Size(12.5, 12.5).TextColor(p.MutedForeground)
							ui.Text(c, a.tl("Archived ("+itoa(len(archivedThreads))+")", "Arşiv ("+itoa(len(archivedThreads))+")")).
								FontSize(11.5).TextColor(p.MutedForeground)
						})
						ui.Icon(c, IconChevronUp).Size(11, 11).TextColor(p.Faint)
					})
					if archAnchor.Clicked() {
						a.ArchivedPopoverOpen = !a.ArchivedPopoverOpen
					}

					anchoredPopover(c, p, archAnchor, &a.ArchivedPopoverOpen, 260, true, false, func() {
						ui.Column(c).FillWidth().Padding(8).Gap(4).Children(func() {
							ui.Text(c, a.tl("Archived Sessions", "Arşivlenmiş Oturumlar")).FontSize(11).FontWeight(600).TextColor(p.MutedForeground).Padding(2, 6)
							for _, ath := range archivedThreads {
								row := ui.Row(c).FillWidth().Padding(6, 8).Radius(6).
									Justify(ui.SpaceBetween).AlignItems(ui.Center).Cursor(ui.CursorPointer)
								if row.Hovered() {
									row.Background(p.Muted)
								}
								row.Children(func() {
									ui.Text(c, a.displayThreadTitle(ath.Title)).FontSize(12).TextColor(p.ForegroundSoft).MaxLines(1)
									ui.Text(c, a.tl("Restore", "Geri Yükle")).FontSize(11).TextColor(p.Ember).SingleLine()
								})
								if row.Clicked() {
									a.Engine.SetArchiveThread(ath.ID, false)
									a.NavigateToThread(ath.ID)
									a.ArchivedPopoverOpen = false
								}
							}
						})
					})
				})
			}

			// 7. Quiet Bottom Footer (OpenKodo mark + Live Gateway Dot + Theme Toggle + Settings ⌘,)
			a.renderSidebarFooter(c, p)
		})
}

func (a *App) workspaceFilterChip(c *ui.Context, p Palette, label string, active bool) ui.Element {
	bg := ui.Transparent
	fg := p.MutedForeground
	border := p.Border
	if active {
		bg = p.SidebarAccent
		fg = p.Foreground
		border = p.BorderStrong
	}
	chip := ui.Box(c).Height(22).Padding(0, 8).Radius(11).Background(bg).Border(1, border).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	if chip.Hovered() && !active {
		chip.Background(p.Muted)
	}
	return chip.Children(func() {
		ui.Text(c, label).FontSize(10.5).FontWeight(500).TextColor(fg).SingleLine()
	})
}

func (a *App) renderSidebarSection(c *ui.Context, p Palette, title string, count int, dotColor ui.Color, threads []*agent.Thread, active *agent.Thread, indented bool) {
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		ui.Row(c).FillWidth().Padding(2, 8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
				if title == "Needs input" || title == "Working" || title == a.tr("Needs input", "待确认") || title == a.tr("Working", "执行中") {
					ui.Box(c).Size(5, 5).Radius(2.5).Background(dotColor)
				}
				ui.Text(c, title).FontSize(11).FontWeight(500).TextColor(p.MutedForeground).SingleLine()
			})
			ui.Text(c, itoa(count)).Font(monoFont).FontSize(10).TextColor(p.Faint)
		})
		for _, th := range threads {
			a.renderSessionRow(c, p, th, active != nil && active.ID == th.ID, indented)
		}
	})
}

func (a *App) renderProjectGroupedSessions(c *ui.Context, p Palette, threads []*agent.Thread, active *agent.Thread) {
	groups := map[string][]*agent.Thread{}
	var order []string
	for _, th := range threads {
		key := projectGroupKey(th, a.Engine.Config.Workspace)
		if _, exists := groups[key]; !exists {
			order = append(order, key)
		}
		groups[key] = append(groups[key], th)
	}
	sort.Strings(order)

	for _, wsKey := range order {
		list := groups[wsKey]
		collapsed := a.CollapsedProjects[wsKey]
		folderName := filepath.Base(wsKey)
		if folderName == "" || folderName == "." || folderName == "/" {
			folderName = wsKey
		}

		ui.Column(c).FillWidth().Gap(2).Children(func() {
			hdr := ui.Row(c).FillWidth().Height(28).Padding(0, 6).Radius(6).
				AlignItems(ui.Center).Justify(ui.SpaceBetween).Cursor(ui.CursorPointer)
			if hdr.Hovered() {
				hdr.Background(p.Muted)
			}
			hovered := hdr.Hovered()
			addClicked := false
			hdr.Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(6).Children(func() {
					chev := IconChevronDown
					if collapsed {
						chev = IconChevronRight
					}
					ui.Icon(c, chev).Size(11, 11).TextColor(p.Faint)
					fIcon := IconFolderOpen
					if collapsed {
						fIcon = IconFolder
					}
					ui.Icon(c, fIcon).Size(13.5, 13.5).TextColor(p.MutedForeground)
					ui.Text(c, folderName).FontSize(12).FontWeight(600).TextColor(p.ForegroundSoft).MaxLines(1)
				})
				ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(4).Children(func() {
					if hovered {
						plusBtn := ui.Box(c).Size(20, 20).Radius(5).AlignItems(ui.Center).Justify(ui.Center).
							Tooltip(a.tl("New session in ", "Yeni oturum: ") + folderName)
						if plusBtn.Hovered() {
							plusBtn.Background(p.SidebarAccent)
						}
						plusBtn.Children(func() {
							ui.Icon(c, IconPlus).Size(11.5, 11.5).TextColor(p.Foreground)
						})
						if plusBtn.Clicked() {
							addClicked = true
						}
					}
					ui.Text(c, itoa(len(list))).Font(monoFont).FontSize(10).TextColor(p.Faint)
				})
			})

			if addClicked {
				if strings.HasPrefix(wsKey, "ssh://") {
					a.NewSessionSSH = true
					a.NewSessionOpen = true
				} else {
					nt := a.Engine.NewThreadInWorkspace("New Session", wsKey, a.Engine.Config.AutoWorktree)
					a.NavigateToThread(nt.ID)
				}
			} else if hdr.Clicked() {
				a.CollapsedProjects[wsKey] = !collapsed
			}

			if !collapsed {
				// Indented thread rows with crisp left vertical guide line
				ui.Row(c).FillWidth().PaddingLeft(12).Gap(6).Children(func() {
					ui.Box(c).Width(1).FillHeight().Background(p.Border)
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						for _, th := range list {
							a.renderSessionRow(c, p, th, active != nil && active.ID == th.ID, true)
						}
					})
				})
			}
		})
	}
}

func (a *App) renderTimeGroupedSessions(c *ui.Context, p Palette, threads []*agent.Thread, active *agent.Thread) {
	now := time.Now()
	var today, yesterday, earlier []*agent.Thread
	for _, th := range threads {
		ts := th.UpdatedAt
		if ts.IsZero() {
			ts = now
		}
		age := now.Sub(ts)
		switch {
		case age < 24*time.Hour:
			today = append(today, th)
		case age < 48*time.Hour:
			yesterday = append(yesterday, th)
		default:
			earlier = append(earlier, th)
		}
	}
	if len(today) > 0 {
		a.renderSidebarSection(c, p, a.tr("TODAY", "今天"), len(today), p.Faint, today, active, false)
	}
	if len(yesterday) > 0 {
		a.renderSidebarSection(c, p, a.tr("YESTERDAY", "昨天"), len(yesterday), p.Faint, yesterday, active, false)
	}
	if len(earlier) > 0 {
		a.renderSidebarSection(c, p, a.tr("EARLIER", "更早"), len(earlier), p.Faint, earlier, active, false)
	}
}

func (a *App) renderSessionRow(c *ui.Context, p Palette, th *agent.Thread, isActive bool, compactProject bool) {
	// Inline double-click rename editor
	if a.InlineRenameThreadID == th.ID {
		ui.Row(c).FillWidth().Padding(4, 6).Radius(7).Background(p.SidebarAccent).Border(1, p.Foreground).
			AlignItems(ui.Center).Gap(4).Children(func() {
				in := ui.TextInputBase(c, &a.RenameDraft).Grow(1).MinWidth(0).FontSize(12.5).
					TextColor(p.Foreground).AutoFocus()
				in.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEscape {
						a.InlineRenameThreadID = ""
						return true
					}
					return false
				})
				if in.Submitted() {
					a.Engine.RenameThread(th.ID, a.RenameDraft)
					a.InlineRenameThreadID = ""
				}
				if iconBtn(c, p, IconCheck, 12, false, a.tl("Save", "Kaydet")).Clicked() {
					a.Engine.RenameThread(th.ID, a.RenameDraft)
					a.InlineRenameThreadID = ""
				}
			})
		return
	}

	bg := ui.Transparent
	borderCol := ui.Transparent
	titleWeight := 400
	titleCol := p.ForegroundSoft
	if isActive {
		bg = p.SidebarAccent
		if !p.Dark {
			borderCol = p.Border
		}
		titleWeight = 600
		titleCol = p.Foreground
	}

	row := ui.Column(c).Key(th.ID).FillWidth().Padding(6, 8).Radius(7).Background(bg).Border(1, borderCol).
		Gap(2).Cursor(ui.CursorPointer)
	rowHovered := row.Hovered()
	if rowHovered && !isActive {
		row.Background(p.Muted)
	}

	buildSessionMenu := func(m *ui.Menu) {
		pinLbl := a.tl("Pin Session", "Oturumu Sabitle")
		if th.Pinned {
			pinLbl = a.tl("Unpin Session", "Oturum Sabitlemeyi Kaldır")
		}
		if m.Item(pinLbl).Chosen() {
			a.Engine.TogglePinThread(th.ID)
		}
		favLbl := a.tl("Add to Favorites", "Favorilere Ekle")
		if th.Favorite {
			favLbl = a.tl("Remove from Favorites", "Favorilerden Çıkar")
		}
		if m.Item(favLbl).Chosen() {
			a.Engine.ToggleFavoriteThread(th.ID)
		}
		m.Separator()
		if m.Item(a.tl("Rename…", "Yeniden Adlandır…")).Chosen() {
			a.InlineRenameThreadID = th.ID
			a.RenameDraft = th.Title
		}
		if len(th.Turns) > 0 {
			if m.Item(a.tl("AI Regenerate Title", "AI Başlığı Yeniden Oluştur")).Chosen() {
				a.Engine.RegenerateThreadTitle(th.ID)
				c.Toast(a.tl("Generating concise title…", "Kısa başlık oluşturuluyor…"))
			}
		}
		if m.Item(a.tl("Duplicate / Fork Session", "Oturumu Çoğalt / Dallandır")).Chosen() {
			if fk := a.Engine.DuplicateThread(th.ID); fk != nil {
				a.NavigateToThread(fk.ID)
				c.Toast(a.tl("Forked session", "Oturum dallandırıldı"))
			}
		}
		if m.Item(a.tl("New Worktree Session Here", "Burada Yeni Çalışma Ağacı Oturumu Aç")).Chosen() {
			nt := a.Engine.NewThreadInWorkspace(a.tl("Worktree · ", "Çalışma Ağacı · ")+th.Title, projectGroupKey(th, a.Engine.Config.Workspace), true)
			a.NavigateToThread(nt.ID)
		}
		if m.Item(a.tl("Copy Workspace Path", "Çalışma Alanı Yolunu Kopyala")).Chosen() {
			c.WriteClipboard(th.Workspace)
			c.Toast(a.tl("Copied workspace path", "Çalışma alanı yolu kopyalandı"))
		}
		m.Separator()
		if m.Item(a.tl("Archive Session", "Oturumu Arşivle")).Chosen() {
			a.Engine.SetArchiveThread(th.ID, true)
			c.Toast(a.tl("Session archived", "Oturum arşivlendi"))
		}
		if m.Item(a.tl("Clear Messages", "Mesajları Temizle")).Chosen() {
			a.Engine.ClearThread(th.ID)
		}
		if m.Item(a.tl("Delete Session", "Oturumu Sil")).Danger().Chosen() {
			if !a.Engine.DeleteThread(th.ID) {
				c.Toast(a.tl("Cannot delete the last remaining session", "Son kalan oturum silinemez"))
			}
		}
	}

	menuOpen := a.SidebarMenuThreadID == th.ID
	moreClicked := false
	row.Children(func() {
		// Fixed Height(20) on both title row and right-hand slot guarantees 0.0px vertical height shift on hover.
		ui.Row(c).FillWidth().Height(20).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(6).Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).Height(20).AlignItems(ui.Center).Gap(6).Children(func() {
				if a.SidebarSelectMode {
					checked := a.SelectedThreads[th.ID]
					if ui.Checkbox(c, &checked, "").Changed() {
						if checked {
							a.SelectedThreads[th.ID] = true
						} else {
							delete(a.SelectedThreads, th.ID)
						}
					}
				} else {
					a.renderStatusIndicator(c, p, th.Status)
				}
				ui.Text(c, a.displayThreadTitle(th.Title)).FontSize(12.5).FontWeight(titleWeight).TextColor(titleCol).MaxLines(1)
			})

			ui.Row(c).Height(20).Shrink(0).AlignItems(ui.Center).Gap(3).Children(func() {
				if th.Favorite && !th.Pinned {
					ui.Icon(c, IconStarFilled).Size(9.5, 9.5).TextColor(p.Working)
				}
				if rowHovered || menuOpen {
					more := ui.Box(c).Size(20, 20).Radius(5).AlignItems(ui.Center).Justify(ui.Center).
						Cursor(ui.CursorPointer).Tooltip(a.tl("Session options", "Oturum seçenekleri")).Label(a.tl("Session options", "Oturum seçenekleri"))
					if more.Hovered() || menuOpen {
						more.Background(p.SidebarAccent)
					}
					more.Children(func() {
						ui.Icon(c, IconMore).Size(12, 12).TextColor(p.MutedForeground)
					})
					if more.Clicked() {
						moreClicked = true
						if menuOpen {
							a.SidebarMenuThreadID = ""
						} else {
							a.SidebarMenuThreadID = th.ID
						}
					}
					if menuOpen {
						openFlag := true
						anchoredPopover(c, p, more, &openFlag, 212, false, false, func() {
							ui.Column(c).FillWidth().Padding(5).Gap(1.5).Children(func() {
								pinLbl := a.tr("Pin Session", "置顶会话")
								if th.Pinned {
									pinLbl = a.tr("Unpin Session", "取消置顶")
								}
								if popoverMenuRow(c, p, IconStar, pinLbl, false).Clicked() {
									a.Engine.TogglePinThread(th.ID)
									openFlag = false
								}
								if popoverMenuRow(c, p, IconEdit, a.tr("Rename…", "重命名…"), false).Clicked() {
									a.InlineRenameThreadID = th.ID
									a.RenameDraft = th.Title
									openFlag = false
								}
								if popoverMenuRow(c, p, IconFork, a.tr("Duplicate / Fork Session", "复制 / 分支会话"), false).Clicked() {
									if fk := a.Engine.DuplicateThread(th.ID); fk != nil {
										a.NavigateToThread(fk.ID)
									}
									openFlag = false
								}
								if popoverMenuRow(c, p, IconGitBranch, a.tr("New Worktree Here", "在此新建 Worktree"), false).Clicked() {
									nt := a.Engine.NewThreadInWorkspace(a.tl("Worktree · ", "Çalışma Ağacı · ")+th.Title, projectGroupKey(th, a.Engine.Config.Workspace), true)
									a.NavigateToThread(nt.ID)
									openFlag = false
								}
								ui.Box(c).FillWidth().Height(1).Background(p.Border).MarginY(3)
								if popoverMenuRow(c, p, IconArchive, a.tr("Archive Session", "归档会话"), false).Clicked() {
									a.Engine.SetArchiveThread(th.ID, true)
									openFlag = false
								}
								if popoverMenuRow(c, p, IconTrash, a.tr("Delete Session", "删除会话"), true).Clicked() {
									if !a.Engine.DeleteThread(th.ID) {
										c.Toast(a.tr("Cannot delete the last remaining session", "无法删除最后一个剩余会话"))
									}
									openFlag = false
								}
							})
						})
						if !openFlag {
							a.SidebarMenuThreadID = ""
						}
					}
				} else {
					ui.Text(c, formatRelativeTime(th.UpdatedAt)).Font(monoFont).FontSize(10).TextColor(p.Faint).SingleLine()
				}
			})
		})

		// Calm sub-line: ONLY render when non-trivial worktree branch or diff exists (maximizes readable title room!)
		sub := ""
		if th.Host != "" && th.Host != "local" {
			if compactProject {
				sub = th.Workspace
			} else {
				sub = th.Host
			}
		} else if th.IsolatedWorktree {
			sub = strings.TrimPrefix(th.Branch, "kodo/")
		} else if !compactProject && !th.Pinned {
			sub = filepath.Base(projectGroupKey(th, th.Workspace))
		}

		if sub != "" || th.AddLines > 0 || th.DelLines > 0 {
			ui.Row(c).FillWidth().PaddingLeft(12).Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(4).Children(func() {
				ui.Text(c, sub).Font(monoFont).FontSize(10).TextColor(p.Faint).MaxLines(1)
				if th.AddLines > 0 || th.DelLines > 0 {
					ui.Row(c).Shrink(0).Gap(3).Children(func() {
						if th.AddLines > 0 {
							ui.Text(c, "+"+itoa(th.AddLines)).Font(monoFont).FontSize(9.5).TextColor(p.DiffAdded)
						}
						if th.DelLines > 0 {
							ui.Text(c, "-"+itoa(th.DelLines)).Font(monoFont).FontSize(9.5).TextColor(p.DiffRemoved)
						}
					})
				}
			})
		}
	})

	// Rich native-style 10-action Context Menu on right-click (mirrors the hover `···` PopoverMenuButton!)
	row.ContextMenu(buildSessionMenu)

	if !moreClicked && row.DoubleClicked() {
		a.InlineRenameThreadID = th.ID
		a.RenameDraft = th.Title
	} else if !moreClicked && row.Clicked() {
		if a.SidebarSelectMode {
			if a.SelectedThreads[th.ID] {
				delete(a.SelectedThreads, th.ID)
			} else {
				a.SelectedThreads[th.ID] = true
			}
		} else {
			a.NavigateToThread(th.ID)
		}
	}
}

func (a *App) renderStatusIndicator(c *ui.Context, p Palette, st agent.Status) {
	switch st {
	case agent.StatusWorking:
		ui.Spinner(c).Size(10, 10)
	case agent.StatusApproval:
		ui.Box(c).Size(6.5, 6.5).Radius(4).Background(p.Question)
	case agent.StatusUnread:
		ui.Box(c).Size(6.5, 6.5).Radius(4).Background(p.Unread)
	default:
		ui.Box(c).Size(5.5, 5.5).Radius(3).Background(p.BorderStrong)
	}
}

func formatPlanDisplayName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.ToLower(s) == s {
		return strings.ToUpper(s[:1]) + s[1:]
	}
	return s
}

func (a *App) formatWindowCountdown(oldest *time.Time, window time.Duration) string {
	if oldest == nil || oldest.IsZero() {
		return ""
	}
	rem := time.Until(oldest.Add(window))
	if rem <= 0 {
		return ""
	}
	if rem >= 24*time.Hour {
		return fmt.Sprintf(a.tl(" · %dd", " · %dg"), int(math.Ceil(rem.Hours()/24.0)))
	}
	if rem >= time.Hour {
		return fmt.Sprintf(a.tl(" · %dh", " · %dsa"), int(math.Ceil(rem.Hours())))
	}
	return fmt.Sprintf(a.tl(" · %dm", " · %ddk"), max(1, int(math.Ceil(rem.Minutes()))))
}

func (a *App) renderSidebarFooter(c *ui.Context, p Palette) {
	var hasKey bool
	var quota gateway.QuotaSnapshot
	a.Engine.Snapshot(func() {
		hasKey = a.Engine.Config.HasAnyConfiguredAPIKey()
		quota = a.Engine.Quota
	})
	auth := a.Engine.AuthStatus()
	planDisplay := formatPlanDisplayName(firstStr(quota.Plan, auth.Plan))
	emailDisplay := firstStr(quota.Email, auth.Email)
	pct5h := 0
	if quota.Limit5h > 0 {
		pct5h = min(100, int(math.Round(quota.Used5h/quota.Limit5h*100)))
	}
	pct7d := 0
	if quota.Limit7d > 0 {
		pct7d = min(100, int(math.Round(quota.Used7d/quota.Limit7d*100)))
	}

	ui.Row(c).FillWidth().Height(40).Padding(0, 10).
		BorderWidth(1, 0, 0, 0).BorderColor(p.Border).
		Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
			brandBtn := ui.Row(c).Height(28).Padding(0, 6).Radius(6).AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
			if brandBtn.Hovered() || a.QuotaPopover {
				brandBtn.Background(p.Muted)
			}
			brandBtn.Children(func() {
				mark := MarkLight
				if p.Dark {
					mark = MarkDark
				}
				ui.Image(c, mark).Size(15, 15)
				ui.Text(c, "kodo").FontSize(12.5).FontWeight(600).TextColor(p.Foreground)
				dotCol := p.Faint
				if auth.SignedIn || quota.Connected {
					dotCol = p.Success
				} else if auth.Pending || hasKey {
					dotCol = p.Ember
				}
				ui.Box(c).Size(5, 5).Radius(2.5).Background(dotCol)
				if auth.SignedIn {
					lbl := firstStr(planDisplay, a.tl("Connected", "Bağlı"))
					if auth.DaysRemaining > 0 {
						lbl += " · " + itoa(auth.DaysRemaining) + a.tl("d", "g")
					}
					ui.Text(c, lbl).Font(monoFont).FontSize(10).TextColor(p.MutedForeground).SingleLine()
				} else if quota.Connected && quota.Limit5h > 0 {
					ui.Textf(c, "%s · %d%%", firstStr(planDisplay, "OpenKodo"), pct5h).Font(monoFont).FontSize(10).TextColor(p.MutedForeground).SingleLine()
				} else if quota.Connected {
					ui.Text(c, firstStr(planDisplay, a.tl("Connected", "Bağlı"))).Font(monoFont).FontSize(10).TextColor(p.MutedForeground).SingleLine()
				} else {
					ui.Text(c, a.tr("Sign in", "登录")).FontSize(11).TextColor(p.Ember).SingleLine()
				}
			})
			if brandBtn.Clicked() {
				a.QuotaPopover = !a.QuotaPopover
				if a.QuotaPopover && (auth.SignedIn || hasKey) {
					a.Engine.RefreshQuotaOnly()
				}
			}

			anchoredPopover(c, p, brandBtn, &a.QuotaPopover, 286, true, false, func() {
				ui.Column(c).FillWidth().Padding(12).Gap(9).Children(func() {
					if auth.SignedIn || quota.Connected {
						ui.Column(c).FillWidth().Gap(2.5).Children(func() {
							ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
								hdrTitle := "OpenKodo"
								if planDisplay != "" {
									hdrTitle = "OpenKodo " + planDisplay
								}
								ui.Text(c, hdrTitle).FontSize(12.5).FontWeight(600).TextColor(p.Foreground)
								ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
									if auth.SignedIn && auth.DaysRemaining > 0 {
										ui.Textf(c, a.tl("%dd left", "%d gün kaldı"), auth.DaysRemaining).Font(monoFont).FontSize(10.5).TextColor(p.Success)
									}
									if iconBtn(c, p, IconRefresh, 11.5, false, a.tr("Refresh live usage", "刷新实时用量")).Clicked() {
										a.Engine.RefreshQuotaOnly()
									}
								})
							})
							if emailDisplay != "" {
								ui.Text(c, emailDisplay).Font(monoFont).FontSize(11).TextColor(p.MutedForeground).MaxLines(1)
							}
						})
					} else {
						ui.Column(c).FillWidth().Gap(5).Children(func() {
							ui.Text(c, a.tr("OpenKodo Account", "OpenKodo 账号连接")).FontSize(12.5).FontWeight(600).TextColor(p.Foreground)
							ui.Text(c, a.tr("Sign in via browser and keep your local session for 30 days.", "浏览器一键授权登录，本地会话保留 30 天免填 Key。")).
								FontSize(11).TextColor(p.MutedForeground).Wrap()
							if auth.Pending {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
									ui.Text(c, a.tr("Waiting in browser…", "等待浏览器授权…")).FontSize(11).TextColor(p.Ember)
									if ghostBtn(c, p, a.tr("Cancel", "取消")).Clicked() {
										a.Engine.CancelOpenKodoBrowserLogin()
									}
								})
							} else {
								if primaryBtn(c, p, a.tr("Sign in with OpenKodo", "一键登录 OpenKodo")).Clicked() {
									a.StartOpenKodoSignIn(c)
								}
							}
						})
					}

					if auth.SignedIn || quota.Connected || hasKey {
						ui.Box(c).FillWidth().Height(1).Background(p.Border)
						if quota.Connected {
							ui.Column(c).FillWidth().Gap(4).Children(func() {
								if quota.CreditsIncluded > 0 {
									usedMonth := max(0.0, quota.CreditsIncluded-quota.CreditsRemaining)
									pctMonth := min(100, int(math.Round(usedMonth/quota.CreditsIncluded*100)))
									ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
										ui.Text(c, a.tr("Monthly Allowance", "月度套餐额度")).FontSize(11).TextColor(p.MutedForeground)
										ui.Textf(c, "$%.2f / $%.2f (%d%%)", usedMonth, quota.CreditsIncluded, pctMonth).
											Font(monoFont).FontSize(10.5).TextColor(p.Foreground)
									})
								}
								if quota.Limit5h > 0 {
									reset5h := a.formatWindowCountdown(quota.Oldest5h, 5*time.Hour)
									ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
										ui.Text(c, a.tr("5-Hour Window", "5 小时窗口")).FontSize(11).TextColor(p.MutedForeground)
										ui.Textf(c, "$%.2f / $%.2f (%d%%%s)", quota.Used5h, quota.Limit5h, pct5h, reset5h).
											Font(monoFont).FontSize(10.5).TextColor(p.Foreground)
									})
								}
								if quota.Limit7d > 0 {
									reset7d := a.formatWindowCountdown(quota.Oldest7d, 7*24*time.Hour)
									ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
										ui.Text(c, a.tr("7-Day Window", "7 天窗口")).FontSize(11).TextColor(p.MutedForeground)
										ui.Textf(c, "$%.2f / $%.2f (%d%%%s)", quota.Used7d, quota.Limit7d, pct7d, reset7d).
											Font(monoFont).FontSize(10.5).TextColor(p.Foreground)
									})
								}
								if quota.CreditsRemaining > 0 || quota.CreditsIncluded > 0 {
									ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
										ui.Text(c, a.tr("Credits Remaining", "剩余可用额度")).FontSize(11).TextColor(p.MutedForeground)
										ui.Textf(c, "$%.2f", quota.CreditsRemaining).Font(monoFont).FontSize(10.5).FontWeight(600).TextColor(p.Success)
									})
								}
								if quota.RequestsLimit5h > 0 {
									ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
										ui.Text(c, a.tr("Requests (5h)", "5 小时请求数")).FontSize(11).TextColor(p.MutedForeground)
										ui.Textf(c, "%s / %s", formatIntCommas(quota.Requests5h), formatIntCommas(quota.RequestsLimit5h)).
											Font(monoFont).FontSize(10.5).TextColor(p.Foreground)
									})
								} else if quota.Requests5h > 0 || quota.Requests7d > 0 {
									ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
										ui.Text(c, a.tr("Requests (5h / 7d)", "请求数 (5h / 7d)")).FontSize(11).TextColor(p.MutedForeground)
										ui.Textf(c, "%s / %s", formatIntCommas(quota.Requests5h), formatIntCommas(quota.Requests7d)).
											Font(monoFont).FontSize(10.5).TextColor(p.Foreground)
									})
								}
								if quota.LatencyMS > 0 {
									ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
										ui.Text(c, a.tr("Gateway Latency", "网关延迟")).FontSize(11).TextColor(p.MutedForeground)
										ui.Textf(c, "%dms", quota.LatencyMS).Font(monoFont).FontSize(10.5).TextColor(p.Success)
									})
								}
							})
						} else if quota.LastError != "" && quota.LastError != "No API key" {
							ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
								ui.Text(c, a.tl("Usage sync: ", "Kullanım senkronizasyonu: ")+quota.LastError).Font(monoFont).FontSize(10.5).TextColor(p.Destructive)
								if toolbarPill(c, p, IconRefresh, a.tr("Retry", "重试"), false, false).Clicked() {
									a.Engine.RefreshQuotaOnly()
								}
							})
						} else {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
								ui.Spinner(c).Size(11, 11)
								ui.Text(c, a.tr("Syncing live OpenKodo usage…", "正在同步实时额度数据…")).FontSize(11).TextColor(p.MutedForeground)
							})
						}
					}

					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(6).Children(func() {
						if secondaryBtn(c, p, a.tr("Providers…", "供应商设置…")).Clicked() {
							a.QuotaPopover = false
							a.SettingsSection = "providers"
							a.SettingsOpen = true
						}
						if auth.SignedIn {
							if ghostBtn(c, p, a.tr("Sign Out", "退出登录")).Clicked() {
								a.Engine.SignOutOpenKodo()
								a.QuotaPopover = false
							}
						}
					})
				})
			})

			ui.Row(c).AlignItems(ui.Center).Gap(2).Children(func() {
				themeIcon := IconMoon
				if p.Dark {
					themeIcon = IconSun
				}
				if iconBtn(c, p, themeIcon, 13.5, false, a.tl("Toggle Light / Dark theme", "Açık / Koyu temayı değiştir")).Clicked() {
					a.Dark = !a.Dark
					a.Engine.Config.DarkTheme = a.Dark
					_ = a.Engine.Config.Save()
				}
				if iconBtn(c, p, IconSettings, 14, a.SettingsOpen, a.tl("Settings (⌘,)", "Ayarlar (⌘,)")).Clicked() {
					a.SettingsOpen = true
				}
			})
		})
}

func projectGroupKey(th *agent.Thread, fallback string) string {
	if th == nil {
		return fallback
	}
	if th.Host != "" && th.Host != "local" {
		return "ssh://" + th.Host
	}
	ws := th.Workspace
	if idx := strings.Index(ws, string(filepath.Separator)+".kodo-worktrees"+string(filepath.Separator)); idx > 0 {
		return ws[:idx]
	}
	if ws == "" {
		return fallback
	}
	return ws
}

func collectDistinctWorkspaces(threads []*agent.Thread) []string {
	seen := map[string]bool{}
	var out []string
	for _, th := range threads {
		if th.Host != "" && th.Host != "local" {
			continue
		}
		key := projectGroupKey(th, "")
		if key != "" && !seen[key] {
			seen[key] = true
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}
