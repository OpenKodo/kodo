package kodoui

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/OpenKodo/kodo/internal/config"
	"github.com/OpenKodo/kodo/internal/gateway"
	"github.com/OpenKodo/kodo/internal/mcp"
	"github.com/OpenKodo/kodo/internal/skills"
	"github.com/OpenKodo/kodo/internal/update"
	"github.com/egoist/mygo/ui"
)

type settingsNavItem struct {
	ID       string
	Label    string
	LabelZH  string
	Keywords string
	Icon     *ui.SVG
}

var settingsSections = []settingsNavItem{
	{"general", "General", "通用设置", "language shortcut autonomy allowlist update github version 语言 快捷键 更新 升级 版本 bahasa pintasan izin otonomi pembaruan versi", IconSliders},
	{"providers", "Providers & Models", "模型与供应商", "api key custom openai anthropic deepseek gemini ollama 供应商 模型 penyedia model kunci api", IconKey},
	{"router", "Context & KV Cache", "上下文与缓存", "kv cache dedup reasoning compaction escalation 缓存 推理 konteks cache pemadatan", IconBolt},
	{"agents", "Sub-Agents", "并行子代理", "profiles architect debugger reviewer explorer 子代理 sub-agen agen", IconUser},
	{"appearance", "Appearance & Chat", "外观与对话", "theme dark light font width queue steer sidebar 主题 字体 tampilan tema huruf obrolan", IconSun},
	{"projects", "Projects & SSH", "项目与远程 SSH", "workspace worktree remote ssh directory 工作区 proyek ruang kerja", IconFolder},
	{"mcp", "MCP Servers", "MCP 服务", "tools protocol stdio presets context7 playwright server mcp alat", IconServer},
	{"skills", "Skills & Prompts", "技能与提示词", "skill.md claude codex agents slash templates 技能 模板 keterampilan prompt", IconBook},
	{"memory", "Local Memory", "本地长期记忆", "memory.md preferences facts auto retrieve 记忆 memori lokal", IconBrain},
	{"usage", "Tokens & Shortcuts", "统计与快捷键", "tokens cache export keybindings 统计 导出 statistik token pintasan", IconLayers},
}

func (a *App) settingsNavLabel(item settingsNavItem) string {
	return a.tr(item.Label, item.LabelZH)
}

func (a *App) renderSettingsCenter(c *ui.Context, p Palette) {
	if c.Shortcut(0, ui.KeyEscape) {
		a.SettingsOpen = false
		return
	}

	ui.Row(c).Fill().MinWidth(0).MinHeight(0).Background(p.Background).Children(func() {
		// 1. Left 228px Settings Navigation Sidebar (TitleBar-safe top spacer + left-aligned Back button!)
		ui.Column(c).Width(228).FillHeight().Background(p.Sidebar).
			BorderWidth(0, 1, 0, 0).BorderColor(p.Border).Children(func() {
			ui.Box(c).FillWidth().Height(titleBarTopSpacer(c)).DragWindow()
				ui.Box(c).FillWidth().Padding(0, 10, 6, 10).Children(func() {
					backRow := ui.Row(c).FillWidth().Height(30).Padding(0, 10).Radius(7).
						AlignItems(ui.Center).Gap(7).Cursor(ui.CursorPointer)
					if backRow.Hovered() {
						backRow.Background(p.Muted)
					}
					backRow.Children(func() {
						ui.Icon(c, IconArrowLeft).Size(13, 13).TextColor(p.MutedForeground)
						ui.Text(c, a.tr("Back to Chat", "返回对话")).FontSize(12.5).FontWeight(500).TextColor(p.ForegroundSoft)
					})
					if backRow.Clicked() {
						a.SettingsOpen = false
					}
				})

				ui.Box(c).FillWidth().Padding(2, 12, 8, 12).Children(func() {
					searchInput(c, p, &a.SettingsSearch, a.tr("Search settings…", "搜索设置项…"))
				})

				q := strings.ToLower(strings.TrimSpace(a.SettingsSearch))
				ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Padding(4, 10).Children(func() {
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						for _, sec := range settingsSections {
							item := sec
							navLbl := a.settingsNavLabel(item)
							if q != "" && !strings.Contains(strings.ToLower(item.Label), q) && !strings.Contains(strings.ToLower(navLbl), q) && !strings.Contains(item.Keywords, q) {
								continue
							}
							isAct := a.SettingsSection == item.ID
							bg := ui.Transparent
							fg := p.MutedForeground
							weight := 400
							border := ui.Transparent
							if isAct {
								bg = p.SidebarAccent
								fg = p.Foreground
								weight = 600
								if !p.Dark {
									border = p.Border
								}
							}
							r := ui.Row(c).FillWidth().Height(32).Padding(0, 10).Radius(7).
								Background(bg).Border(1, border).AlignItems(ui.Center).Gap(9).Cursor(ui.CursorPointer)
							if r.Hovered() && !isAct {
								r.Background(p.Muted)
							}
							r.Children(func() {
								ui.Icon(c, item.Icon).Size(14, 14).TextColor(fg)
								ui.Text(c, navLbl).FontSize(12.5).FontWeight(weight).TextColor(fg).SingleLine()
							})
							if r.Clicked() {
								a.SettingsSection = item.ID
							}
						}
					})
				})

				ui.Row(c).FillWidth().Height(36).Padding(0, 14).
					BorderWidth(1, 0, 0, 0).BorderColor(p.Border).
					Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Text(c, fmt.Sprintf("Kodo %s · Pure Go GPU", update.DisplayVersion(update.Version))).Font(monoFont).FontSize(10).TextColor(p.Faint)
						ui.Text(c, "Esc").Font(monoFont).FontSize(10).TextColor(p.Faint)
					})
			})

		// 2. Right Scrollable Content Column
		activeTitle := a.tr("General", "通用设置")
		for _, s := range settingsSections {
			if s.ID == a.SettingsSection {
				activeTitle = a.settingsNavLabel(s)
				break
			}
		}

		rightCanvas := p.Background
		if !p.Dark {
			rightCanvas = ui.Hex("#fafafb")
		}
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Background(rightCanvas).Children(func() {
			rightPad := titleBarRightInset(c, 28)
			ui.Row(c).FillWidth().Height(44).Padding(0, rightPad, 0, 28).Background(p.Background).
				BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
				Justify(ui.SpaceBetween).AlignItems(ui.Center).DragWindow().Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
						ui.Text(c, a.tr("Settings", "设置")).FontSize(12.5).TextColor(p.Faint)
						ui.Text(c, "/").FontSize(12).TextColor(p.BorderStrong)
						ui.Text(c, activeTitle).FontSize(13.5).FontWeight(600).TextColor(p.Foreground)
					})
					if iconBtn(c, p, IconX, 14, false, "Close settings (Esc)").Clicked() {
						a.SettingsOpen = false
					}
				})

			maxW := float32(720)
			if a.SettingsSection == "providers" {
				maxW = 900
			}
			ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Padding(26, 32, 52, 32).Children(func() {
				ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Column(c).FillWidth().MaxWidth(maxW).Gap(24).Children(func() {
						switch a.SettingsSection {
						case "general":
							a.renderSettingsGeneral(c, p)
						case "providers":
							a.renderSettingsProviders(c, p)
						case "router":
							a.renderSettingsRouter(c, p)
						case "agents":
							a.renderSettingsAgents(c, p)
						case "appearance":
							a.renderSettingsAppearance(c, p)
						case "projects":
							a.renderSettingsProjects(c, p)
						case "mcp":
							a.renderSettingsMCP(c, p)
						case "skills":
							a.renderSettingsSkills(c, p)
						case "memory":
							a.renderSettingsMemory(c, p)
						case "usage":
							a.renderSettingsUsage(c, p)
						default:
							a.renderSettingsGeneral(c, p)
						}
					})
				})
			})
		})
	})
}

// 1. GENERAL & AUTONOMY ALLOWLIST
func (a *App) renderSettingsGeneral(c *ui.Context, p Palette) {
	cfg := a.Engine.Config
	settingsGroup(c, p, a.tr("Interaction & Safety", "交互与执行安全"), "", func() {
		settingsRow(c, p, a.tr("Interface Language", "界面语言"), a.tr("Switches menus, workspace controls, and assistant hints live.", "实时切换导航菜单、输入框与工作台界面语言。"), false, func() {
			segmentedControl(c, p, []segmentOption{
				{ID: "en", Label: "English"},
				{ID: "zh", Label: "简体中文"},
				{ID: "id", Label: "Bahasa Indonesia"},
			}, cfg.UI.Language, func(v string) {
				cfg.UI.Language = v
				a.Engine.SaveConfig()
			})
		})
		settingsRow(c, p, a.tr("Send Message Shortcut", "发送消息快捷键"), a.tr("Press Shift + Enter for a newline when Enter sends.", "使用 Enter 发送时，按 Shift + Enter 换行。"), false, func() {
			segmentedControl(c, p, []segmentOption{
				{ID: "enter", Label: "Enter"},
				{ID: "cmd_enter", Label: kbdModEnter()},
			}, cfg.SendShortcut, func(v string) {
				cfg.SendShortcut = v
				a.Engine.SaveConfig()
			})
		})
		settingsRow(c, p, a.tr("Default Autonomy", "默认执行权限模式"), a.tr("Smart Auto runs read-only & allowlisted tools automatically.", "Smart Auto 自动执行只读与白名单命令，修改或非常规命令前询问。"), true, func() {
			segmentedControl(c, p, []segmentOption{
				{ID: "ask", Label: a.tr("Ask", "询问")},
				{ID: "auto", Label: "Smart Auto"},
				{ID: "turbo", Label: "Turbo"},
			}, cfg.AutonomyMode, func(v string) {
				a.Engine.SetAutonomyMode(v)
			})
		})
	})

	settingsGroup(c, p, a.tr("Safe Command Allowlist", "安全命令白名单"), a.tr("Auto-approved command prefixes when running in Smart Auto mode.", "在 Smart Auto 模式下匹配以下前缀的终端命令将自动放行，无需手动审批。"), func() {
		divCol := p.Border
		if !p.Dark {
			divCol = ui.RGBA(15, 15, 22, 0.055)
		}
		ui.Column(c).FillWidth().Children(func() {
			ui.Row(c).FillWidth().Padding(16, 18).
				BorderWidth(0, 0, 1, 0).BorderColor(divCol).
				Gap(7).Wrap().Children(func() {
					if len(cfg.SafeCommandAllowlist) == 0 {
						ui.Text(c, "No command prefixes allowlisted yet.").FontSize(12).TextColor(p.Faint)
					}
					for idx, pref := range cfg.SafeCommandAllowlist {
						pi := idx
						chip := ui.Row(c).Height(28).Padding(0, 7, 0, 10).Radius(7).
							Background(p.Canvas).Border(1, p.Border).
							AlignItems(ui.Center).Gap(5)
						chip.Children(func() {
							ui.Text(c, pref).Font(monoFont).FontSize(11.5).TextColor(p.ForegroundSoft).SingleLine()
							rm := ui.Box(c).Size(17, 17).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
							if rm.Hovered() {
								rm.Background(p.Muted)
							}
							rm.Children(func() {
								ui.Icon(c, IconX).Size(9.5, 9.5).TextColor(p.MutedForeground)
							})
							if rm.Clicked() {
								cfg.SafeCommandAllowlist = slices.Delete(cfg.SafeCommandAllowlist, pi, pi+1)
								a.Engine.SaveConfig()
							}
						})
					}
				})

			ui.Row(c).FillWidth().Padding(12, 18).AlignItems(ui.Center).Gap(10).Children(func() {
				var in ui.Element
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					in = styledInput(c, p, &a.NewAllowCmdDraft, a.tr("Add command prefix, e.g. pnpm exec vitest or cargo check…", "添加安全命令前缀，例如 pnpm exec vitest 或 cargo check…"))
				})
				hasPrefix := strings.TrimSpace(a.NewAllowCmdDraft) != ""
				addTriggered := in.Submitted() && hasPrefix
				addLbl := a.tr("Add Prefix", "添加前缀")
				if hasPrefix {
					if primaryBtn(c, p, addLbl).Clicked() {
						addTriggered = true
					}
				} else {
					if secondaryBtn(c, p, addLbl).Clicked() {
						in.Focus()
					}
				}
				if addTriggered {
					draft := strings.TrimSpace(a.NewAllowCmdDraft)
					if !config.IsValidAllowlistPrefix(draft) {
						c.Toast(a.tr("Rejected: shell metacharacters or unsafe flags are not allowed", "已拒绝：安全白名单前缀不允许包含 Shell 连接符或高危参数"))
					} else {
						cfg.AllowCommandPrefix("", draft)
						a.NewAllowCmdDraft = ""
						a.Engine.SaveConfig()
					}
				}
			})
		})
	})

	a.renderSettingsUpdates(c, p)
}

// 2. MULTI-PROVIDER & CUSTOM PROVIDER STUDIO (2-column Provider List + Detail & Model Manager)
func (a *App) renderSettingsProviders(c *ui.Context, p Palette) {
	cfg := a.Engine.Config
	cfg.EnsureProviders()
	if a.SelectedProviderID == "" && len(cfg.Providers) > 0 {
		a.SelectedProviderID = cfg.Providers[0].ID
	}

	cardBorder := p.Border
	if !p.Dark {
		cardBorder = ui.RGBA(15, 15, 22, 0.07)
	}
	softCard := func(col ui.Element) ui.Element {
		col.Background(p.Card).Border(1, cardBorder).Radius(12)
		if !p.Dark {
			col.Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.025))
		}
		return col
	}

	ui.Row(c).FillWidth().Padding(0, 4).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Gap(2.5).Children(func() {
			ui.Text(c, strings.ToUpper(a.tr("LLM Providers & Custom Endpoints", "模型供应商与自定义接口"))).
				FontSize(10.5).FontWeight(600).TextColor(p.MutedForeground).SingleLine()
			ui.Text(c, a.tr(
				"Enabled providers appear grouped in the Composer model picker; models are synced verbatim from GET /models.",
				"启用的供应商将在输入框模型选择器中分组展示；所有模型均原样同步自接口 GET /models。",
			)).FontSize(11.5).TextColor(p.Faint)
		})
		if secondaryBtn(c, p, a.tr("+ Add Custom Provider", "+ 添加自定义供应商")).Clicked() {
			a.NewCustomProvOpen = !a.NewCustomProvOpen
		}
	})

	// Inline Custom Provider Creation Card
	if a.NewCustomProvOpen {
		ui.Column(c).FillWidth().Padding(14, 16).Radius(10).Background(p.Card).Border(1, p.BorderStrong).Gap(10).Children(func() {
			ui.Text(c, "Add Custom OpenAI / Anthropic Provider").FontSize(13).FontWeight(600).TextColor(p.Foreground)
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					styledInput(c, p, &a.NewProvName, "Provider Name (e.g. Local vLLM, Custom Gateway)…")
				})
				segmentedControl(c, p, []segmentOption{
					{ID: "openai-chat", Label: "OpenAI Compatible"},
					{ID: "anthropic-messages", Label: "Anthropic Messages"},
				}, a.NewProvFormat, func(f string) {
					a.NewProvFormat = f
				})
			})
			styledInput(c, p, &a.NewProvURL, "Base URL (e.g. https://api.example.com/v1 or http://localhost:8000/v1)")
			styledInput(c, p, &a.NewProvKey, "API Key (optional for local servers)")
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if ghostBtn(c, p, "Cancel").Clicked() {
					a.NewCustomProvOpen = false
				}
				if primaryBtn(c, p, "Save & Sync /models").Clicked() && strings.TrimSpace(a.NewProvName) != "" && strings.TrimSpace(a.NewProvURL) != "" {
					id := fmt.Sprintf("custom-%d", time.Now().Unix()%100000)
					newP := config.ProviderConfig{
						ID:        id,
						Name:      strings.TrimSpace(a.NewProvName),
						Type:      "custom",
						APIFormat: firstStr(a.NewProvFormat, "openai-chat"),
						BaseURL:   strings.TrimRight(strings.TrimSpace(a.NewProvURL), "/"),
						APIKey:    strings.TrimSpace(a.NewProvKey),
						Enabled:   true,
						Custom:    true,
						Models:    nil, // Populated purely from GET <baseURL>/models!
					}
					cfg.Providers = append(cfg.Providers, newP)
					a.SelectedProviderID = id
					a.NewProvName, a.NewProvURL, a.NewProvKey = "", "", ""
					a.NewCustomProvOpen = false
					a.Engine.SaveConfig()
					a.ProviderTestStatus = "Syncing /models…"
					a.Engine.SyncProviderModels(id, func(n int, err error) {
						if err != nil {
							a.ProviderTestStatus = "Sync failed: " + err.Error()
						} else {
							a.ProviderTestStatus = fmt.Sprintf("Synced %d models from /models", n)
						}
					})
				}
			})
		})
	}

	// Two-Column Provider Studio: Left Provider Rail (236px) + Right Provider Detail Card
	ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(16).Children(func() {
		// Left Provider List
		softCard(ui.Column(c).Width(236).Shrink(0).Padding(6).Gap(2)).Children(func() {
			for i := range cfg.Providers {
				prov := cfg.Providers[i]
				pid := prov.ID
				isSel := pid == a.SelectedProviderID
				bg := ui.Transparent
				if isSel {
					bg = p.Muted
				}
				r := ui.Row(c).FillWidth().Height(34).Padding(0, 8).Radius(7).Background(bg).
					Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
				if r.Hovered() && !isSel {
					r.Background(p.Canvas)
				}
				r.Children(func() {
					ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
						providerBadge(c, p, prov.Type, 18)
						ui.Text(c, prov.Name).FontSize(12.5).FontWeight(500).TextColor(p.Foreground).MaxLines(1)
					})
					ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(5).Children(func() {
						if prov.Custom {
							ui.Box(c).Padding(1, 5).Radius(4).Background(p.Canvas).Border(1, p.Border).Children(func() {
								ui.Text(c, "CUSTOM").Font(monoFont).FontSize(8.5).TextColor(p.MutedForeground).SingleLine()
							})
						}
						dotCol := p.BorderStrong
						if prov.Enabled && (prov.Type == "ollama" || prov.Custom || strings.TrimSpace(prov.APIKey) != "") {
							dotCol = p.Success
						} else if prov.Enabled {
							dotCol = p.Ember
						}
						ui.Box(c).Size(6, 6).Radius(3).Background(dotCol)
					})
				})
				if r.Clicked() {
					a.SelectedProviderID = pid
					a.ProviderTestStatus = ""
				}
			}
		})

		// Right Provider Detail & Models Panel
		prov, ok := cfg.ProviderByID(a.SelectedProviderID)
		if !ok && len(cfg.Providers) > 0 {
			prov = &cfg.Providers[0]
		}
		if prov == nil {
			return
		}

		ui.Column(c).Grow(1).MinWidth(0).Gap(16).Children(func() {
			// Connection & Auth Card
			softCard(ui.Column(c).FillWidth().Padding(16, 18).Gap(12)).Children(func() {
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
						providerBadge(c, p, prov.Type, 22)
						ui.Column(c).Gap(1).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
								ui.Text(c, prov.Name).FontSize(14).FontWeight(600).TextColor(p.Foreground)
								if prov.Custom {
									ui.Box(c).Padding(1, 5).Radius(4).Background(p.Canvas).Border(1, p.Border).Children(func() {
										ui.Text(c, "CUSTOM").Font(monoFont).FontSize(9).TextColor(p.MutedForeground)
									})
								}
							})
							ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
								ui.Text(c, prov.BaseURL).Font(monoFont).FontSize(10.5).TextColor(p.Faint).MaxLines(1)
								if prov.ID == "openkodo" && prov.BaseURL != config.DefaultBaseURL {
									if toolbarPill(c, p, IconRefresh, a.tr("Reset Default", "恢复官方地址"), false, false).Clicked() {
										prov.BaseURL = config.DefaultBaseURL
										cfg.BaseURL = config.DefaultBaseURL
										a.ProviderTestStatus = ""
										a.Engine.SaveConfig()
									}
								}
							})
						})
					})
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						if prov.Custom {
							if ghostBtn(c, p, "Delete").Clicked() {
								for idx := range cfg.Providers {
									if cfg.Providers[idx].ID == prov.ID {
										cfg.Providers = slices.Delete(cfg.Providers, idx, idx+1)
										break
									}
								}
								a.SelectedProviderID = "openkodo"
								a.Engine.SaveConfig()
								return
							}
						}
						en := prov.Enabled
						if compactSwitch(c, p, &en) {
							prov.Enabled = en
							a.Engine.SaveConfig()
							if en {
								a.Engine.SyncProviderModels(prov.ID, nil)
							}
						}
					})
				})

				if prov.Custom {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Wire Protocol").FontSize(11.5).FontWeight(500).TextColor(p.MutedForeground)
						segmentedControl(c, p, []segmentOption{
							{ID: "openai-chat", Label: "OpenAI (/chat/completions)"},
							{ID: "anthropic-messages", Label: "Anthropic (/v1/messages)"},
						}, prov.APIFormat, func(fmtVal string) {
							prov.APIFormat = fmtVal
							a.Engine.SaveConfig()
						})
					})
				}

				// First-class 1-Click OpenKodo Browser Sign-In (30-Day Local Session Persistence!)
				if prov.ID == "openkodo" {
					auth := a.Engine.AuthStatus()
					ui.Column(c).FillWidth().Padding(12, 14).Radius(10).Background(p.Canvas).Border(1, p.Border).Gap(9).Children(func() {
						if auth.SignedIn {
							ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(12).Children(func() {
								ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
									ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
										ui.Box(c).Size(7, 7).Radius(3.5).Background(p.Success)
										ui.Text(c, a.tr("Connected to OpenKodo", "已登录 OpenKodo 账号")).
											FontSize(12.5).FontWeight(600).TextColor(p.Foreground)
										if auth.Plan != "" {
											ui.Box(c).Padding(1, 6).Radius(4).Background(p.Card).Border(1, p.Border).Children(func() {
												ui.Text(c, strings.ToUpper(auth.Plan)).Font(monoFont).FontSize(9.5).FontWeight(600).TextColor(p.Success).SingleLine()
											})
										}
									})
									emailTxt := firstStr(auth.Email, "OpenKodo Account")
									ui.Textf(c, a.tr("%s · %d days remaining (30-day local session)", "%s · 本地登录态剩余 %d 天有效（30 天免登录）"),
										emailTxt, auth.DaysRemaining).FontSize(11).TextColor(p.MutedForeground).MaxLines(1)
								})
								ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(6).Children(func() {
									if secondaryBtn(c, p, a.tr("Refresh Login", "重新授权")).Clicked() {
										a.StartOpenKodoSignIn(c)
									}
									if ghostBtn(c, p, a.tr("Sign Out", "退出登录")).Clicked() {
										a.Engine.SignOutOpenKodo()
									}
								})
							})
						} else if auth.Pending {
							ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Wrap().Children(func() {
								ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
									ui.Spinner(c).Size(13, 13)
									ui.Column(c).Gap(2).Children(func() {
										ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
											ui.Text(c, a.tr("Complete sign-in in your browser…", "请在打开的浏览器页面完成授权…")).
												FontSize(12.5).FontWeight(600).TextColor(p.Foreground)
											if auth.UserCode != "" {
												ui.Box(c).Padding(1, 6).Radius(4).Background(p.Card).Border(1, p.Border).Children(func() {
													ui.Text(c, auth.UserCode).Font(monoFont).FontSize(10.5).FontWeight(600).TextColor(p.Ember)
												})
											}
										})
										ui.Text(c, a.tr("Once approved in browser, Kodo connects automatically and stays signed in for 30 days.", "浏览器确认后将自动跳转回客户端并同步模型，本地保留 30 天登录态。")).
											FontSize(11).TextColor(p.MutedForeground)
									})
								})
								ui.Row(c).Gap(6).Children(func() {
									if auth.VerifyURI != "" {
										if secondaryBtn(c, p, a.tr("Open Browser", "再次打开浏览器")).Clicked() {
											a.OpenExternalBrowser(c, auth.VerifyURI)
										}
									}
									if ghostBtn(c, p, a.tr("Cancel", "取消")).Clicked() {
										a.Engine.CancelOpenKodoBrowserLogin()
									}
								})
							})
						} else {
							ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Wrap().Children(func() {
								ui.Column(c).Grow(1).MinWidth(200).Gap(2).Children(func() {
									title := a.tr("1-Click Browser Sign-In (Recommended)", "浏览器一键登录 OpenKodo（推荐）")
									if auth.ExpiredNotice {
										title = a.tr("30-Day Session Expired — Sign In Again", "30 天本地登录态已过期 — 请重新登录")
									}
									ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(p.Foreground)
									desc := a.tr("Sign in on OpenKodo in your browser and jump right back — keeps local session for 30 days without pasting keys.", "点击跳转 OpenKodo 登录页，授权后自动返回客户端并保留 30 天登录态，无需手动复制粘贴 Key。")
									if auth.Error != "" {
										desc = auth.Error
									}
									ui.Text(c, desc).FontSize(11).TextColor(firstCol(auth.Error != "", p.Destructive, p.MutedForeground)).Wrap()
								})
								if primaryBtn(c, p, a.tr("Sign in with OpenKodo", "登录 OpenKodo")).Clicked() {
									a.StartOpenKodoSignIn(c)
								}
							})
						}
					})
				}

				showManualFields := prov.ID != "openkodo" || a.ManualKeyOpen || (!a.Engine.Config.IsOpenKodoSignedIn() && strings.TrimSpace(prov.APIKey) != "")
				if prov.ID == "openkodo" {
					toggleLbl := a.tr("Advanced: Manual Endpoint & API Key ▸", "高级选项：手动配置接口地址与 API Key ▸")
					if showManualFields {
						toggleLbl = a.tr("Advanced: Manual Endpoint & API Key ▾", "高级选项：手动配置接口地址与 API Key ▾")
					}
					advToggle := ui.Box(c).AlignSelf(ui.Start).Padding(2, 4).Radius(4).Cursor(ui.CursorPointer).Children(func() {
						ui.Text(c, toggleLbl).FontSize(11).TextColor(p.MutedForeground)
					})
					if advToggle.Clicked() {
						a.ManualKeyOpen = !showManualFields
						showManualFields = a.ManualKeyOpen
					}
				}

				if showManualFields {
					// Base URL
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						ui.Text(c, "API Base URL").FontSize(11.5).FontWeight(500).TextColor(p.MutedForeground)
						if styledInput(c, p, &prov.BaseURL, "https://api.example.com/v1").Changed() {
							if prov.ID == "openkodo" {
								cfg.BaseURL = prov.BaseURL
							}
							a.Engine.SaveConfig()
						}
					})

					// API Key with Show/Hide Eye Toggle & Test Connection
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						ui.Text(c, "API Key").FontSize(11.5).FontWeight(500).TextColor(p.MutedForeground)
						ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Grow(1).MinWidth(0).Children(func() {
								in := styledInput(c, p, &prov.APIKey, "Enter API key…")
								if !a.ShowProviderAPIKey {
									in.Password()
								}
								if in.Changed() {
									if prov.APIKey != "" && !prov.Enabled {
										prov.Enabled = true
									}
									if prov.ID == "openkodo" {
										cfg.APIKey = prov.APIKey
									}
									a.Engine.SaveConfig()
								}
							})
							eyeIc := IconEye
							if a.ShowProviderAPIKey {
								eyeIc = IconEyeOff
							}
							if iconBtn(c, p, eyeIc, 13.5, a.ShowProviderAPIKey, "Show / hide API key").Clicked() {
								a.ShowProviderAPIKey = !a.ShowProviderAPIKey
							}
							if secondaryBtn(c, p, "Test Connection").Clicked() {
								a.ProviderTestStatus = "Testing endpoint…"
								testModel := ""
								if len(prov.Models) > 0 {
									testModel = prov.Models[0].ID
								}
								opts := gateway.ChatOptions{
									ProviderID:   prov.ID,
									ProviderName: prov.Name,
									APIFormat:    prov.APIFormat,
									BaseURL:      prov.BaseURL,
									APIKey:       prov.APIKey,
									Model:        testModel,
								}
								go func() {
									lat, msg, err := a.Engine.Gateway.TestProviderConnection(context.Background(), opts)
									a.DispatchUI(func() {
										if err != nil {
											a.ProviderTestStatus = fmt.Sprintf("Failed (%dms): %s", lat, err.Error())
										} else {
											a.ProviderTestStatus = msg
										}
									})
								}()
							}
						})
					})
				}
				if a.ProviderTestStatus != "" {
					lowerSt := strings.ToLower(a.ProviderTestStatus)
					col := p.Success
					if strings.Contains(lowerSt, "fail") || strings.Contains(lowerSt, "error") || strings.Contains(lowerSt, "refused") {
						col = p.Destructive
					} else if strings.HasSuffix(a.ProviderTestStatus, "…") || strings.HasSuffix(a.ProviderTestStatus, "...") {
						col = p.MutedForeground
					}
					ui.Text(c, a.ProviderTestStatus).Font(monoFont).FontSize(11).TextColor(col)
				}
			})

			// Provider Models Card (Pure API-Fetched /models — ZERO custom/invented model injection!)
			softCard(ui.Column(c).FillWidth().Clip()).Children(func() {
				ui.Row(c).FillWidth().Padding(12, 18).BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
					Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Gap(2).Children(func() {
							ui.Textf(c, a.tr("API Models (%d)", "接口模型列表 (%d)"), len(prov.Models)).FontSize(13).FontWeight(600).TextColor(p.Foreground)
							ui.Text(c, a.tr("Synced directly from GET /models — displays exact models served by the endpoint.", "直接从 GET /models 接口拉取，接口返回什么就原样展示什么。")).
								FontSize(11).TextColor(p.MutedForeground)
						})
						if secondaryBtn(c, p, a.tr("↻ Sync /models", "↻ 同步 /models")).Clicked() {
							pid := prov.ID
							a.ProviderTestStatus = "Syncing live /models…"
							a.Engine.SyncProviderModels(pid, func(count int, err error) {
								a.DispatchUI(func() {
									if err != nil {
										a.ProviderTestStatus = "Sync failed: " + err.Error()
									} else {
										a.ProviderTestStatus = fmt.Sprintf("Synced %d models from endpoint", count)
									}
								})
							})
						}
					})

				if len(prov.Models) == 0 {
					ui.Text(c, "No models loaded yet. Configure API Key above and click '↻ Sync /models' to fetch available models.").
						FontSize(12).TextColor(p.MutedForeground).Padding(18)
				}

				// Clean 1px hairline-divided API model rows
				for mi := range prov.Models {
					m := &prov.Models[mi]
					mid := m.ID
					enabled := prov.IsModelEnabled(mid)
					bw := float32(1)
					if mi == len(prov.Models)-1 {
						bw = 0
					}
					ui.Row(c).FillWidth().Padding(10, 18).
						BorderWidth(0, 0, bw, 0).BorderColor(p.Border).
						Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(12).Children(func() {
							ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
								ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
									ui.Text(c, m.Name).FontSize(12.5).FontWeight(500).TextColor(p.Foreground)
									if m.ID != m.Name {
										ui.Text(c, m.ID).Font(monoFont).FontSize(10.5).TextColor(p.Faint)
									}
								})
								var metaParts []string
								if m.ContextWindow > 0 {
									metaParts = append(metaParts, fmt.Sprintf("%s context", formatContextCount(m.ContextWindow)))
								}
								if m.MaxOutputTokens > 0 {
									metaParts = append(metaParts, fmt.Sprintf("%s max output", formatContextCount(m.MaxOutputTokens)))
								}
								if len(m.ReasoningEfforts) > 0 {
									metaParts = append(metaParts, "thinking: "+strings.Join(m.ReasoningEfforts, "/"))
								}
								if len(metaParts) > 0 {
									ui.Text(c, strings.Join(metaParts, " · ")).Font(monoFont).FontSize(10.5).TextColor(p.MutedForeground)
								}
							})
							ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(8).Children(func() {
								mKind := m.EffectiveKind()
								if mKind == "image" {
									ui.Row(c).Padding(1.5, 6).Radius(4).Background(p.Canvas).Border(1, p.Border).AlignItems(ui.Center).Gap(4).Children(func() {
										ui.Icon(c, IconCamera).Size(10.5, 10.5).TextColor(p.Ember)
										ui.Text(c, "IMAGE").Font(monoFont).FontSize(9).TextColor(p.MutedForeground)
									})
								} else if mKind == "video" {
									ui.Row(c).Padding(1.5, 6).Radius(4).Background(p.Canvas).Border(1, p.Border).AlignItems(ui.Center).Gap(4).Children(func() {
										ui.Icon(c, IconVideo).Size(10.5, 10.5).TextColor(p.Ember)
										ui.Text(c, "VIDEO").Font(monoFont).FontSize(9).TextColor(p.MutedForeground)
									})
								} else {
									if m.SupportsTools {
										ui.Icon(c, IconCode).Size(12, 12).TextColor(p.Faint)
									}
									if m.SupportsVision {
										ui.Icon(c, IconEye).Size(12, 12).TextColor(p.Faint)
									}
									if m.SupportsReasoning {
										ui.Icon(c, IconLightbulb).Size(12, 12).TextColor(p.Faint)
									}
								}
								if compactSwitch(c, p, &enabled) {
									if len(prov.EnabledModels) == 0 {
										for _, allM := range prov.Models {
											if allM.ID != mid {
												prov.EnabledModels = append(prov.EnabledModels, allM.ID)
											}
										}
									} else if enabled {
										if !slices.Contains(prov.EnabledModels, mid) {
											prov.EnabledModels = append(prov.EnabledModels, mid)
										}
									} else {
										if idx := slices.Index(prov.EnabledModels, mid); idx >= 0 {
											prov.EnabledModels = slices.Delete(prov.EnabledModels, idx, idx+1)
										}
									}
									a.Engine.SaveConfig()
								}
							})
						})
				}
			})
		})
	})
}

// 3. CONTEXT & KV CACHE
func (a *App) renderSettingsRouter(c *ui.Context, p Palette) {
	cfg := a.Engine.Config
	archProv, archSpec, archRef := cfg.ResolveModelRef(cfg.ArchitectModelRef)
	settingsGroup(c, p, "KV Prefix Cache & Architect / Executor Pairing", "Maximize sticky KV prefix hit rate while optionally pairing a frontier planner with a fast coding executor.", func() {
		settingsRow(c, p, "Architect / Executor Dual-Model Pairing", "Use a frontier reasoning model on initial architecture/debug planning turns, then execute edits & tests on your active coding model.", false, func() {
			if compactSwitch(c, p, &cfg.ArchitectMode) {
				a.Engine.SaveConfig()
			}
		})
		settingsRow(c, p, "Architect Planning Model", "Model used for Turn 1 architecture planning when Dual-Model Pairing is enabled.", false, func() {
			archBtn := toolbarPill(c, p, nil, archProv.Name+" · "+archSpec.Name, a.ArchitectModelPopover, true)
			if archBtn.Clicked() {
				a.ArchitectModelPopover = !a.ArchitectModelPopover
			}
			anchoredPopover(c, p, archBtn, &a.ArchitectModelPopover, 310, false, true, func() {
				ui.Scroll(c).FillWidth().MaxHeight(260).Padding(6).Children(func() {
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						for _, g := range cfg.EnabledProviderGroups() {
							ui.Text(c, g.Provider.Name).FontSize(10).FontWeight(600).TextColor(p.Faint).Padding(4, 6, 1, 6)
							for _, m := range g.Models {
								candRef := g.Provider.ID + ":" + m.ID
								mName := m.Name
								sel := candRef == archRef
								r := ui.Row(c).FillWidth().Height(28).Padding(0, 8).Radius(6).
									Justify(ui.SpaceBetween).AlignItems(ui.Center).Cursor(ui.CursorPointer)
								if sel || r.Hovered() {
									r.Background(p.Muted)
								}
								r.Children(func() {
									ui.Text(c, mName).FontSize(12).FontWeight(500).TextColor(p.Foreground).MaxLines(1)
									if sel {
										ui.Icon(c, IconCheck).Size(11.5, 11.5).TextColor(p.Foreground)
									}
								})
								if r.Clicked() {
									cfg.ArchitectModelRef = candRef
									a.ArchitectModelPopover = false
									a.Engine.SaveConfig()
								}
							}
						}
					})
				})
			})
		})
		settingsRow(c, p, "ReadCache File Deduplication", "Avoids re-sending unchanged file line ranges within the same session (saves 25–40% input tokens).", false, func() {
			if compactSwitch(c, p, &cfg.ReadCacheDedup) {
				a.Engine.SaveConfig()
			}
		})
		settingsRow(c, p, "Default Reasoning Effort", "Controls extended thinking budget on reasoning-capable models.", false, func() {
			segmentedControl(c, p, []segmentOption{
				{ID: "none", Label: "Off"},
				{ID: "low", Label: "Low"},
				{ID: "medium", Label: "Med"},
				{ID: "high", Label: "High"},
				{ID: "max", Label: "Max"},
			}, cfg.ReasoningEffort, func(v string) {
				cfg.ReasoningEffort = v
				a.Engine.SaveConfig()
			})
		})
		settingsRow(c, p, "Prefix-Preserving Auto-Compaction", "Summarizes middle history while keeping index-0 system prompt frozen.", false, func() {
			if compactSwitch(c, p, &cfg.AutoCompactEnabled) {
				a.Engine.SaveConfig()
			}
		})
		settingsRow(c, p, "Auto-Compaction Threshold", "Context window utilization percentage (40%–98%) that triggers sliding-tail compaction.", true, func() {
			if a.CompactThresholdSynced != cfg.AutoCompactThreshold {
				a.CompactThresholdSynced = cfg.AutoCompactThreshold
				a.CompactThresholdDraft = itoa(cfg.AutoCompactThreshold)
			}
			applyThreshold := func(val int) {
				if val < 40 {
					val = 40
				} else if val > 98 {
					val = 98
				}
				cfg.AutoCompactThreshold = val
				a.CompactThresholdSynced = val
				a.CompactThresholdDraft = itoa(val)
				a.Engine.SaveConfig()
			}
			parseDraft := func(raw string) (int, bool) {
				s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "%"))
				if s == "" {
					return 0, false
				}
				n := 0
				for _, r := range s {
					if r < '0' || r > '9' {
						return 0, false
					}
					n = n*10 + int(r-'0')
					if n > 999 {
						break
					}
				}
				return n, true
			}

			cur := itoa(cfg.AutoCompactThreshold)
			segmentedControl(c, p, []segmentOption{
				{ID: "50", Label: "50%"},
				{ID: "65", Label: "65%"},
				{ID: "80", Label: "80%"},
				{ID: "90", Label: "90%"},
			}, cur, func(v string) {
				if n, ok := parseDraft(v); ok {
					applyThreshold(n)
				}
			})

			ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
				if ghostBtn(c, p, "−").Clicked() {
					applyThreshold(cfg.AutoCompactThreshold - 5)
				}
				ui.Row(c).Width(62).AlignItems(ui.Center).Gap(2).Children(func() {
					var in ui.Element
					ui.Box(c).Width(46).Children(func() {
						in = styledInput(c, p, &a.CompactThresholdDraft, "80")
					})
					ui.Text(c, "%").Font(monoFont).FontFeatures("tnum").FontSize(11.5).TextColor(p.MutedForeground)
					if in.Submitted() {
						if n, ok := parseDraft(a.CompactThresholdDraft); ok {
							applyThreshold(n)
						} else {
							a.CompactThresholdDraft = itoa(cfg.AutoCompactThreshold)
						}
					} else if n, ok := parseDraft(a.CompactThresholdDraft); ok && n >= 40 && n <= 98 && n != cfg.AutoCompactThreshold {
						cfg.AutoCompactThreshold = n
						a.CompactThresholdSynced = n
						a.Engine.SaveConfig()
					}
				})
				if ghostBtn(c, p, "+").Clicked() {
					applyThreshold(cfg.AutoCompactThreshold + 5)
				}
			})
		})
	})
}

// 4. SUB-AGENTS ROSTER
func (a *App) renderSettingsAgents(c *ui.Context, p Palette) {
	cfg := a.Engine.Config
	settingsGroup(c, p, "Parallel Sub-Agent Profiles", "Specialist read-only and verification sub-agents invoked via spawn_subagent.", func() {
		for idx, ag := range cfg.AgentProfiles {
			ai := idx
			prof := ag
			isLast := ai == len(cfg.AgentProfiles)-1
			settingsRow(c, p, prof.Name+" · "+prof.Role, prof.SystemPrompt, isLast, func() {
				ui.Text(c, prof.ModelRef).Font(monoFont).FontSize(10.5).TextColor(p.Faint)
				if len(cfg.AgentProfiles) > 1 {
					if ghostBtn(c, p, "Remove").Clicked() {
						cfg.AgentProfiles = slices.Delete(cfg.AgentProfiles, ai, ai+1)
						a.Engine.SaveConfig()
					}
				}
			})
		}
	})

	settingsGroup(c, p, "Create Custom Sub-Agent Profile", "", func() {
		ui.Column(c).FillWidth().Padding(14, 16).Gap(8).Children(func() {
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					styledInput(c, p, &a.NewAgentName, "Profile Name (e.g. SQL Migration Auditor)…")
				})
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					styledInput(c, p, &a.NewAgentRole, "Role Focus…")
				})
			})
			styledInput(c, p, &a.NewAgentPrompt, "System instructions for this sub-agent…")
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				if primaryBtn(c, p, "+ Save Sub-Agent").Clicked() && strings.TrimSpace(a.NewAgentName) != "" {
					cfg.AgentProfiles = append(cfg.AgentProfiles, config.AgentProfile{
						ID:           fmt.Sprintf("ag-%d", time.Now().Unix()%10000),
						Name:         strings.TrimSpace(a.NewAgentName),
						Role:         firstStr(a.NewAgentRole, "Specialist"),
						ModelRef:     cfg.RouterMode,
						MaxSteps:     8,
						SystemPrompt: firstStr(a.NewAgentPrompt, "Inspect the codebase and return concise findings."),
					})
					a.NewAgentName, a.NewAgentRole, a.NewAgentPrompt = "", "", ""
					a.Engine.SaveConfig()
				}
			})
		})
	})
}

// 5. APPEARANCE & EYE-COMFORT TYPOGRAPHY
func (a *App) renderSettingsAppearance(c *ui.Context, p Palette) {
	cfg := a.Engine.Config
	settingsGroup(c, p, a.tr("Appearance & Eye-Comfort Typography", "外观与护眼排版字体"), a.tr("Low-glare warm paper & obsidian surfaces paired with native Apple optical fonts.", "低眩光暖白纸感与深岩配色，搭配原生光学字重与中英双语混排优化。"), func() {
		settingsRow(c, p, a.tr("Color Theme", "色彩主题"), a.tr("Warm Alabaster Paper (#FCFCFD) or Calibrated Obsidian Slate (#141519).", "护眼暖白纸感 (#FCFCFD) 或深邃岩灰暗色 (#141519)。"), false, func() {
			cur := "light"
			if a.Dark {
				cur = "dark"
			}
			segmentedControl(c, p, []segmentOption{
				{ID: "light", Label: a.tr("Light", "浅色")},
				{ID: "dark", Label: a.tr("Dark", "深色")},
			}, cur, func(v string) {
				a.Dark = (v == "dark")
				cfg.DarkTheme = a.Dark
				a.Engine.SaveConfig()
			})
		})
		settingsRow(c, p, a.tr("UI & Prose Font", "界面与正文阅读字体"), a.tr("Optical UI & Markdown prose font family with crisp PingFang SC CJK pairing.", "界面与长文回复字体组合，针对高分屏抗锯齿与长时间阅读调校。"), false, func() {
			uiCur := firstStr(cfg.UI.UIFont, "system")
			segmentedControl(c, p, []segmentOption{
				{ID: "system", Label: "SF Pro / 苹方"},
				{ID: "editorial", Label: "Editorial"},
				{ID: "developer", Label: "Inter"},
			}, uiCur, func(v string) {
				cfg.UI.UIFont = v
				a.Engine.SaveConfig()
			})
		})
		settingsRow(c, p, a.tr("Code & Terminal Font", "代码与终端等宽字体"), a.tr("Native monospace font used across Ghostty terminal, diffs, and code blocks.", "用于 Ghostty GPU 终端、Diff 审阅与代码块的原生等宽字体。"), false, func() {
			codeCur := firstStr(cfg.UI.CodeFont, "menlo")
			segmentedControl(c, p, []segmentOption{
				{ID: "menlo", Label: "Menlo"},
				{ID: "sf-mono", Label: "SF Mono"},
				{ID: "jetbrains", Label: "JetBrains"},
			}, codeCur, func(v string) {
				cfg.UI.CodeFont = v
				a.Engine.SaveConfig()
			})
		})
		settingsRow(c, p, a.tr("Chat & Editor Font Size", "正文字号大小"), a.tr("Base reading and composer font size in DIPs (1.68 line-height).", "对话正文与输入框基准字号（配合 1.68 舒适阅读行高）。"), false, func() {
			cur := "14.5"
			if cfg.UI.FontSize <= 13.5 {
				cur = "13"
			} else if cfg.UI.FontSize >= 15.5 {
				cur = "16"
			}
			segmentedControl(c, p, []segmentOption{
				{ID: "13", Label: a.tr("Compact (13)", "紧凑 (13)")},
				{ID: "14.5", Label: a.tr("Default (14.5)", "默认 (14.5)")},
				{ID: "16", Label: a.tr("Large (16)", "舒展 (16)")},
			}, cur, func(v string) {
				switch v {
				case "13":
					cfg.UI.FontSize = 13
				case "16":
					cfg.UI.FontSize = 16
				default:
					cfg.UI.FontSize = 14.5
				}
				a.Engine.SaveConfig()
			})
		})
		settingsRow(c, p, "Conversation Column Width", "Maximum reading column width inside Center Chat.", true, func() {
			segmentedControl(c, p, []segmentOption{
				{ID: "compact", Label: "640px"},
				{ID: "standard", Label: "760px"},
				{ID: "wide", Label: "920px"},
				{ID: "full", Label: "Full"},
			}, cfg.UI.ChatWidth, func(v string) {
				cfg.UI.ChatWidth = v
				a.Engine.SaveConfig()
			})
		})
	})

	settingsGroup(c, p, "Streaming & Timeline Behavior", "", func() {
		settingsRow(c, p, "Follow-Up While Generating", "Queue sends after current turn finishes; Live Steer injects at the very next tool step.", false, func() {
			segmentedControl(c, p, []segmentOption{
				{ID: "queue", Label: "Queue"},
				{ID: "steer", Label: "Live Steer"},
			}, cfg.FollowUpMode, func(v string) {
				cfg.FollowUpMode = v
				a.Engine.SaveConfig()
			})
		})
		settingsRow(c, p, "Tool Trace Default Display", "Choose whether grouped tool execution rows start folded or expanded.", true, func() {
			segmentedControl(c, p, []segmentOption{
				{ID: "auto", Label: "Folded Summary"},
				{ID: "expanded", Label: "Always Expanded"},
			}, cfg.UI.ToolExpand, func(v string) {
				cfg.UI.ToolExpand = v
				a.Engine.SaveConfig()
			})
		})
	})
}

// 6. PROJECTS, WORKTREES & REMOTE SSH
func (a *App) renderSettingsProjects(c *ui.Context, p Palette) {
	cfg := a.Engine.Config
	settingsGroup(c, p, "Workspaces & Git Worktrees", "", func() {
		settingsRow(c, p, "Auto-Isolate New Sessions in Git Worktree", "Automatically spawn a dedicated kodo/<slug> branch worktree when creating new sessions.", false, func() {
			if compactSwitch(c, p, &cfg.AutoWorktree) {
				a.Engine.SaveConfig()
			}
		})
		settingsRow(c, p, "Primary Default Workspace", cfg.Workspace, true, func() {
			if secondaryBtn(c, p, "Browse Folder…").Clicked() {
				a.PickDirectoryNative("Choose Default Workspace", cfg.Workspace, func(chosen string) {
					cfg.Workspace = chosen
					a.Engine.SaveConfig()
					a.PendingToast = "Default workspace set to " + chosen
				})
			}
			if secondaryBtn(c, p, "New Session…").Clicked() {
				a.SettingsOpen = false
				a.NewSessionSSH = false
				a.NewSessionDir = cfg.Workspace
				a.NewSessionOpen = true
			}
		})
	})

	settingsGroup(c, p, "Remote SSH Hosts (ControlMaster Multiplexed)", "Zero-daemon remote execution over persistent SSH sockets.", func() {
		ui.Column(c).FillWidth().Padding(14, 16).Gap(10).Children(func() {
			for idx, h := range cfg.SSHHosts {
				hi := idx
				hostCfg := h
				ui.Row(c).FillWidth().Padding(8, 10).Radius(8).Background(p.Canvas).Border(1, p.Border).
					Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Gap(1).Children(func() {
							ui.Text(c, firstStr(hostCfg.Label, hostCfg.Host)).FontSize(12.5).FontWeight(600).TextColor(p.Foreground)
							ui.Text(c, hostCfg.Host+":"+hostCfg.RemoteDir).Font(monoFont).FontSize(11).TextColor(p.MutedForeground)
						})
						ui.Row(c).Gap(6).Children(func() {
							if secondaryBtn(c, p, "Connect").Clicked() {
								nt := a.Engine.NewSSHThread(hostCfg.Label, hostCfg.Host, hostCfg.RemoteDir)
								a.NavigateToThread(nt.ID)
								a.SettingsOpen = false
							}
							if ghostBtn(c, p, "Remove").Clicked() {
								cfg.SSHHosts = slices.Delete(cfg.SSHHosts, hi, hi+1)
								a.Engine.SaveConfig()
							}
						})
					})
			}

			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					styledInput(c, p, &a.NewSSHHost, "user@hostname")
				})
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					styledInput(c, p, &a.NewSSHDir, "/srv/project")
				})
				if primaryBtn(c, p, "+ Save SSH Host").Clicked() && strings.TrimSpace(a.NewSSHHost) != "" {
					cfg.SSHHosts = append(cfg.SSHHosts, config.SSHHostConfig{
						ID:        fmt.Sprintf("ssh-%d", time.Now().Unix()%10000),
						Label:     strings.TrimSpace(a.NewSSHHost),
						Host:      strings.TrimSpace(a.NewSSHHost),
						RemoteDir: firstStr(a.NewSSHDir, "~"),
					})
					a.NewSSHHost = ""
					a.Engine.SaveConfig()
				}
			})
		})
	})
}

// 7. MCP SERVERS MANAGER & 1-CLICK PRESET REGISTRY
func (a *App) renderSettingsMCP(c *ui.Context, p Palette) {
	ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
		segmentedControl(c, p, []segmentOption{
			{ID: "installed", Label: "Configured Servers"},
			{ID: "presets", Label: "1-Click Presets"},
		}, a.MCPSubTab, func(v string) {
			a.MCPSubTab = v
		})
		if secondaryBtn(c, p, "Reconnect All").Clicked() {
			go a.Engine.ReconnectMCP(context.Background())
			c.Toast("Reconnecting MCP servers…")
		}
	})

	ws := a.Engine.Config.Workspace
	if cur := a.Engine.ActiveThread(); cur != nil && strings.TrimSpace(cur.Workspace) != "" {
		ws = cur.Workspace
	}
	wsMCP := mcp.LoadWorkspaceConfigs(ws)
	if len(wsMCP) > 0 {
		trusted := a.Engine.Config.IsWorkspaceTrusted(ws)
		borderCol := p.Question
		bgCol := p.Card
		if trusted {
			borderCol = p.Border
		}
		ui.Row(c).FillWidth().Padding(12, 16).Radius(10).Background(bgCol).Border(1, borderCol).
			Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					if trusted {
						ui.Text(c, a.tr("Workspace .mcp.json Trusted", "当前工作区 .mcp.json 已授信")).FontSize(12.5).FontWeight(600).TextColor(p.Foreground)
						ui.Textf(c, a.tr("%d project MCP server(s) allowed in %s", "%s 中已允许运行 %d 个项目级 MCP 服务"), len(wsMCP), ws).
							Font(monoFont).FontSize(11).TextColor(p.MutedForeground).Wrap()
					} else {
						ui.Text(c, a.tr("Untrusted Workspace .mcp.json Blocked", "已拦截未授信工作区的 .mcp.json 自动执行")).FontSize(12.5).FontWeight(600).TextColor(p.Question)
						ui.Textf(c, a.tr("Review server commands below before trusting %s.", "请先核对下方命令安全性，确认无误后再信任工作区 %s。"), ws).
							FontSize(11.5).TextColor(p.MutedForeground).Wrap()
					}
				})
				if trusted {
					if ghostBtn(c, p, a.tr("Revoke Trust", "撤销信任")).Clicked() {
						a.Engine.Config.UntrustWorkspace(ws)
						a.Engine.SaveConfig()
						go a.Engine.ReconnectMCP(context.Background())
						c.Toast(a.tr("Workspace .mcp.json trust revoked", "已撤销当前工作区 .mcp.json 信任"))
					}
				} else {
					if primaryBtn(c, p, a.tr("Trust Workspace & Connect", "信任工作区并连接")).Clicked() {
						a.Engine.Config.TrustWorkspace(ws)
						a.Engine.SaveConfig()
						go a.Engine.ReconnectMCP(context.Background())
						c.Toast(a.tr("Trusted workspace .mcp.json", "已信任并连接工作区 .mcp.json"))
					}
				}
			})
	}

	if a.MCPSubTab == "presets" {
		presets := mcp.BuiltinPresets()
		settingsGroup(c, p, "MCP Registry Presets", "One-click install popular Model Context Protocol servers into ~/.kodo/mcp.json.", func() {
			for idx, pr := range presets {
				preset := pr
				isLast := idx == len(presets)-1
				title := preset.Name
				if !strings.Contains(strings.ToLower(preset.Name), strings.ToLower(preset.Category)) {
					title += " · " + preset.Category
				}
				needsConfig := false
				for _, v := range preset.Config.Env {
					if strings.TrimSpace(v) == "" {
						needsConfig = true
					}
				}
				if preset.ID == "postgres" {
					needsConfig = true
				}
				settingsRow(c, p, title, preset.Description+" ("+preset.Config.Command+" "+strings.Join(preset.Config.Args, " ")+")", isLast, func() {
					btnLbl := "+ Install"
					if needsConfig {
						btnLbl = "+ Install & Configure"
					}
					if secondaryBtn(c, p, btnLbl).Clicked() {
						_ = mcp.SaveGlobalServer(preset.ID, preset.Config)
						go a.Engine.ReconnectMCP(context.Background())
						a.MCPSubTab = "installed"
						if needsConfig {
							a.EditingMCPName = preset.ID
							a.EditMCPCmd = preset.Config.Command
							a.EditMCPArgs = strings.Join(preset.Config.Args, " ")
							a.EditMCPEnv = mcp.FormatEnvPairs(preset.Config.Env)
						}
						c.Toast("Installed MCP server: " + preset.Name)
					}
				})
			}
		})
		return
	}

	statuses := a.Engine.MCP.Statuses()
	globalCfgs := mcp.LoadGlobalConfigs()
	settingsGroup(c, p, "Active & Configured MCP Servers", "Loaded from ~/.kodo/mcp.json and <workspace>/.mcp.json.", func() {
		if len(statuses) == 0 && len(globalCfgs) == 0 {
			ui.Text(c, "No MCP servers configured yet. Install from 1-Click Presets or add a custom stdio server below.").
				FontSize(12).TextColor(p.MutedForeground).Padding(16)
		}
		for idx, st := range statuses {
			srv := st
			isLast := idx == len(statuses)-1 && a.EditingMCPName != srv.Name
			desc := srv.Command + " " + strings.Join(srv.Args, " ")
			emptyEnv := false
			for _, ev := range srv.Env {
				if strings.TrimSpace(ev) == "" {
					emptyEnv = true
				}
			}
			if len(srv.Env) > 0 {
				if emptyEnv {
					desc += " · ENV required (click Configure)"
				} else {
					desc += fmt.Sprintf(" · %d env var(s)", len(srv.Env))
				}
			}
			if srv.Error != "" {
				desc += " · Error: " + srv.Error
			} else if srv.Connected {
				desc += fmt.Sprintf(" · Connected (%d tools)", srv.ToolCount)
			}
			settingsRow(c, p, srv.Name, desc, isLast, func() {
				dotCol := p.Faint
				if srv.Connected {
					dotCol = p.Success
				} else if srv.Error != "" || emptyEnv {
					dotCol = p.Destructive
				}
				ui.Box(c).Size(7, 7).Radius(4).Background(dotCol)
				if srv.Global {
					if secondaryBtn(c, p, a.tr("Configure", "配置")).Clicked() {
						if a.EditingMCPName == srv.Name {
							a.EditingMCPName = ""
						} else {
							a.EditingMCPName = srv.Name
							a.EditMCPCmd = srv.Command
							a.EditMCPArgs = strings.Join(srv.Args, " ")
							a.EditMCPEnv = mcp.FormatEnvPairs(srv.Env)
						}
					}
					enabled := !srv.Disabled
					if compactSwitch(c, p, &enabled) {
						_ = mcp.SetGlobalServerDisabled(srv.Name, !enabled)
						go a.Engine.ReconnectMCP(context.Background())
					}
					if ghostBtn(c, p, "Delete").Clicked() {
						if a.EditingMCPName == srv.Name {
							a.EditingMCPName = ""
						}
						_ = mcp.DeleteGlobalServer(srv.Name)
						go a.Engine.ReconnectMCP(context.Background())
					}
				}
			})
			if srv.Global && a.EditingMCPName == srv.Name {
				bw := float32(1)
				if idx == len(statuses)-1 {
					bw = 0
				}
				ui.Column(c).FillWidth().Padding(12, 18, 14, 18).Background(p.Canvas).
					BorderWidth(0, 0, bw, 0).BorderColor(p.Border).Gap(8).Children(func() {
						ui.Row(c).FillWidth().Gap(8).Children(func() {
							ui.Box(c).Width(140).Children(func() {
								styledInput(c, p, &a.EditMCPCmd, "Command (npx / uvx)")
							})
							ui.Box(c).Grow(1).MinWidth(0).Children(func() {
								styledInput(c, p, &a.EditMCPArgs, "Arguments (space-separated)…")
							})
						})
						styledInput(c, p, &a.EditMCPEnv, "Environment variables: KEY=VALUE, GITHUB_PERSONAL_ACCESS_TOKEN=<token>")
						ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
							if ghostBtn(c, p, "Cancel").Clicked() {
								a.EditingMCPName = ""
							}
							if primaryBtn(c, p, "Save & Reconnect").Clicked() && strings.TrimSpace(a.EditMCPCmd) != "" {
								_ = mcp.SaveGlobalServer(srv.Name, mcp.ServerConfig{
									Command:  strings.TrimSpace(a.EditMCPCmd),
									Args:     strings.Fields(a.EditMCPArgs),
									Env:      mcp.ParseEnvPairs(a.EditMCPEnv),
									Disabled: srv.Disabled,
								})
								a.EditingMCPName = ""
								go a.Engine.ReconnectMCP(context.Background())
								c.Toast("Updated MCP server: " + srv.Name)
							}
						})
					})
			}
		}
	})

	settingsGroup(c, p, "Add Custom Stdio MCP Server", "Supports stdio commands, arguments, and KEY=VALUE environment credentials.", func() {
		ui.Column(c).FillWidth().Padding(14, 18).Gap(8).Children(func() {
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Box(c).Width(170).Children(func() {
					styledInput(c, p, &a.NewMCPName, "Server ID (e.g. github)")
				})
				ui.Box(c).Width(168).Children(func() {
					styledInput(c, p, &a.NewMCPCmd, "Command (npx / uvx)")
				})
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					styledInput(c, p, &a.NewMCPArgs, "Arguments (space-separated)…")
				})
			})
			styledInput(c, p, &a.NewMCPEnv, "Environment variables (optional): KEY=VALUE, GITHUB_PERSONAL_ACCESS_TOKEN=<token>")
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				if primaryBtn(c, p, "+ Save MCP Server").Clicked() && strings.TrimSpace(a.NewMCPName) != "" && strings.TrimSpace(a.NewMCPCmd) != "" {
					_ = mcp.SaveGlobalServer(a.NewMCPName, mcp.ServerConfig{
						Command: strings.TrimSpace(a.NewMCPCmd),
						Args:    strings.Fields(a.NewMCPArgs),
						Env:     mcp.ParseEnvPairs(a.NewMCPEnv),
					})
					a.NewMCPName, a.NewMCPCmd, a.NewMCPArgs, a.NewMCPEnv = "", "", "", ""
					go a.Engine.ReconnectMCP(context.Background())
					c.Toast("Saved MCP server")
				}
			})
		})
	})
}

// 8. SKILLS & SLASH PROMPT TEMPLATES (Top Segmented Switcher so Prompt Templates are 1-click accessible above the fold!)
func (a *App) renderSettingsSkills(c *ui.Context, p Palette) {
	cfg := a.Engine.Config
	allSkills := skills.DiscoverAll(cfg.Workspace, skills.SourceOptions{
		ProjectDir:     cfg.SkillSources.ProjectDir,
		AgentsDir:      cfg.SkillSources.AgentsDir,
		ClaudeDir:      cfg.SkillSources.ClaudeDir,
		CodexDir:       cfg.SkillSources.CodexDir,
		DisabledSkills: cfg.SkillSources.DisabledSkills,
	})

	if a.SkillsSubTab == "" {
		a.SkillsSubTab = "skills"
	}
	ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
		segmentedControl(c, p, []segmentOption{
			{ID: "skills", Label: fmt.Sprintf("Skills (%d)", len(allSkills))},
			{ID: "prompts", Label: fmt.Sprintf("Prompt Templates (%d)", len(cfg.Prompts))},
		}, a.SkillsSubTab, func(v string) {
			a.SkillsSubTab = v
		})
		if secondaryBtn(c, p, "↻ Reload").Clicked() {
			a.Engine.ReloadSkills()
			c.Toast("Reloaded workspace & global skills")
		}
	})

	if a.SkillsSubTab == "prompts" {
		settingsGroup(c, p, "Reusable Slash Prompt Templates (/prompts:name)", "Type /prompts:<name> in the Composer to trigger reusable engineering workflows.", func() {
			for idx, pr := range cfg.Prompts {
				pi := idx
				tmpl := pr
				settingsRow(c, p, "/prompts:"+tmpl.Name, tmpl.Content, pi == len(cfg.Prompts)-1, func() {
					if ghostBtn(c, p, "Delete").Clicked() {
						cfg.Prompts = slices.Delete(cfg.Prompts, pi, pi+1)
						a.Engine.SaveConfig()
					}
				})
			}
		})
		settingsGroup(c, p, "Create Slash Prompt Template", "", func() {
			ui.Column(c).FillWidth().Padding(14, 16).Gap(8).Children(func() {
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					ui.Box(c).Width(180).Children(func() {
						styledInput(c, p, &a.NewPromptName, "slug (e.g. sec-audit)")
					})
					ui.Box(c).Grow(1).MinWidth(0).Children(func() {
						styledInput(c, p, &a.NewPromptBody, "Prompt template instructions…")
					})
					if primaryBtn(c, p, "+ Add").Clicked() && strings.TrimSpace(a.NewPromptName) != "" && strings.TrimSpace(a.NewPromptBody) != "" {
						slug := strings.TrimPrefix(strings.TrimSpace(a.NewPromptName), "/")
						cfg.Prompts = append(cfg.Prompts, config.PromptTemplate{
							ID: slug, Name: slug, Description: truncateSingle(a.NewPromptBody, 64), Content: strings.TrimSpace(a.NewPromptBody),
						})
						a.NewPromptName, a.NewPromptBody = "", ""
						a.Engine.SaveConfig()
					}
				})
			})
		})
		return
	}

	settingsGroup(c, p, "Skill Discovery Directories", "Kodo loads lightweight SKILL.md frontmatter on startup and reads full guides on demand via read_skill.", func() {
		settingsRow(c, p, "Workspace Skills (.agents/skills & skills/)", "Project-local skill instructions.", false, func() {
			if compactSwitch(c, p, &cfg.SkillSources.ProjectDir) {
				a.Engine.SaveConfig()
			}
		})
		settingsRow(c, p, "Global Agent Skills (~/.agents/skills)", "Shared cross-agent skill library.", false, func() {
			if compactSwitch(c, p, &cfg.SkillSources.AgentsDir) {
				a.Engine.SaveConfig()
			}
		})
		settingsRow(c, p, "Claude Code & Codex Skills (~/.claude/skills, ~/.codex/skills)", "Compatible external skill folders.", true, func() {
			both := cfg.SkillSources.ClaudeDir
			if compactSwitch(c, p, &both) {
				cfg.SkillSources.ClaudeDir = both
				cfg.SkillSources.CodexDir = both
				a.Engine.SaveConfig()
			}
		})
	})

	// Unified 1px hairline-divided Discovered Skills list + calm 30x17 switches!
	sq := strings.ToLower(strings.TrimSpace(a.SkillSearchQuery))
	var filteredSkills []skills.Skill
	for _, sk := range allSkills {
		if sq == "" || strings.Contains(strings.ToLower(sk.Name), sq) || strings.Contains(strings.ToLower(sk.Description), sq) {
			filteredSkills = append(filteredSkills, sk)
		}
	}
	settingsGroup(c, p, fmt.Sprintf("Discovered Skills (%d)", len(allSkills)), "Click any skill row to inspect its full SKILL.md specification.", func() {
		ui.Row(c).FillWidth().Height(38).Padding(0, 16).
			BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
			AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, IconSearch).Size(13, 13).TextColor(p.Faint)
				ui.TextInputBase(c, &a.SkillSearchQuery).Grow(1).MinWidth(0).FontSize(12.5).TextColor(p.Foreground).
					Placeholder("Filter skills by name or description…").PlaceholderColor(p.Faint)
			})

		for idx, sk := range filteredSkills {
			skillItem := sk
			isExp := a.ExpandedSkillPath == skillItem.Path
			bw := float32(1)
			if idx == len(filteredSkills)-1 {
				bw = 0
			}
			ui.Column(c).FillWidth().Padding(10, 16).
				BorderWidth(0, 0, bw, 0).BorderColor(p.Border).Gap(8).Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(12).Children(func() {
						hdr := ui.Column(c).Grow(1).MinWidth(0).Gap(3).Cursor(ui.CursorPointer)
						hdr.Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
								ui.Text(c, skillItem.Name).Font(monoFont).FontSize(12).FontWeight(600).TextColor(p.Foreground)
								ui.Box(c).Padding(1, 6).Radius(4).Background(p.Muted).Children(func() {
									ui.Text(c, skillItem.Source).Font(monoFont).FontSize(9.5).TextColor(p.MutedForeground).SingleLine()
								})
							})
							if skillItem.Description != "" {
								ui.Text(c, skillItem.Description).FontSize(11.5).TextColor(p.MutedForeground).Wrap()
							}
						})
						if hdr.Clicked() {
							if isExp {
								a.ExpandedSkillPath = ""
							} else {
								a.ExpandedSkillPath = skillItem.Path
							}
						}
						en := skillItem.Enabled
						if compactSwitch(c, p, &en) {
							if !en {
								cfg.SkillSources.DisabledSkills = append(cfg.SkillSources.DisabledSkills, skillItem.Name)
							} else {
								if sIdx := slices.Index(cfg.SkillSources.DisabledSkills, skillItem.Name); sIdx >= 0 {
									cfg.SkillSources.DisabledSkills = slices.Delete(cfg.SkillSources.DisabledSkills, sIdx, sIdx+1)
								}
							}
							a.Engine.SaveConfig()
						}
					})
					if isExp {
						body := skills.ReadBody(skillItem.Path)
						if len(body) > 1800 {
							body = body[:1800] + "\n… [truncated]"
						}
						ui.Box(c).FillWidth().Padding(10, 12).Radius(8).Background(p.Canvas).Children(func() {
							ui.Text(c, body).Font(monoFont).FontSize(10.5).TextColor(p.ForegroundSoft).Wrap().Selectable()
						})
					}
				})
		}
	})
}

// 9. LOCAL CROSS-SESSION MEMORY
func (a *App) renderSettingsMemory(c *ui.Context, p Palette) {
	cfg := a.Engine.Config
	settingsGroup(c, p, "Memory Injection Policy", "Mirrored as human-readable Markdown at ~/.kodo/MEMORY.md.", func() {
		settingsRow(c, p, "Auto-Inject Relevant Memories on Turn 1", "Appends matching workspace & global memories to Turn 1 without mutating the frozen system prompt.", true, func() {
			if compactSwitch(c, p, &cfg.MemoryAutoRetrieve) {
				a.Engine.SaveConfig()
			}
		})
	})

	entries := a.Engine.Memory.Search(a.MemorySearchQuery)
	settingsGroup(c, p, fmt.Sprintf("Stored Memories (%d)", len(entries)), "", func() {
		ui.Column(c).FillWidth().Padding(14, 16).Gap(8).Children(func() {
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Box(c).Width(130).Children(func() {
					styledInput(c, p, &a.NewMemoryScope, "Scope (global)")
				})
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					styledInput(c, p, &a.NewMemoryText, "Add durable coding rule or architecture fact…")
				})
				if primaryBtn(c, p, "Save").Clicked() && strings.TrimSpace(a.NewMemoryText) != "" {
					a.Engine.Memory.Add(firstStr(a.NewMemoryScope, "global"), a.NewMemoryText)
					a.NewMemoryText = ""
				}
			})
			searchInput(c, p, &a.MemorySearchQuery, "Search memories…")
			for _, e := range entries {
				mem := e
				ui.Row(c).FillWidth().Padding(8, 10).Radius(8).Background(p.Canvas).Border(1, p.Border).
					Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, mem.Scope).Font(monoFont).FontSize(10).TextColor(p.Ember)
							ui.Text(c, mem.Content).FontSize(12).TextColor(p.Foreground)
						})
						if ghostBtn(c, p, "Delete").Clicked() {
							a.Engine.Memory.Delete(mem.ID)
						}
					})
			}
		})
	})
}

// 10. TOKEN SAVINGS DASHBOARD, EXPORT & KEYBINDINGS
func (a *App) renderSettingsUsage(c *ui.Context, p Palette) {
	var totalIn, totalCached, totalOut, totalDedup int
	a.Engine.Snapshot(func() {
		for _, th := range a.Engine.Threads {
			totalIn += th.TotalPromptTok
			totalCached += th.TotalCachedTok
			totalOut += th.TotalOutputTok
			totalDedup += th.TotalDedupSaved
		}
	})
	hitPct := 0
	if totalIn > 0 {
		hitPct = totalCached * 100 / totalIn
	}

	settingsGroup(c, p, "KV Prefix Cache & ReadCache Efficiency", "Cumulative token efficiency across all local sessions.", func() {
		settingsRow(c, p, "Total Input / KV Prefix Cached Tokens", fmt.Sprintf("%d%% overall KV cache hit rate", hitPct), false, func() {
			ui.Textf(c, "%s / %s tok", formatIntCommas(totalIn), formatIntCommas(totalCached)).Font(monoFont).FontFeatures("tnum").FontSize(12).FontWeight(600).TextColor(p.Success)
		})
		settingsRow(c, p, "ReadCache Deduplicated Tokens Saved", "Unchanged file reads short-circuited locally before hitting the LLM.", false, func() {
			ui.Textf(c, "%s tok", formatIntCommas(totalDedup)).Font(monoFont).FontFeatures("tnum").FontSize(12).FontWeight(600).TextColor(p.Ember)
		})
		settingsRow(c, p, "Export Active Session Transcript", "Save as a local file or copy full Markdown / JSON to clipboard.", true, func() {
			buildSessionMarkdown := func() (string, string) {
				t := a.Engine.ActiveThread()
				if t == nil {
					return "session.md", ""
				}
				var b strings.Builder
				fmt.Fprintf(&b, "# %s\n\n", t.Title)
				for i, tr := range t.Turns {
					fmt.Fprintf(&b, "## Turn %d\n**User:** %s\n\n**Kodo (%s):**\n%s\n\n", i+1, tr.UserPrompt, tr.Model, tr.AssistantText)
				}
				return "kodo-session.md", b.String()
			}
			if secondaryBtn(c, p, "Save .md…").Clicked() {
				name, md := buildSessionMarkdown()
				if md != "" {
					a.SaveTextFileNative("Save Session Markdown", name, md)
				}
			}
			if secondaryBtn(c, p, "Save .json…").Clicked() {
				if t := a.Engine.ActiveThread(); t != nil {
					if raw, err := json.MarshalIndent(t, "", "  "); err == nil {
						a.SaveTextFileNative("Save Session JSON", "kodo-session.json", string(raw))
					}
				}
			}
			if secondaryBtn(c, p, "Copy Markdown").Clicked() {
				_, md := buildSessionMarkdown()
				if md != "" {
					c.WriteClipboard(md)
					c.Toast("Copied session Markdown")
				}
			}
			if secondaryBtn(c, p, "Copy JSON").Clicked() {
				if t := a.Engine.ActiveThread(); t != nil {
					if raw, err := json.MarshalIndent(t, "", "  "); err == nil {
						c.WriteClipboard(string(raw))
						c.Toast("Copied session JSON")
					}
				}
			}
		})
	})

	shortcuts := []struct{ keys, desc string }{
		{kbdMod("K"), "Open 5-in-1 Command Palette (Actions, Models, Sessions, Files, Settings)"},
		{kbdMod(","), "Open / Close 10-Section Settings Center"},
		{kbdMod("N"), "Create New Session / Isolated Worktree / Remote SSH"},
		{"Esc / " + kbdMod("."), "Stop Active Streaming Generation"},
		{kbdMod("B"), "Toggle Left Project Sidebar"},
		{kbdModAlt("B"), "Toggle Right Side-by-Side Workbench Dock"},
		{kbdModAlt("F"), "Maximize / Restore Workbench Dock"},
		{kbdMod("J"), "Toggle Persistent PTY Terminal Dock"},
		{kbdMod("D"), "Toggle Side-by-Side Changes Diff Dock"},
		{kbdMod("F"), "Find in Active Conversation"},
		{kbdMod("S"), "Stash / Restore Current Composer Draft"},
		{kbdMod("[") + " / " + kbdMod("]"), "Navigate Back / Forward Across Session History"},
		{"1 / 2 / 3", "Quick-Resolve Active Approval or Clarifying Question Card"},
	}
	settingsGroup(c, p, "Keyboard Shortcuts", "", func() {
		for idx, sc := range shortcuts {
			bw := float32(1)
			if idx == len(shortcuts)-1 {
				bw = 0
			}
			ui.Row(c).FillWidth().Padding(8, 16).BorderWidth(0, 0, bw, 0).BorderColor(p.Border).
				Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Text(c, sc.desc).FontSize(12.5).FontWeight(500).TextColor(p.Foreground)
					kbdBadge(c, p, sc.keys)
				})
		}
	})
}
