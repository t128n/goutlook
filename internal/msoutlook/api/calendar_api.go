package api

import (
	"fmt"
	"strings"
	"time"

	"goutlook/internal/msoutlook/types"
)

func jsISOString(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

func isoOrNow(now time.Time) string { return jsISOString(now) }

func mapEvent(e map[string]any) map[string]any {
	start := getMap(e, "Start", "start")
	end := getMap(e, "End", "end")
	loc := getMap(e, "Location", "location")
	org := getMap(e, "Organizer", "organizer")
	resp := getMap(e, "ResponseStatus", "responseStatus")
	organizer := ""
	for _, pk := range []string{"EmailAddress", "emailAddress"} {
		email := getMap(org, pk)
		if s := getString(email, "Address", "address"); s != "" {
			organizer = s
			break
		}
	}
	if organizer == "" {
		for _, pk := range []string{"EmailAddress", "emailAddress"} {
			email := getMap(org, pk)
			if s := getString(email, "Name", "name"); s != "" {
				organizer = s
				break
			}
		}
	}
	responseStatus := getString(resp, "Response", "response")
	if responseStatus == "" {
		responseStatus = "none"
	}
	return map[string]any{
		"entry_id":        getString(e, "Id", "id"),
		"subject":         getString(e, "Subject", "subject"),
		"start":           getString(start, "DateTime", "dateTime"),
		"end":             getString(end, "DateTime", "dateTime"),
		"location":        getString(loc, "DisplayName", "displayName"),
		"organizer":       organizer,
		"is_all_day":      coalesceBool(e, "IsAllDay", "isAllDay"),
		"response_status": responseStatus,
	}
}

type ListEventsOptions struct {
	DaysAhead int
	DaysBack  int
	Limit     int
}

func ListEvents(options ListEventsOptions) types.Result[[]any] {
	ahead := options.DaysAhead
	back := options.DaysBack
	limit := options.Limit
	if limit > 200 {
		limit = 200
	}
	now := time.Now()
	start := jsISOString(now.Add(-time.Duration(back) * 24 * time.Hour))
	end := jsISOString(now.Add(time.Duration(ahead) * 24 * time.Hour))
	query := buildQuery(
		queryPair{"startDateTime", start},
		queryPair{"endDateTime", end},
		queryPair{"$top", fmt.Sprintf("%d", limit)},
		queryPair{"$select", "id,subject,start,end,location,organizer,isAllDay,responseStatus"},
	)
	res := GraphRequest("/me/calendarView?" + query)
	if !res.OK {
		return types.Err[[]any](res.Err)
	}
	listRes := expectGraphList(res.Value, "GET /me/calendarView")
	if !listRes.OK {
		return types.Err[[]any](listRes.Err)
	}
	events := make([]any, 0, len(listRes.Value))
	for _, raw := range listRes.Value {
		eventMap, _ := raw.(map[string]any)
		events = append(events, mapEvent(eventMap))
	}
	return types.Ok(events)
}

type ReadEventOptions struct {
	EntryID      string
	MaxBodyBytes int
}

func ReadEvent(options ReadEventOptions) types.Result[map[string]any] {
	res := GraphRequest("/me/events/" + encodeURIComponent(options.EntryID))
	if !res.OK {
		return types.Err[map[string]any](res.Err)
	}
	e, _ := res.Value.(map[string]any)
	summary := mapEvent(e)
	bodyObj := getMap(e, "body")
	body := getString(bodyObj, "content")
	contentType, _ := bodyObj["contentType"].(string)
	if contentType == "html" {
		body = stripHTML(body)
	}
	if options.MaxBodyBytes != 0 && jsLength(body) > options.MaxBodyBytes {
		body = jsSubstring(body, options.MaxBodyBytes)
	}
	rawAttendees := asArray(e["attendees"])
	attendees := make([]any, 0, len(rawAttendees))
	for _, raw := range rawAttendees {
		a, _ := raw.(map[string]any)
		email := getMap(a, "emailAddress")
		status := getMap(a, "status")
		respStatus := getString(status, "response")
		if respStatus == "" {
			respStatus = "none"
		}
		attendeeType := getString(a, "type")
		if attendeeType == "" {
			attendeeType = "required"
		}
		attendees = append(attendees, map[string]any{
			"name":            getString(email, "name"),
			"address":         getString(email, "address"),
			"response_status": respStatus,
			"type":            attendeeType,
		})
	}
	out := map[string]any{}
	for k, v := range summary {
		out[k] = v
	}
	out["body"] = body
	out["attendees"] = attendees
	return types.Ok(out)
}

type CreateEventDraftOptions struct {
	Subject   string
	Start     string
	End       string
	Location  string
	Body      string
	Attendees []string
}

func CreateEventDraft(options CreateEventDraftOptions) types.Result[map[string]any] {
	attendees := make([]any, 0, len(options.Attendees))
	for _, address := range options.Attendees {
		attendees = append(attendees, map[string]any{
			"emailAddress": map[string]any{"address": address},
			"type":         "required",
		})
	}
	payload := map[string]any{
		"subject":   options.Subject,
		"start":     map[string]any{"dateTime": options.Start, "timeZone": "UTC"},
		"end":       map[string]any{"dateTime": options.End, "timeZone": "UTC"},
		"attendees": attendees,
		"isDraft":   true,
	}
	if options.Location != "" {
		payload["location"] = map[string]any{"displayName": options.Location}
	}
	if options.Body != "" {
		payload["body"] = map[string]any{"contentType": "text", "content": options.Body}
	}
	res := GraphRequest("/me/events", GraphRequestOptions{Method: "POST", Body: payload, HasBody: true})
	if !res.OK {
		return types.Err[map[string]any](res.Err)
	}
	resMap, _ := res.Value.(map[string]any)
	return types.Ok(map[string]any{"entry_id": getString(resMap, "id")})
}

func SendEventInvites(entryID string) types.Result[struct{}] {
	res := GraphRequest("/me/events/"+encodeURIComponent(entryID), GraphRequestOptions{
		Method:  "PATCH",
		Body:    map[string]any{"isDraft": false},
		HasBody: true,
	})
	if !res.OK {
		return types.Err[struct{}](res.Err)
	}
	return types.Ok(struct{}{})
}

type RespondMeetingOptions struct {
	EntryID      string
	Response     string
	SendResponse *bool
	Comment      string
}

func RespondMeeting(options RespondMeetingOptions) types.Result[struct{}] {
	action := "tentativelyAccept"
	if options.Response == "accept" {
		action = "accept"
	} else if options.Response == "decline" {
		action = "decline"
	}
	sendResponse := true
	if options.SendResponse != nil {
		sendResponse = *options.SendResponse
	}
	body := map[string]any{"sendResponse": sendResponse}
	if options.Comment != "" {
		body["comment"] = options.Comment
	}
	res := GraphRequest("/me/events/"+encodeURIComponent(options.EntryID)+"/"+action, GraphRequestOptions{
		Method:  "POST",
		Body:    body,
		HasBody: true,
	})
	if !res.OK {
		return types.Err[struct{}](res.Err)
	}
	return types.Ok(struct{}{})
}

type FindFreeslotsOptions struct {
	DurationMinutes int
	DaysAhead       int
	Attendees       []string
	Limit           int
}

func FindFreeslots(options FindFreeslotsOptions) types.Result[[]any] {
	duration := options.DurationMinutes
	if duration == 0 {
		duration = 30
	}
	ahead := options.DaysAhead
	if ahead == 0 {
		ahead = 7
	}
	now := time.Now()
	start := jsISOString(now)
	end := jsISOString(now.Add(time.Duration(ahead) * 24 * time.Hour))
	payload := map[string]any{
		"meetingDuration": fmt.Sprintf("PT%dM", duration),
		"timeConstraint": map[string]any{
			"activityDomain": "work",
			"timeslots": []any{
				map[string]any{
					"start": map[string]any{"dateTime": start, "timeZone": "UTC"},
					"end":   map[string]any{"dateTime": end, "timeZone": "UTC"},
				},
			},
		},
		"isOrganizerOptional":       false,
		"returnSuggestionReasons":   true,
		"minimumAttendeePercentage": 100,
	}
	if len(options.Attendees) > 0 {
		attendees := make([]any, 0, len(options.Attendees))
		for _, address := range options.Attendees {
			attendees = append(attendees, map[string]any{
				"emailAddress": map[string]any{"address": address},
				"type":         "required",
			})
		}
		payload["attendees"] = attendees
	}
	res := GraphRequest("/me/findMeetingTimes", GraphRequestOptions{Method: "POST", Body: payload, HasBody: true})
	if !res.OK {
		return types.Ok([]any{})
	}
	resMap, _ := res.Value.(map[string]any)
	suggestions := asArray(resMap["meetingTimeSuggestions"])
	limit := options.Limit
	if limit == 0 {
		limit = 10
	}
	if len(suggestions) > limit {
		suggestions = suggestions[:limit]
	}
	slots := make([]any, 0, len(suggestions))
	for _, raw := range suggestions {
		s, _ := raw.(map[string]any)
		slot := getMap(s, "meetingTimeSlot")
		startMap := getMap(slot, "start")
		endMap := getMap(slot, "end")
		slots = append(slots, map[string]any{
			"start": getString(startMap, "dateTime"),
			"end":   getString(endMap, "dateTime"),
		})
	}
	return types.Ok(slots)
}

var _ = strings.TrimSpace
