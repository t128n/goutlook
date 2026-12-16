package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"goutlook/internal/msoutlook/auth"
)

func makeTestJWT(aud, scp string, expOffsetSec int) string {
	header, _ := json.Marshal(map[string]any{"alg": "none", "typ": "JWT"})
	payload, _ := json.Marshal(map[string]any{
		"aud": aud,
		"scp": scp,
		"exp": time.Now().Unix() + int64(expOffsetSec),
	})
	return base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func setupAPISession(t *testing.T, outlookToken, graphToken string) {
	t.Helper()
	t.Setenv("MSOUTLOOK_MCP_HOME", t.TempDir())
	auth.ClearTokenCache()
	local := make([]auth.LocalStorageItem, 0)
	if outlookToken != "" {
		local = append(local, auth.LocalStorageItem{
			Name:  "outlook",
			Value: `{"credentialType":"AccessToken","target":"https://outlook.office.com/Mail.ReadWrite","secret":"` + outlookToken + `"}`,
		})
	}
	if graphToken != "" {
		local = append(local, auth.LocalStorageItem{
			Name:  "graph",
			Value: `{"credentialType":"AccessToken","target":"https://graph.microsoft.com/Mail.ReadWrite","secret":"` + graphToken + `"}`,
		})
	}
	state := &auth.SessionState{
		Cookies: []auth.Cookie{},
		Origins: []auth.Origin{{Origin: "https://outlook.cloud.microsoft", LocalStorage: local}},
	}
	if err := auth.WriteSessionState(state); err != nil {
		t.Fatal(err)
	}
}

func TestListMailQueryMappingAndPagination(t *testing.T) {
	setupAPISession(t, makeTestJWT("https://outlook.office.com/", "Mail.ReadWrite", 3600), "")
	oldTransport := http.DefaultTransport
	var captured *http.Request
	http.DefaultTransport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		captured = req
		body := `{"value":[{"id":"m1","subject":"Hi","from":{"emailAddress":{"name":"Alice","address":"a@x.com"}},"toRecipients":[{"emailAddress":{"name":"Bob","address":"b@x.com"}}],"ccRecipients":[],"receivedDateTime":"2026-12-16T10:00:00Z","hasAttachments":true,"isRead":false,"importance":"High","conversationId":"c1"}]}`
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewBufferString(body)), Request: req}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = oldTransport })
	res := ListMail(ListMailOptions{Folder: "inbox", Limit: 1, UnreadOnly: true, SinceISO: "2026-12-01T00:00:00Z", Sort: "oldest"})
	if !res.OK {
		t.Fatalf("res=%+v", res)
	}
	if captured == nil || !strings.HasPrefix(captured.URL.Path, "/api/v2.0/me/mailFolders/inbox/messages") {
		t.Fatalf("request=%v", captured)
	}
	query := captured.URL.RawQuery
	for _, expected := range []string{"%24top=1", "%24orderby=receivedDateTime+asc", "%24filter=isRead+eq+false+and+receivedDateTime+ge+2026-12-01T00%3A00%3A00Z"} {
		if !strings.Contains(query, expected) {
			t.Fatalf("query %q missing %q", query, expected)
		}
	}
	if res.Value["next_cursor"] != "1" {
		t.Fatalf("next_cursor=%v", res.Value["next_cursor"])
	}
	items := res.Value["items"].([]any)
	first := items[0].(map[string]any)
	if first["entry_id"] != "m1" || first["sender_name"] != "Alice" || first["sender_address"] != "a@x.com" || first["has_attachments"] != true || first["is_read"] != false || first["importance"] != "high" || first["conversation_id"] != "c1" {
		t.Fatalf("first=%+v", first)
	}
	to := first["to"].([]string)
	if len(to) != 1 || to[0] != "b@x.com" {
		t.Fatalf("to=%v", to)
	}
}

func TestCreateDraftUsesExchangeRestPascalCase(t *testing.T) {
	setupAPISession(t, makeTestJWT("https://outlook.office.com/", "Mail.ReadWrite", 3600), "")
	oldTransport := http.DefaultTransport
	var capturedBody map[string]any
	var capturedPath string
	http.DefaultTransport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		capturedPath = req.URL.Path
		data, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(data, &capturedBody)
		body := `{"Id":"draft-1"}`
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewBufferString(body)), Request: req}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = oldTransport })
	res := CreateDraft(CreateDraftOptions{To: []string{"a@example.com"}, Cc: []string{}, Bcc: []string{}, Subject: "Test", Body: "Hello", HTML: false})
	if !res.OK || res.Value["entry_id"] != "draft-1" {
		t.Fatalf("res=%+v", res)
	}
	if capturedPath != "/api/v2.0/me/messages" {
		t.Fatalf("path=%s", capturedPath)
	}
	if capturedBody["Subject"] != "Test" || capturedBody["Body"].(map[string]any)["ContentType"] != "Text" {
		t.Fatalf("body=%+v", capturedBody)
	}
	to := capturedBody["ToRecipients"].([]any)
	if to[0].(map[string]any)["EmailAddress"].(map[string]any)["Address"] != "a@example.com" {
		t.Fatalf("to=%+v", to)
	}
}

func TestCreateDraftUsesGraphCamelCase(t *testing.T) {
	setupAPISession(t, "", makeTestJWT("https://graph.microsoft.com", "Mail.ReadWrite", 3600))
	oldTransport := http.DefaultTransport
	var capturedBody map[string]any
	var capturedURL string
	http.DefaultTransport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		capturedURL = req.URL.String()
		data, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(data, &capturedBody)
		body := `{"id":"draft-2"}`
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewBufferString(body)), Request: req}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = oldTransport })
	res := CreateDraft(CreateDraftOptions{To: []string{"a@example.com"}, Subject: "Test", Body: "Hello"})
	if !res.OK || res.Value["entry_id"] != "draft-2" {
		t.Fatalf("res=%+v", res)
	}
	if !strings.HasPrefix(capturedURL, "https://graph.microsoft.com/v1.0/me/messages") {
		t.Fatalf("url=%s", capturedURL)
	}
	if capturedBody["subject"] != "Test" || capturedBody["toRecipients"] == nil {
		t.Fatalf("body=%+v", capturedBody)
	}
}

func TestListRulesSchemaError(t *testing.T) {
	setupAPISession(t, makeTestJWT("https://outlook.office.com/", "Mail.ReadWrite", 3600), "")
	oldTransport := http.DefaultTransport
	http.DefaultTransport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewBufferString(`{"notValue":[]}`)), Request: req}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = oldTransport })
	res := ListRules()
	if res.OK || res.Err.Code != "API_SCHEMA_CHANGED" || !strings.Contains(res.Err.Message, "GET /me/mailFolders/inbox/messageRules") {
		t.Fatalf("res=%+v", res)
	}
}

func TestListFoldersRecursesToMaxDepthAndMapsExchangeFields(t *testing.T) {
	setupAPISession(t, makeTestJWT("https://outlook.office.com/", "Mail.ReadWrite", 3600), "")
	oldTransport := http.DefaultTransport
	var paths []string
	http.DefaultTransport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		paths = append(paths, req.URL.Path)
		var body string
		switch req.URL.Path {
		case "/api/v2.0/me/mailFolders":
			body = `{"value":[{"Id":"inbox","DisplayName":"Inbox","ParentFolderId":null,"UnreadItemCount":2,"TotalItemCount":5}]}`
		case "/api/v2.0/me/mailFolders/inbox/childFolders":
			body = `{"value":[{"Id":"work","DisplayName":"Work","ParentFolderId":"inbox","UnreadItemCount":1,"TotalItemCount":3},{"Id":"empty","DisplayName":"Empty","ParentFolderId":"inbox","UnreadItemCount":0,"TotalItemCount":0}]}`
		case "/api/v2.0/me/mailFolders/work/childFolders":
			body = `{"value":[{"Id":"projects","DisplayName":"Projects","ParentFolderId":"work","UnreadItemCount":0,"TotalItemCount":1}]}`
		case "/api/v2.0/me/mailFolders/empty/childFolders":
			body = `{"value":[]}`
		case "/api/v2.0/me/mailFolders/projects/childFolders":
			t.Errorf("projects children fetched at max depth")
			body = `{"value":[]}`
		default:
			t.Errorf("unexpected path %s", req.URL.Path)
			body = `{"value":[]}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewBufferString(body)), Request: req}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = oldTransport })

	res := ListFolders(3)
	if !res.OK {
		t.Fatalf("ListFolders(3) failed: %+v", res.Err)
	}
	if len(res.Value) != 4 {
		t.Fatalf("got %d folders, want 4: %+v", len(res.Value), res.Value)
	}
	wantIDs := []string{"inbox", "work", "projects", "empty"}
	wantNames := []string{"Inbox", "Work", "Projects", "Empty"}
	wantParents := []string{"", "inbox", "work", "inbox"}
	for i, raw := range res.Value {
		f := raw.(map[string]any)
		if f["id"] != wantIDs[i] || f["name"] != wantNames[i] {
			t.Fatalf("folder %d = %+v, want id=%s name=%s", i, f, wantIDs[i], wantNames[i])
		}
		if got, _ := f["parent_id"].(string); got != wantParents[i] {
			t.Fatalf("folder %s parent_id = %q, want %q", wantIDs[i], got, wantParents[i])
		}
	}
	if inbox := res.Value[0].(map[string]any); inbox["unread_count"] != 2.0 || inbox["total_count"] != 5.0 {
		t.Fatalf("inbox counts = %+v", inbox)
	}

	paths = nil
	res = ListFolders(2)
	if !res.OK || len(res.Value) != 3 {
		t.Fatalf("ListFolders(2) = %+v, err=%+v", res.Value, res.Err)
	}
	for _, p := range paths {
		if p == "/api/v2.0/me/mailFolders/work/childFolders" {
			t.Fatalf("ListFolders(2) fetched grandchildren at %s", p)
		}
	}

	paths = nil
	res = ListFolders(1)
	if !res.OK || len(res.Value) != 1 || res.Value[0].(map[string]any)["id"] != "inbox" {
		t.Fatalf("ListFolders(1) = %+v, err=%+v", res.Value, res.Err)
	}
	if len(paths) != 1 || paths[0] != "/api/v2.0/me/mailFolders" {
		t.Fatalf("ListFolders(1) paths = %v", paths)
	}
}

func TestListFoldersFollowsNextLinkGraphCase(t *testing.T) {
	setupAPISession(t, "", makeTestJWT("https://graph.microsoft.com", "Mail.ReadWrite", 3600))
	oldTransport := http.DefaultTransport
	var paths []string
	http.DefaultTransport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		paths = append(paths, req.URL.Path)
		var body string
		switch {
		case req.URL.Path == "/v1.0/me/mailFolders" && req.URL.Query().Get("$skiptoken") == "":
			body = `{"value":[{"id":"inbox","displayName":"Inbox","parentFolderId":null,"unreadItemCount":1,"totalItemCount":4}],"@odata.nextLink":"https://graph.microsoft.com/v1.0/me/mailFolders?$skiptoken=page2"}`
		case req.URL.Path == "/v1.0/me/mailFolders" && req.URL.Query().Get("$skiptoken") == "page2":
			body = `{"value":[{"id":"archive","displayName":"Archive","parentFolderId":null,"unreadItemCount":0,"totalItemCount":2}]}`
		case strings.HasSuffix(req.URL.Path, "/childFolders"):
			body = `{"value":[]}`
		default:
			t.Errorf("unexpected request %s", req.URL.String())
			body = `{"value":[]}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewBufferString(body)), Request: req}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = oldTransport })

	res := ListFolders(1)
	if !res.OK {
		t.Fatalf("ListFolders failed: %+v", res.Err)
	}
	if len(res.Value) != 2 {
		t.Fatalf("folders = %+v, want 2", res.Value)
	}
	first, second := res.Value[0].(map[string]any), res.Value[1].(map[string]any)
	if first["id"] != "inbox" || first["unread_count"] != 1.0 || second["id"] != "archive" || second["total_count"] != 2.0 {
		t.Fatalf("folders = %+v %+v", first, second)
	}
	if _, ok := first["parent_id"]; ok {
		t.Fatalf("root parent_id should be omitted: %+v", first)
	}
	foundNext := false
	for _, p := range paths {
		if p == "/v1.0/me/mailFolders" {
			foundNext = true
		}
	}
	if !foundNext || len(paths) < 2 {
		t.Fatalf("paths = %v", paths)
	}
}
