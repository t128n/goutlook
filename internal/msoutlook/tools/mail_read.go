package tools

import (
	"goutlook/internal/msoutlook/api"
)

const (
	defaultLimit = 20
	maxLimit     = 100
)

var listSorts = []string{"newest", "oldest"}

func MailReadTools(ctx ToolContext) []ToolDefinition {
	return []ToolDefinition{
		Tool(
			"list_folders",
			"Tree of Outlook folders, up to max_depth levels. Read-only.",
			SchemaObject(map[string]any{
				"max_depth": NumberProp("maximum exploration depth (default 3, max 6)", map[string]any{"default": 3, "minimum": 1, "maximum": 6}),
				"mailbox":   StringProp("optional store DisplayName or SMTP address"),
			}, nil),
			func(args map[string]any) ToolResponse {
				maxDepth := Integer(args, "max_depth", 3, 1, 6)
				res := api.ListFolders(maxDepth)
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(res.Value)
			},
		),
		Tool(
			"list_mail",
			"List recent mail from a folder. Summaries only, never a body. Returns truncated and coverage so a capped window is visible.",
			SchemaObject(map[string]any{
				"folder":      StringProp("'inbox' (default), 'sent', 'drafts', a sub-folder name, or a full path"),
				"limit":       NumberProp("maximum number of mails (default 20, max 100)", map[string]any{"default": defaultLimit, "minimum": 1, "maximum": maxLimit}),
				"unread_only": BooleanProp("only return unread items", map[string]any{"default": false}),
				"since_iso":   StringProp("only mail received at or after this ISO 8601 time"),
				"sort":        StringProp("newest (default) or oldest first", map[string]any{"enum": []string{"newest", "oldest"}, "default": "newest"}),
				"cursor":      StringProp("opaque next_cursor from the previous page"),
				"mailbox":     StringProp("optional store DisplayName or SMTP address"),
			}, nil),
			func(args map[string]any) ToolResponse {
				folder := OptionalString(args, "folder")
				if folder == "" {
					folder = "inbox"
				}
				limit := Integer(args, "limit", defaultLimit, 1, maxLimit)
				unreadOnly := Boolean(args, "unread_only", false)
				sinceISO := OptionalString(args, "since_iso")
				sort := OneOf(args, "sort", listSorts, "newest")
				cursor := OptionalString(args, "cursor")
				res := api.ListMail(api.ListMailOptions{
					Folder:     folder,
					Limit:      limit,
					UnreadOnly: unreadOnly,
					SinceISO:   sinceISO,
					Sort:       sort,
					Cursor:     cursor,
				})
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				itemsRaw := res.Value["items"]
				items := asItems(itemsRaw)
				itemMaps := make([]map[string]any, 0, len(items))
				for _, item := range items {
					if m, ok := item.(map[string]any); ok {
						itemMaps = append(itemMaps, m)
					}
				}
				out := map[string]any{
					"folder":    folder,
					"count":     len(items),
					"truncated": res.Value["next_cursor"] != nil,
					"coverage":  coverage(itemMaps),
					"items":     items,
				}
				if next, ok := res.Value["next_cursor"]; ok {
					out["next_cursor"] = next
				}
				return OK(out)
			},
		),
		Tool(
			"read_mail",
			"Read one mail by its entry_id. Body, recipients, flags and attachments.",
			SchemaObject(map[string]any{
				"entry_id":       StringProp("message ID"),
				"include_html":   BooleanProp("include raw HTML body", map[string]any{"default": false}),
				"max_body_bytes": NumberProp("maximum bytes for body (default 50000)"),
				"attachments":    StringProp("attachment handling mode", map[string]any{"enum": []string{"none", "metadata", "base64"}, "default": "metadata"}),
			}, []string{"entry_id"}),
			func(args map[string]any) ToolResponse {
				entryID := RequireString(args, "entry_id")
				includeHTML := Boolean(args, "include_html", false)
				maxBodyBytes := Integer(args, "max_body_bytes", 50000, 0, 500000)
				attachments := OneOf(args, "attachments", []string{"none", "metadata", "base64"}, "metadata")
				res := api.ReadMail(api.ReadMailOptions{
					EntryID:      entryID,
					IncludeHTML:  includeHTML,
					MaxBodyBytes: maxBodyBytes,
					Attachments:  attachments,
				})
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(res.Value)
			},
		),
		Tool(
			"search_mail",
			"Search mail across folders using keywords or queries.",
			SchemaObject(map[string]any{
				"query":  StringProp("search query string"),
				"folder": StringProp("folder to search in (default entire mailbox)"),
				"limit":  NumberProp("maximum items (default 20, max 100)", map[string]any{"default": defaultLimit, "minimum": 1, "maximum": maxLimit}),
				"cursor": StringProp("pagination cursor"),
			}, []string{"query"}),
			func(args map[string]any) ToolResponse {
				query := RequireString(args, "query")
				folder := OptionalString(args, "folder")
				limit := Integer(args, "limit", defaultLimit, 1, maxLimit)
				cursor := OptionalString(args, "cursor")
				res := api.SearchMail(api.SearchMailOptions{Query: query, Folder: folder, Limit: limit, Cursor: cursor})
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				items := asItems(res.Value["items"])
				out := map[string]any{
					"query":     query,
					"count":     len(items),
					"truncated": res.Value["next_cursor"] != nil,
					"items":     items,
				}
				if next, ok := res.Value["next_cursor"]; ok {
					out["next_cursor"] = next
				}
				return OK(out)
			},
		),
		Tool(
			"download_attachment",
			"Download an attachment by message ID and attachment index.",
			SchemaObject(map[string]any{
				"entry_id": StringProp("message ID"),
				"index":    NumberProp("attachment index (0-based)"),
				"dest_dir": StringProp("local directory to save file"),
			}, []string{"entry_id", "index", "dest_dir"}),
			func(args map[string]any) ToolResponse {
				entryID := RequireString(args, "entry_id")
				index := Integer(args, "index", 0, 0, 100)
				destDir := RequireString(args, "dest_dir")
				res := api.DownloadAttachment(api.DownloadAttachmentOptions{EntryID: entryID, Index: index, DestDir: destDir})
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(res.Value)
			},
		),
	}
}

func asItems(raw any) []any {
	if arr, ok := raw.([]any); ok {
		return arr
	}
	return []any{}
}
