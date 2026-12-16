# Goutlook

Goutlook is a native desktop Outlook client written in Go on [MyGo](https://github.com/egoist/mygo) native UI. It talks to Microsoft Graph through the tools exposed by [`msoutlook-mcp`](https://github.com/t128n/msoutlook-mcp) instead of embedding a web view. The msoutlook-mcp Go tool layer is vendored into Goutlook and runs in-process in real mode, so no external `msoutlook-mcp` binary is required; `--mcp-cmd` remains available as an external-server fallback.

The same typed Outlook service drives the app, the in-process mock server used for development, the embedded real Outlook tool layer, and the headless self-check (`--analyze`).

## Screens

- **Mail** — folder sidebar with unread/total badges, message list, search, reading pane with attachments, compose/reply drafts, mark read/unread, flag/unflag, move, attachment download, and confirmed send. Folder and search results follow every `next_cursor` page automatically, so Inbox and other folders load all messages (up to a 10,000-message safety cap) instead of stopping at the first 50.
- **Board** — native Kanban view where columns are Outlook mail folders rather than custom categories/statuses. Defaults start with Inbox, then up to four top-level non-system folders (for example Archive, Work, Receipts); the Columns dialog lets you pick any folders, including nested and system ones. Drag cards between columns or use a card's Move button to file the message via `move_mail` (`confirm: true`), which persists the move and refreshes column counts and cards. Each column follows `list_mail` pagination to load every message in the folder (up to a 10,000-message safety cap) with its own loading/error/retry/empty state; cards show sender, subject, received time, unread/attachment/importance markers, and open a detail dialog with the message body and attachments on click.
- **Calendar** — agenda grouped by day, event detail with attendees, free-slot finder for yourself or multiple attendees, new event draft, accept/decline/tentative responses, and send invites with confirmation.
- **Contacts** — search by name or email and view contact details.
- **Rules** — list inbox rules, enable/disable, delete, and create a rule with confirmation.
- **Account** — profile, session/auth status, health check, guardrails status (read-only), and sign-in actions.

Mutations and outbound mail are guarded by the service contract: state-changing tools require `confirm: true`, and sending additionally requires `allow_send` to be enabled on the server. In dev mode a `DEV` badge is shown in the header.

## Requirements

- Go 1.27.3 (`go 1.27.3` in `go.mod`; MyGo v1.0.0-beta.13 is pinned as a Go tool)
- For packaged builds: `go tool mygo build` (uses the pinned `github.com/egoist/mygo/cmd/mygo`)
- For real Outlook data: no external binary is required in the default real mode; Goutlook uses its vendored msoutlook-mcp tool layer in-process. Existing msoutlook-mcp config/session directories are reused (`MSOUTLOOK_MCP_HOME` overrides the directory). An external `msoutlook-mcp` binary is only needed if you explicitly pass `--mcp-cmd`.

Put Go first on `PATH` if you use a version manager, for example:

```bash
export PATH=/Users/torben/.local/share/mise/installs/go/1.27.3/bin:$PATH
```

## Quick start (dev mock)

No Microsoft account or MCP binary is needed in dev mode. Goutlook runs the deterministic in-process mock MCP server and talks to it over the same newline-delimited JSON-RPC 2.0 transport used for the real server.

```bash
go run . --dev
# or, using the MyGo dev runner (sets MYGO_DEV=1, which auto-enables mock mode)
go tool mygo dev
```

Other ways to enter dev mode:

```bash
GOUTLOOK_DEV=1 go run .
MYGO_DEV=1 go run .
```

Use `--allow-send` in dev mode to start the mock with sending enabled:

```bash
go run . --dev --allow-send
```

`--allow-send` is rejected in real mode with a clear error; the real server's own guardrails always apply.

## Real mode

Real mode runs the vendored msoutlook-mcp Go tool layer in-process over the same newline-delimited JSON-RPC 2.0 client seam as the external server; no `msoutlook-mcp` binary is needed:

```bash
go run .
```

Sign in from the Account screen (or the automatic re-authentication path); configuration and session files live in the same msoutlook-mcp paths (`~/.config/msoutlook-mcp` / `~/.local/state/msoutlook-mcp`, or `MSOUTLOOK_MCP_HOME`), so an existing `msoutlook-mcp setup` configuration/token continues to work. The embedded config defaults to `allow_send: false`; users enable sending by setting `"allow_send": true` in `config.json`. The vendored code keeps its MIT license and attribution in [`internal/msoutlook/`](internal/msoutlook/README.md).

External-server fallback: passing `--mcp-cmd` starts that command over stdio instead of the embedded tool layer:

```bash
go run . --mcp-cmd /path/to/msoutlook-mcp
```

Or launch the packaged app (`Goutlook.app`). If an explicitly requested external binary cannot be started, startup fails with exit code 1 and a message naming the command; if the server starts but a call fails, the UI shows the error inline and in a toast.

### Automatic re-authentication

When an MCP tool fails with `AUTH_REQUIRED`, `AUTH_EXPIRED`, or a refresh failure such as "HTTP refresh failed, and a new sign in request must be sent by the SPA sign in page", the typed service calls `outlook_login` with `force=false` once (single-flighted across concurrent requests) and then retries the interrupted tool once. `force=false` makes `msoutlook-mcp` refresh tokens over HTTP, fall back to headless browser SSO, and finally open the visible browser sign-in if needed, without deleting the existing session first. If re-authentication still fails, the original error surfaces and the banner offers Sign in.

## Flags

| Flag | Description |
|---|---|
| `--dev` | Use the in-process mock service. Also enabled automatically when `MYGO_DEV=1` or `GOUTLOOK_DEV=1`. |
| `--allow-send` | Dev/mock only: start the mock with `AllowSend=true`. Rejected in real mode. |
| `--mcp-cmd <path>` | Run an external MCP server command over stdio instead of the built-in in-process Outlook tool layer. Default command when the flag is given: `msoutlook-mcp`. |
| `--analyze` | Run the headless self-check and exit without opening a window. |
| `--json` | With `--analyze`, print the report as indented JSON. |
| `--analyze-format <text\|json>` | Alternative to `--json` for choosing report format. |
| `--analyze-real` | Also (or alone) run a protocol-only check against `--mcp-cmd`: `initialize` + `tools/list`, expecting the same 29 tools. Never calls authenticated tools or opens a browser. |

Argument parsing tolerates launcher arguments such as macOS `-psn_0_12345`, other unknown single-dash system flags, and anything after `--`.

## Headless checks

```bash
# Human-readable report (exit 0 when every check passes, 1 otherwise)
go run . --analyze

# Machine-readable report
go run . --analyze --json

# Include protocol-only check against the real server binary
go run . --analyze-real --mcp-cmd /path/to/msoutlook-mcp

# Dev mock with sending enabled (UI smoke checks the enabled guardrail)
go run . --analyze --allow-send
```

The default run executes 48 checks across six sections:

1. **protocol.mcp** — real `mcp.NewClient` against the mock transport: initialize, 29 tools, unknown-tool error (`INVALID_ARGUMENT`), `whoami` decoding.
2. **service.account / mail / calendar / contacts.rules** — end-to-end typed service workflows using freshly seeded mock servers, covering read/write paths, local validation, typed errors (`CONFIRM_REQUIRED`, `ALLOW_SEND_DISABLED`, `NOT_FOUND`, `INVALID_ARGUMENT`), state transitions, attachment download to a temp dir, both `allowSend=false` and `allowSend=true`, and automatic `outlook_login(force=false)` refresh plus retry after an HTTP/SPA refresh failure.
3. **properties** — deterministic seeded `math/rand` checks: `SplitRecipients` invariants, 30 random mail mutations with folder total/unread consistency against `list_folders` and item listings, search-result subset properties, and `GroupEventsByDay` partition/sort invariance under shuffles.
4. **ui.tester** — headless native UI smoke through `ui.NewTester` on `appui.App.View`: initial load with DEV badge/profile/folders/inbox, mail reading pane, calendar detail, contacts search/detail, rules, account/guardrails, a Board kanban flow (default columns, moving a card through the Move dialog with `move_mail` persistence, reloaded counts, card detail), and tester hygiene (`Untracked`, `DisposedMemos`, `OwnedWrites`, `StaticEffects`).
5. **protocol.real** (only with `--analyze-real`) — spawns `--mcp-cmd` and checks `initialize` and `tools/list` against the 29 expected tool names; fails clearly if the binary is missing.

Default clock is fixed at `2026-12-16T09:00:00Z` and the default property seed is `1`, so reports are reproducible.

## Tests

```bash
go test ./... -count=1
go vet ./...
go build ./...
```

- Unit tests cover the MCP client/transport, mock server, vendored msoutlook-mcp packages, in-process transport, typed service, helpers, and UI screens (via `ui.NewTester`).
- Property-based tests use [`pgregory.net/rapid`](https://github.com/pgregory/rapid) for parsing, helper, and mock/service invariants.
- `internal/analyze` and `main` have tests for the analyzer and flag parsing.
- The UI tests use MyGo's `ui.Tester` with no real window and no real sleeps.

## Build and package

```bash
# Host platform (macOS arm64 by default)
go tool mygo build

# All release targets from any machine
go tool mygo build -platform darwin/universal,linux/amd64,linux/arm64,windows/amd64,windows/arm64
```

Outputs per platform:

- `build/darwin-universal/Goutlook.app` and `goutlook-0.0.1-alpha.dmg` — universal macOS app and disk image
- `build/linux-amd64/` and `build/linux-arm64/` — executable, `.tar.gz` with `install.sh`, `.deb`, `.rpm`, and `PKGBUILD`
- `build/windows-amd64/` and `build/windows-arm64/` — `Goutlook.exe` plus `icon.png` (portable; the NSIS setup `.exe` is built on Windows or where `makensis` is installed)

The packaged binary supports the headless flags too:

```bash
build/darwin-universal/Goutlook.app/Contents/MacOS/Goutlook --analyze
```

App metadata lives in `mygo.json` (name `Goutlook`, identifier `com.t128n.goutlook`, version `0.0.1-alpha`); the app icon is `resources/icon.png`.

## Release 0.0.1-alpha

The release is published at [t128n/goutlook v0.0.1-alpha](https://github.com/t128n/goutlook/releases/tag/v0.0.1-alpha) with assets for macOS (universal DMG), Linux (amd64/arm64 tar.gz, deb, rpm), Windows (amd64/arm64 portable zip), and `checksums.txt`.

Releases are managed with [Sweet Release](https://github.com/chattocorp/sweet-release):

- `.sweet.yml` holds the package name, current version, `prerelease: alpha`, and the `version-files` entry that keeps `mygo.json` in sync.
- `.sweet.config.yml` defines change types; `.sweet/*.md` notes feed `sweet bump` and the generated `CHANGELOG.md`.
- `.github/workflows/ci.yml` runs formatting, vet, tests, build, and `--analyze` on every PR and main push, then calls `sweet-release`'s `tag.yml` on main; when a new version/tag is found, it fans out to `.github/workflows/release.yml`.
- `.github/workflows/release.yml` builds macOS universal, Linux (amd64/arm64), and Windows (amd64/arm64, including NSIS installers on the Windows runner) on native GitHub runners, writes `checksums.txt`, and publishes the GitHub Release with `sweet github release` (prerelease detection from the semver tag). It also supports manual `workflow_dispatch` with `dry_run=true` (default) to build assets without publishing.
- `.github/workflows/doctor.yml` validates release notes on pull requests; `.github/workflows/bump.yml` opens/updates the release PR after main pushes using `GITHUB_TOKEN` as `github-actions[bot]`. Merging a release PR changes `.sweet.yml`/`mygo.json` on main, which triggers CI → tag → release automatically. For release PRs to trigger PR CI/doctor runs, configure a `RELEASE_PR_TOKEN` PAT secret and pass it instead of `GITHUB_TOKEN` (set `pr-author` to the token owner).
- Local release commands:

```bash
sweet status
sweet doctor
printf 'Describe the change.\n' | sweet change . --type fix --stdin
sweet bump .
sweet git tag
sweet github release v0.0.1-alpha <assets...>
```

## Architecture

```text
main.go                     flags, dev/real wiring, MyGo window lifecycle, analyze entry
internal/msoutlook/         vendored msoutlook-mcp packages (MIT + NOTICE) + in-process transport
internal/mcp/               stdio JSON-RPC 2.0 MCP client + exec transport (msoutlook-mcp)
internal/mockmcp/           stateful in-process mock MCP server implementing all 29 tools
internal/outlook/           typed Outlook service on mcp.Client, error decoding, helpers
internal/appui/             native MyGo UI screens, state, and ui.Tester tests
internal/analyze/           headless self-check: protocol, workflows, properties, UI, real protocol
docs/contracts.md           package contracts and agent briefs
docs/gaps.md                msoutlook-mcp gaps found while building Goutlook
```

- `internal/msoutlook` vendors msoutlook-mcp's Go packages (`api`, `auth`, `authguards`, `browser`, `config`, `constants`, `diagnostics`, `events`, `server`, `setup`, `tokenrefresh`, `tools`, `types`, `utils`) at upstream commit `1c08693`, with imports rewritten and upstream tests kept; license/attribution live in `internal/msoutlook/{LICENSE,NOTICE,README.md}`. `internal/msoutlook/inprocess` connects a vendored `server.OutlookServer` session to `internal/mcp` over in-memory pipes, preserving the JSON-RPC protocol, 29-tool catalog, guardrails and error envelope.
- `internal/mcp` is transport/protocol only: `NewClient(io.ReadWriteCloser)` matches responses by id, supports concurrent calls, lazy init, cancellation, and `NewExecTransport` for subprocesses.
- `internal/mockmcp` mirrors the real server's 29 tool names, argument validation, response field names, guardrails, and error envelope (`isError: true`, JSON `{error, message, suggestions?, retryable?, hint?}`).
- `internal/outlook` maps each typed method to its MCP tool, validates inputs locally where appropriate, turns tool errors into `*outlook.Error` with helpers `SplitRecipients`, `ValidateDraft`, `ValidateEventDraft`, `GroupEventsByDay`, `ToolName`, and automatically refreshes expiring sessions through `outlook_login(force=false)` with one retry when token refresh fails.
- `internal/appui` is native MyGo UI only; async service calls run off the UI thread and post results back.
- `internal/analyze` is headless and depends on no window; `main` exits through the analyze path before creating any MyGo window.

### Dev mock data and guardrails

The mock seeds deterministic fixtures relative to `Now`: 8 folders (including nested `Work/Projects`), 17 messages across folders with attachments, 8 calendar events, 8 contacts, and 3 inbox rules.

- Mutation tools (`send_draft`, `move_mail`, `mark_read`, `flag_mail`, `send_event_invites`, `respond_meeting`, `create_rule`, `toggle_rule`, `delete_rule`) require `confirm: true` and otherwise return `CONFIRM_REQUIRED`.
- `send_draft`, `send_event_invites`, and `reply_mail` with `send: true` return `ALLOW_SEND_DISABLED` unless the mock was started with `AllowSend: true` (`--allow-send` in dev).
- Unknown IDs return `NOT_FOUND`; invalid arguments return `INVALID_ARGUMENT`; unknown tools return an `isError` result with `INVALID_ARGUMENT`.
- `create_draft` never sends. `respond_meeting` matches the mock contract (confirm-gated; no allow-send check in the mock, mirroring a gap noted in `docs/gaps.md`).

## Limitations and known upstream gaps

Goutlook is limited by the tools `msoutlook-mcp` exposes today. Notable gaps documented with evidence in [`docs/gaps.md`](docs/gaps.md):

- No mail delete/trash, edit-draft, forward, bulk actions, conversation view, or categories; replies lack Cc/Bcc/attachments. Because msoutlook-mcp has no categories or custom status field, the Board's Kanban states are mail folders: moving a card calls `move_mail` to file the message in the destination folder (upstream gap #37).
- `list_folders` in msoutlook-mcp only queries top-level `/me/mailFolders` and ignores `max_depth`/`mailbox` ([#34](https://github.com/t128n/msoutlook-mcp/issues/34)); Goutlook requests depth 6 and displays every folder returned, but nested folders beyond what the server returns require the upstream fix.
- No calendar event update/delete/cancel, recurrence/all-day/reminder fields on draft creation, or list-calendars tool.
- No contact create/update/delete; rules can only be created from raw Graph JSON and cannot be edited or reordered.
- `guardrails_status` is read-only; enabling sending requires editing the server config.
- Server-side parameter issues: some tool parameters are ignored (`max_depth`, `mailbox`, search `folder`/`cursor`, calendar `calendar`), `find_freeslots*` swallow API errors as empty success, `download_attachment` does not sanitize server-provided filenames, and some documented field/error names differ from runtime.
- Folder counts are not returned by `list_mail`/mutations, so clients refresh `list_folders` after changes.
- HTML mails are shown as plain text: the UI lets `msoutlook-mcp` strip HTML bodies (basic tag stripping fallback) instead of rendering rich HTML, and compose/reply drafts are plain text. No webview is used.
- Real-mode end-to-end smoke against authenticated Outlook data is not automated here; `--analyze-real` verifies the external `--mcp-cmd` protocol and tool catalog without signing in. The default in-process tool layer is covered by offline service tests (status, health, guardrails, confirm/allow-send errors, protocol catalog) and its vendored package tests.

The gaps above were reported upstream as issues [#34](https://github.com/t128n/msoutlook-mcp/issues/34), [#35](https://github.com/t128n/msoutlook-mcp/issues/35), [#36](https://github.com/t128n/msoutlook-mcp/issues/36), [#37](https://github.com/t128n/msoutlook-mcp/issues/37) and [#38](https://github.com/t128n/msoutlook-mcp/issues/38); drafts live in `docs/upstream-issues/`.
