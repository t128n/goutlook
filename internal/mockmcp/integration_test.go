package mockmcp

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"goutlook/internal/mcp"
)

var expectedToolNames = []string{
	"outlook_login", "outlook_status",
	"list_folders", "list_mail", "read_mail", "search_mail", "download_attachment",
	"create_draft", "send_draft", "reply_mail", "move_mail", "mark_read", "flag_mail",
	"health_check", "guardrails_status", "whoami",
	"list_events", "read_event", "find_freeslots", "find_freeslots_multi",
	"create_event_draft", "send_event_invites", "respond_meeting",
	"list_rules", "create_rule", "toggle_rule", "delete_rule",
	"search_contacts", "get_contact_details",
}

func TestCatalogAndProtocol(t *testing.T) {
	s := newFixedServer(Options{Seed: 42})
	client := newTestClient(t, s)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	info, err := client.Initialize(ctx)
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if info.Name != "msoutlook-mcp" || info.Version != "0.3.1" || info.ProtocolVersion != "2025-06-18" {
		t.Fatalf("info=%+v", info)
	}
	info2, err := client.Initialize(ctx)
	if err != nil || *info2 != *info {
		t.Fatalf("second Initialize: %+v %v", info2, err)
	}
	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools) != 29 {
		t.Fatalf("tools=%d want 29", len(tools))
	}
	byName := map[string]mcp.Tool{}
	for i, tool := range tools {
		if tool.Name != expectedToolNames[i] {
			t.Fatalf("tool order[%d]=%s want %s", i, tool.Name, expectedToolNames[i])
		}
		if strings.TrimSpace(tool.Description) == "" {
			t.Fatalf("tool %s has empty description", tool.Name)
		}
		schema := asMap(tool.InputSchema)
		if schema["type"] != "object" {
			t.Fatalf("tool %s schema type=%v", tool.Name, schema["type"])
		}
		if _, ok := schema["properties"].(map[string]any); !ok {
			t.Fatalf("tool %s schema missing properties", tool.Name)
		}
		if _, ok := schema["required"].([]any); !ok {
			t.Fatalf("tool %s schema missing required array", tool.Name)
		}
		byName[tool.Name] = tool
	}
	if got := s.ToolNames(); len(got) != 29 || got[0] != "outlook_login" {
		t.Fatalf("ToolNames=%v", got)
	}
	if got := s.Snapshot(); num(got["mail_count"]) != 17 || num(got["contact_count"]) != 8 || num(got["rule_count"]) != 3 {
		t.Fatalf("snapshot=%v", got)
	}

	listMailProps := asMap(asMap(byName["list_mail"].InputSchema)["properties"])
	limitProp := asMap(listMailProps["limit"])
	if num(limitProp["default"]) != 20 || num(limitProp["minimum"]) != 1 || num(limitProp["maximum"]) != 100 {
		t.Fatalf("list_mail limit schema=%v", limitProp)
	}
	readMailReq := asStrings(asMap(byName["read_mail"].InputSchema)["required"])
	if len(readMailReq) != 1 || readMailReq[0] != "entry_id" {
		t.Fatalf("read_mail required=%v", readMailReq)
	}
	createRuleReq := asStrings(asMap(byName["create_rule"].InputSchema)["required"])
	if strings.Join(createRuleReq, ",") != "name,conditions,actions" {
		t.Fatalf("create_rule required=%v", createRuleReq)
	}

	// Raw protocol checks over a fresh in-process transport.
	tr := s.NewClientTransport()
	defer tr.Close()
	br := bufio.NewReader(tr)
	rawWrite := func(line string) {
		t.Helper()
		if _, err := tr.Write([]byte(line + "\n")); err != nil {
			t.Fatalf("raw write: %v", err)
		}
	}
	rawRead := func() map[string]any {
		t.Helper()
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("raw read: %v", err)
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(line), &out); err != nil {
			t.Fatalf("raw response %q: %v", line, err)
		}
		return out
	}

	// Supported older protocol version is echoed; unsupported picks latest.
	rawWrite(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`)
	resp := rawRead()
	if asMap(resp["result"])["protocolVersion"] != "2024-11-05" {
		t.Fatalf("init resp=%v", resp)
	}
	rawWrite(`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)
	resp = rawRead()
	if asMap(resp["result"])["protocolVersion"] != "2025-11-25" {
		t.Fatalf("init latest resp=%v", resp)
	}
	// Notifications are ignored (no response written).
	rawWrite(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	rawWrite(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`)
	// Malformed lines are ignored.
	rawWrite(`{not json`)
	rawWrite(`[]`)
	rawWrite(`{"jsonrpc":"2.0","no_method":true}`)

	// String ids are echoed verbatim.
	rawWrite(`{"jsonrpc":"2.0","id":"req-abc","method":"ping"}`)
	resp = rawRead()
	if resp["id"] != "req-abc" {
		t.Fatalf("ping id=%v", resp["id"])
	}
	if result, ok := resp["result"].(map[string]any); !ok || len(result) != 0 {
		t.Fatalf("ping result=%v", resp)
	}
	// Unknown method -> -32601.
	rawWrite(`{"jsonrpc":"2.0","id":42,"method":"bogus/method"}`)
	resp = rawRead()
	errObj := asMap(resp["error"])
	if num(errObj["code"]) != -32601 || errObj["message"] != "Method not found" {
		t.Fatalf("unknown method resp=%v", resp)
	}
	// tools/call argument validation -> -32602.
	rawWrite(`{"jsonrpc":"2.0","id":43,"method":"tools/call","params":{"arguments":{}}}`)
	resp = rawRead()
	if num(asMap(resp["error"])["code"]) != -32602 {
		t.Fatalf("missing name resp=%v", resp)
	}
	rawWrite(`{"jsonrpc":"2.0","id":44,"method":"tools/call","params":{"name":"whoami","arguments":"nope"}}`)
	resp = rawRead()
	if num(asMap(resp["error"])["code"]) != -32602 {
		t.Fatalf("bad arguments resp=%v", resp)
	}
	// resources/list smoke check.
	rawWrite(`{"jsonrpc":"2.0","id":45,"method":"resources/list"}`)
	resp = rawRead()
	resources, _ := asMap(resp["result"])["resources"].([]any)
	if len(resources) != 1 {
		t.Fatalf("resources resp=%v", resp)
	}
}

func TestAuthHealthAndMeta(t *testing.T) {
	s := newFixedServer(Options{})
	c := newTestClient(t, s)

	profile := callMap(t, c, "whoami", map[string]any{})
	if profile["display_name"] != "Avery Chen" || profile["email"] != "avery.chen@contoso.com" ||
		num(profile["inbox_unread"]) != 4 || num(profile["inbox_total"]) != 8 {
		t.Fatalf("whoami=%v", profile)
	}
	status := callMap(t, c, "outlook_status", map[string]any{})
	if status["has_session"] != true || status["outlook_token"] != true || status["graph_token"] != true ||
		status["substrate_token"] != false || status["status"] != "AUTHENTICATED" {
		t.Fatalf("status=%v", status)
	}
	if _, err := time.Parse(time.RFC3339, status["outlook_expiry"].(string)); err != nil {
		t.Fatalf("outlook_expiry invalid: %v", err)
	}
	health := callMap(t, c, "health_check", map[string]any{})
	if health["status"] != "OK" || health["version"] != "0.3.1" || health["platform"] == "" ||
		health["session_present"] != true || health["token_valid"] != true {
		t.Fatalf("health=%v", health)
	}
	guard := asMap(health["guardrails"])
	if guard["allow_send_direct"] != false || guard["policy"] == "" {
		t.Fatalf("health guardrails=%v", guard)
	}
	gs := callMap(t, c, "guardrails_status", map[string]any{})
	if gs["allow_send_direct"] != false || gs["policy"] == "" {
		t.Fatalf("guardrails=%v", gs)
	}
	login := callMap(t, c, "outlook_login", map[string]any{})
	if login["status"] != "ALREADY_AUTHENTICATED" || login["message"] == "" {
		t.Fatalf("login=%v", login)
	}
	login = callMap(t, c, "outlook_login", map[string]any{"force": true})
	if login["status"] != "SUCCESS" {
		t.Fatalf("force login=%v", login)
	}
	expectErrCode(t, c, "outlook_login", map[string]any{"force": "maybe"}, "INVALID_ARGUMENT")

	s2 := newFixedServer(Options{AllowSend: true})
	c2 := newTestClient(t, s2)
	health2 := callMap(t, c2, "health_check", map[string]any{})
	if asMap(health2["guardrails"])["allow_send_direct"] != true {
		t.Fatalf("health2=%v", health2)
	}
	gs2 := callMap(t, c2, "guardrails_status", map[string]any{})
	if gs2["allow_send_direct"] != true {
		t.Fatalf("guardrails2=%v", gs2)
	}
}

func TestFoldersAndMailRead(t *testing.T) {
	s := newFixedServer(Options{})
	c := newTestClient(t, s)

	folders := callArr(t, c, "list_folders", map[string]any{})
	if len(folders) != 8 {
		t.Fatalf("folders=%d want 8", len(folders))
	}
	byName := map[string]map[string]any{}
	for _, raw := range folders {
		f := asMap(raw)
		name, _ := f["name"].(string)
		byName[name] = f
		for _, key := range []string{"id", "name", "parent_id", "unread_count", "total_count"} {
			if _, ok := f[key]; !ok {
				t.Fatalf("folder %v missing %s", f, key)
			}
		}
	}
	if num(byName["Inbox"]["unread_count"]) != 4 || num(byName["Inbox"]["total_count"]) != 8 {
		t.Fatalf("Inbox=%v", byName["Inbox"])
	}
	if num(byName["Work"]["unread_count"]) != 1 || num(byName["Work"]["total_count"]) != 2 {
		t.Fatalf("Work=%v", byName["Work"])
	}
	if byName["Projects"]["parent_id"] != folderWorkID || num(byName["Projects"]["total_count"]) != 1 || num(byName["Projects"]["unread_count"]) != 1 {
		t.Fatalf("Projects=%v", byName["Projects"])
	}
	if num(byName["Drafts"]["total_count"]) != 1 || num(byName["Sent Items"]["total_count"]) != 2 || num(byName["Archive"]["total_count"]) != 2 || num(byName["Receipts"]["total_count"]) != 1 {
		t.Fatalf("folder counts=%v", byName)
	}
	shallow := callArr(t, c, "list_folders", map[string]any{"max_depth": 1})
	if len(shallow) != 7 {
		t.Fatalf("max_depth=1 folders=%d want 7", len(shallow))
	}
	expectErrCode(t, c, "list_folders", map[string]any{"max_depth": 0}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "list_folders", map[string]any{"max_depth": 7}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "list_folders", map[string]any{"max_depth": 1.5}, "INVALID_ARGUMENT")
	callArr(t, c, "list_folders", map[string]any{"max_depth": 6, "mailbox": "avery.chen@contoso.com"})

	inbox := callMap(t, c, "list_mail", map[string]any{})
	if inbox["folder"] != "inbox" || num(inbox["count"]) != 8 || inbox["truncated"] != false {
		t.Fatalf("list_mail default=%v", inbox)
	}
	if _, hasNext := inbox["next_cursor"]; hasNext {
		t.Fatalf("default inbox should not be truncated: %v", inbox)
	}
	items := asMaps(inbox["items"])
	if len(items) != 8 {
		t.Fatalf("inbox items=%d", len(items))
	}
	if items[0]["entry_id"] != "m-001" || items[7]["entry_id"] != "m-008" {
		t.Fatalf("default sort order first=%v last=%v", items[0]["entry_id"], items[7]["entry_id"])
	}
	for _, it := range items {
		for _, key := range []string{"entry_id", "subject", "sender_name", "sender_address", "to", "cc", "received_time", "has_attachments", "is_read", "importance", "conversation_id"} {
			if _, ok := it[key]; !ok {
				t.Fatalf("summary missing %s: %v", key, it)
			}
		}
		if _, hasBody := it["body"]; hasBody {
			t.Fatalf("summary should never include body: %v", it)
		}
	}
	coverage := asMap(inbox["coverage"])
	if coverage["newest_received"] == nil || coverage["oldest_received"] == nil {
		t.Fatalf("coverage=%v", coverage)
	}

	for _, folder := range []string{"Inbox", "inbox", "folder-inbox"} {
		res := callMap(t, c, "list_mail", map[string]any{"folder": folder})
		if num(res["count"]) != 8 || res["folder"] != folder {
			t.Fatalf("folder %s result=%v", folder, res)
		}
	}
	sent := callMap(t, c, "list_mail", map[string]any{"folder": "sent"})
	if num(sent["count"]) != 2 {
		t.Fatalf("sent=%v", sent)
	}
	for _, raw := range asMaps(sent["items"]) {
		if raw["sender_address"] != userEmail {
			t.Fatalf("sent item sender=%v", raw)
		}
	}
	if got := callMap(t, c, "list_mail", map[string]any{"folder": "drafts"}); num(got["count"]) != 1 {
		t.Fatalf("drafts=%v", got)
	}
	if got := callMap(t, c, "list_mail", map[string]any{"folder": "Work"}); num(got["count"]) != 2 {
		t.Fatalf("work=%v", got)
	}
	if got := callMap(t, c, "list_mail", map[string]any{"folder": "Work/Projects"}); num(got["count"]) != 1 {
		t.Fatalf("projects path=%v", got)
	} else if asMaps(got["items"])[0]["entry_id"] != "m-017" {
		t.Fatalf("projects item=%v", got)
	}
	expectErrCode(t, c, "list_mail", map[string]any{"folder": "NoSuchFolder"}, "NOT_FOUND")
	expectErrCode(t, c, "list_mail", map[string]any{"limit": 0}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "list_mail", map[string]any{"limit": 101}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "list_mail", map[string]any{"sort": "random"}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "list_mail", map[string]any{"cursor": "abc"}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "list_mail", map[string]any{"since_iso": "nope"}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "list_mail", map[string]any{"unread_only": "maybe"}, "INVALID_ARGUMENT")

	unread := callMap(t, c, "list_mail", map[string]any{"unread_only": true})
	if num(unread["count"]) != 4 {
		t.Fatalf("unread count=%v", unread)
	}
	for _, raw := range asMaps(unread["items"]) {
		if raw["is_read"] != false {
			t.Fatalf("unread item marked read: %v", raw)
		}
	}
	since := formatTime(fixedNow.Add(-3 * time.Hour))
	sinceRes := callMap(t, c, "list_mail", map[string]any{"since_iso": since})
	if num(sinceRes["count"]) != 2 {
		t.Fatalf("since result=%v", sinceRes)
	}
	oldest := callMap(t, c, "list_mail", map[string]any{"sort": "oldest"})
	oldestItems := asMaps(oldest["items"])
	if oldestItems[0]["entry_id"] != "m-008" || oldestItems[7]["entry_id"] != "m-001" {
		t.Fatalf("oldest sort first=%v last=%v", oldestItems[0]["entry_id"], oldestItems[7]["entry_id"])
	}

	// Pagination completeness over numeric skip cursor.
	var collected []string
	cursor := ""
	for page := 0; page < 10; page++ {
		args := map[string]any{"limit": 2}
		if cursor != "" {
			args["cursor"] = cursor
		}
		res := callMap(t, c, "list_mail", args)
		pageItems := asMaps(res["items"])
		if num(res["count"]) != len(pageItems) || len(pageItems) > 2 {
			t.Fatalf("bad page=%v", res)
		}
		for _, it := range pageItems {
			collected = append(collected, it["entry_id"].(string))
		}
		if res["truncated"] == true {
			next, _ := res["next_cursor"].(string)
			if next == "" {
				t.Fatalf("truncated without next_cursor: %v", res)
			}
			cursor = next
			continue
		}
		if _, has := res["next_cursor"]; has {
			t.Fatalf("non-truncated page has cursor: %v", res)
		}
		break
	}
	if len(collected) != 8 {
		t.Fatalf("pagination collected=%d items: %v", len(collected), collected)
	}
	for i, it := range items {
		if collected[i] != it["entry_id"] {
			t.Fatalf("pagination order mismatch at %d: %v", i, collected)
		}
	}
	cursorRes := callMap(t, c, "list_mail", map[string]any{"cursor": "5"})
	if num(cursorRes["count"]) != 3 || cursorRes["truncated"] != false {
		t.Fatalf("cursor=5 res=%v", cursorRes)
	}

	// Search across folders / folder-scoped / pagination.
	search := callMap(t, c, "search_mail", map[string]any{"query": "budget"})
	if search["query"] != "budget" || num(search["count"]) < 3 || search["truncated"] != false {
		t.Fatalf("search budget=%v", search)
	}
	found := map[string]bool{}
	for _, it := range asMaps(search["items"]) {
		found[it["entry_id"].(string)] = true
	}
	if !found["m-001"] || !found["m-009"] || !found["m-006"] {
		t.Fatalf("search budget missing expected items: %v", found)
	}
	scoped := callMap(t, c, "search_mail", map[string]any{"query": "vendor", "folder": "Work"})
	if num(scoped["count"]) != 2 {
		t.Fatalf("search Work vendor=%v", scoped)
	}
	wrongScope := callMap(t, c, "search_mail", map[string]any{"query": "invoice", "folder": "Archive"})
	if num(wrongScope["count"]) != 0 || len(asMaps(wrongScope["items"])) != 0 {
		t.Fatalf("search Archive invoice=%v", wrongScope)
	}
	var searchPaged []string
	cursor = ""
	for i := 0; i < 10; i++ {
		args := map[string]any{"query": "a", "limit": 2}
		if cursor != "" {
			args["cursor"] = cursor
		}
		res := callMap(t, c, "search_mail", args)
		for _, it := range asMaps(res["items"]) {
			searchPaged = append(searchPaged, it["entry_id"].(string))
		}
		if res["truncated"] == true {
			cursor, _ = res["next_cursor"].(string)
			continue
		}
		break
	}
	allSearch := callMap(t, c, "search_mail", map[string]any{"query": "a", "limit": 100})
	if len(searchPaged) != num(allSearch["count"]) {
		t.Fatalf("search pagination collected=%d want %d", len(searchPaged), num(allSearch["count"]))
	}
	for i, it := range asMaps(allSearch["items"]) {
		if searchPaged[i] != it["entry_id"] {
			t.Fatalf("search pagination order mismatch at %d", i)
		}
	}
	if got := callMap(t, c, "search_mail", map[string]any{"query": "zzz-nothing-matches"}); num(got["count"]) != 0 || got["truncated"] != false {
		t.Fatalf("empty search=%v", got)
	}
	expectErrCode(t, c, "search_mail", map[string]any{}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "search_mail", map[string]any{"query": "   "}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "search_mail", map[string]any{"query": "x", "limit": 0}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "search_mail", map[string]any{"query": "x", "folder": "Nope"}, "NOT_FOUND")
	expectErrCode(t, c, "search_mail", map[string]any{"query": "x", "cursor": "-1"}, "INVALID_ARGUMENT")

	// read_mail
	mail := callMap(t, c, "read_mail", map[string]any{"entry_id": "m-001"})
	if !strings.Contains(mail["body"].(string), "final Q4 budget numbers") || mail["sender_name"] != "Dana Whitfield" ||
		mail["importance"] != "high" || mail["is_read"] != false || mail["flag_status"] != "notFlagged" {
		t.Fatalf("read m-001=%v", mail)
	}
	if _, hasHTML := mail["body_html"]; hasHTML {
		t.Fatalf("plain mail should not include body_html")
	}
	atts := asMaps(mail["attachments"])
	if len(atts) != 2 {
		t.Fatalf("m-001 attachments=%v", atts)
	}
	if atts[0]["name"] != "q4-budget.csv" || atts[0]["content_type"] != "text/csv" || num(atts[0]["size"]) <= 0 || atts[0]["is_inline"] != false {
		t.Fatalf("attachment0=%v", atts[0])
	}
	if _, hasData := atts[0]["data_base64"]; hasData {
		t.Fatalf("metadata mode must not include data_base64")
	}
	base64Mail := callMap(t, c, "read_mail", map[string]any{"entry_id": "m-004", "attachments": "base64"})
	b64Atts := asMaps(base64Mail["attachments"])
	if len(b64Atts) != 1 || b64Atts[0]["data_base64"] == "" {
		t.Fatalf("base64 attachments=%v", b64Atts)
	}
	decoded, err := base64.StdEncoding.DecodeString(b64Atts[0]["data_base64"].(string))
	if err != nil || !strings.Contains(string(decoded), "Invoice: 4821") {
		t.Fatalf("decoded attachment=%q err=%v", decoded, err)
	}
	noneMail := callMap(t, c, "read_mail", map[string]any{"entry_id": "m-001", "attachments": "none"})
	if len(asMaps(noneMail["attachments"])) != 0 {
		t.Fatalf("none attachments should be empty: %v", noneMail["attachments"])
	}
	htmlPlain := callMap(t, c, "read_mail", map[string]any{"entry_id": "m-005"})
	if strings.Contains(htmlPlain["body"].(string), "<") || !strings.Contains(htmlPlain["body"].(string), "new Contoso intranet") {
		t.Fatalf("stripped html body=%q", htmlPlain["body"])
	}
	if _, hasHTML := htmlPlain["body_html"]; hasHTML {
		t.Fatalf("body_html should require include_html")
	}
	htmlFull := callMap(t, c, "read_mail", map[string]any{"entry_id": "m-005", "include_html": true})
	if !strings.Contains(htmlFull["body_html"].(string), "<h1>") || !strings.Contains(htmlFull["body"].(string), "<html>") {
		t.Fatalf("include_html result=%v", htmlFull)
	}
	truncated := callMap(t, c, "read_mail", map[string]any{"entry_id": "m-001", "max_body_bytes": 12})
	if got := truncated["body"].(string); len(got) != 12 {
		t.Fatalf("truncated body len=%d body=%q", len(got), got)
	}
	full := callMap(t, c, "read_mail", map[string]any{"entry_id": "m-001", "max_body_bytes": 0})
	if len(full["body"].(string)) <= 12 {
		t.Fatalf("max_body_bytes=0 should be unlimited")
	}
	expectErrCode(t, c, "read_mail", map[string]any{"entry_id": "m-001", "attachments": "raw"}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "read_mail", map[string]any{"entry_id": "m-001", "max_body_bytes": 500001}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "read_mail", map[string]any{}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "read_mail", map[string]any{"entry_id": "no-such-mail"}, "NOT_FOUND")

	// download_attachment
	dest := t.TempDir()
	dl := callMap(t, c, "download_attachment", map[string]any{"entry_id": "m-004", "index": 0, "dest_dir": dest})
	wantPath := filepath.Join(dest, "invoice-4821.pdf")
	if dl["path"] != wantPath || dl["name"] != "invoice-4821.pdf" || num(dl["size"]) != len(decoded) {
		t.Fatalf("download=%v want path=%s size=%d", dl, wantPath, len(decoded))
	}
	fileBytes, err := os.ReadFile(wantPath)
	if err != nil || string(fileBytes) != string(decoded) {
		t.Fatalf("downloaded file mismatch err=%v", err)
	}
	expectErrCode(t, c, "download_attachment", map[string]any{"entry_id": "m-004", "index": 5, "dest_dir": dest}, "NOT_FOUND")
	expectErrCode(t, c, "download_attachment", map[string]any{"entry_id": "m-999", "index": 0, "dest_dir": dest}, "NOT_FOUND")
	expectErrCode(t, c, "download_attachment", map[string]any{"entry_id": "m-004", "index": 101, "dest_dir": dest}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "download_attachment", map[string]any{"entry_id": "m-004", "index": 0}, "INVALID_ARGUMENT")
}

func TestMailMutationsGuardrails(t *testing.T) {
	s := newFixedServer(Options{AllowSend: false})
	c := newTestClient(t, s)
	beforeCounts := folderCounts(t, c)

	// create_draft with attachments + HTML draft.
	localFile := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(localFile, []byte("hello attachment"), 0o644); err != nil {
		t.Fatal(err)
	}
	created := callMap(t, c, "create_draft", map[string]any{
		"to":          "bob@example.com; carol@example.com",
		"cc":          "dave@example.com",
		"bcc":         "eve@example.com",
		"subject":     "Status update",
		"body":        "All good here.",
		"attachments": []any{localFile},
	})
	if created["ok"] != true || created["drafts_folder"] != "Drafts" || created["subject"] != "Status update" {
		t.Fatalf("create_draft=%v", created)
	}
	draftID, _ := created["entry_id"].(string)
	if draftID == "" || len(asStrings(created["to"])) != 2 || len(asStrings(created["cc"])) != 1 || len(asStrings(created["bcc"])) != 1 {
		t.Fatalf("create_draft fields=%v", created)
	}
	afterCreate := folderCounts(t, c)
	if afterCreate["Drafts"]["total"] != beforeCounts["Drafts"]["total"]+1 {
		t.Fatalf("Drafts count after create=%v before=%v", afterCreate["Drafts"], beforeCounts["Drafts"])
	}
	draftRead := callMap(t, c, "read_mail", map[string]any{"entry_id": draftID})
	if draftRead["body"] != "All good here." || draftRead["sender_address"] != userEmail || draftRead["subject"] != "Status update" {
		t.Fatalf("draft read=%v", draftRead)
	}
	draftAtts := asMaps(draftRead["attachments"])
	if len(draftAtts) != 1 || draftAtts[0]["name"] != "note.txt" || num(draftAtts[0]["size"]) != len("hello attachment") {
		t.Fatalf("draft attachments=%v", draftAtts)
	}
	dl := callMap(t, c, "download_attachment", map[string]any{"entry_id": draftID, "index": 0, "dest_dir": t.TempDir()})
	dlBytes, err := os.ReadFile(dl["path"].(string))
	if err != nil || string(dlBytes) != "hello attachment" {
		t.Fatalf("draft attachment download bytes=%q err=%v", dlBytes, err)
	}
	htmlDraft := callMap(t, c, "create_draft", map[string]any{
		"to": "bob@example.com", "subject": "HTML draft", "body": "<p>Hello <b>world</b></p>", "html": true,
	})
	htmlDraftRead := callMap(t, c, "read_mail", map[string]any{"entry_id": htmlDraft["entry_id"]})
	if htmlDraftRead["body"] != "Hello world" {
		t.Fatalf("html draft stripped body=%q", htmlDraftRead["body"])
	}
	htmlDraftFull := callMap(t, c, "read_mail", map[string]any{"entry_id": htmlDraft["entry_id"], "include_html": true})
	if _, ok := htmlDraftFull["body_html"]; !ok {
		t.Fatalf("html draft missing body_html: %v", htmlDraftFull)
	}

	expectErrCode(t, c, "create_draft", map[string]any{"subject": "x", "body": "y"}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "create_draft", map[string]any{"to": "a@b.com", "subject": " ", "body": "y"}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "create_draft", map[string]any{"to": "a@b.com", "subject": "x", "body": "y", "attachments": []any{123}}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "create_draft", map[string]any{"to": "a@b.com", "subject": "x", "body": "y", "attachments": 42}, "INVALID_ARGUMENT")

	// send_draft guardrails
	draftsAtBlocked := folderCounts(t, c)["Drafts"]["total"]
	confirmErr := expectErrCode(t, c, "send_draft", map[string]any{"entry_id": draftID}, "CONFIRM_REQUIRED")
	wantHint := "Call send_draft with confirm=true. It changes Outlook state."
	if confirmErr["hint"] != wantHint {
		t.Fatalf("send_draft hint=%v want %q", confirmErr["hint"], wantHint)
	}
	expectErrCode(t, c, "send_draft", map[string]any{"entry_id": draftID, "confirm": false}, "CONFIRM_REQUIRED")
	allowErr := expectErrCode(t, c, "send_draft", map[string]any{"entry_id": draftID, "confirm": true}, "ALLOW_SEND_DISABLED")
	if !strings.Contains(allowErr["message"].(string), "Sending is disabled") {
		t.Fatalf("allow send message=%v", allowErr["message"])
	}
	stillDraft := folderCounts(t, c)
	if stillDraft["Drafts"]["total"] != draftsAtBlocked {
		t.Fatalf("draft moved despite ALLOW_SEND_DISABLED: %v", stillDraft)
	}
	if got := callMap(t, c, "list_mail", map[string]any{"folder": "drafts", "limit": 100}); !containsEntryID(got, draftID) {
		t.Fatalf("draft missing from drafts after blocked send")
	}

	// reply_mail draft path
	reply := callMap(t, c, "reply_mail", map[string]any{"entry_id": "m-001", "body": "Thanks Dana!"})
	if reply["ok"] != true || reply["sent"] != false {
		t.Fatalf("reply=%v", reply)
	}
	replyID := reply["entry_id"].(string)
	replyRead := callMap(t, c, "read_mail", map[string]any{"entry_id": replyID})
	if replyRead["subject"] != "RE: Q4 budget review — final numbers" ||
		len(asStrings(replyRead["to"])) != 1 || asStrings(replyRead["to"])[0] != "dana.whitfield@contoso.com" ||
		replyRead["body"] != "Thanks Dana!" || replyRead["conversation_id"] != "c-001" ||
		replyRead["sender_address"] != userEmail {
		t.Fatalf("reply read=%v", replyRead)
	}
	replyAll := callMap(t, c, "reply_mail", map[string]any{"entry_id": "m-001", "body": "Thanks both", "reply_all": true})
	replyAllRead := callMap(t, c, "read_mail", map[string]any{"entry_id": replyAll["entry_id"]})
	if !strings.Contains(strings.Join(asStrings(replyAllRead["cc"]), ","), "marcus.lee@contoso.com") {
		t.Fatalf("reply_all cc=%v to=%v", replyAllRead["cc"], replyAllRead["to"])
	}
	for _, addr := range asStrings(replyAllRead["to"]) {
		if addr == userEmail {
			t.Fatalf("reply_all included self in to: %v", replyAllRead["to"])
		}
	}
	reply2 := callMap(t, c, "reply_mail", map[string]any{"entry_id": "m-002", "body": "Noted"})
	reply2Read := callMap(t, c, "read_mail", map[string]any{"entry_id": reply2["entry_id"]})
	if reply2Read["subject"] != "Re: Client onboarding checklist" {
		t.Fatalf("reply subject double-prefixed: %v", reply2Read["subject"])
	}
	rConfirm := expectErrCode(t, c, "reply_mail", map[string]any{"entry_id": "m-001", "body": "x", "send": true}, "CONFIRM_REQUIRED")
	if rConfirm["hint"] != "Call reply_mail with confirm=true. It changes Outlook state." {
		t.Fatalf("reply hint=%v", rConfirm["hint"])
	}
	draftsBeforeBlocked := folderCounts(t, c)["Drafts"]["total"]
	expectErrCode(t, c, "reply_mail", map[string]any{"entry_id": "m-001", "body": "x", "send": true, "confirm": true}, "ALLOW_SEND_DISABLED")
	if folderCounts(t, c)["Drafts"]["total"] != draftsBeforeBlocked {
		t.Fatalf("blocked reply_mail send created a draft")
	}
	expectErrCode(t, c, "reply_mail", map[string]any{"entry_id": "missing", "body": "x"}, "NOT_FOUND")
	expectErrCode(t, c, "reply_mail", map[string]any{"entry_id": "m-001"}, "INVALID_ARGUMENT")

	// move_mail
	expectErrCode(t, c, "move_mail", map[string]any{"entry_id": "m-007", "folder": "Archive"}, "CONFIRM_REQUIRED")
	counts := folderCounts(t, c)
	moved := callMap(t, c, "move_mail", map[string]any{"entry_id": "m-007", "folder": "Archive", "confirm": true})
	if moved["ok"] != true || moved["destination_folder"] != "Archive" {
		t.Fatalf("move=%v", moved)
	}
	afterMove := folderCounts(t, c)
	if afterMove["Inbox"]["total"] != counts["Inbox"]["total"]-1 || afterMove["Archive"]["total"] != counts["Archive"]["total"]+1 {
		t.Fatalf("move counts before=%v after=%v", counts, afterMove)
	}
	if afterMove["Inbox"]["unread"] != counts["Inbox"]["unread"]-1 || afterMove["Archive"]["unread"] != counts["Archive"]["unread"]+1 {
		t.Fatalf("move unread counts before=%v after=%v", counts, afterMove)
	}
	if got := callMap(t, c, "list_mail", map[string]any{"folder": "Archive", "limit": 100}); !containsEntryID(got, "m-007") {
		t.Fatalf("moved mail not in Archive")
	}
	expectErrCode(t, c, "move_mail", map[string]any{"entry_id": "nope", "folder": "Archive", "confirm": true}, "NOT_FOUND")
	expectErrCode(t, c, "move_mail", map[string]any{"entry_id": "m-008", "folder": "Nope", "confirm": true}, "NOT_FOUND")
	expectErrCode(t, c, "move_mail", map[string]any{"entry_id": "m-008", "folder": "", "confirm": true}, "INVALID_ARGUMENT")

	// mark_read
	expectErrCode(t, c, "mark_read", map[string]any{"entry_id": "m-004"}, "CONFIRM_REQUIRED")
	unreadBefore := folderCounts(t, c)["Inbox"]["unread"]
	mark := callMap(t, c, "mark_read", map[string]any{"entry_id": "m-004", "confirm": true})
	if mark["ok"] != true || mark["is_read"] != true {
		t.Fatalf("mark_read=%v", mark)
	}
	if callMap(t, c, "read_mail", map[string]any{"entry_id": "m-004"})["is_read"] != true {
		t.Fatalf("m-004 still unread")
	}
	if folderCounts(t, c)["Inbox"]["unread"] != unreadBefore-1 {
		t.Fatalf("unread count did not decrease")
	}
	markUnread := callMap(t, c, "mark_read", map[string]any{"entry_id": "m-004", "unread": true, "confirm": true})
	if markUnread["is_read"] != false {
		t.Fatalf("mark unread=%v", markUnread)
	}
	if folderCounts(t, c)["Inbox"]["unread"] != unreadBefore {
		t.Fatalf("unread count did not restore")
	}
	expectErrCode(t, c, "mark_read", map[string]any{"entry_id": "nope", "confirm": true}, "NOT_FOUND")

	// flag_mail
	fErr := expectErrCode(t, c, "flag_mail", map[string]any{"entry_id": "m-001", "flag_status": "complete"}, "CONFIRM_REQUIRED")
	if fErr["hint"] != "Call flag_mail with confirm=true. It changes Outlook state." {
		t.Fatalf("flag hint=%v", fErr["hint"])
	}
	flag := callMap(t, c, "flag_mail", map[string]any{"entry_id": "m-001", "flag_status": "complete", "confirm": true})
	if flag["ok"] != true || flag["flag_status"] != "complete" {
		t.Fatalf("flag=%v", flag)
	}
	if callMap(t, c, "read_mail", map[string]any{"entry_id": "m-001"})["flag_status"] != "complete" {
		t.Fatalf("flag_status not updated")
	}
	defaultFlag := callMap(t, c, "flag_mail", map[string]any{"entry_id": "m-001", "confirm": true})
	if defaultFlag["flag_status"] != "flagged" {
		t.Fatalf("default flag=%v", defaultFlag)
	}
	expectErrCode(t, c, "flag_mail", map[string]any{"entry_id": "m-001", "flag_status": "starred", "confirm": true}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "flag_mail", map[string]any{"entry_id": "nope", "confirm": true}, "NOT_FOUND")
}

func containsEntryID(list map[string]any, id string) bool {
	for _, it := range asMaps(list["items"]) {
		if it["entry_id"] == id {
			return true
		}
	}
	return false
}

func TestSendEnabledFlows(t *testing.T) {
	s := newFixedServer(Options{AllowSend: true})
	c := newTestClient(t, s)

	created := callMap(t, c, "create_draft", map[string]any{"to": "bob@example.com", "subject": "Send me", "body": "Body"})
	draftID := created["entry_id"].(string)
	beforeSent := folderCounts(t, c)
	expectErrCode(t, c, "send_draft", map[string]any{"entry_id": draftID}, "CONFIRM_REQUIRED")
	sent := callMap(t, c, "send_draft", map[string]any{"entry_id": draftID, "confirm": true})
	if sent["ok"] != true || sent["sent"] != true || sent["entry_id"] != draftID {
		t.Fatalf("send_draft=%v", sent)
	}
	afterSent := folderCounts(t, c)
	if afterSent["Drafts"]["total"] != beforeSent["Drafts"]["total"]-1 || afterSent["Sent Items"]["total"] != beforeSent["Sent Items"]["total"]+1 {
		t.Fatalf("sent counts before=%v after=%v", beforeSent, afterSent)
	}
	if containsEntryID(callMap(t, c, "list_mail", map[string]any{"folder": "drafts", "limit": 100}), draftID) {
		t.Fatalf("sent draft still in Drafts")
	}
	if !containsEntryID(callMap(t, c, "list_mail", map[string]any{"folder": "sent", "limit": 100}), draftID) {
		t.Fatalf("sent draft missing from Sent Items")
	}
	expectErrCode(t, c, "send_draft", map[string]any{"entry_id": "missing-draft", "confirm": true}, "NOT_FOUND")

	// reply_mail send=true
	draftsBefore := folderCounts(t, c)["Drafts"]["total"]
	expectErrCode(t, c, "reply_mail", map[string]any{"entry_id": "m-003", "body": "On my way", "send": true}, "CONFIRM_REQUIRED")
	reply := callMap(t, c, "reply_mail", map[string]any{"entry_id": "m-003", "body": "On my way", "send": true, "confirm": true})
	if reply["ok"] != true || reply["sent"] != true {
		t.Fatalf("reply send=%v", reply)
	}
	replyID := reply["entry_id"].(string)
	if folderCounts(t, c)["Drafts"]["total"] != draftsBefore {
		t.Fatalf("reply send changed drafts count")
	}
	if containsEntryID(callMap(t, c, "list_mail", map[string]any{"folder": "drafts", "limit": 100}), replyID) {
		t.Fatalf("sent reply found in Drafts")
	}
	if !containsEntryID(callMap(t, c, "list_mail", map[string]any{"folder": "sent", "limit": 100}), replyID) {
		t.Fatalf("sent reply missing from Sent Items")
	}
	expectErrCode(t, c, "reply_mail", map[string]any{"entry_id": "missing", "body": "x", "send": true, "confirm": true}, "NOT_FOUND")

	// reply_mail draft path also works when sending is enabled.
	draftReply := callMap(t, c, "reply_mail", map[string]any{"entry_id": "m-003", "body": "Draft reply"})
	if draftReply["sent"] != false {
		t.Fatalf("draft reply=%v", draftReply)
	}
	if !containsEntryID(callMap(t, c, "list_mail", map[string]any{"folder": "drafts", "limit": 100}), draftReply["entry_id"].(string)) {
		t.Fatalf("draft reply missing from Drafts")
	}

	// send_event_invites with AllowSend=true
	start := formatTime(fixedNow.Add(2 * time.Hour))
	end := formatTime(fixedNow.Add(3 * time.Hour))
	ev := callMap(t, c, "create_event_draft", map[string]any{"subject": "Invite test", "start": start, "end": end, "attendees": "bob@example.com"})
	evID := ev["entry_id"].(string)
	expectErrCode(t, c, "send_event_invites", map[string]any{"entry_id": evID}, "CONFIRM_REQUIRED")
	inv := callMap(t, c, "send_event_invites", map[string]any{"entry_id": evID, "confirm": true})
	if inv["ok"] != true || inv["invites_sent"] != true || inv["entry_id"] != evID {
		t.Fatalf("send_event_invites=%v", inv)
	}
	s.mu.Lock()
	eventState := s.events[evID]
	eventOK := eventState != nil && !eventState.IsDraft && eventState.InvitesSent
	s.mu.Unlock()
	if !eventOK {
		t.Fatalf("event draft/invites state not updated: %+v", eventState)
	}
	expectErrCode(t, c, "send_event_invites", map[string]any{"entry_id": "missing-event", "confirm": true}, "NOT_FOUND")
}

func TestCalendarReadAndSlots(t *testing.T) {
	s := newFixedServer(Options{AllowSend: false})
	c := newTestClient(t, s)

	eventsRes := callMap(t, c, "list_events", map[string]any{})
	if num(eventsRes["count"]) != len(asMaps(eventsRes["events"])) || num(eventsRes["count"]) < 7 {
		t.Fatalf("list_events=%v", eventsRes)
	}
	events := asMaps(eventsRes["events"])
	seen := map[string]bool{}
	var prevStart time.Time
	for i, ev := range events {
		for _, key := range []string{"entry_id", "subject", "start", "end", "location", "organizer", "is_all_day", "response_status"} {
			if _, ok := ev[key]; !ok {
				t.Fatalf("event missing %s: %v", key, ev)
			}
		}
		id := ev["entry_id"].(string)
		seen[id] = true
		st, err := time.Parse(time.RFC3339, ev["start"].(string))
		if err != nil {
			t.Fatalf("event start invalid: %v", err)
		}
		if i > 0 && st.Before(prevStart) {
			t.Fatalf("events not sorted by start")
		}
		prevStart = st
	}
	if !seen["ev-001"] || !seen["ev-008"] || seen["ev-007"] {
		t.Fatalf("unexpected default events: %v", seen)
	}
	withBack := callMap(t, c, "list_events", map[string]any{"days_back": 5, "days_ahead": 7, "limit": 200})
	backSeen := map[string]bool{}
	for _, ev := range asMaps(withBack["events"]) {
		backSeen[ev["entry_id"].(string)] = true
	}
	if !backSeen["ev-007"] {
		t.Fatalf("past all-day event ev-007 missing with days_back=5: %v", backSeen)
	}
	limited := callMap(t, c, "list_events", map[string]any{"limit": 2})
	if num(limited["count"]) != 2 || len(asMaps(limited["events"])) != 2 {
		t.Fatalf("limit=2 events=%v", limited)
	}
	callMap(t, c, "list_events", map[string]any{"calendar": "Primary"})
	expectErrCode(t, c, "list_events", map[string]any{"days_ahead": -1}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "list_events", map[string]any{"days_ahead": 366}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "list_events", map[string]any{"days_back": 366}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "list_events", map[string]any{"limit": 0}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "list_events", map[string]any{"limit": 201}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "list_events", map[string]any{"calendar": 12}, "INVALID_ARGUMENT")

	read := callMap(t, c, "read_event", map[string]any{"entry_id": "ev-001"})
	if read["subject"] != "Q1 Planning Review" || read["location"] != "Conference Room A" ||
		read["organizer"] != userEmail || read["response_status"] != "organizer" || read["is_all_day"] != false ||
		!strings.Contains(read["body"].(string), "Q1 priorities") {
		t.Fatalf("read_event ev-001=%v", read)
	}
	readAtts := asMaps(read["attendees"])
	if len(readAtts) != 3 {
		t.Fatalf("ev-001 attendees=%v", readAtts)
	}
	for _, a := range readAtts {
		for _, key := range []string{"name", "address", "response_status", "type"} {
			if _, ok := a[key]; !ok {
				t.Fatalf("attendee missing %s: %v", key, a)
			}
		}
	}
	if readAtts[0]["response_status"] != "accepted" || readAtts[1]["response_status"] != "tentative" {
		t.Fatalf("ev-001 attendee responses=%v", readAtts)
	}
	allDay := callMap(t, c, "read_event", map[string]any{"entry_id": "ev-007"})
	if allDay["is_all_day"] != true {
		t.Fatalf("ev-007 all day=%v", allDay)
	}
	truncEv := callMap(t, c, "read_event", map[string]any{"entry_id": "ev-001", "max_body_bytes": 9})
	if len(truncEv["body"].(string)) != 9 {
		t.Fatalf("event body truncation=%q", truncEv["body"])
	}
	expectErrCode(t, c, "read_event", map[string]any{}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "read_event", map[string]any{"entry_id": "missing-event"}, "NOT_FOUND")
	expectErrCode(t, c, "read_event", map[string]any{"entry_id": "ev-001", "max_body_bytes": 500001}, "INVALID_ARGUMENT")

	// free slots: verify shape, duration, sorting, bounds and conflicts.
	slotsRes := callMap(t, c, "find_freeslots", map[string]any{})
	if num(slotsRes["duration_minutes"]) != 30 || num(slotsRes["days_ahead"]) != 7 {
		t.Fatalf("find_freeslots metadata=%v", slotsRes)
	}
	slots := asMaps(slotsRes["slots"])
	if len(slots) != 10 {
		t.Fatalf("find_freeslots slots=%d want 10", len(slots))
	}
	allFuture := asMaps(callMap(t, c, "list_events", map[string]any{"days_ahead": 10, "days_back": 1, "limit": 200})["events"])
	assertSlotsValid(t, slots, 30, fixedNow, fixedNow.Add(7*24*time.Hour), allFuture, true)
	expectErrCode(t, c, "find_freeslots", map[string]any{"duration_minutes": 4}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "find_freeslots", map[string]any{"duration_minutes": 481}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "find_freeslots", map[string]any{"days_ahead": 0}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "find_freeslots", map[string]any{"days_ahead": 91}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "find_freeslots", map[string]any{"limit": 0}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "find_freeslots", map[string]any{"limit": 51}, "INVALID_ARGUMENT")

	multi := callMap(t, c, "find_freeslots_multi", map[string]any{
		"attendees":        "dana.whitfield@contoso.com, marcus.lee@contoso.com",
		"duration_minutes": 60, "days_ahead": 3, "limit": 5,
	})
	if len(asStrings(multi["attendees"])) != 2 || num(multi["duration_minutes"]) != 60 || num(multi["days_ahead"]) != 3 {
		t.Fatalf("multi metadata=%v", multi)
	}
	multiSlots := asMaps(multi["slots"])
	if len(multiSlots) != 5 {
		t.Fatalf("multi slots=%d want 5", len(multiSlots))
	}
	assertSlotsValid(t, multiSlots, 60, fixedNow, fixedNow.Add(3*24*time.Hour), allFuture, true)
	expectErrCode(t, c, "find_freeslots_multi", map[string]any{}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "find_freeslots_multi", map[string]any{"attendees": ";"}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "find_freeslots_multi", map[string]any{"attendees": "a@b.com", "limit": 51}, "INVALID_ARGUMENT")
}

func assertSlotsValid(t fataler, slots []map[string]any, durationMin int, windowStart, windowEnd time.Time, events []map[string]any, forbidDeclinedConflict bool) {
	var prev time.Time
	for i, slot := range slots {
		st, err := time.Parse(time.RFC3339, slot["start"].(string))
		if err != nil {
			t.Fatalf("slot start invalid: %v", err)
		}
		en, err := time.Parse(time.RFC3339, slot["end"].(string))
		if err != nil {
			t.Fatalf("slot end invalid: %v", err)
		}
		if en.Sub(st) != time.Duration(durationMin)*time.Minute {
			t.Fatalf("slot duration=%v want %d", en.Sub(st), durationMin)
		}
		if st.Before(windowStart) || en.After(windowEnd) {
			t.Fatalf("slot outside window: %v-%v", st, en)
		}
		if i > 0 && !st.After(prev) {
			t.Fatalf("slots not strictly sorted: %v then %v", prev, st)
		}
		prev = st
		for _, ev := range events {
			if forbidDeclinedConflict && ev["response_status"] == "declined" {
				continue
			}
			es, _ := time.Parse(time.RFC3339, ev["start"].(string))
			ee, _ := time.Parse(time.RFC3339, ev["end"].(string))
			if st.Before(ee) && en.After(es) {
				t.Fatalf("slot %v-%v overlaps event %v %v-%v", st, en, ev["entry_id"], es, ee)
			}
		}
	}
}

func TestCalendarMutations(t *testing.T) {
	s := newFixedServer(Options{AllowSend: false})
	c := newTestClient(t, s)

	start := fixedNow.Add(2 * time.Hour)
	end := start.Add(90 * time.Minute)
	created := callMap(t, c, "create_event_draft", map[string]any{
		"subject":   "Phoenix kickoff prep",
		"start":     formatTime(start),
		"end":       formatTime(end),
		"location":  "Room 7",
		"body":      "Prep agenda and owners.",
		"attendees": "dana.whitfield@contoso.com; marcus.lee@contoso.com",
	})
	if created["ok"] != true {
		t.Fatalf("create_event_draft=%v", created)
	}
	newID := created["entry_id"].(string)
	read := callMap(t, c, "read_event", map[string]any{"entry_id": newID})
	if read["subject"] != "Phoenix kickoff prep" || read["location"] != "Room 7" || read["body"] != "Prep agenda and owners." ||
		read["organizer"] != userEmail || read["response_status"] != "organizer" || read["is_all_day"] != false ||
		read["start"] != formatTime(start) || read["end"] != formatTime(end) {
		t.Fatalf("new event read=%v", read)
	}
	newAtts := asMaps(read["attendees"])
	if len(newAtts) != 2 || newAtts[0]["address"] != "dana.whitfield@contoso.com" || newAtts[0]["type"] != "required" || newAtts[0]["response_status"] != "none" {
		t.Fatalf("new event attendees=%v", newAtts)
	}
	events := asMaps(callMap(t, c, "list_events", map[string]any{"days_ahead": 1})["events"])
	foundNew := false
	for _, ev := range events {
		if ev["entry_id"] == newID {
			foundNew = true
		}
	}
	if !foundNew {
		t.Fatalf("created event not in list_events: %v", events)
	}
	noAttendees := callMap(t, c, "create_event_draft", map[string]any{
		"subject": "Solo focus", "start": formatTime(fixedNow.Add(4 * time.Hour)), "end": formatTime(fixedNow.Add(5 * time.Hour)),
	})
	if readNoAtt := asMaps(callMap(t, c, "read_event", map[string]any{"entry_id": noAttendees["entry_id"]})["attendees"]); len(readNoAtt) != 0 {
		t.Fatalf("solo event attendees=%v", readNoAtt)
	}

	expectErrCode(t, c, "create_event_draft", map[string]any{"start": formatTime(start), "end": formatTime(end)}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "create_event_draft", map[string]any{"subject": "x", "start": "bad", "end": formatTime(end)}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "create_event_draft", map[string]any{"subject": "x", "start": formatTime(start), "end": "bad"}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "create_event_draft", map[string]any{"subject": "x", "start": formatTime(end), "end": formatTime(start)}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "create_event_draft", map[string]any{"subject": "", "start": formatTime(start), "end": formatTime(end)}, "INVALID_ARGUMENT")

	// send_event_invites guardrails (AllowSend=false)
	confirmErr := expectErrCode(t, c, "send_event_invites", map[string]any{"entry_id": newID}, "CONFIRM_REQUIRED")
	if confirmErr["hint"] != "Call send_event_invites with confirm=true. It changes Outlook state." {
		t.Fatalf("send_event_invites hint=%v", confirmErr["hint"])
	}
	expectErrCode(t, c, "send_event_invites", map[string]any{"entry_id": newID, "confirm": true}, "ALLOW_SEND_DISABLED")
	s.mu.Lock()
	draftState := s.events[newID]
	stillDraft := draftState != nil && draftState.IsDraft && !draftState.InvitesSent
	s.mu.Unlock()
	if !stillDraft {
		t.Fatalf("event became sent despite ALLOW_SEND_DISABLED")
	}

	// respond_meeting
	expectErrCode(t, c, "respond_meeting", map[string]any{"entry_id": "ev-003", "response": "accept"}, "CONFIRM_REQUIRED")
	expectErrCode(t, c, "respond_meeting", map[string]any{"entry_id": "ev-003", "response": "maybe", "confirm": true}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "respond_meeting", map[string]any{"entry_id": "missing", "response": "accept", "confirm": true}, "NOT_FOUND")
	responded := callMap(t, c, "respond_meeting", map[string]any{
		"entry_id": "ev-003", "response": "accept", "send_response": false, "comment": "Works for me", "confirm": true,
	})
	if responded["ok"] != true || responded["response"] != "accept" || responded["entry_id"] != "ev-003" {
		t.Fatalf("respond=%v", responded)
	}
	ev3 := callMap(t, c, "read_event", map[string]any{"entry_id": "ev-003"})
	if ev3["response_status"] != "accepted" {
		t.Fatalf("ev-003 status=%v", ev3["response_status"])
	}
	for _, a := range asMaps(ev3["attendees"]) {
		if a["address"] == userEmail && a["response_status"] != "accepted" {
			t.Fatalf("ev-003 attendee status=%v", a)
		}
	}
	declined := callMap(t, c, "respond_meeting", map[string]any{"entry_id": "ev-006", "response": "decline", "confirm": true})
	if declined["response"] != "decline" {
		t.Fatalf("decline=%v", declined)
	}
	ev6 := callMap(t, c, "read_event", map[string]any{"entry_id": "ev-006"})
	if ev6["response_status"] != "declined" {
		t.Fatalf("ev-006 status=%v", ev6["response_status"])
	}
	tentative := callMap(t, c, "respond_meeting", map[string]any{"entry_id": "ev-008", "response": "tentative", "confirm": true})
	if tentative["response"] != "tentative" {
		t.Fatalf("tentative=%v", tentative)
	}
	if callMap(t, c, "read_event", map[string]any{"entry_id": "ev-008"})["response_status"] != "tentative" {
		t.Fatalf("ev-008 not tentative")
	}
}

func TestRulesIntegration(t *testing.T) {
	s := newFixedServer(Options{})
	c := newTestClient(t, s)

	rules := asMaps(callArr(t, c, "list_rules", map[string]any{}))
	if len(rules) != 3 {
		t.Fatalf("rules=%d want 3", len(rules))
	}
	for _, r := range rules {
		for _, key := range []string{"id", "display_name", "sequence", "is_enabled", "conditions", "actions"} {
			if _, ok := r[key]; !ok {
				t.Fatalf("rule missing %s: %v", key, r)
			}
		}
	}
	if rules[0]["id"] != "rule-001" || rules[0]["is_enabled"] != true || num(rules[0]["sequence"]) != 1 {
		t.Fatalf("rule-001=%v", rules[0])
	}
	if rules[2]["id"] != "rule-003" || rules[2]["is_enabled"] != false {
		t.Fatalf("rule-003=%v", rules[2])
	}

	cErr := expectErrCode(t, c, "create_rule", map[string]any{
		"name": "Flag external", "conditions": map[string]any{"senderContains": []any{"@external.com"}}, "actions": map[string]any{"markAsRead": true},
	}, "CONFIRM_REQUIRED")
	if cErr["hint"] != "Call create_rule with confirm=true. It changes Outlook state." {
		t.Fatalf("create_rule hint=%v", cErr["hint"])
	}
	created := callMap(t, c, "create_rule", map[string]any{
		"name": "Flag external", "sequence": 5,
		"conditions": map[string]any{"senderContains": []any{"@external.com"}},
		"actions":    map[string]any{"markAsRead": true},
		"confirm":    true,
	})
	if created["ok"] != true || created["id"] == "" {
		t.Fatalf("create_rule=%v", created)
	}
	ruleID := created["id"].(string)
	if ruleID != "rule-004" {
		t.Fatalf("rule id=%s want rule-004", ruleID)
	}
	rules = asMaps(callArr(t, c, "list_rules", map[string]any{}))
	if len(rules) != 4 {
		t.Fatalf("rules after create=%d", len(rules))
	}
	last := rules[3]
	if last["display_name"] != "Flag external" || num(last["sequence"]) != 5 || last["is_enabled"] != true {
		t.Fatalf("created rule=%v", last)
	}
	if !strings.Contains(fmt.Sprint(last["conditions"]), "external.com") || asMap(last["actions"])["markAsRead"] != true {
		t.Fatalf("created rule conditions/actions=%v", last)
	}
	expectErrCode(t, c, "create_rule", map[string]any{"name": "x", "conditions": "bad", "actions": map[string]any{}, "confirm": true}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "create_rule", map[string]any{"name": "x", "conditions": map[string]any{}, "actions": "bad", "confirm": true}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "create_rule", map[string]any{"name": "x", "conditions": map[string]any{}, "actions": map[string]any{}, "sequence": 0, "confirm": true}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "create_rule", map[string]any{"name": "", "conditions": map[string]any{}, "actions": map[string]any{}, "confirm": true}, "INVALID_ARGUMENT")

	tErr := expectErrCode(t, c, "toggle_rule", map[string]any{"rule_id": "rule-001", "enabled": false}, "CONFIRM_REQUIRED")
	if tErr["hint"] != "Call toggle_rule with confirm=true. It changes Outlook state." {
		t.Fatalf("toggle_rule hint=%v", tErr["hint"])
	}
	toggled := callMap(t, c, "toggle_rule", map[string]any{"rule_id": "rule-001", "enabled": false, "confirm": true})
	if toggled["ok"] != true || toggled["enabled"] != false || toggled["rule_id"] != "rule-001" {
		t.Fatalf("toggle_rule=%v", toggled)
	}
	rules = asMaps(callArr(t, c, "list_rules", map[string]any{}))
	if rules[0]["is_enabled"] != false {
		t.Fatalf("rule-001 not disabled: %v", rules[0])
	}
	autoEnable := callMap(t, c, "toggle_rule", map[string]any{"rule_id": "rule-003", "confirm": true})
	if autoEnable["enabled"] != true {
		t.Fatalf("toggle_rule default enabled=%v", autoEnable)
	}
	if asMaps(callArr(t, c, "list_rules", map[string]any{}))[2]["is_enabled"] != true {
		t.Fatalf("rule-003 not enabled")
	}
	expectErrCode(t, c, "toggle_rule", map[string]any{"rule_id": "missing-rule", "enabled": true, "confirm": true}, "NOT_FOUND")

	dErr := expectErrCode(t, c, "delete_rule", map[string]any{"rule_id": ruleID}, "CONFIRM_REQUIRED")
	if dErr["hint"] != "Call delete_rule with confirm=true. It changes Outlook state." {
		t.Fatalf("delete_rule hint=%v", dErr["hint"])
	}
	deleted := callMap(t, c, "delete_rule", map[string]any{"rule_id": ruleID, "confirm": true})
	if deleted["ok"] != true || deleted["deleted"] != true || deleted["rule_id"] != ruleID {
		t.Fatalf("delete_rule=%v", deleted)
	}
	rules = asMaps(callArr(t, c, "list_rules", map[string]any{}))
	if len(rules) != 3 {
		t.Fatalf("rules after delete=%d", len(rules))
	}
	for _, r := range rules {
		if r["id"] == ruleID {
			t.Fatalf("deleted rule still present")
		}
	}
	expectErrCode(t, c, "delete_rule", map[string]any{"rule_id": ruleID, "confirm": true}, "NOT_FOUND")
}

func TestContactsIntegration(t *testing.T) {
	s := newFixedServer(Options{})
	c := newTestClient(t, s)

	res := callMap(t, c, "search_contacts", map[string]any{"query": "dana"})
	if res["query"] != "dana" || num(res["count"]) != 1 {
		t.Fatalf("search dana=%v", res)
	}
	contacts := asMaps(res["contacts"])
	contact := contacts[0]
	for _, key := range []string{"entry_id", "name", "email", "job_title", "department", "company_name", "mobile_phone"} {
		if _, ok := contact[key]; !ok {
			t.Fatalf("contact missing %s: %v", key, contact)
		}
	}
	if contact["entry_id"] != "contact-001" || contact["name"] != "Dana Whitfield" || contact["email"] != "dana.whitfield@contoso.com" {
		t.Fatalf("contact=%v", contact)
	}
	upper := callMap(t, c, "search_contacts", map[string]any{"query": "DANA"})
	if num(upper["count"]) != 1 || asMaps(upper["contacts"])[0]["entry_id"] != "contact-001" {
		t.Fatalf("case-insensitive search=%v", upper)
	}
	byEmail := callMap(t, c, "search_contacts", map[string]any{"query": "northwind"})
	if num(byEmail["count"]) != 1 || asMaps(byEmail["contacts"])[0]["entry_id"] != "contact-003" {
		t.Fatalf("email search=%v", byEmail)
	}
	domain := callMap(t, c, "search_contacts", map[string]any{"query": "contoso.com"})
	if num(domain["count"]) != 6 {
		t.Fatalf("contoso.com search count=%v", domain)
	}
	limited := callMap(t, c, "search_contacts", map[string]any{"query": "contoso.com", "limit": 2})
	if num(limited["count"]) != 2 || len(asMaps(limited["contacts"])) != 2 {
		t.Fatalf("limited search=%v", limited)
	}
	empty := callMap(t, c, "search_contacts", map[string]any{"query": "zzzz"})
	if num(empty["count"]) != 0 || len(asMaps(empty["contacts"])) != 0 {
		t.Fatalf("empty search=%v", empty)
	}
	expectErrCode(t, c, "search_contacts", map[string]any{}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "search_contacts", map[string]any{"query": "x", "limit": 0}, "INVALID_ARGUMENT")
	expectErrCode(t, c, "search_contacts", map[string]any{"query": "x", "limit": 101}, "INVALID_ARGUMENT")

	details := callMap(t, c, "get_contact_details", map[string]any{"entry_id": "contact-003"})
	if details["name"] != "Priya Nair" || details["job_title"] != "Head of Partnerships" || details["company_name"] != "Northwind Traders" || details["mobile_phone"] != "+1-425-555-0103" {
		t.Fatalf("details=%v", details)
	}
	expectErrCode(t, c, "get_contact_details", map[string]any{"entry_id": "missing"}, "NOT_FOUND")
	expectErrCode(t, c, "get_contact_details", map[string]any{}, "INVALID_ARGUMENT")
}

func TestErrorShapesAndUnknownTool(t *testing.T) {
	s := newFixedServer(Options{})
	c := newTestClient(t, s)

	errObj := expectErrCode(t, c, "does_not_exist", map[string]any{}, "INVALID_ARGUMENT")
	if !strings.Contains(errObj["message"].(string), `unknown tool "does_not_exist"`) {
		t.Fatalf("unknown tool message=%v", errObj["message"])
	}
	if errObj["retryable"] != false {
		t.Fatalf("retryable=%v", errObj["retryable"])
	}
	if _, ok := errObj["suggestions"].([]any); !ok {
		t.Fatalf("suggestions missing: %v", errObj)
	}
	notFound := expectErrCode(t, c, "list_mail", map[string]any{"folder": "Nope"}, "NOT_FOUND")
	if msg, _ := notFound["message"].(string); !strings.Contains(msg, "Folder not found") {
		t.Fatalf("not found message=%v", notFound["message"])
	}
	// Tool result content types are text JSON; success omits isError in raw protocol.
	tr := s.NewClientTransport()
	defer tr.Close()
	br := bufio.NewReader(io.Reader(tr))
	if _, err := tr.Write([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"whoami","arguments":{}}}` + "\n")); err != nil {
		t.Fatalf("raw write: %v", err)
	}
	line, err := br.ReadString('\n')
	if err != nil {
		t.Fatalf("raw read: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(line), &raw); err != nil {
		t.Fatalf("raw response: %v", err)
	}
	result := asMap(raw["result"])
	if _, hasErr := result["isError"]; hasErr {
		t.Fatalf("success response should omit isError: %v", result)
	}
	content := asMaps(result["content"])
	if len(content) != 1 || content[0]["type"] != "text" {
		t.Fatalf("success content=%v", result["content"])
	}
}
