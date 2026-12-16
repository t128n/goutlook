`download_attachment` builds the destination path from server-controlled attachment metadata without sanitizing it.

### Evidence

- `internal/api/mail_api.go:354-361`:
  - reads `name` from the Graph attachment, falls back to `attachment_<index>`,
  - joins it with `filepath.Join(options.DestDir, name)`,
  - writes the decoded bytes there.
  A malicious/odd attachment name containing `../` (or an absolute path on some platforms) can escape `dest_dir`.
- Schema marks `index` required (`internal/tools/mail_read.go`), but the handler defaults a missing `index` to `0` (`internal/tools/mail_read.go:153`).
- In `create_draft`, attachment read failures are silently skipped (`internal/api/mail_api.go:417-419`), so callers believe attachments were added when they were not.

### Expected

- Sanitize attachment filenames (e.g. `filepath.Base`, reject `.`/`..`/separators) and verify the resolved path stays inside `dest_dir`.
- Require `index` to be present or keep the default and adjust the schema/docs.
- Surface attachment read errors from `create_draft` instead of silently ignoring them.

Found while integrating a desktop client (Goutlook) against all 29 tools.
