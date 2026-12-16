package mockmcp

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

func sortEvents(events []*calendarEvent) {
	sort.Slice(events, func(i, j int) bool {
		if !events[i].Start.Equal(events[j].Start) {
			return events[i].Start.Before(events[j].Start)
		}
		return events[i].ID < events[j].ID
	})
}

func handleListEvents(s *Server, args map[string]any) any {
	daysAhead := integerArg(args, "days_ahead", 7, 0, 365)
	daysBack := integerArg(args, "days_back", 0, 0, 365)
	limit := integerArg(args, "limit", 50, 1, 200)
	_ = optionalString(args, "calendar") // accepted for parity; the real handler ignores it

	now := s.currentTime()
	windowStart := now.Add(-time.Duration(daysBack) * 24 * time.Hour)
	windowEnd := now.Add(time.Duration(daysAhead) * 24 * time.Hour)
	matched := make([]*calendarEvent, 0, len(s.events))
	for _, e := range s.events {
		if e.End.Before(windowStart) || e.Start.After(windowEnd) {
			continue
		}
		matched = append(matched, e)
	}
	sortEvents(matched)
	if len(matched) > limit {
		matched = matched[:limit]
	}
	events := make([]map[string]any, 0, len(matched))
	for _, e := range matched {
		events = append(events, s.eventSummary(e))
	}
	return map[string]any{
		"count":  len(events),
		"events": events,
	}
}

func handleReadEvent(s *Server, args map[string]any) any {
	entryID := requireString(args, "entry_id")
	maxBodyBytes := integerArg(args, "max_body_bytes", 50000, 0, 500000)
	e := s.events[entryID]
	if e == nil {
		panic(errNotFound(fmt.Sprintf("Event not found: %s", entryID)))
	}
	out := s.eventSummary(e)
	out["body"] = truncateBody(e.Body, maxBodyBytes)
	attendees := make([]map[string]any, 0, len(e.Attendees))
	for _, a := range e.Attendees {
		responseStatus := a.ResponseStatus
		if responseStatus == "" {
			responseStatus = "none"
		}
		attendeeType := a.Type
		if attendeeType == "" {
			attendeeType = "required"
		}
		attendees = append(attendees, map[string]any{
			"name":            a.Name,
			"address":         a.Address,
			"response_status": responseStatus,
			"type":            attendeeType,
		})
	}
	out["attendees"] = attendees
	return out
}

func handleCreateEventDraft(s *Server, args map[string]any) any {
	subject := requireString(args, "subject")
	startStr := requireString(args, "start")
	endStr := requireString(args, "end")
	location := optionalString(args, "location")
	body := optionalString(args, "body")
	attendeesRaw := optionalString(args, "attendees")

	start, err := parseISOTime(startStr)
	if err != nil {
		panic(errInvalid("start must be an ISO 8601 date-time"))
	}
	end, err := parseISOTime(endStr)
	if err != nil {
		panic(errInvalid("end must be an ISO 8601 date-time"))
	}
	if !end.After(start) {
		panic(errInvalid("end must be after start"))
	}
	attendees := make([]attendee, 0)
	if attendeesRaw != "" {
		for _, address := range splitCommaSemicolon(attendeesRaw) {
			attendees = append(attendees, attendee{
				Address:        address,
				ResponseStatus: "none",
				Type:           "required",
			})
		}
	}
	id := s.newEventIDLocked()
	s.events[id] = &calendarEvent{
		ID:             id,
		Subject:        subject,
		Start:          start,
		End:            end,
		Location:       location,
		Body:           body,
		Organizer:      userEmail,
		ResponseStatus: "organizer",
		IsDraft:        true,
		InvitesSent:    false,
		Attendees:      attendees,
	}
	return map[string]any{"ok": true, "entry_id": id}
}

func handleSendEventInvites(s *Server, args map[string]any) any {
	entryID := requireString(args, "entry_id")
	confirmed := confirmArg(args)
	if !confirmed {
		panic(errConfirmRequired("send_event_invites"))
	}
	if !s.allowSend {
		panic(errAllowSendDisabled())
	}
	e := s.events[entryID]
	if e == nil {
		panic(errNotFound(fmt.Sprintf("Event not found: %s", entryID)))
	}
	e.IsDraft = false
	e.InvitesSent = true
	return map[string]any{"ok": true, "entry_id": entryID, "invites_sent": true}
}

func handleRespondMeeting(s *Server, args map[string]any) any {
	entryID := requireString(args, "entry_id")
	response := requireString(args, "response")
	sendResponse := booleanArg(args, "send_response", true)
	_ = optionalString(args, "comment")
	confirmed := confirmArg(args)

	var mapped string
	switch response {
	case "accept":
		mapped = "accepted"
	case "decline":
		mapped = "declined"
	case "tentative":
		mapped = "tentative"
	default:
		panic(errInvalid("response must be one of: accept, decline, tentative"))
	}
	if !confirmed {
		panic(errConfirmRequired("respond_meeting"))
	}
	e := s.events[entryID]
	if e == nil {
		panic(errNotFound(fmt.Sprintf("Event not found: %s", entryID)))
	}
	e.ResponseStatus = mapped
	for i := range e.Attendees {
		if strings.EqualFold(e.Attendees[i].Address, userEmail) {
			e.Attendees[i].ResponseStatus = mapped
		}
	}
	_ = sendResponse
	return map[string]any{"ok": true, "entry_id": entryID, "response": response}
}

type busyInterval struct {
	start time.Time
	end   time.Time
}

func ceilToQuarter(t time.Time) time.Time {
	truncated := t.Truncate(15 * time.Minute)
	if truncated.Before(t) {
		truncated = truncated.Add(15 * time.Minute)
	}
	return truncated
}

func (s *Server) findFreeSlotsLocked(now time.Time, durationMinutes, daysAhead, limit int, attendeeAddrs []string) []map[string]any {
	now = now.UTC()
	windowStart := now
	windowEnd := now.Add(time.Duration(daysAhead) * 24 * time.Hour)
	dur := time.Duration(durationMinutes) * time.Minute

	attendeeSet := make(map[string]bool, len(attendeeAddrs))
	for _, addr := range attendeeAddrs {
		attendeeSet[strings.ToLower(strings.TrimSpace(addr))] = true
	}

	busy := make([]busyInterval, 0, len(s.events))
	for _, e := range s.events {
		if !e.End.After(windowStart) || !e.Start.Before(windowEnd) {
			continue
		}
		include := e.ResponseStatus != "declined"
		if !include && len(attendeeSet) > 0 {
			for _, a := range e.Attendees {
				if attendeeSet[strings.ToLower(strings.TrimSpace(a.Address))] && a.ResponseStatus != "declined" {
					include = true
					break
				}
			}
		}
		if include {
			busy = append(busy, busyInterval{start: e.Start, end: e.End})
		}
	}

	slots := make([]map[string]any, 0, limit)
	dayStart := time.Date(windowStart.Year(), windowStart.Month(), windowStart.Day(), 0, 0, 0, 0, time.UTC)
	for day := dayStart; !day.After(windowEnd); day = day.Add(24 * time.Hour) {
		workStart := day.Add(9 * time.Hour)
		workEnd := day.Add(17 * time.Hour)
		segStart := workStart
		if windowStart.After(segStart) {
			segStart = windowStart
		}
		segEnd := workEnd
		if windowEnd.Before(segEnd) {
			segEnd = windowEnd
		}
		if !segStart.Before(segEnd) {
			continue
		}
		for cursor := ceilToQuarter(segStart); !cursor.Add(dur).After(segEnd); cursor = cursor.Add(30 * time.Minute) {
			slotEnd := cursor.Add(dur)
			conflict := false
			for _, b := range busy {
				if cursor.Before(b.end) && slotEnd.After(b.start) {
					conflict = true
					break
				}
			}
			if conflict {
				continue
			}
			slots = append(slots, map[string]any{
				"start": formatTime(cursor),
				"end":   formatTime(slotEnd),
			})
			if len(slots) >= limit {
				return slots
			}
		}
	}
	return slots
}

func handleFindFreeslots(s *Server, args map[string]any) any {
	durationMinutes := integerArg(args, "duration_minutes", 30, 5, 480)
	daysAhead := integerArg(args, "days_ahead", 7, 1, 90)
	limit := integerArg(args, "limit", 10, 1, 50)
	slots := s.findFreeSlotsLocked(s.currentTime(), durationMinutes, daysAhead, limit, nil)
	return map[string]any{
		"duration_minutes": durationMinutes,
		"days_ahead":       daysAhead,
		"slots":            slots,
	}
}

func handleFindFreeslotsMulti(s *Server, args map[string]any) any {
	attendeesRaw := requireString(args, "attendees")
	attendees := splitCommaSemicolon(attendeesRaw)
	if len(attendees) == 0 {
		panic(errInvalid("attendees must include at least one email address"))
	}
	durationMinutes := integerArg(args, "duration_minutes", 30, 5, 480)
	daysAhead := integerArg(args, "days_ahead", 7, 1, 90)
	limit := integerArg(args, "limit", 10, 1, 50)
	slots := s.findFreeSlotsLocked(s.currentTime(), durationMinutes, daysAhead, limit, attendees)
	return map[string]any{
		"attendees":        attendees,
		"duration_minutes": durationMinutes,
		"days_ahead":       daysAhead,
		"slots":            slots,
	}
}
