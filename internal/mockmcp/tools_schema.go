package mockmcp

type toolHandler func(s *Server, args map[string]any) any

type toolDef struct {
	Name        string
	Description string
	InputSchema map[string]any
	Handler     toolHandler
}

var (
	toolRegistry map[string]*toolDef
	toolOrder    []string
)

func init() {
	defs := buildToolDefs()
	toolRegistry = make(map[string]*toolDef, len(defs))
	toolOrder = make([]string, 0, len(defs))
	for _, def := range defs {
		toolRegistry[def.Name] = def
		toolOrder = append(toolOrder, def.Name)
	}
}

func toolListEntries() []map[string]any {
	out := make([]map[string]any, 0, len(toolOrder))
	for _, name := range toolOrder {
		def := toolRegistry[name]
		out = append(out, map[string]any{
			"name":        def.Name,
			"description": def.Description,
			"inputSchema": def.InputSchema,
		})
	}
	return out
}

func schemaObject(properties map[string]any, required []string) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{
		"type":       "object",
		"properties": properties,
		"required":   required,
	}
}

func mergeProp(base map[string]any, extra map[string]any) map[string]any {
	for k, v := range extra {
		base[k] = v
	}
	return base
}

func stringProp(description string, extra ...map[string]any) map[string]any {
	prop := map[string]any{"type": "string", "description": description}
	if len(extra) > 0 {
		return mergeProp(prop, extra[0])
	}
	return prop
}

func numberProp(description string, extra ...map[string]any) map[string]any {
	prop := map[string]any{"type": "integer", "description": description}
	if len(extra) > 0 {
		return mergeProp(prop, extra[0])
	}
	return prop
}

func booleanProp(description string, extra ...map[string]any) map[string]any {
	prop := map[string]any{"type": "boolean", "description": description}
	if len(extra) > 0 {
		return mergeProp(prop, extra[0])
	}
	return prop
}

func arrayProp(description string, extra ...map[string]any) map[string]any {
	prop := map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": description}
	if len(extra) > 0 {
		return mergeProp(prop, extra[0])
	}
	return prop
}

func buildToolDefs() []*toolDef {
	const (
		defaultLimit = 20
		maxLimit     = 100
	)
	sortEnum := map[string]any{"enum": []string{"newest", "oldest"}, "default": "newest"}
	return []*toolDef{
		// Auth tools
		{
			Name:        "outlook_login",
			Description: "Trigger manual Outlook login flow via browser. Opens a browser window for sign-in if needed.",
			InputSchema: schemaObject(map[string]any{
				"force": booleanProp("clear existing local credentials and sign in from scratch", map[string]any{"default": false}),
			}, nil),
			Handler: handleOutlookLogin,
		},
		{
			Name:        "outlook_status",
			Description: "Check Outlook authentication and session state.",
			InputSchema: schemaObject(map[string]any{}, nil),
			Handler:     handleOutlookStatus,
		},
		// Mail read tools
		{
			Name:        "list_folders",
			Description: "Tree of Outlook folders, up to max_depth levels. Read-only.",
			InputSchema: schemaObject(map[string]any{
				"max_depth": numberProp("maximum exploration depth (default 3, max 6)", map[string]any{"default": 3, "minimum": 1, "maximum": 6}),
				"mailbox":   stringProp("optional store DisplayName or SMTP address"),
			}, nil),
			Handler: handleListFolders,
		},
		{
			Name:        "list_mail",
			Description: "List recent mail from a folder. Summaries only, never a body. Returns truncated and coverage so a capped window is visible.",
			InputSchema: schemaObject(map[string]any{
				"folder":      stringProp("'inbox' (default), 'sent', 'drafts', a sub-folder name, or a full path"),
				"limit":       numberProp("maximum number of mails (default 20, max 100)", map[string]any{"default": defaultLimit, "minimum": 1, "maximum": maxLimit}),
				"unread_only": booleanProp("only return unread items", map[string]any{"default": false}),
				"since_iso":   stringProp("only mail received at or after this ISO 8601 time"),
				"sort":        stringProp("newest (default) or oldest first", sortEnum),
				"cursor":      stringProp("opaque next_cursor from the previous page"),
				"mailbox":     stringProp("optional store DisplayName or SMTP address"),
			}, nil),
			Handler: handleListMail,
		},
		{
			Name:        "read_mail",
			Description: "Read one mail by its entry_id. Body, recipients, flags and attachments.",
			InputSchema: schemaObject(map[string]any{
				"entry_id":       stringProp("message ID"),
				"include_html":   booleanProp("include raw HTML body", map[string]any{"default": false}),
				"max_body_bytes": numberProp("maximum bytes for body (default 50000)"),
				"attachments":    stringProp("attachment handling mode", map[string]any{"enum": []string{"none", "metadata", "base64"}, "default": "metadata"}),
			}, []string{"entry_id"}),
			Handler: handleReadMail,
		},
		{
			Name:        "search_mail",
			Description: "Search mail across folders using keywords or queries.",
			InputSchema: schemaObject(map[string]any{
				"query":  stringProp("search query string"),
				"folder": stringProp("folder to search in (default entire mailbox)"),
				"limit":  numberProp("maximum items (default 20, max 100)", map[string]any{"default": defaultLimit, "minimum": 1, "maximum": maxLimit}),
				"cursor": stringProp("pagination cursor"),
			}, []string{"query"}),
			Handler: handleSearchMail,
		},
		{
			Name:        "download_attachment",
			Description: "Download an attachment by message ID and attachment index.",
			InputSchema: schemaObject(map[string]any{
				"entry_id": stringProp("message ID"),
				"index":    numberProp("attachment index (0-based)"),
				"dest_dir": stringProp("local directory to save file"),
			}, []string{"entry_id", "index", "dest_dir"}),
			Handler: handleDownloadAttachment,
		},
		// Mail write tools
		{
			Name:        "create_draft",
			Description: "Create a draft in Outlook's Drafts folder. Never sends.",
			InputSchema: schemaObject(map[string]any{
				"to":           stringProp("recipient(s), separated by ',' or ';'"),
				"subject":      stringProp("mail subject"),
				"body":         stringProp("body, plain text or HTML"),
				"cc":           stringProp("optional Cc recipients"),
				"bcc":          stringProp("optional Bcc recipients"),
				"html":         booleanProp("interpret body as HTML", map[string]any{"default": false}),
				"attachments":  arrayProp("absolute paths to local files"),
				"from_mailbox": stringProp("shared mailbox address or DisplayName"),
			}, []string{"to", "subject", "body"}),
			Handler: handleCreateDraft,
		},
		{
			Name:        "send_draft",
			Description: "Send an existing draft. Requires confirm=true and allow-send enabled.",
			InputSchema: schemaObject(map[string]any{
				"entry_id": stringProp("message ID of draft"),
				"confirm":  booleanProp("must be true to send", map[string]any{"default": false}),
			}, []string{"entry_id"}),
			Handler: handleSendDraft,
		},
		{
			Name:        "reply_mail",
			Description: "Reply to a mail. By default creates a draft. Direct sending requires confirm=true and allow-send.",
			InputSchema: schemaObject(map[string]any{
				"entry_id":  stringProp("message ID to reply to"),
				"body":      stringProp("reply message body"),
				"reply_all": booleanProp("reply to all recipients", map[string]any{"default": false}),
				"html":      booleanProp("interpret body as HTML", map[string]any{"default": false}),
				"send":      booleanProp("send immediately instead of drafting", map[string]any{"default": false}),
				"confirm":   booleanProp("must be true if send=true", map[string]any{"default": false}),
			}, []string{"entry_id", "body"}),
			Handler: handleReplyMail,
		},
		{
			Name:        "move_mail",
			Description: "Move a mail to another folder. Requires confirm=true.",
			InputSchema: schemaObject(map[string]any{
				"entry_id": stringProp("message ID to move"),
				"folder":   stringProp("destination folder name or ID"),
				"confirm":  booleanProp("must be true to apply move", map[string]any{"default": false}),
			}, []string{"entry_id", "folder"}),
			Handler: handleMoveMail,
		},
		{
			Name:        "mark_read",
			Description: "Mark a mail as read or unread. Requires confirm=true.",
			InputSchema: schemaObject(map[string]any{
				"entry_id": stringProp("message ID"),
				"unread":   booleanProp("true to mark as unread, false to mark as read", map[string]any{"default": false}),
				"confirm":  booleanProp("must be true to update status", map[string]any{"default": false}),
			}, []string{"entry_id"}),
			Handler: handleMarkRead,
		},
		{
			Name:        "flag_mail",
			Description: "Flag or unflag a mail. Requires confirm=true.",
			InputSchema: schemaObject(map[string]any{
				"entry_id":    stringProp("message ID"),
				"flag_status": stringProp("status: 'flagged', 'complete', or 'notFlagged'", map[string]any{"default": "flagged"}),
				"confirm":     booleanProp("must be true to update flag", map[string]any{"default": false}),
			}, []string{"entry_id"}),
			Handler: handleFlagMail,
		},
		// Health tools
		{
			Name:        "health_check",
			Description: "Server diagnostic: Outlook web session state, active guardrails, and token status.",
			InputSchema: schemaObject(map[string]any{}, nil),
			Handler:     handleHealthCheck,
		},
		{
			Name:        "guardrails_status",
			Description: "Current guardrails configuration: sending switch and policies.",
			InputSchema: schemaObject(map[string]any{}, nil),
			Handler:     handleGuardrailsStatus,
		},
		{
			Name:        "whoami",
			Description: "Current Outlook user identity, email, and unread mail count.",
			InputSchema: schemaObject(map[string]any{}, nil),
			Handler:     handleWhoAmI,
		},
		// Calendar read tools
		{
			Name:        "list_events",
			Description: "List calendar events in a window around now, including recurrences. Read-only.",
			InputSchema: schemaObject(map[string]any{
				"days_ahead": numberProp("days in the future (default 7)", map[string]any{"default": 7, "minimum": 0, "maximum": 365}),
				"days_back":  numberProp("days in the past (default 0)", map[string]any{"default": 0, "minimum": 0, "maximum": 365}),
				"limit":      numberProp("maximum events (default 50, max 200)", map[string]any{"default": 50, "minimum": 1, "maximum": 200}),
				"calendar":   stringProp("optional calendar name"),
			}, nil),
			Handler: handleListEvents,
		},
		{
			Name:        "read_event",
			Description: "Read one calendar event by ID. Body, attendees, times and status.",
			InputSchema: schemaObject(map[string]any{
				"entry_id":       stringProp("event ID"),
				"max_body_bytes": numberProp("maximum bytes for body (default 50000)"),
			}, []string{"entry_id"}),
			Handler: handleReadEvent,
		},
		{
			Name:        "find_freeslots",
			Description: "Find free time slots on your primary calendar within upcoming days.",
			InputSchema: schemaObject(map[string]any{
				"duration_minutes": numberProp("duration of slot in minutes (default 30)", map[string]any{"default": 30, "minimum": 5, "maximum": 480}),
				"days_ahead":       numberProp("days to scan ahead (default 7)", map[string]any{"default": 7, "minimum": 1, "maximum": 90}),
				"limit":            numberProp("maximum slots to return (default 10)", map[string]any{"default": 10, "minimum": 1, "maximum": 50}),
			}, nil),
			Handler: handleFindFreeslots,
		},
		{
			Name:        "find_freeslots_multi",
			Description: "Find overlapping free time slots for yourself and multiple attendees.",
			InputSchema: schemaObject(map[string]any{
				"attendees":        stringProp("comma-separated attendee email addresses"),
				"duration_minutes": numberProp("duration of slot in minutes (default 30)", map[string]any{"default": 30, "minimum": 5, "maximum": 480}),
				"days_ahead":       numberProp("days to scan ahead (default 7)", map[string]any{"default": 7, "minimum": 1, "maximum": 90}),
				"limit":            numberProp("maximum slots to return (default 10)", map[string]any{"default": 10, "minimum": 1, "maximum": 50}),
			}, []string{"attendees"}),
			Handler: handleFindFreeslotsMulti,
		},
		// Calendar write tools
		{
			Name:        "create_event_draft",
			Description: "Create a draft calendar event. Does not send invitations.",
			InputSchema: schemaObject(map[string]any{
				"subject":   stringProp("event subject"),
				"start":     stringProp("start time in ISO 8601 format"),
				"end":       stringProp("end time in ISO 8601 format"),
				"location":  stringProp("optional location"),
				"body":      stringProp("optional body/description"),
				"attendees": stringProp("comma-separated attendee emails"),
			}, []string{"subject", "start", "end"}),
			Handler: handleCreateEventDraft,
		},
		{
			Name:        "send_event_invites",
			Description: "Send meeting invitations for an event. Requires confirm=true and allow-send.",
			InputSchema: schemaObject(map[string]any{
				"entry_id": stringProp("event ID"),
				"confirm":  booleanProp("must be true to send invites", map[string]any{"default": false}),
			}, []string{"entry_id"}),
			Handler: handleSendEventInvites,
		},
		{
			Name:        "respond_meeting",
			Description: "Respond to a meeting invitation (accept, decline, tentative). Requires confirm=true.",
			InputSchema: schemaObject(map[string]any{
				"entry_id":      stringProp("event ID"),
				"response":      stringProp("response: 'accept', 'decline', or 'tentative'"),
				"send_response": booleanProp("send response email to organizer", map[string]any{"default": true}),
				"comment":       stringProp("optional comment to include in response"),
				"confirm":       booleanProp("must be true to respond", map[string]any{"default": false}),
			}, []string{"entry_id", "response"}),
			Handler: handleRespondMeeting,
		},
		// Rule tools
		{
			Name:        "list_rules",
			Description: "List inbox rules and their status. Read-only.",
			InputSchema: schemaObject(map[string]any{}, nil),
			Handler:     handleListRules,
		},
		{
			Name:        "create_rule",
			Description: "Create an inbox rule. Requires confirm=true.",
			InputSchema: schemaObject(map[string]any{
				"name":       stringProp("rule display name"),
				"sequence":   numberProp("execution order sequence number (default 1)", map[string]any{"default": 1}),
				"conditions": map[string]any{"type": "object", "description": "JSON conditions matching Graph RulePredicates"},
				"actions":    map[string]any{"type": "object", "description": "JSON actions matching Graph RuleActions"},
				"confirm":    booleanProp("must be true to create rule", map[string]any{"default": false}),
			}, []string{"name", "conditions", "actions"}),
			Handler: handleCreateRule,
		},
		{
			Name:        "toggle_rule",
			Description: "Enable or disable an inbox rule. Requires confirm=true.",
			InputSchema: schemaObject(map[string]any{
				"rule_id": stringProp("rule ID"),
				"enabled": booleanProp("true to enable, false to disable"),
				"confirm": booleanProp("must be true to update rule", map[string]any{"default": false}),
			}, []string{"rule_id", "enabled"}),
			Handler: handleToggleRule,
		},
		{
			Name:        "delete_rule",
			Description: "Delete an inbox rule. Requires confirm=true.",
			InputSchema: schemaObject(map[string]any{
				"rule_id": stringProp("rule ID to delete"),
				"confirm": booleanProp("must be true to delete", map[string]any{"default": false}),
			}, []string{"rule_id"}),
			Handler: handleDeleteRule,
		},
		// Contact tools
		{
			Name:        "search_contacts",
			Description: "Search personal and organizational contacts by name or email.",
			InputSchema: schemaObject(map[string]any{
				"query": stringProp("contact name or email prefix"),
				"limit": numberProp("maximum contacts (default 20, max 100)", map[string]any{"default": 20, "minimum": 1, "maximum": 100}),
			}, []string{"query"}),
			Handler: handleSearchContacts,
		},
		{
			Name:        "get_contact_details",
			Description: "Get detailed information for a specific contact by ID.",
			InputSchema: schemaObject(map[string]any{
				"entry_id": stringProp("contact entry ID"),
			}, []string{"entry_id"}),
			Handler: handleGetContactDetails,
		},
	}
}
