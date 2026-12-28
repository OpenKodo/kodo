package kodoui

import (
	"fmt"
	"math"
	"strings"

	"github.com/OpenKodo/kodo/internal/agent"
	"github.com/egoist/mygo/ui"
)

type ctxCategoryStyle struct {
	ID       string
	Label    string
	LabelZH  string
	LabelTR  string
	Dot      ui.Color
	TileBg   ui.Color
	TileLine ui.Color
	TileText ui.Color
}

func contextCategoryStyles(dark bool) map[string]ctxCategoryStyle {
	if dark {
		return map[string]ctxCategoryStyle{
			"system": {
				ID: "system", Label: "System prompt", LabelZH: "系统提示词", LabelTR: "Sistem istemi",
				Dot: ui.Hex("#a855f7"), TileBg: ui.RGBA(168, 85, 247, 0.16), TileLine: ui.RGBA(168, 85, 247, 0.36), TileText: ui.Hex("#d8b4fe"),
			},
			"tools": {
				ID: "tools", Label: "Tools", LabelZH: "工具声明", LabelTR: "Araçlar",
				Dot: ui.Hex("#0ea5e9"), TileBg: ui.RGBA(14, 165, 233, 0.16), TileLine: ui.RGBA(14, 165, 233, 0.36), TileText: ui.Hex("#7dd3fc"),
			},
			"skills": {
				ID: "skills", Label: "Skills", LabelZH: "技能索引", LabelTR: "Beceriler",
				Dot: ui.Hex("#64748b"), TileBg: ui.RGBA(100, 116, 139, 0.20), TileLine: ui.RGBA(148, 163, 184, 0.32), TileText: ui.Hex("#cbd5e1"),
			},
			"images": {
				ID: "images", Label: "Images", LabelZH: "图片视觉", LabelTR: "Görseller",
				Dot: ui.Hex("#10b981"), TileBg: ui.RGBA(16, 185, 129, 0.17), TileLine: ui.RGBA(16, 185, 129, 0.38), TileText: ui.Hex("#6ee7b7"),
			},
			"files": {
				ID: "files", Label: "Files", LabelZH: "引用文件", LabelTR: "Dosyalar",
				Dot: ui.Hex("#22c55e"), TileBg: ui.RGBA(34, 197, 94, 0.15), TileLine: ui.RGBA(34, 197, 94, 0.34), TileText: ui.Hex("#86efac"),
			},
			"tool_results": {
				ID: "tool_results", Label: "Tool results", LabelZH: "工具输出", LabelTR: "Araç sonuçları",
				Dot: ui.Hex("#f97316"), TileBg: ui.RGBA(249, 115, 22, 0.17), TileLine: ui.RGBA(249, 115, 22, 0.38), TileText: ui.Hex("#fdba74"),
			},
			"conversation": {
				ID: "conversation", Label: "Conversation", LabelZH: "对话历史", LabelTR: "Konuşma",
				Dot: ui.Hex("#3b82f6"), TileBg: ui.RGBA(59, 130, 246, 0.17), TileLine: ui.RGBA(59, 130, 246, 0.38), TileText: ui.Hex("#93c5fd"),
			},
		}
	}
	return map[string]ctxCategoryStyle{
		"system": {
			ID: "system", Label: "System prompt", LabelZH: "系统提示词", LabelTR: "Sistem istemi",
			Dot: ui.Hex("#8b5cf6"), TileBg: ui.Hex("#f4efff"), TileLine: ui.Hex("#ddd0fb"), TileText: ui.Hex("#5b21b6"),
		},
		"tools": {
			ID: "tools", Label: "Tools", LabelZH: "工具声明", LabelTR: "Araçlar",
			Dot: ui.Hex("#0284c7"), TileBg: ui.Hex("#e6f4fb"), TileLine: ui.Hex("#bae0f5"), TileText: ui.Hex("#0c4a6e"),
		},
		"skills": {
			ID: "skills", Label: "Skills", LabelZH: "技能索引", LabelTR: "Beceriler",
			Dot: ui.Hex("#64748b"), TileBg: ui.Hex("#f1f5f9"), TileLine: ui.Hex("#cbd5e1"), TileText: ui.Hex("#334155"),
		},
		"images": {
			ID: "images", Label: "Images", LabelZH: "图片视觉", LabelTR: "Görseller",
			Dot: ui.Hex("#10b981"), TileBg: ui.Hex("#e6f8f1"), TileLine: ui.Hex("#b4ead5"), TileText: ui.Hex("#065f46"),
		},
		"files": {
			ID: "files", Label: "Files", LabelZH: "引用文件", LabelTR: "Dosyalar",
			Dot: ui.Hex("#16a34a"), TileBg: ui.Hex("#eaf8ee"), TileLine: ui.Hex("#bce6c8"), TileText: ui.Hex("#166534"),
		},
		"tool_results": {
			ID: "tool_results", Label: "Tool results", LabelZH: "工具输出", LabelTR: "Araç sonuçları",
			Dot: ui.Hex("#ea580c"), TileBg: ui.Hex("#fff0e5"), TileLine: ui.Hex("#f9cfb0"), TileText: ui.Hex("#9a3412"),
		},
		"conversation": {
			ID: "conversation", Label: "Conversation", LabelZH: "对话历史", LabelTR: "Konuşma",
			Dot: ui.Hex("#2563eb"), TileBg: ui.Hex("#ebf2ff"), TileLine: ui.Hex("#c4d9fc"), TileText: ui.Hex("#1e40af"),
		},
	}
}

func formatCompactTokensUpper(n int) string {
	if n >= 1000000 {
		if n%1000000 == 0 {
			return fmt.Sprintf("%dM", n/1000000)
		}
		return fmt.Sprintf("%.1fM", float64(n)/1000000.0)
	}
	if n >= 10000 {
		return fmt.Sprintf("%dK", (n+500)/1000)
	}
	if n >= 1000 {
		return fmt.Sprintf("%.1fK", float64(n)/1000.0)
	}
	return itoa(n)
}

// renderDockContextTab renders the Side-by-Side Context Window Inspector
// with per-item & bulk surgical pruning for images, @files, tool outputs, and turns.
func (a *App) renderDockContextTab(c *ui.Context, p Palette, t *agent.Thread) {
	tid := ""
	if t != nil {
		tid = t.ID
	}
	rep := a.Engine.InspectThreadContext(tid)
	styles := contextCategoryStyles(p.Dark)
	if a.ContextFilterCat == "" {
		a.ContextFilterCat = "all"
	}

	ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Padding(14, 16, 28, 16).Children(func() {
		ui.Column(c).FillWidth().Gap(14).Children(func() {

			// 1. TOP DUAL-METRIC HERO: CONTEXT USED + PROMPT CACHE
			ui.Row(c).FillWidth().Padding(14, 16).Radius(12).Background(p.Card).Border(1, p.Border).
				Justify(ui.SpaceBetween).AlignItems(ui.Start).Gap(16).Wrap().Children(func() {

					// Left: CONTEXT USED + HEALTHY Pill + 706K / 1M tokens + Headroom
					ui.Column(c).Grow(1).MinWidth(180).Gap(5).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
							ui.Text(c, a.tr("CONTEXT USED", "已用上下文")).FontSize(10).FontWeight(600).TextColor(p.MutedForeground).SingleLine()
							pillBg := p.SuccessBg
							pillFg := p.Success
							healthLbl := a.tr("HEALTHY", "健康")
							if rep.Health == "CRITICAL" {
								pillBg = p.DestructiveBg
								pillFg = p.Destructive
								healthLbl = a.tr("CRITICAL", "接近上限")
							} else if rep.Health == "ELEVATED" {
								pillBg = p.QuestionBg
								pillFg = p.Question
								healthLbl = a.tr("ELEVATED", "偏高")
							}
							ui.Box(c).Padding(1.5, 7).Radius(10).Background(pillBg).Children(func() {
								ui.Text(c, healthLbl).FontSize(9.5).FontWeight(600).TextColor(pillFg).SingleLine()
							})
						})

						ui.Row(c).AlignItems(ui.Baseline).Gap(5).Children(func() {
							ui.Text(c, formatCompactTokensUpper(rep.UsedTokens)).
								FontFeatures("tnum").FontSize(23).FontWeight(600).TextColor(p.Foreground).SingleLine()
							ui.Text(c, a.tl(fmt.Sprintf("/ %s tokens", formatCompactTokensUpper(rep.WindowTokens)), fmt.Sprintf("/ %s token", formatCompactTokensUpper(rep.WindowTokens)))).
								FontFeatures("tnum").FontSize(12).TextColor(p.MutedForeground).SingleLine()
						})

						ui.Text(c, a.tl(
							fmt.Sprintf("%.0f%% FULL · ~%s %s",
								rep.UsedPct,
								formatIntCommas(rep.HeadroomReqs),
								a.tr("REQUESTS OF HEADROOM", "轮剩余对话空间"),
							),
							fmt.Sprintf("%.0f%% DOLU · ~%s %s",
								rep.UsedPct,
								formatIntCommas(rep.HeadroomReqs),
								"KALAN İSTEK",
							),
						)).FontFeatures("tnum").FontSize(10).FontWeight(500).TextColor(p.Faint).SingleLine()
					})

					// Right: PROMPT CACHE + 99.9% hit + Emerald Progress Bar + Cached/New breakdown
					ui.Column(c).Grow(1).MinWidth(180).Gap(5).Children(func() {
						ui.Text(c, a.tr("PROMPT CACHE", "前缀缓存命中率")).FontSize(10).FontWeight(600).TextColor(p.MutedForeground).SingleLine()

						ui.Row(c).AlignItems(ui.Baseline).Gap(4).Children(func() {
							hitStr := fmt.Sprintf("%.1f%%", rep.CacheHitPct)
							if rep.CacheHitPct >= 99.9 {
								hitStr = "99.9%"
							}
							ui.Text(c, hitStr).FontFeatures("tnum").FontSize(23).FontWeight(600).TextColor(p.Foreground).SingleLine()
							ui.Text(c, a.tr("hit", "命中")).FontSize(12).TextColor(p.MutedForeground).SingleLine()
						})

						// Progress track
						barFrac := float32(rep.CacheHitPct / 100.0)
						if barFrac < 0 {
							barFrac = 0
						}
						if barFrac > 1 {
							barFrac = 1
						}
						ui.Box(c).FillWidth().Height(6).Radius(3).Background(p.Muted).Clip().Draw(func(painter *ui.Painter, r ui.Rect) {
							if barFrac > 0.01 {
								fillW := max(4, r.W*barFrac)
								painter.Fill(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, p.Success, 3)
							}
						})

						ui.Text(c, a.tl(
							fmt.Sprintf("%s CACHED · %s NEW",
								formatCompactTokensUpper(rep.CachedTokens),
								formatCompactTokensUpper(rep.NewTokens),
							),
							fmt.Sprintf("%s ÖNBELLEK · %s YENİ",
								formatCompactTokensUpper(rep.CachedTokens),
								formatCompactTokensUpper(rep.NewTokens),
							),
						)).FontFeatures("tnum").FontSize(10).FontWeight(500).TextColor(p.Faint).SingleLine()
					})
				})

			// 2. PROPORTIONAL BENTO TREEMAP MOSAIC + DIAGONAL-HATCHED FREE SPACE TILE (Matches Fig 1!)
			a.renderContextTreemap(c, p, rep, styles)

			// 3. COLOR LEGEND + 1-CLICK SURGICAL CLEANUP BAR (Solves "too many images / bloated tool results"!)
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Row(c).FillWidth().Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
					for _, catID := range []string{"system", "tools", "skills", "images", "files", "tool_results", "conversation"} {
						tok := rep.ByCategory[catID]
						if tok == 0 && (catID == "skills" || catID == "files") {
							continue
						}
						st := styles[catID]
						lbl := a.tl(st.Label, st.LabelTR)
						leg := ui.Row(c).AlignItems(ui.Center).Gap(4).Cursor(ui.CursorPointer)
						leg.Children(func() {
							ui.Box(c).Size(7, 7).Radius(2).Background(st.Dot)
							ui.Text(c, lbl).FontSize(11).TextColor(p.MutedForeground).SingleLine()
							ui.Text(c, formatCompactTokensUpper(tok)).FontFeatures("tnum").FontSize(11).FontWeight(500).TextColor(p.ForegroundSoft).SingleLine()
						})
						if leg.Clicked() {
							if a.ContextFilterCat == catID {
								a.ContextFilterCat = "all"
							} else {
								a.ContextFilterCat = catID
							}
						}
					}
					ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
						ui.Box(c).Size(7, 7).Radius(2).Border(1, p.BorderStrong)
						ui.Text(c, a.tr("Free space", "剩余空间")).FontSize(11).TextColor(p.MutedForeground).SingleLine()
						ui.Text(c, formatCompactTokensUpper(rep.FreeTokens)).FontFeatures("tnum").FontSize(11).TextColor(p.Faint).SingleLine()
					})
				})

				// Surgical Quick-Prune Action Bar when images, large tool outputs, or multi-turn history exist!
				if t != nil && (rep.ImageCount > 0 || rep.LargeToolCount > 0 || len(t.Turns) >= 2) {
					ui.Row(c).FillWidth().Padding(8, 10).Radius(9).Background(p.Canvas).Border(1, p.Border).
						Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(6).Wrap().Children(func() {
							ui.Text(c, a.tr("Quick Prune:", "定点瘦身:")).FontSize(11).FontWeight(500).TextColor(p.MutedForeground).SingleLine()
							ui.Row(c).Gap(5).Wrap().Children(func() {
								if rep.ImageCount > 0 {
									imgBtnLbl := a.tl(
										fmt.Sprintf("Drop %d Image(s) (-%s)", rep.ImageCount, formatCompactTokensUpper(rep.ImageTokens)),
										fmt.Sprintf("%d görseli bağlamdan çıkar (-%s)", rep.ImageCount, formatCompactTokensUpper(rep.ImageTokens)),
									)
									if toolbarPill(c, p, IconTrash, imgBtnLbl, false, false).Clicked() {
										freed := a.Engine.PruneAllContextImages(t.ID)
										c.Toast(a.tl(
											fmt.Sprintf("Removed images (-%s tokens)", formatIntCommas(freed)),
											fmt.Sprintf("Görseller kaldırıldı (-%s token)", formatIntCommas(freed)),
										))
									}
								}
								if rep.LargeToolCount > 0 {
									toolLbl := a.tl(
										fmt.Sprintf("Trim %d Large Tool Output(s)", rep.LargeToolCount),
										fmt.Sprintf("%d büyük araç çıktısını kısalt", rep.LargeToolCount),
									)
									if toolbarPill(c, p, IconSliders, toolLbl, false, false).Clicked() {
										freed := a.Engine.PruneLargeToolOutputs(t.ID)
										c.Toast(a.tl(
											fmt.Sprintf("Trimmed tool outputs (-%s tokens)", formatIntCommas(freed)),
											fmt.Sprintf("Araç çıktıları kısaltıldı (-%s token)", formatIntCommas(freed)),
										))
									}
								}
								if len(t.Turns) >= 2 {
									if toolbarPill(c, p, IconBolt, a.tr("Compact History", "压缩早期对话"), false, false).Clicked() {
										a.Engine.CompactThread(t.ID)
										c.Toast(a.tr("Running prefix-preserving compaction…", "正在执行保留前缀的上下文压缩…"))
									}
								}
							})
						})
				}
			})

			// 4. CONTENTS HEADER + CATEGORY FILTER SEGMENT + SURGICAL PER-ITEM [×] DELETE TABLE
			ui.Column(c).FillWidth().Radius(12).Background(p.Card).Border(1, p.Border).Clip().Children(func() {
				ui.Row(c).FillWidth().Padding(10, 12).BorderWidth(0, 0, 1, 0).BorderColor(p.Border).
					Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
						ui.Text(c, a.tr("CONTENTS", "上下文构成明细")).FontSize(10.5).FontWeight(600).TextColor(p.MutedForeground).SingleLine()
						segmentedControl(c, p, []segmentOption{
							{ID: "all", Label: a.tr("All", "全部")},
							{ID: "images", Label: a.tr("Images", "图片")},
							{ID: "files", Label: a.tr("Files", "文件")},
							{ID: "tool_results", Label: a.tr("Tools Out", "工具结果")},
							{ID: "conversation", Label: a.tr("Turns", "对话")},
							{ID: "system", Label: a.tr("System", "系统")},
						}, a.ContextFilterCat, func(v string) {
							a.ContextFilterCat = v
						})
					})

				var visible []agent.ContextItem
				for _, it := range rep.Items {
					if a.ContextFilterCat == "all" || it.Category == a.ContextFilterCat ||
						(a.ContextFilterCat == "system" && (it.Category == "system" || it.Category == "tools" || it.Category == "skills")) {
						visible = append(visible, it)
					}
				}

				if len(visible) == 0 {
					ui.Text(c, a.tr("No context items in this category.", "当前分类下暂无上下文条目。")).
						FontSize(12).TextColor(p.MutedForeground).Padding(16)
				}

				maxItemTok := 1
				for _, it := range rep.Items {
					if it.Tokens > maxItemTok {
						maxItemTok = it.Tokens
					}
				}

				for idx, item := range visible {
					it := item
					st, ok := styles[it.Category]
					if !ok {
						st = styles["conversation"]
					}
					bw := float32(1)
					if idx == len(visible)-1 {
						bw = 0
					}
					row := ui.Row(c).Key(it.ID).FillWidth().Padding(9, 12).
						BorderWidth(0, 0, bw, 0).BorderColor(p.Border).
						Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10)
					if row.Hovered() {
						row.Background(p.Canvas)
					}
					row.Children(func() {
						// Left: Category dot + Title + Preview
						ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Box(c).Size(7.5, 7.5).Radius(2.5).Background(st.Dot).Shrink(0)
							ui.Column(c).Grow(1).MinWidth(0).Gap(1.5).Children(func() {
								ui.Text(c, it.Title).FontSize(12).FontWeight(500).TextColor(p.Foreground).MaxLines(1)
								if it.Preview != "" {
									ui.Text(c, it.Preview).FontSize(10.5).TextColor(p.Faint).MaxLines(1)
								}
							})
						})

						// Right: Badge + Proportional Mini Bar + Token Count + Surgical [×] Remove Button!
						ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Box(c).Padding(1.5, 6).Radius(4).Background(p.Canvas).Border(1, p.Border).Children(func() {
								ui.Text(c, it.Badge).Font(monoFont).FontSize(9.5).TextColor(p.MutedForeground).SingleLine()
							})

							frac := float32(it.Tokens) / float32(maxItemTok)
							if frac < 0.06 {
								frac = 0.06
							}
							if frac > 1 {
								frac = 1
							}
							dotCol := st.Dot
							ui.Box(c).Size(46, 5).Radius(2.5).Background(p.Muted).Clip().Draw(func(painter *ui.Painter, r ui.Rect) {
								painter.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * frac, H: r.H}, dotCol, 2.5)
							})

							ui.Box(c).Width(42).AlignItems(ui.End).Children(func() {
								ui.Text(c, formatCompactTokensUpper(it.Tokens)).
									FontFeatures("tnum").Font(monoFont).FontSize(11).FontWeight(500).TextColor(p.ForegroundSoft).SingleLine()
							})

							if it.Removable && t != nil {
								delTip := a.tr("Remove from context", "从上下文中定点移除")
								delBtn := ui.Box(c).Size(22, 22).Radius(5).AlignItems(ui.Center).Justify(ui.Center).
									Cursor(ui.CursorPointer).Tooltip(delTip).Label(a.tl("Prune "+it.Title, "Kaldır: "+it.Title))
								if delBtn.Hovered() {
									delBtn.Background(p.DestructiveBg)
								}
								delBtn.Children(func() {
									icCol := p.MutedForeground
									if delBtn.Hovered() {
										icCol = p.Destructive
									}
									ui.Icon(c, IconX).Size(11, 11).TextColor(icCol)
								})
								if delBtn.Clicked() {
									freed, title := a.Engine.PruneContextItem(t.ID, it.ID)
									if freed > 0 {
										c.Toast(a.tl(
											fmt.Sprintf("Removed %s (-%s tok)", title, formatIntCommas(freed)),
											fmt.Sprintf("%s kaldırıldı (-%s tok)", title, formatIntCommas(freed)),
										))
									}
								}
							} else {
								// Keep column alignment rock-steady for pinned system/schema rows
								ui.Box(c).Size(22, 22)
							}
						})
					})
				}
			})
		})
	})
}

// renderContextTreemap paints a 2D Bento Mosaic with stacked secondary columns,
// proportional dominant blocks, zero truncated titles, and a diagonal-hatched Free Space tile!
func (a *App) renderContextTreemap(c *ui.Context, p Palette, rep agent.ContextReport, styles map[string]ctxCategoryStyle) {
	bentoWeight := func(tok int) float32 {
		if tok <= 0 {
			return 0
		}
		w := math.Pow(float64(tok), 0.58)
		if w < 10 {
			w = 10
		}
		return float32(w)
	}

	renderTile := func(catID, shortTitle string, tok int, grow float32, minW float32) {
		st := styles[catID]
		isFiltered := a.ContextFilterCat == catID
		borderCol := st.TileLine
		if isFiltered {
			borderCol = st.Dot
		}
		box := ui.Column(c).Grow(grow).FillHeight().Padding(7, 9).Radius(8).
			Background(st.TileBg).Border(1, borderCol).Justify(ui.SpaceBetween).Clip().Cursor(ui.CursorPointer).
			Tooltip(a.tl(fmt.Sprintf("%s: %s tokens", shortTitle, formatIntCommas(tok)), fmt.Sprintf("%s: %s token", shortTitle, formatIntCommas(tok))))
		if minW > 0 {
			box.MinWidth(minW)
		}
		box.Children(func() {
			ui.Text(c, shortTitle).FontSize(11).FontWeight(600).TextColor(st.TileText).SingleLine()
			ui.Text(c, formatCompactTokensUpper(tok)).FontFeatures("tnum").Font(monoFont).FontSize(10).TextColor(st.TileText).Opacity(0.86).SingleLine()
		})
		if box.Clicked() {
			if a.ContextFilterCat == catID {
				a.ContextFilterCat = "all"
			} else {
				a.ContextFilterCat = catID
			}
		}
	}

	renderStackedCol := func(topCat, topTitle string, topTok int, botCat, botTitle string, botTok int, colGrow, minW float32) {
		if topTok <= 0 && botTok <= 0 {
			return
		}
		if topTok > 0 && botTok <= 0 {
			renderTile(topCat, topTitle, topTok, colGrow, minW)
			return
		}
		if botTok > 0 && topTok <= 0 {
			renderTile(botCat, botTitle, botTok, colGrow, minW)
			return
		}
		ui.Column(c).Grow(colGrow).MinWidth(minW).FillHeight().Gap(5).Children(func() {
			for _, item := range []struct {
				cat   string
				title string
				tok   int
			}{
				{topCat, topTitle, topTok},
				{botCat, botTitle, botTok},
			} {
				it := item
				st := styles[it.cat]
				borderCol := st.TileLine
				if a.ContextFilterCat == it.cat {
					borderCol = st.Dot
				}
				vGrow := float32(max(1, it.tok))
				// Keep stacked card heights balanced between 38% and 62% so both 2-line tiles fit comfortably!
				otherTok := topTok
				if it.cat == topCat {
					otherTok = botTok
				}
				if float64(it.tok) > float64(otherTok)*1.6 {
					vGrow = float32(otherTok) * 1.6
				}
				tile := ui.Column(c).Grow(vGrow).MinHeight(52).FillWidth().Padding(6, 9).Radius(8).
					Background(st.TileBg).Border(1, borderCol).Justify(ui.SpaceBetween).Clip().Cursor(ui.CursorPointer).
					Tooltip(a.tl(fmt.Sprintf("%s: %s tokens", it.title, formatIntCommas(it.tok)), fmt.Sprintf("%s: %s token", it.title, formatIntCommas(it.tok))))
				tile.Children(func() {
					ui.Text(c, it.title).FontSize(10.5).FontWeight(600).TextColor(st.TileText).SingleLine()
					ui.Text(c, formatCompactTokensUpper(it.tok)).FontFeatures("tnum").Font(monoFont).FontSize(9.5).TextColor(st.TileText).Opacity(0.86).SingleLine()
				})
				if tile.Clicked() {
					if a.ContextFilterCat == it.cat {
						a.ContextFilterCat = "all"
					} else {
						a.ContextFilterCat = it.cat
					}
				}
			}
		})
	}

	sysTok := rep.ByCategory["system"]
	toolsTok := rep.ByCategory["tools"] + rep.ByCategory["skills"]
	imgTok := rep.ByCategory["images"]
	fileTok := rep.ByCategory["files"]
	resTok := rep.ByCategory["tool_results"]
	convTok := rep.ByCategory["conversation"]

	var totalActiveGrow float32
	wOverhead := bentoWeight(sysTok + toolsTok)
	totalActiveGrow += wOverhead
	wAttach := bentoWeight(imgTok + fileTok)
	totalActiveGrow += wAttach
	wRes := bentoWeight(resTok)
	totalActiveGrow += wRes
	wConv := bentoWeight(convTok)
	totalActiveGrow += wConv
	if totalActiveGrow < 10 {
		totalActiveGrow = 20
	}

	freePct := 100 - int(math.Round(rep.UsedPct))
	if freePct < 0 {
		freePct = 0
	}

	ui.Row(c).FillWidth().Height(124).Gap(5).Children(func() {
		// 1. Stacked System + Tools Bento Column
		renderStackedCol(
			"system", a.tr("System", "系统提示"), sysTok,
			"tools", a.tr("Tools", "工具声明"), toolsTok,
			wOverhead, 74,
		)

		// 2. Stacked Images + @Files Bento Column (when present)
		if imgTok > 0 || fileTok > 0 {
			renderStackedCol(
				"images", a.tr("Images", "图片视觉"), imgTok,
				"files", a.tr("Files", "引用文件"), fileTok,
				wAttach, 76,
			)
		}

		// 3. Proportional Tool Results Card
		if resTok > 0 {
			renderTile("tool_results", a.tr("Tool results", "工具输出"), resTok, wRes, 94)
		}

		// 4. Proportional Conversation Card
		if convTok > 0 {
			renderTile("conversation", a.tr("Conversation", "对话历史"), convTok, wConv, 94)
		}

		// 5. Diagonal-Hatched "Free space" Tile on the right
		if rep.FreeTokens > 0 {
			hatchLine := ui.RGBA(140, 145, 160, 0.16)
			if p.Dark {
				hatchLine = ui.RGBA(255, 255, 255, 0.07)
			}
			freeGrow := totalActiveGrow * 0.30
			if rep.UsedTokens == 0 {
				freeGrow = totalActiveGrow
			}
			freeBox := ui.Column(c).Grow(freeGrow).MinWidth(84).FillHeight().
				Padding(7, 9).Radius(8).Background(p.Canvas).Border(1, p.Border).Justify(ui.SpaceBetween).Clip().
				Draw(func(painter *ui.Painter, r ui.Rect) {
					painter.Clip(r, 8, func() {
						step := float32(9)
						for offset := -r.H; offset < r.W+r.H; offset += step {
							var path ui.Path
							path.MoveTo(r.X+offset, r.Y+r.H)
							path.LineTo(r.X+offset+r.H, r.Y)
							painter.StrokePath(&path, 1.0, hatchLine)
						}
					})
				})
			freeBox.Children(func() {
				ui.Text(c, a.tr("Free space", "剩余空间")).FontSize(11).FontWeight(500).TextColor(p.MutedForeground).SingleLine()
				ui.Text(c, fmt.Sprintf("%s · %d%%", formatCompactTokensUpper(rep.FreeTokens), freePct)).
					FontFeatures("tnum").Font(monoFont).FontSize(10).TextColor(p.Faint).SingleLine()
			})
			if strings.TrimSpace(a.ContextFilterCat) != "all" && freeBox.Clicked() {
				a.ContextFilterCat = "all"
			}
		}
	})
}
