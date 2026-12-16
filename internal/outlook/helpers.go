package outlook

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// SplitRecipients splits a recipient list on commas or semicolons, trims
// surrounding whitespace, and drops empty entries. Order and duplicates are
// preserved. An empty or whitespace-only input returns an empty slice.
func SplitRecipients(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' })
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// looksLikeEmail reports whether addr is a basic RFC 5322 addr-spec:
// local-part "@" domain with at least one dot in the domain. It deliberately
// stays permissive on characters allowed in local parts while rejecting
// whitespace, display names, and clearly malformed addresses.
func looksLikeEmail(addr string) bool {
	addr = strings.TrimSpace(addr)
	if addr == "" || strings.ContainsAny(addr, " \t\r\n<>,;\"()") {
		return false
	}
	at := strings.IndexByte(addr, '@')
	if at <= 0 || at != strings.LastIndexByte(addr, '@') || at == len(addr)-1 {
		return false
	}
	local, domain := addr[:at], addr[at+1:]
	if strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
		return false
	}
	for _, r := range local {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		switch r {
		case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '/', '=', '?', '^', '_', '`', '{', '|', '}', '~', '.':
			continue
		default:
			return false
		}
	}
	if !strings.Contains(domain, ".") {
		return false
	}
	if strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") || strings.Contains(domain, "..") {
		return false
	}
	for _, label := range strings.Split(domain, ".") {
		if label == "" || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, r := range label {
			if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-') {
				return false
			}
		}
	}
	return true
}

// validateRecipientList validates every address in list and returns a
// structured INVALID_ARGUMENT error naming the first invalid address.
func validateRecipientList(field string, list []string) error {
	for _, addr := range list {
		if !looksLikeEmail(addr) {
			return invalidArgument(fmt.Sprintf("invalid %s recipient address %q", field, addr))
		}
	}
	return nil
}

// ValidateDraft checks that a draft has at least one valid To recipient, a
// non-empty subject and body, and valid Cc/Bcc addresses when present. It
// returns an *Error with CodeInvalidArgument on failure.
func ValidateDraft(opts CreateDraftOptions) error {
	to := SplitRecipients(opts.To)
	if len(to) == 0 {
		return invalidArgument("at least one recipient is required")
	}
	if err := validateRecipientList("to", to); err != nil {
		return err
	}
	if err := validateRecipientList("cc", SplitRecipients(opts.Cc)); err != nil {
		return err
	}
	if err := validateRecipientList("bcc", SplitRecipients(opts.Bcc)); err != nil {
		return err
	}
	if strings.TrimSpace(opts.Subject) == "" {
		return invalidArgument("subject is required")
	}
	if strings.TrimSpace(opts.Body) == "" {
		return invalidArgument("body is required")
	}
	return nil
}

// ValidateEventDraft checks that an event draft has a non-empty subject,
// RFC3339-parseable start and end times with end after start, and that every
// attendee address looks like an email address. Attendee entries may contain
// comma- or semicolon-separated lists. It returns an *Error with
// CodeInvalidArgument on failure.
func ValidateEventDraft(opts CreateEventDraftOptions) error {
	if strings.TrimSpace(opts.Subject) == "" {
		return invalidArgument("subject is required")
	}
	start, err := time.Parse(time.RFC3339, strings.TrimSpace(opts.Start))
	if err != nil {
		return invalidArgument("start must be an RFC3339 timestamp")
	}
	end, err := time.Parse(time.RFC3339, strings.TrimSpace(opts.End))
	if err != nil {
		return invalidArgument("end must be an RFC3339 timestamp")
	}
	if !end.After(start) {
		return invalidArgument("end must be after start")
	}
	attendees := SplitRecipients(strings.Join(opts.Attendees, ","))
	if err := validateRecipientList("attendee", attendees); err != nil {
		return err
	}
	return nil
}

// DayGroup is one local calendar day of events, ordered chronologically.
type DayGroup struct {
	Day    time.Time
	Label  string
	Events []Event
}

// GroupEventsByDay groups events by their start's local calendar day in loc
// (UTC when loc is nil). Days are sorted ascending and events within each day
// are sorted by start instant ascending, with ties preserving input order.
// Events whose Start is not RFC3339-parseable are skipped. The input slice is
// never mutated.
func GroupEventsByDay(events []Event, loc *time.Location) []DayGroup {
	if loc == nil {
		loc = time.UTC
	}
	type timedEvent struct {
		ev    Event
		start time.Time
	}
	type bucket struct {
		day   time.Time
		label string
		items []timedEvent
	}

	byKey := make(map[string]*bucket)
	order := make([]*bucket, 0)
	for _, ev := range events {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(ev.Start))
		if err != nil {
			continue
		}
		lt := t.In(loc)
		key := lt.Format("2006-01-02")
		b, ok := byKey[key]
		if !ok {
			day := time.Date(lt.Year(), lt.Month(), lt.Day(), 0, 0, 0, 0, loc)
			b = &bucket{day: day, label: day.Format("Mon, Jan 2")}
			byKey[key] = b
			order = append(order, b)
		}
		b.items = append(b.items, timedEvent{ev: ev, start: t})
	}

	for _, b := range order {
		sort.SliceStable(b.items, func(i, j int) bool {
			return b.items[i].start.Before(b.items[j].start)
		})
	}
	sort.SliceStable(order, func(i, j int) bool {
		return order[i].day.Before(order[j].day)
	})

	out := make([]DayGroup, 0, len(order))
	for _, b := range order {
		evs := make([]Event, 0, len(b.items))
		for _, it := range b.items {
			evs = append(evs, it.ev)
		}
		out = append(out, DayGroup{Day: b.day, Label: b.label, Events: evs})
	}
	return out
}

// ToolName maps an operation name (the typed service method concept, e.g.
// "status" or "list_mail") to the real msoutlook-mcp tool name. It returns ""
// for unknown operations.
func ToolName(op string) string {
	switch op {
	case "status":
		return "outlook_status"
	case "health":
		return "health_check"
	case "guardrails":
		return "guardrails_status"
	case "whoami":
		return "whoami"
	case "login":
		return "outlook_login"
	case "list_folders":
		return "list_folders"
	case "list_mail":
		return "list_mail"
	case "read_mail":
		return "read_mail"
	case "search_mail":
		return "search_mail"
	case "download_attachment":
		return "download_attachment"
	case "create_draft":
		return "create_draft"
	case "send_draft":
		return "send_draft"
	case "reply_mail":
		return "reply_mail"
	case "move_mail":
		return "move_mail"
	case "mark_read":
		return "mark_read"
	case "flag_mail":
		return "flag_mail"
	case "list_events":
		return "list_events"
	case "read_event":
		return "read_event"
	case "find_freeslots":
		return "find_freeslots"
	case "find_freeslots_multi":
		return "find_freeslots_multi"
	case "create_event_draft":
		return "create_event_draft"
	case "send_event_invites":
		return "send_event_invites"
	case "respond_meeting":
		return "respond_meeting"
	case "search_contacts":
		return "search_contacts"
	case "get_contact_details":
		return "get_contact_details"
	case "list_rules":
		return "list_rules"
	case "create_rule":
		return "create_rule"
	case "toggle_rule":
		return "toggle_rule"
	case "delete_rule":
		return "delete_rule"
	default:
		return ""
	}
}

// invalidArgument builds a structured INVALID_ARGUMENT error.
func invalidArgument(message string) *Error {
	return &Error{Code: CodeInvalidArgument, Message: message}
}
