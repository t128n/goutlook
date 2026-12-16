package server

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
	"goutlook/internal/msoutlook/diagnostics"
)

func makeJWT(aud, scp string, expOffsetSec int) string {
	header, _ := json.Marshal(map[string]any{"alg": "none", "typ": "JWT"})
	payload, _ := json.Marshal(map[string]any{
		"aud": aud,
		"scp": scp,
		"exp": time.Now().Unix() + int64(expOffsetSec),
	})
	return base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
}

func newTestSession(t *testing.T) (*OutlookServer, *Session, *bytes.Buffer) {
	t.Helper()
	t.Setenv("MSOUTLOOK_MCP_HOME", t.TempDir())
	srv := NewOutlookServer()
	buf := &bytes.Buffer{}
	session := srv.NewSession(buf)
	t.Cleanup(session.Close)
	return srv, session, buf
}

func readResponses(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	content := buf.String()
	buf.Reset()
	lines := strings.Split(strings.TrimSpace(content), "\n")
	out := make([]map[string]any, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var msg map[string]any
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf("invalid response json %q: %v", line, err)
		}
		out = append(out, msg)
	}
	return out
}

func TestInitializeAndToolsList(t *testing.T) {
	_, session, buf := newTestSession(t)
	session.HandleLine(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`)
	responses := readResponses(t, buf)
	if len(responses) != 1 {
		t.Fatalf("responses=%d", len(responses))
	}
	result := responses[0]["result"].(map[string]any)
	if result["protocolVersion"] != "2024-11-05" {
		t.Fatalf("result=%+v", result)
	}
	info := result["serverInfo"].(map[string]any)
	if info["name"] != "msoutlook-mcp" || info["version"] != "0.3.1" {
		t.Fatalf("serverInfo=%+v", info)
	}
	caps := result["capabilities"].(map[string]any)
	if _, ok := caps["tools"]; !ok {
		t.Fatal("missing tools capability")
	}
	if _, ok := caps["resources"]; !ok {
		t.Fatal("missing resources capability")
	}
	if _, ok := caps["extensions"]; ok {
		t.Fatal("extensions should be disabled by default")
	}

	session.HandleLine(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	listResponses := readResponses(t, buf)
	listResult := listResponses[0]["result"].(map[string]any)
	toolsList := listResult["tools"].([]any)
	if len(toolsList) != 29 {
		t.Fatalf("tools=%d", len(toolsList))
	}
}

func TestEventsCapabilityAndListWhenEnabled(t *testing.T) {
	t.Setenv("OUTLOOK_EVENTS", "1")
	t.Setenv("OUTLOOK_EVENTS_INTERVAL_MS", "20000")
	t.Setenv("MSOUTLOOK_MCP_HOME", t.TempDir())
	srv := NewOutlookServer()
	buf := &bytes.Buffer{}
	session := srv.NewSession(buf)
	defer session.Close()
	session.HandleLine(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`)
	caps := readResponses(t, buf)[0]["result"].(map[string]any)["capabilities"].(map[string]any)
	extensions := caps["extensions"].(map[string]any)
	if _, ok := extensions["io.modelcontextprotocol/events"]; !ok {
		t.Fatalf("caps=%+v", caps)
	}
	session.HandleLine(`{"jsonrpc":"2.0","id":2,"method":"events/list","params":{}}`)
	eventsResult := readResponses(t, buf)[0]["result"].(map[string]any)
	eventList := eventsResult["events"].([]any)
	if len(eventList) != 1 || eventList[0].(map[string]any)["name"] != "outlook.mail.new" {
		t.Fatalf("events=%+v", eventList)
	}
	if value, ok := eventsResult["nextCursor"]; !ok || value != nil {
		t.Fatalf("nextCursor=%+v", eventsResult)
	}
}

func TestUnknownToolReturnsEnrichedNonReportableError(t *testing.T) {
	_, session, buf := newTestSession(t)
	session.HandleLine(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"nonexistent_tool","arguments":{}}}`)
	responses := readResponses(t, buf)
	result := responses[0]["result"].(map[string]any)
	if result["isError"] != true {
		t.Fatalf("result=%+v", result)
	}
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	var payload map[string]any
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["error"] != "INVALID_ARGUMENT" || payload["docsUrl"] != diagnostics.DiagnosticDocsBase+"invalid_input" || payload["retryable"] != false {
		t.Fatalf("payload=%+v", payload)
	}
	if _, ok := payload["reportIssue"]; ok {
		t.Fatal("reportIssue should be absent")
	}
}

func TestToolSuccessOmitsIsError(t *testing.T) {
	_, session, buf := newTestSession(t)
	session.HandleLine(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"outlook_status","arguments":{}}}`)
	result := readResponses(t, buf)[0]["result"].(map[string]any)
	if _, ok := result["isError"]; ok {
		t.Fatalf("isError should be omitted: %+v", result)
	}
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	var payload map[string]any
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["status"] != "NOT_AUTHENTICATED" || payload["has_session"] != false {
		t.Fatalf("payload=%+v", payload)
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func writeOutlookTestSession(t *testing.T) {
	t.Helper()
	t.Setenv("MSOUTLOOK_MCP_HOME", t.TempDir())
	auth.ClearTokenCache()
	outlookToken := makeJWT("https://outlook.office.com/", "Mail.ReadWrite", 3600)
	state := &auth.SessionState{
		Cookies: []auth.Cookie{},
		Origins: []auth.Origin{{
			Origin: "https://outlook.cloud.microsoft",
			LocalStorage: []auth.LocalStorageItem{{
				Name:  "token",
				Value: `{"credentialType":"AccessToken","target":"https://outlook.office.com/Mail.ReadWrite","secret":"` + outlookToken + `"}`,
			}},
		}},
	}
	if err := auth.WriteSessionState(state); err != nil {
		t.Fatal(err)
	}
}

func callToolText(t *testing.T, session *Session, buf *bytes.Buffer, name string) (map[string]any, map[string]any) {
	t.Helper()
	line := `{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"` + name + `","arguments":{}}}`
	session.HandleLine(line)
	response := readResponses(t, buf)[0]
	result := response["result"].(map[string]any)
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	var payload map[string]any
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatal(err)
	}
	return result, payload
}

func TestSurfacesAPISchemaChangedForBadShapeAndInvalidJSON(t *testing.T) {
	writeOutlookTestSession(t)
	oldTransport := http.DefaultTransport
	callCount := 0
	http.DefaultTransport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		callCount++
		body := `{"items":[]}`
		if callCount > 1 {
			body = `{not-json`
		}
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(bytes.NewBufferString(body)),
			Request:    req,
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = oldTransport })

	srv := NewOutlookServer()
	buf := &bytes.Buffer{}
	session := srv.NewSession(buf)
	defer session.Close()

	shapeResult, shapePayload := callToolText(t, session, buf, "list_folders")
	if shapeResult["isError"] != true {
		t.Fatalf("result=%+v", shapeResult)
	}
	if shapePayload["error"] != "API_SCHEMA_CHANGED" || shapePayload["docsUrl"] != diagnostics.DiagnosticDocsBase+"api_schema_changed" {
		t.Fatalf("shapePayload=%+v", shapePayload)
	}
	report := shapePayload["reportIssue"].(map[string]any)
	if !strings.Contains(report["template"].(string), "list_folders") {
		t.Fatalf("template=%v", report["template"])
	}

	jsonResult, jsonPayload := callToolText(t, session, buf, "list_folders")
	if jsonResult["isError"] != true || jsonPayload["error"] != "API_SCHEMA_CHANGED" || jsonPayload["reportIssue"] == nil {
		t.Fatalf("jsonPayload=%+v", jsonPayload)
	}
}

func TestResourcesListAndRead(t *testing.T) {
	_, session, buf := newTestSession(t)
	session.HandleLine(`{"jsonrpc":"2.0","id":5,"method":"resources/list","params":{}}`)
	resources := readResponses(t, buf)[0]["result"].(map[string]any)["resources"].([]any)
	if len(resources) != 1 || resources[0].(map[string]any)["uri"] != "outlook://status" {
		t.Fatalf("resources=%+v", resources)
	}
	session.HandleLine(`{"jsonrpc":"2.0","id":6,"method":"resources/read","params":{"uri":"outlook://status"}}`)
	contents := readResponses(t, buf)[0]["result"].(map[string]any)["contents"].([]any)
	text := contents[0].(map[string]any)["text"].(string)
	var payload map[string]any
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["hasSession"] != false || payload["tokenValid"] != false || payload["tokenExpiry"] != nil {
		t.Fatalf("payload=%+v", payload)
	}
	session.HandleLine(`{"jsonrpc":"2.0","id":7,"method":"resources/read","params":{"uri":"nope"}}`)
	errResp := readResponses(t, buf)[0]
	errObj := errResp["error"].(map[string]any)
	if !strings.Contains(errObj["message"].(string), "Unknown resource: nope") {
		t.Fatalf("err=%+v", errResp)
	}
}
