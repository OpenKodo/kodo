# Kodo

**Native GPU AI Agent IDE — Built in 100% Pure Go (`CGO_ENABLED=0`) on Metal, Direct3D 11 & Vulkan.**

[![CI](https://github.com/OpenKodo/kodo/actions/workflows/ci.yml/badge.svg)](https://github.com/OpenKodo/kodo/actions/workflows/ci.yml)
[![Release](https://github.com/OpenKodo/kodo/actions/workflows/release.yml/badge.svg)](https://github.com/OpenKodo/kodo/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27%2B-00ADD8.svg)](go.mod)

**Kodo** is OpenKodo's open-source desktop AI Agent IDE. Instead of shipping a 500 MB Chromium + Node.js Electron wrapper, Kodo compiles to a **~15 MiB native executable** (`17.1 MiB` complete macOS `Kodo.app` bundle including Ghostty's VT engine), initializes its engine and first UI frame in **~52–107 ms**, idles at **~1.4–1.8 MiB Go heap**, and completes full `1440×900` 3-pane UI layout & draw-list passes in **0.55–0.96 ms on Apple M5** (`1.36–2.04 ms` on desktop Intel i5-12400F — well inside an `8.33 ms` 120Hz frame budget).

> **Benchmark Methodology & Reproducibility**: See [**BENCHMARKS.md**](BENCHMARKS.md) for full methodology notes (headless `mygo` CPU layout/draw-list pass vs. GPU presentation, simulated multi-turn session assumptions, and multi-platform Apple Silicon + x86_64 Windows reference runs).

---

## Download Prebuilt Releases

Prebuilt binaries for **macOS** (Apple Silicon & Intel `.dmg` / `.zip`), **Linux** (`amd64` & `arm64` `.tar.gz`), and **Windows** (`amd64` & `arm64` `.zip`) are automatically built and published by GitHub Actions on the [**Releases**](https://github.com/OpenKodo/kodo/releases) page.

On **Linux**, extract the archive and run `./install.sh` to install the binary, desktop entry, and app icon under `~/.local` (`PREFIX=/usr/local ./install.sh` installs to another prefix).

### Auto-Update from GitHub Releases

Kodo updates itself directly from the public [**GitHub Releases**](https://github.com/OpenKodo/kodo/releases) of `OpenKodo/kodo`:

- **On launch (default on)**: checks the latest release, downloads the archive matching your OS/architecture, verifies its SHA-256 against the release's `SHA256SUMS.txt`, and installs it in place. Restart Kodo to run the new version.
- **Settings → General → Updates**: shows the installed version, toggles automatic updates, checks for updates now, installs a release, and restarts to apply it. Also available via `⌘K → Check for Updates`.
- **CLI**: `kodo version` prints the installed version, `kodo update --check` reports whether a newer release exists, and `kodo update` downloads and installs it.

If Kodo lives in a location your user cannot write to (for example `/Applications` without permission or a system package path), install the release archive or `.dmg` from the Releases page instead; automatic installation surfaces the permission error in the Updates section.

---

## Benchmark Highlights (`make bench` · `CGO_ENABLED=0`)

| Metric | Kodo (`Apple M5` / `i5-12400F`) | Typical Electron AI IDE / Agent Stack* | Notes |
| :--- | :---: | :---: | :--- |
| **Packaged macOS `.app` Bundle** | **17.1 MiB** | ~240 – 650 MiB | Single Go binary + `libghostty-vt` |
| **Cold Engine + First UI Pass (`1440×900`)** | **107.2 ms** (M5) / **51.6 ms** (i5) | ~900 – 3,500 ms | Measured via `BenchmarkColdEngineAndAppInit` |
| **Live Go Heap (Post-Init)** | **1.83 MiB** (M5) / **1.40 MiB** (i5) | ~480 MiB – 2.1 GiB RSS | Excludes OS GPU driver/window surfaces (~40 MiB RSS) |
| **UI Layout & Draw-List Pass (12-Turn Chat)** | **0.55 ms** (M5) / **1.36 ms** (i5) | ~4 – 16+ ms DOM/layout | Headless CPU pass (`ui.NewTester`, `8.33 ms` = 120Hz) |
| **UI Layout & Draw-List Pass (3-Pane Split Diff)** | **0.83 ms** (M5) / **1.90 ms** (i5) | ~6 – 22 ms DOM/layout | Signature-cached Git diff (`cachedSideBySideDiff`) |
| **20-Turn Simulated Session Raw Input Tokens** | **376K tok** (`ReadCache` + Frozen Prefix) | ~2.42M – 2.50M tok (naive baseline) | Deterministic harness simulation (`char/4` estimate) |
| **Multimodal Context Surgical Prune** | **28.3K → 2.8K tok (-89.9%)** | Full-history summarization | Heuristic token estimator; index-0 prefix unchanged |

*\*Architectural stack ranges represent typical packaged Chromium/Node.js desktop agent apps vs. a single-process native binary; see [BENCHMARKS.md](BENCHMARKS.md) for exact measurement boundaries and assumptions.*

---

## Architecture

```mermaid
flowchart LR
    subgraph GPU["Pure Go Native GPU UI (egoist/mygo · CGO_ENABLED=0)"]
        Sidebar["Workspace & Session Sidebar"]
        Timeline["120fps Editorial Chat & Trace Timeline"]
        Composer["Spring-Animated Multimodal Composer"]
        Dock["Side-by-Side Workbench Dock\n(Files · Split Diff · Git · Context Bento · Ghostty PTY · Media Studio)"]
    end

    subgraph Core["Agent & Context Engine (internal/agent · router · tools)"]
        Prefix["Frozen Index-0 KV Prefix Pinning"]
        ReadCache["ReadCache File-Range Deduplicator"]
        Inspector["Context Window Inspector & Surgical Pruner"]
        Autonomy["3-Tier Execution Autonomy\n(Ask · Smart Auto · Turbo)"]
        Swarm["Parallel Sub-Agents & Git Worktrees"]
    end

    subgraph Providers["Multi-Provider Gateway & Protocols"]
        OpenKodo["OpenKodo Cloud\n(1-Click 30d Sign-In · Live Usage · Image & Video)"]
        BYOK["Dynamic /models Providers\n(Anthropic · OpenAI · Gemini · DeepSeek · OpenRouter · Ollama · Custom)"]
        Extras["Pure-Go MCP Stdio · SKILL.md · Remote SSH"]
    end

    GPU <--> Core
    Core <--> Providers
```

---

## Key Capabilities

### 1. Context Window Bento Inspector & Surgical Pruning
- **Visual Token X-Ray**: Open the real-time Context Gauge or side-by-side **Context Inspector** to view an interactive 2D Bento Treemap breakdown across `System prompt`, `Tools`, `Skills`, `Files`, `Tool results`, `Conversation`, and `Free space`, alongside live `KV Prefix Cache` hit rate.
- **Per-Item `[×]` Surgical Deletion**: Remove a single heavy screenshot, detach one `@file` block, or trim verbose `run_shell` logs in one click **without** touching `Messages[0]` (preserving your frozen KV prefix cache) and **without** breaking `tool_call_id` wire compatibility.

### 2. Prefix-Stable KV Cache & `ReadCache` Token Engine
- **Frozen System Prefix**: System instructions and compact tool schemas stay byte-identical at index `0` across every turn; intent-specific verification protocols attach at turn level so LLM prefix caches stay hot.
- **`ReadCache` File Deduplication**: Repeated `read_file` calls on unchanged `(path, startLine, endLine, mtime, size)` slices return a compact cache reference instead of re-injecting thousands of duplicate tokens, automatically invalidating the instant `edit_file` modifies the target.

### 3. Native 120fps Ghostty GPU Terminal (`⌘J`)
- Embeds Ghostty's `libghostty-vt` terminal state machine via `purego` (`CGO_ENABLED=0`), bundled directly inside `Kodo.app` for zero-dependency offline rendering.
- Multi-tab persistent PTY sessions scoped to each thread's active directory, plus 1-click terminal error diagnosis into chat.

### 4. Dynamic `/models` Discovery & 1-Click OpenKodo Sign-In
- **1-Click Browser Sign-In**: Connect to OpenKodo via browser device/deep-link handoff (`openkodo://connect`) with 30-day local session persistence and real-time `5-Hour` / `7-Day` usage telemetry.
- **Open Multi-Provider Support**: Connect OpenKodo, Anthropic, OpenAI, Google Gemini, DeepSeek, OpenRouter, local Ollama, or any custom OpenAI/Anthropic-compatible endpoint. Kodo queries each provider's `/models` endpoint directly—nothing is hardcoded.
- **Integrated Media Studio**: Native `generate_image` and `generate_video` agent tools plus an interactive **Media Studio** workbench tab for text-to-image and text-to-video models.

### 5. Dual-Mode Atomic Rollback, Split Diff & Parallel Worktrees
- **Index-Isolated Pre-Turn Snapshots**: Before every turn, Kodo captures the exact working tree (including pre-existing dirty edits and untracked files) using a temporary `GIT_INDEX_FILE` so your real `.git/index` is never disturbed, with automatic directory backup fallback for non-Git folders.
- **Composer-Restoring Rollback**: Roll back **Files Only** or **Files + Conversation** to any prior turn—Kodo atomically restores workspace files, cleans up post-turn untracked files, and repopulates your original prompt and attachments back into the Composer.
- **Side-by-Side & Unified Git Diff + Full Commit Center**: Stage/unstage individual files, switch/create branches, stash/pop, generate commit messages with AI, or quote any diff hunk (`Ask →`) directly into chat.
- **Parallel Sub-Agents & Isolated Git Worktrees**: Fan out concurrent read-only research sub-agents (`spawn_subagent`) and isolate experimental coding threads in dedicated Git worktrees.

### 6. 3-Tier Execution Autonomy, MCP, `SKILL.md` & Remote SSH
- **Execution Autonomy**: Choose per session between `Ask` (approve every shell command), `Smart Auto` (auto-run safe allowlisted verification prefixes like `go test`, `git diff`, `pnpm test`), and `Turbo`.
- **Extensibility**: Pure-Go `stdio` Model Context Protocol (**MCP**) client with custom environment variable support, automatic workspace/user **`SKILL.md`** discovery, and **Remote SSH** (`ControlMaster`) workspace execution.

---

## Build from Source

### Prerequisites
- **Go 1.27+** (`CGO_ENABLED=0` — no C/C++ compiler toolchain required)
- **macOS 13+** (`Metal`), **Linux x86_64 / arm64** (`Vulkan` / `OpenGL`), or **Windows 10/11 x86_64 / arm64** (`Direct3D 11`)

```bash
# Build native binary (./bin/kodo)
make build
./bin/kodo

# Package standalone macOS application bundle (./dist/Kodo.app)
make package-mac
open ./dist/Kodo.app

# Cross-compile Linux and Windows binaries
make package-linux
make package-win

# Run tests and benchmarks
make test
make bench
```

---

## Keyboard Shortcuts

| Shortcut | Action |
| :--- | :--- |
| `⌘N` | New session |
| `⌘K` | Command Palette |
| `⌘,` | Settings Center (`General`, `Providers`, `Appearance`, `MCP`, `Skills`, `SSH`, `Memory`, `Tokens`) |
| `⌘B` | Toggle left workspace/session sidebar |
| `⌘J` | Toggle native Ghostty GPU Terminal |
| `⌘D` | Toggle Side-by-Side Changes Diff Dock |
| `⌘F` | In-conversation search |
| `Enter` / `⌘Enter` | Send message (configurable in `Settings → General`) |
| `Esc` | Cancel active streaming generation / close active popover |
| `@` / `/` | Reference workspace files, `@git-diff`, `@terminal`, or invoke slash commands |

---

## License

Released under the [MIT License](LICENSE). Copyright (c) 2026 OpenKodo.
