# Security Policy

## Supported Versions

| Version | Supported |
| :--- | :---: |
| `>= 0.5.1` | Yes |
| `<= 0.5.0` | No (upgrade to `v0.5.1+`) |

## Security Architecture & Trust Boundaries

Kodo executes locally on your machine with explicit host-enforced boundaries:

1. **Execution Autonomy & Shell Approval**:
   - **Ask Mode**: Every `run_shell` invocation blocks on an in-memory Go channel until explicitly approved in the native GPU UI; allowlists are never consulted in `Ask` mode.
   - **Smart Auto Mode**: Only single, metacharacter-free, non-destructive verification commands without execution/deletion flags execute automatically; chained, piped, redirected, or mutating commands pause for confirmation.
   - **Turbo Mode**: Opt-in per session for trusted sandboxes.
2. **Workspace `.mcp.json` Trust Gate**:
   - Project-local `<workspace>/.mcp.json` servers are blocked by default until the user explicitly grants trust for that workspace in **Settings → MCP Servers**, preventing automatic execution when opening untrusted repositories.
3. **Local Credential Storage & Permissions**:
   - API keys and desktop sign-in tokens are stored in the OS credential store (macOS Login Keychain, Linux Secret Service, Windows `CurrentUser` DPAPI) via stdin with `$keychain:` references written to `~/.kodo/config.json` (falling back to `0600` owner-only files on headless hosts).
   - Local configuration (`~/.kodo/config.json`), session transcripts (`~/.kodo/sessions.json`), and local memory (`~/.kodo/memory.json`) are written atomically with `0600` (`rw-------`) owner-only permissions inside a `0700` directory.
4. **Workspace Symlink & Argument Isolation**:
   - File tools canonicalize paths with `filepath.EvalSymlinks` and `os.Lstat` dangling-symlink checks against the active workspace root, and CLI subprocesses (`rg`, `grep`, `ssh`) enforce explicit `-e` / `--` option termination.
   - Pre-turn Git tree snapshots use a temporary `GIT_INDEX_FILE` so your real `.git/index` and staging area are never mutated during background checkpointing.

## Reporting a Vulnerability

Please **do not** open a public GitHub issue for security vulnerabilities.

Send a detailed report (reproduction steps, affected version, OS, and impact assessment) to:

- **Email**: `security@openkodo.ai`

We acknowledge vulnerability reports within **48 hours** and coordinate remediation and disclosure timelines directly with reporters.

## Security Acknowledgments

- **Valensco Aurelius** — Responsible disclosure of `v0.5.0` shell approval metacharacter/Ask-mode bypass, untrusted workspace `.mcp.json` execution gate, `safePath` symlink escape, `grep_search` CLI flag injection, and OS Keychain credential hardening (remediated in `v0.5.1`).
