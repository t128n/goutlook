package mockmcp

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"goutlook/internal/mcp"

	"pgregory.net/rapid"
)

var fixtureMailIDs = []string{
	"m-001", "m-002", "m-003", "m-004", "m-005", "m-006", "m-007", "m-008", "m-009",
	"m-010", "m-011", "m-012", "m-013", "m-014", "m-015", "m-016", "m-017",
}

var fixtureFolderNames = []string{"Inbox", "Archive", "Work", "Receipts", "Drafts", "Sent Items", "Projects"}

func newPropClient(s *Server) *mcp.Client {
	return mcp.NewClient(s.NewClientTransport())
}

func stringsOfMaps(items []map[string]any, key string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, _ := item[key].(string)
		out = append(out, s)
	}
	return out
}

func countPageFolders(t fataler, c *mcp.Client) map[string]int {
	folders := callArr(t, c, "list_folders", map[string]any{"max_depth": 6})
	out := map[string]int{}
	for _, raw := range folders {
		f := asMap(raw)
		out[f["name"].(string)] = num(f["total_count"])
	}
	return out
}

func sumCounts(counts map[string]int) int {
	total := 0
	for _, v := range counts {
		total += v
	}
	return total
}

func TestPropertyPaginationCompleteness(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newFixedServer(Options{AllowSend: false, Seed: rapid.Int64().Draw(t, "seed")})
		c := newPropClient(s)
		defer c.Close()

		limit := rapid.IntRange(1, 7).Draw(t, "limit")
		sortOrder := rapid.SampledFrom([]string{"newest", "oldest"}).Draw(t, "sort")
		unreadOnly := rapid.Bool().Draw(t, "unreadOnly")
		folder := rapid.SampledFrom([]string{"inbox", "work", "archive", "sent", "drafts"}).Draw(t, "folder")
		since := rapid.SampledFrom([]string{
			"",
			formatTime(fixedNow.Add(-1 * time.Hour)),
			formatTime(fixedNow.Add(-24 * time.Hour)),
			formatTime(fixedNow.Add(-5 * 24 * time.Hour)),
		}).Draw(t, "since")

		baseArgs := func() map[string]any {
			args := map[string]any{
				"folder":      folder,
				"sort":        sortOrder,
				"unread_only": unreadOnly,
			}
			if since != "" {
				args["since_iso"] = since
			}
			return args
		}
		fullArgs := baseArgs()
		fullArgs["limit"] = 100
		full := callMap(t, c, "list_mail", fullArgs)
		fullItems := asMaps(full["items"])
		if len(fullItems) > 100 {
			t.Fatalf("full page exceeded 100")
		}
		if full["truncated"] != false {
			t.Fatalf("full list should not be truncated: %v", full)
		}
		if _, has := full["next_cursor"]; has {
			t.Fatalf("full list should have no cursor")
		}

		var sinceTime time.Time
		if since != "" {
			sinceTime, _ = time.Parse(time.RFC3339, since)
		}
		var collected []map[string]any
		cursor := ""
		for page := 0; page < 100; page++ {
			args := baseArgs()
			args["limit"] = limit
			if cursor != "" {
				args["cursor"] = cursor
			}
			res := callMap(t, c, "list_mail", args)
			items := asMaps(res["items"])
			if num(res["count"]) != len(items) || len(items) > limit {
				t.Fatalf("bad page shape: %v", res)
			}
			truncated, _ := res["truncated"].(bool)
			next, hasNext := res["next_cursor"].(string)
			if truncated != (next != "") {
				t.Fatalf("truncated=%v next=%q mismatch", truncated, next)
			}
			if !hasNext && next != "" {
				t.Fatalf("unexpected next_cursor=%q", next)
			}
			coverage := asMap(res["coverage"])
			if len(items) == 0 {
				if coverage["oldest_received"] != nil || coverage["newest_received"] != nil {
					t.Fatalf("empty coverage=%v", coverage)
				}
			} else {
				times := stringsOfMaps(items, "received_time")
				minT, maxT := times[0], times[0]
				for _, tm := range times {
					if tm < minT {
						minT = tm
					}
					if tm > maxT {
						maxT = tm
					}
				}
				if coverage["oldest_received"] != minT || coverage["newest_received"] != maxT {
					t.Fatalf("coverage=%v want oldest=%s newest=%s", coverage, minT, maxT)
				}
			}
			for _, it := range items {
				if unreadOnly && it["is_read"] != false {
					t.Fatalf("unread_only returned read item: %v", it)
				}
				if since != "" {
					rt, err := time.Parse(time.RFC3339, it["received_time"].(string))
					if err != nil || rt.Before(sinceTime) {
						t.Fatalf("item %v before since %v (err=%v)", it["received_time"], since, err)
					}
				}
			}
			collected = append(collected, items...)
			if !truncated {
				break
			}
			if next == "" {
				t.Fatalf("truncated page missing next_cursor")
			}
			cursor = next
		}
		if len(collected) != len(fullItems) {
			t.Fatalf("pagination collected=%d full=%d", len(collected), len(fullItems))
		}
		for i := range fullItems {
			if collected[i]["entry_id"] != fullItems[i]["entry_id"] {
				t.Fatalf("pagination mismatch at %d: %v vs %v", i, collected[i]["entry_id"], fullItems[i]["entry_id"])
			}
		}
		// Verify global ordering.
		for i := 1; i < len(collected); i++ {
			prev, _ := time.Parse(time.RFC3339, collected[i-1]["received_time"].(string))
			cur, _ := time.Parse(time.RFC3339, collected[i]["received_time"].(string))
			if sortOrder == "oldest" && cur.Before(prev) {
				t.Fatalf("oldest order violated at %d", i)
			}
			if sortOrder == "newest" && cur.After(prev) {
				t.Fatalf("newest order violated at %d", i)
			}
		}
	})
}

func TestPropertySearchPaginationAndCompleteness(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newFixedServer(Options{AllowSend: false, Seed: rapid.Int64().Draw(t, "seed")})
		c := newPropClient(s)
		defer c.Close()

		query := rapid.SampledFrom([]string{"budget", "phoenix", "contoso", "a", "review", "zzz", "Dana", "  project  "}).Draw(t, "query")
		query = strings.TrimSpace(query)
		limit := rapid.IntRange(1, 3).Draw(t, "limit")
		folder := rapid.SampledFrom([]string{"", "Inbox", "Work", "Archive"}).Draw(t, "folder")

		fullArgs := map[string]any{"query": query, "limit": 100}
		if folder != "" {
			fullArgs["folder"] = folder
		}
		full := callMap(t, c, "search_mail", fullArgs)
		fullItems := asMaps(full["items"])
		if len(asMaps(full["items"])) != num(full["count"]) || full["truncated"] != false {
			t.Fatalf("full search=%v", full)
		}

		var collected []map[string]any
		cursor := ""
		for page := 0; page < 100; page++ {
			args := map[string]any{"query": query, "limit": limit}
			if folder != "" {
				args["folder"] = folder
			}
			if cursor != "" {
				args["cursor"] = cursor
			}
			res := callMap(t, c, "search_mail", args)
			if res["query"] != query {
				t.Fatalf("query echo=%v want %q", res["query"], query)
			}
			items := asMaps(res["items"])
			if num(res["count"]) != len(items) || len(items) > limit {
				t.Fatalf("bad search page=%v", res)
			}
			truncated, _ := res["truncated"].(bool)
			next, _ := res["next_cursor"].(string)
			if truncated != (next != "") {
				t.Fatalf("search truncated/cursor mismatch")
			}
			collected = append(collected, items...)
			if !truncated {
				break
			}
			cursor = next
		}
		if len(collected) != len(fullItems) {
			t.Fatalf("search pagination collected=%d full=%d", len(collected), len(fullItems))
		}
		seen := map[string]bool{}
		for i := range fullItems {
			if collected[i]["entry_id"] != fullItems[i]["entry_id"] {
				t.Fatalf("search pagination order mismatch at %d", i)
			}
			id := collected[i]["entry_id"].(string)
			if seen[id] {
				t.Fatalf("duplicate search id %s", id)
			}
			seen[id] = true
		}
	})
}

func TestPropertyConfirmRequired(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		allowSend := rapid.Bool().Draw(t, "allowSend")
		s := newFixedServer(Options{AllowSend: allowSend, Seed: rapid.Int64().Draw(t, "seed")})
		c := newPropClient(s)
		defer c.Close()

		target := rapid.SampledFrom([]string{
			"send_draft", "move_mail", "mark_read", "flag_mail", "send_event_invites",
			"respond_meeting", "create_rule", "toggle_rule", "delete_rule",
		}).Draw(t, "target")
		var args map[string]any
		switch target {
		case "send_draft":
			args = map[string]any{"entry_id": "m-011"}
		case "move_mail":
			args = map[string]any{"entry_id": rapid.SampledFrom(fixtureMailIDs).Draw(t, "mail"), "folder": rapid.SampledFrom(fixtureFolderNames).Draw(t, "folder")}
		case "mark_read":
			args = map[string]any{"entry_id": rapid.SampledFrom(fixtureMailIDs).Draw(t, "mail"), "unread": rapid.Bool().Draw(t, "unread")}
		case "flag_mail":
			args = map[string]any{"entry_id": rapid.SampledFrom(fixtureMailIDs).Draw(t, "mail"), "flag_status": rapid.SampledFrom([]string{"flagged", "complete", "notFlagged"}).Draw(t, "flag")}
		case "send_event_invites":
			args = map[string]any{"entry_id": "ev-001"}
		case "respond_meeting":
			args = map[string]any{"entry_id": "ev-003", "response": rapid.SampledFrom([]string{"accept", "decline", "tentative"}).Draw(t, "response")}
		case "create_rule":
			args = map[string]any{
				"name":       "Prop rule",
				"sequence":   rapid.IntRange(1, 100).Draw(t, "seq"),
				"conditions": map[string]any{"subjectContains": []any{rapid.StringMatching(`[a-z]{1,6}`).Draw(t, "cond")}},
				"actions":    map[string]any{"markAsRead": rapid.Bool().Draw(t, "read")},
			}
		case "toggle_rule":
			args = map[string]any{"rule_id": rapid.SampledFrom([]string{"rule-001", "rule-002", "rule-003"}).Draw(t, "rule"), "enabled": rapid.Bool().Draw(t, "enabled")}
		case "delete_rule":
			args = map[string]any{"rule_id": rapid.SampledFrom([]string{"rule-001", "rule-002", "rule-003"}).Draw(t, "rule")}
		}
		// Include confirm=false sometimes; omit it otherwise.
		if rapid.Bool().Draw(t, "explicitFalse") {
			args["confirm"] = false
		}
		before := stateFingerprint(s)
		errObj := expectErrCode(t, c, target, args, "CONFIRM_REQUIRED")
		wantHint := fmt.Sprintf("Call %s with confirm=true. It changes Outlook state.", target)
		if errObj["hint"] != wantHint {
			t.Fatalf("hint=%v want %q", errObj["hint"], wantHint)
		}
		if errObj["retryable"] != false {
			t.Fatalf("confirm error retryable=%v", errObj["retryable"])
		}
		if after := stateFingerprint(s); after != before {
			t.Fatalf("state changed on CONFIRM_REQUIRED for %s", target)
		}
	})
}

func TestPropertySendGuardrails(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		allowSend := rapid.Bool().Draw(t, "allowSend")
		s := newFixedServer(Options{AllowSend: allowSend, Seed: rapid.Int64().Draw(t, "seed")})
		c := newPropClient(s)
		defer c.Close()

		target := rapid.SampledFrom([]string{"send_draft", "send_event_invites", "reply_mail_send"}).Draw(t, "target")
		var args map[string]any
		switch target {
		case "send_draft":
			args = map[string]any{"entry_id": "m-011", "confirm": true}
		case "send_event_invites":
			args = map[string]any{"entry_id": "ev-001", "confirm": true}
		case "reply_mail_send":
			args = map[string]any{"entry_id": "m-001", "body": "Property reply", "send": true, "confirm": true}
		}
		toolName := target
		if target == "reply_mail_send" {
			toolName = "reply_mail"
		}
		before := stateFingerprint(s)
		if !allowSend {
			errObj := expectErrCode(t, c, toolName, args, "ALLOW_SEND_DISABLED")
			if errObj["retryable"] != false {
				t.Fatalf("ALLOW_SEND_DISABLED retryable=%v", errObj["retryable"])
			}
			if msg, _ := errObj["message"].(string); !strings.Contains(msg, "Sending is disabled") {
				t.Fatalf("message=%v", errObj["message"])
			}
			if after := stateFingerprint(s); after != before {
				t.Fatalf("state changed despite ALLOW_SEND_DISABLED for %s", target)
			}
		} else {
			res := callMap(t, c, toolName, args)
			if res["ok"] != true {
				t.Fatalf("%s did not report ok: %v", toolName, res)
			}
			if target == "send_draft" || target == "reply_mail_send" {
				if res["sent"] != true {
					t.Fatalf("%s sent=%v", toolName, res["sent"])
				}
			} else if res["invites_sent"] != true {
				t.Fatalf("send_event_invites=%v", res)
			}
			if after := stateFingerprint(s); after == before {
				t.Fatalf("state unchanged after allowed send for %s", target)
			}
		}

		// Default reply path drafts without confirm and never sends.
		draftReply := callMap(t, c, "reply_mail", map[string]any{"entry_id": "m-001", "body": "Draft from property"})
		if draftReply["ok"] != true || draftReply["sent"] != false {
			t.Fatalf("default reply=%v", draftReply)
		}
		replyID := draftReply["entry_id"].(string)
		s.mu.Lock()
		replyMail := s.mails[replyID]
		inDrafts := replyMail != nil && replyMail.FolderID == folderDraftsID
		s.mu.Unlock()
		if !inDrafts {
			t.Fatalf("default reply not saved to Drafts")
		}
	})
}

func TestPropertyFolderCountConsistency(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newFixedServer(Options{AllowSend: false, Now: func() time.Time { return fixedNow }, Seed: rapid.Int64().Draw(t, "seed")})
		c := newPropClient(s)
		defer c.Close()

		ops := rapid.IntRange(1, 4).Draw(t, "ops")
		for step := 0; step < ops; step++ {
			op := rapid.IntRange(0, 3).Draw(t, "op")
			beforeCounts := folderCounts(t, c)
			beforeTotal := 0
			for _, v := range beforeCounts {
				beforeTotal += v["total"]
			}

			switch op {
			case 0:
				mailID := rapid.SampledFrom(fixtureMailIDs).Draw(t, "mail")
				dest := rapid.SampledFrom(fixtureFolderNames).Draw(t, "dest")
				res := callMap(t, c, "move_mail", map[string]any{"entry_id": mailID, "folder": dest, "confirm": true})
				if res["ok"] != true || res["entry_id"] != mailID {
					t.Fatalf("move=%v", res)
				}
				if !containsEntryID(callMap(t, c, "list_mail", map[string]any{"folder": dest, "limit": 100}), mailID) {
					t.Fatalf("moved mail %s not in %s", mailID, dest)
				}
				afterTotal := sumCounts(countPageFolders(t, c))
				if afterTotal != beforeTotal {
					t.Fatalf("move changed total mail count: %d -> %d", beforeTotal, afterTotal)
				}
			case 1:
				mailID := rapid.SampledFrom(fixtureMailIDs).Draw(t, "mail")
				unread := rapid.Bool().Draw(t, "unread")
				res := callMap(t, c, "mark_read", map[string]any{"entry_id": mailID, "unread": unread, "confirm": true})
				if res["ok"] != true || res["is_read"] != !unread {
					t.Fatalf("mark_read=%v", res)
				}
				read := callMap(t, c, "read_mail", map[string]any{"entry_id": mailID})
				if read["is_read"] != !unread {
					t.Fatalf("read_mail is_read=%v want %v", read["is_read"], !unread)
				}
				if afterTotal := sumCounts(countPageFolders(t, c)); afterTotal != beforeTotal {
					t.Fatalf("mark_read changed total mail count")
				}
			case 2:
				res := callMap(t, c, "create_draft", map[string]any{
					"to":      "prop@example.com",
					"subject": "Property draft " + rapid.StringMatching(`[a-z]{1,6}`).Draw(t, "suffix"),
					"body":    "Body from property test",
				})
				if res["ok"] != true {
					t.Fatalf("create_draft=%v", res)
				}
				afterCounts := folderCounts(t, c)
				if afterCounts["Drafts"]["total"] != beforeCounts["Drafts"]["total"]+1 {
					t.Fatalf("draft count not incremented: %v -> %v", beforeCounts["Drafts"], afterCounts["Drafts"])
				}
				afterTotal := sumCounts(countPageFolders(t, c))
				if afterTotal != beforeTotal+1 {
					t.Fatalf("create_draft total %d -> %d", beforeTotal, afterTotal)
				}
			case 3:
				mailID := rapid.SampledFrom(fixtureMailIDs).Draw(t, "mail")
				status := rapid.SampledFrom([]string{"flagged", "complete", "notFlagged"}).Draw(t, "status")
				res := callMap(t, c, "flag_mail", map[string]any{"entry_id": mailID, "flag_status": status, "confirm": true})
				if res["ok"] != true || res["flag_status"] != status {
					t.Fatalf("flag_mail=%v", res)
				}
				if read := callMap(t, c, "read_mail", map[string]any{"entry_id": mailID}); read["flag_status"] != status {
					t.Fatalf("flag_status=%v want %s", read["flag_status"], status)
				}
				if afterTotal := sumCounts(countPageFolders(t, c)); afterTotal != beforeTotal {
					t.Fatalf("flag_mail changed total mail count")
				}
			}

			// Folder counts must always match what list_mail reports for each folder.
			folders := asMaps(callArr(t, c, "list_folders", map[string]any{"max_depth": 6}))
			inboxTotal, inboxUnread := -1, -1
			for _, f := range folders {
				id := f["id"].(string)
				name := f["name"].(string)
				total := num(f["total_count"])
				unread := num(f["unread_count"])
				list := callMap(t, c, "list_mail", map[string]any{"folder": id, "limit": 100})
				items := asMaps(list["items"])
				if num(list["count"]) != len(items) {
					t.Fatalf("folder %s count=%v len=%d", name, list["count"], len(items))
				}
				if list["truncated"] != false {
					t.Fatalf("folder %s unexpectedly truncated at limit 100", name)
				}
				if total != len(items) {
					t.Fatalf("folder %s total_count=%d list_len=%d", name, total, len(items))
				}
				unreadItems := 0
				for _, it := range items {
					if it["is_read"] == false {
						unreadItems++
					}
				}
				if unread != unreadItems {
					t.Fatalf("folder %s unread_count=%d actual=%d", name, unread, unreadItems)
				}
				if name == "Inbox" {
					inboxTotal, inboxUnread = total, unread
				}
			}
			profile := callMap(t, c, "whoami", map[string]any{})
			if num(profile["inbox_total"]) != inboxTotal || num(profile["inbox_unread"]) != inboxUnread {
				t.Fatalf("whoami counts=%v folder Inbox total=%d unread=%d", profile, inboxTotal, inboxUnread)
			}
		}
	})
}

func TestPropertyContactsSearchSubset(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newFixedServer(Options{AllowSend: false, Seed: rapid.Int64().Draw(t, "seed")})
		c := newPropClient(s)
		defer c.Close()

		query := rapid.SampledFrom([]string{
			"Dana", "dana", "WHITFIELD", "@contoso.com", "contoso", "fabrikam",
			"zzz", "Northwind", "mar", "a", "@", "  Dana  ", "Okafor", "nair",
		}).Draw(t, "query")
		limit := rapid.IntRange(1, 10).Draw(t, "limit")
		trimmed := strings.TrimSpace(query)
		lower := strings.ToLower(trimmed)

		res := callMap(t, c, "search_contacts", map[string]any{"query": query, "limit": limit})
		if res["query"] != trimmed {
			t.Fatalf("query echo=%v want %q", res["query"], trimmed)
		}
		contacts := asMaps(res["contacts"])
		if num(res["count"]) != len(contacts) {
			t.Fatalf("count=%v len=%d", res["count"], len(contacts))
		}
		if len(contacts) > limit {
			t.Fatalf("returned %d contacts > limit %d", len(contacts), limit)
		}
		seen := map[string]bool{}
		for _, contact := range contacts {
			for _, key := range []string{"entry_id", "name", "email", "job_title", "department", "company_name", "mobile_phone"} {
				if _, ok := contact[key]; !ok {
					t.Fatalf("contact missing %s: %v", key, contact)
				}
			}
			id := contact["entry_id"].(string)
			if seen[id] {
				t.Fatalf("duplicate contact %s", id)
			}
			seen[id] = true
			name := strings.ToLower(contact["name"].(string))
			email := strings.ToLower(contact["email"].(string))
			if !strings.Contains(name, lower) && !strings.Contains(email, lower) {
				t.Fatalf("contact %v does not match query %q", contact, trimmed)
			}
		}
		full := callMap(t, c, "search_contacts", map[string]any{"query": query, "limit": 100})
		fullContacts := asMaps(full["contacts"])
		wantCount := len(fullContacts)
		if wantCount > limit {
			wantCount = limit
		}
		if len(contacts) != wantCount {
			t.Fatalf("result count=%d want %d (limit=%d total=%d)", len(contacts), wantCount, limit, len(fullContacts))
		}
		if num(full["count"]) != len(fullContacts) {
			t.Fatalf("full contacts count=%v len=%d", full["count"], len(fullContacts))
		}
		// Case-insensitive: upper-casing the query yields the same ordered IDs.
		upper := callMap(t, c, "search_contacts", map[string]any{"query": strings.ToUpper(trimmed), "limit": 100})
		upperContacts := asMaps(upper["contacts"])
		if len(upperContacts) != len(fullContacts) {
			t.Fatalf("case-insensitive count mismatch: %d vs %d", len(upperContacts), len(fullContacts))
		}
		for i := range fullContacts {
			if upperContacts[i]["entry_id"] != fullContacts[i]["entry_id"] {
				t.Fatalf("case-insensitive order mismatch at %d", i)
			}
		}
	})
}

func TestPropertyRulesLifecycle(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newFixedServer(Options{AllowSend: false, Seed: rapid.Int64().Draw(t, "seed")})
		c := newPropClient(s)
		defer c.Close()

		suffix := rapid.StringMatching(`[A-Za-z0-9]{1,12}`).Draw(t, "suffix")
		sequence := rapid.IntRange(1, 100).Draw(t, "sequence")
		conditionValue := rapid.StringMatching(`[a-z]{1,10}`).Draw(t, "condition")
		markRead := rapid.Bool().Draw(t, "markRead")
		name := "Rule " + suffix

		before := asMaps(callArr(t, c, "list_rules", map[string]any{}))
		args := map[string]any{
			"name":       name,
			"sequence":   sequence,
			"conditions": map[string]any{"subjectContains": []any{conditionValue}},
			"actions":    map[string]any{"markAsRead": markRead},
		}
		expectErrCode(t, c, "create_rule", args, "CONFIRM_REQUIRED")
		if len(asMaps(callArr(t, c, "list_rules", map[string]any{}))) != len(before) {
			t.Fatalf("rule count changed after rejected create")
		}
		args["confirm"] = true
		created := callMap(t, c, "create_rule", args)
		if created["ok"] != true {
			t.Fatalf("create_rule=%v", created)
		}
		ruleID := created["id"].(string)

		afterCreate := asMaps(callArr(t, c, "list_rules", map[string]any{}))
		if len(afterCreate) != len(before)+1 {
			t.Fatalf("rule count=%d want %d", len(afterCreate), len(before)+1)
		}
		var found map[string]any
		for _, r := range afterCreate {
			if r["id"] == ruleID {
				found = r
			}
		}
		if found == nil {
			t.Fatalf("created rule %s missing", ruleID)
		}
		if found["display_name"] != name || num(found["sequence"]) != sequence || found["is_enabled"] != true {
			t.Fatalf("created rule=%v", found)
		}
		if fmt.Sprint(asMap(found["conditions"])["subjectContains"]) != fmt.Sprint([]any{conditionValue}) {
			t.Fatalf("conditions=%v", found["conditions"])
		}
		if asMap(found["actions"])["markAsRead"] != markRead {
			t.Fatalf("actions=%v", found["actions"])
		}

		toggled := callMap(t, c, "toggle_rule", map[string]any{"rule_id": ruleID, "enabled": false, "confirm": true})
		if toggled["ok"] != true || toggled["enabled"] != false {
			t.Fatalf("toggle off=%v", toggled)
		}
		findRule := func() map[string]any {
			for _, r := range asMaps(callArr(t, c, "list_rules", map[string]any{})) {
				if r["id"] == ruleID {
					return r
				}
			}
			return nil
		}
		if r := findRule(); r == nil || r["is_enabled"] != false {
			t.Fatalf("rule not disabled: %v", r)
		}
		enabled := callMap(t, c, "toggle_rule", map[string]any{"rule_id": ruleID, "enabled": true, "confirm": true})
		if enabled["enabled"] != true {
			t.Fatalf("toggle on=%v", enabled)
		}
		if r := findRule(); r == nil || r["is_enabled"] != true {
			t.Fatalf("rule not re-enabled: %v", r)
		}

		expectErrCode(t, c, "delete_rule", map[string]any{"rule_id": ruleID}, "CONFIRM_REQUIRED")
		deleted := callMap(t, c, "delete_rule", map[string]any{"rule_id": ruleID, "confirm": true})
		if deleted["ok"] != true || deleted["deleted"] != true {
			t.Fatalf("delete_rule=%v", deleted)
		}
		final := asMaps(callArr(t, c, "list_rules", map[string]any{}))
		if len(final) != len(before) {
			t.Fatalf("final rule count=%d want %d", len(final), len(before))
		}
		for _, r := range final {
			if r["id"] == ruleID {
				t.Fatalf("deleted rule still listed")
			}
		}
		expectErrCode(t, c, "delete_rule", map[string]any{"rule_id": ruleID, "confirm": true}, "NOT_FOUND")
	})
}

func TestPropertyEventsLifecycle(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newFixedServer(Options{AllowSend: true, Seed: rapid.Int64().Draw(t, "seed")})
		c := newPropClient(s)
		defer c.Close()

		token := rapid.StringMatching(`[A-Za-z0-9]{1,12}`).Draw(t, "token")
		offsetMin := rapid.IntRange(0, 5*24*60).Draw(t, "offsetMin")
		durMin := rapid.IntRange(15, 180).Draw(t, "durMin")
		location := rapid.SampledFrom([]string{"", "Room 101", "Teams", "Cafe"}).Draw(t, "location")
		body := rapid.SampledFrom([]string{"", "Agenda and notes", "Follow up on milestones"}).Draw(t, "body")
		start := fixedNow.Add(time.Duration(offsetMin) * time.Minute)
		end := start.Add(time.Duration(durMin) * time.Minute)

		createArgs := map[string]any{
			"subject":   "Event " + token,
			"start":     formatTime(start),
			"end":       formatTime(end),
			"attendees": "dana.whitfield@contoso.com,avery.chen@contoso.com",
		}
		if location != "" {
			createArgs["location"] = location
		}
		if body != "" {
			createArgs["body"] = body
		}
		created := callMap(t, c, "create_event_draft", createArgs)
		if created["ok"] != true {
			t.Fatalf("create_event_draft=%v", created)
		}
		eventID := created["entry_id"].(string)

		read := callMap(t, c, "read_event", map[string]any{"entry_id": eventID})
		if read["subject"] != "Event "+token || read["start"] != formatTime(start) || read["end"] != formatTime(end) ||
			read["location"] != location || read["body"] != body || read["organizer"] != userEmail ||
			read["response_status"] != "organizer" || read["is_all_day"] != false {
			t.Fatalf("read created event=%v", read)
		}
		attendees := asMaps(read["attendees"])
		if len(attendees) != 2 || attendees[0]["address"] != "dana.whitfield@contoso.com" || attendees[1]["address"] != userEmail {
			t.Fatalf("attendees=%v", attendees)
		}
		for _, a := range attendees {
			if a["response_status"] != "none" || a["type"] != "required" {
				t.Fatalf("unexpected attendee=%v", a)
			}
		}
		listed := callMap(t, c, "list_events", map[string]any{"days_ahead": 10, "days_back": 0, "limit": 200})
		events := asMaps(listed["events"])
		if num(listed["count"]) != len(events) {
			t.Fatalf("list_events count=%v len=%d", listed["count"], len(events))
		}
		foundListed := false
		for _, ev := range events {
			if ev["entry_id"] == eventID {
				foundListed = true
			}
		}
		if !foundListed {
			t.Fatalf("created event %s missing from list_events", eventID)
		}

		response := rapid.SampledFrom([]string{"accept", "decline", "tentative"}).Draw(t, "response")
		responded := callMap(t, c, "respond_meeting", map[string]any{
			"entry_id":      eventID,
			"response":      response,
			"send_response": rapid.Bool().Draw(t, "sendResponse"),
			"comment":       rapid.SampledFrom([]string{"", "Sounds good"}).Draw(t, "comment"),
			"confirm":       true,
		})
		if responded["ok"] != true || responded["response"] != response {
			t.Fatalf("respond_meeting=%v", responded)
		}
		mapped := map[string]string{"accept": "accepted", "decline": "declined", "tentative": "tentative"}[response]
		afterResponse := callMap(t, c, "read_event", map[string]any{"entry_id": eventID})
		if afterResponse["response_status"] != mapped {
			t.Fatalf("response_status=%v want %s", afterResponse["response_status"], mapped)
		}
		for _, a := range asMaps(afterResponse["attendees"]) {
			if a["address"] == userEmail && a["response_status"] != mapped {
				t.Fatalf("user attendee response_status=%v want %s", a["response_status"], mapped)
			}
		}

		expectErrCode(t, c, "send_event_invites", map[string]any{"entry_id": eventID}, "CONFIRM_REQUIRED")
		invites := callMap(t, c, "send_event_invites", map[string]any{"entry_id": eventID, "confirm": true})
		if invites["ok"] != true || invites["invites_sent"] != true {
			t.Fatalf("send_event_invites=%v", invites)
		}
		s.mu.Lock()
		stored := s.events[eventID]
		storedOK := stored != nil && !stored.IsDraft && stored.InvitesSent
		s.mu.Unlock()
		if !storedOK {
			t.Fatalf("stored event flags not updated")
		}
		expectErrCode(t, c, "send_event_invites", map[string]any{"entry_id": "missing-event", "confirm": true}, "NOT_FOUND")
	})
}

func TestPropertyFreeSlots(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := newFixedServer(Options{AllowSend: false, Seed: rapid.Int64().Draw(t, "seed")})
		c := newPropClient(s)
		defer c.Close()

		duration := rapid.IntRange(5, 240).Draw(t, "duration")
		daysAhead := rapid.IntRange(1, 14).Draw(t, "daysAhead")
		limit := rapid.IntRange(1, 10).Draw(t, "limit")
		multi := rapid.Bool().Draw(t, "multi")
		attendees := rapid.SampledFrom([]string{
			"dana.whitfield@contoso.com",
			"dana.whitfield@contoso.com, marcus.lee@contoso.com",
			"priya.nair@northwind.com",
		}).Draw(t, "attendees")

		var res map[string]any
		if multi {
			res = callMap(t, c, "find_freeslots_multi", map[string]any{
				"attendees": attendees, "duration_minutes": duration, "days_ahead": daysAhead, "limit": limit,
			})
			if !strings.Contains(strings.Join(asStrings(res["attendees"]), ","), "dana.whitfield@contoso.com") && !strings.Contains(attendees, "priya") {
				t.Fatalf("attendees echo=%v want %s", res["attendees"], attendees)
			}
		} else {
			res = callMap(t, c, "find_freeslots", map[string]any{
				"duration_minutes": duration, "days_ahead": daysAhead, "limit": limit,
			})
		}
		if num(res["duration_minutes"]) != duration || num(res["days_ahead"]) != daysAhead {
			t.Fatalf("free slot metadata=%v", res)
		}
		slots := asMaps(res["slots"])
		if len(slots) > limit {
			t.Fatalf("slots returned=%d > limit=%d", len(slots), limit)
		}
		events := asMaps(callMap(t, c, "list_events", map[string]any{
			"days_ahead": daysAhead, "days_back": 0, "limit": 200,
		})["events"])
		windowEnd := fixedNow.Add(time.Duration(daysAhead) * 24 * time.Hour)
		assertSlotsValid(t, slots, duration, fixedNow, windowEnd, events, true)

		// Deterministic: repeating the same query yields byte-identical slots.
		var res2 map[string]any
		if multi {
			res2 = callMap(t, c, "find_freeslots_multi", map[string]any{
				"attendees": attendees, "duration_minutes": duration, "days_ahead": daysAhead, "limit": limit,
			})
		} else {
			res2 = callMap(t, c, "find_freeslots", map[string]any{
				"duration_minutes": duration, "days_ahead": daysAhead, "limit": limit,
			})
		}
		b1, _ := json.Marshal(res["slots"])
		b2, _ := json.Marshal(res2["slots"])
		if string(b1) != string(b2) {
			t.Fatalf("free slots not deterministic: %s vs %s", b1, b2)
		}
	})
}
