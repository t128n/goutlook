package outlook

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

type fatalf interface {
	Fatalf(format string, args ...any)
}

func requireInvalidArgument(t fatalf, err error) {
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	e, ok := err.(*Error)
	if !ok {
		t.Fatalf("expected *Error, got %T (%v)", err, err)
	}
	if e.Code != CodeInvalidArgument {
		t.Fatalf("code = %q, want %q (message %q)", e.Code, CodeInvalidArgument, e.Message)
	}
	if strings.TrimSpace(e.Message) == "" {
		t.Fatalf("expected non-empty message")
	}
}

func TestSplitRecipientsProperties(t *testing.T) {
	t.Run("single token round-trip", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			token := rapid.StringMatching(`[a-zA-Z0-9@._+\-]{0,30}`).Draw(t, "token")
			got := SplitRecipients(token)
			trimmed := strings.TrimSpace(token)
			if trimmed == "" {
				if len(got) != 0 {
					t.Fatalf("SplitRecipients(%q) = %v, want empty", token, got)
				}
				return
			}
			if !reflect.DeepEqual(got, []string{trimmed}) {
				t.Fatalf("SplitRecipients(%q) = %v, want [%q]", token, got, trimmed)
			}
		})
	})

	t.Run("split trim order duplicates", func(t *testing.T) {
		seps := []string{",", ";", ", ", " ; ", " , ", ";;", " ,, "}
		rapid.Check(t, func(t *rapid.T) {
			n := rapid.IntRange(0, 8).Draw(t, "n")
			parts := make([]string, 0, n)
			for i := 0; i < n; i++ {
				// Include entries that may be empty/whitespace only.
				parts = append(parts, rapid.StringMatching(`\s*[a-zA-Z0-9@._+\-]{0,10}\s*`).Draw(t, "part"))
			}
			sep := seps[rapid.IntRange(0, len(seps)-1).Draw(t, "sep")]
			input := strings.Join(parts, sep)
			got := SplitRecipients(input)

			want := make([]string, 0, len(parts))
			for _, p := range parts {
				if trimmed := strings.TrimSpace(p); trimmed != "" {
					want = append(want, trimmed)
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("SplitRecipients(%q) = %v, want %v", input, got, want)
			}
			for _, addr := range got {
				if addr == "" || strings.TrimSpace(addr) != addr {
					t.Fatalf("bad element %q in %v", addr, got)
				}
				if strings.ContainsAny(addr, ",;") {
					t.Fatalf("separator leaked into %q", addr)
				}
			}
			// Re-splitting a joined result is idempotent.
			if again := SplitRecipients(strings.Join(got, ", ")); !reflect.DeepEqual(again, got) {
				t.Fatalf("not idempotent: %v -> %v", got, again)
			}
		})
	})

	t.Run("fixed examples", func(t *testing.T) {
		cases := []struct {
			in   string
			want []string
		}{
			{"", []string{}},
			{"   ", []string{}},
			{"a@x.com", []string{"a@x.com"}},
			{" a@x.com ; b@y.com ,, c@z.com ", []string{"a@x.com", "b@y.com", "c@z.com"}},
			{"a@x.com,a@x.com; a@x.com", []string{"a@x.com", "a@x.com", "a@x.com"}},
		}
		for _, tc := range cases {
			if got := SplitRecipients(tc.in); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("SplitRecipients(%q) = %#v, want %#v", tc.in, got, tc.want)
			}
		}
	})
}

func TestValidateDraftProperties(t *testing.T) {
	t.Run("valid drafts pass", func(t *testing.T) {
		seps := []string{",", ";", ", ", "; "}
		rapid.Check(t, func(t *rapid.T) {
			email := func(label string) string {
				local := rapid.StringMatching(`[a-z][a-z0-9]{0,10}`).Draw(t, label+"local")
				domain := rapid.StringMatching(`[a-z][a-z0-9]{0,10}`).Draw(t, label+"domain")
				return local + "@" + domain + ".com"
			}
			join := func(label string, min, max int) string {
				n := rapid.IntRange(min, max).Draw(t, label+"n")
				list := make([]string, 0, n)
				for i := 0; i < n; i++ {
					list = append(list, email(fmt.Sprintf("%s%d", label, i)))
				}
				sep := seps[rapid.IntRange(0, len(seps)-1).Draw(t, label+"sep")]
				return strings.Join(list, sep)
			}
			opts := CreateDraftOptions{
				To:      join("to", 1, 3),
				Cc:      join("cc", 0, 2),
				Bcc:     join("bcc", 0, 2),
				Subject: "s" + rapid.String().Draw(t, "subject"),
				Body:    "b" + rapid.String().Draw(t, "body"),
			}
			if err := ValidateDraft(opts); err != nil {
				t.Fatalf("ValidateDraft(%+v) = %v, want nil", opts, err)
			}
		})
	})

	t.Run("invalid drafts rejected", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			good := CreateDraftOptions{
				To:      "a@example.com",
				Cc:      "c@example.com",
				Bcc:     "b@example.com",
				Subject: "Hello",
				Body:    "World",
			}
			if err := ValidateDraft(good); err != nil {
				t.Fatalf("baseline draft invalid: %v", err)
			}
			kind := rapid.IntRange(0, 9).Draw(t, "kind")
			opts := good
			switch kind {
			case 0:
				opts.To = ""
			case 1:
				opts.To = " , ; "
			case 2:
				opts.To = "not-an-email"
			case 3:
				opts.To = "a@example.com, bad-address"
			case 4:
				opts.Cc = "bad"
			case 5:
				opts.Bcc = "a@b"
			case 6:
				opts.Subject = "   "
			case 7:
				opts.Body = "\t\n"
			case 8:
				opts.To = "@example.com"
			case 9:
				opts.To = "a@@example.com"
			}
			requireInvalidArgument(t, ValidateDraft(opts))
		})
	})
}

func TestValidateEventDraftProperties(t *testing.T) {
	t.Run("valid event drafts pass", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			startSec := rapid.Int64Range(0, 4_000_000_000).Draw(t, "startSec")
			durSec := rapid.Int64Range(1, 100_000).Draw(t, "durSec")
			start := time.Unix(startSec, 0).UTC()
			end := time.Unix(startSec+durSec, 0).UTC()
			n := rapid.IntRange(0, 3).Draw(t, "n")
			attendees := make([]string, 0, n)
			for i := 0; i < n; i++ {
				local := rapid.StringMatching(`[a-z][a-z0-9]{0,8}`).Draw(t, "local")
				domain := rapid.StringMatching(`[a-z][a-z0-9]{0,8}`).Draw(t, "domain")
				attendees = append(attendees, local+"@"+domain+".com")
			}
			opts := CreateEventDraftOptions{
				Subject:   "s" + rapid.String().Draw(t, "subject"),
				Start:     start.Format(time.RFC3339),
				End:       end.Format(time.RFC3339),
				Attendees: attendees,
			}
			if err := ValidateEventDraft(opts); err != nil {
				t.Fatalf("ValidateEventDraft(%+v) = %v, want nil", opts, err)
			}
		})
	})

	t.Run("invalid event drafts rejected", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			good := CreateEventDraftOptions{
				Subject:   "Sync",
				Start:     "2026-12-16T10:00:00Z",
				End:       "2026-12-16T11:00:00Z",
				Attendees: []string{"a@example.com"},
			}
			if err := ValidateEventDraft(good); err != nil {
				t.Fatalf("baseline event invalid: %v", err)
			}
			kind := rapid.IntRange(0, 8).Draw(t, "kind")
			opts := good
			switch kind {
			case 0:
				opts.Subject = "  "
			case 1:
				opts.Start = "tomorrow"
			case 2:
				opts.End = "not-a-time"
			case 3:
				opts.Start = "2026-12-16T11:00:00Z"
				opts.End = "2026-12-16T10:00:00Z"
			case 4:
				opts.Start = "2026-12-16T10:00:00Z"
				opts.End = "2026-12-16T10:00:00Z"
			case 5:
				opts.Attendees = []string{"not-an-email"}
			case 6:
				opts.Attendees = []string{"a@example.com, nope"}
			case 7:
				opts.Attendees = []string{"a@example.com; @bad.com"}
			case 8:
				opts.Start = ""
			}
			requireInvalidArgument(t, ValidateEventDraft(opts))
		})
	})

	t.Run("attendee separators are split", func(t *testing.T) {
		opts := CreateEventDraftOptions{
			Subject:   "Sync",
			Start:     "2026-12-16T10:00:00Z",
			End:       "2026-12-16T11:00:00Z",
			Attendees: []string{"a@example.com, b@example.com", "c@example.com; d@example.com"},
		}
		if err := ValidateEventDraft(opts); err != nil {
			t.Fatalf("expected valid attendees, got %v", err)
		}
	})
}

func TestGroupEventsByDayProperties(t *testing.T) {
	locations := []*time.Location{
		time.UTC,
		time.FixedZone("UTC+2", 2*3600),
		time.FixedZone("UTC-5", -5*3600),
		time.FixedZone("UTC+5:45", 5*3600+45*60),
	}
	badStarts := []string{
		"",
		"not-a-time",
		"2026-13-01T00:00:00Z",
		"2026-01-01 10:00:00",
		"2026-01-01T10:00:00",
		"2026-01-01T10:00:00+99:00",
	}
	rapid.Check(t, func(t *rapid.T) {
		loc := locations[rapid.IntRange(0, len(locations)-1).Draw(t, "loc")]
		n := rapid.IntRange(0, 25).Draw(t, "n")
		events := make([]Event, 0, n)
		validIDs := make([]string, 0, n)
		validCount := 0
		for i := 0; i < n; i++ {
			id := fmt.Sprintf("ev-%d", i)
			if rapid.Bool().Draw(t, "valid") {
				// Small timestamp range encourages same-day and equal-start ties.
				sec := rapid.Int64Range(1_780_000_000, 1_780_000_000+72*3600).Draw(t, "sec")
				off := rapid.IntRange(-12, 14).Draw(t, "off") * 3600
				start := time.Unix(sec, 0).In(time.FixedZone("gen", off)).Format(time.RFC3339)
				events = append(events, Event{
					EntryID: id,
					Subject: fmt.Sprintf("subject-%d", i),
					Start:   start,
					End:     start,
				})
				validIDs = append(validIDs, id)
				validCount++
			} else {
				bad := badStarts[rapid.IntRange(0, len(badStarts)-1).Draw(t, "bad")]
				events = append(events, Event{EntryID: id, Start: bad})
			}
		}
		original := make([]Event, len(events))
		copy(original, events)

		groups := GroupEventsByDay(events, loc)

		if !reflect.DeepEqual(original, events) {
			t.Fatalf("input slice was mutated:\nbefore=%+v\nafter=%+v", original, events)
		}
		if len(groups) == 0 && validCount > 0 {
			t.Fatalf("got no groups for %d valid events", validCount)
		}

		seen := map[string]int{}
		total := 0
		var prevDay time.Time
		for gi, g := range groups {
			key := g.Day.Format("2006-01-02")
			if g.Label != g.Day.Format("Mon, Jan 2") {
				t.Fatalf("label = %q, want %q", g.Label, g.Day.Format("Mon, Jan 2"))
			}
			if g.Day.Hour() != 0 || g.Day.Minute() != 0 || g.Day.Second() != 0 || g.Day.Nanosecond() != 0 {
				t.Fatalf("day %v is not local midnight", g.Day)
			}
			if g.Day.Format("2006-01-02") != key {
				t.Fatalf("day key mismatch")
			}
			if gi > 0 && !g.Day.After(prevDay) {
				t.Fatalf("groups not sorted ascending: %v then %v", prevDay, g.Day)
			}
			prevDay = g.Day

			var prevStart time.Time
			for ei, ev := range g.Events {
				st, err := time.Parse(time.RFC3339, strings.TrimSpace(ev.Start))
				if err != nil {
					t.Fatalf("output contains unparseable event %+v: %v", ev, err)
				}
				if ei > 0 && st.Before(prevStart) {
					t.Fatalf("events not sorted by start: %v before %v", st, prevStart)
				}
				prevStart = st
				if gotDay := st.In(loc).Format("2006-01-02"); gotDay != key {
					t.Fatalf("event %q on day %s placed in group %s", ev.EntryID, gotDay, key)
				}
				seen[ev.EntryID]++
				total++
			}
		}
		if total != validCount {
			t.Fatalf("output events = %d, want %d", total, validCount)
		}
		for _, id := range validIDs {
			if seen[id] != 1 {
				t.Fatalf("event %q appeared %d times, want 1", id, seen[id])
			}
		}
		for _, ev := range original {
			if _, ok := seen[ev.EntryID]; ok && !containsString(validIDs, ev.EntryID) {
				t.Fatalf("invalid event %q was included", ev.EntryID)
			}
		}
	})
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestGroupEventsByDayDeterministic(t *testing.T) {
	loc := time.FixedZone("UTC-5", -5*3600)
	events := []Event{
		{EntryID: "late-next-day", Start: "2026-12-17T02:00:00Z"},    // Dec 16 21:00 local
		{EntryID: "invalid", Start: "bogus"},                         // skipped
		{EntryID: "early", Start: "2026-12-16T14:00:00Z"},            // Dec 16 09:00 local
		{EntryID: "tie-a", Start: "2026-12-16T15:00:00Z"},            // Dec 16 10:00 local
		{EntryID: "tie-b", Start: "2026-12-16T15:00:00+00:00"},       // Dec 16 10:00 local, tie
		{EntryID: "next-day", Start: "2026-12-17T06:00:00Z"},         // Dec 17 01:00 local
		{EntryID: "earlier-day", Start: "2026-12-15T23:00:00Z"},      // Dec 15 18:00 local
		{EntryID: "offset-same", Start: "2026-12-16T15:30:00+02:00"}, // Dec 16 08:30 local
	}
	original := append([]Event(nil), events...)
	groups := GroupEventsByDay(events, loc)
	if !reflect.DeepEqual(original, events) {
		t.Fatalf("input mutated")
	}
	if len(groups) != 3 {
		t.Fatalf("groups = %d, want 3: %+v", len(groups), groups)
	}
	wantDays := []string{"2026-12-15", "2026-12-16", "2026-12-17"}
	for i, d := range wantDays {
		if got := groups[i].Day.Format("2006-01-02"); got != d {
			t.Fatalf("group %d day = %s, want %s", i, got, d)
		}
	}
	wantLabel := groups[1].Day.Format("Mon, Jan 2")
	if groups[1].Label != wantLabel {
		t.Fatalf("label = %q, want %q", groups[1].Label, wantLabel)
	}
	var ids []string
	for _, ev := range groups[1].Events {
		ids = append(ids, ev.EntryID)
	}
	wantIDs := []string{"offset-same", "early", "tie-a", "tie-b", "late-next-day"}
	if !reflect.DeepEqual(ids, wantIDs) {
		t.Fatalf("day events = %v, want %v", ids, wantIDs)
	}
}

func TestGroupEventsByDayEmptyAndNilLoc(t *testing.T) {
	if got := GroupEventsByDay(nil, nil); len(got) != 0 {
		t.Fatalf("empty input gave %+v", got)
	}
	events := []Event{{EntryID: "a", Start: "2026-12-16T10:00:00Z"}}
	groups := GroupEventsByDay(events, nil)
	if len(groups) != 1 || groups[0].Day.Location() != time.UTC {
		t.Fatalf("nil loc should default to UTC, got %+v", groups)
	}
	if groups[0].Label != "Wed, Dec 16" {
		t.Fatalf("label = %q", groups[0].Label)
	}
}

func TestToolName(t *testing.T) {
	want := map[string]string{
		"status":               "outlook_status",
		"health":               "health_check",
		"guardrails":           "guardrails_status",
		"whoami":               "whoami",
		"login":                "outlook_login",
		"list_folders":         "list_folders",
		"list_mail":            "list_mail",
		"read_mail":            "read_mail",
		"search_mail":          "search_mail",
		"download_attachment":  "download_attachment",
		"create_draft":         "create_draft",
		"send_draft":           "send_draft",
		"reply_mail":           "reply_mail",
		"move_mail":            "move_mail",
		"mark_read":            "mark_read",
		"flag_mail":            "flag_mail",
		"list_events":          "list_events",
		"read_event":           "read_event",
		"find_freeslots":       "find_freeslots",
		"find_freeslots_multi": "find_freeslots_multi",
		"create_event_draft":   "create_event_draft",
		"send_event_invites":   "send_event_invites",
		"respond_meeting":      "respond_meeting",
		"search_contacts":      "search_contacts",
		"get_contact_details":  "get_contact_details",
		"list_rules":           "list_rules",
		"create_rule":          "create_rule",
		"toggle_rule":          "toggle_rule",
		"delete_rule":          "delete_rule",
	}
	if len(want) != 29 {
		t.Fatalf("expected 29 operations, have %d", len(want))
	}
	for op, tool := range want {
		if got := ToolName(op); got != tool {
			t.Errorf("ToolName(%q) = %q, want %q", op, got, tool)
		}
	}
	if got := ToolName("unknown"); got != "" {
		t.Errorf("ToolName(unknown) = %q, want empty", got)
	}
}
