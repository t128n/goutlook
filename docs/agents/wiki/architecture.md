# Architecture pointers (as of `t128n/goutlook@4f2e144`, 2026-12-16)

- `main.go` — flags (`--dev`, `--analyze`, `--mcp-cmd`, `--allow-send`), `buildService` wires typed service to mock MCP or `msoutlook-mcp` subprocess.
- `internal/outlook` — `Service` interface and `MCPService` (MCP tools -> typed structs), pure helpers, pagination.
- `internal/mcp` — JSON-RPC stdio MCP client + exec transport.
- `internal/mockmcp` — deterministic in-process mock of all 29 tools; dev + tests.
- `internal/appui` — MyGo native UI (Mail, Board, Calendar, Contacts, Rules, Account); signals; `ui.Tester` tests.
- `internal/analyze` — headless `--analyze` report (protocol, service workflows, properties, UI smoke).
- `docs/contracts.md` — agent/package contracts; `docs/gaps.md` — upstream msoutlook-mcp gaps (2026-12-16).
- Reference checkout of upstream msoutlook-mcp: `/private/var/folders/39/qhl8205s57n8yc46j4w53y0h0000gn/T/opencode/msoutlook-mcp` (branch `fix/list-folders-recursive`, 2026-12-16).
- Reference checkout of MyGo framework: `/private/var/folders/39/qhl8205s57n8yc46j4w53y0h0000gn/T/opencode/mygo`.
