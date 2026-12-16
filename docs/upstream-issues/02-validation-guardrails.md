Tool argument validation and guardrails are inconsistent across mutation tools.

### Evidence

- **`respond_meeting` accepts any response string:** `internal/api/calendar_api.go:202-209` only checks `"accept"` and `"decline"`; everything else (including typos and even `"tentative"`) maps to `tentativelyAccept`. The schema (`internal/tools/calendar_write.go`) defines no enum, so invalid input silently succeeds instead of returning `INVALID_ARGUMENT`.
- **`respond_meeting` bypasses `allow_send`:** `send_response` defaults to `true`, so responding sends mail to the organizer even when `allow_send` is false. `internal/tools/calendar_write.go:80-96` only checks `confirm=true`; unlike `send_draft`/`reply_mail(send=true)` it never calls `sendAllowed(ctx.Guardrails)`.
- **`flag_mail` passes arbitrary `flag_status` through:** `internal/tools/mail_write.go:165-179` does not validate the documented enum (`flagged`, `complete`, `notFlagged`) before sending it to Graph (`internal/api/mail_api.go:548-555`).
- **`find_freeslots` / `find_freeslots_multi` hide API failures:** `internal/api/calendar_api.go:272-275` returns `types.Ok([]any{})` when `/me/findMeetingTimes` fails. Callers cannot distinguish "no free slots" from auth/network errors.
- **Malformed `list_mail` cursors are ignored:** `internal/api/mail_api.go:215-222` uses `fmt.Sscanf` and ignores parse errors, forwarding a non-numeric `$skip` instead of `INVALID_ARGUMENT`. `next_cursor` is also emitted whenever item count `>= limit`, even when the page is the last one.

### Expected

- Validate `response` as `accept|decline|tentative` and `flag_status` as the documented enum, returning `INVALID_ARGUMENT` for others.
- Apply the `allow_send` guardrail to `respond_meeting` when `send_response` would send email (or document why it is exempt).
- Propagate `find_freeslots` API errors as structured tool errors.
- Validate cursors as non-negative integers and only return `next_cursor` when more items remain.

Found while integrating a desktop client (Goutlook) against all 29 tools.
