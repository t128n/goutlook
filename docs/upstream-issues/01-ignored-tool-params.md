Several declared tool parameters are accepted (or defaulted) and then ignored, so callers cannot rely on the schema.

### Evidence

- `list_folders`: `internal/tools/mail_read.go:24-25` parses `max_depth` with `_ = Integer(args, "max_depth", 3, 1, 6)` then calls `api.ListFolders(3)`, hard-coding both the value and ignoring `mailbox`. `internal/api/mail_api.go:136-157` never reads `maxDepth` and returns a flat folder array rather than the tree documented in the tool description and `docs/reference/tools.md`.
- `search_mail`: `internal/tools/mail_read.go:115-138` exposes `folder` and `cursor` and computes `truncated`/`next_cursor`, but `internal/api/mail_api.go:302-326` (`SearchMail`) only sends `$top`, `$search`, `$select` and ignores `options.Folder`, `options.Cursor`, and never sets `next_cursor`. Result: folder-scoped search does nothing, `truncated` is always `false`, and pagination is impossible.
- `list_events`: `internal/tools/calendar_read.go:13-24` declares `calendar` but the handler never reads it and `api.ListEventsOptions` (`internal/api/calendar_api.go:56-60`) has no calendar field; it always queries `/me/calendarView`.
- `list_mail`: `mailbox` is in the schema (`internal/tools/mail_read.go:42`) but never forwarded to `api.ListMailOptions` (`internal/api/mail_api.go:159-166`).
- `create_draft`: `from_mailbox` is in the schema (`internal/tools/mail_write.go:20`) but never forwarded to `api.CreateDraftOptions`.

### Expected

Either implement the parameters end-to-end (folder-scoped search + cursor pagination, calendar filtering, depth-limited tree or flat-list docs correction, shared mailbox support) or remove them from the schemas and docs so clients know they are unsupported.

Found while integrating a desktop client (Goutlook) against all 29 tools.
