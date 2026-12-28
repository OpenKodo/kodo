package agent

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/OpenKodo/kodo/internal/gateway"
	"github.com/OpenKodo/kodo/internal/tools"
)

const prunedToolPlaceholder = "[Tool output pruned from context by user]"

// ContextItem represents one inspectable and optionally prunable slice of a session's context window.
type ContextItem struct {
	ID        string
	Category  string // "system" | "tools" | "skills" | "images" | "files" | "tool_results" | "conversation"
	Title     string
	Badge     string // "system" | "schema" | "skill" | "image" | "file" | "result" | "turn"
	Preview   string
	Tokens    int
	Count     int
	Removable bool

	// Surgical pruning coordinates
	MsgIdx   int
	PartIdx  int
	TurnIdx  int
	FileRel  string
	ToolName string
}

// ContextReport provides the complete context window breakdown and surgical deletion model.
type ContextReport struct {
	UsedTokens     int
	WindowTokens   int
	FreeTokens     int
	UsedPct        float64
	Health         string // "HEALTHY" | "ELEVATED" | "CRITICAL"
	HeadroomReqs   int
	CacheHitPct    float64
	CachedTokens   int
	NewTokens      int
	ByCategory     map[string]int
	ImageTokens    int
	ImageCount     int
	LargeToolCount int
	Items          []ContextItem
}

func estimateTextTokens(s string) int {
	if s == "" {
		return 0
	}
	// ~3.6 UTF-8 bytes per token across mixed code + English/CJK prose
	n := (len(s)*10 + 35) / 36
	if n < 1 {
		return 1
	}
	return n
}

func estimateImagePartTokens(dataURI string) int {
	// Vision encoders tokenize images into tiles (typically ~1,200 - 4,800 tokens depending on resolution/bytes).
	// Estimate deterministically from payload size with realistic floor/ceiling so UI reflects heavy vision cost!
	b64Len := len(dataURI)
	if b64Len <= 0 {
		return 1200
	}
	est := 1024 + b64Len/140
	if est < 1280 {
		est = 1280
	}
	if est > 16384 {
		est = 16384
	}
	return est
}

const attachedWorkspaceMarker = "[Attached Workspace Context]"

// InspectThreadContext builds a real-time breakdown of everything occupying the active context window.
func (e *Engine) InspectThreadContext(threadID string) ContextReport {
	e.mu.RLock()
	defer e.mu.RUnlock()

	var t *Thread
	for _, cand := range e.Threads {
		if cand.ID == threadID {
			t = cand
			break
		}
	}
	if t == nil {
		t = e.activeThreadLocked()
	}

	winTok := 128000
	if t != nil {
		winTok = t.ContextWindowSize(e.Config)
	}
	rep := ContextReport{
		WindowTokens: winTok,
		Health:       "HEALTHY",
		ByCategory: map[string]int{
			"system":       0,
			"tools":        0,
			"skills":       0,
			"images":       0,
			"files":        0,
			"tool_results": 0,
			"conversation": 0,
		},
	}
	if t == nil {
		rep.FreeTokens = winTok
		return rep
	}

	// 1. Active Tool Schemas (`tools` category)
	allDefs := tools.Definitions()
	if e.MCP != nil {
		allDefs = append(allDefs, e.MCP.ToolDefinitions()...)
	}
	enabledToolCount := 0
	toolSchemaTokens := 0
	for _, d := range allDefs {
		if e.DisabledTools[d.Function.Name] {
			continue
		}
		enabledToolCount++
		raw, _ := json.Marshal(d)
		toolSchemaTokens += estimateTextTokens(string(raw))
	}
	if toolSchemaTokens > 0 {
		rep.ByCategory["tools"] = toolSchemaTokens
		rep.Items = append(rep.Items, ContextItem{
			ID:        "tools:schemas",
			Category:  "tools",
			Title:     fmt.Sprintf("Active Tool Schemas (%d)", enabledToolCount),
			Badge:     "schema",
			Preview:   "JSON function declarations sent with each agent turn",
			Tokens:    toolSchemaTokens,
			Count:     enabledToolCount,
			Removable: false,
		})
	}

	// 2. Active Skills Frontmatter (`skills` category)
	if len(e.Skills) > 0 {
		skillTok := 0
		for _, sk := range e.Skills {
			skillTok += estimateTextTokens(sk.Name + " " + sk.Description + " " + sk.Path)
		}
		if skillTok > 0 {
			rep.ByCategory["skills"] = skillTok
			rep.Items = append(rep.Items, ContextItem{
				ID:        "skills:catalog",
				Category:  "skills",
				Title:     fmt.Sprintf("Discovered Skills (%d)", len(e.Skills)),
				Badge:     "skill",
				Preview:   "On-demand SKILL.md index available via read_skill",
				Tokens:    skillTok,
				Count:     len(e.Skills),
				Removable: false,
			})
		}
	}

	// Build a lookup from user message index -> Turn index & Attachment names
	userMsgToTurn := map[int]int{}
	for ti, tr := range t.Turns {
		if tr.PreMessageCount >= 0 && tr.PreMessageCount < len(t.Messages) {
			userMsgToTurn[tr.PreMessageCount] = ti
		}
	}
	callIDToName := map[string]string{}
	callIDToTarget := map[string]string{}
	for _, m := range t.Messages {
		for _, tc := range m.ToolCalls {
			callIDToName[tc.ID] = tc.Function.Name
			callIDToTarget[tc.ID] = summarizeArgs(tc.Function.Arguments)
		}
	}

	// 3. Walk t.Messages in exact wire order
	curTurnIdx := -1
	imgOrdinal := 0
	for mi, m := range t.Messages {
		if ti, ok := userMsgToTurn[mi]; ok {
			curTurnIdx = ti
		}
		switch m.Role {
		case "system":
			tok := estimateTextTokens(m.Content)
			rep.ByCategory["system"] += tok
			rep.Items = append(rep.Items, ContextItem{
				ID:        fmt.Sprintf("sys:%d", mi),
				Category:  "system",
				Title:     "Frozen System Prompt",
				Badge:     "system",
				Preview:   truncateOneLineCtx(m.Content, 80),
				Tokens:    tok,
				Removable: false,
				MsgIdx:    mi,
			})

		case "user":
			textBody := m.Content
			if len(m.Parts) > 0 {
				var tb strings.Builder
				localImgIdx := 0
				for pi, pt := range m.Parts {
					if pt.Type == "image_url" && pt.ImageURL != nil && pt.ImageURL.URL != "" {
						imgOrdinal++
						imgTok := estimateImagePartTokens(pt.ImageURL.URL)
						imgName := fmt.Sprintf("Image #%d", imgOrdinal)
						if curTurnIdx >= 0 && curTurnIdx < len(t.Turns) {
							var turnImgs []Attachment
							for _, att := range t.Turns[curTurnIdx].Attachments {
								if att.IsImage {
									turnImgs = append(turnImgs, att)
								}
							}
							if localImgIdx < len(turnImgs) && turnImgs[localImgIdx].Name != "" {
								imgName = "Image · " + turnImgs[localImgIdx].Name
							}
						}
						localImgIdx++
						turnSuffix := ""
						if curTurnIdx >= 0 {
							turnSuffix = fmt.Sprintf("Turn #%d", curTurnIdx+1)
						}
						rep.ByCategory["images"] += imgTok
						rep.ImageTokens += imgTok
						rep.ImageCount++
						rep.Items = append(rep.Items, ContextItem{
							ID:        fmt.Sprintf("img:%d:%d", mi, pi),
							Category:  "images",
							Title:     imgName,
							Badge:     "image",
							Preview:   turnSuffix,
							Tokens:    imgTok,
							Removable: true,
							MsgIdx:    mi,
							PartIdx:   pi,
							TurnIdx:   curTurnIdx,
						})
					} else if pt.Type == "text" {
						tb.WriteString(pt.Text)
					}
				}
				if tb.Len() > 0 {
					textBody = tb.String()
				}
			}

			// Split out [Attached Workspace Context] file sections if present so user can prune individual @files!
			if markerIdx := strings.Index(textBody, attachedWorkspaceMarker); markerIdx >= 0 {
				userProse := strings.TrimSpace(textBody[:markerIdx])
				attachedBlock := textBody[markerIdx+len(attachedWorkspaceMarker):]
				for _, sec := range splitAttachedSections(attachedBlock) {
					fTok := estimateTextTokens(sec.body)
					rep.ByCategory["files"] += fTok
					rep.Items = append(rep.Items, ContextItem{
						ID:        fmt.Sprintf("file:%d:%s", mi, sec.header),
						Category:  "files",
						Title:     "@file · " + sec.header,
						Badge:     "file",
						Preview:   truncateOneLineCtx(sec.body, 72),
						Tokens:    fTok,
						Removable: true,
						MsgIdx:    mi,
						TurnIdx:   curTurnIdx,
						FileRel:   sec.header,
					})
				}
				textBody = userProse
			}

			if strings.TrimSpace(textBody) != "" {
				uTok := estimateTextTokens(textBody)
				rep.ByCategory["conversation"] += uTok
				lbl := fmt.Sprintf("User Message #%d", mi)
				if curTurnIdx >= 0 {
					lbl = fmt.Sprintf("Turn #%d · %s", curTurnIdx+1, truncateOneLineCtx(textBody, 44))
				}
				rep.Items = append(rep.Items, ContextItem{
					ID:        fmt.Sprintf("turn:%d:%d", curTurnIdx, mi),
					Category:  "conversation",
					Title:     lbl,
					Badge:     "turn",
					Preview:   truncateOneLineCtx(textBody, 80),
					Tokens:    uTok,
					Removable: curTurnIdx >= 0 && len(t.Turns) > 1,
					MsgIdx:    mi,
					TurnIdx:   curTurnIdx,
				})
			}

		case "assistant":
			raw := m.Content
			for _, tc := range m.ToolCalls {
				raw += " " + tc.Function.Name + " " + tc.Function.Arguments
			}
			aTok := estimateTextTokens(raw)
			if aTok > 0 {
				rep.ByCategory["conversation"] += aTok
				title := "Assistant Reply"
				if strings.HasPrefix(m.Content, "[Compacted Prior Context]") {
					title = "Compacted History Summary"
				} else if len(m.ToolCalls) > 0 {
					if curTurnIdx >= 0 {
						title = fmt.Sprintf("Turn #%d · Tool Step (%s)", curTurnIdx+1, m.ToolCalls[0].Function.Name)
					} else {
						title = fmt.Sprintf("Tool Step (%s)", m.ToolCalls[0].Function.Name)
					}
				} else if curTurnIdx >= 0 {
					title = fmt.Sprintf("Turn #%d Reply", curTurnIdx+1)
				}
				rep.Items = append(rep.Items, ContextItem{
					ID:        fmt.Sprintf("asst:%d", mi),
					Category:  "conversation",
					Title:     title,
					Badge:     "turn",
					Preview:   truncateOneLineCtx(firstNonEmptyStr(m.Content, raw), 76),
					Tokens:    aTok,
					Removable: false,
					MsgIdx:    mi,
					TurnIdx:   curTurnIdx,
				})
			}

		case "tool":
			if strings.TrimSpace(m.Content) == "" || m.Content == prunedToolPlaceholder {
				continue
			}
			tTok := estimateTextTokens(m.Content)
			rep.ByCategory["tool_results"] += tTok
			if tTok >= 350 {
				rep.LargeToolCount++
			}
			tName := firstNonEmptyStr(m.Name, callIDToName[m.ToolCallID])
			if tName == "" {
				tName = "tool_output"
			}
			target := callIDToTarget[m.ToolCallID]
			title := tName
			if target != "" {
				title = tName + " · " + truncateOneLineCtx(target, 38)
			}
			rep.Items = append(rep.Items, ContextItem{
				ID:        fmt.Sprintf("toolres:%d", mi),
				Category:  "tool_results",
				Title:     title,
				Badge:     "result",
				Preview:   truncateOneLineCtx(m.Content, 76),
				Tokens:    tTok,
				Removable: true,
				MsgIdx:    mi,
				TurnIdx:   curTurnIdx,
				ToolName:  tName,
			})
		}
	}

	rawTotal := 0
	for _, v := range rep.ByCategory {
		rawTotal += v
	}
	rep.UsedTokens = rawTotal
	rep.FreeTokens = max(0, rep.WindowTokens-rep.UsedTokens)
	if rep.WindowTokens > 0 {
		rep.UsedPct = float64(rep.UsedTokens) / float64(rep.WindowTokens) * 100
	}
	switch {
	case rep.UsedPct >= 85:
		rep.Health = "CRITICAL"
	case rep.UsedPct >= 70:
		rep.Health = "ELEVATED"
	default:
		rep.Health = "HEALTHY"
	}

	avgStepGrowth := 1800
	if len(t.Turns) > 0 && rep.UsedTokens > 1500 {
		avgStepGrowth = max(900, rep.UsedTokens/max(1, len(t.Turns)*2))
	}
	rep.HeadroomReqs = rep.FreeTokens / max(500, avgStepGrowth)

	// KV Prefix Cache metrics
	rep.CacheHitPct = t.CacheHitRate()
	if n := len(t.Turns); n > 0 && t.Turns[n-1].PromptTokens > 0 {
		last := t.Turns[n-1]
		if last.PromptTokens > 0 {
			rep.CacheHitPct = float64(last.CachedTokens) / float64(last.PromptTokens) * 100
		}
	}
	if rep.CacheHitPct > 0 {
		rep.CachedTokens = int(float64(rep.UsedTokens) * (rep.CacheHitPct / 100.0))
		if rep.CachedTokens > rep.UsedTokens {
			rep.CachedTokens = rep.UsedTokens
		}
	} else if len(t.Turns) == 0 {
		// Frozen system prompt + tools are sticky-cached after Turn 1
		rep.CachedTokens = 0
	}
	rep.NewTokens = max(0, rep.UsedTokens-rep.CachedTokens)

	// Sort items descending by token footprint
	sort.SliceStable(rep.Items, func(i, j int) bool {
		return rep.Items[i].Tokens > rep.Items[j].Tokens
	})

	return rep
}

type attachedSection struct {
	header string
	body   string
}

func splitAttachedSections(block string) []attachedSection {
	var out []attachedSection
	lines := strings.Split(block, "\n")
	curHeader := ""
	var buf strings.Builder
	flush := func() {
		if curHeader != "" {
			out = append(out, attachedSection{header: curHeader, body: strings.TrimSpace(buf.String())})
		}
		buf.Reset()
	}
	for _, l := range lines {
		trimmed := strings.TrimSpace(l)
		if strings.HasPrefix(trimmed, "--- ") && strings.HasSuffix(trimmed, " ---") && len(trimmed) > 8 {
			flush()
			curHeader = strings.TrimSpace(trimmed[4 : len(trimmed)-4])
			continue
		}
		if curHeader != "" {
			buf.WriteString(l)
			buf.WriteByte('\n')
		}
	}
	flush()
	return out
}

func removeAttachedSectionFromText(content, targetHeader string) string {
	markerIdx := strings.Index(content, attachedWorkspaceMarker)
	if markerIdx < 0 {
		return content
	}
	prefix := strings.TrimSpace(content[:markerIdx])
	secs := splitAttachedSections(content[markerIdx+len(attachedWorkspaceMarker):])
	var kept []attachedSection
	for _, s := range secs {
		if s.header != targetHeader {
			kept = append(kept, s)
		}
	}
	if len(kept) == 0 {
		return prefix
	}
	var b strings.Builder
	b.WriteString(prefix)
	b.WriteString("\n\n" + attachedWorkspaceMarker + "\n")
	for _, s := range kept {
		fmt.Fprintf(&b, "\n--- %s ---\n%s\n", s.header, s.body)
	}
	return b.String()
}

// PruneContextItem surgically removes a single image, @file block, tool result, or historical turn from context!
func (e *Engine) PruneContextItem(threadID, itemID string) (int, string) {
	rep := e.InspectThreadContext(threadID)
	var target *ContextItem
	for i := range rep.Items {
		if rep.Items[i].ID == itemID {
			target = &rep.Items[i]
			break
		}
	}
	if target == nil || !target.Removable {
		return 0, ""
	}

	e.mu.Lock()
	var t *Thread
	for _, cand := range e.Threads {
		if cand.ID == threadID {
			t = cand
			break
		}
	}
	if t == nil || target.MsgIdx < 0 || target.MsgIdx >= len(t.Messages) {
		e.mu.Unlock()
		return 0, ""
	}

	freed := target.Tokens
	summary := target.Title

	switch {
	case strings.HasPrefix(itemID, "img:"):
		msg := &t.Messages[target.MsgIdx]
		if target.PartIdx >= 0 && target.PartIdx < len(msg.Parts) {
			msg.Parts = append(msg.Parts[:target.PartIdx], msg.Parts[target.PartIdx+1:]...)
			// If no image_url parts remain, collapse Parts back to plain text Content
			hasImg := false
			for _, pt := range msg.Parts {
				if pt.Type == "image_url" {
					hasImg = true
					break
				}
			}
			if !hasImg {
				msg.Parts = nil
			}
		}
		// Also prune matching image attachment pill from the turn display
		if target.TurnIdx >= 0 && target.TurnIdx < len(t.Turns) {
			tr := t.Turns[target.TurnIdx]
			removedName := strings.TrimPrefix(target.Title, "Image · ")
			for ai := range tr.Attachments {
				if tr.Attachments[ai].IsImage && (tr.Attachments[ai].Name == removedName || len(tr.Attachments) == 1) {
					tr.Attachments = append(tr.Attachments[:ai], tr.Attachments[ai+1:]...)
					break
				}
			}
		}

	case strings.HasPrefix(itemID, "file:"):
		msg := &t.Messages[target.MsgIdx]
		msg.Content = removeAttachedSectionFromText(msg.Content, target.FileRel)
		for pi := range msg.Parts {
			if msg.Parts[pi].Type == "text" {
				msg.Parts[pi].Text = removeAttachedSectionFromText(msg.Parts[pi].Text, target.FileRel)
			}
		}
		if target.TurnIdx >= 0 && target.TurnIdx < len(t.Turns) {
			tr := t.Turns[target.TurnIdx]
			for fi, f := range tr.AttachedFiles {
				if f == target.FileRel || filepath.Base(f) == target.FileRel {
					tr.AttachedFiles = append(tr.AttachedFiles[:fi], tr.AttachedFiles[fi+1:]...)
					break
				}
			}
		}

	case strings.HasPrefix(itemID, "toolres:"):
		// Replace tool output payload with a 7-token placeholder while preserving ToolCallID wire validity!
		t.Messages[target.MsgIdx].Content = prunedToolPlaceholder

	case strings.HasPrefix(itemID, "turn:"):
		if target.TurnIdx >= 0 && target.TurnIdx < len(t.Turns) && len(t.Turns) > 1 {
			startMsg := t.Turns[target.TurnIdx].PreMessageCount
			endMsg := len(t.Messages)
			if target.TurnIdx+1 < len(t.Turns) && t.Turns[target.TurnIdx+1].PreMessageCount > startMsg {
				endMsg = t.Turns[target.TurnIdx+1].PreMessageCount
			}
			if startMsg >= 1 && startMsg < endMsg && endMsg <= len(t.Messages) {
				dropped := endMsg - startMsg
				t.Messages = append(t.Messages[:startMsg], t.Messages[endMsg:]...)
				t.Turns = append(t.Turns[:target.TurnIdx], t.Turns[target.TurnIdx+1:]...)
				for i := target.TurnIdx; i < len(t.Turns); i++ {
					t.Turns[i].PreMessageCount = max(1, t.Turns[i].PreMessageCount-dropped)
				}
			}
		}
	}

	t.LastNotice = e.msg(fmt.Sprintf("Pruned %s (-%d tokens)", summary, freed), fmt.Sprintf("%s kaldırıldı (-%d token)", summary, freed))
	e.persistLocked()
	e.mu.Unlock()
	e.notify()
	return freed, summary
}

// PruneAllContextImages removes all base64 image payloads across the session's message history in 1 click.
func (e *Engine) PruneAllContextImages(threadID string) int {
	e.mu.Lock()
	var t *Thread
	for _, cand := range e.Threads {
		if cand.ID == threadID {
			t = cand
			break
		}
	}
	if t == nil {
		e.mu.Unlock()
		return 0
	}
	freed := 0
	removedCount := 0
	for mi := range t.Messages {
		if len(t.Messages[mi].Parts) == 0 {
			continue
		}
		var kept []gateway.ContentPart
		for _, pt := range t.Messages[mi].Parts {
			if pt.Type == "image_url" && pt.ImageURL != nil {
				freed += estimateImagePartTokens(pt.ImageURL.URL)
				removedCount++
				continue
			}
			kept = append(kept, pt)
		}
		if len(kept) <= 1 {
			t.Messages[mi].Parts = nil
		} else {
			t.Messages[mi].Parts = kept
		}
	}
	for _, tr := range t.Turns {
		var nonImg []Attachment
		for _, att := range tr.Attachments {
			if !att.IsImage {
				nonImg = append(nonImg, att)
			}
		}
		tr.Attachments = nonImg
	}
	if removedCount > 0 {
		t.LastNotice = e.msg(fmt.Sprintf("Removed %d image(s) from context (-%d tokens)", removedCount, freed), fmt.Sprintf("Bağlamdan %d görsel kaldırıldı (-%d token)", removedCount, freed))
		e.persistLocked()
	}
	e.mu.Unlock()
	if removedCount > 0 {
		e.notify()
	}
	return freed
}

// PruneLargeToolOutputs trims tool outputs > 350 tokens across the session while keeping tool_call_id protocol intact.
func (e *Engine) PruneLargeToolOutputs(threadID string) int {
	e.mu.Lock()
	var t *Thread
	for _, cand := range e.Threads {
		if cand.ID == threadID {
			t = cand
			break
		}
	}
	if t == nil {
		e.mu.Unlock()
		return 0
	}
	freed := 0
	count := 0
	for mi := range t.Messages {
		if t.Messages[mi].Role != "tool" || t.Messages[mi].Content == prunedToolPlaceholder {
			continue
		}
		tok := estimateTextTokens(t.Messages[mi].Content)
		if tok >= 350 {
			t.Messages[mi].Content = prunedToolPlaceholder
			freed += tok
			count++
		}
	}
	if count > 0 {
		t.LastNotice = e.msg(fmt.Sprintf("Pruned %d large tool output(s) (-%d tokens)", count, freed), fmt.Sprintf("%d büyük araç çıktısı kısaltıldı (-%d token)", count, freed))
		e.persistLocked()
	}
	e.mu.Unlock()
	if count > 0 {
		e.notify()
	}
	return freed
}

func truncateOneLineCtx(s string, maxRunes int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}

func firstNonEmptyStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
