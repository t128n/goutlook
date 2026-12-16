package analyze

import (
	"context"
	"fmt"
	"math/rand"
	"reflect"
	"sort"
	"strings"
	"time"

	"goutlook/internal/outlook"
)

func (r *runner) propertyChecks() {
	const section = "properties"
	rng := rand.New(rand.NewSource(r.seed))

	r.check(section, "SplitRecipients invariants (100 random)", func(ctx context.Context) (string, error) {
		tokens := []string{
			"dana.whitfield@contoso.com",
			"marcus.lee@contoso.com",
			"priya.nair@northwind.com",
			"avery.chen@contoso.com",
			"user+tag@example.org",
			"  dana@contoso.com  ",
			"\tpriya@northwind.com\t",
			"",
			"   ",
		}
		seps := []string{",", ";", ", ", "; ", " , ", " ; ", ",\t", ";  "}
		roundTrips := 0
		for i := 0; i < 100; i++ {
			n := rng.Intn(7)
			rawTokens := make([]string, 0, n)
			var expected []string
			for j := 0; j < n; j++ {
				tok := tokens[rng.Intn(len(tokens))]
				rawTokens = append(rawTokens, tok)
				if trimmed := strings.TrimSpace(tok); trimmed != "" {
					expected = append(expected, trimmed)
				}
			}
			var b strings.Builder
			if rng.Intn(3) == 0 {
				b.WriteString("  ")
			}
			for j, tok := range rawTokens {
				if j > 0 {
					b.WriteString(seps[rng.Intn(len(seps))])
				}
				b.WriteString(tok)
			}
			if rng.Intn(3) == 0 {
				b.WriteString(" \t")
			}
			input := b.String()
			got := outlook.SplitRecipients(input)
			if len(got) != len(expected) {
				return "", fmt.Errorf("case %d: SplitRecipients(%q)=%v, want %v", i, input, got, expected)
			}
			for k := range got {
				if got[k] != expected[k] {
					return "", fmt.Errorf("case %d: item %d = %q, want %q", i, k, got[k], expected[k])
				}
				if got[k] == "" || got[k] != strings.TrimSpace(got[k]) {
					return "", fmt.Errorf("case %d: item %d = %q is empty or untrimmed", i, k, got[k])
				}
				if strings.ContainsAny(got[k], ",;") {
					return "", fmt.Errorf("case %d: item %d = %q still contains delimiter", i, k, got[k])
				}
			}
			joined := strings.Join(got, ", ")
			again := outlook.SplitRecipients(joined)
			if !reflect.DeepEqual(again, got) {
				return "", fmt.Errorf("case %d: roundtrip SplitRecipients(%q)=%v != %v", i, joined, again, got)
			}
			roundTrips++
			if len(got) > 0 {
				draft := outlook.CreateDraftOptions{
					To:      strings.Join(got, "; "),
					Subject: "Recipient property",
					Body:    "Body",
				}
				if err := outlook.ValidateDraft(draft); err != nil {
					return "", fmt.Errorf("case %d: valid recipients rejected: %v", i, err)
				}
			}
		}
		if len(outlook.SplitRecipients("")) != 0 {
			return "", fmt.Errorf("empty input did not return empty slice")
		}
		return fmt.Sprintf("100 random recipient strings, %d round-trips checked", roundTrips), nil
	})

	r.check(section, "randomized mail mutations keep folder counts consistent", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			type modelMail struct {
				folder string
				read   bool
			}
			model := map[string]*modelMail{}
			folders, err := svc.ListFolders(ctx, 0)
			if err != nil {
				return fmt.Errorf("ListFolders: %w", err)
			}
			nameToID := map[string]string{}
			for _, f := range folders {
				nameToID[strings.ToLower(f.Name)] = f.ID
				list, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: f.ID, Limit: 100})
				if err != nil {
					return fmt.Errorf("ListMail %s: %w", f.Name, err)
				}
				if len(list.Items) >= 100 {
					return fmt.Errorf("folder %s too large for full consistency check", f.Name)
				}
				for _, item := range list.Items {
					if _, dup := model[item.EntryID]; dup {
						return fmt.Errorf("message %s appears in more than one folder", item.EntryID)
					}
					model[item.EntryID] = &modelMail{folder: f.ID, read: item.IsRead}
				}
			}
			if len(model) == 0 {
				return fmt.Errorf("fixture has no mail")
			}
			verifyAll := func() error {
				folders, err := svc.ListFolders(ctx, 0)
				if err != nil {
					return fmt.Errorf("ListFolders: %w", err)
				}
				type counts struct{ total, unread int }
				expected := map[string]counts{}
				for _, m := range model {
					c := expected[m.folder]
					c.total++
					if !m.read {
						c.unread++
					}
					expected[m.folder] = c
				}
				for _, f := range folders {
					c := expected[f.ID]
					if f.TotalCount != c.total || f.UnreadCount != c.unread {
						return fmt.Errorf("folder %s counts total=%d unread=%d, want total=%d unread=%d", f.Name, f.TotalCount, f.UnreadCount, c.total, c.unread)
					}
					list, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: f.ID, Limit: 100})
					if err != nil {
						return fmt.Errorf("ListMail %s: %w", f.Name, err)
					}
					if list.Count != len(list.Items) || len(list.Items) != c.total {
						return fmt.Errorf("folder %s list count=%d items=%d, want %d", f.Name, list.Count, len(list.Items), c.total)
					}
					unread := 0
					for _, item := range list.Items {
						m := model[item.EntryID]
						if m == nil {
							return fmt.Errorf("listed message %s is not in model", item.EntryID)
						}
						if m.folder != f.ID {
							return fmt.Errorf("message %s listed in %s but model folder is %s", item.EntryID, f.Name, m.folder)
						}
						if item.IsRead != m.read {
							return fmt.Errorf("message %s is_read=%t, want %t", item.EntryID, item.IsRead, m.read)
						}
						if !item.IsRead {
							unread++
						}
					}
					if unread != c.unread {
						return fmt.Errorf("folder %s unread items=%d, want %d", f.Name, unread, c.unread)
					}
				}
				return nil
			}
			if err := verifyAll(); err != nil {
				return fmt.Errorf("initial state: %w", err)
			}
			ids := make([]string, 0, len(model))
			for id := range model {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			var moveTargets []string
			for _, name := range []string{"inbox", "archive", "work", "projects"} {
				if id, ok := nameToID[name]; ok {
					moveTargets = append(moveTargets, id)
				}
			}
			if len(moveTargets) < 2 {
				return fmt.Errorf("not enough move target folders: %v", moveTargets)
			}
			toggles, moves := 0, 0
			for step := 0; step < 30; step++ {
				id := ids[rng.Intn(len(ids))]
				m := model[id]
				if rng.Intn(2) == 0 {
					// MarkRead's unread parameter: passing the current read
					// state flips it (read -> unread, unread -> read).
					unreadParam := m.read
					if err := svc.MarkRead(ctx, id, unreadParam, true); err != nil {
						return fmt.Errorf("step %d MarkRead(%s, unread=%t): %w", step, id, unreadParam, err)
					}
					m.read = !m.read
					toggles++
				} else {
					candidates := make([]string, 0, len(moveTargets))
					for _, f := range moveTargets {
						if f != m.folder {
							candidates = append(candidates, f)
						}
					}
					if len(candidates) == 0 {
						candidates = moveTargets
					}
					dest := candidates[rng.Intn(len(candidates))]
					if err := svc.MoveMail(ctx, id, dest, true); err != nil {
						return fmt.Errorf("step %d MoveMail(%s, %s): %w", step, id, dest, err)
					}
					m.folder = dest
					moves++
				}
				if err := verifyAll(); err != nil {
					return fmt.Errorf("after step %d (%s): %w", step, id, err)
				}
			}
			// WhoAmI inbox counts must agree with the model too.
			profile, err := svc.WhoAmI(ctx)
			if err != nil {
				return fmt.Errorf("WhoAmI: %w", err)
			}
			inboxID := nameToID["inbox"]
			total, unread := 0, 0
			for _, m := range model {
				if m.folder == inboxID {
					total++
					if !m.read {
						unread++
					}
				}
			}
			if profile.InboxTotal != total || profile.InboxUnread != unread {
				return fmt.Errorf("whoami inbox total=%d unread=%d, want total=%d unread=%d", profile.InboxTotal, profile.InboxUnread, total, unread)
			}
			out = fmt.Sprintf("30 random operations (%d toggles, %d moves), counts consistent each step", toggles, moves)
			return nil
		})
		return out, err
	})

	r.check(section, "search results are subsets of full listings (30 random queries)", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			folders, err := svc.ListFolders(ctx, 0)
			if err != nil {
				return fmt.Errorf("ListFolders: %w", err)
			}
			allIDs := map[string]bool{}
			inboxIDs := map[string]bool{}
			for _, f := range folders {
				list, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: f.ID, Limit: 100})
				if err != nil {
					return fmt.Errorf("ListMail %s: %w", f.Name, err)
				}
				for _, item := range list.Items {
					allIDs[item.EntryID] = true
					if strings.EqualFold(f.Name, "Inbox") {
						inboxIDs[item.EntryID] = true
					}
				}
			}
			queries := []string{"budget", "phoenix", "dana", "contoso", "review", "invoice", "welcome", "zzzz-none"}
			nonEmpty := 0
			for i := 0; i < 30; i++ {
				q := queries[rng.Intn(len(queries))]
				limit := 1 + rng.Intn(5)
				folder := ""
				allowed := allIDs
				if rng.Intn(2) == 0 {
					folder = "inbox"
					allowed = inboxIDs
				}
				res, err := svc.SearchMail(ctx, outlook.SearchMailOptions{Query: q, Folder: folder, Limit: limit})
				if err != nil {
					return fmt.Errorf("query %d (%q folder=%q limit=%d): %w", i, q, folder, limit, err)
				}
				if res.Query != q {
					return fmt.Errorf("query %d: result.Query=%q, want %q", i, res.Query, q)
				}
				if res.Count != len(res.Items) {
					return fmt.Errorf("query %d: count=%d len(items)=%d", i, res.Count, len(res.Items))
				}
				if len(res.Items) > limit {
					return fmt.Errorf("query %d: %d items > limit %d", i, len(res.Items), limit)
				}
				if res.NextCursor != "" && !res.Truncated {
					return fmt.Errorf("query %d: next_cursor set without truncated", i)
				}
				seen := map[string]bool{}
				for _, item := range res.Items {
					if seen[item.EntryID] {
						return fmt.Errorf("query %d: duplicate item %s", i, item.EntryID)
					}
					seen[item.EntryID] = true
					if !allowed[item.EntryID] {
						return fmt.Errorf("query %d: item %s is not in the full %q listing", i, item.EntryID, folder)
					}
				}
				if len(res.Items) > 0 {
					nonEmpty++
				}
			}
			if nonEmpty == 0 {
				return fmt.Errorf("no random search returned any results")
			}
			out = fmt.Sprintf("30 random folder/all-mail queries were strict subsets; %d non-empty", nonEmpty)
			return nil
		})
		return out, err
	})

	r.check(section, "event grouping partitions and sorts (10 shuffles)", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			events, err := svc.ListEvents(ctx, outlook.ListEventsOptions{DaysBack: 30, DaysAhead: 30, Limit: 200})
			if err != nil {
				return fmt.Errorf("ListEvents: %w", err)
			}
			if len(events) == 0 {
				return fmt.Errorf("no events in 60-day window")
			}
			original := append([]outlook.Event(nil), events...)
			checkGroups := func(groups []outlook.DayGroup) ([]string, error) {
				var sig []string
				seen := map[string]bool{}
				var prevDay time.Time
				for gi, g := range groups {
					if g.Label == "" {
						return nil, fmt.Errorf("group %d has empty label", gi)
					}
					if gi > 0 && !g.Day.After(prevDay) {
						return nil, fmt.Errorf("day groups not strictly ascending at %d", gi)
					}
					prevDay = g.Day
					var prevStart time.Time
					for ei, ev := range g.Events {
						if seen[ev.EntryID] {
							return nil, fmt.Errorf("event %s appears twice", ev.EntryID)
						}
						seen[ev.EntryID] = true
						start, err := time.Parse(time.RFC3339, strings.TrimSpace(ev.Start))
						if err != nil {
							return nil, fmt.Errorf("grouped event %s has unparsable start %q", ev.EntryID, ev.Start)
						}
						utc := start.UTC()
						if utc.Year() != g.Day.Year() || utc.Month() != g.Day.Month() || utc.Day() != g.Day.Day() {
							return nil, fmt.Errorf("event %s on %s placed in day %s", ev.EntryID, utc.Format("2006-01-02"), g.Day.Format("2006-01-02"))
						}
						if ei > 0 && start.Before(prevStart) {
							return nil, fmt.Errorf("events within group %s not sorted", g.Label)
						}
						prevStart = start
						sig = append(sig, g.Day.Format("2006-01-02")+"|"+ev.EntryID)
					}
				}
				if len(seen) != len(events) {
					return nil, fmt.Errorf("partitioned %d events, input has %d", len(seen), len(events))
				}
				for _, ev := range events {
					if !seen[ev.EntryID] {
						return nil, fmt.Errorf("event %s missing from groups", ev.EntryID)
					}
				}
				return sig, nil
			}
			baselineGroups := outlook.GroupEventsByDay(events, time.UTC)
			baseline, err := checkGroups(baselineGroups)
			if err != nil {
				return fmt.Errorf("baseline: %w", err)
			}
			if !reflect.DeepEqual(events, original) {
				return fmt.Errorf("GroupEventsByDay mutated its input")
			}
			for i := 0; i < 10; i++ {
				shuffled := append([]outlook.Event(nil), original...)
				rng.Shuffle(len(shuffled), func(a, b int) { shuffled[a], shuffled[b] = shuffled[b], shuffled[a] })
				groups := outlook.GroupEventsByDay(shuffled, time.UTC)
				sig, err := checkGroups(groups)
				if err != nil {
					return fmt.Errorf("shuffle %d: %w", i, err)
				}
				if !reflect.DeepEqual(sig, baseline) {
					return fmt.Errorf("shuffle %d changed grouping order", i)
				}
			}
			withBad := append(append([]outlook.Event(nil), original...), outlook.Event{EntryID: "bad-start", Start: "not-a-time"})
			badGroups := outlook.GroupEventsByDay(withBad, time.UTC)
			badSig, err := checkGroupsWith(badGroups, len(original))
			if err != nil {
				return fmt.Errorf("with unparsable event: %w", err)
			}
			if !reflect.DeepEqual(badSig, baseline) {
				return fmt.Errorf("unparsable event changed valid grouping")
			}
			out = fmt.Sprintf("%d events in %d day groups, invariant across 10 shuffles", len(events), len(baselineGroups))
			return nil
		})
		return out, err
	})
}

// checkGroupsWith mirrors the grouping invariant check but allows the input to
// contain extra unparsable events that must be skipped.
func checkGroupsWith(groups []outlook.DayGroup, wantEvents int) ([]string, error) {
	var sig []string
	seen := map[string]bool{}
	for _, g := range groups {
		for _, ev := range g.Events {
			if ev.EntryID == "bad-start" {
				return nil, fmt.Errorf("unparsable event was not skipped")
			}
			if seen[ev.EntryID] {
				return nil, fmt.Errorf("duplicate event %s", ev.EntryID)
			}
			seen[ev.EntryID] = true
			sig = append(sig, g.Day.Format("2006-01-02")+"|"+ev.EntryID)
		}
	}
	if len(seen) != wantEvents {
		return nil, fmt.Errorf("got %d valid events, want %d", len(seen), wantEvents)
	}
	return sig, nil
}
