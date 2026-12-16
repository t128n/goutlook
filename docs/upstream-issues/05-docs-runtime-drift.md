`docs/reference/tools.md` disagrees with runtime behavior in several places, which caused client integration bugs.

### Examples

- Error code name: docs use `CONFIRMATION_REQUIRED` (e.g. `docs/reference/tools.md:226`), runtime returns `CONFIRM_REQUIRED` (`internal/tools/guardrails.go:18`, asserted in `internal/tools/registry_test.go:66`).
- Result shapes: docs describe `{rule_id, status:"CREATED"}` / `{rule_id, status:"UPDATED"}` style responses (`docs/reference/tools.md:473,491`), while handlers return `{ok, id}` / `{ok, rule_id, enabled}` (`internal/tools/rules.go:44-68`) and `{ok, entry_id}` shapes for mail mutations.
- `list_folders`: docs/README describe a folder tree with `{folders}`, runtime returns a flat array `[{id,name,unread_count,total_count,parent_id}]` and ignores `max_depth`/`mailbox` (`internal/tools/mail_read.go:23-31`, `internal/api/mail_api.go:136-157`).
- `search_mail`: docs expose pagination/folder parameters, runtime ignores both and never returns `next_cursor` (`internal/api/mail_api.go:302-326`).
- `respond_meeting`: docs describe an enum and `INVALID_ARGUMENT`, runtime accepts any string and maps unknown values to tentative accept.

### Expected

Update the reference to match actual runtime error codes/result shapes (or change runtime to match docs), and note unsupported parameters until they are implemented. Running `go run ./cmd/docs-check` should catch field/code name drift.

Found while integrating Goutlook (native MyGo client).
