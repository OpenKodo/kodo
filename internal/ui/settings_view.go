package kodoui

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/OpenKodo/kodo/internal/config"
	"github.com/OpenKodo/kodo/internal/gateway"
	"github.com/OpenKodo/kodo/internal/mcp"
	"github.com/OpenKodo/kodo/internal/skills"
	"github.com/egoist/mygo/ui"
)

type settingsNavItem struct {
	ID       string
	Label    string
	LabelZH  string
	LabelTR  string
	Keywords string
	Icon     *ui.SVG
}

var settingsSections = []settingsNavItem{
	{"general", "General", "通用设置", "Genel", "language shortcut autonomy allowlist 语言 快捷键 dil kısayol özerklik izin listesi", IconSliders},
	{"providers", "Providers & Models", "模型与供应商", "Sağlayıcılar ve Modeller", "api key custom openai anthropic deepseek gemini ollama 供应商 模型 sağlayıcı model anahtar", IconKey},
	{"router", "Context & KV Cache", "上下文与缓存", "Bağlam ve KV Önbelleği", "kv cache dedup reasoning compaction escalation 缓存 推理 önbellek akıl yürütme sıkıştırma", IconBolt},
	{"agents", "Sub-Agents", "并行子代理", "Alt Ajanlar", "profiles architect debugger reviewer explorer 子代理 profil mimar hata ayıklayıcı inceleyici", IconUser},
	{"appearance", "Appearance & Chat", "外观与对话", "Görünüm ve Sohbet", "theme dark light font width queue steer sidebar 主题 字体 tema koyu açık yazı tipi genişlik kuyruk kenar çubuğu", IconSun},
	{"projects", "Projects & SSH", "项目与远程 SSH", "Projeler ve SSH", "workspace worktree remote ssh directory 工作区 çalışma alanı çalışma ağacı uzak dizin", IconFolder},
	{"mcp", "MCP Servers", "MCP 服务", "MCP Sunucuları", "tools protocol stdio presets context7 playwright araç protokol sunucu ön ayar", IconServer},
	{"skills", "Skills & Prompts", "技能与提示词", "Beceriler ve İstemler", "skill.md claude codex agents slash templates 技能 模板 beceri istem şablon eğik çizgi", IconBook},
	{"memory", "Local Memory", "本地长期记忆", "Yerel Bellek", "memory.md preferences facts auto retrieve 记忆 bellek tercih gerçek otomatik", IconBrain},
	{"usage", "Tokens & Shortcuts", "统计与快捷键", "Tokenlar ve Kısayollar", "tokens cache export keybindings 统计 导出 token önbellek dışa aktar kısayol", IconLayers},
}

func (a *App) settingsNavLabel(item settingsNavItem) string {
	if a.isTR() && item.LabelTR != "" {
		return item.LabelTR
	}
	return a.tr(item.Label, item.LabelZH)
}

func (a *App) renderSettingsCenter(c *ui.Context, p Palette) {
	if c.Shortcut(0, ui.KeyEscape) {
		a.SettingsOpen = false
		return
	}

	ui.Row(c).Fill().MinWidth(0).MinHeight(0).Background(p.Background).Children(func() {
		// 1. Left 228px Settings Navigation Sidebar (macOS 40px traffic-light safe bar + left-aligned Back button!)
		ui.Column(c).Width(228).FillHeight().Background(p.Sidebar).
			BorderWidth(0, 1, 0, 0).BorderColor(p.Border).Children(func() {
				if runtime.GOOS == "darwin" {
					ui.Box(c).FillWidth().Height(38).DragWindow()
				} else {
					ui.Box(c).FillWidth().Height(10).DragWindow()
				}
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
						ui.Text(c, a.tl("Kodo v0.5.0 · Pure Go GPU", "Kodo v0.5.0 · Saf Go GPU")).Font(monoFont).FontSize(10).TextColor(p.Faint)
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
			ui.Row(c).FillWidth().Height(44).Padding(0, 28+titleBarControlsRightInset(), 0, 28).Background(p.Background).
				BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
				Justify(ui.SpaceBetween).AlignItems(ui.Center).DragWindow().Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
						ui.Text(c, a.tr("Settings", "设置")).FontSize(12.5).TextColor(p.Faint)
						ui.Text(c, "/").FontSize(12).TextColor(p.BorderStrong)
						ui.Text(c, activeTitle).FontSize(13.5).FontWeight(600).TextColor(p.Foreground)
					})
					if iconBtn(c, p, IconX, 14, false, a.tl("Close settings (Esc)", "Ayarları kapat (Esc)")).Clicked() {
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
	a.settingsGroup(c, p, a.tr("Interaction & Safety", "交互与执行安全"), "", func() {
		settingsRow(c, p, a.tr("Interface Language", "界面语言"), a.tr("Switches menus, workspace controls, and assistant hints live.", "实时切换导航菜单、输入框与工作台界面语言。"), false, func() {
			segmentedControl(c, p, []segmentOption{
				{ID: "en", Label: "English"},
				{ID: "zh", Label: "简体中文"},
				{ID: "tr", Label: "Türkçe"},
			}, cfg.UI.Language, func(v string) {
				cfg.UI.Language = v
				a.Engine.SaveConfig()
			})
		})
		settingsRow(c, p, a.tr("Send Message Shortcut", "发送消息快捷键"), a.tr("Press Shift + Enter for a newline when Enter sends.", "使用 Enter 发送时，按 Shift + Enter 换行。"), false, func() {
			segmentedControl(c, p, []segmentOption{
				{ID: "enter", Label: "Enter"},
				{ID: "cmd_enter", Label: "⌘ + Enter"},
			}, cfg.SendShortcut, func(v string) {
				cfg.SendShortcut = v
				a.Engine.SaveConfig()
			})
		})
		settingsRow(c, p, a.tr("Default Autonomy", "默认执行权限模式"), a.tr("Smart Auto runs read-only & allowlisted tools automatically.", "Smart Auto 自动执行只读与白名单命令，修改或非常规命令前询问。"), true, func() {
			segmentedControl(c, p, []segmentOption{
				{ID: "ask", Label: a.tr("Ask", "询问")},
				{ID: "auto", Label: a.tl("Smart Auto", "Akıllı Otomatik")},
				{ID: "turbo", Label: a.tl("Turbo", "Turbo")},
			}, cfg.AutonomyMode, func(v string) {
				a.Engine.SetAutonomyMode(v)
			})
		})
	})

	a.settingsGroup(c, p, a.tr("Safe Command Allowlist", "安全命令白名单"), a.tr("Auto-approved command prefixes when running in Smart Auto mode.", "在 Smart Auto 模式下匹配以下前缀的终端命令将自动放行，无需手动审批。"), func() {
		divCol := p.Border
		if !p.Dark {
			divCol = ui.RGBA(15, 15, 22, 0.055)
		}
		ui.Column(c).FillWidth().Children(func() {
			ui.Row(c).FillWidth().Padding(16, 18).
				BorderWidth(0, 0, 1, 0).BorderColor(divCol).
				Gap(7).Wrap().Children(func() {
					if len(cfg.SafeCommandAllowlist) == 0 {
						ui.Text(c, a.tl("No command prefixes allowlisted yet.", "Henüz izin listesine eklenmiş komut öneki yok.")).FontSize(12).TextColor(p.Faint)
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
					cfg.AllowCommandPrefix("", a.NewAllowCmdDraft)
					a.NewAllowCmdDraft = ""
					a.Engine.SaveConfig()
				}
			})
		})
	})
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
			ui.Text(c, a.tl("Add Custom OpenAI / Anthropic Provider", "Özel OpenAI / Anthropic Sağlayıcısı Ekle")).FontSize(13).FontWeight(600).TextColor(p.Foreground)
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					styledInput(c, p, &a.NewProvName, a.tl("Provider Name (e.g. Local vLLM, Custom Gateway)…", "Sağlayıcı Adı (örn. Yerel vLLM, Özel Ağ Geçidi)…"))
				})
				segmentedControl(c, p, []segmentOption{
					{ID: "openai-chat", Label: a.tl("OpenAI Compatible", "OpenAI Uyumlu")},
					{ID: "anthropic-messages", Label: a.tl("Anthropic Messages", "Anthropic Mesajları")},
				}, a.NewProvFormat, func(f string) {
					a.NewProvFormat = f
				})
			})
			styledInput(c, p, &a.NewProvURL, a.tl("Base URL (e.g. https://api.example.com/v1 or http://localhost:8000/v1)", "Temel URL (örn. https://api.example.com/v1 veya http://localhost:8000/v1)"))
			styledInput(c, p, &a.NewProvKey, a.tl("API Key (optional for local servers)", "API Anahtarı (yerel sunucular için isteğe bağlı)"))
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if ghostBtn(c, p, a.tl("Cancel", "İptal")).Clicked() {
					a.NewCustomProvOpen = false
				}
				if primaryBtn(c, p, a.tl("Save & Sync /models", "Kaydet ve /models Senkronize Et")).Clicked() && strings.TrimSpace(a.NewProvName) != "" && strings.TrimSpace(a.NewProvURL) != "" {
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
					a.ProviderTestStatus = a.tl("Syncing /models…", "/models senkronize ediliyor…")
					a.Engine.SyncProviderModels(id, func(n int, err error) {
						if err != nil {
							a.ProviderTestStatus = a.tl("Sync failed: ", "Senkronizasyon başarısız: ") + err.Error()
						} else {
							a.ProviderTestStatus = fmt.Sprintf(a.tl("Synced %d models from /models", "/models üzerinden %d model senkronize edildi"), n)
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
								ui.Text(c, a.tl("CUSTOM", "ÖZEL")).Font(monoFont).FontSize(8.5).TextColor(p.MutedForeground).SingleLine()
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
										ui.Text(c, a.tl("CUSTOM", "ÖZEL")).Font(monoFont).FontSize(9).TextColor(p.MutedForeground)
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
							if ghostBtn(c, p, a.tl("Delete", "Sil")).Clicked() {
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
						ui.Text(c, a.tl("Wire Protocol", "İletişim Protokolü")).FontSize(11.5).FontWeight(500).TextColor(p.MutedForeground)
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
									emailTxt := firstStr(auth.Email, a.tl("OpenKodo Account", "OpenKodo Hesabı"))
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
						ui.Text(c, a.tl("API Base URL", "API Temel Adresi")).FontSize(11.5).FontWeight(500).TextColor(p.MutedForeground)
						if styledInput(c, p, &prov.BaseURL, "https://api.example.com/v1").Changed() {
							if prov.ID == "openkodo" {
								cfg.BaseURL = prov.BaseURL
							}
							a.Engine.SaveConfig()
						}
					})

					// API Key with Show/Hide Eye Toggle & Test Connection
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						ui.Text(c, a.tl("API Key", "API Anahtarı")).FontSize(11.5).FontWeight(500).TextColor(p.MutedForeground)
						ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Grow(1).MinWidth(0).Children(func() {
								in := styledInput(c, p, &prov.APIKey, a.tl("Enter API key…", "API anahtarı girin…"))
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
							if iconBtn(c, p, eyeIc, 13.5, a.ShowProviderAPIKey, a.tl("Show / hide API key", "API anahtarını göster / gizle")).Clicked() {
								a.ShowProviderAPIKey = !a.ShowProviderAPIKey
							}
							if secondaryBtn(c, p, a.tl("Test Connection", "Bağlantıyı Test Et")).Clicked() {
								a.ProviderTestStatus = a.tl("Testing endpoint…", "Uç nokta test ediliyor…")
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
											a.ProviderTestStatus = fmt.Sprintf(a.tl("Failed (%dms): %s", "Başarısız (%dms): %s"), lat, err.Error())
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
					if strings.Contains(lowerSt, "fail") || strings.Contains(lowerSt, "error") || strings.Contains(lowerSt, "refused") || strings.Contains(lowerSt, "başarısız") || strings.Contains(lowerSt, "hata") {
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
							a.ProviderTestStatus = a.tl("Syncing live /models…", "Canlı /models senkronize ediliyor…")
							a.Engine.SyncProviderModels(pid, func(count int, err error) {
								a.DispatchUI(func() {
									if err != nil {
										a.ProviderTestStatus = a.tl("Sync failed: ", "Senkronizasyon başarısız: ") + err.Error()
									} else {
										a.ProviderTestStatus = fmt.Sprintf(a.tl("Synced %d models from endpoint", "Uç noktadan %d model senkronize edildi"), count)
									}
								})
							})
						}
					})

				if len(prov.Models) == 0 {
					ui.Text(c, a.tl("No models loaded yet. Configure API Key above and click '↻ Sync /models' to fetch available models.", "Henüz model yüklenmedi. Yukarıdan API Anahtarını yapılandırın ve kullanılabilir modelleri almak için '↻ /models Senkronize Et' öğesine tıklayın.")).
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
									metaParts = append(metaParts, fmt.Sprintf(a.tl("%s context", "%s bağlam"), formatContextCount(m.ContextWindow)))
								}
								if m.MaxOutputTokens > 0 {
									metaParts = append(metaParts, fmt.Sprintf(a.tl("%s max output", "%s maksimum çıktı"), formatContextCount(m.MaxOutputTokens)))
								}
								if len(m.ReasoningEfforts) > 0 {
									metaParts = append(metaParts, a.tl("thinking: ", "düşünme: ")+strings.Join(m.ReasoningEfforts, "/"))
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
										ui.Text(c, a.tl("IMAGE", "GÖRSEL")).Font(monoFont).FontSize(9).TextColor(p.MutedForeground)
									})
								} else if mKind == "video" {
									ui.Row(c).Padding(1.5, 6).Radius(4).Background(p.Canvas).Border(1, p.Border).AlignItems(ui.Center).Gap(4).Children(func() {
										ui.Icon(c, IconVideo).Size(10.5, 10.5).TextColor(p.Ember)
										ui.Text(c, a.tl("VIDEO", "VİDEO")).Font(monoFont).FontSize(9).TextColor(p.MutedForeground)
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
	a.settingsGroup(c, p, a.tl("KV Prefix Cache & Architect / Executor Pairing", "KV Önek Önbelleği ve Mimar / Yürütücü Eşleştirmesi"), a.tl("Maximize sticky KV prefix hit rate while optionally pairing a frontier planner with a fast coding executor.", "Sabit KV önek isabet oranını en üst düzeye çıkarın; isteğe bağlı olarak öncü bir planlayıcıyı hızlı bir kodlama yürütücüsüyle eşleştirin."), func() {
		settingsRow(c, p, a.tl("Architect / Executor Dual-Model Pairing", "Mimar / Yürütücü Çift Modelli Eşleştirme"), a.tl("Use a frontier reasoning model on initial architecture/debug planning turns, then execute edits & tests on your active coding model.", "İlk mimari/hata ayıklama planlama turlarında öncü bir akıl yürütme modeli kullanın, ardından düzenlemeleri ve testleri etkin kodlama modelinizde yürütün."), false, func() {
			if compactSwitch(c, p, &cfg.ArchitectMode) {
				a.Engine.SaveConfig()
			}
		})
		settingsRow(c, p, a.tl("Architect Planning Model", "Mimar Planlama Modeli"), a.tl("Model used for Turn 1 architecture planning when Dual-Model Pairing is enabled.", "Çift Modelli Eşleştirme etkinleştirildiğinde 1. Tur mimari planlaması için kullanılan model."), false, func() {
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
		settingsRow(c, p, a.tl("ReadCache File Deduplication", "ReadCache Dosya Tekilleştirme"), a.tl("Avoids re-sending unchanged file line ranges within the same session (saves 25–40% input tokens).", "Aynı oturum içinde değişmeyen dosya satır aralıklarının yeniden gönderilmesini önler (girdi tokenlarının %25–40'ını tasarruf eder)."), false, func() {
			if compactSwitch(c, p, &cfg.ReadCacheDedup) {
				a.Engine.SaveConfig()
			}
		})
		settingsRow(c, p, a.tl("Default Reasoning Effort", "Varsayılan Akıl Yürütme Düzeyi"), a.tl("Controls extended thinking budget on reasoning-capable models.", "Akıl yürütme destekli modellerde genişletilmiş düşünme bütçesini kontrol eder."), false, func() {
			segmentedControl(c, p, []segmentOption{
				{ID: "none", Label: a.tl("Off", "Kapalı")},
				{ID: "low", Label: a.tl("Low", "Düşük")},
				{ID: "medium", Label: a.tl("Med", "Orta")},
				{ID: "high", Label: a.tl("High", "Yüksek")},
				{ID: "max", Label: a.tl("Max", "Maks")},
			}, cfg.ReasoningEffort, func(v string) {
				cfg.ReasoningEffort = v
				a.Engine.SaveConfig()
			})
		})
		settingsRow(c, p, a.tl("Prefix-Preserving Auto-Compaction", "Önek Koruyan Otomatik Sıkıştırma"), a.tl("Summarizes middle history while keeping index-0 system prompt frozen.", "Ortadaki geçmişi özetlerken dizin-0 sistem istemini sabit tutar."), false, func() {
			if compactSwitch(c, p, &cfg.AutoCompactEnabled) {
				a.Engine.SaveConfig()
			}
		})
		settingsRow(c, p, a.tl("Auto-Compaction Threshold", "Otomatik Sıkıştırma Eşiği"), a.tl("Context window utilization percentage that triggers sliding-tail compaction.", "Kayan kuyruk sıkıştırmasını tetikleyen bağlam penceresi kullanım yüzdesi."), true, func() {
			cur := itoa(cfg.AutoCompactThreshold)
			segmentedControl(c, p, []segmentOption{
				{ID: "65", Label: "65%"},
				{ID: "75", Label: "75%"},
				{ID: "80", Label: "80%"},
				{ID: "90", Label: "90%"},
			}, cur, func(v string) {
				switch v {
				case "65":
					cfg.AutoCompactThreshold = 65
				case "75":
					cfg.AutoCompactThreshold = 75
				case "90":
					cfg.AutoCompactThreshold = 90
				default:
					cfg.AutoCompactThreshold = 80
				}
				a.Engine.SaveConfig()
			})
		})
	})
}

// 4. SUB-AGENTS ROSTER
func (a *App) renderSettingsAgents(c *ui.Context, p Palette) {
	cfg := a.Engine.Config
	a.settingsGroup(c, p, a.tl("Parallel Sub-Agent Profiles", "Paralel Alt Ajan Profilleri"), a.tl("Specialist read-only and verification sub-agents invoked via spawn_subagent.", "spawn_subagent ile çağrılan uzman salt okunur ve doğrulama alt ajanları."), func() {
		for idx, ag := range cfg.AgentProfiles {
			ai := idx
			prof := ag
			isLast := ai == len(cfg.AgentProfiles)-1
			dispName, dispRole, dispPrompt := a.agentProfileDisplay(prof)
			settingsRow(c, p, dispName+" · "+dispRole, dispPrompt, isLast, func() {
				ui.Text(c, prof.ModelRef).Font(monoFont).FontSize(10.5).TextColor(p.Faint)
				if len(cfg.AgentProfiles) > 1 {
					if ghostBtn(c, p, a.tl("Remove", "Kaldır")).Clicked() {
						cfg.AgentProfiles = slices.Delete(cfg.AgentProfiles, ai, ai+1)
						a.Engine.SaveConfig()
					}
				}
			})
		}
	})

	a.settingsGroup(c, p, a.tl("Create Custom Sub-Agent Profile", "Özel Alt Ajan Profili Oluştur"), "", func() {
		ui.Column(c).FillWidth().Padding(14, 16).Gap(8).Children(func() {
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					styledInput(c, p, &a.NewAgentName, a.tl("Profile Name (e.g. SQL Migration Auditor)…", "Profil Adı (örn. SQL Geçiş Denetçisi)…"))
				})
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					styledInput(c, p, &a.NewAgentRole, a.tl("Role Focus…", "Rol Odağı…"))
				})
			})
			styledInput(c, p, &a.NewAgentPrompt, a.tl("System instructions for this sub-agent…", "Bu alt ajan için sistem talimatları…"))
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				if primaryBtn(c, p, a.tl("+ Save Sub-Agent", "+ Alt Ajan Kaydet")).Clicked() && strings.TrimSpace(a.NewAgentName) != "" {
					cfg.AgentProfiles = append(cfg.AgentProfiles, config.AgentProfile{
						ID:           fmt.Sprintf("ag-%d", time.Now().Unix()%10000),
						Name:         strings.TrimSpace(a.NewAgentName),
						Role:         firstStr(a.NewAgentRole, a.tl("Specialist", "Uzman")),
						ModelRef:     cfg.RouterMode,
						MaxSteps:     8,
						SystemPrompt: firstStr(a.NewAgentPrompt, a.tl("Inspect the codebase and return concise findings.", "Kod tabanını inceleyin ve kısa bulgular döndürün.")),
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
	a.settingsGroup(c, p, a.tr("Appearance & Eye-Comfort Typography", "外观与护眼排版字体"), a.tr("Low-glare warm paper & obsidian surfaces paired with native Apple optical fonts.", "低眩光暖白纸感与深岩配色，搭配原生光学字重与中英双语混排优化。"), func() {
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
		settingsRow(c, p, a.tl("Conversation Column Width", "Sohbet Sütunu Genişliği"), a.tl("Maximum reading column width inside Center Chat.", "Orta Sohbet alanındaki maksimum okuma sütunu genişliği."), true, func() {
			segmentedControl(c, p, []segmentOption{
				{ID: "compact", Label: "640px"},
				{ID: "standard", Label: "760px"},
				{ID: "wide", Label: "920px"},
				{ID: "full", Label: a.tl("Full", "Tam")},
			}, cfg.UI.ChatWidth, func(v string) {
				cfg.UI.ChatWidth = v
				a.Engine.SaveConfig()
			})
		})
	})

	a.settingsGroup(c, p, a.tl("Streaming & Timeline Behavior", "Akış ve Zaman Çizelgesi Davranışı"), "", func() {
		settingsRow(c, p, a.tl("Follow-Up While Generating", "Üretim Sırasında Takip Mesajı"), a.tl("Queue sends after current turn finishes; Live Steer injects at the very next tool step.", "Kuyruk, mevcut tur bittikten sonra gönderir; Canlı Yönlendirme bir sonraki araç adımında enjekte eder."), false, func() {
			segmentedControl(c, p, []segmentOption{
				{ID: "queue", Label: a.tl("Queue", "Kuyruk")},
				{ID: "steer", Label: a.tl("Live Steer", "Canlı Yönlendirme")},
			}, cfg.FollowUpMode, func(v string) {
				cfg.FollowUpMode = v
				a.Engine.SaveConfig()
			})
		})
		settingsRow(c, p, a.tl("Tool Trace Default Display", "Araç İzi Varsayılan Görünümü"), a.tl("Choose whether grouped tool execution rows start folded or expanded.", "Gruplanmış araç yürütme satırlarının katlanmış veya genişletilmiş başlamasını seçin."), true, func() {
			segmentedControl(c, p, []segmentOption{
				{ID: "auto", Label: a.tl("Folded Summary", "Katlanmış Özet")},
				{ID: "expanded", Label: a.tl("Always Expanded", "Her Zaman Genişletilmiş")},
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
	a.settingsGroup(c, p, a.tl("Workspaces & Git Worktrees", "Çalışma Alanları ve Git Çalışma Ağaçları"), "", func() {
		settingsRow(c, p, a.tl("Auto-Isolate New Sessions in Git Worktree", "Yeni Oturumları Git Çalışma Ağacında Otomatik İzole Et"), a.tl("Automatically spawn a dedicated kodo/<slug> branch worktree when creating new sessions.", "Yeni oturum oluştururken kodo/<slug> dalına ait özel bir çalışma ağacı başlatır."), false, func() {
			if compactSwitch(c, p, &cfg.AutoWorktree) {
				a.Engine.SaveConfig()
			}
		})
		settingsRow(c, p, a.tl("Primary Default Workspace", "Birincil Varsayılan Çalışma Alanı"), cfg.Workspace, true, func() {
			if secondaryBtn(c, p, a.tl("Browse Folder…", "Klasör Gözat…")).Clicked() {
				a.PickDirectoryNative(a.tl("Choose Default Workspace", "Varsayılan Çalışma Alanını Seç"), cfg.Workspace, func(chosen string) {
					cfg.Workspace = chosen
					a.Engine.SaveConfig()
					a.PendingToast = a.tl("Default workspace set to ", "Varsayılan çalışma alanı şu olarak ayarlandı: ") + chosen
				})
			}
			if secondaryBtn(c, p, a.tl("New Session…", "Yeni Oturum…")).Clicked() {
				a.SettingsOpen = false
				a.NewSessionSSH = false
				a.NewSessionDir = cfg.Workspace
				a.NewSessionOpen = true
			}
		})
	})

	a.settingsGroup(c, p, a.tl("Remote SSH Hosts (ControlMaster Multiplexed)", "Uzak SSH Ana Bilgisayarları (ControlMaster Çoklamalı)"), a.tl("Zero-daemon remote execution over persistent SSH sockets.", "Kalıcı SSH yuvaları üzerinden daemon'sız uzak yürütme."), func() {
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
							if secondaryBtn(c, p, a.tl("Connect", "Bağlan")).Clicked() {
								nt := a.Engine.NewSSHThread(hostCfg.Label, hostCfg.Host, hostCfg.RemoteDir)
								a.NavigateToThread(nt.ID)
								a.SettingsOpen = false
							}
							if ghostBtn(c, p, a.tl("Remove", "Kaldır")).Clicked() {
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
				if primaryBtn(c, p, a.tl("+ Save SSH Host", "+ SSH Ana Bilgisayarı Kaydet")).Clicked() && strings.TrimSpace(a.NewSSHHost) != "" {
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
			{ID: "installed", Label: a.tl("Configured Servers", "Yapılandırılmış Sunucular")},
			{ID: "presets", Label: a.tl("1-Click Presets", "Tek Tıkla Ön Ayarlar")},
		}, a.MCPSubTab, func(v string) {
			a.MCPSubTab = v
		})
		if secondaryBtn(c, p, a.tl("Reconnect All", "Tümünü Yeniden Bağla")).Clicked() {
			go func() {
				a.Engine.MCP.LoadAndConnect(context.Background(), a.Engine.Config.Workspace)
				if a.Engine.OnInvalidate != nil {
					a.Engine.OnInvalidate()
				}
			}()
			c.Toast(a.tl("Reconnecting MCP servers…", "MCP sunucuları yeniden bağlanıyor…"))
		}
	})

	if a.MCPSubTab == "presets" {
		presets := mcp.BuiltinPresets()
		a.settingsGroup(c, p, a.tl("MCP Registry Presets", "MCP Kayıt Defteri Ön Ayarları"), a.tl("One-click install popular Model Context Protocol servers into ~/.kodo/mcp.json.", "Popüler Model Context Protocol sunucularını tek tıkla ~/.kodo/mcp.json dosyasına kurun."), func() {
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
					btnLbl := a.tl("+ Install", "+ Kur")
					if needsConfig {
						btnLbl = a.tl("+ Install & Configure", "+ Kur ve Yapılandır")
					}
					if secondaryBtn(c, p, btnLbl).Clicked() {
						_ = mcp.SaveGlobalServer(preset.ID, preset.Config)
						go func() {
							a.Engine.MCP.LoadAndConnect(context.Background(), a.Engine.Config.Workspace)
							if a.Engine.OnInvalidate != nil {
								a.Engine.OnInvalidate()
							}
						}()
						a.MCPSubTab = "installed"
						if needsConfig {
							a.EditingMCPName = preset.ID
							a.EditMCPCmd = preset.Config.Command
							a.EditMCPArgs = strings.Join(preset.Config.Args, " ")
							a.EditMCPEnv = mcp.FormatEnvPairs(preset.Config.Env)
						}
						c.Toast(a.tl("Installed MCP server: ", "MCP sunucusu kuruldu: ") + preset.Name)
					}
				})
			}
		})
		return
	}

	statuses := a.Engine.MCP.Statuses()
	globalCfgs := mcp.LoadGlobalConfigs()
	a.settingsGroup(c, p, a.tl("Active & Configured MCP Servers", "Etkin ve Yapılandırılmış MCP Sunucuları"), a.tl("Loaded from ~/.kodo/mcp.json and <workspace>/.mcp.json.", "~/.kodo/mcp.json ve <workspace>/.mcp.json dosyalarından yüklenir."), func() {
		if len(statuses) == 0 && len(globalCfgs) == 0 {
			ui.Text(c, a.tl("No MCP servers configured yet. Install from 1-Click Presets or add a custom stdio server below.", "Henüz yapılandırılmış MCP sunucusu yok. Tek Tıkla Ön Ayarlar'dan kurun veya aşağıdan özel bir stdio sunucusu ekleyin.")).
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
					desc += a.tl(" · ENV required (click Configure)", " · ENV gerekli (Yapılandır'a tıklayın)")
				} else {
					desc += fmt.Sprintf(a.tl(" · %d env var(s)", " · %d ortam değişkeni"), len(srv.Env))
				}
			}
			if srv.Error != "" {
				desc += a.tl(" · Error: ", " · Hata: ") + srv.Error
			} else if srv.Connected {
				desc += fmt.Sprintf(a.tl(" · Connected (%d tools)", " · Bağlandı (%d araç)"), srv.ToolCount)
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
						go a.Engine.MCP.LoadAndConnect(context.Background(), a.Engine.Config.Workspace)
					}
					if ghostBtn(c, p, a.tl("Delete", "Sil")).Clicked() {
						if a.EditingMCPName == srv.Name {
							a.EditingMCPName = ""
						}
						_ = mcp.DeleteGlobalServer(srv.Name)
						go a.Engine.MCP.LoadAndConnect(context.Background(), a.Engine.Config.Workspace)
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
								styledInput(c, p, &a.EditMCPCmd, a.tl("Command (npx / uvx)", "Komut (npx / uvx)"))
							})
							ui.Box(c).Grow(1).MinWidth(0).Children(func() {
								styledInput(c, p, &a.EditMCPArgs, a.tl("Arguments (space-separated)…", "Argümanlar (boşlukla ayrılmış)…"))
							})
						})
						styledInput(c, p, &a.EditMCPEnv, a.tl("Environment variables: KEY=VALUE, GITHUB_PERSONAL_ACCESS_TOKEN=<token>", "Ortam değişkenleri: KEY=VALUE, GITHUB_PERSONAL_ACCESS_TOKEN=<token>"))
						ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
							if ghostBtn(c, p, a.tl("Cancel", "İptal")).Clicked() {
								a.EditingMCPName = ""
							}
							if primaryBtn(c, p, a.tl("Save & Reconnect", "Kaydet ve Yeniden Bağlan")).Clicked() && strings.TrimSpace(a.EditMCPCmd) != "" {
								_ = mcp.SaveGlobalServer(srv.Name, mcp.ServerConfig{
									Command:  strings.TrimSpace(a.EditMCPCmd),
									Args:     strings.Fields(a.EditMCPArgs),
									Env:      mcp.ParseEnvPairs(a.EditMCPEnv),
									Disabled: srv.Disabled,
								})
								a.EditingMCPName = ""
								go func() {
									a.Engine.MCP.LoadAndConnect(context.Background(), a.Engine.Config.Workspace)
									if a.Engine.OnInvalidate != nil {
										a.Engine.OnInvalidate()
									}
								}()
								c.Toast(a.tl("Updated MCP server: ", "MCP sunucusu güncellendi: ") + srv.Name)
							}
						})
					})
			}
		}
	})

	a.settingsGroup(c, p, a.tl("Add Custom Stdio MCP Server", "Özel Stdio MCP Sunucusu Ekle"), a.tl("Supports stdio commands, arguments, and KEY=VALUE environment credentials.", "stdio komutlarını, argümanları ve KEY=VALUE ortam kimlik bilgilerini destekler."), func() {
		ui.Column(c).FillWidth().Padding(14, 18).Gap(8).Children(func() {
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Box(c).Width(170).Children(func() {
					styledInput(c, p, &a.NewMCPName, a.tl("Server ID (e.g. github)", "Sunucu Kimliği (örn. github)"))
				})
				ui.Box(c).Width(168).Children(func() {
					styledInput(c, p, &a.NewMCPCmd, a.tl("Command (npx / uvx)", "Komut (npx / uvx)"))
				})
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					styledInput(c, p, &a.NewMCPArgs, a.tl("Arguments (space-separated)…", "Argümanlar (boşlukla ayrılmış)…"))
				})
			})
			styledInput(c, p, &a.NewMCPEnv, a.tl("Environment variables (optional): KEY=VALUE, GITHUB_PERSONAL_ACCESS_TOKEN=<token>", "Ortam değişkenleri (isteğe bağlı): KEY=VALUE, GITHUB_PERSONAL_ACCESS_TOKEN=<token>"))
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				if primaryBtn(c, p, a.tl("+ Save MCP Server", "+ MCP Sunucusu Kaydet")).Clicked() && strings.TrimSpace(a.NewMCPName) != "" && strings.TrimSpace(a.NewMCPCmd) != "" {
					_ = mcp.SaveGlobalServer(a.NewMCPName, mcp.ServerConfig{
						Command: strings.TrimSpace(a.NewMCPCmd),
						Args:    strings.Fields(a.NewMCPArgs),
						Env:     mcp.ParseEnvPairs(a.NewMCPEnv),
					})
					a.NewMCPName, a.NewMCPCmd, a.NewMCPArgs, a.NewMCPEnv = "", "", "", ""
					go func() {
						a.Engine.MCP.LoadAndConnect(context.Background(), a.Engine.Config.Workspace)
						if a.Engine.OnInvalidate != nil {
							a.Engine.OnInvalidate()
						}
					}()
					c.Toast(a.tl("Saved MCP server", "MCP sunucusu kaydedildi"))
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
			{ID: "skills", Label: fmt.Sprintf(a.tl("Skills (%d)", "Beceriler (%d)"), len(allSkills))},
			{ID: "prompts", Label: fmt.Sprintf(a.tl("Prompt Templates (%d)", "İstem Şablonları (%d)"), len(cfg.Prompts))},
		}, a.SkillsSubTab, func(v string) {
			a.SkillsSubTab = v
		})
		if secondaryBtn(c, p, a.tl("↻ Reload", "↻ Yeniden Yükle")).Clicked() {
			a.Engine.ReloadSkills()
			c.Toast(a.tl("Reloaded workspace & global skills", "Çalışma alanı ve genel beceriler yeniden yüklendi"))
		}
	})

	if a.SkillsSubTab == "prompts" {
		a.settingsGroup(c, p, a.tl("Reusable Slash Prompt Templates (/prompts:name)", "Yeniden Kullanılabilir Eğik Çizgi İstem Şablonları (/prompts:name)"), a.tl("Type /prompts:<name> in the Composer to trigger reusable engineering workflows.", "Yeniden kullanılabilir mühendislik iş akışlarını tetiklemek için giriş alanına /prompts:<name> yazın."), func() {
			for idx, pr := range cfg.Prompts {
				pi := idx
				tmpl := pr
				_, tmplContent := a.promptTemplateDisplay(tmpl)
				settingsRow(c, p, "/prompts:"+tmpl.Name, tmplContent, pi == len(cfg.Prompts)-1, func() {
					if ghostBtn(c, p, a.tl("Delete", "Sil")).Clicked() {
						cfg.Prompts = slices.Delete(cfg.Prompts, pi, pi+1)
						a.Engine.SaveConfig()
					}
				})
			}
		})
		a.settingsGroup(c, p, a.tl("Create Slash Prompt Template", "Eğik Çizgi İstem Şablonu Oluştur"), "", func() {
			ui.Column(c).FillWidth().Padding(14, 16).Gap(8).Children(func() {
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					ui.Box(c).Width(180).Children(func() {
						styledInput(c, p, &a.NewPromptName, a.tl("slug (e.g. sec-audit)", "kısa ad (örn. sec-audit)"))
					})
					ui.Box(c).Grow(1).MinWidth(0).Children(func() {
						styledInput(c, p, &a.NewPromptBody, a.tl("Prompt template instructions…", "İstem şablonu talimatları…"))
					})
					if primaryBtn(c, p, a.tl("+ Add", "+ Ekle")).Clicked() && strings.TrimSpace(a.NewPromptName) != "" && strings.TrimSpace(a.NewPromptBody) != "" {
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

	a.settingsGroup(c, p, a.tl("Skill Discovery Directories", "Beceri Keşif Dizinleri"), a.tl("Kodo loads lightweight SKILL.md frontmatter on startup and reads full guides on demand via read_skill.", "Kodo başlangıçta hafif SKILL.md ön bilgisini yükler ve tam kılavuzları read_skill ile talep üzerine okur."), func() {
		settingsRow(c, p, a.tl("Workspace Skills (.agents/skills & skills/)", "Çalışma Alanı Becerileri (.agents/skills ve skills/)"), a.tl("Project-local skill instructions.", "Projeye özel beceri talimatları."), false, func() {
			if compactSwitch(c, p, &cfg.SkillSources.ProjectDir) {
				a.Engine.SaveConfig()
			}
		})
		settingsRow(c, p, a.tl("Global Agent Skills (~/.agents/skills)", "Genel Ajan Becerileri (~/.agents/skills)"), a.tl("Shared cross-agent skill library.", "Ajanlar arası paylaşılan beceri kütüphanesi."), false, func() {
			if compactSwitch(c, p, &cfg.SkillSources.AgentsDir) {
				a.Engine.SaveConfig()
			}
		})
		settingsRow(c, p, a.tl("Claude Code & Codex Skills (~/.claude/skills, ~/.codex/skills)", "Claude Code ve Codex Becerileri (~/.claude/skills, ~/.codex/skills)"), a.tl("Compatible external skill folders.", "Uyumlu harici beceri klasörleri."), true, func() {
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
	a.settingsGroup(c, p, fmt.Sprintf(a.tl("Discovered Skills (%d)", "Keşfedilen Beceriler (%d)"), len(allSkills)), a.tl("Click any skill row to inspect its full SKILL.md specification.", "Tam SKILL.md belirtimini incelemek için herhangi bir beceri satırına tıklayın."), func() {
		ui.Row(c).FillWidth().Height(38).Padding(0, 16).
			BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
			AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, IconSearch).Size(13, 13).TextColor(p.Faint)
				ui.TextInputBase(c, &a.SkillSearchQuery).Grow(1).MinWidth(0).FontSize(12.5).TextColor(p.Foreground).
					Placeholder(a.tl("Filter skills by name or description…", "Becerileri ada veya açıklamaya göre filtrele…")).PlaceholderColor(p.Faint)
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
							body = body[:1800] + a.tl("\n… [truncated]", "\n… [kısaltıldı]")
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
	a.settingsGroup(c, p, a.tl("Memory Injection Policy", "Bellek Enjeksiyonu Politikası"), a.tl("Mirrored as human-readable Markdown at ~/.kodo/MEMORY.md.", "~/.kodo/MEMORY.md konumunda insan tarafından okunabilir Markdown olarak yansıtılır."), func() {
		settingsRow(c, p, a.tl("Auto-Inject Relevant Memories on Turn 1", "1. Turda İlgili Anıları Otomatik Enjekte Et"), a.tl("Appends matching workspace & global memories to Turn 1 without mutating the frozen system prompt.", "Eşleşen çalışma alanı ve genel anıları, sabit sistem istemini değiştirmeden 1. Tura ekler."), true, func() {
			if compactSwitch(c, p, &cfg.MemoryAutoRetrieve) {
				a.Engine.SaveConfig()
			}
		})
	})

	entries := a.Engine.Memory.Search(a.MemorySearchQuery)
	a.settingsGroup(c, p, fmt.Sprintf(a.tl("Stored Memories (%d)", "Kayıtlı Anılar (%d)"), len(entries)), "", func() {
		ui.Column(c).FillWidth().Padding(14, 16).Gap(8).Children(func() {
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Box(c).Width(130).Children(func() {
					styledInput(c, p, &a.NewMemoryScope, a.tl("Scope (global)", "Kapsam (global)"))
				})
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					styledInput(c, p, &a.NewMemoryText, a.tl("Add durable coding rule or architecture fact…", "Kalıcı kodlama kuralı veya mimari bilgi ekle…"))
				})
				if primaryBtn(c, p, a.tl("Save", "Kaydet")).Clicked() && strings.TrimSpace(a.NewMemoryText) != "" {
					a.Engine.Memory.Add(firstStr(a.NewMemoryScope, "global"), a.NewMemoryText)
					a.NewMemoryText = ""
				}
			})
			searchInput(c, p, &a.MemorySearchQuery, a.tl("Search memories…", "Anılarda ara…"))
			for _, e := range entries {
				mem := e
				ui.Row(c).FillWidth().Padding(8, 10).Radius(8).Background(p.Canvas).Border(1, p.Border).
					Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, mem.Scope).Font(monoFont).FontSize(10).TextColor(p.Ember)
							ui.Text(c, mem.Content).FontSize(12).TextColor(p.Foreground)
						})
						if ghostBtn(c, p, a.tl("Delete", "Sil")).Clicked() {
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

	a.settingsGroup(c, p, a.tl("KV Prefix Cache & ReadCache Efficiency", "KV Önek Önbelleği ve ReadCache Verimliliği"), a.tl("Cumulative token efficiency across all local sessions.", "Tüm yerel oturumlar genelinde kümülatif token verimliliği."), func() {
		settingsRow(c, p, a.tl("Total Input / KV Prefix Cached Tokens", "Toplam Girdi / KV Önek Önbelleğe Alınmış Token"), fmt.Sprintf(a.tl("%d%% overall KV cache hit rate", "%%%d genel KV önbellek isabet oranı"), hitPct), false, func() {
			ui.Textf(c, a.tl("%s / %s tok", "%s / %s token"), formatIntCommas(totalIn), formatIntCommas(totalCached)).Font(monoFont).FontSize(12).FontWeight(600).TextColor(p.Success)
		})
		settingsRow(c, p, a.tl("ReadCache Deduplicated Tokens Saved", "ReadCache Tekilleştirmeyle Tasarruf Edilen Token"), a.tl("Unchanged file reads short-circuited locally before hitting the LLM.", "Değişmeyen dosya okumaları LLM'ye gitmeden yerelde kısa devre yapılır."), false, func() {
			ui.Textf(c, a.tl("%s tok", "%s token"), formatIntCommas(totalDedup)).Font(monoFont).FontSize(12).FontWeight(600).TextColor(p.Ember)
		})
		settingsRow(c, p, a.tl("Export Active Session Transcript", "Etkin Oturum Dökümünü Dışa Aktar"), a.tl("Save as a local file or copy full Markdown / JSON to clipboard.", "Yerel dosya olarak kaydedin veya tam Markdown / JSON içeriğini panoya kopyalayın."), true, func() {
			buildSessionMarkdown := func() (string, string) {
				t := a.Engine.ActiveThread()
				if t == nil {
					return "session.md", ""
				}
				var b strings.Builder
				fmt.Fprintf(&b, "# %s\n\n", t.Title)
				for i, tr := range t.Turns {
					fmt.Fprintf(&b, "## %s %d\n**%s:** %s\n\n**Kodo (%s):**\n%s\n\n", a.tl("Turn", "Tur"), i+1, a.tl("User", "Kullanıcı"), tr.UserPrompt, tr.Model, tr.AssistantText)
				}
				return "kodo-session.md", b.String()
			}
			if secondaryBtn(c, p, a.tl("Save .md…", ".md Kaydet…")).Clicked() {
				name, md := buildSessionMarkdown()
				if md != "" {
					a.SaveTextFileNative(a.tl("Save Session Markdown", "Oturum Markdown'ını Kaydet"), name, md)
				}
			}
			if secondaryBtn(c, p, a.tl("Save .json…", ".json Kaydet…")).Clicked() {
				if t := a.Engine.ActiveThread(); t != nil {
					if raw, err := json.MarshalIndent(t, "", "  "); err == nil {
						a.SaveTextFileNative(a.tl("Save Session JSON", "Oturum JSON'unu Kaydet"), "kodo-session.json", string(raw))
					}
				}
			}
			if secondaryBtn(c, p, a.tl("Copy Markdown", "Markdown Kopyala")).Clicked() {
				_, md := buildSessionMarkdown()
				if md != "" {
					c.WriteClipboard(md)
					c.Toast(a.tl("Copied session Markdown", "Oturum Markdown'ı kopyalandı"))
				}
			}
			if secondaryBtn(c, p, a.tl("Copy JSON", "JSON Kopyala")).Clicked() {
				if t := a.Engine.ActiveThread(); t != nil {
					if raw, err := json.MarshalIndent(t, "", "  "); err == nil {
						c.WriteClipboard(string(raw))
						c.Toast(a.tl("Copied session JSON", "Oturum JSON'u kopyalandı"))
					}
				}
			}
		})
	})

	shortcuts := []struct{ keys, desc string }{
		{"⌘ K", a.tl("Open 5-in-1 Command Palette (Actions, Models, Sessions, Files, Settings)", "5'i 1 Arada Komut Paletini Aç (Eylemler, Modeller, Oturumlar, Dosyalar, Ayarlar)")},
		{"⌘ ,", a.tl("Open / Close 10-Section Settings Center", "10 Bölümlü Ayarlar Merkezini Aç / Kapat")},
		{"⌘ N", a.tl("Create New Session / Isolated Worktree / Remote SSH", "Yeni Oturum / İzole Çalışma Ağacı / Uzak SSH Oluştur")},
		{"Esc / ⌘ .", a.tl("Stop Active Streaming Generation", "Etkin Akış Üretimini Durdur")},
		{"⌘ B", a.tl("Toggle Left Project Sidebar", "Sol Proje Kenar Çubuğunu Aç/Kapat")},
		{"⌘ ⌥ B", a.tl("Toggle Right Side-by-Side Workbench Dock", "Sağ Yan Yana Çalışma Tezgâhı Panelini Aç/Kapat")},
		{"⌘ ⌥ F", a.tl("Maximize / Restore Workbench Dock", "Çalışma Tezgâhı Panelini Büyüt / Geri Yükle")},
		{"⌘ J", a.tl("Toggle Persistent PTY Terminal Dock", "Kalıcı PTY Terminal Panelini Aç/Kapat")},
		{"⌘ D", a.tl("Toggle Side-by-Side Changes Diff Dock", "Yan Yana Değişiklikler Diff Panelini Aç/Kapat")},
		{"⌘ F", a.tl("Find in Active Conversation", "Etkin Konuşmada Bul")},
		{"⌘ S", a.tl("Stash / Restore Current Composer Draft", "Geçerli Giriş Taslağını Sakla / Geri Yükle")},
		{"⌘ [ / ⌘ ]", a.tl("Navigate Back / Forward Across Session History", "Oturum Geçmişinde Geri / İleri Git")},
		{"1 / 2 / 3", a.tl("Quick-Resolve Active Approval or Clarifying Question Card", "Etkin Onay veya Açıklayıcı Soru Kartını Hızlı Çöz")},
	}
	a.settingsGroup(c, p, a.tl("Keyboard Shortcuts", "Klavye Kısayolları"), "", func() {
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
