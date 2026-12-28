package kodoui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/OpenKodo/kodo/internal/agent"
	"github.com/OpenKodo/kodo/internal/config"
	"github.com/OpenKodo/kodo/internal/gateway"
	"github.com/OpenKodo/kodo/internal/store"
	"github.com/OpenKodo/kodo/internal/tools"
	"github.com/OpenKodo/kodo/internal/worktree"
	"github.com/egoist/mygo/ui"
)

func seedBenchmarkThread(th *agent.Thread, turnCount int) {
	th.Turns = nil
	th.Messages = []gateway.Message{
		{Role: "system", Content: "You are Kodo, OpenKodo's native GPU AI coding agent."},
	}
	sampleCode := "```go\nfunc ProcessBatch(ctx context.Context, items []Item) (int, error) {\n\tvar processed int\n\tfor _, it := range items {\n\t\tif err := ctx.Err(); err != nil {\n\t\t\treturn processed, err\n\t\t}\n\t\tprocessed += it.Weight\n\t}\n\treturn processed, nil\n}\n```"
	for i := 1; i <= turnCount; i++ {
		prompt := fmt.Sprintf("Turn %d: Inspect batch pipeline throughput and verify allocation profile in `internal/pipeline/worker_%d.go`.", i, i)
		reply := fmt.Sprintf("### Turn %d Verification\n\nChecked `worker_%d.go` and eliminated slice re-allocation inside the hot loop:\n\n- Reduced heap allocations by **68%%** (`0 allocs/op` on fast path)\n- Preserved deterministic cancellation via `ctx.Err()`\n\n%s", i, i, sampleCode)
		th.Turns = append(th.Turns, &agent.Turn{
			UserPrompt:    prompt,
			ReasoningText: "1. Read target worker loop.\n2. Pre-size destination buffer.\n3. Verify with unit tests.",
			AssistantText: reply,
			Model:         "kodo-coder",
			TierLabel:     "Kodo Coder",
			PromptTokens:  18000 + i*1400,
			CachedTokens:  16800 + i*1300,
			OutputTokens:  320,
			TTFT:          185 * time.Millisecond,
			Latency:       1950 * time.Millisecond,
			LiveTPS:       112.4,
			Traces: []agent.TraceItem{
				{Verb: "Read", Target: fmt.Sprintf("internal/pipeline/worker_%d.go", i), Meta: "lines 1-140", Output: "Read lines 1-140"},
				{Verb: "Ran", Target: "go test ./internal/pipeline", Meta: "exit 0", Output: "ok  internal/pipeline 0.12s"},
			},
		})
		th.Messages = append(th.Messages,
			gateway.Message{Role: "user", Content: prompt},
			gateway.Message{Role: "assistant", Content: reply},
		)
	}
}

// BenchmarkColdEngineAndAppInit measures full cold initialization of Config + Agent Engine + GPU App + first 1440x900 frame.
func BenchmarkColdEngineAndAppInit(b *testing.B) {
	tmpHome := b.TempDir()
	b.Setenv("HOME", tmpHome)
	b.ReportAllocs()

	var totalNs int64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cfg := config.Default()
		cfg.Workspace = tmpHome
		engine := agent.NewEngine(cfg, nil)
		engine.Store = &store.SessionStore{Path: filepath.Join(tmpHome, "sessions.json")}
		app := NewApp(engine)
		tt := ui.NewTester(app.Render, 1440, 900)
		tt.Frame()
		engine.CloseAll()
	}
	b.StopTimer()
	totalNs = b.Elapsed().Nanoseconds()
	if b.N > 0 {
		b.ReportMetric(float64(totalNs)/float64(b.N)/1e6, "cold_init_ms")
	}

	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	b.ReportMetric(float64(ms.HeapAlloc)/(1024*1024), "live_heap_mb")
}

// BenchmarkGPUFrame_MultiTurnChat measures 1 full immediate-mode layout + draw pass of a 12-turn coding conversation at 1440x900.
func BenchmarkGPUFrame_MultiTurnChat(b *testing.B) {
	tmpHome := b.TempDir()
	b.Setenv("HOME", tmpHome)
	cfg := config.Default()
	cfg.Workspace = tmpHome
	engine := agent.NewEngine(cfg, nil)
	defer engine.CloseAll()
	seedBenchmarkThread(engine.ActiveThread(), 12)

	app := NewApp(engine)
	tt := ui.NewTester(app.Render, 1440, 900)
	tt.Frame() // warm font shaper & layout cache

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
	b.StopTimer()
	if b.N > 0 {
		usPerFrame := float64(b.Elapsed().Microseconds()) / float64(b.N)
		b.ReportMetric(usPerFrame, "frame_us")
		b.ReportMetric((usPerFrame/8333.33)*100.0, "budget_120hz_pct")
	}
}

// BenchmarkGPUFrame_ThreePaneSideBySideDiff measures 3-pane Sidebar + Chat + Side-by-Side Git Diff rendering at 1440x900.
func BenchmarkGPUFrame_ThreePaneSideBySideDiff(b *testing.B) {
	tmpHome := b.TempDir()
	b.Setenv("HOME", tmpHome)
	ws := b.TempDir()
	_ = runTestGit(ws, "init")
	_ = runTestGit(ws, "config", "user.email", "bench@example.com")
	_ = runTestGit(ws, "config", "user.name", "Kodo Bench")
	for f := 0; f < 4; f++ {
		var orig strings.Builder
		orig.WriteString("package service\n\n")
		for line := 1; line <= 60; line++ {
			fmt.Fprintf(&orig, "func Handler%d_%d() int { return %d }\n", f, line, line)
		}
		_ = os.WriteFile(filepath.Join(ws, fmt.Sprintf("handler_%d.go", f)), []byte(orig.String()), 0o644)
	}
	_ = runTestGit(ws, "add", ".")
	_ = runTestGit(ws, "commit", "-m", "baseline")
	for f := 0; f < 4; f++ {
		var mod strings.Builder
		mod.WriteString("package service\n\n")
		for line := 1; line <= 60; line++ {
			if line%7 == 0 {
				fmt.Fprintf(&mod, "func Handler%d_%d() int { return %d * 2 // optimized }\n", f, line, line)
			} else {
				fmt.Fprintf(&mod, "func Handler%d_%d() int { return %d }\n", f, line, line)
			}
		}
		_ = os.WriteFile(filepath.Join(ws, fmt.Sprintf("handler_%d.go", f)), []byte(mod.String()), 0o644)
	}

	cfg := config.Default()
	cfg.Workspace = ws
	engine := agent.NewEngine(cfg, nil)
	defer engine.CloseAll()
	th := engine.ActiveThread()
	th.Workspace = ws
	seedBenchmarkThread(th, 8)
	engine.RefreshThreadDiff(th.ID)

	app := NewApp(engine)
	app.OpenDock(DockChanges)
	tt := ui.NewTester(app.Render, 1440, 900)
	tt.Frame()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
	b.StopTimer()
	if b.N > 0 {
		usPerFrame := float64(b.Elapsed().Microseconds()) / float64(b.N)
		b.ReportMetric(usPerFrame, "frame_us")
		b.ReportMetric((usPerFrame/8333.33)*100.0, "budget_120hz_pct")
	}
}

// BenchmarkGPUFrame_ContextInspectorTreemap measures 3-pane Sidebar + Chat + 2D Bento Context Treemap rendering at 1440x900.
func BenchmarkGPUFrame_ContextInspectorTreemap(b *testing.B) {
	tmpHome := b.TempDir()
	b.Setenv("HOME", tmpHome)
	cfg := config.Default()
	cfg.Workspace = tmpHome
	engine := agent.NewEngine(cfg, nil)
	defer engine.CloseAll()
	th := engine.ActiveThread()
	seedBenchmarkThread(th, 10)
	fakeImg := "data:image/png;base64," + strings.Repeat("A", 12000)
	th.Messages = append(th.Messages, gateway.Message{
		Role: "user",
		Parts: []gateway.ContentPart{
			{Type: "text", Text: "Inspect layout screenshot\n\n[Attached Workspace Context]\n--- internal/ui/app.go ---\n" + strings.Repeat("func Render() {}\n", 90)},
			{Type: "image_url", ImageURL: &gateway.ImageURL{URL: fakeImg}},
		},
	})

	app := NewApp(engine)
	app.OpenDock(DockContext)
	tt := ui.NewTester(app.Render, 1440, 900)
	tt.Frame()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
	b.StopTimer()
	if b.N > 0 {
		usPerFrame := float64(b.Elapsed().Microseconds()) / float64(b.N)
		b.ReportMetric(usPerFrame, "frame_us")
		b.ReportMetric((usPerFrame/8333.33)*100.0, "budget_120hz_pct")
	}
}

// BenchmarkStreamingMarkdown_100Deltas measures incremental streaming Markdown + auto-scroll across 100 live SSE token deltas.
func BenchmarkStreamingMarkdown_100Deltas(b *testing.B) {
	tmpHome := b.TempDir()
	b.Setenv("HOME", tmpHome)
	cfg := config.Default()
	cfg.Workspace = tmpHome
	engine := agent.NewEngine(cfg, nil)
	defer engine.CloseAll()
	th := engine.ActiveThread()
	seedBenchmarkThread(th, 4)

	app := NewApp(engine)
	tt := ui.NewTester(app.Render, 1440, 900)
	tt.Frame()

	deltas := []string{
		"### Streaming Analysis\n",
		"- Checking `ReadCache` line-range hash deduplication\n",
		"- Verifying **Metal 120Hz** layout pass budget\n",
		"```go\n",
		"func FastPath(x int) int {\n",
		"\treturn x * 2\n",
		"}\n",
		"```\n",
		"All verification checks passed with `0` regressions.\n\n",
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		liveTurn := &agent.Turn{
			UserPrompt: "Stream live benchmark verification",
			Model:      "kodo-coder",
			TierLabel:  "Kodo Coder",
		}
		th.Turns = append(th.Turns[:4], liveTurn)
		th.Status = agent.StatusWorking
		for step := 0; step < 100; step++ {
			liveTurn.AssistantText += deltas[step%len(deltas)]
			tt.Frame()
		}
		th.Status = agent.StatusDone
	}
	b.StopTimer()
	if b.N > 0 {
		usPerDelta := float64(b.Elapsed().Microseconds()) / float64(b.N*100)
		b.ReportMetric(usPerDelta, "us_per_delta")
	}
}

// BenchmarkTokenEfficiency_20TurnCodingSession compares a realistic 20-turn multi-file coding session:
// Standard uncached agent harness (60+ bloated MCP/built-in tool schemas + repeated full file reads + mutable system prompt)
// vs Kodo (compact tool schema + ReadCache unchanged file deduplication + frozen index-0 KV prefix cache).
func BenchmarkTokenEfficiency_20TurnCodingSession(b *testing.B) {
	ws := b.TempDir()
	fileNames := make([]string, 8)
	for i := 0; i < 8; i++ {
		name := fmt.Sprintf("module_%d.go", i)
		fileNames[i] = name
		var sb strings.Builder
		sb.WriteString("package core\n\n")
		for line := 1; line <= 180; line++ {
			fmt.Fprintf(&sb, "// Line %d documentation for deterministic service contract\nfunc ComputeStep%d_%d(v int) int { return v + %d }\n", line, i, line, line)
		}
		if err := os.WriteFile(filepath.Join(ws, name), []byte(sb.String()), 0o644); err != nil {
			b.Fatal(err)
		}
	}

	kodoSchemaBytes := 0
	for _, td := range tools.Definitions() {
		kodoSchemaBytes += len(td.Function.Name) + len(td.Function.Description) + 120
	}
	kodoFixedPrefixTok := 650 + kodoSchemaBytes/4 // Frozen system prompt + compact tool definitions (~1.2K tok)
	bloatedHarnessPrefixTok := 11500              // Typical multi-plugin IDE harness system prompt + 50-80 tool schemas (~11.5K tok)

	var naiveInputTok, kodoRawTok, kodoCachedTok, kodoDedupSaved int

	b.ReportAllocs()
	b.ResetTimer()
	for iter := 0; iter < b.N; iter++ {
		rc := tools.NewReadCache()
		naiveHistory := 0
		kodoHistory := 0
		naiveInputTok = 0
		kodoRawTok = 0
		kodoCachedTok = 0
		kodoDedupSaved = 0

		for turn := 0; turn < 20; turn++ {
			// Each turn inspects 2 workspace files (often re-checking shared interfaces/configs across turns)
			f1 := fileNames[turn%len(fileNames)]
			f2 := fileNames[(turn*3+1)%len(fileNames)]

			// Turn 7 and Turn 14 edit f1, invalidating ReadCache for f1 (proving cache coherence!)
			if turn == 7 || turn == 14 {
				_, _ = tools.Execute(context.Background(), ws, rc, "edit_file",
					fmt.Sprintf(`{"path":%q,"target":"return v + 1","replacement":"return v + 1 // turn-%d"}`, f1, turn))
			}

			for _, target := range []string{f1, f2} {
				// Naive harness: always reads full file bytes into message history
				rawBytes, _ := os.ReadFile(filepath.Join(ws, target))
				naiveHistory += len(rawBytes) / 4

				// Kodo: ReadCache deduplicates unchanged (path, startLine, endLine, mtime, size) reads
				res, err := tools.Execute(context.Background(), ws, rc, "read_file", fmt.Sprintf(`{"path":%q,"start_line":1,"end_line":200}`, target))
				if err != nil {
					b.Fatal(err)
				}
				kodoHistory += len(res.Output) / 4
				kodoDedupSaved += res.SavedTokens
			}

			// Add user prompt + assistant reply (~420 tokens/turn)
			naiveHistory += 420
			kodoHistory += 420

			turnNaivePrompt := bloatedHarnessPrefixTok + naiveHistory
			turnKodoPrompt := kodoFixedPrefixTok + kodoHistory

			naiveInputTok += turnNaivePrompt
			kodoRawTok += turnKodoPrompt
			if turn > 0 {
				// Frozen index-0 system prompt + prior append-only prefix hits KV cache (~92% of prior prefix)
				priorPrefix := turnKodoPrompt - 520
				if priorPrefix > 0 {
					kodoCachedTok += int(float64(priorPrefix) * 0.92)
				}
			}
		}
	}
	b.StopTimer()

	rawReductionPct := (1.0 - float64(kodoRawTok)/float64(naiveInputTok)) * 100.0
	cacheHitPct := 0.0
	if kodoRawTok > 0 {
		cacheHitPct = float64(kodoCachedTok) / float64(kodoRawTok) * 100.0
	}

	b.ReportMetric(float64(naiveInputTok), "naive_raw_tok")
	b.ReportMetric(float64(kodoRawTok), "kodo_raw_tok")
	b.ReportMetric(rawReductionPct, "raw_tok_saved_pct")
	b.ReportMetric(cacheHitPct, "kv_cache_hit_pct")
}

// BenchmarkSurgicalContextPruning_MultimodalSession benchmarks inspecting and surgically pruning
// 4 base64 screenshots + 6 verbose test outputs from a 12-turn session while preserving the index-0 KV prefix.
func BenchmarkSurgicalContextPruning_MultimodalSession(b *testing.B) {
	tmpHome := b.TempDir()
	b.Setenv("HOME", tmpHome)
	fakePNG := "data:image/png;base64," + strings.Repeat("iVBORw0KGgoAAAANSUhEUgAA", 1800) // ~43KB base64 each
	verboseLog := strings.Repeat("=== RUN   TestDistributedShardFailover\n--- PASS: TestDistributedShardFailover (0.04s)\n", 140)

	var beforeTok, afterTok int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cfg := config.Default()
		cfg.Workspace = tmpHome
		engine := agent.NewEngine(cfg, nil)
		engine.Store = &store.SessionStore{Path: filepath.Join(tmpHome, "bench-prune.json")}
		th := engine.ActiveThread()
		seedBenchmarkThread(th, 8)
		for img := 0; img < 4; img++ {
			th.Messages = append(th.Messages, gateway.Message{
				Role: "user",
				Parts: []gateway.ContentPart{
					{Type: "text", Text: fmt.Sprintf("Screenshot #%d check", img+1)},
					{Type: "image_url", ImageURL: &gateway.ImageURL{URL: fakePNG}},
				},
			})
		}
		for call := 0; call < 6; call++ {
			cid := fmt.Sprintf("call_bench_%d", call)
			th.Messages = append(th.Messages,
				gateway.Message{
					Role: "assistant",
					ToolCalls: []gateway.ToolCall{
						{ID: cid, Type: "function", Function: gateway.FunctionCall{Name: "run_shell", Arguments: `{"command":"go test -v ./..."}`}},
					},
				},
				gateway.Message{Role: "tool", Name: "run_shell", ToolCallID: cid, Content: verboseLog},
			)
		}

		before := engine.InspectThreadContext(th.ID)
		beforeTok = before.UsedTokens
		_ = engine.PruneAllContextImages(th.ID)
		_ = engine.PruneLargeToolOutputs(th.ID)
		after := engine.InspectThreadContext(th.ID)
		afterTok = after.UsedTokens
		engine.CloseAll()
	}
	b.StopTimer()

	if beforeTok > 0 {
		freedPct := float64(beforeTok-afterTok) / float64(beforeTok) * 100.0
		b.ReportMetric(float64(beforeTok), "before_tok")
		b.ReportMetric(float64(afterTok), "after_tok")
		b.ReportMetric(freedPct, "freed_pct")
	}
}

// BenchmarkPreTurnGitTreeSnapshot measures index-isolated Git tree snapshot creation before an agent turn.
func BenchmarkPreTurnGitTreeSnapshot(b *testing.B) {
	repo := b.TempDir()
	if err := runTestGit(repo, "init"); err != nil {
		b.Fatal(err)
	}
	_ = runTestGit(repo, "config", "user.email", "bench@example.com")
	_ = runTestGit(repo, "config", "user.name", "Kodo Bench")

	for i := 0; i < 40; i++ {
		dir := filepath.Join(repo, fmt.Sprintf("pkg%d", i%5))
		_ = os.MkdirAll(dir, 0o755)
		_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("file_%d.go", i)), []byte(strings.Repeat("// benchmark source line\n", 50)), 0o644)
	}
	_ = runTestGit(repo, "add", ".")
	_ = runTestGit(repo, "commit", "-m", "seed 40 files")
	// Add dirty + untracked edits to exercise temporary GIT_INDEX_FILE staging
	_ = os.WriteFile(filepath.Join(repo, "pkg0", "file_0.go"), []byte("// dirty working tree edit\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "untracked_draft.go"), []byte("package draft\n"), 0o644)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		snap, err := worktree.CreatePreTurnSnapshot(repo, "bench-thread", "Pre-Turn Bench", i, 1)
		if err != nil || snap.TreeHash == "" {
			b.Fatalf("snapshot failed: %v", err)
		}
	}
	b.StopTimer()
	if b.N > 0 {
		b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/1e6, "snapshot_ms")
	}
}

// BenchmarkAtFileFuzzyPicker_500Files measures live @file workspace fuzzy search across 500 nested source files.
func BenchmarkAtFileFuzzyPicker_500Files(b *testing.B) {
	tmpHome := b.TempDir()
	b.Setenv("HOME", tmpHome)
	ws := b.TempDir()
	for i := 0; i < 500; i++ {
		sub := filepath.Join(ws, fmt.Sprintf("service_%02d", i%25), "internal")
		_ = os.MkdirAll(sub, 0o755)
		name := fmt.Sprintf("module_%03d.go", i)
		if i%17 == 0 {
			name = fmt.Sprintf("order_handler_%03d.go", i)
		}
		_ = os.WriteFile(filepath.Join(sub, name), []byte("package internal\n"), 0o644)
	}

	cfg := config.Default()
	cfg.Workspace = ws
	engine := agent.NewEngine(cfg, nil)
	defer engine.CloseAll()
	app := NewApp(engine)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entries := app.buildRefEntries(ws, "handler")
		if len(entries) == 0 {
			b.Fatal("expected matching @file entries")
		}
	}
	b.StopTimer()
	if b.N > 0 {
		b.ReportMetric(float64(b.Elapsed().Microseconds())/float64(b.N), "query_us")
	}
}
