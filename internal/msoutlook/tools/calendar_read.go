package tools

import (
	"strings"

	"goutlook/internal/msoutlook/api"
)

func CalendarReadTools(ctx ToolContext) []ToolDefinition {
	return []ToolDefinition{
		Tool(
			"list_events",
			"List calendar events in a window around now, including recurrences. Read-only.",
			SchemaObject(map[string]any{
				"days_ahead": NumberProp("days in the future (default 7)", map[string]any{"default": 7, "minimum": 0, "maximum": 365}),
				"days_back":  NumberProp("days in the past (default 0)", map[string]any{"default": 0, "minimum": 0, "maximum": 365}),
				"limit":      NumberProp("maximum events (default 50, max 200)", map[string]any{"default": 50, "minimum": 1, "maximum": 200}),
				"calendar":   StringProp("optional calendar name"),
			}, nil),
			func(args map[string]any) ToolResponse {
				daysAhead := Integer(args, "days_ahead", 7, 0, 365)
				daysBack := Integer(args, "days_back", 0, 0, 365)
				limit := Integer(args, "limit", 50, 1, 200)
				res := api.ListEvents(api.ListEventsOptions{DaysAhead: daysAhead, DaysBack: daysBack, Limit: limit})
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{
					"count":  len(res.Value),
					"events": res.Value,
				})
			},
		),
		Tool(
			"read_event",
			"Read one calendar event by ID. Body, attendees, times and status.",
			SchemaObject(map[string]any{
				"entry_id":       StringProp("event ID"),
				"max_body_bytes": NumberProp("maximum bytes for body (default 50000)"),
			}, []string{"entry_id"}),
			func(args map[string]any) ToolResponse {
				entryID := RequireString(args, "entry_id")
				maxBodyBytes := Integer(args, "max_body_bytes", 50000, 0, 500000)
				res := api.ReadEvent(api.ReadEventOptions{EntryID: entryID, MaxBodyBytes: maxBodyBytes})
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(res.Value)
			},
		),
		Tool(
			"find_freeslots",
			"Find free time slots on your primary calendar within upcoming days.",
			SchemaObject(map[string]any{
				"duration_minutes": NumberProp("duration of slot in minutes (default 30)", map[string]any{"default": 30, "minimum": 5, "maximum": 480}),
				"days_ahead":       NumberProp("days to scan ahead (default 7)", map[string]any{"default": 7, "minimum": 1, "maximum": 90}),
				"limit":            NumberProp("maximum slots to return (default 10)", map[string]any{"default": 10, "minimum": 1, "maximum": 50}),
			}, nil),
			func(args map[string]any) ToolResponse {
				durationMinutes := Integer(args, "duration_minutes", 30, 5, 480)
				daysAhead := Integer(args, "days_ahead", 7, 1, 90)
				limit := Integer(args, "limit", 10, 1, 50)
				res := api.FindFreeslots(api.FindFreeslotsOptions{
					DurationMinutes: durationMinutes,
					DaysAhead:       daysAhead,
					Limit:           limit,
				})
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{
					"duration_minutes": durationMinutes,
					"days_ahead":       daysAhead,
					"slots":            res.Value,
				})
			},
		),
		Tool(
			"find_freeslots_multi",
			"Find overlapping free time slots for yourself and multiple attendees.",
			SchemaObject(map[string]any{
				"attendees":        StringProp("comma-separated attendee email addresses"),
				"duration_minutes": NumberProp("duration of slot in minutes (default 30)", map[string]any{"default": 30, "minimum": 5, "maximum": 480}),
				"days_ahead":       NumberProp("days to scan ahead (default 7)", map[string]any{"default": 7, "minimum": 1, "maximum": 90}),
				"limit":            NumberProp("maximum slots to return (default 10)", map[string]any{"default": 10, "minimum": 1, "maximum": 50}),
			}, []string{"attendees"}),
			func(args map[string]any) ToolResponse {
				attendeesRaw := RequireString(args, "attendees")
				attendees := make([]string, 0)
				for _, part := range strings.FieldsFunc(attendeesRaw, func(r rune) bool { return r == ',' || r == ';' }) {
					if trimmed := strings.TrimSpace(part); trimmed != "" {
						attendees = append(attendees, trimmed)
					}
				}
				durationMinutes := Integer(args, "duration_minutes", 30, 5, 480)
				daysAhead := Integer(args, "days_ahead", 7, 1, 90)
				limit := Integer(args, "limit", 10, 1, 50)
				res := api.FindFreeslots(api.FindFreeslotsOptions{
					Attendees:       attendees,
					DurationMinutes: durationMinutes,
					DaysAhead:       daysAhead,
					Limit:           limit,
				})
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{
					"attendees":        attendees,
					"duration_minutes": durationMinutes,
					"days_ahead":       daysAhead,
					"slots":            res.Value,
				})
			},
		),
	}
}
