# Security Policy

## Supported Versions

| Version | Supported |
| :--- | :---: |
| `0.5.x` | Yes |
| `< 0.5.0` | No |

## Security Architecture & Trust Boundaries

Kodo executes locally on your machine with explicit host-enforced boundaries:

1. **Execution Autonomy & Shell Approval**:
   - **Ask Mode**: Every `run_shell` invocation blocks on an in-memory Go channel until explicitly approved in the native GPU UI.
   - **Smart Auto Mode**: Only read-only or deterministic verification commands matching your explicit prefix allowlist (e.g., `go test`, `git status`, `git diff`) execute automatically; mutating or network commands pause for confirmation.
   - **Turbo Mode**: Opt-in per session for trusted sandboxes.
2. **Local Credential Permissions**:
   - Local configuration (`~/.kodo/config.json`), session transcripts (`~/.kodo/sessions.json`), and local memory (`~/.kodo/memory.json`) are written atomically with `0600` (`rw-------`) owner-only permissions inside a `0700` directory.
   - 1-click OpenKodo browser sign-in exchanges short-lived device or handoff codes over HTTPS and stores a scoped 30-day session token locally.
3. **Workspace & Snapshot Isolation**:
   - File tools validate paths relative to the active workspace root.
   - Pre-turn Git tree snapshots use a temporary `GIT_INDEX_FILE` so your real `.git/index` and staging area are never mutated during background checkpointing.

## Reporting a Vulnerability

Please **do not** open a public GitHub issue for security vulnerabilities.

Send a detailed report (reproduction steps, affected version, OS, and impact assessment) to:

- **Email**: `security@openkodo.ai`

We acknowledge vulnerability reports within **48 hours** and coordinate remediation and disclosure timelines directly with reporters.
