# Goutlook contracts and agent briefs

Repo: `/Users/torben/.t3/projects/goutlook` (module `goutlook`, Go 1.27.3, MyGo v1.0.0-beta.13).

## Toolchain

Always put Go 1.27.3 first on PATH:

```bash
export PATH=/Users/torben/.local/share/mise/installs/go/1.27.3/bin:$PATH
```

Reference checkouts (read-only):
- `/private/var/folders/39/qhl8205s57n8yc46j4w53y0h0000gn/T/opencode/msoutlook-mcp` — real Go MCP server/CLI. `internal/tools/*` lists every tool + args; `internal/api/*` returns exact result shapes; `internal/server/server.go` is the stdio JSON-RPC protocol.
- `/private/var/folders/39/qhl8205s57n8yc46j4w53y0h0000gn/T/opencode/mygo` — MyGo framework source, docs (`docs/ui/*.md`), examples (`examples/gallery`, `examples/todo`, `examples/native`).

## Package ownership (avoid cross-agent edits)

- `internal/mcp/` + `internal/mockmcp/` — Agent core (MCP client + in-process mock MCP server). No edits outside these dirs, except `go.mod`/`go.sum` only if strictly needed.
- `internal/outlook/` — Agent service (typed Outlook service on top of `mcp.Client`, parsers/errors/helpers + PBT tests). May edit `types.go` only to add fields/tags; do not remove/rename existing contract fields or `Service` methods without telling the lead.
- `internal/msoutlook/` — vendored msoutlook-mcp Go packages (upstream commit `1c08693`, import prefix rewritten to `goutlook/internal/msoutlook/...`, MIT `LICENSE`/`NOTICE` preserved); `internal/msoutlook/inprocess` exposes `NewServerTransport(*server.OutlookServer) io.ReadWriteCloser` and `NewClient() *mcp.Client` for in-process real mode. Do not remove upstream attribution or tests.
- `internal/appui/` — Agent UI (all native MyGo UI views, state, tests with `ui.Tester`). Must compile against `outlook.Service`. Do not edit `internal/outlook`, `internal/mcp`, `internal/mockmcp`.
- `main.go`, `internal/analyze/`, `README.md`, `mygo.json`, `resources/` — Agent integration (wires flags `--dev`, `--analyze`, mock/real transport, app lifecycle, headless analyzer, build verification).
- `docs/gaps.md` — lead/integration agent collects msoutlook-mcp gaps.

## MCP protocol (Agent core)

- Newline-delimited JSON-RPC 2.0 over stdin/stdout.
- Client: `mcp.NewClient(t io.ReadWriteCloser) *Client`; methods:
  - `Initialize(ctx) (*ServerInfo, error)` — sends `initialize` with `protocolVersion: "2025-06-18"`, `clientInfo: {"name":"goutlook","version":"0.1.0"}`, then `notifications/initialized`.
  - `ListTools(ctx) ([]Tool, error)`
  - `CallTool(ctx, name string, args map[string]any) (ToolResult, error)`
  - `Close() error`
  - Lazy auto-initialize before ListTools/CallTool if not initialized is convenient.
  - Concurrent CallTool safe, responses matched by JSON-RPC id, ignore/handle notifications, fail pending calls on EOF/close, context cancellation via `notifications/cancelled`.
- `mcp.NewExecTransport(command string, args ...string) (io.ReadWriteCloser, error)` spawns `msoutlook-mcp` (stderr malformed logs must not break stdout protocol). Close kills/waits process.
- `internal/mockmcp`: `NewServer(Options) *Server`, `Options{AllowSend bool; Now func() time.Time; Seed int64}`, `(*Server).NewClientTransport() io.ReadWriteCloser` (in-process pipes so tests/dev use the exact JSON-RPC framing without subprocesses).
- Mock server implements all 29 real tools, results match real API field names, stateful and deterministic, enforces guardrails:
  - Mutation tools require `confirm:true`: `send_draft`, `move_mail`, `mark_read`, `flag_mail`, `send_event_invites`, `respond_meeting`, `create_rule`, `toggle_rule`, `delete_rule` -> error `CONFIRM_REQUIRED`.
  - Sending (`send_draft`, `send_event_invites`, `reply_mail` with send=true) fails `ALLOW_SEND_DISABLED` unless `AllowSend`.
  - Invalid args -> `INVALID_ARGUMENT`; missing ids -> `NOT_FOUND`.
  - Tool error result: `isError:true`, `content:[{type:"text", text: "<JSON {error, message, suggestions?, retryable?}>"}]`. Success: `content:[{type:"text", text:"<JSON result>"}]`.
  - Rich fixtures: profile, folder tree with counts, 12+ mails, 6+ events relative to Now, 8 contacts, 3 rules. Deterministic IDs.

## Typed service (Agent service)

`internal/outlook/service.go`:
- `func NewMCPService(caller ToolCaller) *MCPService` implementing `Service`.
- Each method calls the corresponding real MCP tool name/args (see real repo `internal/tools`) and decodes JSON text from `result.Content[0].Text`.
- On `result.IsError` parse `{error, message, suggestions, retryable, hint}` into `*outlook.Error`; empty/odd text falls back to `CodeInternal`.
- Defaults: `limit` 20 when 0, etc, mirroring real tool defaults.
- Validate required inputs locally where the real tool would reject (`INVALID_ARGUMENT`).
- Pure helpers in `helpers.go`: `SplitRecipients`, `ValidateDraft`, `ValidateEventDraft`, `GroupEventsByDay`, `ToolName`.
- PBT tests with `pgregory.net/rapid` for parsing, error decoding, helpers, service calls against a fake `ToolCaller`; unit tests for all 29 tools arg/response mapping.

## Native UI (Agent UI)

- Package `appui`; entry `func New(svc outlook.Service, opts Options) *App`; `Options{Dev bool, Now func() time.Time}` (Now only used for date formatting; default time.Now); `func (a *App) View()` is the MyGo view function (pass as `ui.View(a.View)`). Optional exported methods for analyzer/tests to inspect state (e.g. `func (a *App) CurrentScreen() string`).
- Native MyGo UI only (no webview, no HTML). Follow MyGo beta.13 API; check `docs/ui/*.md` and `examples/gallery`.
- Screens: Mail (sidebar folders + message list + reading pane + search + compose/reply dialogs + mark read/unread, flag, move, attachment download, send draft with confirm), Calendar (events agenda/list grouped by day, event detail, free slots, new event draft dialog, respond accept/decline/tentative, send invites confirm), Contacts (search + detail), Rules (list, toggle, delete, create rule dialog), Account (profile, status, health, guardrails, sign in).
- Async data loading off the main thread: call service in goroutine, post results with `ui.Current().Post(...)` or `mygo.Window.Update` (see docs/ui/views). Handle loading/empty/error states; errors as inline banner + toast (map `ALLOW_SEND_DISABLED`, `CONFIRM_REQUIRED`, auth errors to friendly messages).
- Light/dark theme via `s.Palette` only; polished Outlook-like layout (left rail, folder sidebar, split mail view, clean typography, unread indicators, badges).
- Dev badge when `opts.Dev`.
- Tests using `ui.NewTester` (no window), one or more per screen with a fake `Service`; assert texts, clicks, typed input, dialogs; assert `tt.Untracked()` empty and no disposed memos. No real sleeps; use `tt.Advance` and test hooks to wait for async fake responses (fake methods should return immediately; goroutines post via context). Keep UI test-friendly.
- `ui.Tester` may need `ui.TakeTurn(t)` only with `t.Parallel`; don't parallelize UI tests unless needed.

## Integration (Agent integration)

- `main.go`: flags `--dev` (mock MCP in-process), `--analyze` headless self-check, `--allow-send` (mock/dev only), `--mcp-cmd` (external-server fallback; explicit flag selects `mcp.NewExecTransport(cmd)`, default command `msoutlook-mcp`), `--analyze-format text|json`.
- Dev mode when `--dev` or env `MYGO_DEV=1` or `GOUTLOOK_DEV=1`: use `mockmcp` + `NewClientTransport`; real mode default: vendored `internal/msoutlook/inprocess.NewServerTransport(nil)`; explicit `--mcp-cmd`: `mcp.NewExecTransport(cmd)`.
- `mygo.json` for app "Goutlook" identifier `com.t128n.goutlook`, version `0.1.0`, icon `resources/icon.png` (1024x1024).
- `--analyze` runs headless: (1) mock MCP protocol via real client, (2) service calls + state transitions + guardrails, (3) UI scenario through `ui.Tester` on appui view, (4) PBT smoke/property checks with fixed seed; prints PASS/FAIL summary; exit non-zero on failure.
- `go test ./...`, `go vet ./...`, `go build ./...`, `go tool mygo build` must pass. README documents usage, dev mock, analyze, architecture, gaps.
