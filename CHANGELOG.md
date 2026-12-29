# Changelog

## Unreleased

### Highlights
- **Auto-Update from GitHub Releases**: Kodo checks `OpenKodo/kodo` GitHub Releases on launch (configurable in `Settings → General → Updates`), downloads the platform archive, verifies it against the release's `SHA256SUMS.txt`, and installs it over the current binary or `Kodo.app` bundle. Includes `kodo update [--check]` / `kodo version` CLI commands, checksum-verified installs, and release builds now stamp their version for update comparison.

## v0.5.1 (2026-12-28) — Security & Credential Hardening Release

### Security Fixes
- **Strict Shell Approval Enforcement (`Ask` & `Smart Auto` Modes)**:
  - `Ask` mode now unconditionally requires explicit human confirmation for 100% of `run_shell` tool invocations, bypassing both global and workspace command allowlists.
  - Replaced substring prefix matching in `IsCommandAllowed`, `IsSafeReadOrTestCommand`, `AllowCommandPrefix`, and `ExtractCommandPrefix` with a strict single-command lexer (`TokenizeSingleCommand`) and flag auditor (`HasDangerousCommandFlags`) that rejects all shell metacharacters (`;`, `&`, `|`, `>`, `<`, `` ` ``, `$`, `(`, `)`, `{`, `}`, `\`, `*`, `?`, `[`, `]`, `!`, `#`), newlines, double-quoted command/parameter expansions, leading `ENV=val` overrides, path-qualified binary spoofing, out-of-workspace file operands, and execution-hijack flags (`-exec`, `-delete`, `-toolexec`, `--pre`, `--ext-diff`, `--output`, `git -c`, `go -o`).
- **Workspace Trust Gate for `<workspace>/.mcp.json`**:
  - Opening or switching to a repository containing `<workspace>/.mcp.json` no longer spawns workspace MCP processes automatically and never allows untrusted workspace entries to shadow global `~/.kodo/mcp.json` servers.
  - Blocked workspace MCP servers are surfaced read-only in **Settings → MCP Servers** until explicitly approved via **Trust Workspace & Connect** (with 1-click **Revoke Trust**).
- **Canonical Symlink Containment (`safePath` & Project Skills)**:
  - `safePath` now resolves `filepath.EvalSymlinks` across workspace roots, target paths, ancestor directories (for new file creation), and `os.Lstat` dangling symlinks, blocking symlink escapes across `read_file`, `edit_file`, `list_files`, `grep_search`, and project `SKILL.md` discovery.
- **`grep_search` & Remote SSH CLI Option Termination**:
  - `execGrep` and remote SSH `ExecuteTool` now pass explicit `-e <query> -- <path>` arguments (and `-- <host>` with leading-dash host rejection on `ssh`), preventing leading-dash search queries or paths from being parsed as CLI flags (`--pre`, `-oProxyCommand`, etc.).
- **Zero-CGO OS Keychain Credential Storage**:
  - API keys and session tokens are now stored via stdin-piped native OS credential stores (macOS Login Keychain via `/usr/bin/security -i`, Linux Secret Service via `secret-tool`, Windows `CurrentUser` DPAPI blobs) with `$keychain:<account>` references in `0600` `~/.kodo/config.json` (and graceful `0600` fallback on headless systems).
- **Acknowledgments**: Special thanks to **Valensco Aurelius** for responsibly disclosing these findings via `security@openkodo.ai`.

## v0.5.0 (2026-12-28) — First Public Open-Source Release

### Highlights
- **Pure Go Native GPU Architecture (`CGO_ENABLED=0`)**: Built on `egoist/mygo` (`Metal` / `Direct3D 11` / `Vulkan`) with a single direct dependency, ~15 MiB binary (`17.1 MiB` macOS `Kodo.app` bundle), ~115 ms cold initialization, ~1.8 MiB Go heap, and sub-millisecond 120fps layout/rendering without Electron or WebView overhead.
- **Context Window Bento Inspector & Surgical Pruning**: Interactive 2D treemap mosaic visualizing real-time token distribution (`System prompt`, `Tools`, `Skills`, `Files`, `Tool results`, `Conversation`, `Free space`) with category filters, 1-click bulk compaction, and per-item `[×]` surgical removal of screenshots, `@file` attachments, or verbose tool logs without invalidating the frozen index-0 KV prefix cache.
- **Native 120fps Ghostty GPU Terminal (`⌘J`)**: Powered by `libghostty-vt` via `purego` (`CGO_ENABLED=0`), bundled inside `Kodo.app`, with persistent multi-tab PTY sessions and 1-click terminal error diagnosis.
- **1-Click OpenKodo Sign-In & Live Usage Telemetry**: Browser device/deep-link sign-in (`openkodo://connect`) with 30-day local persistence and real-time `5-Hour` / `7-Day` account usage telemetry.
- **Dynamic `/models` Sync & Native Media Studio**: Live `/models` discovery across OpenKodo, Anthropic, OpenAI, Google Gemini, DeepSeek, OpenRouter, local Ollama, and custom OpenAI/Anthropic-compatible endpoints; native `generate_image` / `generate_video` agent tools and integrated `Media Studio` workbench tab.
- **Dual-Mode Pre-Turn Snapshot & Composer-Restoring Rollback**: Index-isolated Git tree snapshots (plus non-Git file backups) before every turn; rolling back atomically restores workspace files and repopulates the original prompt and attachments into the Composer.
- **Reproducible Engineering Benchmark Suite**: Automated GPU frame latency, `ReadCache` token deduplication, surgical context pruning, and Git snapshot benchmarks (`make bench`, `BENCHMARKS.md`).
