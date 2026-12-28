# Contributing to Kodo

Thank you for contributing to **Kodo**, OpenKodo's native GPU AI Agent IDE.

## Engineering Principles

1. **100% Pure Go (`CGO_ENABLED=0`)**:
   - All packages must compile cleanly with `CGO_ENABLED=0` across `darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64`, and `windows/amd64`.
   - Native GPU UI rendering (`Metal` / `Direct3D 11` / `Vulkan`) and `libghostty-vt` terminal bindings are loaded dynamically without CGO toolchains.
2. **Dynamic `/models` Discovery**:
   - Never hardcode or inject synthetic model aliases into provider model pickers. Display the exact models returned by each provider's `/models` endpoint.
3. **Prefix-Stable KV Cache Discipline**:
   - Keep the system prompt at message index `0` deterministic and immutable across turns inside a session. Dynamic per-turn hints belong in turn-level context, never in the frozen system prefix.

## Local Development

```bash
# 1. Build native binary
make build

# 2. Run static analysis and tests
make vet
make test

# 3. Run GPU frame, token-efficiency, and Git snapshot benchmarks
make bench
```

## Pull Request Checklist

- [ ] `make vet` and `make test` pass cleanly.
- [ ] New UI or agent capabilities include deterministic tests.
- [ ] Cross-platform `CGO_ENABLED=0` builds succeed (`darwin`, `linux`, `windows`).
