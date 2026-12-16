# Goutlook agent wiki

Shared memory for agents working on goutlook. Claims are historical: dated, cite commits/issues.

## Decisions

- [2026-12-16 — Own the Outlook stack, cache locally](decisions/2026-12-16-integrated-outlook-stack.md) — vendor msoutlook-mcp in-process, add pure-Go SQLite/FTS5 cache, drafts/scheduled send, Ctrl+K switcher, agent MCP server. Spec: t128n/goutlook issue on 2026-12-16, published as https://github.com/t128n/goutlook/issues/2.

## Subsystems

- [Architecture pointers](architecture.md) — where outlook service, appui, mockmcp, analyzer live (as of `t128n/goutlook@4f2e144`, 2026-12-16).
