# Vendored msoutlook-mcp

These packages are vendored from [`t128n/msoutlook-mcp`](https://github.com/t128n/msoutlook-mcp) at commit `1c08693` (branch `fix/list-folders-recursive`, 2026-12-16). They keep the upstream package layout and tests; only the import path prefix was rewritten from `github.com/t128n/msoutlook-mcp/internal/...` to `goutlook/internal/msoutlook/...`.

Goutlook calls this tool layer in-process in real mode through `internal/msoutlook/inprocess`, using the same newline-delimited JSON-RPC 2.0 protocol as the external `msoutlook-mcp` binary. `--mcp-cmd` remains as an external-subprocess fallback.

## License and attribution

- `LICENSE` — MIT License, Copyright (c) 2026 torben haack [ t128n ]
- `NOTICE` — msoutlook-mcp copyright and attribution to `outlook-com-mcp` (Copyright (c) 2026 Astral0, MIT), whose tool inventory, write-guardrail model and documented Outlook gotchas the upstream project derives from.
