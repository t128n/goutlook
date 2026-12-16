package outlook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"goutlook/internal/mcp"
)

type recordedCall struct {
	name string
	args map[string]any
}

type fakeCaller struct {
	calls   []recordedCall
	handler func(ctx context.Context, name string, args map[string]any) (mcp.ToolResult, error)
}

func (f *fakeCaller) CallTool(ctx context.Context, name string, args map[string]any) (mcp.ToolResult, error) {
	copied := make(map[string]any, len(args))
	for k, v := range args {
		copied[k] = v
	}
	f.calls = append(f.calls, recordedCall{name: name, args: copied})
	if f.handler != nil {
		return f.handler(ctx, name, args)
	}
	return mcp.ToolResult{}, nil
}

func okResult(t *testing.T, v any) mcp.ToolResult {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	return mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: string(b)}}}
}

func staticHandler(t *testing.T, v any) func(context.Context, string, map[string]any) (mcp.ToolResult, error) {
	t.Helper()
	res := okResult(t, v)
	return func(context.Context, string, map[string]any) (mcp.ToolResult, error) {
		return res, nil
	}
}

func resultHandler(res mcp.ToolResult) func(context.Context, string, map[string]any) (mcp.ToolResult, error) {
	return func(context.Context, string, map[string]any) (mcp.ToolResult, error) {
		return res, nil
	}
}

func assertSingleCall(t *testing.T, fake *fakeCaller, wantName string, wantArgs map[string]any) {
	t.Helper()
	if len(fake.calls) != 1 {
		t.Fatalf("calls = %d, want 1: %+v", len(fake.calls), fake.calls)
	}
	got := fake.calls[0]
	if got.name != wantName {
		t.Fatalf("tool name = %q, want %q", got.name, wantName)
	}
	if !reflect.DeepEqual(got.args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", got.args, wantArgs)
	}
}

func TestMCPServiceToolMapping(t *testing.T) {
	ctx := context.Background()

	t.Run("Status", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"has_session":     true,
			"outlook_token":   true,
			"outlook_expiry":  "2026-12-16T12:00:00Z",
			"graph_token":     false,
			"graph_expiry":    nil,
			"substrate_token": true,
			"status":          "AUTHENTICATED",
		})}
		got, err := NewMCPService(fake).Status(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "outlook_status", map[string]any{})
		want := AuthStatus{
			HasSession:     true,
			OutlookToken:   true,
			OutlookExpiry:  "2026-12-16T12:00:00Z",
			GraphToken:     false,
			GraphExpiry:    "",
			SubstrateToken: true,
			Status:         "AUTHENTICATED",
		}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("Health", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"version":         "0.3.1",
			"platform":        "darwin arm64",
			"session_present": true,
			"token_valid":     true,
			"token_expiry":    "2026-12-16T12:00:00Z",
			"guardrails": map[string]any{
				"allow_send_direct": false,
				"policy":            "read-only",
			},
			"status": "OK",
		})}
		got, err := NewMCPService(fake).Health(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "health_check", map[string]any{})
		want := Health{
			Version:        "0.3.1",
			Platform:       "darwin arm64",
			SessionPresent: true,
			TokenValid:     true,
			TokenExpiry:    "2026-12-16T12:00:00Z",
			Guardrails:     Guardrails{AllowSendDirect: false, Policy: "read-only"},
			Status:         "OK",
		}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("Guardrails", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"allow_send_direct": true,
			"policy":            "allow-send",
		})}
		got, err := NewMCPService(fake).Guardrails(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "guardrails_status", map[string]any{})
		if got != (Guardrails{AllowSendDirect: true, Policy: "allow-send"}) {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("WhoAmI", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"display_name": "Ada Lovelace",
			"email":        "ada@example.com",
			"inbox_unread": 4,
			"inbox_total":  42,
		})}
		got, err := NewMCPService(fake).WhoAmI(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "whoami", map[string]any{})
		want := Profile{DisplayName: "Ada Lovelace", Email: "ada@example.com", InboxUnread: 4, InboxTotal: 42}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("Login", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"status":  "SUCCESS",
			"message": "Outlook login completed.",
		})}
		got, err := NewMCPService(fake).Login(ctx, true)
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "outlook_login", map[string]any{"force": true})
		if got != (LoginResult{Status: "SUCCESS", Message: "Outlook login completed."}) {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("ListFolders", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, []map[string]any{
			{"id": "f1", "name": "Inbox", "unread_count": 3, "total_count": 20, "parent_id": ""},
			{"id": "f2", "name": "Sent Items", "unread_count": 0, "total_count": 5, "parent_id": "root"},
		})}
		got, err := NewMCPService(fake).ListFolders(ctx, 2)
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "list_folders", map[string]any{"max_depth": 2})
		if len(got) != 2 {
			t.Fatalf("len = %d", len(got))
		}
		if got[0] != (Folder{ID: "f1", Name: "Inbox", UnreadCount: 3, TotalCount: 20}) {
			t.Fatalf("folder[0] = %+v", got[0])
		}
		if got[1].ParentID != "root" || got[1].Name != "Sent Items" {
			t.Fatalf("folder[1] = %+v", got[1])
		}
	})

	t.Run("ListMail", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"folder":      "archive",
			"count":       1,
			"truncated":   true,
			"coverage":    map[string]any{"oldest_received": "2026-12-01T00:00:00Z", "newest_received": "2026-12-16T00:00:00Z"},
			"next_cursor": "20",
			"items": []map[string]any{{
				"entry_id":        "m1",
				"subject":         "Hello",
				"sender_name":     "Ada",
				"sender_address":  "ada@example.com",
				"to":              []string{"bob@example.com"},
				"cc":              []string{},
				"received_time":   "2026-12-16T09:00:00Z",
				"has_attachments": false,
				"is_read":         true,
				"importance":      "normal",
				"conversation_id": "conv1",
			}},
		})}
		got, err := NewMCPService(fake).ListMail(ctx, ListMailOptions{
			Folder:     "archive",
			Limit:      10,
			UnreadOnly: true,
			SinceISO:   "2026-12-01T00:00:00Z",
			Sort:       "oldest",
			Cursor:     "20",
			Mailbox:    "shared@example.com",
		})
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "list_mail", map[string]any{
			"folder":      "archive",
			"limit":       10,
			"unread_only": true,
			"since_iso":   "2026-12-01T00:00:00Z",
			"sort":        "oldest",
			"cursor":      "20",
			"mailbox":     "shared@example.com",
		})
		if got.Folder != "archive" || got.Count != 1 || !got.Truncated || got.NextCursor != "20" {
			t.Fatalf("mail list = %+v", got)
		}
		if len(got.Items) != 1 || got.Items[0].EntryID != "m1" || got.Items[0].SenderAddress != "ada@example.com" {
			t.Fatalf("items = %+v", got.Items)
		}
		if got.Coverage == nil {
			t.Fatalf("coverage not decoded")
		}
	})

	t.Run("ReadMail", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"entry_id":        "m1",
			"subject":         "Hello",
			"sender_name":     "Ada",
			"sender_address":  "ada@example.com",
			"to":              []string{"bob@example.com"},
			"cc":              []string{"c@example.com"},
			"received_time":   "2026-12-16T09:00:00Z",
			"has_attachments": true,
			"is_read":         false,
			"importance":      "high",
			"conversation_id": "conv1",
			"body":            "plain body",
			"body_html":       "<p>plain body</p>",
			"bcc":             []string{"d@example.com"},
			"attachments": []map[string]any{{
				"id":           "att1",
				"name":         "report.pdf",
				"size":         1234,
				"content_type": "application/pdf",
				"is_inline":    false,
				"data_base64":  "AAAA",
			}},
		})}
		got, err := NewMCPService(fake).ReadMail(ctx, ReadMailOptions{
			EntryID:      " m1 ",
			IncludeHTML:  true,
			MaxBodyBytes: 1000,
			Attachments:  "base64",
		})
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "read_mail", map[string]any{
			"entry_id":       "m1",
			"include_html":   true,
			"max_body_bytes": 1000,
			"attachments":    "base64",
		})
		if got.EntryID != "m1" || got.Subject != "Hello" || got.Body != "plain body" || got.BodyHTML != "<p>plain body</p>" {
			t.Fatalf("mail = %+v", got)
		}
		if !reflect.DeepEqual(got.Bcc, []string{"d@example.com"}) {
			t.Fatalf("bcc = %v", got.Bcc)
		}
		if len(got.Attachments) != 1 {
			t.Fatalf("attachments = %+v", got.Attachments)
		}
		att := got.Attachments[0]
		if att.ID != "att1" || att.Name != "report.pdf" || att.Size != 1234 || att.ContentType != "application/pdf" || att.DataBase64 != "AAAA" {
			t.Fatalf("attachment = %+v", att)
		}
	})

	t.Run("SearchMail", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"query":       "invoice",
			"count":       1,
			"truncated":   false,
			"next_cursor": "5",
			"items": []map[string]any{{
				"entry_id":       "m9",
				"subject":        "Invoice",
				"sender_address": "billing@example.com",
			}},
		})}
		got, err := NewMCPService(fake).SearchMail(ctx, SearchMailOptions{
			Query:  " invoice ",
			Folder: "inbox",
			Limit:  5,
			Cursor: "5",
		})
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "search_mail", map[string]any{
			"query":  "invoice",
			"folder": "inbox",
			"limit":  5,
			"cursor": "5",
		})
		if got.Query != "invoice" || got.Count != 1 || got.Truncated || got.NextCursor != "5" {
			t.Fatalf("search result = %+v", got)
		}
		if len(got.Items) != 1 || got.Items[0].EntryID != "m9" {
			t.Fatalf("items = %+v", got.Items)
		}
	})

	t.Run("DownloadAttachment", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"path": "/tmp/dl/report.pdf",
			"name": "report.pdf",
			"size": 2048,
		})}
		got, err := NewMCPService(fake).DownloadAttachment(ctx, "m1", 2, "/tmp/dl")
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "download_attachment", map[string]any{
			"entry_id": "m1",
			"index":    2,
			"dest_dir": "/tmp/dl",
		})
		if got != (AttachmentDownload{Path: "/tmp/dl/report.pdf", Name: "report.pdf", Size: 2048}) {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("CreateDraft", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"ok":            true,
			"entry_id":      "draft1",
			"to":            []string{"a@x.com", "b@y.com"},
			"cc":            []string{"c@z.com"},
			"bcc":           []string{"d@z.com"},
			"subject":       "Hello",
			"drafts_folder": "Drafts",
		})}
		got, err := NewMCPService(fake).CreateDraft(ctx, CreateDraftOptions{
			To:          "a@x.com; b@y.com",
			Subject:     " Hello ",
			Body:        " Body ",
			Cc:          "c@z.com",
			Bcc:         "d@z.com",
			HTML:        true,
			Attachments: []string{"/tmp/a.txt"},
			FromMailbox: "shared@x.com",
		})
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "create_draft", map[string]any{
			"to":           "a@x.com, b@y.com",
			"subject":      "Hello",
			"body":         "Body",
			"cc":           "c@z.com",
			"bcc":          "d@z.com",
			"html":         true,
			"attachments":  []string{"/tmp/a.txt"},
			"from_mailbox": "shared@x.com",
		})
		want := DraftResult{OK: true, EntryID: "draft1", Subject: "Hello", Folder: "Drafts"}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("SendDraft", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"ok": true, "entry_id": "draft1", "sent": true,
		})}
		if err := NewMCPService(fake).SendDraft(ctx, "draft1", true); err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "send_draft", map[string]any{
			"entry_id": "draft1",
			"confirm":  true,
		})
	})

	t.Run("ReplyMail", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"ok": true, "entry_id": "reply1", "sent": true,
		})}
		got, err := NewMCPService(fake).ReplyMail(ctx, ReplyMailOptions{
			EntryID:  "m1",
			Body:     " Thanks ",
			ReplyAll: true,
			HTML:     true,
			Send:     true,
			Confirm:  true,
		})
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "reply_mail", map[string]any{
			"entry_id":  "m1",
			"body":      "Thanks",
			"reply_all": true,
			"html":      true,
			"send":      true,
			"confirm":   true,
		})
		if got != (ReplyResult{OK: true, EntryID: "reply1", Sent: true}) {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("MoveMail", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"ok": true, "entry_id": "m1", "destination_folder": "Archive",
		})}
		if err := NewMCPService(fake).MoveMail(ctx, "m1", "Archive", true); err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "move_mail", map[string]any{
			"entry_id": "m1",
			"folder":   "Archive",
			"confirm":  true,
		})
	})

	t.Run("MarkRead", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"ok": true, "entry_id": "m1", "is_read": false,
		})}
		if err := NewMCPService(fake).MarkRead(ctx, "m1", true, true); err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "mark_read", map[string]any{
			"entry_id": "m1",
			"unread":   true,
			"confirm":  true,
		})
	})

	t.Run("FlagMail", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"ok": true, "entry_id": "m1", "flag_status": "flagged",
		})}
		if err := NewMCPService(fake).FlagMail(ctx, "m1", "", true); err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "flag_mail", map[string]any{
			"entry_id":    "m1",
			"flag_status": "flagged",
			"confirm":     true,
		})
	})

	t.Run("ListEvents", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"count": 1,
			"events": []map[string]any{{
				"entry_id":        "ev1",
				"subject":         "Standup",
				"start":           "2026-12-16T10:00:00Z",
				"end":             "2026-12-16T10:30:00Z",
				"location":        "Room A",
				"organizer":       "ada@example.com",
				"is_all_day":      false,
				"response_status": "accepted",
			}},
		})}
		got, err := NewMCPService(fake).ListEvents(ctx, ListEventsOptions{
			DaysAhead: 0,
			DaysBack:  2,
			Limit:     0,
			Calendar:  "Work",
		})
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "list_events", map[string]any{
			"days_ahead": 7,
			"days_back":  2,
			"limit":      50,
			"calendar":   "Work",
		})
		if len(got) != 1 {
			t.Fatalf("events = %+v", got)
		}
		want := Event{
			EntryID:        "ev1",
			Subject:        "Standup",
			Start:          "2026-12-16T10:00:00Z",
			End:            "2026-12-16T10:30:00Z",
			Location:       "Room A",
			Organizer:      "ada@example.com",
			IsAllDay:       false,
			ResponseStatus: "accepted",
		}
		if got[0] != want {
			t.Fatalf("event = %+v, want %+v", got[0], want)
		}
	})

	t.Run("ReadEvent", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"entry_id":        "ev1",
			"subject":         "Standup",
			"start":           "2026-12-16T10:00:00Z",
			"end":             "2026-12-16T10:30:00Z",
			"location":        "Room A",
			"organizer":       "ada@example.com",
			"is_all_day":      false,
			"response_status": "accepted",
			"body":            "Agenda",
			"attendees": []map[string]any{{
				"name":            "Bob",
				"address":         "bob@example.com",
				"response_status": "tentative",
				"type":            "required",
			}},
		})}
		got, err := NewMCPService(fake).ReadEvent(ctx, "ev1")
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "read_event", map[string]any{"entry_id": "ev1"})
		if got.EntryID != "ev1" || got.Body != "Agenda" || len(got.Attendees) != 1 {
			t.Fatalf("event detail = %+v", got)
		}
		if got.Attendees[0] != (Attendee{Name: "Bob", Address: "bob@example.com", ResponseStatus: "tentative", Type: "required"}) {
			t.Fatalf("attendee = %+v", got.Attendees[0])
		}
	})

	t.Run("FindFreeSlots", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"duration_minutes": 30,
			"days_ahead":       7,
			"slots":            []map[string]any{{"start": "2026-12-16T10:00:00Z", "end": "2026-12-16T10:30:00Z"}},
		})}
		got, err := NewMCPService(fake).FindFreeSlots(ctx, FreeSlotsOptions{})
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "find_freeslots", map[string]any{
			"duration_minutes": 30,
			"days_ahead":       7,
			"limit":            10,
		})
		want := []FreeSlot{{Start: "2026-12-16T10:00:00Z", End: "2026-12-16T10:30:00Z"}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("FindFreeSlotsMulti", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"attendees":        []string{"a@x.com", "b@y.com"},
			"duration_minutes": 45,
			"days_ahead":       3,
			"slots":            []map[string]any{{"start": "2026-12-16T10:00:00Z", "end": "2026-12-16T10:45:00Z"}},
		})}
		got, err := NewMCPService(fake).FindFreeSlotsMulti(ctx, FreeSlotsMultiOptions{
			Attendees:       []string{"a@x.com", "b@y.com"},
			DurationMinutes: 45,
			DaysAhead:       3,
			Limit:           5,
		})
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "find_freeslots_multi", map[string]any{
			"attendees":        "a@x.com,b@y.com",
			"duration_minutes": 45,
			"days_ahead":       3,
			"limit":            5,
		})
		want := []FreeSlot{{Start: "2026-12-16T10:00:00Z", End: "2026-12-16T10:45:00Z"}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("CreateEventDraft", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"ok": true, "entry_id": "ev2",
		})}
		got, err := NewMCPService(fake).CreateEventDraft(ctx, CreateEventDraftOptions{
			Subject:   " Sync ",
			Start:     "2026-12-16T10:00:00Z",
			End:       "2026-12-16T11:00:00Z",
			Location:  "Room A",
			Body:      " Agenda ",
			Attendees: []string{"a@x.com", "b@y.com"},
		})
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "create_event_draft", map[string]any{
			"subject":   "Sync",
			"start":     "2026-12-16T10:00:00Z",
			"end":       "2026-12-16T11:00:00Z",
			"location":  "Room A",
			"body":      "Agenda",
			"attendees": "a@x.com,b@y.com",
		})
		if got != "ev2" {
			t.Fatalf("entry id = %q", got)
		}
	})

	t.Run("SendEventInvites", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"ok": true, "entry_id": "ev2", "invites_sent": true,
		})}
		if err := NewMCPService(fake).SendEventInvites(ctx, "ev2", true); err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "send_event_invites", map[string]any{
			"entry_id": "ev2",
			"confirm":  true,
		})
	})

	t.Run("RespondMeeting", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"ok": true, "entry_id": "ev1", "response": "accept",
		})}
		err := NewMCPService(fake).RespondMeeting(ctx, RespondMeetingOptions{
			EntryID:      "ev1",
			Response:     " accept ",
			SendResponse: false,
			Comment:      " On my way ",
			Confirm:      true,
		})
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "respond_meeting", map[string]any{
			"entry_id":      "ev1",
			"response":      "accept",
			"send_response": false,
			"comment":       "On my way",
			"confirm":       true,
		})
	})

	t.Run("SearchContacts", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"query": "Ada",
			"count": 1,
			"contacts": []map[string]any{{
				"entry_id":     "c1",
				"name":         "Ada Lovelace",
				"email":        "ada@example.com",
				"job_title":    "Engineer",
				"department":   "R&D",
				"company_name": "Analytical Engines",
				"mobile_phone": "+123",
			}},
		})}
		got, err := NewMCPService(fake).SearchContacts(ctx, " Ada ", 0)
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "search_contacts", map[string]any{
			"query": "Ada",
			"limit": 20,
		})
		want := []Contact{{
			EntryID: "c1", Name: "Ada Lovelace", Email: "ada@example.com",
			JobTitle: "Engineer", Department: "R&D", CompanyName: "Analytical Engines", MobilePhone: "+123",
		}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("GetContactDetails", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"entry_id": "c1", "name": "Ada Lovelace", "email": "ada@example.com",
		})}
		got, err := NewMCPService(fake).GetContactDetails(ctx, "c1")
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "get_contact_details", map[string]any{"entry_id": "c1"})
		if got != (Contact{EntryID: "c1", Name: "Ada Lovelace", Email: "ada@example.com"}) {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("ListRules", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, []map[string]any{{
			"id":           "r1",
			"display_name": "Move newsletters",
			"sequence":     2,
			"is_enabled":   true,
			"conditions":   map[string]any{"senderContains": []string{"news"}},
			"actions":      map[string]any{"moveToFolder": "News"},
		}})}
		got, err := NewMCPService(fake).ListRules(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "list_rules", map[string]any{})
		if len(got) != 1 {
			t.Fatalf("rules = %+v", got)
		}
		if got[0].ID != "r1" || got[0].DisplayName != "Move newsletters" || got[0].Sequence != 2 || !got[0].IsEnabled {
			t.Fatalf("rule = %+v", got[0])
		}
		if got[0].Conditions["senderContains"] == nil || got[0].Actions["moveToFolder"] != "News" {
			t.Fatalf("rule maps = %+v / %+v", got[0].Conditions, got[0].Actions)
		}
	})

	t.Run("CreateRule", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"ok": true, "id": "r2",
		})}
		got, err := NewMCPService(fake).CreateRule(ctx, CreateRuleOptions{
			Name:     " Move ",
			Sequence: 0,
			Confirm:  true,
		})
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "create_rule", map[string]any{
			"name":       "Move",
			"sequence":   1,
			"conditions": map[string]any{},
			"actions":    map[string]any{},
			"confirm":    true,
		})
		if got != "r2" {
			t.Fatalf("rule id = %q", got)
		}
	})

	t.Run("ToggleRule", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"ok": true, "rule_id": "r1", "enabled": false,
		})}
		if err := NewMCPService(fake).ToggleRule(ctx, "r1", false, true); err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "toggle_rule", map[string]any{
			"rule_id": "r1",
			"enabled": false,
			"confirm": true,
		})
	})

	t.Run("DeleteRule", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"ok": true, "rule_id": "r1", "deleted": true,
		})}
		if err := NewMCPService(fake).DeleteRule(ctx, "r1", true); err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "delete_rule", map[string]any{
			"rule_id": "r1",
			"confirm": true,
		})
	})
}

func TestMCPServiceDefaultArgs(t *testing.T) {
	ctx := context.Background()
	t.Run("ListFolders omits zero depth", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, []map[string]any{})}
		got, err := NewMCPService(fake).ListFolders(ctx, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got == nil || len(got) != 0 {
			t.Fatalf("folders = %#v", got)
		}
		assertSingleCall(t, fake, "list_folders", map[string]any{})
	})

	t.Run("ListMail defaults", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"folder": "inbox", "count": 0, "truncated": false, "items": []any{},
		})}
		got, err := NewMCPService(fake).ListMail(ctx, ListMailOptions{})
		if err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "list_mail", map[string]any{
			"folder": "inbox",
			"limit":  20,
		})
		if got.Items == nil {
			t.Fatalf("items should be non-nil empty slice")
		}
	})

	t.Run("SearchMail defaults", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"query": "x", "count": 0, "truncated": false, "items": []any{},
		})}
		if _, err := NewMCPService(fake).SearchMail(ctx, SearchMailOptions{Query: "x"}); err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "search_mail", map[string]any{
			"query": "x",
			"limit": 20,
		})
	})

	t.Run("ReadMail omits optional args", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"entry_id": "m1", "body": "hi", "attachments": []any{},
		})}
		if _, err := NewMCPService(fake).ReadMail(ctx, ReadMailOptions{EntryID: "m1"}); err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "read_mail", map[string]any{"entry_id": "m1"})
	})

	t.Run("ListEvents defaults", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{"count": 0, "events": []any{}})}
		got, err := NewMCPService(fake).ListEvents(ctx, ListEventsOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if got == nil || len(got) != 0 {
			t.Fatalf("events = %#v", got)
		}
		assertSingleCall(t, fake, "list_events", map[string]any{
			"days_ahead": 7,
			"days_back":  0,
			"limit":      50,
		})
	})

	t.Run("CreateDraft minimal", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{
			"ok": true, "entry_id": "d1", "subject": "Hi", "drafts_folder": "Drafts",
		})}
		if _, err := NewMCPService(fake).CreateDraft(ctx, CreateDraftOptions{
			To: "a@x.com", Subject: "Hi", Body: "Body",
		}); err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "create_draft", map[string]any{
			"to":      "a@x.com",
			"subject": "Hi",
			"body":    "Body",
		})
	})

	t.Run("FindFreeSlotsMulti normalizes attendee separators", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{"slots": []any{}})}
		if _, err := NewMCPService(fake).FindFreeSlotsMulti(ctx, FreeSlotsMultiOptions{
			Attendees: []string{"a@x.com; b@y.com", " c@z.com "},
		}); err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "find_freeslots_multi", map[string]any{
			"attendees":        "a@x.com,b@y.com,c@z.com",
			"duration_minutes": 30,
			"days_ahead":       7,
			"limit":            10,
		})
	})

	t.Run("CreateEventDraft minimal", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{"ok": true, "entry_id": "ev1"})}
		if _, err := NewMCPService(fake).CreateEventDraft(ctx, CreateEventDraftOptions{
			Subject: "Sync",
			Start:   "2026-12-16T10:00:00Z",
			End:     "2026-12-16T11:00:00Z",
		}); err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "create_event_draft", map[string]any{
			"subject": "Sync",
			"start":   "2026-12-16T10:00:00Z",
			"end":     "2026-12-16T11:00:00Z",
		})
	})

	t.Run("RespondMeeting tentative with send response true", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{"ok": true})}
		if err := NewMCPService(fake).RespondMeeting(ctx, RespondMeetingOptions{
			EntryID: "ev1", Response: "tentative", SendResponse: true, Confirm: true,
		}); err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "respond_meeting", map[string]any{
			"entry_id":      "ev1",
			"response":      "tentative",
			"send_response": true,
			"confirm":       true,
		})
	})

	t.Run("CreateRule passes maps", func(t *testing.T) {
		fake := &fakeCaller{handler: staticHandler(t, map[string]any{"ok": true, "id": "r9"})}
		if _, err := NewMCPService(fake).CreateRule(ctx, CreateRuleOptions{
			Name:       "Forward",
			Sequence:   3,
			Conditions: map[string]any{"subjectContains": []string{"urgent"}},
			Actions:    map[string]any{"forwardTo": []string{"a@x.com"}},
			Confirm:    true,
		}); err != nil {
			t.Fatal(err)
		}
		assertSingleCall(t, fake, "create_rule", map[string]any{
			"name":       "Forward",
			"sequence":   3,
			"conditions": map[string]any{"subjectContains": []string{"urgent"}},
			"actions":    map[string]any{"forwardTo": []string{"a@x.com"}},
			"confirm":    true,
		})
	})
}

func TestMCPServiceErrorResults(t *testing.T) {
	ctx := context.Background()

	t.Run("CONFIRM_REQUIRED", func(t *testing.T) {
		fake := &fakeCaller{handler: resultHandler(errorToolResult(`{"error":"CONFIRM_REQUIRED","message":"confirm required","hint":"Call send_draft with confirm=true.","suggestions":["retry with confirm"],"retryable":false}`))}
		err := NewMCPService(fake).SendDraft(ctx, "draft1", false)
		if err == nil {
			t.Fatal("expected error")
		}
		e, ok := err.(*Error)
		if !ok {
			t.Fatalf("got %T", err)
		}
		if e.Code != CodeConfirmRequired || e.Message != "confirm required" || e.Hint != "Call send_draft with confirm=true." || len(e.Suggestions) != 1 || e.Suggestions[0] != "retry with confirm" || e.Retryable {
			t.Fatalf("decoded = %+v", e)
		}
		if !IsCode(err, CodeConfirmRequired) {
			t.Fatalf("IsCode false")
		}
		if ErrorCode(err) != CodeConfirmRequired {
			t.Fatalf("ErrorCode = %q", ErrorCode(err))
		}
	})

	t.Run("ALLOW_SEND_DISABLED", func(t *testing.T) {
		fake := &fakeCaller{handler: resultHandler(errorToolResult(`{"error":"ALLOW_SEND_DISABLED","message":"sending disabled","retryable":true}`))}
		err := NewMCPService(fake).SendDraft(ctx, "draft1", true)
		if !IsCode(err, CodeAllowSendOff) {
			t.Fatalf("err = %v", err)
		}
		e := err.(*Error)
		if !e.Retryable || e.Message != "sending disabled" {
			t.Fatalf("decoded = %+v", e)
		}
	})

	t.Run("AUTH_EXPIRED", func(t *testing.T) {
		fake := &fakeCaller{handler: resultHandler(errorToolResult(`{"error":"AUTH_EXPIRED","message":"token expired","retryable":true}`))}
		_, err := NewMCPService(fake).ListMail(ctx, ListMailOptions{})
		if err == nil || !IsAuthError(err) || ErrorCode(err) != CodeAuthExpired {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("AUTH_REQUIRED", func(t *testing.T) {
		fake := &fakeCaller{handler: resultHandler(errorToolResult(`{"error":"AUTH_REQUIRED","message":"sign in"}`))}
		_, err := NewMCPService(fake).Status(ctx)
		if err == nil || !IsAuthError(err) || !IsCode(err, CodeAuthRequired) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("LOGIN_FAILED on login", func(t *testing.T) {
		fake := &fakeCaller{handler: resultHandler(errorToolResult(`{"error":"LOGIN_FAILED","message":"browser failed"}`))}
		_, err := NewMCPService(fake).Login(ctx, false)
		if !IsCode(err, CodeLoginFailed) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("error text not JSON", func(t *testing.T) {
		fake := &fakeCaller{handler: resultHandler(errorToolResult("upstream exploded"))}
		err := NewMCPService(fake).MoveMail(ctx, "m1", "Archive", true)
		e, ok := err.(*Error)
		if !ok {
			t.Fatalf("got %T", err)
		}
		if e.Code != CodeInternal || e.Message != "upstream exploded" {
			t.Fatalf("decoded = %+v", e)
		}
	})

	t.Run("success invalid JSON", func(t *testing.T) {
		fake := &fakeCaller{handler: resultHandler(mcp.ToolResult{
			Content: []mcp.Content{{Type: "text", Text: "not-json"}},
		})}
		_, err := NewMCPService(fake).ListFolders(ctx, 1)
		e, ok := err.(*Error)
		if !ok || e.Code != CodeInternal {
			t.Fatalf("err = %#v", err)
		}
	})

	t.Run("empty success payload", func(t *testing.T) {
		for _, res := range []mcp.ToolResult{
			{},
			{Content: []mcp.Content{{Type: "text", Text: "   "}}},
		} {
			fake := &fakeCaller{handler: resultHandler(res)}
			got, err := NewMCPService(fake).ListFolders(ctx, 1)
			if err != nil || len(got) != 0 {
				t.Fatalf("got %v, %v", got, err)
			}
		}
	})

	t.Run("empty object success", func(t *testing.T) {
		fake := &fakeCaller{handler: resultHandler(mcp.ToolResult{
			Content: []mcp.Content{{Type: "text", Text: "{}"}},
		})}
		if err := NewMCPService(fake).SendDraft(ctx, "d1", true); err != nil {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("transport error wrapped", func(t *testing.T) {
		sentinel := errors.New("broken pipe")
		fake := &fakeCaller{handler: func(context.Context, string, map[string]any) (mcp.ToolResult, error) {
			return mcp.ToolResult{}, sentinel
		}}
		_, err := NewMCPService(fake).ListMail(ctx, ListMailOptions{})
		if !errors.Is(err, sentinel) {
			t.Fatalf("expected wrapped sentinel, got %v", err)
		}
		var oe *Error
		if errors.As(err, &oe) {
			t.Fatalf("transport error should not be *Error: %+v", oe)
		}
		if ErrorCode(err) != "" {
			t.Fatalf("ErrorCode = %q, want empty", ErrorCode(err))
		}
	})

	t.Run("nil caller", func(t *testing.T) {
		_, err := NewMCPService(nil).Status(ctx)
		e, ok := err.(*Error)
		if !ok || e.Code != CodeInternal {
			t.Fatalf("err = %#v", err)
		}
	})
}

func TestMCPServiceLocalValidation(t *testing.T) {
	ctx := context.Background()

	cases := []struct {
		name string
		call func(svc *MCPService) error
	}{
		{"ReadMail empty entry id", func(s *MCPService) error {
			_, err := s.ReadMail(ctx, ReadMailOptions{EntryID: "  "})
			return err
		}},
		{"SearchMail empty query", func(s *MCPService) error {
			_, err := s.SearchMail(ctx, SearchMailOptions{Query: ""})
			return err
		}},
		{"DownloadAttachment empty entry id", func(s *MCPService) error {
			_, err := s.DownloadAttachment(ctx, "", 0, "/tmp")
			return err
		}},
		{"DownloadAttachment empty dest dir", func(s *MCPService) error {
			_, err := s.DownloadAttachment(ctx, "m1", 0, " ")
			return err
		}},
		{"DownloadAttachment negative index", func(s *MCPService) error {
			_, err := s.DownloadAttachment(ctx, "m1", -1, "/tmp")
			return err
		}},
		{"CreateDraft invalid", func(s *MCPService) error {
			_, err := s.CreateDraft(ctx, CreateDraftOptions{To: "nope", Subject: "s", Body: "b"})
			return err
		}},
		{"SendDraft empty entry id", func(s *MCPService) error {
			return s.SendDraft(ctx, " ", true)
		}},
		{"ReplyMail empty entry id", func(s *MCPService) error {
			_, err := s.ReplyMail(ctx, ReplyMailOptions{EntryID: "", Body: "b"})
			return err
		}},
		{"ReplyMail empty body", func(s *MCPService) error {
			_, err := s.ReplyMail(ctx, ReplyMailOptions{EntryID: "m1", Body: "  "})
			return err
		}},
		{"MoveMail empty entry id", func(s *MCPService) error {
			return s.MoveMail(ctx, "", "Archive", true)
		}},
		{"MoveMail empty folder", func(s *MCPService) error {
			return s.MoveMail(ctx, "m1", " ", true)
		}},
		{"MarkRead empty entry id", func(s *MCPService) error {
			return s.MarkRead(ctx, "", true, true)
		}},
		{"FlagMail empty entry id", func(s *MCPService) error {
			return s.FlagMail(ctx, "", "flagged", true)
		}},
		{"FlagMail invalid status", func(s *MCPService) error {
			return s.FlagMail(ctx, "m1", "bogus", true)
		}},
		{"ReadEvent empty entry id", func(s *MCPService) error {
			_, err := s.ReadEvent(ctx, "")
			return err
		}},
		{"FindFreeSlotsMulti no attendees", func(s *MCPService) error {
			_, err := s.FindFreeSlotsMulti(ctx, FreeSlotsMultiOptions{Attendees: []string{" ", ","}})
			return err
		}},
		{"CreateEventDraft empty subject", func(s *MCPService) error {
			_, err := s.CreateEventDraft(ctx, CreateEventDraftOptions{
				Start: "2026-12-16T10:00:00Z", End: "2026-12-16T11:00:00Z",
			})
			return err
		}},
		{"CreateEventDraft bad attendee", func(s *MCPService) error {
			_, err := s.CreateEventDraft(ctx, CreateEventDraftOptions{
				Subject: "Sync", Start: "2026-12-16T10:00:00Z", End: "2026-12-16T11:00:00Z",
				Attendees: []string{"not-an-email"},
			})
			return err
		}},
		{"SendEventInvites empty entry id", func(s *MCPService) error {
			return s.SendEventInvites(ctx, "", true)
		}},
		{"RespondMeeting empty entry id", func(s *MCPService) error {
			return s.RespondMeeting(ctx, RespondMeetingOptions{EntryID: "", Response: "accept"})
		}},
		{"RespondMeeting invalid response", func(s *MCPService) error {
			return s.RespondMeeting(ctx, RespondMeetingOptions{EntryID: "ev1", Response: "maybe", Confirm: true})
		}},
		{"SearchContacts empty query", func(s *MCPService) error {
			_, err := s.SearchContacts(ctx, "  ", 10)
			return err
		}},
		{"GetContactDetails empty entry id", func(s *MCPService) error {
			_, err := s.GetContactDetails(ctx, "")
			return err
		}},
		{"CreateRule empty name", func(s *MCPService) error {
			_, err := s.CreateRule(ctx, CreateRuleOptions{Name: " ", Confirm: true})
			return err
		}},
		{"ToggleRule empty rule id", func(s *MCPService) error {
			return s.ToggleRule(ctx, "", true, true)
		}},
		{"DeleteRule empty rule id", func(s *MCPService) error {
			return s.DeleteRule(ctx, " ", true)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeCaller{handler: func(context.Context, string, map[string]any) (mcp.ToolResult, error) {
				t.Errorf("caller should not be called on local validation failure")
				return mcp.ToolResult{}, fmt.Errorf("unexpected call")
			}}
			err := tc.call(NewMCPService(fake))
			requireInvalidArgument(t, err)
			if len(fake.calls) != 0 {
				t.Fatalf("calls = %+v, want none", fake.calls)
			}
		})
	}
}

func TestMCPServicePassesContext(t *testing.T) {
	type ctxKey string
	key := ctxKey("trace")
	ctx := context.WithValue(context.Background(), key, "abc123")
	fake := &fakeCaller{handler: func(got context.Context, _ string, _ map[string]any) (mcp.ToolResult, error) {
		if got.Value(key) != "abc123" {
			t.Errorf("context value not forwarded")
		}
		return okResult(t, map[string]any{"allow_send_direct": false}), nil
	}}
	if _, err := NewMCPService(fake).Guardrails(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 1 {
		t.Fatalf("calls = %d", len(fake.calls))
	}
}
