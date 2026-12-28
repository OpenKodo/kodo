# Kodo Engineering Benchmarks & Methodology (`v0.5.1+`)

Every Kodo micro-benchmark and harness simulation in this document is reproducible from source via `make bench` (`internal/ui/benchmark_test.go`). This document details **exactly what each benchmark measures**, its scope/assumptions, and reference results across both **Apple Silicon (`Apple M5`, `darwin/arm64`)** and **x86_64 Windows (`Intel Core i5-12400F`, `windows/amd64`)**.

---

## 1. Measurement Methodology & Scope

To keep `make bench` deterministic and runnable in headless CI across macOS, Linux, and Windows without requiring a physical display server or live paid LLM API calls, the suite measures three distinct layers:

1. **CPU UI Layout & Draw-List Pass (`BenchmarkGPUFrame_*`, `BenchmarkColdEngineAndAppInit`, `BenchmarkStreamingMarkdown_100Deltas`)**:
   - Uses `mygo`'s headless `ui.NewTester(app.Render, 1440, 900).Frame()`, which executes the complete immediate-mode Go UI tree traversal, state/cache inspection, Markdown/syntax block styling, flexbox layout calculation, and GPU draw-command list construction in memory.
   - **What is excluded**: Window-server swapchain `Present()` / VSync wait and kernel GPU driver command-buffer upload. The reported `budget_120hz_pct` represents the share of an `8.33 ms` (120 Hz) frame interval consumed by the CPU UI/layout pass.
2. **Deterministic Harness Token Simulations (`BenchmarkTokenEfficiency_20TurnCodingSession`)**:
   - Replays a deterministic 20-turn, 8-file coding workload (`40` `read_file` calls + `2` mid-session `edit_file` mutations) through Kodo's real `tools.Execute` + `ReadCache` engine and compares the resulting payload size against a simulated un-deduplicated baseline harness (`11,500`-token unpruned tool/MCP schema prefix + re-sent full file reads, using a `bytes / 4` token approximation and a `0.92` prefix-cache retention model for immutable prefixes).
3. **Heuristic Context Inspector & Surgical Pruning (`BenchmarkSurgicalContextPruning_MultimodalSession`)**:
   - Exercises `Engine.BuildContextReport`, `PruneAllContextImages`, and `PruneLargeToolOutputs` over synthetic base64 image attachments and verbose tool-output fixtures using Kodo's built-in fast client-side token heuristics (`estimateTextTokens = (len*10+35)/36` and `estimateImagePartTokens = clamp(1024 + len/140, 1280, 16384)`).

---

## 2. Architectural Stack Overview

The non-Kodo columns below summarize representative architectural characteristics and typical order-of-magnitude resource footprints of common desktop AI IDE/agent runtime stacks (Chromium/Electron vs. OS WebView vs. native GPU), rather than a single vendor benchmark run:

| Dimension | **Kodo (`Pure Go + mygo GPU`)** | **Electron AI IDEs** *(Chromium + Node + Ext Host)* | **Electron Agent Apps** *(Chromium + React DOM)* | **Tauri / WebView Clients** *(Rust + OS WebView)* | **Native Rust GPU Editors** *(e.g. GPUI)* |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **UI & Runtime Stack** | **Pure Go (`CGO_ENABLED=0`) + Metal/D3D11/Vulkan** | Electron (Chromium + Node.js + Extension Host) | Electron (Chromium + Node.js + React DOM) | Rust Backend + OS WebView (HTML/CSS/JS) | Rust + Native GPU (Metal/Vulkan/DX11) |
| **Packaged App Footprint** | **17.1 MiB** (`Kodo.app` incl. Ghostty VT) | Typically ~400 – 650 MiB | Typically ~240 – 410 MiB | Typically ~35 – 85 MiB (+ OS WebView) | Typically ~150 – 230 MiB |
| **Standalone Executable** | **15.2 – 17.1 MiB** (macOS / Linux / Win) | Multi-binary Electron bundle | Multi-binary Electron bundle | ~18 – 45 MiB | ~135 MiB |
| **Post-Init Heap / Process RAM** | **1.4 – 1.8 MiB Go Heap** *(~42–55 MiB RSS)* | Typically hundreds of MiB to >1 GiB | Typically ~450 – 950 MiB | Typically ~180 – 420 MiB | Typically ~220 – 480 MiB |
| **Embedded Terminal Engine** | **Native `libghostty-vt` via `purego`** | `xterm.js` in Chromium | `xterm.js` in Chromium | `xterm.js` in WebView | `alacritty_terminal` |
| **Context Inspection & Pruning** | **2D Bento Treemap + Per-Item `[×]` Pruning** | Summary / auto-compaction | Meter + clear / compact | Clear / compact | Token counter |
| **Unchanged File-Read Dedup** | **Session `ReadCache`** *(invalidates on edit/prune)* | Varies by extension | Full/slice re-read | None by default | Buffer re-read |
| **Supply-Chain Dependencies** | **1 direct Go module** *(0 npm, 0 CGO)* | Large npm + native dependency tree | Large npm dependency tree | Cargo + frontend npm packages | Cargo crate workspace |

---

## 3. Reproducible Benchmark Results Across Hardware

### 3.1 Apple M5 (`darwin/arm64`, 10 threads, Go `1.27.3`, `-benchtime=500ms`)

```text
goos: darwin
goarch: arm64
pkg: github.com/OpenKodo/kodo/internal/ui
cpu: Apple M5
BenchmarkColdEngineAndAppInit-10                        	       7	 107164929 ns/op	       107.2 cold_init_ms	         1.828 live_heap_mb	 7757837 B/op	   25104 allocs/op
BenchmarkGPUFrame_MultiTurnChat-10                      	     987	    552510 ns/op	         6.630 budget_120hz_pct	       552.5 frame_us	  148384 B/op	    1036 allocs/op
BenchmarkGPUFrame_ThreePaneSideBySideDiff-10            	     730	    826252 ns/op	         9.915 budget_120hz_pct	       826.3 frame_us	  136164 B/op	     972 allocs/op
BenchmarkGPUFrame_ContextInspectorTreemap-10            	     637	    955350 ns/op	        11.46 budget_120hz_pct	       955.4 frame_us	  288247 B/op	    1775 allocs/op
BenchmarkStreamingMarkdown_100Deltas-10                 	       6	  94614952 ns/op	       946.1 us_per_delta	20791308 B/op	  126223 allocs/op
BenchmarkTokenEfficiency_20TurnCodingSession-10         	     348	   1543233 ns/op	    376056 kodo_raw_tok	        88.35 kv_cache_hit_pct	   2499149 naive_raw_tok	        84.95 raw_tok_saved_pct	 2227557 B/op	    3469 allocs/op
BenchmarkSurgicalContextPruning_MultimodalSession-10    	       8	 112986026 ns/op	      2843 after_tok	     28265 before_tok	        89.94 freed_pct	 9800949 B/op	   12739 allocs/op
BenchmarkPreTurnGitTreeSnapshot-10                      	       7	  74938190 ns/op	        74.94 snapshot_ms	  190049 B/op	    1082 allocs/op
BenchmarkAtFileFuzzyPicker_500Files-10                  	     554	   1062226 ns/op	      1062 query_us	  198830 B/op	    1771 allocs/op
PASS
```

### 3.2 Mainstream Desktop x86_64 (`Intel Core i5-12400F`, Windows 10 `amd64`, 12 threads, Go `1.27.3`)

*Contributed via independent community verification ([#9](https://github.com/OpenKodo/kodo/issues/9)):*

```text
BenchmarkColdEngineAndAppInit-12                   51640100 ns/op   51.64 cold_init_ms    1.399 live_heap_mb
BenchmarkGPUFrame_MultiTurnChat-12                  1358474 ns/op   16.30 budget_120hz_pct  1358 frame_us
BenchmarkGPUFrame_ThreePaneSideBySideDiff-12        1899655 ns/op   22.80 budget_120hz_pct  1900 frame_us
BenchmarkGPUFrame_ContextInspectorTreemap-12        2042124 ns/op   24.51 budget_120hz_pct  2042 frame_us
BenchmarkStreamingMarkdown_100Deltas-12           234117200 ns/op  2341 us_per_delta
BenchmarkTokenEfficiency_20TurnCodingSession-12    376056 kodo_raw_tok  2421491 naive_raw_tok  84.47 raw_tok_saved_pct
BenchmarkSurgicalContextPruning_MultimodalSession-12  28941 before_tok  3519 after_tok  87.84 freed_pct
```

On both Apple Silicon (`0.55–0.96 ms`) and mainstream desktop x86_64 (`1.36–2.04 ms`), the headless CPU layout and draw-list pass stays under **25% of an `8.33 ms` (120 Hz) frame budget**, leaving over `6 ms` of headroom per frame for GPU command submission and rasterization.

---

## 4. Deep-Dive Analysis by Architectural Pillar

### 4.1 CPU Layout & Draw-List Efficiency (`1440×900`)

| Workbench Workload (`1440×900`, Headless `ui.NewTester` Pass) | Apple M5 (`darwin/arm64`) | Intel i5-12400F (`windows/amd64`) | Share of `8.33 ms` (120 Hz) | Per-Frame Go Heap Alloc |
| :--- | :---: | :---: | :---: | :---: |
| **12-Turn Multi-Step Markdown + Code Chat** | **0.55 ms** (`552.5 µs`) | **1.36 ms** (`1,358 µs`) | **6.6% – 16.3%** | ~145 KiB |
| **3-Pane Sidebar + Chat + Side-by-Side Git Diff** | **0.83 ms** (`826.3 µs`) | **1.90 ms** (`1,900 µs`) | **9.9% – 22.8%** | ~133 KiB |
| **3-Pane Sidebar + Chat + 2D Bento Context Treemap** | **0.96 ms** (`955.4 µs`) | **2.04 ms** (`2,042 µs`) | **11.5% – 24.5%** | ~282 KiB |
| **Live SSE Streaming Markdown (per streamed delta)** | **0.95 ms** (`946.1 µs`) | **2.34 ms** (`2,341 µs`) | — | ~203 KiB |

Key implementation choices keeping CPU frame work low:
1. **Zero HTML DOM / IPC Serialization**: Kodo runs agent state and immediate-mode UI layout in a single Go address space without Node↔Renderer IPC or CSS selector recalculation.
2. **Signature-Cached Dock Snapshots**: Side-by-Side Diff, Git Status, File Explorer trees, File Previews, and Commit Diffs are memoized on workspace state signatures with explicit mutation invalidation, keeping `git` and filesystem I/O out of per-frame rendering.
3. **Native `libghostty-vt` Terminal**: Binds Ghostty's VT parser via `purego` (`CGO_ENABLED=0`).

### 4.2 Context & Token Efficiency (`KV Prefix Pinning` + `ReadCache` + `Surgical Pruning`)

- **Frozen Index-0 System Prefix**: `Messages[0]` is kept deterministic and immutable across turns inside an active session so upstream providers (OpenKodo, DeepSeek, OpenAI `prompt_cache_key`, Anthropic `cache_control`) can reuse cached KV blocks across turns.
- **Session `ReadCache`**: Repeated `read_file` calls on unchanged line ranges return a compact reference notice rather than duplicating identical source lines into `Messages`, and automatically invalidate whenever `edit_file`, surgical context pruning, or compaction modifies that state.
- **Surgical Multimodal Pruning**: Allows removing individual base64 images, `@file` blocks, or verbose tool outputs in place while preserving `tool_call_id` message pairing.

### 4.3 Binary Sizes & Workspace Operations

| Artifact / Operation | Measured Result | Notes |
| :--- | :---: | :--- |
| **`darwin/arm64` Binary (`bin/kodo`)** | **15.19 MiB** | `CGO_ENABLED=0`, `-ldflags="-s -w"` |
| **`linux/amd64` Binary** | **15.99 MiB** | Single pure-Go executable |
| **`windows/amd64` Binary (`.exe`)** | **17.08 MiB** | Native Direct3D 11 GUI subsystem (`-H=windowsgui`) |
| **macOS `Kodo.app` Bundle** | **17.11 MiB** | Includes `kodo` binary + `libghostty-vt.dylib` + `.icns` |
| **`@file` Fuzzy Picker (500 nested files)** | **1.06 ms / query** (M5) | Live filtering with `@git-diff` and `@terminal` pins |
| **Pre-Turn Git Tree Snapshot (40 dirty files)** | **74.94 ms / turn** (M5) | Isolated `GIT_INDEX_FILE` + `git write-tree` |

---

## 5. Reproducing Locally (Recommended Multi-Sample Run)

For stable statistical comparisons with variance across runs, run multiple samples (`-count=5`, `-benchtime=1s`):

```bash
# Quick default benchmark pass
make bench

# Multi-sample run for median & variance analysis (e.g. with benchstat)
CGO_ENABLED=0 go test -bench=. -benchmem -benchtime=1s -count=5 -run=^$ ./internal/ui

# Build and inspect native binary / macOS bundle sizes
make build package-mac
du -sh bin/kodo dist/Kodo.app
```
