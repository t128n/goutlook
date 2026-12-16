package tools

import (
	"strings"

	"goutlook/internal/msoutlook/api"
)

func CalendarWriteTools(ctx ToolContext) []ToolDefinition {
	return []ToolDefinition{
		Tool(
			"create_event_draft",
			"Create a draft calendar event. Does not send invitations.",
			SchemaObject(map[string]any{
				"subject":   StringProp("event subject"),
				"start":     StringProp("start time in ISO 8601 format"),
				"end":       StringProp("end time in ISO 8601 format"),
				"location":  StringProp("optional location"),
				"body":      StringProp("optional body/description"),
				"attendees": StringProp("comma-separated attendee emails"),
			}, []string{"subject", "start", "end"}),
			func(args map[string]any) ToolResponse {
				subject := RequireString(args, "subject")
				start := RequireString(args, "start")
				end := RequireString(args, "end")
				location := OptionalString(args, "location")
				body := OptionalString(args, "body")
				attendeesRaw := OptionalString(args, "attendees")
				var attendees []string
				if attendeesRaw != "" {
					attendees = splitCommaSemicolon(attendeesRaw)
				}
				res := api.CreateEventDraft(api.CreateEventDraftOptions{
					Subject:   subject,
					Start:     start,
					End:       end,
					Location:  location,
					Body:      body,
					Attendees: attendees,
				})
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{"ok": true, "entry_id": res.Value["entry_id"]})
			},
		),
		Tool(
			"send_event_invites",
			"Send meeting invitations for an event. Requires confirm=true and allow-send.",
			SchemaObject(map[string]any{
				"entry_id": StringProp("event ID"),
				"confirm":  BooleanProp("must be true to send invites", map[string]any{"default": false}),
			}, []string{"entry_id"}),
			func(args map[string]any) ToolResponse {
				entryID := RequireString(args, "entry_id")
				confirmed := Boolean(args, "confirm", false)
				if !confirmed {
					return confirmRequired("send_event_invites")
				}
				if blocked := sendAllowed(ctx.Guardrails); blocked != nil {
					return *blocked
				}
				res := api.SendEventInvites(entryID)
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{"ok": true, "entry_id": entryID, "invites_sent": true})
			},
		),
		Tool(
			"respond_meeting",
			"Respond to a meeting invitation (accept, decline, tentative). Requires confirm=true.",
			SchemaObject(map[string]any{
				"entry_id":      StringProp("event ID"),
				"response":      StringProp("response: 'accept', 'decline', or 'tentative'"),
				"send_response": BooleanProp("send response email to organizer", map[string]any{"default": true}),
				"comment":       StringProp("optional comment to include in response"),
				"confirm":       BooleanProp("must be true to respond", map[string]any{"default": false}),
			}, []string{"entry_id", "response"}),
			func(args map[string]any) ToolResponse {
				entryID := RequireString(args, "entry_id")
				response := RequireString(args, "response")
				sendResponse := Boolean(args, "send_response", true)
				comment := OptionalString(args, "comment")
				confirmed := Boolean(args, "confirm", false)
				if !confirmed {
					return confirmRequired("respond_meeting")
				}
				res := api.RespondMeeting(api.RespondMeetingOptions{
					EntryID:      entryID,
					Response:     response,
					SendResponse: &sendResponse,
					Comment:      comment,
				})
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{"ok": true, "entry_id": entryID, "response": response})
			},
		),
	}
}

func splitCommaSemicolon(value string) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ';' })
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
