While building a native desktop Outlook client on top of the 29 MCP tools, these capabilities were missing and had to be omitted or worked around in the UI.

### Mail

- **Delete / trash:** no tool to delete or move mail (other than `move_mail`), so there is no way to remove a message or empty Deleted Items.
- **Edit / delete drafts:** `create_draft` creates a draft and `send_draft` sends it, but there is no way to update or delete an existing draft. Compose flows cannot support editing saved drafts.
- **Forward:** `reply_mail` supports reply/reply-all, no forward. Reply also lacks Cc/Bcc/attachments.
- **Flag readback:** `flag_mail` sets flag status, but `list_mail` / `read_mail` never return a flag field, so clients cannot render existing flagged state after reload.
- **Bulk and conversation actions:** no mark-all-read, bulk move, or conversation/thread listing despite `conversation_id` on summaries.

### Calendar

- **Update / delete / cancel event:** only `create_event_draft`, `send_event_invites`, and `respond_meeting` exist. Events cannot be edited, deleted, or cancelled.
- **Richer event fields:** `create_event_draft` only accepts subject/start/end/location/body/attendees (UTC times, no recurrence, all-day, reminder, importance, or online meeting).
- **Calendars:** no tool to list calendars, and `list_events` ignores its `calendar` parameter.

### Contacts and rules

- No create/update/delete contact tools.
- Rules can only be created from raw Graph `conditions`/`actions` JSON, then toggled or deleted. No edit, get-single-rule, or reorder tool.

### Session and guardrails

- `guardrails_status` is read-only; there is no tool to toggle `allow_send` (clients must tell users to hand-edit `config.json`).
- No explicit logout/clear-session tool (`outlook_login` with `force=true` is the only way) or token-refresh tool.

### Expected

At minimum for a usable desktop client: delete/trash mail, update/delete draft, forward, flag status in `list_mail`/`read_mail`, update/delete/cancel event, and a supported way to manage the `allow_send` guardrail (or document it as intentionally out of scope).

Found while integrating Goutlook (native MyGo client) against all 29 tools.
