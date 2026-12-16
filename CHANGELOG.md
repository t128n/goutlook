# Goutlook Changelog

## 0.0.1-alpha

### Features

- Native desktop Outlook client drawn with MyGo native UI (no webview), talking to Microsoft Graph through the 29 tools of `msoutlook-mcp` over stdio JSON-RPC.
- Mail: folder sidebar, message list, search, reading pane with attachments and download, compose/reply drafts, confirmed send, mark read/unread, flag/unflag, and move.
- Board: Kanban view whose columns are Outlook mail folders; drag cards between columns or use the Move dialog to file messages with `move_mail`, with a folder column picker and mail detail dialog.
- Calendar: agenda grouped by day, event detail with attendees, accept/decline/tentative responses, send invites with confirmation, free/busy slot finder for yourself or multiple attendees, and new event drafts.
- Contacts search and details; inbox rules list, toggle, delete, and create; account profile, session status, health check, guardrails status, and sign-in actions.
- Development mock mode with a deterministic stateful mock MCP server covering all 29 tools and guardrails, enabled with `--dev` or `MYGO_DEV=1` / `go tool mygo dev`.
- Headless `--analyze` self-checks (protocol, service workflows, seeded property checks, native `ui.Tester` smoke) and `--analyze-real` protocol validation against a real `msoutlook-mcp` binary.

### Fixes

- Initial alpha release for macOS (universal), Windows (amd64, arm64), and Linux (amd64, arm64).
