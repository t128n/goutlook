# Agent notes

Goutlook is a Go/MyGo native desktop Outlook client using `msoutlook-mcp`. See `README.md` for usage and architecture.

## Development

- Put Go 1.27.3 first on `PATH` (for mise: `export PATH=/Users/torben/.local/share/mise/installs/go/1.27.3/bin:$PATH`).
- Run `go test ./... -count=1`, `go vet ./...`, and `go run . --analyze` before finishing.
- Use the mock MCP server (`--dev` or `MYGO_DEV=1`) for development; never fake unsupported MCP tools.

## Releases

Releases are managed with [Sweet Release](https://github.com/chattocorp/sweet-release).

- Every user-facing change needs a release note for the root package, committed with the change:
  `printf 'Describe the change.\n' | sweet change . --type <type> --stdin`
- Types are configured in `.sweet.config.yml`. Add `breaking: true` to a note's frontmatter for breaking changes.
- Write notes for users of the app, not for maintainers.
- Run `sweet doctor` before finishing; it must pass.
- Do not edit versions or changelogs by hand. Release PRs do that. The manifest in `.sweet.yml` is the source of truth and updates `mygo.json` through `version-files`.
- `bump.yml` requires a `RELEASE_PR_TOKEN` repository secret with Contents and Pull requests write access, and an Actions repository variable `SWEET_BUMP_ENABLED=true` to run on pushes to `main` (or trigger it manually with `workflow_dispatch`).
