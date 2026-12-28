package kodoui

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/OpenKodo/kodo/internal/agent"
	"github.com/OpenKodo/kodo/internal/worktree"
	ghostty "github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

type dockTabMeta struct {
	Kind  DockTabKind
	Label string
	Icon  *ui.SVG
}

var allDockTabs = []dockTabMeta{
	{DockFiles, "Files", IconFolder},
	{DockChanges, "Changes", IconGitDiff},
	{DockCommit, "Commit", IconGitCommit},
	{DockTerminal, "Terminal", IconTerminal},
	{DockContext, "Context", IconContext},
	{DockPreview, "Preview", IconGlobe},
	{DockSwarm, "Agents", IconLayers},
}

func (a *App) dockTabLabel(dt dockTabMeta) string {
	switch dt.Kind {
	case DockFiles:
		return a.tr("Files", "文件")
	case DockChanges:
		return a.tr("Changes", "变更")
	case DockCommit:
		return a.tr("Commit", "提交")
	case DockTerminal:
		return a.tr("Terminal", "终端")
	case DockContext:
		return a.tr("Context", "上下文")
	case DockPreview:
		return a.tr("Preview", "预览")
	case DockSwarm:
		return a.tr("Agents", "代理")
	default:
		return dt.Label
	}
}

// renderWorkbenchDock renders the resizable right-hand Side-by-Side Workbench Dock alongside live Center Chat.
func (a *App) renderWorkbenchDock(c *ui.Context, p Palette, t *agent.Thread) {
	ui.Column(c).Fill().MinWidth(0).MinHeight(0).Background(p.Background).
		BorderWidth(0, 0, 0, 1).BorderColor(p.Border).Children(func() {

			// Unified 44px Dock Header Bar: draggable + double-click zoomable compact icon tabs
			ui.Row(c).FillWidth().Height(44).Padding(0, 10+titleBarControlsRightInset()).Background(p.Canvas).
				BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
				Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).DragWindow().Children(func() {

					ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(3).Children(func() {
						for _, dt := range allDockTabs {
							tab := dt
							lbl := a.dockTabLabel(tab)
							isAct := a.DockTab == tab.Kind
							if isAct {
								tb := ui.Row(c).Height(28).Padding(0, 9).Radius(6).Shrink(0).
									Background(p.Card).Border(1, p.Border).AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
								tb.Children(func() {
									ui.Icon(c, tab.Icon).Size(13, 13).TextColor(p.Foreground)
									ui.Text(c, lbl).FontSize(11.5).FontWeight(600).TextColor(p.Foreground).SingleLine()
								})
							} else {
								tb := iconBtn(c, p, tab.Icon, 13.5, false, lbl)
								if tb.Clicked() {
									a.DockTab = tab.Kind
								}
							}
						}
					})

					ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(2).Children(func() {
						maxIcon := IconMaximize
						maxTip := a.tl("Maximize Dock (⌘⌥F)", "Paneli Büyüt (⌘⌥F)")
						if a.DockMaximized {
							maxIcon = IconMinimize
							maxTip = a.tl("Restore Side-by-Side Split (⌘⌥F)", "Yan Yana Bölmeyi Geri Yükle (⌘⌥F)")
						}
						if iconBtn(c, p, maxIcon, 12.5, a.DockMaximized, maxTip).Clicked() {
							a.DockMaximized = !a.DockMaximized
						}
						if iconBtn(c, p, IconX, 13, false, a.tl("Close Dock (⌘⌥B)", "Paneli Kapat (⌘⌥B)")).Clicked() {
							a.DockOpen = false
							a.DockMaximized = false
						}
					})
				})

			// Active Dock Tab Body
			switch a.DockTab {
			case DockFiles:
				a.renderDockFilesTab(c, p, t)
			case DockChanges:
				a.renderDockChangesTab(c, p, t)
			case DockCommit:
				a.renderDockCommitTab(c, p, t)
			case DockTerminal:
				a.renderDockTerminalTab(c, p, t)
			case DockContext:
				a.renderDockContextTab(c, p, t)
			case DockPreview:
				a.renderDockPreviewTab(c, p, t)
			case DockSwarm:
				a.renderDockSwarmTab(c, p, t)
			default:
				a.renderDockChangesTab(c, p, t)
			}
		})
}

// ---------------------------------------------------------------------------
// TAB 1: FILES EXPLORER + FULL-HEIGHT SIDE-BY-SIDE CODE READER
// ---------------------------------------------------------------------------
func (a *App) renderDockFilesTab(c *ui.Context, p Palette, t *agent.Thread) {
	ws := a.Engine.Config.Workspace
	if t != nil && t.Workspace != "" {
		ws = t.Workspace
	}
	entries := worktree.BuildExplorerEntries(ws, a.ExplorerCollapsed, a.ExplorerShowHidden, a.ExplorerFilter)

	ui.Column(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
		// Compact IDE Explorer Toolbar (pure crisp icons — zero bulky text buttons!)
		ui.Row(c).FillWidth().Height(38).Padding(0, 10).BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
			AlignItems(ui.Center).Gap(5).Children(func() {
				if a.SelectedExplorerFile != "" {
					if iconBtn(c, p, IconSidebar, 13, !a.ExplorerHideTree, a.tl("Toggle file tree", "Dosya ağacını göster/gizle")).Clicked() {
						a.ExplorerHideTree = !a.ExplorerHideTree
					}
				}
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					searchInput(c, p, &a.ExplorerFilter, a.tl("Filter files…", "Dosyaları filtrele…"))
				})
				if iconBtn(c, p, IconEye, 13, a.ExplorerShowHidden, a.tl("Toggle hidden dotfiles", "Gizli nokta dosyalarını göster/gizle")).Clicked() {
					a.ExplorerShowHidden = !a.ExplorerShowHidden
				}
				if iconBtn(c, p, IconMinimize, 12.5, false, a.tl("Collapse all folders", "Tüm klasörleri daralt")).Clicked() {
					for _, e := range entries {
						if e.IsDir {
							a.ExplorerCollapsed[e.RelPath] = true
						}
					}
				}
			})

		renderTree := func(splitPane bool) {
			scroll := ui.Scroll(c).Fill().MinHeight(0).Padding(6)
			if splitPane {
				scroll.BorderWidth(0, 1, 0, 0).BorderColor(p.Border).Background(p.Canvas)
			}
			scroll.Children(func() {
				ui.Column(c).FillWidth().Gap(1).Children(func() {
					if len(entries) == 0 {
						ui.Text(c, a.tr("No matching files", "未找到匹配的文件")).FontSize(11.5).TextColor(p.MutedForeground).Padding(10)
					}
					for _, item := range entries {
						ent := item
						isSel := !ent.IsDir && a.SelectedExplorerFile == ent.RelPath
						bg := ui.Transparent
						if isSel {
							bg = p.Card
						}
						indent := float32(6 + ent.Depth*11)
						row := ui.Row(c).FillWidth().Height(24).Padding(0, 6, 0, indent).Radius(5).
							Background(bg).Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(4).Cursor(ui.CursorPointer)
						if isSel {
							row.Border(1, p.Border)
						} else if row.Hovered() {
							row.Background(p.Muted)
						}
						row.Children(func() {
							ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(5).Children(func() {
								if ent.IsDir {
									chev := IconChevronRight
									fIc := IconFolder
									if ent.Expanded {
										chev = IconChevronDown
										fIc = IconFolderOpen
									}
									ui.Icon(c, chev).Size(10, 10).TextColor(p.Faint)
									ui.Icon(c, fIc).Size(12, 12).TextColor(p.MutedForeground)
									ui.Text(c, ent.Name).FontSize(11.5).FontWeight(500).TextColor(p.ForegroundSoft).MaxLines(1)
								} else {
									ui.Icon(c, IconFileCode).Size(11.5, 11.5).TextColor(p.MutedForeground)
									ui.Text(c, ent.Name).Font(monoFont).FontSize(11).TextColor(p.Foreground).MaxLines(1)
								}
							})
							if !splitPane && !ent.IsDir && ent.Lines > 0 {
								ui.Textf(c, "%dL", ent.Lines).Font(monoFont).FontSize(9.5).TextColor(p.Faint).SingleLine()
							}
						})
						if row.Clicked() {
							if ent.IsDir {
								a.ExplorerCollapsed[ent.RelPath] = ent.Expanded
							} else {
								a.SelectedExplorerFile = ent.RelPath
							}
						}
					}
				})
			})
		}

		if a.SelectedExplorerFile == "" {
			renderTree(false)
			return
		}

		if a.ExplorerFullFile == nil {
			a.ExplorerFullFile = map[string]bool{}
		}
		if a.ExplorerTreeWidth < 132 {
			a.ExplorerTreeWidth = 176
		}
		maxPreviewLines := 400
		if a.ExplorerFullFile[a.SelectedExplorerFile] {
			maxPreviewLines = 25000
		}
		content, totalLines, isBin, err := worktree.ReadPreviewFile(ws, a.SelectedExplorerFile, maxPreviewLines)

		renderReader := func() {
			ui.Column(c).Fill().MinWidth(0).MinHeight(0).Children(func() {
				ui.Row(c).FillWidth().Height(32).Padding(0, 10).Background(p.Canvas).
					BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
					Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Text(c, a.SelectedExplorerFile).Font(monoFont).FontSize(11).FontWeight(600).TextColor(p.Foreground).MaxLines(1)
							if totalLines > 0 {
								ui.Textf(c, "%sL", formatIntCommas(totalLines)).Font(monoFont).FontSize(10).TextColor(p.Faint).SingleLine()
							}
						})
						ui.Row(c).Shrink(0).Gap(2).Children(func() {
							if toolbarPill(c, p, IconAt, a.tr("Ask", "引用"), false, false).Clicked() {
								if !slices.Contains(a.AttachedFiles, a.SelectedExplorerFile) {
									a.AttachedFiles = append(a.AttachedFiles, a.SelectedExplorerFile)
								}
								a.ComposerQuote = a.tl(
									fmt.Sprintf("Inspect `%s` (%d lines)", a.SelectedExplorerFile, totalLines),
									fmt.Sprintf("`%s` dosyasını incele (%d satır)", a.SelectedExplorerFile, totalLines),
								)
								c.Toast(a.tl(fmt.Sprintf("Referenced @%s in chat", a.SelectedExplorerFile), fmt.Sprintf("Sohbette @%s referans alındı", a.SelectedExplorerFile)))
							}
							if iconBtn(c, p, IconCopy, 12, false, a.tl("Copy file content", "Dosya içeriğini kopyala")).Clicked() && err == nil && !isBin {
								c.WriteClipboard(content)
								c.Toast(a.tr("Copied file", "已复制文件内容"))
							}
							if iconBtn(c, p, IconX, 12, false, a.tl("Close file", "Dosyayı kapat")).Clicked() {
								a.SelectedExplorerFile = ""
							}
						})
					})

				ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Padding(10, 10).Children(func() {
					if err != nil {
						ui.Text(c, a.tl("Cannot read file: "+err.Error(), "Dosya okunamadı: "+err.Error())).FontSize(12).TextColor(p.Destructive)
						return
					}
					if isBin {
						ui.Text(c, a.tl("[Binary file — cannot display text preview]", "[İkili dosya — metin önizlemesi gösterilemiyor]")).Font(monoFont).FontSize(11.5).TextColor(p.MutedForeground)
						return
					}
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						for idx, line := range strings.Split(content, "\n") {
							lineNum := idx + 1
							lineTxt := line
							lnBox := ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Start)
							lnBox.Children(func() {
								numBtn := ui.Box(c).Width(28).Shrink(0).Cursor(ui.CursorPointer).
									Tooltip(a.tl(fmt.Sprintf("Click to reference %s:%d in chat", filepath.Base(a.SelectedExplorerFile), lineNum), fmt.Sprintf("Sohbette %s:%d referansı eklemek için tıklayın", filepath.Base(a.SelectedExplorerFile), lineNum))).Children(func() {
									ui.Textf(c, "%4d", lineNum).Font(monoFont).FontSize(10).TextColor(p.Faint)
								})
								if numBtn.Clicked() {
									a.ComposerQuote = fmt.Sprintf("%s:%d  %s", a.SelectedExplorerFile, lineNum, strings.TrimSpace(lineTxt))
									c.Toast(a.tl(fmt.Sprintf("Quoted %s:%d into chat", filepath.Base(a.SelectedExplorerFile), lineNum), fmt.Sprintf("%s:%d sohbete alıntılandı", filepath.Base(a.SelectedExplorerFile), lineNum)))
								}
								ui.Box(c).Grow(1).MinWidth(0).Children(func() {
									renderHighlightedCodeLine(c, p, lineTxt)
								})
							})
						}
					})
				})

				if err == nil && !isBin && totalLines > maxPreviewLines {
					ui.Row(c).FillWidth().Height(34).Padding(0, 12).Background(p.Canvas).
						BorderWidth(1, 0, 0, 0).BorderColor(p.Border).
						Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
							ui.Text(c, a.tl(
								fmt.Sprintf("Showing first %d of %s lines", maxPreviewLines, formatIntCommas(totalLines)),
								fmt.Sprintf("İlk %d / %s satır gösteriliyor", maxPreviewLines, formatIntCommas(totalLines)),
							)).FontSize(11).TextColor(p.MutedForeground)
							if toolbarPill(c, p, nil, a.tr("Load full file", "加载完整文件"), false, false).Clicked() {
								a.ExplorerFullFile[a.SelectedExplorerFile] = true
							}
						})
				}
			})
		}

		// Resizable Side-by-Side Explorer Tree + Full-Height Code Reader!
		if a.ExplorerHideTree {
			ui.Box(c).Grow(1).FillWidth().MinHeight(0).Children(renderReader)
		} else {
			ui.Split(c, &a.ExplorerTreeWidth, func() {
				renderTree(true)
			}, func() {
				renderReader()
			}).SplitGap(0).SplitLimits(ui.SplitLimits{
				FirstMin:  132,
				FirstMax:  320,
				SecondMin: 180,
			}).Grow(1).FillWidth().MinHeight(0)
		}
	})
}

// ---------------------------------------------------------------------------
// TAB 2: CHANGES (WIDTH-RESPONSIVE UNIFIED / SPLIT DIFF + HUNK ASK-IN-CHAT)
// ---------------------------------------------------------------------------
func (a *App) renderDockChangesTab(c *ui.Context, p Palette, t *agent.Thread) {
	ws := a.Engine.Config.Workspace
	if t != nil && t.Workspace != "" {
		ws = t.Workspace
	}
	diffs := a.cachedSideBySideDiff(ws, t)

	// Smart ergonomic default: use Unified Diff when Dock is narrow (<680px) so code never wraps at 28 chars!
	useSplit := a.SideBySideDiff
	if !a.DiffModeUserSet {
		useSplit = a.DockMaximized || a.DockWidth >= 680
	}

	ui.Column(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
		ui.Row(c).FillWidth().Padding(7, 10).BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
			Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, a.tl(fmt.Sprintf("%d changed", len(diffs)), fmt.Sprintf("%d değişiklik", len(diffs)))).FontSize(12).FontWeight(600).TextColor(p.Foreground).SingleLine()
					mode := "unified"
					if useSplit {
						mode = "sbs"
					}
					segmentedControl(c, p, []segmentOption{
						{ID: "unified", Label: a.tl("Unified", "Birleşik")},
						{ID: "sbs", Label: a.tl("Split", "Yan Yana")},
					}, mode, func(sel string) {
						a.DiffModeUserSet = true
						a.SideBySideDiff = (sel == "sbs")
						if a.SideBySideDiff && !a.DockMaximized && a.DockWidth < 680 {
							a.DockWidth = 680
						}
					})
				})
				ui.Row(c).Gap(4).Children(func() {
					if iconBtn(c, p, IconRefresh, 12.5, false, a.tl("Refresh diff", "Farkı yenile")).Clicked() && t != nil {
						a.InvalidateGitDockCache()
						a.Engine.RefreshThreadDiff(t.ID)
					}
					if toolbarPill(c, p, IconGitCommit, a.tl("Commit →", "Commit'e git →"), false, false).Clicked() {
						a.InvalidateGitDockCache()
						a.DockTab = DockCommit
					}
				})
			})

		if len(diffs) == 0 {
			ui.Column(c).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(6).Padding(24).Children(func() {
				ui.Icon(c, IconCheck).Size(20, 20).TextColor(p.Success)
				ui.Text(c, a.tl("Working tree is clean", "Çalışma ağacı temiz")).FontSize(13.5).FontWeight(600).TextColor(p.Foreground)
				ui.Text(c, a.tl("All file modifications and untracked files created by Kodo appear here live.", "Kodo tarafından oluşturulan tüm dosya değişiklikleri ve izlenmeyen dosyalar burada canlı görünür.")).
					FontSize(12).TextColor(p.MutedForeground).Wrap()
			})
			return
		}

		if a.SelectedDiffIdx >= len(diffs) {
			a.SelectedDiffIdx = 0
		}
		active := diffs[a.SelectedDiffIdx]

		// Compact changed-files selector list
		ui.Scroll(c).FillWidth().MaxHeight(96).Background(p.Canvas).
			BorderWidth(0, 0, 1, 0).BorderColor(p.Border).Padding(5, 8).Children(func() {
				ui.Column(c).FillWidth().Gap(2).Children(func() {
					for idx, fd := range diffs {
						di := idx
						isSel := di == a.SelectedDiffIdx
						bg := ui.Transparent
						if isSel {
							bg = p.Card
						}
						r := ui.Row(c).FillWidth().Height(25).Padding(0, 8).Radius(6).Background(bg).
							Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
						if isSel {
							r.Border(1, p.Border)
						} else if r.Hovered() {
							r.Background(p.Muted)
						}
						r.Children(func() {
							ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(6).Children(func() {
								stCol := p.Working
								if fd.Status == "A" {
									stCol = p.Success
								} else if fd.Status == "D" {
									stCol = p.Destructive
								}
								ui.Text(c, firstStr(fd.Status, "M")).Font(monoFont).FontSize(10).FontWeight(700).TextColor(stCol).SingleLine()
								ui.Text(c, fd.Path).Font(monoFont).FontSize(11).TextColor(p.Foreground).MaxLines(1)
							})
							ui.Row(c).Shrink(0).Gap(4).Children(func() {
								if fd.Insertions > 0 {
									ui.Textf(c, "+%d", fd.Insertions).Font(monoFont).FontSize(10).TextColor(p.DiffAdded)
								}
								if fd.Deletions > 0 {
									ui.Textf(c, "-%d", fd.Deletions).Font(monoFont).FontSize(10).TextColor(p.DiffRemoved)
								}
							})
						})
						if r.Clicked() {
							a.SelectedDiffIdx = di
						}
					}
				})
			})

		// Active file bar: path + Ask in Chat + Stage + Revert
		ui.Row(c).FillWidth().Padding(5, 10).Background(p.Canvas).
			BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
			Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, active.Path).Font(monoFont).FontSize(11.5).FontWeight(600).TextColor(p.Foreground).MaxLines(1).Grow(1)
				ui.Row(c).Shrink(0).Gap(3).Children(func() {
					if toolbarPill(c, p, IconMessage, a.tl("Ask", "Sor"), false, false).Clicked() {
						if !slices.Contains(a.AttachedFiles, active.Path) {
							a.AttachedFiles = append(a.AttachedFiles, active.Path)
						}
						a.ComposerQuote = a.tl(
							fmt.Sprintf("Diff in %s (+%d -%d)", active.Path, active.Insertions, active.Deletions),
							fmt.Sprintf("%s farkı (+%d -%d)", active.Path, active.Insertions, active.Deletions),
						)
						c.Toast(a.tl(fmt.Sprintf("Quoted %s diff into chat", filepath.Base(active.Path)), fmt.Sprintf("%s farkı sohbete alıntılandı", filepath.Base(active.Path))))
					}
					if toolbarPill(c, p, IconPlus, a.tl("Stage", "Hazırla"), false, false).Clicked() {
						if err := worktree.StageFile(ws, active.Path); err != nil {
							c.Toast(a.tl("Stage failed: "+err.Error(), "Hazırlama başarısız: "+err.Error()))
						} else {
							a.InvalidateGitDockCache()
							c.Toast(a.tl("Staged "+filepath.Base(active.Path), "Hazırlandı: "+filepath.Base(active.Path)))
						}
					}
					if toolbarPill(c, p, IconRollback, a.tl("Revert", "Geri Al"), false, false).Clicked() {
						if err := worktree.DiscardFile(ws, active.Path); err != nil {
							c.Toast(a.tl("Revert failed: "+err.Error(), "Geri alma başarısız: "+err.Error()))
						} else {
							a.InvalidateGitDockCache()
							if t != nil {
								a.Engine.RefreshThreadDiff(t.ID)
							}
							c.Toast(a.tl("Reverted "+filepath.Base(active.Path), "Geri alındı: "+filepath.Base(active.Path)))
						}
					}
				})
			})

		// Diff lines scroll (Unified or Split, with Hunk-level "Ask →" bridge to Chat!)
		ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Padding(8).Children(func() {
			if useSplit {
				ui.Column(c).FillWidth().Border(1, p.Border).Radius(8).Clip().Children(func() {
					for _, r := range active.Rows {
						if r.LeftKind == worktree.DiffHunk {
							hunkTxt := r.LeftText
							ui.Row(c).FillWidth().Padding(3, 8).Background(p.Canvas).
								BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
								Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
									ui.Text(c, hunkTxt).Font(monoFont).FontSize(10).TextColor(p.MutedForeground).MaxLines(1)
									if toolbarPill(c, p, nil, a.tl("Ask →", "Sor →"), false, false).Clicked() {
										a.ComposerQuote = fmt.Sprintf("%s %s", active.Path, hunkTxt)
										c.Toast(a.tl("Quoted diff hunk into chat", "Fark bloğu sohbete alıntılandı"))
									}
								})
							continue
						}
						ui.Row(c).FillWidth().Gap(0).Children(func() {
							a.renderDiffCell(c, p, r.LeftNo, r.LeftText, r.LeftKind, true)
							a.renderDiffCell(c, p, r.RightNo, r.RightText, r.RightKind, false)
						})
					}
				})
			} else {
				// Crisp Unified Diff Table with line numbers + Hunk "Ask →" action!
				ui.Column(c).FillWidth().Border(1, p.Border).Radius(8).Clip().Children(func() {
					for _, r := range active.Rows {
						if r.LeftKind == worktree.DiffHunk {
							hunkTxt := r.LeftText
							ui.Row(c).FillWidth().Padding(3, 8).Background(p.Canvas).
								BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
								Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
									ui.Text(c, hunkTxt).Font(monoFont).FontSize(10).TextColor(p.MutedForeground).MaxLines(1)
									if toolbarPill(c, p, nil, a.tl("Ask →", "Sor →"), false, false).Clicked() {
										a.ComposerQuote = fmt.Sprintf("%s %s", active.Path, hunkTxt)
										c.Toast(a.tl("Quoted diff hunk into chat", "Fark bloğu sohbete alıntılandı"))
									}
								})
							continue
						}
						if r.LeftKind == worktree.DiffContext {
							a.renderUnifiedDiffRow(c, p, r.LeftNo, r.RightNo, " ", r.LeftText, worktree.DiffContext)
						} else {
							if r.LeftKind == worktree.DiffDel {
								a.renderUnifiedDiffRow(c, p, r.LeftNo, 0, "-", r.LeftText, worktree.DiffDel)
							}
							if r.RightKind == worktree.DiffAdd {
								a.renderUnifiedDiffRow(c, p, 0, r.RightNo, "+", r.RightText, worktree.DiffAdd)
							}
						}
					}
				})
			}
		})
	})
}

func (a *App) renderUnifiedDiffRow(c *ui.Context, p Palette, oldNo, newNo int, sign, text string, kind worktree.DiffLineKind) {
	bg := ui.Transparent
	fg := p.ForegroundSoft
	switch kind {
	case worktree.DiffAdd:
		bg = p.DiffAddedBg
		fg = p.DiffAdded
	case worktree.DiffDel:
		bg = p.DiffRemovedBg
		fg = p.DiffRemoved
	}
	lStr, rStr := "", ""
	if oldNo > 0 {
		lStr = fmt.Sprintf("%2d", oldNo)
	}
	if newNo > 0 {
		rStr = fmt.Sprintf("%2d", newNo)
	}
	ui.Row(c).FillWidth().Padding(2, 8).Background(bg).Gap(6).AlignItems(ui.Start).Children(func() {
		ui.Text(c, lStr).Font(monoFont).FontSize(10).TextColor(p.Faint).Width(18).Shrink(0)
		ui.Text(c, rStr).Font(monoFont).FontSize(10).TextColor(p.Faint).Width(18).Shrink(0)
		ui.Text(c, sign).Font(monoFont).FontSize(10.5).TextColor(fg).Width(10).Shrink(0)
		ui.Box(c).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, text).Font(monoFont).FontSize(11).TextColor(fg).Wrap().Selectable()
		})
	})
}

func (a *App) renderDiffCell(c *ui.Context, p Palette, lineNo int, text string, kind worktree.DiffLineKind, rightDivider bool) {
	bg := ui.Transparent
	fg := p.ForegroundSoft
	switch kind {
	case worktree.DiffAdd:
		bg = p.DiffAddedBg
		fg = p.DiffAdded
	case worktree.DiffDel:
		bg = p.DiffRemovedBg
		fg = p.DiffRemoved
	case worktree.DiffEmpty:
		bg = ui.RGBA(128, 128, 138, 0.035)
	}
	noStr := ""
	if lineNo > 0 {
		noStr = fmt.Sprintf("%3d", lineNo)
	}
	bw := float32(0)
	if rightDivider {
		bw = 1
	}
	ui.Row(c).Grow(1).FillHeight().MinWidth(0).Padding(2, 6).Background(bg).
		BorderWidth(0, bw, 0, 0).BorderColor(p.Border).Gap(6).Children(func() {
			ui.Text(c, noStr).Font(monoFont).FontSize(10).TextColor(p.Faint).Width(22).Shrink(0)
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, text).Font(monoFont).FontSize(10.5).TextColor(fg).Wrap().Selectable()
			})
		})
}

func gitCheckbox(c *ui.Context, p Palette, checked bool) ui.Element {
	box := ui.Box(c).Size(15, 15).Radius(4).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	if checked {
		box.Background(p.Primary).Border(1, p.Primary)
	} else {
		bg := p.Card
		if box.Hovered() {
			bg = p.Muted
		}
		box.Background(bg).Border(1, p.BorderStrong)
	}
	box.Children(func() {
		if checked {
			ui.Icon(c, IconCheck).Size(10.5, 10.5).TextColor(p.PrimaryText)
		}
	})
	return box
}

// ---------------------------------------------------------------------------
// TAB 3: COMMIT (GIT STAGE/UNSTAGE, BRANCH SWITCHER, AI MESSAGE & LOG)
// ---------------------------------------------------------------------------
func (a *App) renderDockCommitTab(c *ui.Context, p Palette, t *agent.Thread) {
	ws := a.Engine.Config.Workspace
	if t != nil && t.Workspace != "" {
		ws = t.Workspace
	}
	st := a.cachedGitStatus(ws, t)

	ui.Column(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
		if !st.IsRepo {
			ui.Column(c).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(8).Padding(24).Children(func() {
				ui.Text(c, a.tl("Not a Git Repository", "Git Deposu Değil")).FontSize(13.5).FontWeight(600).TextColor(p.Foreground)
				ui.Text(c, ws).Font(monoFont).FontSize(11).TextColor(p.MutedForeground)
			})
			return
		}

		// 1. Branch Switcher + Sync Toolbar
		ui.Row(c).FillWidth().Padding(7, 10).BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
			Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(6).Children(func() {
				brAnchor := toolbarPill(c, p, IconGitBranch, st.Branch, a.BranchPopoverOpen, true)
				if brAnchor.Clicked() {
					a.BranchPopoverOpen = !a.BranchPopoverOpen
				}
				anchoredPopover(c, p, brAnchor, &a.BranchPopoverOpen, 250, false, false, func() {
					ui.Column(c).FillWidth().Padding(8).Gap(6).Children(func() {
						ui.Text(c, a.tl("Switch or Create Branch", "Dal Değiştir veya Oluştur")).FontSize(10.5).FontWeight(600).TextColor(p.Faint).Padding(2, 4)
						for _, bName := range st.Branches {
							bn := bName
							isCur := bn == st.Branch
							r := ui.Row(c).FillWidth().Padding(5, 8).Radius(6).Justify(ui.SpaceBetween).AlignItems(ui.Center).Cursor(ui.CursorPointer)
							if r.Hovered() || isCur {
								r.Background(p.Muted)
							}
							r.Children(func() {
								ui.Text(c, bn).Font(monoFont).FontSize(11.5).TextColor(p.Foreground)
								if isCur {
									ui.Icon(c, IconCheck).Size(11.5, 11.5).TextColor(p.Ember)
								}
							})
							if r.Clicked() && !isCur {
								if err := worktree.SwitchOrCreateBranch(ws, bn, false); err != nil {
									c.Toast(a.tl("Checkout failed: "+err.Error(), "Checkout başarısız: "+err.Error()))
								} else {
									a.InvalidateGitDockCache()
									if t != nil {
										a.Engine.RefreshThreadDiff(t.ID)
									}
									a.BranchPopoverOpen = false
								}
							}
						}
						ui.Box(c).FillWidth().Height(1).Background(p.Border)
						ui.Row(c).FillWidth().Gap(4).Children(func() {
							in := styledInput(c, p, &a.NewBranchDraft, a.tl("feat/new-branch…", "feat/yeni-dal…"))
							create := in.Submitted()
							if primaryBtn(c, p, a.tl("Create", "Oluştur")).Clicked() {
								create = true
							}
							if create && strings.TrimSpace(a.NewBranchDraft) != "" {
								if err := worktree.SwitchOrCreateBranch(ws, a.NewBranchDraft, true); err != nil {
									c.Toast(a.tl("Branch error: "+err.Error(), "Dal hatası: "+err.Error()))
								} else {
									a.NewBranchDraft = ""
									a.BranchPopoverOpen = false
									a.InvalidateGitDockCache()
									if t != nil {
										a.Engine.RefreshThreadDiff(t.ID)
									}
								}
							}
						})
					})
				})

				ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
					if a.GitBusyOp != "" {
						ui.Spinner(c).Size(12, 12)
					}
					runAsyncGit := func(opName, okMsg string, fn func() error) {
						if a.GitBusyOp != "" {
							return
						}
						a.GitBusyOp = opName
						tid := ""
						if t != nil {
							tid = t.ID
						}
						go func() {
							err := fn()
							a.DispatchUI(func() {
								a.GitBusyOp = ""
								a.InvalidateGitDockCache()
								if tid != "" {
									a.Engine.RefreshThreadDiff(tid)
								}
								if err != nil {
									a.PendingToast = a.tl(opName+" failed: "+err.Error(), opName+" başarısız: "+err.Error())
								} else {
									a.PendingToast = okMsg
								}
							})
						}()
					}
					if toolbarPill(c, p, nil, a.tl("Stash", "Sakla"), a.GitBusyOp == "Stash", false).Clicked() {
						runAsyncGit("Stash", a.tr("Stashed working tree", "已暂存当前工作区修改"), func() error {
							return worktree.StashSave(ws, "kodo stash")
						})
					}
					if len(st.Stashes) > 0 {
						if toolbarPill(c, p, nil, a.tl("Pop", "Saklananı Al"), a.GitBusyOp == "Pop", false).Clicked() {
							runAsyncGit("Pop", a.tr("Restored stashed changes", "已恢复暂存修改"), func() error {
								return worktree.StashPop(ws)
							})
						}
					}
					if toolbarPill(c, p, nil, a.tl("Pull", "Çek"), a.GitBusyOp == "Pull", false).Clicked() {
						runAsyncGit("Pull", a.tr("Pulled latest", "已拉取最新代码"), func() error {
							_, err := worktree.GitPull(ws)
							return err
						})
					}
					if toolbarPill(c, p, nil, a.tl("Push", "Gönder"), a.GitBusyOp == "Push", false).Clicked() {
						runAsyncGit("Push", a.tr("Pushed branch", "已推送分支"), func() error {
							_, err := worktree.GitPush(ws)
							return err
						})
					}
				})
			})

		// 2. Commit Message Box (✨ AI Generate icon tucked inside top-right + full-width Commit button)
		ui.Column(c).FillWidth().Padding(10, 12).
			BorderWidth(0, 0, 1, 0).BorderColor(p.Border).Gap(8).Children(func() {
				box := ui.Row(c).FillWidth().Padding(8, 8, 8, 10).Radius(8).Background(p.Canvas).Border(1, p.BorderStrong).
					AlignItems(ui.Start).Gap(6)
				box.Children(func() {
					ta := ui.TextAreaBase(c, &a.CommitMessageDraft).Grow(1).MinWidth(0).Lines(2, 5).
						FontSize(12.5).LineHeight(1.45).TextColor(p.Foreground).
						Placeholder(a.tl("Commit message…", "Commit mesajı…")).PlaceholderColor(p.Faint)
					ta.OnTextKey(func(k ui.TextKey) bool {
						if k.Key == ui.KeyEnter && (k.Mods&ui.Cmd) != 0 {
							msg := strings.TrimSpace(k.Text())
							if msg != "" && (len(st.Staged) > 0 || len(st.Unstaged) > 0) {
								if len(st.Staged) == 0 && len(st.Unstaged) > 0 {
									_ = worktree.StageAll(ws)
								}
								if err := worktree.CommitStaged(ws, msg); err != nil {
									a.PendingToast = a.tl("Commit failed: "+err.Error(), "Commit başarısız: "+err.Error())
								} else {
									k.SetText("")
									a.CommitMessageDraft = ""
									a.InvalidateGitDockCache()
									if t != nil {
										a.Engine.RefreshThreadDiff(t.ID)
									}
									a.PendingToast = a.tl("Committed changes", "Değişiklikler commitlendi")
								}
							}
							return true
						}
						return false
					})

					if a.GeneratingCommitMsg {
						ui.Box(c).Size(24, 24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Spinner(c).Size(12, 12)
						})
					} else {
						aiBtn := iconBtn(c, p, IconSparkles, 13, false, a.tl("Generate commit message with AI", "AI ile commit mesajı oluştur"))
						if aiBtn.Clicked() {
							a.GeneratingCommitMsg = true
							tid := ""
							if t != nil {
								tid = t.ID
							}
							a.Engine.GenerateCommitMessage(tid, func(msg string, err error) {
								a.DispatchUI(func() {
									a.GeneratingCommitMsg = false
									if err == nil && msg != "" {
										a.CommitMessageDraft = msg
									}
								})
							})
						}
					}
				})

				canCommit := strings.TrimSpace(a.CommitMessageDraft) != "" && (len(st.Staged) > 0 || len(st.Unstaged) > 0)
				btnBg := p.Muted
				btnFg := p.MutedForeground
				if canCommit {
					btnBg = p.Primary
					btnFg = p.PrimaryText
				}
				commitLbl := a.tl("Commit", "Commit Et")
				if len(st.Staged) == 0 && len(st.Unstaged) > 0 {
					commitLbl = a.tl("Stage All & Commit", "Tümünü Hazırla ve Commit Et")
				}
				commitBtn := ui.Row(c).FillWidth().Height(32).Radius(8).Background(btnBg).
					AlignItems(ui.Center).Justify(ui.Center).Gap(6).Cursor(ui.CursorPointer)
				commitBtn.Children(func() {
					ui.Text(c, commitLbl).FontSize(12.5).FontWeight(600).TextColor(btnFg).SingleLine()
					ui.Text(c, "⌘↵").Font(monoFont).FontSize(10.5).TextColor(btnFg).Opacity(0.75).SingleLine()
				})
				if canCommit && commitBtn.Clicked() {
					if len(st.Staged) == 0 && len(st.Unstaged) > 0 {
						_ = worktree.StageAll(ws)
					}
					if err := worktree.CommitStaged(ws, a.CommitMessageDraft); err != nil {
						c.Toast(a.tl("Commit failed: "+err.Error(), "Commit başarısız: "+err.Error()))
					} else {
						a.CommitMessageDraft = ""
						a.InvalidateGitDockCache()
						if t != nil {
							a.Engine.RefreshThreadDiff(t.ID)
						}
						c.Toast(a.tl("Committed to "+st.Branch, st.Branch+" dalına commitlendi"))
					}
				}
			})

		// 3. Lightweight IDE Checkbox File Lists + Commit History (zero heavy gray boxes per file!)
		ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Padding(10, 12).Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {

				renderGitFileRow := func(item worktree.GitFileChange, isStaged bool) {
					checked := isStaged
					cbClicked := false
					discardClicked := false
					r := ui.Row(c).FillWidth().Height(26).Padding(0, 6).Radius(5).
						Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Cursor(ui.CursorPointer).
						Tooltip(a.tr("Click to inspect diff in Changes", "点击在变更面板查看 Diff"))
					if r.Hovered() {
						r.Background(p.Canvas)
					}
					hovered := r.Hovered()
					r.Children(func() {
						ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(7).Children(func() {
							if gitCheckbox(c, p, checked).Clicked() {
								cbClicked = true
								if !checked {
									_ = worktree.StageFile(ws, item.Path)
								} else {
									_ = worktree.UnstageFile(ws, item.Path)
								}
								a.InvalidateGitDockCache()
								if t != nil {
									a.Engine.RefreshThreadDiff(t.ID)
								}
							}
							codeCol := p.Working
							if item.Code == "A" || isStaged {
								codeCol = p.Success
							} else if item.Code == "D" {
								codeCol = p.Destructive
							} else if item.Code == "?" {
								codeCol = p.MutedForeground
							}
							ui.Text(c, item.Code).Font(monoFont).FontSize(10.5).FontWeight(700).TextColor(codeCol).Width(10).Shrink(0)
							ui.Text(c, item.Name).FontSize(12).FontWeight(500).TextColor(p.Foreground).SingleLine()
							if item.Dir != "" {
								ui.Text(c, item.Dir).FontSize(11).TextColor(p.Faint).MaxLines(1)
							}
						})
						if hovered && !isStaged {
							if iconBtn(c, p, IconRollback, 11.5, false, a.tl("Discard file changes", "Dosya değişikliklerini at")).Clicked() {
								discardClicked = true
								_ = worktree.DiscardFile(ws, item.Path)
								a.InvalidateGitDockCache()
								if t != nil {
									a.Engine.RefreshThreadDiff(t.ID)
								}
							}
						}
					})
					if !cbClicked && !discardClicked && r.Clicked() {
						diffs := a.cachedSideBySideDiff(ws, t)
						matched := false
						for di, df := range diffs {
							if df.Path == item.Path {
								a.SelectedDiffIdx = di
								matched = true
								break
							}
						}
						if matched || len(diffs) > 0 {
							a.DockTab = DockChanges
						} else {
							a.SelectedExplorerFile = item.Path
							a.DockTab = DockFiles
						}
					}
				}

				// Staged Changes
				if len(st.Staged) > 0 {
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						ui.Row(c).FillWidth().Padding(2, 6).AlignItems(ui.Center).Gap(7).Children(func() {
							if gitCheckbox(c, p, true).Clicked() {
								_ = worktree.UnstageAll(ws)
								a.InvalidateGitDockCache()
								if t != nil {
									a.Engine.RefreshThreadDiff(t.ID)
								}
							}
							ui.Text(c, a.tl(fmt.Sprintf("Staged Changes (%d)", len(st.Staged)), fmt.Sprintf("Hazırlanan Değişiklikler (%d)", len(st.Staged)))).FontSize(11.5).FontWeight(600).TextColor(p.MutedForeground)
						})
						for _, fc := range st.Staged {
							renderGitFileRow(fc, true)
						}
					})
				}

				// Unstaged Changes
				ui.Column(c).FillWidth().Gap(2).Children(func() {
					ui.Row(c).FillWidth().Padding(2, 6).AlignItems(ui.Center).Gap(7).Children(func() {
						if len(st.Unstaged) > 0 {
							if gitCheckbox(c, p, false).Clicked() {
								_ = worktree.StageAll(ws)
								a.InvalidateGitDockCache()
								if t != nil {
									a.Engine.RefreshThreadDiff(t.ID)
								}
							}
						}
						ui.Text(c, a.tl(fmt.Sprintf("Changes (%d)", len(st.Unstaged)), fmt.Sprintf("Değişiklikler (%d)", len(st.Unstaged)))).FontSize(11.5).FontWeight(600).TextColor(p.MutedForeground)
					})
					for _, fc := range st.Unstaged {
						renderGitFileRow(fc, false)
					}
				})

				// Recent Commits Log (clean borderless HEAD commit history)
				if len(st.Commits) > 0 {
					ui.Column(c).FillWidth().Gap(2).PaddingTop(4).BorderWidth(1, 0, 0, 0).BorderColor(p.Border).Children(func() {
						ui.Row(c).FillWidth().Padding(4, 6).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Icon(c, IconHistory).Size(12, 12).TextColor(p.Faint)
							ui.Text(c, "HEAD").FontSize(11).FontWeight(600).TextColor(p.MutedForeground)
						})
						for _, cm := range st.Commits {
							entry := cm
							isOpen := a.SelectedCommitHash == entry.Hash
							r := ui.Column(c).FillWidth().Padding(5, 6).Radius(6).Gap(2).Cursor(ui.CursorPointer)
							if r.Hovered() || isOpen {
								r.Background(p.Canvas)
							}
							r.Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
									ui.Text(c, entry.Short).Font(monoFont).FontSize(11).TextColor(p.MutedForeground).SingleLine()
									ui.Text(c, entry.Subject).FontSize(12).FontWeight(500).TextColor(p.Foreground).MaxLines(1)
								})
								ui.Textf(c, "%s · %s", entry.Author, entry.RelativeTime).FontSize(10.5).TextColor(p.Faint).PaddingLeft(56)
							})
							if r.Clicked() {
								if isOpen {
									a.SelectedCommitHash = ""
								} else {
									a.SelectedCommitHash = entry.Hash
								}
							}
							if isOpen {
								cDiffs := worktree.CommitDiff(ws, entry.Hash)
								ui.Column(c).FillWidth().Padding(6, 10).Radius(6).Background(p.Canvas).Gap(2).Children(func() {
									for _, cdf := range cDiffs {
										ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
											ui.Text(c, cdf.Path).Font(monoFont).FontSize(10.5).TextColor(p.ForegroundSoft)
											ui.Textf(c, "+%d -%d", cdf.Insertions, cdf.Deletions).Font(monoFont).FontSize(10).TextColor(p.MutedForeground)
										})
									}
								})
							}
						}
					})
				}
			})
		})
	})
}

// ---------------------------------------------------------------------------
// TAB 4: MULTI-TAB PERSISTENT INTERACTIVE PTY TERMINAL (GHOSTTY NATIVE GPU + FALLBACK)
// ---------------------------------------------------------------------------
func (a *App) renderDockTerminalTab(c *ui.Context, p Palette, t *agent.Thread) {
	if t == nil {
		return
	}
	activeTab := a.Engine.EnsurePTYTab(t.ID)

	ui.Column(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
		// Multi-Tab PTY Header Bar: [Terminal 1 ×] [Terminal 2 ×] [+] ... [Ctrl+C] [Clear] [Fix in Chat]
		ui.Row(c).FillWidth().Padding(6, 10).Background(p.Canvas).
			BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
			Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(4).Children(func() {
					for idx, tab := range t.PTYTabs {
						ti := idx
						isAct := ti == t.ActivePTY
						bg := ui.Transparent
						if isAct {
							bg = p.Card
						}
						closeClicked := false
						tb := ui.Row(c).Height(25).Padding(0, 8).Radius(6).Background(bg).
							AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
						if isAct {
							tb.Border(1, p.Border)
						}
						tb.Children(func() {
							ui.Box(c).Size(5.5, 5.5).Radius(3).Background(p.Success)
							ui.Text(c, tab.Title).Font(monoFont).FontSize(11).TextColor(p.Foreground).SingleLine()
							if len(t.PTYTabs) > 1 {
								xb := ui.Box(c).Size(14, 14).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
									ui.Icon(c, IconX).Size(9.5, 9.5).TextColor(p.Faint)
								})
								if xb.Clicked() {
									closeClicked = true
								}
							}
						})
						if closeClicked {
							a.Engine.ClosePTYTab(t.ID, ti)
						} else if tb.Clicked() {
							a.Engine.SelectPTYTab(t.ID, ti)
						}
					}
					if iconBtn(c, p, IconPlus, 12.5, false, a.tr("New terminal tab", "新建终端标签页")).Clicked() {
						a.Engine.NewPTYTab(t.ID)
					}
				})

				ui.Row(c).Shrink(0).Gap(4).Children(func() {
					if toolbarPill(c, p, nil, "Ctrl+C", false, false).Clicked() {
						a.Engine.InterruptPTY(t.ID)
					}
					if toolbarPill(c, p, nil, a.tr("Clear", "清屏"), false, false).Clicked() {
						a.Engine.ClearPTY(t.ID)
					}
					if activeTab != nil {
						if toolbarPill(c, p, IconSparkles, a.tr("Fix in Chat", "发送到对话修复"), false, false).Clicked() {
							tail := activeTab.TailText(2000)
							if tail != "" {
								a.Engine.SubmitOrQueuePrompt(t.ID, a.tl("Diagnose and fix this terminal error:\n```\n"+tail+"\n```", "Bu terminal hatasını teşhis et ve düzelt:\n```\n"+tail+"\n```"), nil, nil)
								c.Toast(a.tr("Sent terminal output to Kodo", "已将终端输出发送给 Kodo"))
							}
						}
					}
				})
			})

		// Primary Engine: True 120fps Ghostty (libghostty-vt) Native GPU Terminal View!
		if activeTab != nil && activeTab.Ghostty != nil {
			activeTab.SyncTheme(p.Dark, a.Engine.Config.UI.CodeFont)
			ghostty.View(c, activeTab.Ghostty).Label(a.tl("Ghostty terminal", "Ghostty terminali")).Grow(1).FillWidth().MinHeight(0).AutoFocus()
			return
		}

		// Headless CI / Fallback PTY Canvas when libghostty-vt is unavailable
		var sess = a.Engine.EnsurePTY(t.ID)
		out := ""
		if sess != nil {
			out = trimTrailingBarePrompt(sess.Output())
		}
		shortWS := filepath.Base(t.Workspace)
		if t.Branch != "" && t.Branch != shortWS {
			shortWS += " (" + t.Branch + ")"
		}
		var termIn ui.Element
		termCanvas := ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Background(p.Background).
			Padding(12, 14).Cursor(ui.CursorText)
		termCanvas.Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				if strings.TrimSpace(out) != "" {
					renderColoredPTY(c, p, strings.TrimRight(out, "\n"))
				} else {
					ui.Textf(c, "zsh · %s", shortWS).Font(monoFont).FontSize(11).TextColor(p.Faint)
				}
				// Inline active shell prompt line right at the live cursor position!
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).PaddingTop(2).Children(func() {
					ui.Text(c, filepath.Base(t.Workspace)+" $").Font(monoFont).FontSize(11.5).FontWeight(600).TextColor(p.Success).SingleLine()
					if strings.TrimSpace(a.TerminalInput) == "" {
						// Crisp solid terminal block cursor affordance when idle
						ui.Box(c).Size(7, 14).Background(p.Foreground).Opacity(0.72).Shrink(0)
					}
					termIn = ui.TextInputBase(c, &a.TerminalInput).Grow(1).MinWidth(0).
						Label(a.tl("Terminal command input", "Terminal komut girişi")).
						Font(monoFont).FontSize(11.5).TextColor(p.Foreground)
					termIn.OnTextKey(func(k ui.TextKey) bool {
						// Real Ctrl+C interrupt & Ctrl+L clear shortcuts!
						if (k.Mods&ui.Ctrl) != 0 && k.Key == ui.KeyC {
							a.Engine.InterruptPTY(t.ID)
							k.SetText("")
							a.TerminalInput = ""
							a.TerminalHistIdx = -1
							return true
						}
						if (k.Mods&ui.Ctrl) != 0 && k.Key == ui.KeyL {
							a.Engine.ClearPTY(t.ID)
							return true
						}
						// Up/Down shell command history recall!
						if k.Key == ui.KeyUp && k.Mods == 0 && len(a.TerminalHistory) > 0 {
							if a.TerminalHistIdx < 0 {
								a.TerminalHistIdx = len(a.TerminalHistory) - 1
							} else if a.TerminalHistIdx > 0 {
								a.TerminalHistIdx--
							}
							val := a.TerminalHistory[a.TerminalHistIdx]
							k.SetText(val)
							a.TerminalInput = val
							return true
						}
						if k.Key == ui.KeyDown && k.Mods == 0 && a.TerminalHistIdx >= 0 {
							a.TerminalHistIdx++
							if a.TerminalHistIdx >= len(a.TerminalHistory) {
								a.TerminalHistIdx = -1
								k.SetText("")
								a.TerminalInput = ""
							} else {
								val := a.TerminalHistory[a.TerminalHistIdx]
								k.SetText(val)
								a.TerminalInput = val
							}
							return true
						}
						return false
					})
					if termIn.Submitted() && strings.TrimSpace(a.TerminalInput) != "" {
						cmdLine := strings.TrimSpace(a.TerminalInput)
						a.TerminalHistory = append(a.TerminalHistory, cmdLine)
						a.TerminalHistIdx = -1
						a.TerminalInput = ""
						a.Engine.WritePTY(t.ID, cmdLine)
					}
				})
			})
		})
		if termCanvas.Clicked() {
			termIn.Focus()
		}
	})
}

func trimTrailingBarePrompt(out string) string {
	trimmed := strings.TrimRight(out, " \t\r\n")
	if trimmed == "" {
		return ""
	}
	lines := strings.Split(trimmed, "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	// Strip trailing idle zsh/bash prompt line so our inline active cursor prompt never double-prints!
	if strings.HasSuffix(last, "%") || strings.HasSuffix(last, "$") || strings.HasSuffix(last, "❯") || strings.HasSuffix(last, "#") {
		if len(last) <= 72 {
			lines = lines[:len(lines)-1]
			return strings.Join(lines, "\n")
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// TAB 5: PREVIEW & CONTROLLABLE BROWSER
// ---------------------------------------------------------------------------
func (a *App) renderDockPreviewTab(c *ui.Context, p Palette, t *agent.Thread) {
	if a.PreviewMode == "" {
		a.PreviewMode = "browser"
	}
	ui.Column(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
		ui.Row(c).FillWidth().Padding(7, 10).BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
			Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(6).Children(func() {
				segmentedControl(c, p, []segmentOption{
					{ID: "browser", Label: a.tr("Web Browser", "内置浏览器")},
					{ID: "artifact", Label: a.tr("Live Artifact", "实时产物")},
					{ID: "media", Label: a.tr("Media Studio", "媒体工坊")},
				}, a.PreviewMode, func(m string) {
					a.PreviewMode = m
				})
				if a.PreviewMode == "artifact" && a.ArtifactCode != "" {
					ui.Row(c).Gap(4).Children(func() {
						if toolbarPill(c, p, IconCode, a.tl("Source", "Kaynak"), a.ArtifactSourceMode, false).Clicked() {
							a.ArtifactSourceMode = !a.ArtifactSourceMode
						}
						if toolbarPill(c, p, IconCopy, a.tl("Copy", "Kopyala"), false, false).Clicked() {
							c.WriteClipboard(a.ArtifactCode)
							c.Toast(a.tl("Copied artifact source", "Çıktı kaynağı kopyalandı"))
						}
					})
				}
			})

		if a.PreviewMode == "media" {
			a.renderDockMediaStudio(c, p, t)
			return
		}

		if a.PreviewMode == "artifact" {
			if a.ArtifactCode == "" {
				ui.Column(c).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(6).Padding(24).Children(func() {
					ui.Icon(c, IconPlay).Size(20, 20).TextColor(p.MutedForeground)
					ui.Text(c, a.tl("No Live Artifact Open", "Açık Canlı Çıktı Yok")).FontSize(13.5).FontWeight(600).TextColor(p.Foreground)
					ui.Text(c, a.tl("Click 'Preview' on any HTML, SVG, or Mermaid block in the conversation to render it side-by-side.", "Sohbetteki herhangi bir HTML, SVG veya Mermaid bloğunda 'Önizleme' seçeneğine tıklayarak yan yana görüntüleyin.")).
						FontSize(12).TextColor(p.MutedForeground).Wrap()
				})
				return
			}
			if !a.ArtifactSourceMode && a.artifactWV != nil {
				ui.WebView(c, a.artifactWV).Grow(1).FillWidth().MinHeight(0)
			} else if !a.ArtifactSourceMode && strings.EqualFold(a.ArtifactLang, "svg") {
				if parsedSVG, err := ui.ParseSVG([]byte(a.ArtifactCode)); err == nil && parsedSVG != nil {
					ui.Column(c).Grow(1).FillWidth().MinHeight(0).Padding(20).AlignItems(ui.Center).Justify(ui.Center).Background(p.Canvas).Children(func() {
						ui.Box(c).Padding(24).Radius(12).Background(p.Card).Border(1, p.Border).Children(func() {
							ui.Icon(c, parsedSVG).Size(360, 220)
						})
					})
					return
				}
				ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Padding(12).Children(func() {
					ui.Text(c, a.ArtifactCode).Font(monoFont).FontSize(11.5).TextColor(p.ForegroundSoft).Wrap().Selectable()
				})
			} else {
				ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Padding(12).Children(func() {
					ui.Text(c, a.ArtifactCode).Font(monoFont).FontSize(11.5).TextColor(p.ForegroundSoft).Wrap().Selectable()
				})
			}
			return
		}

		// Built-in Controllable WebView Browser (clean Arc/Safari address bar — zero bulky [Go] button!)
		wv := a.ensureBrowserWV()
		ui.Row(c).FillWidth().Padding(6, 10).Background(p.Canvas).
			BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
			AlignItems(ui.Center).Gap(4).Children(func() {
				if iconBtn(c, p, IconArrowLeft, 12.5, false, a.tl("Back", "Geri")).Clicked() && wv != nil {
					wv.Page().GoBack()
				}
				if iconBtn(c, p, IconArrowRight, 12.5, false, a.tl("Forward", "İleri")).Clicked() && wv != nil {
					wv.Page().GoForward()
				}
				if iconBtn(c, p, IconRefresh, 12.5, false, a.tl("Reload", "Yenile")).Clicked() && wv != nil {
					wv.Page().Reload()
				}
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					in := styledInput(c, p, &a.BrowserURL, "http://localhost:3000 or https://…  (↵)")
					if in.Submitted() {
						_ = a.OpenURL(a.BrowserURL)
					}
				})
				if t != nil {
					if toolbarPill(c, p, IconCamera, a.tl("Send to Chat", "Sohbete Gönder"), false, false).Clicked() {
						if wv != nil {
							if pPath, _, err := a.CaptureScreenshot(context.Background()); err == nil {
								a.Engine.SubmitOrQueuePrompt(t.ID, a.tl("Inspect this live browser screenshot for any layout, alignment, spacing, or contrast issues.", "Bu canlı tarayıcı ekran görüntüsünü düzen, hizalama, boşluk veya kontrast sorunları açısından incele."), nil, []agent.Attachment{{
									Path: pPath, Name: filepath.Base(pPath), IsImage: true, Mime: "image/png",
								}})
								c.Toast(a.tl("Sent browser screenshot to Kodo", "Tarayıcı ekran görüntüsü Kodo'ya gönderildi"))
							}
						}
					}
				}
			})

		if wv == nil {
			ui.Column(c).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(8).Padding(28).Background(p.Canvas).Children(func() {
				ui.Box(c).Size(42, 42).Radius(10).Background(p.Card).Border(1, p.Border).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, IconGlobe).Size(20, 20).TextColor(p.MutedForeground)
				})
				ui.Text(c, a.tl("Controllable Localhost & Web Preview", "Kontrol Edilebilir Localhost ve Web Önizleme")).FontSize(13.5).FontWeight(600).TextColor(p.Foreground)
				ui.Text(c, a.tl("Enter a dev server URL above or ask Kodo to open & visually verify your UI via browser_open and browser_screenshot.", "Yukarıya bir geliştirme sunucusu URL'si girin veya Kodo'dan browser_open ve browser_screenshot ile arayüzünüzü açıp görsel olarak doğrulamasını isteyin.")).
					FontSize(12).TextColor(p.MutedForeground).Wrap()
			})
			return
		}
		ui.WebView(c, wv).Grow(1).FillWidth().MinHeight(0)
	})
}

// renderDockMediaStudio renders OpenKodo's native Image & Video Generation Studio directly inside the IDE workbench!
func (a *App) renderDockMediaStudio(c *ui.Context, p Palette, t *agent.Thread) {
	ws := a.Engine.Config.Workspace
	if t != nil && t.Workspace != "" {
		ws = t.Workspace
	}
	if a.MediaStudioKind != "video" {
		a.MediaStudioKind = "image"
	}
	if a.MediaStudioSize == "" {
		a.MediaStudioSize = "1024x1024"
	}
	if a.MediaStudioSeconds <= 0 {
		a.MediaStudioSeconds = 5
	}
	if a.MediaStudioRes == "" {
		a.MediaStudioRes = "720p"
	}

	candidates := a.Engine.Config.ActiveModelsByKind(a.MediaStudioKind)
	activeLabel := a.MediaStudioModel
	if activeLabel == "" && len(candidates) > 0 {
		a.MediaStudioModel = candidates[0].Provider.ID + ":" + candidates[0].Model.ID
		activeLabel = candidates[0].Model.Name
	} else if activeLabel != "" {
		for _, cand := range candidates {
			ref := cand.Provider.ID + ":" + cand.Model.ID
			if ref == a.MediaStudioModel || cand.Model.ID == a.MediaStudioModel {
				activeLabel = cand.Model.Name
				break
			}
		}
	}
	if activeLabel == "" {
		activeLabel = a.tr("Sync /models to load", "请同步 /models 模型")
	}

	ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Padding(14, 16, 28, 16).Children(func() {
		ui.Column(c).FillWidth().Gap(14).Children(func() {

			// 1. Studio Mode Header: [Image Asset | Video Clip] + Synced OpenKodo Media Model Picker
			ui.Column(c).FillWidth().Padding(14, 16).Radius(12).Background(p.Card).Border(1, p.Border).Gap(12).Children(func() {
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
					ui.Column(c).Gap(2).Children(func() {
						ui.Text(c, a.tr("OpenKodo Multimodal Media Studio", "OpenKodo 多模态图像与视频工坊")).
							FontSize(13.5).FontWeight(600).TextColor(p.Foreground)
						ui.Text(c, a.tr("Generate production UI assets, illustrations, and MP4 motion clips directly into your workspace.", "调用 OpenKodo 图像与视频模型，直接生成素材写入项目工作区并嵌入代码。")).
							FontSize(11.5).TextColor(p.MutedForeground).Wrap()
					})
					segmentedControl(c, p, []segmentOption{
						{ID: "image", Label: a.tr("Image", "图片模型")},
						{ID: "video", Label: a.tr("Video", "视频模型")},
					}, a.MediaStudioKind, func(k string) {
						if a.MediaStudioKind != k {
							a.MediaStudioKind = k
							a.MediaStudioModel = ""
						}
					})
				})

				// Synced Model Selector + ↻ Sync button
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, a.tr("Active Model", "生成模型")).FontSize(11.5).FontWeight(500).TextColor(p.MutedForeground).Shrink(0)
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						modIc := IconCamera
						if a.MediaStudioKind == "video" {
							modIc = IconVideo
						}
						modAnchor := toolbarPill(c, p, modIc, truncateSingle(activeLabel, 28), a.MediaModelPopover, true)
						if modAnchor.Clicked() {
							a.MediaModelPopover = !a.MediaModelPopover
						}
						anchoredPopover(c, p, modAnchor, &a.MediaModelPopover, 290, true, true, func() {
							ui.Column(c).FillWidth().Padding(6).Gap(2).Children(func() {
								hdrTxt := a.tr("Synced Image Models (/v1/models)", "已同步图片模型 (/v1/models)")
								if a.MediaStudioKind == "video" {
									hdrTxt = a.tr("Synced Video Models (/v1/models)", "已同步视频模型 (/v1/models)")
								}
								ui.Text(c, hdrTxt).FontSize(10.5).FontWeight(600).TextColor(p.Faint).Padding(4, 8)
								if len(candidates) == 0 {
									ui.Text(c, a.tr("No media models synced yet. Click ↻ to fetch from OpenKodo /models.", "尚未同步媒体模型，请点击 ↻ 从 OpenKodo 接口拉取。")).
										FontSize(11.5).TextColor(p.MutedForeground).Padding(8).Wrap()
								}
								for _, cand := range candidates {
									item := cand
									itemRef := item.Provider.ID + ":" + item.Model.ID
									sel := itemRef == a.MediaStudioModel
									r := ui.Row(c).FillWidth().Height(28).Padding(0, 8).Radius(6).
										Justify(ui.SpaceBetween).AlignItems(ui.Center).Cursor(ui.CursorPointer)
									if sel || r.Hovered() {
										r.Background(p.Muted)
									}
									r.Children(func() {
										ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(6).Children(func() {
											providerBadge(c, p, item.Provider.Type, 15)
											ui.Text(c, item.Model.Name).FontSize(12).FontWeight(500).TextColor(p.Foreground).MaxLines(1)
										})
										if sel {
											ui.Icon(c, IconCheck).Size(11.5, 11.5).TextColor(p.Foreground)
										}
									})
									if r.Clicked() {
										a.MediaStudioModel = itemRef
										a.MediaModelPopover = false
									}
								}
							})
						})

						if iconBtn(c, p, IconRefresh, 12.5, false, a.tr("Sync /models from OpenKodo", "从 OpenKodo 同步模型列表")).Clicked() {
							a.Engine.SyncAllProviderModels()
							c.Toast(a.tr("Syncing /models catalog…", "正在同步最新模型列表…"))
						}
					})
				})

				// Aspect Ratio / Duration & Resolution + Workspace Output Path
				if a.MediaStudioKind == "image" {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, a.tr("Aspect & Size", "尺寸比例")).FontSize(11.5).FontWeight(500).TextColor(p.MutedForeground)
						segmentedControl(c, p, []segmentOption{
							{ID: "1024x1024", Label: "1:1 (1024)"},
							{ID: "1536x1024", Label: a.tl("16:10 Wide", "16:10 Geniş")},
							{ID: "1024x1536", Label: a.tl("10:16 Tall", "10:16 Uzun")},
						}, a.MediaStudioSize, func(sz string) {
							a.MediaStudioSize = sz
						})
					})
				} else {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
						ui.Text(c, a.tr("Duration & Resolution", "时长与清晰度")).FontSize(11.5).FontWeight(500).TextColor(p.MutedForeground)
						ui.Row(c).Gap(6).Children(func() {
							secCur := "5"
							if a.MediaStudioSeconds >= 10 {
								secCur = "10"
							}
							segmentedControl(c, p, []segmentOption{
								{ID: "5", Label: "5s"},
								{ID: "10", Label: "10s"},
							}, secCur, func(v string) {
								if v == "10" {
									a.MediaStudioSeconds = 10
								} else {
									a.MediaStudioSeconds = 5
								}
							})
							segmentedControl(c, p, []segmentOption{
								{ID: "720p", Label: "720p"},
								{ID: "1080p", Label: "1080p"},
							}, a.MediaStudioRes, func(r string) {
								a.MediaStudioRes = r
							})
						})
					})
				}

				outPlaceholder := "assets/generated/hero.png"
				if a.MediaStudioKind == "video" {
					outPlaceholder = "assets/generated/demo.mp4"
				}
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					ui.Text(c, a.tr("Workspace Save Path", "工作区输出路径")).FontSize(11.5).FontWeight(500).TextColor(p.MutedForeground)
					styledInput(c, p, &a.MediaStudioOutPath, outPlaceholder)
				})

				// Prompt TextArea
				promptPh := a.tr("Describe the UI illustration, hero banner, icon, or product render…", "描述要生成的 UI 插画、产品视觉图或图标细节…")
				if a.MediaStudioKind == "video" {
					promptPh = a.tr("Describe camera motion, lighting, subject action, and mood…", "描述视频镜头运动、光影质感与画面主体动作…")
				}
				ui.Box(c).FillWidth().Padding(8, 10).Radius(9).Background(p.Canvas).Border(1, p.BorderStrong).Children(func() {
					ui.TextAreaBase(c, &a.MediaStudioPrompt).FillWidth().Lines(3, 7).
						FontSize(13).LineHeight(1.5).TextColor(p.Foreground).
						Placeholder(promptPh).PlaceholderColor(p.Faint)
				})

				// Generate Action Row
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(6).Children(func() {
						if a.MediaStudioBusy {
							ui.Spinner(c).Size(12, 12)
						}
						if a.MediaStudioStatus != "" {
							stCol := p.MutedForeground
							if strings.HasPrefix(a.MediaStudioStatus, "Error:") || strings.HasPrefix(a.MediaStudioStatus, "Hata:") {
								stCol = p.Destructive
							} else if strings.HasPrefix(a.MediaStudioStatus, "Saved ") || strings.HasPrefix(a.MediaStudioStatus, "Kaydedildi ") {
								stCol = p.Success
							}
							ui.Text(c, a.MediaStudioStatus).Font(monoFont).FontSize(11).TextColor(stCol).MaxLines(1)
						}
					})

					btnLbl := a.tr("Generate Image", "生成图片")
					if a.MediaStudioKind == "video" {
						btnLbl = a.tr("Render Video", "生成视频")
					}
					canGen := !a.MediaStudioBusy && strings.TrimSpace(a.MediaStudioPrompt) != ""
					if canGen {
						if primaryBtn(c, p, btnLbl).Clicked() {
							a.runMediaStudioGeneration(ws, t)
						}
					} else {
						ui.Row(c).Height(30).Padding(0, 14).Radius(7).Background(p.Muted).
							AlignItems(ui.Center).Opacity(0.55).Children(func() {
								ui.Text(c, btnLbl).FontSize(12).FontWeight(500).TextColor(p.MutedForeground)
							})
					}
				})
			})

			// 2. Live Workspace Asset Preview & 1-Click Code Integration Card
			if a.MediaStudioLastFile != "" {
				ui.Column(c).FillWidth().Padding(12, 14).Radius(12).Background(p.Card).Border(1, p.Border).Gap(10).Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Box(c).Size(6, 6).Radius(3).Background(p.Success)
							ui.Text(c, a.MediaStudioLastFile).Font(monoFont).FontSize(11.5).FontWeight(600).TextColor(p.Foreground).MaxLines(1)
						})
						ui.Row(c).Gap(4).Children(func() {
							if toolbarPill(c, p, IconCode, a.tr("Use in Code →", "嵌入代码 →"), false, false).Clicked() {
								if !slices.Contains(a.AttachedFiles, a.MediaStudioLastFile) {
									a.AttachedFiles = append(a.AttachedFiles, a.MediaStudioLastFile)
								}
								a.ComposerText = a.tl(
									fmt.Sprintf("Integrate the generated asset `%s` into our UI layout cleanly.", a.MediaStudioLastFile),
									fmt.Sprintf("Üretilen `%s` varlığını arayüz düzenimize temiz bir şekilde entegre et.", a.MediaStudioLastFile),
								)
								c.Toast(a.tl("Prepared prompt with "+a.MediaStudioLastFile, "İstem sohbet kutusuna eklendi: "+a.MediaStudioLastFile))
							}
							if iconBtn(c, p, IconCopy, 12, false, a.tr("Copy path", "复制路径")).Clicked() {
								c.WriteClipboard(a.MediaStudioLastFile)
								c.Toast(a.tr("Copied asset path", "已复制素材路径"))
							}
						})
					})

					renderMediaBlockExt(c, p, a.Media, ws, filepath.Base(a.MediaStudioLastFile), a.MediaStudioLastFile, func(src, alt string) {
						a.LightboxSrc = src
						a.LightboxTitle = alt
						a.LightboxOpen = true
					})
				})
			}
		})
	})
}

func (a *App) runMediaStudioGeneration(ws string, t *agent.Thread) {
	kind := a.MediaStudioKind
	prompt := strings.TrimSpace(a.MediaStudioPrompt)
	if prompt == "" || a.MediaStudioBusy {
		return
	}
	outPath := strings.TrimSpace(a.MediaStudioOutPath)
	modelRef := strings.TrimSpace(a.MediaStudioModel)
	size := a.MediaStudioSize
	secs := a.MediaStudioSeconds
	res := a.MediaStudioRes
	tid := ""
	if t != nil {
		tid = t.ID
	}

	a.MediaStudioBusy = true
	if kind == "video" {
		a.MediaStudioStatus = a.tr("Submitting video render job…", "正在提交视频渲染任务…")
	} else {
		a.MediaStudioStatus = a.tr("Generating image via OpenKodo…", "正在生成高分辨率图像…")
	}

	go func() {
		var cleanRel string
		var err error
		if kind == "video" {
			rawBytes, _ := json.Marshal(map[string]any{
				"prompt":      prompt,
				"output_path": outPath,
				"model":       modelRef,
				"seconds":     secs,
				"resolution":  res,
			})
			_, cleanRel, err = a.Engine.ExecuteGenerateVideoTool(context.Background(), ws, string(rawBytes), func(st string) {
				a.DispatchUI(func() {
					a.MediaStudioStatus = a.tl("Rendering ("+st+")…", "Oluşturuluyor ("+st+")…")
				})
			})
		} else {
			rawBytes, _ := json.Marshal(map[string]any{
				"prompt":      prompt,
				"output_path": outPath,
				"model":       modelRef,
				"size":        size,
			})
			_, cleanRel, err = a.Engine.ExecuteGenerateImageTool(context.Background(), ws, string(rawBytes))
		}

		a.DispatchUI(func() {
			a.MediaStudioBusy = false
			if err != nil {
				a.MediaStudioStatus = a.tl("Error: "+err.Error(), "Hata: "+err.Error())
				return
			}
			if a.Media != nil {
				a.Media.Invalidate(ws, cleanRel)
			}
			a.MediaStudioLastFile = cleanRel
			a.MediaStudioStatus = a.tl("Saved "+cleanRel, "Kaydedildi "+cleanRel)
			if tid != "" {
				a.Engine.RefreshThreadDiff(tid)
			}
			a.PendingToast = a.tl("Generated "+cleanRel, "Oluşturuldu "+cleanRel)
		})
	}()
}

// ---------------------------------------------------------------------------
// TAB 6: AGENTS, ISOLATED WORKTREES & PRE-TURN SNAPSHOTS
// ---------------------------------------------------------------------------
func (a *App) renderDockSwarmTab(c *ui.Context, p Palette, t *agent.Thread) {
	var isolatedThreads []*agent.Thread
	type subAgentTrace struct {
		TurnIdx int
		Item    agent.TraceItem
	}
	var subAgents []subAgentTrace

	a.Engine.Snapshot(func() {
		for _, th := range a.Engine.Threads {
			if th.Archived {
				continue
			}
			// Only list actual Isolated Git Worktrees & Remote SSH sessions — never duplicate ordinary main threads from Sidebar!
			if th.IsolatedWorktree || (th.Host != "" && th.Host != "local") {
				isolatedThreads = append(isolatedThreads, th)
			}
		}
		if t != nil {
			for ti, tr := range t.Turns {
				for _, step := range tr.Traces {
					if step.Verb == "spawn_subagent" {
						subAgents = append(subAgents, subAgentTrace{TurnIdx: ti + 1, Item: step})
					}
				}
			}
		}
	})

	ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Padding(12).Children(func() {
		ui.Column(c).FillWidth().Gap(16).Children(func() {

			// 1. Live Delegated Sub-Agents in Current Session (actual sub-agent inspection!)
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.tl(fmt.Sprintf("DELEGATED SUB-AGENTS (%d)", len(subAgents)), fmt.Sprintf("DEVREDİLEN ALT AJANLAR (%d)", len(subAgents)))).FontSize(10.5).FontWeight(600).TextColor(p.MutedForeground)
					if toolbarPill(c, p, IconSettings, a.tl("Profiles", "Profiller"), false, false).Clicked() {
						a.SettingsSection = "agents"
						a.SettingsOpen = true
					}
				})
				if len(subAgents) == 0 {
					ui.Box(c).FillWidth().Padding(12).Radius(9).Background(p.Canvas).Border(1, p.Border).Children(func() {
						ui.Text(c, a.tl("No sub-agents delegated in this session yet. Kodo spawns specialist sub-agents automatically on multi-file audits.", "Bu oturumda henüz alt ajan görevlendirilmedi. Kodo, çok dosyalı denetimlerde uzman alt ajanları otomatik başlatır.")).
							FontSize(11.5).TextColor(p.MutedForeground).Wrap()
					})
				} else {
					for idx, sa := range subAgents {
						key := fmt.Sprintf("sa-%d", idx)
						isExp := a.ExpandedSubAgents[key]
						card := ui.Column(c).FillWidth().Padding(10, 12).Radius(9).Background(p.Card).Border(1, p.Border).Gap(6).Cursor(ui.CursorPointer)
						card.Children(func() {
							ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(7).Children(func() {
									ui.Box(c).Size(6, 6).Radius(3).Background(p.Success)
									ui.Text(c, sa.Item.Target).FontSize(12.5).FontWeight(600).TextColor(p.Foreground).SingleLine()
									ui.Text(c, a.tl(fmt.Sprintf("Turn #%d", sa.TurnIdx), fmt.Sprintf("Tur #%d", sa.TurnIdx))).Font(monoFont).FontSize(10).TextColor(p.Faint)
								})
								ui.Text(c, sa.Item.Meta).Font(monoFont).FontSize(10).TextColor(p.MutedForeground).SingleLine()
							})
							summaryTxt := firstStr(sa.Item.Output, a.tl("Completed scoped verification and returned findings to parent agent.", "Kapsamlı doğrulamayı tamamladı ve bulguları üst ajana döndürdü."))
							if isExp {
								ui.Box(c).FillWidth().Padding(7, 9).Radius(6).Background(p.Canvas).Children(func() {
									ui.Text(c, summaryTxt).Font(monoFont).FontSize(10.5).TextColor(p.ForegroundSoft).Wrap().Selectable()
								})
							} else {
								ui.Text(c, truncateSingle(summaryTxt, 78)).FontSize(11).TextColor(p.MutedForeground).MaxLines(1)
							}
						})
						if card.Clicked() {
							a.ExpandedSubAgents[key] = !isExp
						}
					}
				}
			})

			// 2. Isolated Git Worktrees & Remote SSH Sessions (with SAFE Pre-Merge Guardrail!)
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.tl(fmt.Sprintf("ISOLATED WORKTREES & SSH (%d)", len(isolatedThreads)), fmt.Sprintf("İZOLE ÇALIŞMA AĞAÇLARI VE SSH (%d)", len(isolatedThreads)))).FontSize(10.5).FontWeight(600).TextColor(p.MutedForeground)
					if toolbarPill(c, p, IconPlus, a.tl("New Worktree", "Yeni Çalışma Ağacı"), false, false).Clicked() {
						nt := a.Engine.NewThread(a.tl("Parallel Worktree", "Paralel Çalışma Ağacı"), true)
						a.NavigateToThread(nt.ID)
					}
				})

				for _, th := range isolatedThreads {
					item := th
					isAct := t != nil && t.ID == item.ID
					isBusy := item.Status == agent.StatusWorking || item.Status == agent.StatusApproval
					border := p.Border
					if isAct {
						border = p.BorderStrong
					}
					ui.Column(c).FillWidth().Padding(10, 12).Radius(9).Background(p.Canvas).Border(1, border).Gap(6).Children(func() {
						ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(6).Children(func() {
								a.renderStatusIndicator(c, p, item.Status)
								ui.Text(c, item.Title).FontSize(12).FontWeight(600).TextColor(p.Foreground).MaxLines(1)
							})
							if isAct {
								ui.Box(c).Padding(2, 7).Radius(5).Background(p.Card).Border(1, p.Border).Shrink(0).Children(func() {
									ui.Text(c, a.tr("Active", "当前")).Font(monoFont).FontSize(9.5).FontWeight(600).TextColor(p.Success).SingleLine()
								})
							} else if item.ModelOverride != "" && item.ModelOverride != a.Engine.Config.RouterMode {
								ui.Box(c).Padding(2, 7).Radius(5).Background(p.Card).Border(1, p.Border).Shrink(0).Children(func() {
									ui.Text(c, item.EffectiveModelLabel(a.Engine.Config)).Font(monoFont).FontSize(9.5).TextColor(p.ForegroundSoft).SingleLine()
								})
							}
						})

						loc := item.Branch
						if item.Host != "" && item.Host != "local" {
							loc = "SSH · " + item.Host + ":" + item.Workspace
						}
						ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
								ui.Text(c, loc).Font(monoFont).FontSize(10.5).TextColor(p.MutedForeground).MaxLines(1)
								if item.AddLines > 0 || item.DelLines > 0 {
									ui.Textf(c, "+%d -%d", item.AddLines, item.DelLines).Font(monoFont).FontSize(10).TextColor(p.DiffAdded)
								}
							})
							ui.Row(c).Shrink(0).Gap(4).Children(func() {
								// SAFE MERGE RULE: Never expose 1-click merge while session is still working or awaiting approval!
								if item.IsolatedWorktree {
									if isBusy {
										stLbl := a.tl("Running…", "Çalışıyor…")
										if item.Status == agent.StatusApproval {
											stLbl = a.tl("Awaiting approval", "Onay bekleniyor")
										}
										ui.Text(c, stLbl).FontSize(10.5).TextColor(p.Faint).SingleLine()
									} else if a.ConfirmMergeThreadID != item.ID {
										if toolbarPill(c, p, IconGitBranch, a.tl("Merge → main", "Birleştir → main"), false, false).Clicked() {
											a.ConfirmMergeThreadID = item.ID
										}
									}
								}
								if !isAct {
									if toolbarPill(c, p, nil, a.tl("Open", "Aç"), false, false).Clicked() {
										a.NavigateToThread(item.ID)
									}
								}
							})
						})

						// Two-step Merge Confirmation Strip (prevents accidental blind squash merges!)
						if a.ConfirmMergeThreadID == item.ID && !isBusy {
							ui.Row(c).FillWidth().Padding(6, 8).Radius(6).Background(p.Card).Border(1, p.BorderStrong).
								Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(6).Children(func() {
									ui.Text(c, a.tl(fmt.Sprintf("Squash-merge %s into base branch?", item.Branch), fmt.Sprintf("Squash-merge ile %s temel dala birleştirilsin mi?", item.Branch))).FontSize(11).TextColor(p.Foreground)
									ui.Row(c).Gap(4).Children(func() {
										if ghostBtn(c, p, a.tl("Cancel", "İptal")).Clicked() {
											a.ConfirmMergeThreadID = ""
										}
										if primaryBtn(c, p, a.tl("Confirm", "Onayla")).Clicked() {
											a.ConfirmMergeThreadID = ""
											a.Engine.MergeWorktree(item.ID)
											c.Toast(a.tl("Squash-merging "+item.Branch+"…", item.Branch+" dalı squash-merge ile birleştiriliyor…"))
										}
									})
								})
						}
					})
				}
			})

			// 3. Pre-Turn Git Tree Snapshots & Manual Checkpoint
			if t != nil {
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Text(c, a.tl(fmt.Sprintf("PRE-TURN SNAPSHOTS (%d)", len(t.Checkpoints)), fmt.Sprintf("TUR ÖNCESİ ANLIK GÖRÜNTÜLER (%d)", len(t.Checkpoints)))).FontSize(10.5).FontWeight(600).TextColor(p.MutedForeground)
						if toolbarPill(c, p, IconPlus, a.tl("Snapshot", "Anlık Görüntü"), false, false).Clicked() {
							a.Engine.CreateManualCheckpoint(t.ID)
							c.Toast(a.tl("Saved workspace snapshot", "Çalışma alanı anlık görüntüsü kaydedildi"))
						}
					})
					for idx, cp := range t.Checkpoints {
						if idx >= 8 {
							break
						}
						snap := cp
						ui.Row(c).FillWidth().Padding(7, 10).Radius(8).Background(p.Canvas).Border(1, p.Border).
							Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
									ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
										ui.Text(c, snap.ID).Font(monoFont).FontSize(11).FontWeight(600).TextColor(p.Foreground)
										ui.Text(c, snap.Label).FontSize(11.5).TextColor(p.ForegroundSoft).MaxLines(1)
									})
									ui.Text(c, formatRelativeTime(snap.CreatedAt)).Font(monoFont).FontSize(10).TextColor(p.Faint)
								})
								if toolbarPill(c, p, IconRollback, a.tl("Restore", "Geri Yükle"), false, false).Clicked() {
									if snap.TurnIndex >= 0 && snap.TurnIndex < len(t.Turns) {
										a.RollbackTurnIdx = snap.TurnIndex
										a.RollbackModalOpen = true
									} else {
										a.Engine.RollbackCheckpoint(t.ID, snap.ID)
										c.Toast(a.tl("Restored workspace files to "+snap.ID, "Çalışma alanı dosyaları "+snap.ID+" sürümüne geri yüklendi"))
									}
								}
							})
					}
				})
			}
		})
	})
}
