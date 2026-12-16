# 2026-12-16 — Own the Outlook stack, cache locally

User decision (2026-12-16) informed by `danieldaeschle/rusty-teams`:

- Vendor msoutlook-mcp Go code into goutlook and call it in-process; keep `--mcp-cmd` as fallback (no subprocess needed in real mode).
- Local cache + offline full-text search in pure-Go SQLite FTS5 (`modernc.org/sqlite`).
- Persistent drafts + scheduled send.
- Ctrl+K switcher + keyboard shortcuts + shortcuts overlay.
- Local MCP server exposing goutlook's cache/drafts to agents; agents never send, humans confirm.
- Issue tracker for specs/tickets: GitHub issues on `t128n/goutlook`.
- Wiki location: `docs/agents/wiki`.
