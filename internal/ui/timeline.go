package kodoui

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/OpenKodo/kodo/internal/agent"
	"github.com/OpenKodo/kodo/internal/tools"
	"github.com/OpenKodo/kodo/internal/worktree"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderCenterChatPane(c *ui.Context, p Palette, t *agent.Thread) {
	ui.Column(c).Fill().MinWidth(0).MinHeight(0).Background(p.Background).Children(func() {
		a.renderTopSessionStrip(c, p, t)

		if a.ChatSearchOpen {
			a.renderChatSearchBar(c, p, t)
		}

		if t == nil || len(t.Turns) == 0 {
			a.renderHomeHero(c, p, t)
			return
		}

		a.renderConversationStream(c, p, t)

		// Bottom-docked Composer with subtle breathing padding
		ui.Box(c).FillWidth().Padding(4, 22, 14, 22).Children(func() {
			a.renderComposerSection(c, p, t, a.chatMaxWidth(), false)
		})
	})
}

func (a *App) renderTopSessionStrip(c *ui.Context, p Palette, t *agent.Thread) {
	leftPad := float32(16)
	if !a.ShowSidebar && runtime.GOOS == "darwin" {
		leftPad = 78
	}
	isEmptyDraft := t == nil || (len(t.Turns) == 0 && (t.Title == "" || t.Title == "New Session"))
	bottomBorder := float32(1)
	if isEmptyDraft && !a.DockOpen {
		bottomBorder = 0
	}

	rightPad := float32(12)
	if !a.DockOpen {
		rightPad += titleBarControlsRightInset()
	}
	ui.Row(c).FillWidth().Height(44).Padding(0, rightPad, 0, leftPad).
		BorderWidth(0, 0, bottomBorder, 0).BorderColor(p.Border).
		Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).DragWindow().Children(func() {

			// Left: macOS traffic-light-safe Sidebar + Back/Forward controls when collapsed, plus session breadcrumb (hidden on empty draft!)
			ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(6).Children(func() {
				if !a.ShowSidebar {
					if iconBtn(c, p, IconSidebar, 14, false, a.tl("Show sidebar (⌘B)", "Kenar çubuğunu göster (⌘B)")).Clicked() {
						a.ShowSidebar = true
					}
					backBtn := iconBtn(c, p, IconChevronLeft, 14, false, a.tl("Previous session (⌘[)", "Önceki oturum (⌘[)"))
					if !a.CanNavBack() {
						backBtn.Opacity(0.35)
					} else if backBtn.Clicked() {
						a.NavBack()
					}
					fwdBtn := iconBtn(c, p, IconChevronRight, 14, false, a.tl("Next session (⌘])", "Sonraki oturum (⌘])"))
					if !a.CanNavForward() {
						fwdBtn.Opacity(0.35)
					} else if fwdBtn.Clicked() {
						a.NavForward()
					}
				}
				if isEmptyDraft {
					return
				}

				wsName := filepath.Base(projectGroupKey(t, t.Workspace))
				ui.Text(c, wsName+" /").FontSize(12.5).TextColor(p.MutedForeground).SingleLine()

				if a.RenameOpen {
					ui.Row(c).Height(28).Padding(0, 8).Radius(6).Background(p.Card).Border(1, p.BorderStrong).
						AlignItems(ui.Center).Children(func() {
							in := ui.TextInputBase(c, &a.RenameDraft).Width(210).FontSize(13).FontWeight(600).
								TextColor(p.Foreground).AutoFocus()
							in.OnTextKey(func(k ui.TextKey) bool {
								if k.Key == ui.KeyEscape {
									a.RenameOpen = false
									return true
								}
								return false
							})
							if in.Submitted() {
								a.Engine.RenameThread(t.ID, a.RenameDraft)
								a.RenameOpen = false
							}
						})
				} else {
					titleBox := ui.Box(c).Padding(3, 6).Radius(6).Cursor(ui.CursorPointer)
					if titleBox.Hovered() {
						titleBox.Background(p.Muted)
					}
					titleBox.Children(func() {
						ui.Text(c, a.displayThreadTitle(t.Title)).FontSize(13).FontWeight(600).TextColor(p.Foreground).MaxLines(1)
					})
					if titleBox.Clicked() {
						a.RenameDraft = t.Title
						a.RenameOpen = true
					}
				}

				starIcon := IconStar
				starCol := p.Faint
				if t.Favorite {
					starIcon = IconStarFilled
					starCol = p.Working
				}
				favBtn := ui.Box(c).Size(24, 24).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(a.tl("Toggle favorite", "Favori durumunu değiştir"))
				if favBtn.Hovered() {
					favBtn.Background(p.Muted)
				}
				favBtn.Children(func() {
					ui.Icon(c, starIcon).Size(12.5, 12.5).TextColor(starCol)
				})
				if favBtn.Clicked() {
					a.Engine.ToggleFavoriteThread(t.ID)
				}

				if t.IsolatedWorktree {
					ui.Row(c).Height(20).Padding(0, 7).Radius(5).Background(p.Canvas).
						AlignItems(ui.Center).Gap(4).Shrink(0).Children(func() {
							ui.Icon(c, IconGitBranch).Size(10.5, 10.5).TextColor(p.MutedForeground)
							ui.Text(c, t.Branch).Font(monoFont).FontSize(10).TextColor(p.MutedForeground).SingleLine()
						})
				} else if t.Host != "" && t.Host != "local" {
					ui.Row(c).Height(20).Padding(0, 7).Radius(5).Background(p.Canvas).
						AlignItems(ui.Center).Gap(4).Shrink(0).Children(func() {
							ui.Icon(c, IconServer).Size(10.5, 10.5).TextColor(p.MutedForeground)
							ui.Text(c, t.Host).Font(monoFont).FontSize(10).TextColor(p.MutedForeground).SingleLine()
						})
				}
			})

			// Right: Pure Chat & Workspace Dock Strip (Quota moved cleanly to Sidebar Account Footer — zero domain mixing!)
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(2).Children(func() {
				if !isEmptyDraft {
					if iconBtn(c, p, IconSearch, 13.5, a.ChatSearchOpen, a.tl("Find in conversation (⌘F)", "Sohbette ara (⌘F)")).Clicked() {
						a.ChatSearchOpen = !a.ChatSearchOpen
					}
				}

				if !a.DockOpen {
					if !isEmptyDraft {
						ui.Box(c).Width(1).Height(14).Background(p.Border).MarginX(3)
					}
					hasChanges := t != nil && (len(t.ChangedFiles) > 0 || t.AddLines > 0 || t.DelLines > 0)
					for _, dt := range allDockTabs {
						tab := dt
						b := ui.Box(c).Size(27, 27).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
							Cursor(ui.CursorPointer).Tooltip(a.tl(tab.Label+" Dock", tab.Label+" Paneli"))
						if b.Hovered() {
							b.Background(p.Muted)
						}
						b.Children(func() {
							ui.Icon(c, tab.Icon).Size(13.5, 13.5).TextColor(p.MutedForeground)
							if tab.Kind == DockChanges && hasChanges {
								ui.Box(c).Size(5, 5).Radius(2.5).Background(p.Ember).
									Attach(ui.AnchorTopRight, ui.AnchorTopRight).Margin(4, 4, 0, 0)
							}
						})
						if b.Clicked() {
							a.OpenDock(tab.Kind)
						}
					}
				}
			})
		})
}

func (a *App) renderChatSearchBar(c *ui.Context, p Palette, t *agent.Thread) {
	var matches []int
	q := strings.ToLower(strings.TrimSpace(a.ChatSearchQuery))
	if t != nil && q != "" {
		for idx, tr := range t.Turns {
			if strings.Contains(strings.ToLower(tr.UserPrompt), q) || strings.Contains(strings.ToLower(tr.AssistantText), q) {
				matches = append(matches, idx)
			}
		}
	}
	if a.ChatSearchIdx >= len(matches) {
		a.ChatSearchIdx = 0
	}

	ui.Row(c).FillWidth().Padding(6, 18).Background(p.Canvas).
		BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
		Justify(ui.End).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Box(c).Width(260).Children(func() {
				searchInputFocus(c, p, &a.ChatSearchQuery, a.tl("Find in conversation…", "Sohbette ara…"))
			})
			countTxt := a.tl("0 matches", "0 eşleşme")
			if len(matches) > 0 {
				countTxt = fmt.Sprintf("%d / %d", a.ChatSearchIdx+1, len(matches))
			}
			ui.Text(c, countTxt).Font(monoFont).FontSize(11).TextColor(p.MutedForeground)
			if iconBtn(c, p, IconChevronUp, 12, false, a.tl("Previous match", "Önceki eşleşme")).Clicked() && len(matches) > 0 {
				a.ChatSearchIdx = (a.ChatSearchIdx - 1 + len(matches)) % len(matches)
			}
			if iconBtn(c, p, IconChevronDown, 12, false, a.tl("Next match", "Sonraki eşleşme")).Clicked() && len(matches) > 0 {
				a.ChatSearchIdx = (a.ChatSearchIdx + 1) % len(matches)
			}
			if iconBtn(c, p, IconX, 12, false, a.tl("Close search", "Aramayı kapat")).Clicked() {
				a.ChatSearchOpen = false
				a.ChatSearchQuery = ""
			}
		})
}

// renderHomeHero centers the Hero Title, 1-click OpenKodo 30-day browser login card, Composer, and symmetric 2x2 Starter Grid!
func (a *App) renderHomeHero(c *ui.Context, p Palette, t *agent.Thread) {
	hasKey := a.Engine.Config.HasAnyConfiguredAPIKey()
	auth := a.Engine.AuthStatus()

	ui.Column(c).Grow(1).FillWidth().MinHeight(0).Padding(16, 24).
		AlignItems(ui.Center).Justify(ui.Center).Gap(20).Children(func() {

			if auth.Pending {
				ui.Row(c).Width(660).MaxWidth(660).Padding(10, 14).Radius(11).
					Background(p.Card).Border(1, p.BorderStrong).
					Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(9).Children(func() {
							ui.Spinner(c).Size(13, 13)
							ui.Column(c).Gap(1.5).Children(func() {
								ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
									ui.Text(c, a.tr("Waiting for OpenKodo browser sign-in…", "正在等待浏览器完成 OpenKodo 登录授权…")).
										FontSize(12.5).FontWeight(600).TextColor(p.Foreground)
									if auth.UserCode != "" {
										ui.Box(c).Padding(1, 6).Radius(4).Background(p.Canvas).Border(1, p.Border).Children(func() {
											ui.Text(c, auth.UserCode).Font(monoFont).FontSize(10.5).FontWeight(600).TextColor(p.Ember).SingleLine()
										})
									}
								})
								ui.Text(c, a.tr("Approve in browser — your local login session will stay active for 30 days.", "在浏览器确认后将自动跳回 Kodo，本地登录态保留 30 天免填 Key。")).
									FontSize(11).TextColor(p.MutedForeground)
							})
						})
						ui.Row(c).Shrink(0).Gap(6).Children(func() {
							if auth.VerifyURI != "" {
								if secondaryBtn(c, p, a.tr("Open Browser", "打开浏览器")).Clicked() {
									a.OpenExternalBrowser(c, auth.VerifyURI)
								}
							}
							if ghostBtn(c, p, a.tr("Cancel", "取消")).Clicked() {
								a.Engine.CancelOpenKodoBrowserLogin()
							}
						})
					})
			} else if !hasKey || auth.ExpiredNotice {
				ui.Row(c).Width(660).MaxWidth(660).Padding(10, 14).Radius(11).
					Background(p.Card).Border(1, p.BorderStrong).
					Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(12).Children(func() {
						ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(9).Children(func() {
							ui.Icon(c, IconKey).Size(14, 14).TextColor(p.Ember).Shrink(0)
							ui.Column(c).Gap(1.5).Children(func() {
								headline := a.tr("Sign in with OpenKodo in 1 click", "一键登录 OpenKodo 账号")
								if auth.ExpiredNotice {
									headline = a.tr("OpenKodo 30-day session expired — sign in again", "OpenKodo 30 天本地登录态已到期，请重新一键登录")
								}
								ui.Text(c, headline).FontSize(12.5).FontWeight(600).TextColor(p.Foreground)
								sub := a.tr("Opens browser login & keeps your local session active for 30 days — zero manual API key pasting.", "跳转浏览器完成登录并自动同步模型，本地登录态保留 30 天，告别繁琐手动填 Key。")
								if auth.Error != "" {
									sub = auth.Error
								}
								ui.Text(c, sub).FontSize(11).TextColor(firstCol(auth.Error != "", p.Destructive, p.MutedForeground)).MaxLines(2)
							})
						})
						ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(6).Children(func() {
							if ghostBtn(c, p, a.tr("Providers…", "其他供应商…")).Clicked() {
								a.SettingsSection = "providers"
								a.SettingsOpen = true
							}
							if primaryBtn(c, p, a.tr("Sign in with OpenKodo", "登录 OpenKodo")).Clicked() {
								a.StartOpenKodoSignIn(c)
							}
						})
					})
			}

			// Brand mark + Calm Editorial Heading
			ui.Column(c).AlignItems(ui.Center).Gap(7).Children(func() {
				mark := MarkLight
				if p.Dark {
					mark = MarkDark
				}
				ui.Box(c).Size(44, 44).Radius(11).Background(p.Canvas).Border(1, p.Border).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Image(c, mark).Size(24, 24)
					})
				ui.Text(c, a.tr("Where shall we begin?", "今天想构建或修复什么？")).FontSize(24).FontWeight(600).TextColor(p.Foreground)
				wsLabel := a.Engine.Config.Workspace
				branchLbl := ""
				if t != nil {
					if t.Workspace != "" {
						wsLabel = t.Workspace
					}
					branchLbl = t.Branch
				}
				sub := filepath.Base(wsLabel)
				if branchLbl != "" && branchLbl != sub {
					sub += " · " + branchLbl
				}
				ui.Text(c, sub+a.tr(" — describe a feature, paste a stack trace, or drop a screenshot", " — 描述功能需求、粘贴报错堆栈，或直接粘贴/拖拽截图")).
					FontSize(12.5).TextColor(p.MutedForeground)
			})

			// Centered Focal Composer (660px wide)
			ui.Box(c).FillWidth().MaxWidth(660).Children(func() {
				a.renderComposerSection(c, p, t, 660, true)
			})

			// Symmetric 2x2 Starter Grid (aligned flush with 660px Composer — ZERO 3+1 orphan wrapping!)
			type starterItem struct {
				icon   *ui.SVG
				title  string
				prompt string
			}
			starters := [2][2]starterItem{
				{
					{IconGitDiff, a.tr("Review unstaged changes", "审查当前未提交的代码变更"), a.tr("Review all current git changes in this workspace for bugs, edge cases, or concurrency issues.", "全面审查当前工作区中未提交的 Git 变更，排查潜在 Bug、边界条件或并发安全问题。")},
					{IconWrench, a.tr("Diagnose & fix failing tests", "定位并修复失败的测试用例"), a.tr("Run the test suite, isolate any failing tests or build errors, and fix the root cause.", "运行项目测试套件，定位失败用例或构建错误的根因并完成修复。")},
				},
				{
					{IconBolt, a.tr("Benchmark & optimize hot path", "性能剖析与核心链路优化"), a.tr("Identify the primary performance bottleneck, measure a baseline benchmark, optimize it, and report the delta.", "识别主要性能瓶颈，建立基准测试，实施优化并对比前后指标。")},
					{IconLayers, a.tr("Map codebase architecture", "梳理仓库架构与核心模块"), a.tr("Survey the repository structure and explain the core modules, data flow, and key invariants.", "梳理当前代码库目录结构，深入讲解核心模块职责、数据流与关键设计约束。")},
				},
			}
			ui.Column(c).FillWidth().MaxWidth(660).Gap(8).Children(func() {
				for _, rowItems := range starters {
					rPair := rowItems
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						for _, st := range rPair {
							item := st
							chip := ui.Row(c).Grow(1).MinWidth(0).Height(34).Padding(0, 12).Radius(9).
								Background(p.Canvas).Border(1, p.Border).
								AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Cursor(ui.CursorPointer)
							if chip.Hovered() {
								chip.Background(p.Muted).Border(1, p.BorderStrong)
							}
							chip.Children(func() {
								ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
									ui.Icon(c, item.icon).Size(12.5, 12.5).TextColor(p.MutedForeground)
									ui.Text(c, item.title).FontSize(12).FontWeight(500).TextColor(p.ForegroundSoft).SingleLine()
								})
								ui.Icon(c, IconChevronRight).Size(11, 11).TextColor(p.Faint)
							})
							if chip.Clicked() {
								a.ComposerText = item.prompt
							}
						}
					})
				}
			})
		})
}

func (a *App) renderConversationStream(c *ui.Context, p Palette, t *agent.Thread) {
	sc, wasPinned := a.scrollFor(t.ID)

	// Snapshot turns safely
	var turns []*agent.Turn
	var isWorking bool
	var livePhase string
	var liveTPS float64
	var pendingApp *agent.PendingApproval
	var pendingQ *agent.PendingQuestion
	var notice string

	a.Engine.Snapshot(func() {
		turns = make([]*agent.Turn, 0, len(t.Turns))
		for _, tr := range t.Turns {
			turns = append(turns, tr.Clone())
		}
		isWorking = t.Status == agent.StatusWorking || t.Status == agent.StatusApproval
		livePhase = t.LivePhase
		liveTPS = t.LiveTPS
		pendingApp = t.PendingApproval
		pendingQ = t.PendingQuestion
		notice = t.LastNotice
	})

	// Auto-pin once whenever a newly arrived interactive Approval or AskUser card appears so it scrolls 100% into view!
	promptCardID := ""
	if pendingApp != nil {
		promptCardID = "app:" + pendingApp.ID
	} else if pendingQ != nil {
		promptCardID = "q:" + pendingQ.ID
	}
	justAutoPinned := false
	if promptCardID != "" {
		if a.LastPromptCardID[t.ID] != promptCardID {
			a.LastPromptCardID[t.ID] = promptCardID
			wasPinned = true
			a.ThreadPinned[t.ID] = true
			sc.Y = math.MaxFloat32
			justAutoPinned = true
		}
	} else {
		delete(a.LastPromptCardID, t.ID)
	}

	// Detect manual wheel scroll-up: sc.Y and sc.MaxY reflect post-layout values from the previous frame
	// plus any wheel delta applied before this build. If user scrolled >24px above MaxY, unpin!
	if !justAutoPinned && sc.MaxY > 0 {
		if sc.MaxY-sc.Y > 24 {
			wasPinned = false
			a.ThreadPinned[t.ID] = false
		} else if sc.MaxY-sc.Y <= 12 {
			wasPinned = true
			a.ThreadPinned[t.ID] = true
		}
	}
	// CRITICAL: Keep sc.Y at finite sc.MaxY while a timeline popover menu (a.MoreMenuTurn >= 0) is open!
	// Passing math.MaxFloat32 (3.4e38) while an overlay is attached inside ui.Scroll causes mygo's
	// laidOutVisualBox to subtract 3.4e38 before scroll clamping, collapsing timeline popovers to 0 height.
	if wasPinned {
		if a.MoreMenuTurn >= 0 {
			sc.Y = sc.MaxY
		} else {
			sc.Y = math.MaxFloat32
		}
	}

	maxW := a.chatMaxWidth()
	baseFont := a.Engine.Config.UI.FontSize

	ui.Box(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
		ui.Row(c).Fill().MinHeight(0).Children(func() {
			scrollEl := ui.Scroll(c).Grow(1).FillHeight().MinHeight(0).TrackScroll(sc).Padding(18, 22, 42, 22)
			scrollEl.Children(func() {
				ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Column(c).FillWidth().MaxWidth(maxW).Gap(22).Children(func() {
						for idx, turn := range turns {
							a.renderSingleTurn(c, p, t, idx, turn, baseFont, isWorking && idx == len(turns)-1)
						}

						// Live streaming status bar
						if isWorking && livePhase != "" {
							ui.Row(c).FillWidth().Padding(8, 12).Radius(8).Background(p.Canvas).Border(1, p.Border).
								Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
									ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
										ui.Spinner(c).Size(12, 12)
										ui.Text(c, livePhase).Font(monoFont).FontSize(11).TextColor(p.MutedForeground)
									})
									if liveTPS > 0 {
										ui.Textf(c, "%.0f tok/s", liveTPS).Font(monoFont).FontSize(11).FontWeight(600).TextColor(p.Ember)
									}
								})
						}

						// Numbered 1 / 2 / 3 SecuritySurface Approval Card
						if pendingApp != nil {
							a.renderApprovalCard(c, p, t, pendingApp)
						}

						// Interactive ask_user Clarifying Question Card
						if pendingQ != nil {
							a.renderAskUserCard(c, p, t, pendingQ)
						}

						if notice != "" {
							ui.Row(c).FillWidth().Padding(6, 10).Radius(7).Background(p.Canvas).Border(1, p.Border).
								Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
									ui.Text(c, notice).FontSize(11.5).TextColor(p.MutedForeground)
									if iconBtn(c, p, IconX, 11, false, a.tl("Dismiss", "Kapat")).Clicked() {
										t.LastNotice = ""
									}
								})
						}
					})
				})
			})

			// Right-Edge Conversation Timeline Turn Markers (quick jump rail)
			if len(turns) > 1 {
				ui.Column(c).Width(16).FillHeight().Padding(24, 0).AlignItems(ui.Center).Justify(ui.Center).Gap(6).Children(func() {
					for idx, tr := range turns {
						ti := idx
						dot := ui.Box(c).Size(6, 6).Radius(3).Background(p.BorderStrong).Cursor(ui.CursorPointer).
							Tooltip(a.tl(fmt.Sprintf("Turn %d: %s", ti+1, truncateSingle(tr.UserPrompt, 36)), fmt.Sprintf("Tur %d: %s", ti+1, truncateSingle(tr.UserPrompt, 36))))
						if dot.Hovered() {
							dot.Size(8, 8).Background(p.Ember)
						}
						if dot.Clicked() {
							frac := float32(ti) / float32(max(1, len(turns)-1))
							sc.Y = sc.MaxY * frac
							a.ThreadPinned[t.ID] = (ti == len(turns)-1)
						}
					}
				})
			}
		})

		// Floating "↓ Jump to latest" pill when user scrolled up during history reading
		if !wasPinned && sc.MaxY > 40 {
			ui.Box(c).Attach(ui.AnchorBottom, ui.AnchorBottom).Margin(0, 0, 18, 0).Children(func() {
				jmp := ui.Row(c).Height(28).Padding(0, 13).Radius(14).
					Background(p.Card).Border(1, p.BorderStrong).
					Shadow(0, 4, 14, 0, ui.RGBA(0, 0, 0, 0.16)).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Children(func() {
						ui.Text(c, a.tr("↓ Jump to latest", "↓ 回到最新消息")).FontSize(11.5).FontWeight(500).TextColor(p.Foreground).SingleLine()
					})
				if jmp.Clicked() {
					a.ThreadPinned[t.ID] = true
					sc.Y = math.MaxFloat32
					a.LastScrollY[t.ID] = sc.Y
				}
			})
		}
	})
}

func (a *App) renderSingleTurn(c *ui.Context, p Palette, t *agent.Thread, turnIdx int, turn *agent.Turn, baseFont float32, isStreamingTurn bool) {
	q := strings.ToLower(strings.TrimSpace(a.ChatSearchQuery))
	highlightTurn := a.ChatSearchOpen && q != "" && (strings.Contains(strings.ToLower(turn.UserPrompt), q) || strings.Contains(strings.ToLower(turn.AssistantText), q))

	ui.Column(c).Key(turnIdx).FillWidth().Gap(12).Children(func() {
		// 1. USER MESSAGE BUBBLE (Right-aligned, subtle hover actions + inline Edit & Resend!)
		if a.EditingTurnIdx == turnIdx {
			ui.Column(c).FillWidth().Padding(12, 14).Radius(12).Background(p.Card).Border(1, p.BorderStrong).Gap(8).Children(func() {
				ui.Textf(c, a.tl("Edit Turn #%d", "Tur #%d Düzenle"), turnIdx+1).FontSize(11).FontWeight(600).TextColor(p.MutedForeground)
				ta := ui.TextAreaBase(c, &a.EditingTurnDraft).FillWidth().Lines(2, 8).FontSize(baseFont).LineHeight(1.5).TextColor(p.Foreground).AutoFocus()
				ta.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEscape {
						a.EditingTurnIdx = -1
						return true
					}
					if k.Key == ui.KeyEnter && (k.Mods&ui.Cmd) != 0 {
						draft := k.Text()
						a.EditingTurnIdx = -1
						a.Engine.EditAndResendTurn(t.ID, turnIdx, draft, false)
						return true
					}
					return false
				})
				ui.Row(c).FillWidth().Justify(ui.End).Gap(6).Children(func() {
					if ghostBtn(c, p, a.tl("Cancel", "İptal")).Clicked() {
						a.EditingTurnIdx = -1
					}
					if secondaryBtn(c, p, a.tl("Rollback Files & Resend", "Dosyaları Geri Al ve Yeniden Gönder")).Clicked() {
						draft := a.EditingTurnDraft
						a.EditingTurnIdx = -1
						a.Engine.EditAndResendTurn(t.ID, turnIdx, draft, true)
					}
					if primaryBtn(c, p, a.tl("Resend", "Yeniden Gönder")).Clicked() {
						draft := a.EditingTurnDraft
						a.EditingTurnIdx = -1
						a.Engine.EditAndResendTurn(t.ID, turnIdx, draft, false)
					}
				})
			})
		} else {
			userWrap := ui.Column(c).FillWidth().AlignItems(ui.End).Gap(4)
			userHovered := userWrap.Hovered()
			userWrap.Children(func() {
				bubbleBorder := ui.Transparent
				if highlightTurn {
					bubbleBorder = p.Ember
				}
				ui.Column(c).MaxWidth(a.chatMaxWidth()*0.82).Padding(10, 15).Radius(18).
					Background(p.Muted).Border(1, bubbleBorder).Gap(6).Children(func() {
						if len(turn.AttachedFiles) > 0 || len(turn.Attachments) > 0 {
							ui.Row(c).Gap(5).Wrap().Children(func() {
								for _, f := range turn.AttachedFiles {
									ui.Row(c).Height(20).Padding(0, 7).Radius(5).Background(p.Card).
										AlignItems(ui.Center).Gap(4).Children(func() {
											ui.Icon(c, IconFileCode).Size(10, 10).TextColor(p.MutedForeground)
											ui.Text(c, filepath.Base(f)).Font(monoFont).FontSize(10).TextColor(p.MutedForeground)
										})
								}
								for _, att := range turn.Attachments {
									ui.Row(c).Height(20).Padding(0, 7).Radius(5).Background(p.Card).
										AlignItems(ui.Center).Gap(4).Children(func() {
											ui.Icon(c, IconPaperclip).Size(10, 10).TextColor(p.MutedForeground)
											ui.Text(c, att.Name).Font(monoFont).FontSize(10).TextColor(p.MutedForeground)
										})
								}
							})
						}
						ui.Text(c, turn.UserPrompt).FontSize(baseFont).LineHeight(1.55).TextColor(p.Foreground).Wrap().Selectable()
					})

				// User hover quick-action strip: Edit, Rollback, Fork, Quote, Copy
				op := float32(0.0)
				if userHovered {
					op = 1.0
				}
				ui.Row(c).Height(22).AlignItems(ui.Center).Gap(2).Opacity(op).Children(func() {
					if iconBtn(c, p, IconEdit, 11.5, false, a.tl("Edit & Resend", "Düzenle ve Yeniden Gönder")).Clicked() {
						a.EditingTurnIdx = turnIdx
						a.EditingTurnDraft = turn.UserPrompt
					}
					if iconBtn(c, p, IconRollback, 11.5, false, a.tl("Rollback to before this message…", "Bu mesajdan öncesine geri al…")).Clicked() {
						a.RollbackTurnIdx = turnIdx
						a.RollbackFilesAndMsgs = true
						a.RollbackModalOpen = true
					}
					if iconBtn(c, p, IconFork, 11.5, false, a.tl("Fork conversation branch", "Sohbet dalını çatalla")).Clicked() {
						if fk := a.Engine.ForkThreadFromTurn(t.ID, turnIdx); fk != nil {
							a.NavigateToThread(fk.ID)
							c.Toast(a.tl("Forked branch session", "Dal oturumu çatallandı"))
						}
					}
					if iconBtn(c, p, IconQuote, 11.5, false, a.tl("Quote", "Alıntıla")).Clicked() {
						a.ComposerQuote = turn.UserPrompt
					}
					if iconBtn(c, p, IconCopy, 11.5, false, a.tl("Copy prompt", "İstemi kopyala")).Clicked() {
						c.WriteClipboard(turn.UserPrompt)
						c.Toast(a.tl("Copied user message", "Kullanıcı mesajı kopyalandı"))
					}
				})
			})
		}

		// 2. CLICKABLE `Worked for 2.2s · Model ›` DISCLOSURE HEADER (100% deterministic inline telemetry & trace toggle!)
		if len(turn.Traces) > 0 || turn.Latency > 0 {
			var parts []string
			if turn.Latency > 0 {
				parts = append(parts, a.tl(
					fmt.Sprintf("Worked for %.1fs", turn.Latency.Seconds()),
					fmt.Sprintf("%.1f sn çalıştı", turn.Latency.Seconds()),
				))
			}
			modelLbl := firstStr(turn.TierLabel, turn.Model)
			if modelLbl != "" {
				parts = append(parts, modelLbl)
			}
			if len(parts) > 0 {
				if a.ExpandedTurnWork == nil {
					a.ExpandedTurnWork = map[int]bool{}
				}
				workOpen := a.ExpandedTurnWork[turnIdx] || a.UsagePopoverTurn == turnIdx
				workBtn := ui.Row(c).Key("work-toggle").AlignSelf(ui.Start).Height(24).Padding(0, 6, 0, 0).
					AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
				workHovered := workBtn.Hovered()
				workBtn.Children(func() {
					fg := p.MutedForeground
					if workOpen || workHovered {
						fg = p.Foreground
					}
					ui.Text(c, strings.Join(parts, " · ")).FontSize(12.5).FontWeight(400).TextColor(fg).SingleLine()
					chev := IconChevronRight
					if workOpen {
						chev = IconChevronDown
					}
					ui.Icon(c, chev).Size(11, 11).TextColor(fg)
				})
				if workBtn.Clicked() {
					next := !workOpen
					a.ExpandedTurnWork[turnIdx] = next
					if next {
						a.UsagePopoverTurn = turnIdx
					} else {
						a.UsagePopoverTurn = -1
					}
				}
				if workOpen {
					hitPct := 0
					if turn.PromptTokens > 0 {
						hitPct = turn.CachedTokens * 100 / turn.PromptTokens
					}
					ui.Column(c).FillWidth().Padding(10, 14).Radius(9).Background(p.Canvas).Border(1, p.Border).Gap(6).Children(func() {
						ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
								ui.Icon(c, IconCpu).Size(12, 12).TextColor(p.MutedForeground)
								ui.Text(c, firstStr(turn.Model, turn.TierLabel)).Font(monoFont).FontSize(11.5).FontWeight(600).TextColor(p.Foreground)
							})
							if toolbarPill(c, p, IconLayers, a.tr("Inspect Full Trace →", "查看完整调用轨迹 →"), false, false).Clicked() {
								a.TraceModalTurnIdx = turnIdx
								a.TraceModalOpen = true
							}
						})
						ui.Row(c).FillWidth().Gap(18).Wrap().Children(func() {
							ui.Textf(c, a.tl("Input / KV Cached: %s / %s tok (%d%%)", "Giriş / KV Önbellek: %s / %s tok (%d%%)"), formatIntCommas(turn.PromptTokens), formatIntCommas(turn.CachedTokens), hitPct).
								Font(monoFont).FontSize(11).TextColor(p.MutedForeground)
							ui.Textf(c, a.tl("Output: %s tok", "Çıktı: %s tok"), formatIntCommas(turn.OutputTokens)).
								Font(monoFont).FontSize(11).TextColor(p.MutedForeground)
							ui.Textf(c, a.tl("TTFT: %dms · %.0f tok/s", "TTFT: %dms · %.0f tok/s"), turn.TTFT.Milliseconds(), turn.LiveTPS).
								Font(monoFont).FontSize(11).TextColor(p.ForegroundSoft)
							if len(turn.Traces) > 0 {
								ui.Textf(c, a.tl("Tools: %d steps", "Araçlar: %d adım"), len(turn.Traces)).
									Font(monoFont).FontSize(11).TextColor(p.MutedForeground)
							}
						})
					})
				}
			}
		}

		// 3. COLLAPSIBLE REASONING / THINKING BLOCK (flush left X=0 aligned with prose)
		if strings.TrimSpace(turn.ReasoningText) != "" {
			exp := a.ExpandedReasoning[turnIdx] || (a.Engine.Config.UI.ToolExpand == "expanded")
			hdr := ui.Row(c).Key("reasoning-toggle").AlignSelf(ui.Start).Height(24).Padding(0, 6, 0, 0).
				AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
			hdrHovered := hdr.Hovered()
			hdr.Children(func() {
				fg := p.MutedForeground
				if exp || hdrHovered {
					fg = p.Foreground
				}
				chev := IconChevronRight
				if exp {
					chev = IconChevronDown
				}
				ui.Icon(c, chev).Size(11.5, 11.5).TextColor(fg)
				ui.Icon(c, IconLightbulb).Size(12.5, 12.5).TextColor(fg)
				lbl := a.tl("Thought process", "Düşünme süreci")
				if isStreamingTurn && turn.AssistantText == "" {
					lbl = a.tl("Thinking…", "Düşünüyor…")
				}
				ui.Text(c, lbl).FontSize(12.5).FontWeight(400).TextColor(fg)
			})
			if hdr.Clicked() {
				a.ExpandedReasoning[turnIdx] = !a.ExpandedReasoning[turnIdx]
			}
			if exp {
				ui.Box(c).FillWidth().Padding(6, 12).MarginLeft(5).
					BorderWidth(0, 0, 0, 2).BorderColor(p.BorderStrong).Children(func() {
						ui.Text(c, strings.TrimSpace(turn.ReasoningText)).FontSize(13).LineHeight(1.62).TextColor(p.MutedForeground).Wrap().Selectable()
					})
			}
		}

		onPreview := func(lang, code string) {
			a.OpenLiveArtifact(lang, code)
			a.PreviewMode = "artifact"
			a.OpenDock(DockPreview)
		}
		onImgClick := func(src, alt string) {
			a.LightboxSrc = src
			a.LightboxTitle = alt
			a.LightboxOpen = true
		}
		onOpenFile := func(relPath string) {
			a.SelectedExplorerFile = relPath
			a.OpenDock(DockFiles)
		}

		// 4. INTERLEAVED NARRATIVE STREAM (chronological step prose + grouped tool traces)
		if len(turn.Segments) > 0 {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				for si, seg := range turn.Segments {
					segIdx := si
					isLastSeg := segIdx == len(turn.Segments)-1
					switch seg.Kind {
					case "tools":
						if len(seg.Traces) > 0 {
							a.renderGroupedToolTracesKeyed(c, p, t, fmt.Sprintf("%s-%d-seg-%d", t.ID, turnIdx, segIdx), seg.Traces)
						}
					case "text":
						if strings.TrimSpace(seg.Text) != "" {
							ui.Box(c).Key(segIdx).FillWidth().Children(func() {
								renderMarkdownStreamExt(c, p, a.Media, t.Workspace, seg.Text, baseFont, isStreamingTurn && isLastSeg, onPreview, onImgClick, onOpenFile)
							})
						}
					}
				}
			})
		} else {
			// Backward-compatible fallback for single-step turns or legacy transcripts persisted without Segments
			if len(turn.Traces) > 0 {
				a.renderGroupedToolTraces(c, p, t, turnIdx, turn.Traces)
			}
			if strings.TrimSpace(turn.AssistantText) != "" {
				renderMarkdownStreamExt(c, p, a.Media, t.Workspace, turn.AssistantText, baseFont, isStreamingTurn, onPreview, onImgClick, onOpenFile)
			}
		}

		// Structured Recoverable Error Alert Card (Retry + Switch Model + Configure Provider)
		if turn.Error != "" {
			ui.Column(c).FillWidth().Padding(11, 14).Radius(10).Background(p.DestructiveBg).Border(1, p.Destructive).Gap(8).Children(func() {
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
						ui.Icon(c, IconShield).Size(13.5, 13.5).TextColor(p.Destructive)
						ui.Text(c, a.tl("Generation error", "Oluşturma hatası")).FontSize(12.5).FontWeight(600).TextColor(p.Destructive)
					})
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						if secondaryBtn(c, p, a.tl("Switch Model", "Modeli Değiştir")).Clicked() {
							a.ModelPopover = true
						}
						if strings.Contains(strings.ToLower(turn.Error), "key") || strings.Contains(turn.Error, "401") || strings.Contains(turn.Error, "403") {
							if secondaryBtn(c, p, a.tl("Providers…", "Sağlayıcılar…")).Clicked() {
								a.SettingsSection = "providers"
								a.SettingsOpen = true
							}
						}
						if primaryBtn(c, p, a.tl("Retry", "Yeniden Dene")).Clicked() {
							a.Engine.RetryTurn(t.ID, turnIdx)
						}
					})
				})
				ui.Text(c, turn.Error).FontSize(12).TextColor(p.ForegroundSoft).Wrap().Selectable()
			})
		}

		// 6. END-OF-TURN `N files changed` SUMMARY CARD (1-click opens Side-by-Side Diff Dock!)
		if len(turn.ChangedFiles) > 0 && !isStreamingTurn {
			a.renderTurnChangedFilesCard(c, p, turn.ChangedFiles)
		}

		// 7. ASSISTANT BOTTOM ACTION BAR (`Quote`, `Copy`, `Regenerate`, `< 1/2 >` Pager, `Usage`, `···` More, Timestamp)
		if !isStreamingTurn && (turn.AssistantText != "" || turn.Error != "") {
			a.renderAssistantActionBar(c, p, t, turnIdx, turn)
		}

		// 8. EXPANDABLE `Context Compacted` PILL DIVIDER
		if turn.CompactedSummary != "" {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(6).MarginY(4).Children(func() {
				exp := a.ExpandedCompacted[turnIdx]
				pill := ui.Row(c).Height(24).Padding(0, 12).Radius(12).Background(p.Canvas).Border(1, p.Border).
					AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
				pill.Children(func() {
					ui.Icon(c, IconLayers).Size(11, 11).TextColor(p.Ember)
					ui.Text(c, a.tl("Context Compacted (KV Prefix Preserved)", "Bağlam Sıkıştırıldı (KV Öneki Korundu)")).FontSize(11).TextColor(p.MutedForeground)
					chev := IconChevronRight
					if exp {
						chev = IconChevronDown
					}
					ui.Icon(c, chev).Size(10.5, 10.5).TextColor(p.Faint)
				})
				if pill.Clicked() {
					a.ExpandedCompacted[turnIdx] = !exp
				}
				if exp {
					ui.Box(c).FillWidth().Padding(10, 12).Radius(8).Background(p.Canvas).Border(1, p.Border).Children(func() {
						ui.Text(c, turn.CompactedSummary).FontSize(12).TextColor(p.MutedForeground).Wrap().Selectable()
					})
				}
			})
		}
	})
}

func (a *App) renderGroupedToolTraces(c *ui.Context, p Palette, t *agent.Thread, turnIdx int, traces []agent.TraceItem) {
	a.renderGroupedToolTracesKeyed(c, p, t, fmt.Sprintf("%s-%d", t.ID, turnIdx), traces)
}

func (a *App) humanizeTraceVerb(verb string) (*ui.SVG, string, bool, bool) {
	switch verb {
	case "read_file":
		return IconFileCode, a.tr("Read", "读取"), true, false
	case "edit_file":
		return IconEdit, a.tr("Edited", "编辑"), true, true
	case "write_file":
		return IconFileCode, a.tr("Wrote", "写入"), true, true
	case "list_files":
		return IconFolder, a.tr("Explored", "浏览"), false, false
	case "grep_search":
		return IconSearch, a.tr("Searched", "搜索"), false, false
	case "run_shell":
		return IconTerminal, a.tr("Shell", "终端"), false, false
	case "spawn_subagent":
		return IconLayers, a.tr("Sub-Agent", "子代理"), false, false
	case "read_skill":
		return IconBook, a.tr("Skill", "技能"), false, false
	case "generate_image":
		return IconCamera, a.tr("Generated Image", "生成图片"), true, false
	case "generate_video":
		return IconVideo, a.tr("Generated Video", "生成视频"), true, false
	default:
		return IconWrench, verb, false, false
	}
}

func (a *App) openTraceFileInDock(t *agent.Thread, rawTarget string, preferDiff bool) {
	clean := strings.TrimSpace(rawTarget)
	if clean == "" {
		return
	}
	// Strip line range suffixes like "internal/ui/app.go:10-40" or " (L10-40)"
	if idx := strings.Index(clean, " "); idx > 0 {
		clean = clean[:idx]
	}
	if idx := strings.Index(clean, ":"); idx > 0 {
		clean = clean[:idx]
	}
	ws := a.Engine.Config.Workspace
	if t != nil && t.Workspace != "" {
		ws = t.Workspace
	}
	if preferDiff {
		diffs := worktree.ParseSideBySideDiff(ws)
		for di, df := range diffs {
			if df.Path == clean || strings.HasSuffix(df.Path, clean) {
				a.SelectedDiffIdx = di
				a.OpenDock(DockChanges)
				return
			}
		}
	}
	a.SelectedExplorerFile = clean
	a.OpenDock(DockFiles)
}

func (a *App) renderGroupedToolTracesKeyed(c *ui.Context, p Palette, t *agent.Thread, key string, traces []agent.TraceItem) {
	defaultOpen := a.Engine.Config.UI.ToolExpand == "expanded"
	expanded, exists := a.ExpandedTraces[key]
	if !exists {
		expanded = defaultOpen
	}

	// Build natural, well-edited English summary (ZERO '(s)' template concatenation!)
	reads, edits, cmds, subs, dedups, fails := 0, 0, 0, 0, 0, 0
	lastEdit := ""
	for _, tr := range traces {
		if tr.DedupHit {
			dedups++
		}
		if tr.Failed {
			fails++
		}
		switch tr.Verb {
		case "read_file", "list_files", "grep_search":
			reads++
		case "edit_file":
			edits++
			lastEdit = filepath.Base(tr.Target)
		case "run_shell":
			cmds++
		case "spawn_subagent":
			subs++
		}
	}
	plural := func(n int, sing, plur string) string {
		if n == 1 {
			return "1 " + sing
		}
		return fmt.Sprintf("%d %s", n, plur)
	}
	var summaryParts []string
	if subs > 0 {
		summaryParts = append(summaryParts, a.tl("delegated "+plural(subs, "sub-agent", "sub-agents"), fmt.Sprintf("%d alt ajan görevlendirildi", subs)))
	}
	if reads > 0 {
		summaryParts = append(summaryParts, a.tl("read "+plural(reads, "file", "files"), fmt.Sprintf("%d dosya okundu", reads)))
	}
	if edits > 0 {
		if edits == 1 && lastEdit != "" {
			summaryParts = append(summaryParts, a.tl("edited "+lastEdit, "düzenlendi: "+lastEdit))
		} else {
			summaryParts = append(summaryParts, a.tl("edited "+plural(edits, "file", "files"), fmt.Sprintf("%d dosya düzenlendi", edits)))
		}
	}
	if cmds > 0 {
		summaryParts = append(summaryParts, a.tl("ran "+plural(cmds, "command", "commands"), fmt.Sprintf("%d komut çalıştırıldı", cmds)))
	}
	if len(summaryParts) == 0 {
		summaryParts = append(summaryParts, a.tl("ran "+plural(len(traces), "step", "steps"), fmt.Sprintf("%d adım çalıştırıldı", len(traces))))
	}
	summary := strings.Join(summaryParts, ", ")
	if len(summary) > 0 {
		summary = strings.ToUpper(summary[:1]) + summary[1:]
	}

	ui.Column(c).Key(key).FillWidth().Gap(4).Children(func() {
		hdr := ui.Row(c).AlignSelf(ui.Start).Height(24).Padding(0, 6, 0, 0).
			AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
		hdrHovered := hdr.Hovered()
		hdr.Children(func() {
			fg := p.MutedForeground
			if expanded || hdrHovered {
				fg = p.Foreground
			}
			chev := IconChevronRight
			if expanded {
				chev = IconChevronDown
			}
			ui.Icon(c, chev).Size(11.5, 11.5).TextColor(fg)
			ui.Text(c, summary).FontSize(12.5).FontWeight(400).TextColor(fg).MaxLines(1)
			if fails > 0 {
				ui.Box(c).Padding(1, 6).Radius(4).Background(p.DestructiveBg).Shrink(0).Children(func() {
					ui.Textf(c, a.tl("%d failed", "%d başarısız"), fails).Font(monoFont).FontSize(9.5).TextColor(p.Destructive).SingleLine()
				})
			}
		})
		if hdr.Clicked() {
			a.ExpandedTraces[key] = !expanded
		}

		// Lightweight Vertical-Rail Timeline Tree (centered directly beneath chevron)
		if expanded {
			ui.Row(c).FillWidth().PaddingLeft(5).Gap(10).Children(func() {
				ui.Box(c).Width(1.5).FillHeight().Background(p.Border)
				ui.Column(c).Grow(1).MinWidth(0).Gap(6).PaddingY(2).Children(func() {
					for _, tr := range traces {
						item := tr
						ic, humanVerb, isFileLink, preferDiff := a.humanizeTraceVerb(item.Verb)
						ui.Column(c).FillWidth().Gap(4).Children(func() {
							row := ui.Row(c).FillWidth().Padding(2, 4).Radius(5).Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8)
							if isFileLink && strings.TrimSpace(item.Target) != "" {
								row.Cursor(ui.CursorPointer)
								if row.Hovered() {
									row.Background(p.Canvas)
								}
							}
							row.Children(func() {
								ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(6).Children(func() {
									verbCol := p.ForegroundSoft
									if item.Failed {
										verbCol = p.Destructive
									}
									ui.Icon(c, ic).Size(11.5, 11.5).TextColor(p.MutedForeground).Shrink(0)
									ui.Text(c, humanVerb).FontSize(11.5).FontWeight(600).TextColor(verbCol).SingleLine()
									targetCol := p.MutedForeground
									if isFileLink && row.Hovered() {
										targetCol = p.Foreground
									}
									ui.Text(c, item.Target).Font(monoFont).FontSize(11).TextColor(targetCol).MaxLines(1)
								})
								ui.Text(c, item.Meta).Font(monoFont).FontSize(10).TextColor(p.Faint).SingleLine()
							})
							if isFileLink && row.Clicked() {
								a.openTraceFileInDock(t, item.Target, preferDiff)
							}

							// Borderless Soft Diff Preview for `edit_file` traces
							if item.Verb == "edit_file" && (item.DiffOld != "" || item.DiffNew != "") {
								ui.Column(c).FillWidth().Radius(7).Background(p.Canvas).PaddingY(2).Clip().Children(func() {
									for i, l := range strings.Split(item.DiffOld, "\n") {
										if i >= 6 {
											break
										}
										ui.Box(c).FillWidth().Padding(1.5, 8).Background(p.DiffRemovedBg).Children(func() {
											ui.Text(c, "- "+l).Font(monoFont).FontSize(10.5).TextColor(p.DiffRemoved).MaxLines(1)
										})
									}
									for i, l := range strings.Split(item.DiffNew, "\n") {
										if i >= 6 {
											break
										}
										ui.Box(c).FillWidth().Padding(1.5, 8).Background(p.DiffAddedBg).Children(func() {
											ui.Text(c, "+ "+l).Font(monoFont).FontSize(10.5).TextColor(p.DiffAdded).MaxLines(1)
										})
									}
								})
							} else if strings.TrimSpace(item.Output) != "" {
								outTxt := strings.TrimSpace(item.Output)
								if len(outTxt) > 360 {
									outTxt = outTxt[:360] + "…"
								}
								ui.Box(c).FillWidth().Padding(5, 8).Radius(6).Background(p.Canvas).Children(func() {
									ui.Text(c, outTxt).Font(monoFont).FontSize(10.5).TextColor(p.MutedForeground).Wrap().Selectable()
								})
							}
						})
					}
				})
			})
		}
	})
}

func (a *App) renderTurnChangedFilesCard(c *ui.Context, p Palette, files []worktree.DiffStat) {
	totalAdd, totalDel := 0, 0
	for _, f := range files {
		totalAdd += f.Insertions
		totalDel += f.Deletions
	}
	// Borderless soft-tinted summary card (eliminates nested hard border overload!)
	ui.Column(c).FillWidth().Radius(10).Background(p.Canvas).Padding(4, 0).Clip().Children(func() {
		ui.Row(c).FillWidth().Padding(5, 12).
			Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, IconGitDiff).Size(12, 12).TextColor(p.MutedForeground)
					ui.Textf(c, a.tl("%d files changed", "%d dosya değişti"), len(files)).FontSize(11.5).FontWeight(600).TextColor(p.ForegroundSoft)
					ui.Textf(c, "+%d", totalAdd).Font(monoFont).FontSize(10.5).TextColor(p.DiffAdded)
					ui.Textf(c, "-%d", totalDel).Font(monoFont).FontSize(10.5).TextColor(p.DiffRemoved)
				})
				if toolbarPill(c, p, nil, a.tl("View diff →", "Diff'i görüntüle →"), false, false).Clicked() {
					a.OpenDock(DockChanges)
				}
			})

		for idx, f := range files {
			if idx >= 5 {
				break
			}
			fPath := f.Path
			fRow := ui.Row(c).FillWidth().Padding(5, 11).Justify(ui.SpaceBetween).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if fRow.Hovered() {
				fRow.Background(p.Muted)
			}
			fRow.Children(func() {
				ui.Text(c, fPath).Font(monoFont).FontSize(11).TextColor(p.ForegroundSoft).MaxLines(1)
				ui.Row(c).Gap(4).Children(func() {
					if f.Insertions > 0 {
						ui.Textf(c, "+%d", f.Insertions).Font(monoFont).FontSize(10).TextColor(p.DiffAdded)
					}
					if f.Deletions > 0 {
						ui.Textf(c, "-%d", f.Deletions).Font(monoFont).FontSize(10).TextColor(p.DiffRemoved)
					}
				})
			})
			if fRow.Clicked() {
				// Select matching file in Side-by-Side Changes Dock and open it right beside the chat!
				diffs := worktree.ParseSideBySideDiff(a.Engine.Config.Workspace)
				if cur := a.Engine.ActiveThread(); cur != nil {
					diffs = worktree.ParseSideBySideDiff(cur.Workspace)
				}
				for di, df := range diffs {
					if df.Path == fPath {
						a.SelectedDiffIdx = di
						break
					}
				}
				a.OpenDock(DockChanges)
			}
		}
	})
}

func (a *App) renderAssistantActionBar(c *ui.Context, p Palette, t *agent.Thread, turnIdx int, turn *agent.Turn) {
	bar := ui.Row(c).Key("assistant-actions").FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).PaddingTop(2)
	isLatest := turnIdx == len(t.Turns)-1
	moreOpen := a.MoreMenuTurn == turnIdx
	op := float32(0.55)
	if isLatest || bar.Hovered() || a.UsagePopoverTurn == turnIdx || moreOpen {
		op = 1.0
	}
	bar.Opacity(op).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(2).Children(func() {
			if iconBtn(c, p, IconQuote, 12, false, a.tl("Quote reply", "Yanıtı alıntıla")).Clicked() {
				a.ComposerQuote = truncateSingle(turn.AssistantText, 180)
			}
			if iconBtn(c, p, IconCopy, 12, false, a.tl("Copy Markdown", "Markdown'ı kopyala")).Clicked() {
				c.WriteClipboard(turn.AssistantText)
				c.Toast(a.tl("Copied Markdown response", "Markdown yanıtı kopyalandı"))
			}
			if iconBtn(c, p, IconRefresh, 12, false, a.tl("Regenerate response", "Yanıtı yeniden oluştur")).Clicked() {
				a.Engine.RegenerateTurn(t.ID, turnIdx)
			}

			// Borderless lightweight `‹ 2/2 ›` version pager (zero heavy box distraction!)
			if len(turn.Versions) > 1 {
				ui.Row(c).Height(24).Padding(0, 2).AlignItems(ui.Center).Gap(1).Children(func() {
					if iconBtn(c, p, IconChevronLeft, 11, false, a.tl("Previous version", "Önceki sürüm")).Clicked() {
						a.Engine.SwitchTurnVersion(t.ID, turnIdx, -1)
					}
					ui.Textf(c, "%d/%d", turn.ActiveVersion+1, len(turn.Versions)).
						Font(monoFont).FontSize(10.5).TextColor(p.MutedForeground).SingleLine()
					if iconBtn(c, p, IconChevronRight, 11, false, a.tl("Next version", "Sonraki sürüm")).Clicked() {
						a.Engine.SwitchTurnVersion(t.ID, turnIdx, 1)
					}
				})
			}

			// Left-click `···` Action Popover Menu (crisp icon-annotated OpenKodo popover — 100% reliable non-zero layout!)
			moreBtn := iconBtn(c, p, IconMore, 13, moreOpen, a.tl("More actions", "Diğer işlemler"))
			if moreBtn.Clicked() {
				if moreOpen {
					a.MoreMenuTurn = -1
				} else {
					a.MoreMenuTurn = turnIdx
				}
			}
			if moreOpen {
				openFlag := true
				anchoredPopover(c, p, moreBtn, &openFlag, 236, true, false, func() {
					ui.Column(c).FillWidth().Padding(5).Gap(1.5).Children(func() {
						workLbl := a.tl("Show Usage & Token Details", "Kullanım ve Token Ayrıntılarını Göster")
						if a.ExpandedTurnWork[turnIdx] {
							workLbl = a.tl("Hide Usage & Token Details", "Kullanım ve Token Ayrıntılarını Gizle")
						}
						if popoverMenuRow(c, p, IconCpu, workLbl, false).Clicked() {
							if a.ExpandedTurnWork == nil {
								a.ExpandedTurnWork = map[int]bool{}
							}
							a.ExpandedTurnWork[turnIdx] = !a.ExpandedTurnWork[turnIdx]
							openFlag = false
						}
						if popoverMenuRow(c, p, IconCopy, a.tl("Copy as Markdown", "Markdown olarak kopyala"), false).Clicked() {
							c.WriteClipboard(turn.AssistantText)
							c.Toast(a.tl("Copied Markdown response", "Markdown yanıtı kopyalandı"))
							openFlag = false
						}
						if popoverMenuRow(c, p, IconFileCode, a.tl("Copy Plain Text", "Düz Metin Olarak Kopyala"), false).Clicked() {
							c.WriteClipboard(stripMarkdownPlain(turn.AssistantText))
							c.Toast(a.tl("Copied plain text", "Düz metin kopyalandı"))
							openFlag = false
						}
						ui.Box(c).FillWidth().Height(1).Background(p.Border).MarginY(3)
						if popoverMenuRow(c, p, IconRollback, a.tl("Rollback to Before This Turn…", "Bu Turdan Öncesine Geri Al…"), false).Clicked() {
							a.RollbackTurnIdx = turnIdx
							a.RollbackFilesAndMsgs = true
							a.RollbackModalOpen = true
							openFlag = false
						}
						if popoverMenuRow(c, p, IconFork, a.tl("Fork Conversation Branch", "Sohbet Dalını Çatalla"), false).Clicked() {
							if fk := a.Engine.ForkThreadFromTurn(t.ID, turnIdx); fk != nil {
								a.NavigateToThread(fk.ID)
								c.Toast(a.tl("Forked new conversation branch", "Yeni sohbet dalı çatallandı"))
							}
							openFlag = false
						}
						if popoverMenuRow(c, p, IconLayers, a.tl("Inspect Execution Trace…", "Yürütme İzini İncele…"), false).Clicked() {
							a.TraceModalTurnIdx = turnIdx
							a.TraceModalOpen = true
							openFlag = false
						}
						ui.Box(c).FillWidth().Height(1).Background(p.Border).MarginY(3)
						if popoverMenuRow(c, p, IconTrash, a.tl("Delete Turn", "Turu Sil"), true).Clicked() {
							a.Engine.DeleteTurn(t.ID, turnIdx)
							openFlag = false
						}
					})
				})
				if !openFlag {
					a.MoreMenuTurn = -1
				}
			}
		})

		ts := turn.CreatedAt
		if ts.IsZero() {
			ts = time.Now()
		}
		ui.Text(c, formatRelativeTime(ts)).Font(monoFont).FontSize(10.5).TextColor(p.Faint)
	})
}

// renderApprovalCard renders a calm, de-nested 1 / 2 / 3 approval surface (single outer border + flat option rows + Esc hint).
func (a *App) renderApprovalCard(c *ui.Context, p Palette, t *agent.Thread, pa *agent.PendingApproval) {
	prefix := pa.AllowPrefix
	if prefix == "" {
		prefix = tools.ExtractCommandPrefix(pa.Command)
	}
	isRisky := strings.Contains(pa.Command, "rm ") || strings.Contains(pa.Command, "--force") || strings.Contains(pa.Command, "reset --hard")
	outerBorder := p.BorderStrong
	if isRisky {
		outerBorder = p.Destructive
	}

	ui.Column(c).FillWidth().Padding(14, 16).Radius(12).
		Background(p.Card).Border(1, outerBorder).Gap(10).Children(func() {
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
					icCol := p.Question
					hdrTxt := a.tl("Do you want to proceed?", "Devam etmek istiyor musunuz?")
					if isRisky {
						icCol = p.Destructive
						hdrTxt = a.tl("Destructive shell command — confirm carefully", "Yıkıcı kabuk komutu — dikkatle onaylayın")
					}
					ui.Icon(c, IconShield).Size(13.5, 13.5).TextColor(icCol)
					ui.Text(c, hdrTxt).FontSize(13).FontWeight(600).TextColor(p.Foreground)
				})
				ui.Text(c, a.tl("Shell · "+pa.Scope, "Kabuk · "+pa.Scope)).Font(monoFont).FontSize(10.5).TextColor(p.MutedForeground).SingleLine()
			})

			// Borderless soft command surface (eliminates 3-layer nested boxes!)
			ui.Box(c).FillWidth().Padding(9, 12).Radius(8).Background(p.Canvas).Children(func() {
				ui.Text(c, pa.Command).Font(monoFont).FontSize(12).TextColor(p.Foreground).Wrap().Selectable()
			})

			ui.Column(c).FillWidth().Gap(2).Children(func() {
				optRow := func(num, label, rightHint string, recommended bool) ui.Element {
					bg := ui.Transparent
					weight := 400
					if recommended {
						bg = p.Canvas
						weight = 600
					}
					r := ui.Row(c).FillWidth().Height(32).Padding(0, 10).Radius(7).
						Background(bg).Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer)
					if r.Hovered() {
						r.Background(p.Muted)
					}
					r.Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
							numCol := p.MutedForeground
							if recommended {
								numCol = p.Foreground
							}
							ui.Text(c, num).Font(monoFont).FontSize(11).FontWeight(600).TextColor(numCol).Width(12).Shrink(0)
							ui.Text(c, label).FontSize(12.5).FontWeight(weight).TextColor(p.Foreground).SingleLine()
						})
						if rightHint != "" {
							ui.Text(c, rightHint).Font(monoFont).FontSize(10.5).TextColor(p.Faint).SingleLine()
						}
					})
					return r
				}

				if optRow("1", a.tl("Yes, run command", "Evet, komutu çalıştır"), "↵", true).Clicked() {
					a.ApprovalFeedbackOpen = false
					a.Engine.ResolveApprovalDetailed(t.ID, "allow_once", "")
				}
				if prefix != "" && !isRisky {
					if optRow("2", a.tl(fmt.Sprintf("Yes, and don't ask again for '%s' in this workspace", prefix), fmt.Sprintf("Evet, bu çalışma alanında '%s' için bir daha sorma", prefix)), "", false).Clicked() {
						a.ApprovalFeedbackOpen = false
						a.Engine.ResolveApprovalDetailed(t.ID, "allow_always", "")
						c.Toast(a.tl("Added '"+prefix+"' to workspace allowlist", "'"+prefix+"' çalışma alanı izin listesine eklendi"))
					}
				}
				if optRow("3", a.tl("No, and tell Kodo what to do differently…", "Hayır, Kodo'ya farklı ne yapması gerektiğini söyle…"), "esc", false).Clicked() {
					a.ApprovalFeedbackOpen = !a.ApprovalFeedbackOpen
				}
			})

			if a.ApprovalFeedbackOpen {
				ui.Row(c).FillWidth().Gap(6).Children(func() {
					in := styledInputFocus(c, p, &a.ApprovalFeedbackDraft, a.tl("Tell Kodo how to proceed differently…", "Kodo'ya farklı nasıl ilerleyeceğini anlat…"))
					sendDeny := in.Submitted()
					if dangerBtn(c, p, a.tl("Deny & Instruct", "Reddet ve Yönlendir")).Clicked() {
						sendDeny = true
					}
					if sendDeny {
						fb := a.ApprovalFeedbackDraft
						a.ApprovalFeedbackDraft = ""
						a.ApprovalFeedbackOpen = false
						a.Engine.ResolveApprovalDetailed(t.ID, "deny", fb)
					}
				})
			}
		})
}

func (a *App) renderAskUserCard(c *ui.Context, p Palette, t *agent.Thread, pq *agent.PendingQuestion) {
	ui.Column(c).FillWidth().Padding(14, 16).Radius(11).
		Background(p.Card).Border(1, p.BorderStrong).Gap(10).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
				ui.Icon(c, IconMessage).Size(14, 14).TextColor(p.Ember)
				ui.Text(c, pq.Question).FontSize(13).FontWeight(600).TextColor(p.Foreground).Wrap()
			})
			for idx, opt := range pq.Options {
				choice := opt
				r := ui.Row(c).FillWidth().Height(30).Padding(0, 11).Radius(7).
					Background(p.Canvas).Border(1, p.Border).AlignItems(ui.Center).Gap(8).Cursor(ui.CursorPointer)
				if r.Hovered() {
					r.Background(p.Muted)
				}
				r.Children(func() {
					ui.Text(c, itoa(idx+1)).Font(monoFont).FontSize(11).FontWeight(700).TextColor(p.Ember)
					ui.Text(c, choice).FontSize(12).TextColor(p.Foreground)
				})
				if r.Clicked() {
					a.Engine.ResolveQuestion(t.ID, choice)
				}
			}
			ui.Row(c).FillWidth().Gap(6).Children(func() {
				in := styledInput(c, p, &a.QuestionCustomDraft, a.tl("Or type a custom answer…", "Veya özel bir yanıt yazın…"))
				sub := in.Submitted()
				if primaryBtn(c, p, a.tl("Reply", "Yanıtla")).Clicked() {
					sub = true
				}
				if sub && strings.TrimSpace(a.QuestionCustomDraft) != "" {
					ans := a.QuestionCustomDraft
					a.QuestionCustomDraft = ""
					a.Engine.ResolveQuestion(t.ID, ans)
				}
			})
		})
}

// renderRollbackDialog offers Dual-Mode Rollback ("Rollback files and messages" vs "Rollback files only").
func (a *App) renderRollbackDialog(c *ui.Context, p Palette) {
	t := a.Engine.ActiveThread()
	modalShell(c, p, &a.RollbackModalOpen, 460, a.tl("Rollback Workspace & Conversation", "Çalışma Alanını ve Sohbeti Geri Al"), nil, func() {
		if t == nil || a.RollbackTurnIdx < 0 || a.RollbackTurnIdx >= len(t.Turns) {
			a.RollbackModalOpen = false
			return
		}
		turn := t.Turns[a.RollbackTurnIdx]
		ui.Textf(c, a.tl("Restore to pre-Turn #%d snapshot (%s):", "Tur #%d öncesi anlık görüntüsüne (%s) geri dön:"), a.RollbackTurnIdx+1, firstStr(turn.Snapshot.ID, "baseline")).
			FontSize(12.5).TextColor(p.ForegroundSoft).Wrap()
		ui.Box(c).FillWidth().Padding(7, 10).Radius(7).Background(p.Canvas).Children(func() {
			ui.Text(c, truncateSingle(turn.UserPrompt, 90)).FontSize(11.5).TextColor(p.MutedForeground)
		})

		// Concrete Affected-Files Preview List (eliminates blind rollback anxiety!)
		affected := worktree.PreviewRollbackChanges(t.Workspace, turn.Snapshot)
		if len(affected) > 0 {
			ui.Column(c).FillWidth().Padding(8, 10).Radius(8).Background(p.Canvas).Border(1, p.Border).Gap(4).Children(func() {
				ui.Textf(c, a.tl("Affected Workspace Files (%d)", "Etkilenen Çalışma Alanı Dosyaları (%d)"), len(affected)).FontSize(10.5).FontWeight(600).TextColor(p.MutedForeground)
				for i, af := range affected {
					if i >= 5 {
						ui.Textf(c, a.tl("…and %d more file(s)", "…ve %d dosya daha"), len(affected)-5).FontSize(10.5).TextColor(p.Faint)
						break
					}
					actLbl := a.tl("revert edits", "düzenlemeleri geri al")
					codeCol := p.Working
					if af.Status == "D" {
						actLbl = a.tl("remove added file", "eklenen dosyayı kaldır")
						codeCol = p.Destructive
					} else if af.Status == "A" {
						actLbl = a.tl("restore deleted file", "silinen dosyayı geri getir")
						codeCol = p.Success
					}
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Text(c, af.Status).Font(monoFont).FontSize(10.5).FontWeight(700).TextColor(codeCol).Width(10).Shrink(0)
							ui.Text(c, af.Path).Font(monoFont).FontSize(11).TextColor(p.Foreground).MaxLines(1)
						})
						ui.Text(c, actLbl).FontSize(10.5).TextColor(p.Faint).SingleLine()
					})
				}
			})
		}

		// Selectable Radio Option Cards + standard bottom-right [Cancel] [Rollback] buttons (zero 420px black brick!)
		ui.Column(c).FillWidth().Gap(8).PaddingTop(2).Children(func() {
			radioCard := func(selected bool, title, sub string, onPick func()) {
				border := p.Border
				bg := p.Card
				if selected {
					border = p.Foreground
					bg = p.Canvas
				}
				card := ui.Row(c).FillWidth().Padding(10, 12).Radius(8).Background(bg).Border(1, border).
					AlignItems(ui.Start).Gap(10).Cursor(ui.CursorPointer)
				if card.Hovered() && !selected {
					card.Background(p.Canvas)
				}
				card.Children(func() {
					ui.Box(c).Size(16, 16).Radius(8).Border(1.5, firstCol(selected, p.Foreground, p.BorderStrong)).
						MarginTop(2).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							if selected {
								ui.Box(c).Size(8, 8).Radius(4).Background(p.Foreground)
							}
						})
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(p.Foreground)
						ui.Text(c, sub).FontSize(11).TextColor(p.MutedForeground).Wrap()
					})
				})
				if card.Clicked() {
					onPick()
				}
			}

			radioCard(a.RollbackFilesAndMsgs, a.tr("Rollback files and messages", "回滚文件与对话消息"), a.tr("Rewind workspace files & turns, and restore this message back into the input box.", "还原工作区文件与后续对话，并将本条消息自动回填到输入框。"), func() {
				a.RollbackFilesAndMsgs = true
			})
			radioCard(!a.RollbackFilesAndMsgs, a.tr("Rollback files only", "仅回滚工作区文件"), a.tr("Restore workspace files to this snapshot while keeping conversation messages visible.", "仅将工作区文件还原到快照状态，保留当前聊天记录。"), func() {
				a.RollbackFilesAndMsgs = false
			})

			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).PaddingTop(4).Children(func() {
				if ghostBtn(c, p, a.tr("Cancel", "取消")).Clicked() {
					a.RollbackModalOpen = false
				}
				if primaryBtn(c, p, a.tr("Rollback", "确认回滚")).Clicked() {
					idx := a.RollbackTurnIdx
					includeMsgs := a.RollbackFilesAndMsgs
					restoredPrompt := turn.UserPrompt
					restoredFiles := append([]string(nil), turn.AttachedFiles...)
					restoredAtts := append([]agent.Attachment(nil), turn.Attachments...)
					a.RollbackModalOpen = false
					if err := a.Engine.RollbackToTurn(t.ID, idx, includeMsgs); err != nil {
						c.Toast(a.tl("Rollback failed: ", "Geri alma başarısız: ") + err.Error())
					} else {
						if includeMsgs || strings.TrimSpace(a.ComposerText) == "" {
							a.ComposerText = restoredPrompt
							a.AttachedFiles = restoredFiles
							a.Attachments = restoredAtts
						}
						if includeMsgs {
							c.Toast(a.tr("Rolled back & restored message to input", "已回滚并将消息回填至输入框"))
						} else {
							c.Toast(a.tr("Rolled back workspace files only", "已仅回滚工作区文件"))
						}
					}
				}
			})
		})
	})
}

func (a *App) renderTraceInspectorModal(c *ui.Context, p Palette) {
	t := a.Engine.ActiveThread()
	modalShell(c, p, &a.TraceModalOpen, 640, a.tl("Execution Trace Inspector", "Yürütme İzi İnceleyicisi"), nil, func() {
		if t == nil || a.TraceModalTurnIdx < 0 || a.TraceModalTurnIdx >= len(t.Turns) {
			a.TraceModalOpen = false
			return
		}
		tr := t.Turns[a.TraceModalTurnIdx]
		ui.Row(c).FillWidth().Padding(8, 12).Radius(8).Background(p.Canvas).Border(1, p.Border).
			Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Textf(c, a.tl("Model: %s (%s)", "Model: %s (%s)"), tr.Model, tr.TierLabel).Font(monoFont).FontSize(11.5).FontWeight(600).TextColor(p.Foreground)
				ui.Textf(c, a.tl("TTFT %dms · %s in (%s cached) · %s out", "TTFT %dms · %s giriş (%s önbellek) · %s çıkış"), tr.TTFT.Milliseconds(), formatIntCommas(tr.PromptTokens), formatIntCommas(tr.CachedTokens), formatIntCommas(tr.OutputTokens)).
					Font(monoFont).FontSize(11).TextColor(p.MutedForeground)
			})

		ui.Scroll(c).FillWidth().Height(360).Children(func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				if len(tr.Traces) == 0 {
					ui.Text(c, a.tl("Direct LLM response (0 tool calls executed in this turn).", "Doğrudan LLM yanıtı (bu turda 0 araç çağrısı çalıştırıldı).")).FontSize(12).TextColor(p.MutedForeground).Padding(8)
				}
				for idx, step := range tr.Traces {
					ui.Column(c).FillWidth().Padding(10, 12).Radius(8).Background(p.Canvas).Border(1, p.Border).Gap(5).Children(func() {
						ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
							ui.Textf(c, "#%d · %s", idx+1, step.Verb).Font(monoFont).FontSize(11.5).FontWeight(600).TextColor(p.Foreground)
							ui.Text(c, step.Meta).Font(monoFont).FontSize(10.5).TextColor(p.Ember)
						})
						if step.RawArgs != "" {
							ui.Text(c, a.tl("Args: ", "Argümanlar: ")+step.RawArgs).Font(monoFont).FontSize(10.5).TextColor(p.MutedForeground).Wrap().Selectable()
						}
						if step.Output != "" {
							ui.Text(c, truncateSingle(step.Output, 420)).Font(monoFont).FontSize(10.5).TextColor(p.ForegroundSoft).Wrap().Selectable()
						}
					})
				}
			})
		})
	})
}

func (a *App) renderLightboxModal(c *ui.Context, p Palette) {
	if !a.LightboxOpen {
		return
	}
	ws := a.Engine.Config.Workspace
	if t := a.Engine.ActiveThread(); t != nil {
		ws = t.Workspace
	}
	modalShell(c, p, &a.LightboxOpen, 840, firstStr(a.LightboxTitle, a.tl("Image Preview", "Görsel Önizleme")), func() {
		if toolbarPill(c, p, IconCopy, a.tl("Copy Path", "Yolu Kopyala"), false, false).Clicked() {
			c.WriteClipboard(a.LightboxSrc)
			c.Toast(a.tl("Copied image path", "Görsel yolu kopyalandı"))
		}
	}, func() {
		if a.Media != nil {
			entry := a.Media.Get(ws, a.LightboxSrc)
			if entry.kind == mediaBitmap && entry.bitmap != nil {
				ui.Box(c).FillWidth().Padding(8).Background(p.Canvas).Radius(8).AlignItems(ui.Center).Children(func() {
					ui.Image(c, entry.bitmap).MaxWidth(790).MaxHeight(540)
				})
				return
			}
		}
		ui.Text(c, a.LightboxSrc).Font(monoFont).FontSize(12).TextColor(p.MutedForeground)
	})
}

func firstCol(cond bool, tCol, fCol ui.Color) ui.Color {
	if cond {
		return tCol
	}
	return fCol
}

func stripMarkdownPlain(md string) string {
	s := strings.ReplaceAll(md, "**", "")
	s = strings.ReplaceAll(s, "`", "")
	s = strings.ReplaceAll(s, "### ", "")
	s = strings.ReplaceAll(s, "## ", "")
	s = strings.ReplaceAll(s, "# ", "")
	return strings.TrimSpace(s)
}
