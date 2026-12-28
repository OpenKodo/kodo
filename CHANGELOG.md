# Changelog

## v0.5.0 (2026-12-28) — First Public Open-Source Release

### Highlights
- **Pure Go Native GPU Architecture (`CGO_ENABLED=0`)**: Built on `egoist/mygo` (`Metal` / `Direct3D 11` / `Vulkan`) with a single direct dependency, ~15 MiB binary (`17.1 MiB` macOS `Kodo.app` bundle), ~115 ms cold initialization, ~1.8 MiB Go heap, and sub-millisecond 120fps layout/rendering without Electron or WebView overhead.
- **Context Window Bento Inspector & Surgical Pruning**: Interactive 2D treemap mosaic visualizing real-time token distribution (`System prompt`, `Tools`, `Skills`, `Files`, `Tool results`, `Conversation`, `Free space`) with category filters, 1-click bulk compaction, and per-item `[×]` surgical removal of screenshots, `@file` attachments, or verbose tool logs without invalidating the frozen index-0 KV prefix cache.
- **Native 120fps Ghostty GPU Terminal (`⌘J`)**: Powered by `libghostty-vt` via `purego` (`CGO_ENABLED=0`), bundled inside `Kodo.app`, with persistent multi-tab PTY sessions and 1-click terminal error diagnosis.
- **1-Click OpenKodo Sign-In & Live Usage Telemetry**: Browser device/deep-link sign-in (`openkodo://connect`) with 30-day local persistence and real-time `5-Hour` / `7-Day` account usage telemetry.
- **Dynamic `/models` Sync & Native Media Studio**: Live `/models` discovery across OpenKodo, Anthropic, OpenAI, Google Gemini, DeepSeek, OpenRouter, local Ollama, and custom OpenAI/Anthropic-compatible endpoints; native `generate_image` / `generate_video` agent tools and integrated `Media Studio` workbench tab.
- **Dual-Mode Pre-Turn Snapshot & Composer-Restoring Rollback**: Index-isolated Git tree snapshots (plus non-Git file backups) before every turn; rolling back atomically restores workspace files and repopulates the original prompt and attachments into the Composer.
- **Reproducible Engineering Benchmark Suite**: Automated GPU frame latency, `ReadCache` token deduplication, surgical context pruning, and Git snapshot benchmarks (`make bench`, `BENCHMARKS.md`).
