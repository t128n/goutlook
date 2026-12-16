package analyze

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"goutlook/internal/mcp"
	"goutlook/internal/outlook"
)

func (r *runner) accountChecks() {
	const section = "service.account"

	r.check(section, "whoami profile", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			p, err := svc.WhoAmI(ctx)
			if err != nil {
				return fmt.Errorf("WhoAmI: %w", err)
			}
			if strings.TrimSpace(p.DisplayName) == "" || strings.TrimSpace(p.Email) == "" {
				return fmt.Errorf("profile missing name/email: %+v", p)
			}
			if p.InboxTotal <= 0 || p.InboxUnread < 0 || p.InboxUnread > p.InboxTotal {
				return fmt.Errorf("profile inbox counts invalid: %+v", p)
			}
			out = fmt.Sprintf("%s <%s> inbox=%d unread=%d", p.DisplayName, p.Email, p.InboxTotal, p.InboxUnread)
			return nil
		})
		return out, err
	})

	r.check(section, "health_check OK", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			h, err := svc.Health(ctx)
			if err != nil {
				return fmt.Errorf("Health: %w", err)
			}
			if h.Status != "OK" || !h.SessionPresent || !h.TokenValid {
				return fmt.Errorf("unexpected health: %+v", h)
			}
			if h.Version == "" || h.Platform == "" {
				return fmt.Errorf("health missing version/platform: %+v", h)
			}
			if h.Guardrails.AllowSendDirect {
				return fmt.Errorf("health reports allow_send_direct=true, want false by default")
			}
			if h.Guardrails.Policy == "" {
				return fmt.Errorf("health guardrail policy is empty")
			}
			out = fmt.Sprintf("status=%s version=%s platform=%s session=%t tokenValid=%t", h.Status, h.Version, h.Platform, h.SessionPresent, h.TokenValid)
			return nil
		})
		return out, err
	})

	r.check(section, "guardrails allow_send false", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			g, err := svc.Guardrails(ctx)
			if err != nil {
				return fmt.Errorf("Guardrails: %w", err)
			}
			if g.AllowSendDirect {
				return fmt.Errorf("allow_send_direct = true, want false")
			}
			if strings.TrimSpace(g.Policy) == "" {
				return fmt.Errorf("guardrail policy is empty")
			}
			out = "allow_send_direct=false policy=" + oneLine(g.Policy, 80)
			return nil
		})
		return out, err
	})

	r.check(section, "outlook_status authenticated", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			st, err := svc.Status(ctx)
			if err != nil {
				return fmt.Errorf("Status: %w", err)
			}
			if st.Status != "AUTHENTICATED" || !st.HasSession || !st.OutlookToken || !st.GraphToken {
				return fmt.Errorf("unexpected auth status: %+v", st)
			}
			if st.OutlookExpiry == "" || st.GraphExpiry == "" {
				return fmt.Errorf("auth status missing token expiry: %+v", st)
			}
			if _, err := time.Parse(time.RFC3339, st.OutlookExpiry); err != nil {
				return fmt.Errorf("outlook_expiry %q is not RFC3339: %w", st.OutlookExpiry, err)
			}
			out = fmt.Sprintf("status=%s session=%t graphToken=%t expiry=%s", st.Status, st.HasSession, st.GraphToken, st.OutlookExpiry)
			return nil
		})
		return out, err
	})

	r.check(section, "login returns ALREADY_AUTHENTICATED / SUCCESS", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			res, err := svc.Login(ctx, false)
			if err != nil {
				return fmt.Errorf("Login(false): %w", err)
			}
			if res.Status != "ALREADY_AUTHENTICATED" && res.Status != "SUCCESS" {
				return fmt.Errorf("Login(false) status = %q", res.Status)
			}
			if strings.TrimSpace(res.Message) == "" {
				return fmt.Errorf("Login(false) message is empty")
			}
			forced, err := svc.Login(ctx, true)
			if err != nil {
				return fmt.Errorf("Login(true): %w", err)
			}
			if forced.Status != "SUCCESS" && forced.Status != "ALREADY_AUTHENTICATED" {
				return fmt.Errorf("Login(true) status = %q", forced.Status)
			}
			if forced.Status != "SUCCESS" {
				return fmt.Errorf("Login(true) status = %q, want SUCCESS", forced.Status)
			}
			out = fmt.Sprintf("login(false)=%s login(true)=%s", res.Status, forced.Status)
			return nil
		})
		return out, err
	})

	r.check(section, "auth refresh failure forces outlook_login and retries", func(ctx context.Context) (string, error) {
		probe := &refreshProbeCaller{}
		svc := outlook.NewMCPService(probe)
		p, err := svc.WhoAmI(ctx)
		if err != nil {
			return "", fmt.Errorf("WhoAmI after forced refresh: %w", err)
		}
		if strings.Join(probe.calls, ",") != "whoami,outlook_login,whoami" {
			return "", fmt.Errorf("calls = %v, want whoami,outlook_login,whoami", probe.calls)
		}
		if probe.loginForce == nil || *probe.loginForce {
			return "", fmt.Errorf("outlook_login force = %v, want false", probe.loginForce)
		}
		if p.Email != "probe@example.com" || p.DisplayName != "Refresh Probe" {
			return "", fmt.Errorf("profile = %+v", p)
		}
		return "AUTH_EXPIRED + HTTP/SPA refresh failure -> outlook_login(force=false) -> whoami retried successfully", nil
	})
}

type refreshProbeCaller struct {
	calls      []string
	loginForce *bool
	whoami     int
}

func (c *refreshProbeCaller) CallTool(ctx context.Context, name string, args map[string]any) (mcp.ToolResult, error) {
	c.calls = append(c.calls, name)
	textResult := func(text string) mcp.ToolResult {
		return mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: text}}}
	}
	switch name {
	case "whoami":
		c.whoami++
		if c.whoami == 1 {
			return mcp.ToolResult{
				Content: []mcp.Content{{Type: "text", Text: `{"error":"AUTH_EXPIRED","message":"HTTP refresh failed, and a new sign in request must be sent by the SPA sign in page."}`}},
				IsError: true,
			}, nil
		}
		return textResult(`{"display_name":"Refresh Probe","email":"probe@example.com","inbox_unread":1,"inbox_total":2}`), nil
	case "outlook_login":
		if v, ok := args["force"].(bool); ok {
			c.loginForce = &v
		}
		return textResult(`{"status":"ALREADY_AUTHENTICATED","message":"Existing session refreshed successfully."}`), nil
	default:
		return mcp.ToolResult{
			Content: []mcp.Content{{Type: "text", Text: `{"error":"UNEXPECTED_TOOL","message":"` + name + `"}`}},
			IsError: true,
		}, nil
	}
}

func (r *runner) mailReadChecks() {
	const section = "service.mail.read"

	r.check(section, "list_folders returns non-empty counts", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			folders, err := svc.ListFolders(ctx, 0)
			if err != nil {
				return fmt.Errorf("ListFolders: %w", err)
			}
			if len(folders) == 0 {
				return fmt.Errorf("ListFolders returned no folders")
			}
			seen := map[string]bool{}
			inboxFound := false
			totalMails := 0
			for _, f := range folders {
				if f.ID == "" || f.Name == "" {
					return fmt.Errorf("folder missing id/name: %+v", f)
				}
				if seen[f.ID] {
					return fmt.Errorf("duplicate folder id %q", f.ID)
				}
				seen[f.ID] = true
				if f.TotalCount < 0 || f.UnreadCount < 0 || f.UnreadCount > f.TotalCount {
					return fmt.Errorf("folder %s counts invalid: %+v", f.Name, f)
				}
				totalMails += f.TotalCount
				if strings.EqualFold(f.Name, "Inbox") {
					inboxFound = true
					if f.TotalCount == 0 {
						return fmt.Errorf("inbox total_count = 0")
					}
				}
			}
			if !inboxFound {
				return fmt.Errorf("no Inbox folder in %+v", folders)
			}
			if totalMails == 0 {
				return fmt.Errorf("all folders are empty")
			}
			out = fmt.Sprintf("%d folders, %d total mails", len(folders), totalMails)
			return nil
		})
		return out, err
	})

	r.check(section, "list_mail inbox newest + items", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			res, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "inbox", Limit: 20})
			if err != nil {
				return fmt.Errorf("ListMail inbox: %w", err)
			}
			if res.Count != len(res.Items) || res.Count == 0 {
				return fmt.Errorf("inbox count=%d len(items)=%d", res.Count, len(res.Items))
			}
			var prev time.Time
			for i, item := range res.Items {
				if item.EntryID == "" || item.Subject == "" {
					return fmt.Errorf("item %d missing id/subject: %+v", i, item)
				}
				t, err := time.Parse(time.RFC3339, item.ReceivedTime)
				if err != nil {
					return fmt.Errorf("item %s received_time %q: %w", item.EntryID, item.ReceivedTime, err)
				}
				if i > 0 && t.After(prev) {
					return fmt.Errorf("newest sort violated at item %d: %s after %s", i, item.ReceivedTime, prev.Format(time.RFC3339))
				}
				prev = t
			}
			out = fmt.Sprintf("inbox count=%d newest=%s", res.Count, res.Items[0].Subject)
			return nil
		})
		return out, err
	})

	r.check(section, "list_mail unread_only", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			res, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "inbox", Limit: 100, UnreadOnly: true})
			if err != nil {
				return fmt.Errorf("ListMail unread: %w", err)
			}
			if len(res.Items) == 0 {
				return fmt.Errorf("unread_only returned no messages")
			}
			seen := map[string]bool{}
			for _, item := range res.Items {
				if item.IsRead {
					return fmt.Errorf("unread_only included read message %s", item.EntryID)
				}
				if seen[item.EntryID] {
					return fmt.Errorf("duplicate message %s", item.EntryID)
				}
				seen[item.EntryID] = true
			}
			out = fmt.Sprintf("%d unread messages", len(res.Items))
			return nil
		})
		return out, err
	})

	r.check(section, "list_mail oldest sort", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			newest, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "inbox", Limit: 100})
			if err != nil {
				return fmt.Errorf("ListMail newest: %w", err)
			}
			oldest, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "inbox", Limit: 100, Sort: "oldest"})
			if err != nil {
				return fmt.Errorf("ListMail oldest: %w", err)
			}
			if len(oldest.Items) != len(newest.Items) || len(oldest.Items) < 2 {
				return fmt.Errorf("oldest count %d != newest count %d", len(oldest.Items), len(newest.Items))
			}
			var prev time.Time
			for i, item := range oldest.Items {
				t, err := time.Parse(time.RFC3339, item.ReceivedTime)
				if err != nil {
					return fmt.Errorf("oldest item %s received_time: %w", item.EntryID, err)
				}
				if i > 0 && t.Before(prev) {
					return fmt.Errorf("oldest sort violated at item %d", i)
				}
				prev = t
			}
			if oldest.Items[0].EntryID != newest.Items[len(newest.Items)-1].EntryID {
				return fmt.Errorf("oldest first = %s, want newest last = %s", oldest.Items[0].EntryID, newest.Items[len(newest.Items)-1].EntryID)
			}
			out = fmt.Sprintf("oldest first=%s, newest first=%s", oldest.Items[0].Subject, newest.Items[0].Subject)
			return nil
		})
		return out, err
	})

	r.check(section, "list_mail cursor pagination", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			full, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "inbox", Limit: 100})
			if err != nil {
				return fmt.Errorf("ListMail full: %w", err)
			}
			if len(full.Items) < 3 {
				return fmt.Errorf("fixture inbox has %d messages, need at least 3 for pagination", len(full.Items))
			}
			seen := map[string]bool{}
			var collected []string
			cursor := ""
			pages := 0
			for {
				page, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "inbox", Limit: 2, Cursor: cursor})
				if err != nil {
					return fmt.Errorf("ListMail page %d cursor %q: %w", pages, cursor, err)
				}
				pages++
				if len(page.Items) == 0 {
					return fmt.Errorf("page %d was empty", pages)
				}
				for _, item := range page.Items {
					if seen[item.EntryID] {
						return fmt.Errorf("message %s repeated across pages", item.EntryID)
					}
					seen[item.EntryID] = true
					collected = append(collected, item.EntryID)
				}
				if page.NextCursor == "" {
					if page.Truncated {
						return fmt.Errorf("last page has truncated=true without next_cursor")
					}
					break
				}
				if !page.Truncated {
					return fmt.Errorf("page with next_cursor=%q has truncated=false", page.NextCursor)
				}
				cursor = page.NextCursor
				if pages > 20 {
					return fmt.Errorf("pagination did not terminate")
				}
			}
			if len(collected) != len(full.Items) {
				return fmt.Errorf("paginated %d messages, full list has %d", len(collected), len(full.Items))
			}
			for i := range collected {
				if collected[i] != full.Items[i].EntryID {
					return fmt.Errorf("page order differs from full list at %d", i)
				}
			}
			out = fmt.Sprintf("%d messages across %d pages", len(collected), pages)
			return nil
		})
		return out, err
	})

	r.check(section, "ListAllMail loads every inbox page", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			full, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "inbox", Limit: 100})
			if err != nil {
				return fmt.Errorf("ListMail full: %w", err)
			}
			all, err := outlook.ListAllMail(ctx, svc, outlook.ListMailOptions{Folder: "inbox", Limit: 2})
			if err != nil {
				return fmt.Errorf("ListAllMail: %w", err)
			}
			if all.Truncated || all.NextCursor != "" {
				return fmt.Errorf("ListAllMail still truncated: truncated=%v next=%q", all.Truncated, all.NextCursor)
			}
			if all.Count != len(full.Items) || len(all.Items) != len(full.Items) {
				return fmt.Errorf("ListAllMail got %d/%d items, want %d", all.Count, len(all.Items), len(full.Items))
			}
			for i := range full.Items {
				if all.Items[i].EntryID != full.Items[i].EntryID {
					return fmt.Errorf("item %d = %s, want %s", i, all.Items[i].EntryID, full.Items[i].EntryID)
				}
			}
			out = fmt.Sprintf("%d inbox messages loaded across pages of 2, matching full listing", len(all.Items))
			return nil
		})
		return out, err
	})

	r.check(section, "search_mail query matches", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			res, err := svc.SearchMail(ctx, outlook.SearchMailOptions{Query: "budget", Limit: 20})
			if err != nil {
				return fmt.Errorf("SearchMail budget: %w", err)
			}
			if res.Query != "budget" {
				return fmt.Errorf("result query = %q, want budget", res.Query)
			}
			if res.Count != len(res.Items) || res.Count == 0 {
				return fmt.Errorf("count=%d len(items)=%d", res.Count, len(res.Items))
			}
			foundSubject := false
			for _, item := range res.Items {
				if strings.Contains(strings.ToLower(item.Subject), "budget") {
					foundSubject = true
				}
			}
			if !foundSubject {
				return fmt.Errorf("no result subject contains budget")
			}
			empty, err := svc.SearchMail(ctx, outlook.SearchMailOptions{Query: "zzzz-no-such-token-xyz", Limit: 20})
			if err != nil {
				return fmt.Errorf("SearchMail empty: %w", err)
			}
			if empty.Count != 0 || len(empty.Items) != 0 {
				return fmt.Errorf("no-match search returned %d items", len(empty.Items))
			}
			out = fmt.Sprintf("%d budget matches; no-match empty; blank query INVALID_ARGUMENT", res.Count)
			if _, err := svc.SearchMail(ctx, outlook.SearchMailOptions{Query: "  "}); err == nil {
				return fmt.Errorf("blank search query returned nil error")
			} else if err := expectCode(err, outlook.CodeInvalidArgument); err != nil {
				return fmt.Errorf("blank search query: %w", err)
			}
			return nil
		})
		return out, err
	})

	r.check(section, "read_mail body and attachment metadata", func(ctx context.Context) (string, error) {
		withSvc := func(svc *outlook.MCPService, ctx context.Context) (string, error) {
			list, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "inbox", Limit: 100})
			if err != nil {
				return "", fmt.Errorf("ListMail: %w", err)
			}
			if len(list.Items) == 0 {
				return "", fmt.Errorf("inbox empty")
			}
			target := list.Items[0]
			for _, item := range list.Items {
				if item.HasAttachments {
					target = item
					break
				}
			}
			if !target.HasAttachments {
				return "", fmt.Errorf("no inbox message with attachments in fixtures")
			}
			mail, err := svc.ReadMail(ctx, outlook.ReadMailOptions{EntryID: target.EntryID, Attachments: "metadata"})
			if err != nil {
				return "", fmt.Errorf("ReadMail %s: %w", target.EntryID, err)
			}
			if strings.TrimSpace(mail.Body) == "" {
				return "", fmt.Errorf("ReadMail %s returned empty body", target.EntryID)
			}
			if len(mail.Attachments) == 0 {
				return "", fmt.Errorf("ReadMail %s returned no attachments", target.EntryID)
			}
			for _, att := range mail.Attachments {
				if att.Name == "" || att.Size <= 0 || att.ContentType == "" {
					return "", fmt.Errorf("incomplete attachment metadata: %+v", att)
				}
			}
			if _, err := svc.ReadMail(ctx, outlook.ReadMailOptions{EntryID: "m-missing-999"}); err == nil {
				return "", fmt.Errorf("ReadMail missing id returned nil error")
			} else if err := expectCode(err, outlook.CodeNotFound); err != nil {
				return "", fmt.Errorf("ReadMail missing id: %w", err)
			}
			if err := expectCode(func() error {
				_, err := svc.ReadMail(ctx, outlook.ReadMailOptions{EntryID: "  "})
				return err
			}(), outlook.CodeInvalidArgument); err != nil {
				return "", fmt.Errorf("ReadMail empty id: %w", err)
			}
			return fmt.Sprintf("%s body=%d bytes attachments=%d", target.EntryID, len(mail.Body), len(mail.Attachments)), nil
		}
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			var err error
			out, err = withSvc(svc, ctx)
			return err
		})
		return out, err
	})

	r.check(section, "download_attachment writes file", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			list, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "inbox", Limit: 100})
			if err != nil {
				return fmt.Errorf("ListMail: %w", err)
			}
			entryID := ""
			for _, item := range list.Items {
				if item.HasAttachments {
					entryID = item.EntryID
					break
				}
			}
			if entryID == "" {
				return fmt.Errorf("no inbox message with attachments")
			}
			dir, err := os.MkdirTemp("", "goutlook-analyze-*")
			if err != nil {
				return fmt.Errorf("MkdirTemp: %w", err)
			}
			defer os.RemoveAll(dir)
			dl, err := svc.DownloadAttachment(ctx, entryID, 0, dir)
			if err != nil {
				return fmt.Errorf("DownloadAttachment %s: %w", entryID, err)
			}
			if dl.Path == "" || dl.Name == "" || dl.Size <= 0 {
				return fmt.Errorf("incomplete download result: %+v", dl)
			}
			cleanDir := filepath.Clean(dir)
			cleanPath := filepath.Clean(dl.Path)
			if !strings.HasPrefix(cleanPath, cleanDir+string(filepath.Separator)) {
				return fmt.Errorf("download path %q escapes temp dir %q", dl.Path, dir)
			}
			info, err := os.Stat(dl.Path)
			if err != nil {
				return fmt.Errorf("stat downloaded file: %w", err)
			}
			if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() != dl.Size {
				return fmt.Errorf("downloaded file size=%d stat=%d mode=%v", dl.Size, info.Size(), info.Mode())
			}
			if _, err := svc.DownloadAttachment(ctx, entryID, 99, dir); err == nil {
				return fmt.Errorf("invalid attachment index returned nil error")
			} else if err := expectCode(err, outlook.CodeNotFound); err != nil {
				return fmt.Errorf("invalid attachment index: %w", err)
			}
			out = fmt.Sprintf("%s (%d bytes) -> %s", dl.Name, info.Size(), filepath.Base(dl.Path))
			return nil
		})
		return out, err
	})
}

func (r *runner) mailWriteChecks() {
	const section = "service.mail.write"

	r.check(section, "ValidateDraft rejects invalid and accepts valid", func(ctx context.Context) (string, error) {
		valid := outlook.CreateDraftOptions{To: "dana@contoso.com", Subject: "Hello", Body: "Body"}
		cases := []struct {
			name string
			opts outlook.CreateDraftOptions
		}{
			{"empty recipient", outlook.CreateDraftOptions{To: "", Subject: "Hello", Body: "Body"}},
			{"invalid recipient", outlook.CreateDraftOptions{To: "not-an-email", Subject: "Hello", Body: "Body"}},
			{"empty subject", outlook.CreateDraftOptions{To: "dana@contoso.com", Subject: "  ", Body: "Body"}},
			{"empty body", outlook.CreateDraftOptions{To: "dana@contoso.com", Subject: "Hello", Body: "\t"}},
			{"invalid cc", outlook.CreateDraftOptions{To: "dana@contoso.com", Cc: "bad", Subject: "Hello", Body: "Body"}},
		}
		for _, tc := range cases {
			if err := expectCode(outlook.ValidateDraft(tc.opts), outlook.CodeInvalidArgument); err != nil {
				return "", fmt.Errorf("%s: %w", tc.name, err)
			}
		}
		if err := outlook.ValidateDraft(valid); err != nil {
			return "", fmt.Errorf("valid draft rejected: %w", err)
		}
		multi := outlook.CreateDraftOptions{
			To:      "dana@contoso.com; marcus@contoso.com",
			Cc:      "priya@northwind.com",
			Bcc:     "avery@contoso.com",
			Subject: "Hello",
			Body:    "Body",
		}
		if err := outlook.ValidateDraft(multi); err != nil {
			return "", fmt.Errorf("valid multi-recipient draft rejected: %w", err)
		}
		return fmt.Sprintf("%d invalid drafts rejected, valid drafts accepted", len(cases)), nil
	})

	r.check(section, "create_draft adds message to Drafts", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			before, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "drafts", Limit: 100})
			if err != nil {
				return fmt.Errorf("ListMail drafts before: %w", err)
			}
			if _, err := svc.CreateDraft(ctx, outlook.CreateDraftOptions{To: "", Subject: "x", Body: "y"}); err == nil {
				return fmt.Errorf("invalid draft returned nil error")
			} else if err := expectCode(err, outlook.CodeInvalidArgument); err != nil {
				return fmt.Errorf("invalid draft: %w", err)
			}
			res, err := svc.CreateDraft(ctx, outlook.CreateDraftOptions{
				To:      "dana.whitfield@contoso.com",
				Cc:      "marcus.lee@contoso.com",
				Subject: "Analyze draft",
				Body:    "Hello from the analyzer.",
			})
			if err != nil {
				return fmt.Errorf("CreateDraft: %w", err)
			}
			if !res.OK || res.EntryID == "" || res.Subject != "Analyze draft" {
				return fmt.Errorf("unexpected CreateDraft result: %+v", res)
			}
			after, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "drafts", Limit: 100})
			if err != nil {
				return fmt.Errorf("ListMail drafts after: %w", err)
			}
			if len(after.Items) != len(before.Items)+1 {
				return fmt.Errorf("drafts count %d -> %d, want +1", len(before.Items), len(after.Items))
			}
			found := false
			for _, item := range after.Items {
				if item.EntryID == res.EntryID {
					found = true
					if item.Subject != "Analyze draft" {
						return fmt.Errorf("draft summary subject = %q", item.Subject)
					}
				}
			}
			if !found {
				return fmt.Errorf("new draft %s not in Drafts list", res.EntryID)
			}
			mail, err := svc.ReadMail(ctx, outlook.ReadMailOptions{EntryID: res.EntryID})
			if err != nil {
				return fmt.Errorf("ReadMail new draft: %w", err)
			}
			if mail.Body != "Hello from the analyzer." {
				return fmt.Errorf("draft body = %q", mail.Body)
			}
			if len(mail.To) != 1 || mail.To[0] != "dana.whitfield@contoso.com" {
				return fmt.Errorf("draft To = %v", mail.To)
			}
			out = fmt.Sprintf("%s added, drafts %d -> %d", res.EntryID, len(before.Items), len(after.Items))
			return nil
		})
		return out, err
	})

	r.check(section, "reply_mail creates draft", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			if _, err := svc.ReplyMail(ctx, outlook.ReplyMailOptions{EntryID: "m-001", Body: " "}); err == nil {
				return fmt.Errorf("empty reply body returned nil error")
			} else if err := expectCode(err, outlook.CodeInvalidArgument); err != nil {
				return fmt.Errorf("empty reply body: %w", err)
			}
			res, err := svc.ReplyMail(ctx, outlook.ReplyMailOptions{EntryID: "m-001", Body: "Thanks, reviewing now.", Send: false})
			if err != nil {
				return fmt.Errorf("ReplyMail: %w", err)
			}
			if !res.OK || res.EntryID == "" || res.Sent {
				return fmt.Errorf("unexpected reply result: %+v", res)
			}
			drafts, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "drafts", Limit: 100})
			if err != nil {
				return fmt.Errorf("ListMail drafts: %w", err)
			}
			found := false
			for _, item := range drafts.Items {
				if item.EntryID == res.EntryID {
					found = true
					if !strings.HasPrefix(strings.ToLower(item.Subject), "re:") {
						return fmt.Errorf("reply subject = %q, want RE: prefix", item.Subject)
					}
				}
			}
			if !found {
				return fmt.Errorf("reply draft %s not found in Drafts", res.EntryID)
			}
			out = fmt.Sprintf("%s in Drafts", res.EntryID)
			return nil
		})
		return out, err
	})

	r.check(section, "flag_mail rejects invalid status before server", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			if err := expectCode(svc.FlagMail(ctx, "m-001", "bogus", true), outlook.CodeInvalidArgument); err != nil {
				return fmt.Errorf("invalid flag status: %w", err)
			}
			if err := expectCode(svc.FlagMail(ctx, "m-001", "flagged", false), outlook.CodeConfirmRequired); err != nil {
				return fmt.Errorf("flag without confirm: %w", err)
			}
			if err := svc.FlagMail(ctx, "m-001", "flagged", true); err != nil {
				return fmt.Errorf("flag with confirm: %w", err)
			}
			if err := expectCode(svc.FlagMail(ctx, "missing-id", "flagged", true), outlook.CodeNotFound); err != nil {
				return fmt.Errorf("flag missing id: %w", err)
			}
			out = "invalid status INVALID_ARGUMENT; confirm required; valid flag succeeds"
			return nil
		})
		return out, err
	})

	r.check(section, "mark_read requires confirm and updates is_read", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			if err := expectCode(svc.MarkRead(ctx, "m-001", false, false), outlook.CodeConfirmRequired); err != nil {
				return fmt.Errorf("unconfirmed mark read: %w", err)
			}
			if err := svc.MarkRead(ctx, "m-001", false, true); err != nil {
				return fmt.Errorf("MarkRead confirm: %w", err)
			}
			mail, err := svc.ReadMail(ctx, outlook.ReadMailOptions{EntryID: "m-001"})
			if err != nil {
				return fmt.Errorf("ReadMail after mark read: %w", err)
			}
			if !mail.IsRead {
				return fmt.Errorf("m-001 is_read=true after MarkRead")
			}
			if err := svc.MarkRead(ctx, "m-001", true, true); err != nil {
				return fmt.Errorf("MarkRead unread: %w", err)
			}
			mail, err = svc.ReadMail(ctx, outlook.ReadMailOptions{EntryID: "m-001"})
			if err != nil {
				return fmt.Errorf("ReadMail after mark unread: %w", err)
			}
			if mail.IsRead {
				return fmt.Errorf("m-001 is_read=false after marking unread")
			}
			if err := expectCode(svc.MarkRead(ctx, "missing-id", false, true), outlook.CodeNotFound); err != nil {
				return fmt.Errorf("mark missing id: %w", err)
			}
			out = "confirm required; read/unread toggles reflected by read_mail; NOT_FOUND for missing id"
			return nil
		})
		return out, err
	})

	r.check(section, "move_mail confirms, moves to Archive and Work", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			inboxBefore, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "inbox", Limit: 100})
			if err != nil {
				return fmt.Errorf("ListMail inbox: %w", err)
			}
			if err := expectCode(svc.MoveMail(ctx, "m-002", "Archive", false), outlook.CodeConfirmRequired); err != nil {
				return fmt.Errorf("unconfirmed move: %w", err)
			}
			if err := svc.MoveMail(ctx, "m-002", "Archive", true); err != nil {
				return fmt.Errorf("MoveMail archive: %w", err)
			}
			if err := svc.MoveMail(ctx, "m-003", "Work", true); err != nil {
				return fmt.Errorf("MoveMail work: %w", err)
			}
			inboxAfter, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "inbox", Limit: 100})
			if err != nil {
				return fmt.Errorf("ListMail inbox after: %w", err)
			}
			if len(inboxAfter.Items) != len(inboxBefore.Items)-2 {
				return fmt.Errorf("inbox count %d -> %d, want -2", len(inboxBefore.Items), len(inboxAfter.Items))
			}
			for _, item := range inboxAfter.Items {
				if item.EntryID == "m-002" || item.EntryID == "m-003" {
					return fmt.Errorf("moved message %s still in inbox", item.EntryID)
				}
			}
			archive, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "archive", Limit: 100})
			if err != nil {
				return fmt.Errorf("ListMail archive: %w", err)
			}
			work, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "work", Limit: 100})
			if err != nil {
				return fmt.Errorf("ListMail work: %w", err)
			}
			if !containsID(archive.Items, "m-002") {
				return fmt.Errorf("m-002 not in Archive")
			}
			if !containsID(work.Items, "m-003") {
				return fmt.Errorf("m-003 not in Work")
			}
			if err := expectCode(svc.MoveMail(ctx, "m-002", "NoSuchFolder", true), outlook.CodeNotFound); err != nil {
				return fmt.Errorf("move to missing folder: %w", err)
			}
			out = "m-002 -> Archive, m-003 -> Work, both left Inbox"
			return nil
		})
		return out, err
	})

	r.check(section, "send_draft guardrails (allowSend=false)", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			draft, err := svc.CreateDraft(ctx, outlook.CreateDraftOptions{To: "dana.whitfield@contoso.com", Subject: "Blocked send", Body: "Should not send."})
			if err != nil {
				return fmt.Errorf("CreateDraft: %w", err)
			}
			if err := expectCode(svc.SendDraft(ctx, draft.EntryID, false), outlook.CodeConfirmRequired); err != nil {
				return fmt.Errorf("send without confirm: %w", err)
			}
			if err := expectCode(svc.SendDraft(ctx, draft.EntryID, true), outlook.CodeAllowSendOff); err != nil {
				return fmt.Errorf("send with allowSend=false: %w", err)
			}
			drafts, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "drafts", Limit: 100})
			if err != nil {
				return fmt.Errorf("ListMail drafts: %w", err)
			}
			if !containsID(drafts.Items, draft.EntryID) {
				return fmt.Errorf("blocked draft %s disappeared from Drafts", draft.EntryID)
			}
			out = "confirm required; allowSend=false returns ALLOW_SEND_DISABLED; draft kept"
			return nil
		})
		return out, err
	})

	r.check(section, "send_draft succeeds with allowSend=true", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, true, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			g, err := svc.Guardrails(ctx)
			if err != nil {
				return fmt.Errorf("Guardrails: %w", err)
			}
			if !g.AllowSendDirect {
				return fmt.Errorf("guardrails allow_send_direct=false with AllowSend=true")
			}
			h, err := svc.Health(ctx)
			if err != nil {
				return fmt.Errorf("Health: %w", err)
			}
			if !h.Guardrails.AllowSendDirect {
				return fmt.Errorf("health guardrails allow_send_direct=false with AllowSend=true")
			}
			draft, err := svc.CreateDraft(ctx, outlook.CreateDraftOptions{To: "dana.whitfield@contoso.com", Subject: "Allowed send", Body: "Sending is enabled."})
			if err != nil {
				return fmt.Errorf("CreateDraft: %w", err)
			}
			if err := expectCode(svc.SendDraft(ctx, draft.EntryID, false), outlook.CodeConfirmRequired); err != nil {
				return fmt.Errorf("send without confirm: %w", err)
			}
			if err := svc.SendDraft(ctx, draft.EntryID, true); err != nil {
				return fmt.Errorf("SendDraft confirm: %w", err)
			}
			drafts, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "drafts", Limit: 100})
			if err != nil {
				return fmt.Errorf("ListMail drafts: %w", err)
			}
			if containsID(drafts.Items, draft.EntryID) {
				return fmt.Errorf("sent draft %s still in Drafts", draft.EntryID)
			}
			sent, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "sent", Limit: 100})
			if err != nil {
				return fmt.Errorf("ListMail sent: %w", err)
			}
			if !containsID(sent.Items, draft.EntryID) {
				return fmt.Errorf("sent draft %s not in Sent", draft.EntryID)
			}
			out = fmt.Sprintf("%s moved Drafts -> Sent", draft.EntryID)
			return nil
		})
		return out, err
	})

	r.check(section, "reply_mail send semantics", func(ctx context.Context) (string, error) {
		var blocked string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			if _, err := svc.ReplyMail(ctx, outlook.ReplyMailOptions{EntryID: "m-001", Body: "Reply", Send: true, Confirm: true}); err == nil {
				return fmt.Errorf("send reply with allowSend=false returned nil error")
			} else if err := expectCode(err, outlook.CodeAllowSendOff); err != nil {
				return fmt.Errorf("send reply with allowSend=false: %w", err)
			}
			if _, err := svc.ReplyMail(ctx, outlook.ReplyMailOptions{EntryID: "m-001", Body: "Reply", Send: true, Confirm: false}); err == nil {
				return fmt.Errorf("send reply without confirm returned nil error")
			} else if err := expectCode(err, outlook.CodeConfirmRequired); err != nil {
				return fmt.Errorf("send reply without confirm: %w", err)
			}
			blocked = "blocked"
			return nil
		})
		if err != nil {
			return "", err
		}
		var out string
		err = withService(ctx, r.now, true, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			if _, err := svc.ReplyMail(ctx, outlook.ReplyMailOptions{EntryID: "m-001", Body: "Reply", Send: true, Confirm: false}); err == nil {
				return fmt.Errorf("send reply without confirm returned nil error")
			} else if err := expectCode(err, outlook.CodeConfirmRequired); err != nil {
				return fmt.Errorf("send reply without confirm: %w", err)
			}
			res, err := svc.ReplyMail(ctx, outlook.ReplyMailOptions{EntryID: "m-001", Body: "Sent from analyzer.", Send: true, Confirm: true})
			if err != nil {
				return fmt.Errorf("ReplyMail send: %w", err)
			}
			if !res.OK || !res.Sent || res.EntryID == "" {
				return fmt.Errorf("unexpected sent reply result: %+v", res)
			}
			sent, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "sent", Limit: 100})
			if err != nil {
				return fmt.Errorf("ListMail sent: %w", err)
			}
			if !containsID(sent.Items, res.EntryID) {
				return fmt.Errorf("sent reply %s not in Sent", res.EntryID)
			}
			out = fmt.Sprintf("%s; send reply confirm+allowSend -> %s in Sent", blocked, res.EntryID)
			return nil
		})
		return out, err
	})
}

func containsID(items []outlook.MailSummary, id string) bool {
	for _, item := range items {
		if item.EntryID == id {
			return true
		}
	}
	return false
}

func (r *runner) calendarChecks() {
	const section = "service.calendar"

	r.check(section, "list_events sorted and within window", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			events, err := svc.ListEvents(ctx, outlook.ListEventsOptions{DaysAhead: 7, DaysBack: 0, Limit: 50})
			if err != nil {
				return fmt.Errorf("ListEvents: %w", err)
			}
			if len(events) == 0 {
				return fmt.Errorf("ListEvents returned no events")
			}
			windowEnd := r.now.Add(7 * 24 * time.Hour)
			var prev time.Time
			for i, ev := range events {
				if ev.EntryID == "" || ev.Subject == "" {
					return fmt.Errorf("event %d missing id/subject: %+v", i, ev)
				}
				start, err := time.Parse(time.RFC3339, ev.Start)
				if err != nil {
					return fmt.Errorf("event %s start %q: %w", ev.EntryID, ev.Start, err)
				}
				end, err := time.Parse(time.RFC3339, ev.End)
				if err != nil {
					return fmt.Errorf("event %s end %q: %w", ev.EntryID, ev.End, err)
				}
				if !end.After(start) {
					return fmt.Errorf("event %s end not after start", ev.EntryID)
				}
				if start.Before(r.now) || end.After(windowEnd) {
					return fmt.Errorf("event %s %s..%s outside window %s..%s", ev.EntryID, ev.Start, ev.End, r.now.Format(time.RFC3339), windowEnd.Format(time.RFC3339))
				}
				if i > 0 && start.Before(prev) {
					return fmt.Errorf("events not sorted at %s", ev.EntryID)
				}
				prev = start
			}
			out = fmt.Sprintf("%d events in 7-day window, sorted ascending", len(events))
			return nil
		})
		return out, err
	})

	r.check(section, "read_event detail body attendees", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			events, err := svc.ListEvents(ctx, outlook.ListEventsOptions{DaysAhead: 7, Limit: 50})
			if err != nil {
				return fmt.Errorf("ListEvents: %w", err)
			}
			if len(events) == 0 {
				return fmt.Errorf("no events")
			}
			target := events[0]
			for _, ev := range events {
				if ev.Subject == "Q1 Planning Review" {
					target = ev
					break
				}
			}
			detail, err := svc.ReadEvent(ctx, target.EntryID)
			if err != nil {
				return fmt.Errorf("ReadEvent %s: %w", target.EntryID, err)
			}
			if detail.Subject != target.Subject {
				return fmt.Errorf("detail subject %q != list subject %q", detail.Subject, target.Subject)
			}
			if strings.TrimSpace(detail.Body) == "" {
				return fmt.Errorf("event %s body is empty", target.EntryID)
			}
			if len(detail.Attendees) == 0 {
				return fmt.Errorf("event %s has no attendees", target.EntryID)
			}
			for _, a := range detail.Attendees {
				if a.Address == "" {
					return fmt.Errorf("attendee missing address: %+v", a)
				}
			}
			if err := expectCode(func() error {
				_, err := svc.ReadEvent(ctx, "ev-missing")
				return err
			}(), outlook.CodeNotFound); err != nil {
				return err
			}
			out = fmt.Sprintf("%s body=%d bytes attendees=%d", target.EntryID, len(detail.Body), len(detail.Attendees))
			return nil
		})
		return out, err
	})

	r.check(section, "find_freeslots returns slots", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			slots, err := svc.FindFreeSlots(ctx, outlook.FreeSlotsOptions{DurationMinutes: 30, DaysAhead: 7, Limit: 5})
			if err != nil {
				return fmt.Errorf("FindFreeSlots: %w", err)
			}
			if len(slots) == 0 {
				return fmt.Errorf("FindFreeSlots returned no slots")
			}
			for i, slot := range slots {
				start, err := time.Parse(time.RFC3339, slot.Start)
				if err != nil {
					return fmt.Errorf("slot %d start %q: %w", i, slot.Start, err)
				}
				end, err := time.Parse(time.RFC3339, slot.End)
				if err != nil {
					return fmt.Errorf("slot %d end %q: %w", i, slot.End, err)
				}
				if end.Sub(start) != 30*time.Minute {
					return fmt.Errorf("slot %d duration = %v, want 30m", i, end.Sub(start))
				}
				if !start.Before(end) {
					return fmt.Errorf("slot %d start not before end", i)
				}
			}
			out = fmt.Sprintf("%d slots (30m each), first %s", len(slots), slots[0].Start)
			return nil
		})
		return out, err
	})

	r.check(section, "find_freeslots_multi with attendee", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			if _, err := svc.FindFreeSlotsMulti(ctx, outlook.FreeSlotsMultiOptions{}); err == nil {
				return fmt.Errorf("empty attendees returned nil error")
			} else if err := expectCode(err, outlook.CodeInvalidArgument); err != nil {
				return fmt.Errorf("empty attendees: %w", err)
			}
			slots, err := svc.FindFreeSlotsMulti(ctx, outlook.FreeSlotsMultiOptions{
				Attendees:       []string{"dana.whitfield@contoso.com"},
				DurationMinutes: 30,
				DaysAhead:       7,
				Limit:           5,
			})
			if err != nil {
				return fmt.Errorf("FindFreeSlotsMulti: %w", err)
			}
			if len(slots) == 0 {
				return fmt.Errorf("FindFreeSlotsMulti returned no slots")
			}
			for i, slot := range slots {
				start, err := time.Parse(time.RFC3339, slot.Start)
				if err != nil {
					return fmt.Errorf("slot %d start: %w", i, err)
				}
				end, err := time.Parse(time.RFC3339, slot.End)
				if err != nil {
					return fmt.Errorf("slot %d end: %w", i, err)
				}
				if end.Sub(start) != 30*time.Minute || !start.Before(end) {
					return fmt.Errorf("slot %d invalid: %+v", i, slot)
				}
			}
			out = fmt.Sprintf("%d multi-attendee slots", len(slots))
			return nil
		})
		return out, err
	})

	r.check(section, "ValidateEventDraft invalid and valid", func(ctx context.Context) (string, error) {
		start := r.now.Add(24 * time.Hour).Format(time.RFC3339)
		end := r.now.Add(25 * time.Hour).Format(time.RFC3339)
		valid := outlook.CreateEventDraftOptions{
			Subject:   "Planning",
			Start:     start,
			End:       end,
			Attendees: []string{"dana.whitfield@contoso.com", "marcus.lee@contoso.com"},
		}
		cases := []struct {
			name string
			opts outlook.CreateEventDraftOptions
		}{
			{"empty subject", outlook.CreateEventDraftOptions{Subject: " ", Start: start, End: end}},
			{"bad start", outlook.CreateEventDraftOptions{Subject: "x", Start: "tomorrow", End: end}},
			{"bad end", outlook.CreateEventDraftOptions{Subject: "x", Start: start, End: "nope"}},
			{"end before start", outlook.CreateEventDraftOptions{Subject: "x", Start: end, End: start}},
			{"end equals start", outlook.CreateEventDraftOptions{Subject: "x", Start: start, End: start}},
			{"bad attendee", outlook.CreateEventDraftOptions{Subject: "x", Start: start, End: end, Attendees: []string{"not-an-email"}}},
		}
		for _, tc := range cases {
			if err := expectCode(outlook.ValidateEventDraft(tc.opts), outlook.CodeInvalidArgument); err != nil {
				return "", fmt.Errorf("%s: %w", tc.name, err)
			}
		}
		if err := outlook.ValidateEventDraft(valid); err != nil {
			return "", fmt.Errorf("valid event rejected: %w", err)
		}
		return fmt.Sprintf("%d invalid events rejected, valid accepted", len(cases)), nil
	})

	r.check(section, "create_event_draft visible via read_event and list_events", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			start := r.now.Add(24 * time.Hour)
			end := start.Add(45 * time.Minute)
			opts := outlook.CreateEventDraftOptions{
				Subject:   "Analyze Draft Event",
				Start:     start.Format(time.RFC3339),
				End:       end.Format(time.RFC3339),
				Location:  "Room 42",
				Body:      "Draft created by analyzer.",
				Attendees: []string{"dana.whitfield@contoso.com"},
			}
			if _, err := svc.CreateEventDraft(ctx, outlook.CreateEventDraftOptions{Subject: "bad"}); err == nil {
				return fmt.Errorf("invalid event draft returned nil error")
			} else if err := expectCode(err, outlook.CodeInvalidArgument); err != nil {
				return fmt.Errorf("invalid event draft: %w", err)
			}
			id, err := svc.CreateEventDraft(ctx, opts)
			if err != nil {
				return fmt.Errorf("CreateEventDraft: %w", err)
			}
			if id == "" {
				return fmt.Errorf("CreateEventDraft returned empty id")
			}
			detail, err := svc.ReadEvent(ctx, id)
			if err != nil {
				return fmt.Errorf("ReadEvent %s: %w", id, err)
			}
			if detail.Subject != opts.Subject || detail.Body != opts.Body || detail.Location != opts.Location {
				return fmt.Errorf("event detail mismatch: %+v", detail)
			}
			if len(detail.Attendees) != 1 || detail.Attendees[0].Address != "dana.whitfield@contoso.com" {
				return fmt.Errorf("event attendees = %+v", detail.Attendees)
			}
			events, err := svc.ListEvents(ctx, outlook.ListEventsOptions{DaysAhead: 7, Limit: 50})
			if err != nil {
				return fmt.Errorf("ListEvents: %w", err)
			}
			found := false
			for _, ev := range events {
				if ev.EntryID == id {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("new event %s not in list_events", id)
			}
			out = fmt.Sprintf("%s created and listed", id)
			return nil
		})
		return out, err
	})

	r.check(section, "respond_meeting confirm required then updates status", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			if err := expectCode(svc.RespondMeeting(ctx, outlook.RespondMeetingOptions{EntryID: "ev-003", Response: "accept", Confirm: false}), outlook.CodeConfirmRequired); err != nil {
				return fmt.Errorf("unconfirmed respond: %w", err)
			}
			if err := expectCode(svc.RespondMeeting(ctx, outlook.RespondMeetingOptions{EntryID: "ev-003", Response: "maybe", Confirm: true}), outlook.CodeInvalidArgument); err != nil {
				return fmt.Errorf("invalid response: %w", err)
			}
			if err := svc.RespondMeeting(ctx, outlook.RespondMeetingOptions{EntryID: "ev-003", Response: "accept", SendResponse: false, Confirm: true}); err != nil {
				return fmt.Errorf("RespondMeeting accept: %w", err)
			}
			detail, err := svc.ReadEvent(ctx, "ev-003")
			if err != nil {
				return fmt.Errorf("ReadEvent: %w", err)
			}
			if detail.ResponseStatus != "accepted" {
				return fmt.Errorf("response_status = %q, want accepted", detail.ResponseStatus)
			}
			if err := svc.RespondMeeting(ctx, outlook.RespondMeetingOptions{EntryID: "ev-003", Response: "decline", Confirm: true}); err != nil {
				return fmt.Errorf("RespondMeeting decline: %w", err)
			}
			detail, err = svc.ReadEvent(ctx, "ev-003")
			if err != nil {
				return fmt.Errorf("ReadEvent after decline: %w", err)
			}
			if detail.ResponseStatus != "declined" {
				return fmt.Errorf("response_status = %q, want declined", detail.ResponseStatus)
			}
			if err := svc.RespondMeeting(ctx, outlook.RespondMeetingOptions{EntryID: "ev-003", Response: "tentative", Confirm: true}); err != nil {
				return fmt.Errorf("RespondMeeting tentative: %w", err)
			}
			detail, err = svc.ReadEvent(ctx, "ev-003")
			if err != nil {
				return fmt.Errorf("ReadEvent after tentative: %w", err)
			}
			if detail.ResponseStatus != "tentative" {
				return fmt.Errorf("response_status = %q, want tentative", detail.ResponseStatus)
			}
			if err := expectCode(svc.RespondMeeting(ctx, outlook.RespondMeetingOptions{EntryID: "ev-missing", Response: "accept", Confirm: true}), outlook.CodeNotFound); err != nil {
				return fmt.Errorf("respond missing event: %w", err)
			}
			out = "confirm required; accept/decline/tentative update response_status"
			return nil
		})
		return out, err
	})

	r.check(section, "send_event_invites guardrails", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			start := r.now.Add(24 * time.Hour)
			id, err := svc.CreateEventDraft(ctx, outlook.CreateEventDraftOptions{
				Subject:   "Invite blocked",
				Start:     start.Format(time.RFC3339),
				End:       start.Add(30 * time.Minute).Format(time.RFC3339),
				Attendees: []string{"dana.whitfield@contoso.com"},
			})
			if err != nil {
				return fmt.Errorf("CreateEventDraft: %w", err)
			}
			if err := expectCode(svc.SendEventInvites(ctx, id, false), outlook.CodeConfirmRequired); err != nil {
				return fmt.Errorf("unconfirmed invites: %w", err)
			}
			if err := expectCode(svc.SendEventInvites(ctx, id, true), outlook.CodeAllowSendOff); err != nil {
				return fmt.Errorf("invites with allowSend=false: %w", err)
			}
			out = "confirm required; allowSend=false returns ALLOW_SEND_DISABLED"
			return nil
		})
		if err != nil {
			return "", err
		}
		err = withService(ctx, r.now, true, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			start := r.now.Add(24 * time.Hour)
			id, err := svc.CreateEventDraft(ctx, outlook.CreateEventDraftOptions{
				Subject:   "Invite allowed",
				Start:     start.Format(time.RFC3339),
				End:       start.Add(30 * time.Minute).Format(time.RFC3339),
				Attendees: []string{"dana.whitfield@contoso.com"},
			})
			if err != nil {
				return fmt.Errorf("CreateEventDraft: %w", err)
			}
			if err := expectCode(svc.SendEventInvites(ctx, id, false), outlook.CodeConfirmRequired); err != nil {
				return fmt.Errorf("unconfirmed invites (allowSend=true): %w", err)
			}
			if err := svc.SendEventInvites(ctx, id, true); err != nil {
				return fmt.Errorf("SendEventInvites confirm (allowSend=true): %w", err)
			}
			return nil
		})
		if err == nil {
			out += "; with allowSend=true confirm sends invites"
		}
		return out, err
	})
}

func (r *runner) contactsRulesChecks() {
	const section = "service.contacts.rules"

	r.check(section, "search_contacts query matches", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			res, err := svc.SearchContacts(ctx, "Dana", 20)
			if err != nil {
				return fmt.Errorf("SearchContacts: %w", err)
			}
			if len(res) == 0 {
				return fmt.Errorf("SearchContacts Dana returned no matches")
			}
			for _, c := range res {
				hay := strings.ToLower(c.Name + " " + c.Email)
				if !strings.Contains(hay, "dana") {
					return fmt.Errorf("result %q does not match query", c.Name)
				}
				if c.EntryID == "" || c.Email == "" {
					return fmt.Errorf("contact missing id/email: %+v", c)
				}
			}
			byEmail, err := svc.SearchContacts(ctx, "whitfield@contoso.com", 20)
			if err != nil {
				return fmt.Errorf("SearchContacts email: %w", err)
			}
			if len(byEmail) == 0 {
				return fmt.Errorf("email search returned no matches")
			}
			if err := expectCode(func() error {
				_, err := svc.SearchContacts(ctx, "  ", 20)
				return err
			}(), outlook.CodeInvalidArgument); err != nil {
				return fmt.Errorf("blank contact query: %w", err)
			}
			none, err := svc.SearchContacts(ctx, "zzzz-nobody-xyz", 20)
			if err != nil {
				return fmt.Errorf("SearchContacts no-match: %w", err)
			}
			if len(none) != 0 {
				return fmt.Errorf("no-match query returned %d contacts", len(none))
			}
			out = fmt.Sprintf("Dana query -> %d matches; no-match -> 0", len(res))
			return nil
		})
		return out, err
	})

	r.check(section, "get_contact_details matches search result", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			res, err := svc.SearchContacts(ctx, "Dana", 20)
			if err != nil || len(res) == 0 {
				return fmt.Errorf("SearchContacts: %v (%d results)", err, len(res))
			}
			ct, err := svc.GetContactDetails(ctx, res[0].EntryID)
			if err != nil {
				return fmt.Errorf("GetContactDetails: %w", err)
			}
			if ct.EntryID != res[0].EntryID || ct.Name != res[0].Name || ct.Email != res[0].Email {
				return fmt.Errorf("details %+v do not match search result %+v", ct, res[0])
			}
			if ct.JobTitle == "" || ct.Department == "" || ct.CompanyName == "" {
				return fmt.Errorf("details missing fields: %+v", ct)
			}
			if err := expectCode(func() error {
				_, err := svc.GetContactDetails(ctx, "contact-missing")
				return err
			}(), outlook.CodeNotFound); err != nil {
				return err
			}
			out = fmt.Sprintf("%s — %s at %s", ct.Name, ct.JobTitle, ct.CompanyName)
			return nil
		})
		return out, err
	})

	r.check(section, "list_rules non-empty", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			rules, err := svc.ListRules(ctx)
			if err != nil {
				return fmt.Errorf("ListRules: %w", err)
			}
			if len(rules) == 0 {
				return fmt.Errorf("ListRules returned no rules")
			}
			seen := map[string]bool{}
			for _, rule := range rules {
				if rule.ID == "" || rule.DisplayName == "" {
					return fmt.Errorf("rule missing id/name: %+v", rule)
				}
				if seen[rule.ID] {
					return fmt.Errorf("duplicate rule id %s", rule.ID)
				}
				seen[rule.ID] = true
			}
			out = fmt.Sprintf("%d rules, first=%s", len(rules), rules[0].DisplayName)
			return nil
		})
		return out, err
	})

	r.check(section, "create_rule confirm required then creates", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			before, err := svc.ListRules(ctx)
			if err != nil {
				return fmt.Errorf("ListRules: %w", err)
			}
			opts := outlook.CreateRuleOptions{
				Name:       "Analyze rule",
				Sequence:   4,
				Conditions: map[string]any{"subjectContains": []any{"analyze"}},
				Actions:    map[string]any{"markAsRead": true},
				Confirm:    false,
			}
			if _, err := svc.CreateRule(ctx, opts); err == nil {
				return fmt.Errorf("unconfirmed create rule returned nil error")
			} else if err := expectCode(err, outlook.CodeConfirmRequired); err != nil {
				return fmt.Errorf("unconfirmed create rule: %w", err)
			}
			opts.Confirm = true
			id, err := svc.CreateRule(ctx, opts)
			if err != nil {
				return fmt.Errorf("CreateRule: %w", err)
			}
			if id == "" {
				return fmt.Errorf("CreateRule returned empty id")
			}
			after, err := svc.ListRules(ctx)
			if err != nil {
				return fmt.Errorf("ListRules after: %w", err)
			}
			if len(after) != len(before)+1 {
				return fmt.Errorf("rules %d -> %d, want +1", len(before), len(after))
			}
			found := false
			for _, rule := range after {
				if rule.ID == id {
					found = true
					if rule.DisplayName != "Analyze rule" || !rule.IsEnabled || rule.Sequence != 4 {
						return fmt.Errorf("created rule mismatch: %+v", rule)
					}
				}
			}
			if !found {
				return fmt.Errorf("created rule %s not listed", id)
			}
			if _, err := svc.CreateRule(ctx, outlook.CreateRuleOptions{Name: " ", Confirm: true}); err == nil {
				return fmt.Errorf("create rule missing name returned nil error")
			} else if err := expectCode(err, outlook.CodeInvalidArgument); err != nil {
				return fmt.Errorf("create rule missing name: %w", err)
			}
			out = fmt.Sprintf("%s created, rules %d -> %d", id, len(before), len(after))
			return nil
		})
		return out, err
	})

	r.check(section, "toggle_rule confirm required and flips enabled", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			rules, err := svc.ListRules(ctx)
			if err != nil || len(rules) == 0 {
				return fmt.Errorf("ListRules: %v (%d rules)", err, len(rules))
			}
			target := rules[0]
			if err := expectCode(svc.ToggleRule(ctx, target.ID, !target.IsEnabled, false), outlook.CodeConfirmRequired); err != nil {
				return fmt.Errorf("unconfirmed toggle: %w", err)
			}
			if err := svc.ToggleRule(ctx, target.ID, false, true); err != nil {
				return fmt.Errorf("ToggleRule disable: %w", err)
			}
			rules, err = svc.ListRules(ctx)
			if err != nil {
				return fmt.Errorf("ListRules after disable: %w", err)
			}
			if got := ruleEnabled(rules, target.ID); got == nil || *got {
				return fmt.Errorf("rule %s should be disabled", target.ID)
			}
			if err := svc.ToggleRule(ctx, target.ID, true, true); err != nil {
				return fmt.Errorf("ToggleRule enable: %w", err)
			}
			rules, err = svc.ListRules(ctx)
			if err != nil {
				return fmt.Errorf("ListRules after enable: %w", err)
			}
			if got := ruleEnabled(rules, target.ID); got == nil || !*got {
				return fmt.Errorf("rule %s should be enabled", target.ID)
			}
			if err := expectCode(svc.ToggleRule(ctx, "rule-missing", true, true), outlook.CodeNotFound); err != nil {
				return err
			}
			out = fmt.Sprintf("%s disabled -> enabled", target.ID)
			return nil
		})
		return out, err
	})

	r.check(section, "delete_rule confirm required then removes", func(ctx context.Context) (string, error) {
		var out string
		err := withService(ctx, r.now, false, r.seed, func(ctx context.Context, svc *outlook.MCPService) error {
			id, err := svc.CreateRule(ctx, outlook.CreateRuleOptions{
				Name:       "Temporary rule",
				Sequence:   5,
				Conditions: map[string]any{},
				Actions:    map[string]any{},
				Confirm:    true,
			})
			if err != nil {
				return fmt.Errorf("CreateRule: %w", err)
			}
			if err := expectCode(svc.DeleteRule(ctx, id, false), outlook.CodeConfirmRequired); err != nil {
				return fmt.Errorf("unconfirmed delete: %w", err)
			}
			if err := svc.DeleteRule(ctx, id, true); err != nil {
				return fmt.Errorf("DeleteRule: %w", err)
			}
			rules, err := svc.ListRules(ctx)
			if err != nil {
				return fmt.Errorf("ListRules after delete: %w", err)
			}
			for _, rule := range rules {
				if rule.ID == id {
					return fmt.Errorf("rule %s still listed after delete", id)
				}
			}
			if err := expectCode(svc.DeleteRule(ctx, id, true), outlook.CodeNotFound); err != nil {
				return err
			}
			out = fmt.Sprintf("%s created then deleted", id)
			return nil
		})
		return out, err
	})
}

func ruleEnabled(rules []outlook.Rule, id string) *bool {
	for _, rule := range rules {
		if rule.ID == id {
			v := rule.IsEnabled
			return &v
		}
	}
	return nil
}
