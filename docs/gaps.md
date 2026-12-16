# msoutlook-mcp gaps found while building Goutlook

Findings from building the Goutlook native client against `t128n/msoutlook-mcp` (`main`, cloned 2026-12-16, commit at migration PR #33).
Evidence paths are in the msoutlook-mcp repository.

Reported upstream on 2026-12-16 as:
- [#34 ignored tool parameters](https://github.com/t128n/msoutlook-mcp/issues/34)
- [#35 validation and guardrails](https://github.com/t128n/msoutlook-mcp/issues/35)
- [#36 attachment path safety](https://github.com/t128n/msoutlook-mcp/issues/36)
- [#37 missing desktop-client capabilities](https://github.com/t128n/msoutlook-mcp/issues/37)
- [#38 docs/runtime drift](https://github.com/t128n/msoutlook-mcp/issues/38)

## Bugs / ignored parameters

1. **`list_folders` ignores `max_depth` and `mailbox`; returns a flat list, not a tree.**
   - `internal/tools/mail_read.go:24-25`: `_ = Integer(args, "max_depth", 3, 1, 6)` then `api.ListFolders(3)` hard-codes depth and ignores `mailbox`.
   - `internal/api/mail_api.go:136-157`: `ListFolders(maxDepth ...int)` never reads `maxDepth`; it calls `/me/mailFolders` and returns a flat array.
   - Docs (`README`, `docs/reference/tools.md`) describe a folder tree with `folders`, folder IDs/names/counts. Actual result is a flat `[{id,name,unread_count,total_count,parent_id}]` array.

2. **`search_mail` ignores `folder` and `cursor`; paging metadata is never produced.**
   - `internal/tools/mail_read.go:115-126` exposes `folder` and `cursor` and returns `truncated` / `next_cursor`.
   - `internal/api/mail_api.go:302-326` (`SearchMail`) ignores both `options.Folder` and `options.Cursor`; it always searches `/me/messages` with `$top=limit` and returns only `items`.
   - Result: `truncated` is always `false`, `next_cursor` is never set, and folder-scoped search is impossible.

3. **`list_events` declares `calendar` but ignores it.**
   - `internal/tools/calendar_read.go:16-24`: schema has `calendar`, but the handler never reads it and passes no calendar to `api.ListEvents`.
   - `internal/api/calendar_api.go:56-92`: `ListEventsOptions` has no calendar field; always queries `/me/calendarView`.

4. **Shared-mailbox parameters are dead ends.**
   - `list_mail` declares `mailbox` (`internal/tools/mail_read.go:42`), but the handler never forwards it and `api.ListMailOptions` (`internal/api/mail_api.go:159-166`) has no mailbox field.
   - `create_draft` declares `from_mailbox` (`internal/tools/mail_write.go:20`), but the handler never forwards it and `api.CreateDraftOptions` has no such field.

5. **`respond_meeting` silently maps invalid responses to tentative accept.**
   - `internal/api/calendar_api.go:202-207`: only `"accept"` and `"decline"` are checked; every other value (including `"tentative"` and typos) uses `tentativelyAccept`. Tool schema (`internal/tools/calendar_write.go`) does not enforce the enum either.

6. **`flag_mail` does not validate `flag_status`, and flag state is never readable back.**
   - `internal/tools/mail_write.go` passes any string to `api.FlagMail` (`internal/api/mail_api.go:548-555`), which sends it straight to Graph as `flagStatus`.
   - `list_mail` / `read_mail` mappings (`internal/api/mail_api.go:52-77`) return `importance` and `is_read` but no `flag` / `flag_status`, so a client cannot show current flag state after setting it.

7. **`find_freeslots` / `find_freeslots_multi` swallow API errors as empty success.**
   - `internal/api/calendar_api.go:272-275`: if `/me/findMeetingTimes` fails, it returns `types.Ok([]any{})`. Callers cannot distinguish "no free slots" from auth/network failure.

8. **`download_attachment` writes server-controlled attachment name without sanitizing.**
   - `internal/api/mail_api.go:361`: `filepath.Join(options.DestDir, name)` with `name` from Graph attachment metadata (`internal/api/mail_api.go:354-361`). A name containing `../` can escape `dest_dir`.

9. **`send_event_invites` only PATCHes `isDraft:false`.**
   - `internal/api/calendar_api.go:183-193`: sending invites is modeled as a draft flag flip; there is no explicit invite-send endpoint/confirmation or way to update the event before sending. Worth verifying behavior with Graph for events that already have attendees.

10. **`respond_meeting` has no allow-send guardrail check despite `send_response` defaulting to true.**
    - `internal/tools/calendar_write.go:80-96` only requires `confirm=true`; `send_response` defaults to true in the schema, so a client can send a response email even when `allow_send` is false, unlike `send_draft`/`reply_mail(send=true)`.

11. **`list_mail` cursor parsing ignores malformed cursors; exact-end pages report `truncated`.**
    - `internal/api/mail_api.go:215-222` uses `fmt.Sscanf` and ignores errors, passing a non-numeric `$skip` through to Graph instead of `INVALID_ARGUMENT`. `next_cursor` is emitted whenever returned item count `>= limit`, even when no items remain.

12. **`download_attachment` defaults missing `index` to 0 despite schema requiring it; unreadable draft attachments are silently skipped.**
    - `internal/tools/mail_read.go:153` uses `Integer(args, "index", 0, 0, 100)`.
    - `internal/api/mail_api.go:417-419` continues on attachment read errors during `create_draft` with no warning/error.

13. **Docs and runtime disagree on error/result names.**
    - `docs/reference/tools.md` uses `CONFIRMATION_REQUIRED` while the implementation returns `CONFIRM_REQUIRED` (`internal/tools/guardrails.go:18`, asserted in `internal/tools/registry_test.go:66`).
    - Rule/mutation docs describe `status` fields (e.g. `{rule_id, status:"CREATED"}`) but implementations return `{ok, id}` / `{ok, rule_id, enabled}` / `{ok, entry_id}` (`internal/tools/rules.go:44-68`, `internal/tools/mail_write.go`).

## Missing capabilities for a full desktop client

14. **Mail lifecycle gaps:** no delete/trash/permanent-delete, no edit-draft, no forward, no bulk actions (mark all read, bulk move), no conversation/thread view, no categories or custom status field. A new mail flow can create a draft and send it, but a draft cannot be edited or deleted through MCP. Goutlook's Board Kanban works around the missing categories/status by treating mail folders as states/columns: moving a card persists via `move_mail`, not a label change.
15. **Reply gaps:** `reply_mail` has no cc/bcc/attachments and no forward variant.
16. **Calendar gaps:** no update/edit event, no delete/cancel event, no recurrence/all-day/reminder/importance/online-meeting fields on `create_event_draft`, no list-calendars tool, no single-event delete.
17. **Contacts/rules gaps:** no create/update/delete contact; rules can only be created from raw Graph JSON, toggled or deleted — no get-single-rule, edit, or reorder.
18. **Guardrails gap:** `guardrails_status` is read-only; no MCP tool to toggle `allow_send` (must hand-edit `config.json`). `outlook_login` with `force=true` is the only way to clear the session; no explicit logout/token refresh tool.
19. **Folder counts staleness:** `list_mail` / mutations return no updated folder counts, so clients must re-call `list_folders`; acceptable but worth documenting.
