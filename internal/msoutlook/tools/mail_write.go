package tools

import (
	"goutlook/internal/msoutlook/api"
)

func MailWriteTools(ctx ToolContext) []ToolDefinition {
	return []ToolDefinition{
		Tool(
			"create_draft",
			"Create a draft in Outlook's Drafts folder. Never sends.",
			SchemaObject(map[string]any{
				"to":           StringProp("recipient(s), separated by ',' or ';'"),
				"subject":      StringProp("mail subject"),
				"body":         StringProp("body, plain text or HTML"),
				"cc":           StringProp("optional Cc recipients"),
				"bcc":          StringProp("optional Bcc recipients"),
				"html":         BooleanProp("interpret body as HTML", map[string]any{"default": false}),
				"attachments":  ArrayProp("absolute paths to local files"),
				"from_mailbox": StringProp("shared mailbox address or DisplayName"),
			}, []string{"to", "subject", "body"}),
			func(args map[string]any) ToolResponse {
				to := splitRecipients(RequireString(args, "to"))
				cc := splitRecipients(OptionalString(args, "cc"))
				bcc := splitRecipients(OptionalString(args, "bcc"))
				subject := RequireString(args, "subject")
				body := RequireString(args, "body")
				html := Boolean(args, "html", false)
				attachments := StringList(args, "attachments")
				res := api.CreateDraft(api.CreateDraftOptions{
					To:          to,
					Cc:          cc,
					Bcc:         bcc,
					Subject:     subject,
					Body:        body,
					HTML:        html,
					Attachments: attachments,
				})
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{
					"ok":            true,
					"entry_id":      res.Value["entry_id"],
					"to":            to,
					"cc":            cc,
					"bcc":           bcc,
					"subject":       subject,
					"drafts_folder": "Drafts",
				})
			},
		),
		Tool(
			"send_draft",
			"Send an existing draft. Requires confirm=true and allow-send enabled.",
			SchemaObject(map[string]any{
				"entry_id": StringProp("message ID of draft"),
				"confirm":  BooleanProp("must be true to send", map[string]any{"default": false}),
			}, []string{"entry_id"}),
			func(args map[string]any) ToolResponse {
				entryID := RequireString(args, "entry_id")
				confirmed := Boolean(args, "confirm", false)
				if !confirmed {
					return confirmRequired("send_draft")
				}
				if blocked := sendAllowed(ctx.Guardrails); blocked != nil {
					return *blocked
				}
				res := api.SendDraft(entryID)
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{"ok": true, "entry_id": entryID, "sent": true})
			},
		),
		Tool(
			"reply_mail",
			"Reply to a mail. By default creates a draft. Direct sending requires confirm=true and allow-send.",
			SchemaObject(map[string]any{
				"entry_id":  StringProp("message ID to reply to"),
				"body":      StringProp("reply message body"),
				"reply_all": BooleanProp("reply to all recipients", map[string]any{"default": false}),
				"html":      BooleanProp("interpret body as HTML", map[string]any{"default": false}),
				"send":      BooleanProp("send immediately instead of drafting", map[string]any{"default": false}),
				"confirm":   BooleanProp("must be true if send=true", map[string]any{"default": false}),
			}, []string{"entry_id", "body"}),
			func(args map[string]any) ToolResponse {
				entryID := RequireString(args, "entry_id")
				body := RequireString(args, "body")
				replyAll := Boolean(args, "reply_all", false)
				html := Boolean(args, "html", false)
				send := Boolean(args, "send", false)
				confirmed := Boolean(args, "confirm", false)
				if send {
					if !confirmed {
						return confirmRequired("reply_mail")
					}
					if blocked := sendAllowed(ctx.Guardrails); blocked != nil {
						return *blocked
					}
				}
				res := api.ReplyMail(api.ReplyMailOptions{EntryID: entryID, Body: body, ReplyAll: replyAll, HTML: html, Send: send})
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{
					"ok":       true,
					"entry_id": res.Value["entry_id"],
					"sent":     res.Value["sent"],
				})
			},
		),
		Tool(
			"move_mail",
			"Move a mail to another folder. Requires confirm=true.",
			SchemaObject(map[string]any{
				"entry_id": StringProp("message ID to move"),
				"folder":   StringProp("destination folder name or ID"),
				"confirm":  BooleanProp("must be true to apply move", map[string]any{"default": false}),
			}, []string{"entry_id", "folder"}),
			func(args map[string]any) ToolResponse {
				entryID := RequireString(args, "entry_id")
				folder := RequireString(args, "folder")
				confirmed := Boolean(args, "confirm", false)
				if !confirmed {
					return confirmRequired("move_mail")
				}
				res := api.MoveMail(entryID, folder)
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{"ok": true, "entry_id": entryID, "destination_folder": folder})
			},
		),
		Tool(
			"mark_read",
			"Mark a mail as read or unread. Requires confirm=true.",
			SchemaObject(map[string]any{
				"entry_id": StringProp("message ID"),
				"unread":   BooleanProp("true to mark as unread, false to mark as read", map[string]any{"default": false}),
				"confirm":  BooleanProp("must be true to update status", map[string]any{"default": false}),
			}, []string{"entry_id"}),
			func(args map[string]any) ToolResponse {
				entryID := RequireString(args, "entry_id")
				unread := Boolean(args, "unread", false)
				confirmed := Boolean(args, "confirm", false)
				if !confirmed {
					return confirmRequired("mark_read")
				}
				res := api.MarkRead(entryID, unread)
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{"ok": true, "entry_id": entryID, "is_read": !unread})
			},
		),
		Tool(
			"flag_mail",
			"Flag or unflag a mail. Requires confirm=true.",
			SchemaObject(map[string]any{
				"entry_id":    StringProp("message ID"),
				"flag_status": StringProp("status: 'flagged', 'complete', or 'notFlagged'", map[string]any{"default": "flagged"}),
				"confirm":     BooleanProp("must be true to update flag", map[string]any{"default": false}),
			}, []string{"entry_id"}),
			func(args map[string]any) ToolResponse {
				entryID := RequireString(args, "entry_id")
				flagStatus := OptionalString(args, "flag_status")
				if flagStatus == "" {
					flagStatus = "flagged"
				}
				confirmed := Boolean(args, "confirm", false)
				if !confirmed {
					return confirmRequired("flag_mail")
				}
				res := api.FlagMail(entryID, flagStatus)
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{"ok": true, "entry_id": entryID, "flag_status": flagStatus})
			},
		),
	}
}
