package tools

import (
	"errors"
	"net/url"
	"runtime"
	"strings"
	"testing"

	"goutlook/internal/msoutlook/diagnostics"
	"goutlook/internal/msoutlook/types"
)

func TestEnrichesNonReportableErrors(t *testing.T) {
	registry := NewToolRegistry([]ToolDefinition{
		Tool("auth_fail", "fails with auth", map[string]any{}, func(args map[string]any) ToolResponse {
			return Fail(string(types.AuthRequired), "No valid token found")
		}),
		Tool("rate_fail", "fails with rate limit", map[string]any{}, func(args map[string]any) ToolResponse {
			panic(types.CreateError(types.RateLimited, "Too many requests", types.ErrorOptions{RetryAfterMs: types.Int64Ptr(5000)}))
		}),
		Tool("arg_fail", "fails with invalid arg", map[string]any{}, func(args map[string]any) ToolResponse {
			panic(&ToolArgumentError{Message: "limit must be between 1 and 100"})
		}),
	}, struct{ Version string }{"0.3.1"})

	authRes := registry.Call("auth_fail", map[string]any{})
	if !authRes.IsError {
		t.Fatal("expected error")
	}
	authData := authRes.Data.(map[string]any)
	if authData["error"] != "AUTH_REQUIRED" || authData["message"] != "No valid token found" || authData["docsUrl"] != diagnostics.DiagnosticDocsBase+"auth_required" || authData["retryable"] != false {
		t.Fatalf("authData=%+v", authData)
	}
	if _, ok := authData["reportIssue"]; ok {
		t.Fatal("reportIssue should be absent")
	}

	rateData := registry.Call("rate_fail", map[string]any{}).Data.(map[string]any)
	if rateData["error"] != "RATE_LIMITED" || rateData["docsUrl"] != diagnostics.DiagnosticDocsBase+"rate_limited" || rateData["retryable"] != true {
		t.Fatalf("rateData=%+v", rateData)
	}
	if _, ok := rateData["reportIssue"]; ok {
		t.Fatal("reportIssue should be absent")
	}

	argData := registry.Call("arg_fail", map[string]any{}).Data.(map[string]any)
	if argData["error"] != "INVALID_ARGUMENT" || argData["docsUrl"] != diagnostics.DiagnosticDocsBase+"invalid_input" || argData["retryable"] != false {
		t.Fatalf("argData=%+v", argData)
	}
	if _, ok := argData["reportIssue"]; ok {
		t.Fatal("reportIssue should be absent")
	}
}

func TestIncludesReportIssuePayloadForReportableErrors(t *testing.T) {
	registry := NewToolRegistry([]ToolDefinition{
		Tool("schema_fail", "fails with schema drift", map[string]any{}, func(args map[string]any) ToolResponse {
			return Fail(string(types.APISchemaChanged), "Expected array in Graph response.value", map[string]any{
				"apiContext": "Microsoft Graph v1.0 /me/messages",
			})
		}),
		Tool("crash_fail", "throws unexpected error", map[string]any{}, func(args map[string]any) ToolResponse {
			panic(errors.New("Unexpected null pointer"))
		}),
	}, struct{ Version string }{"0.3.1"})

	schemaData := registry.Call("schema_fail", map[string]any{}).Data.(map[string]any)
	if schemaData["error"] != "API_SCHEMA_CHANGED" || schemaData["docsUrl"] != diagnostics.DiagnosticDocsBase+"api_schema_changed" || schemaData["retryable"] != false {
		t.Fatalf("schemaData=%+v", schemaData)
	}
	report := schemaData["reportIssue"].(map[string]any)
	if report["repository"] != "t128n/msoutlook-mcp" {
		t.Fatalf("report=%+v", report)
	}
	instructions := report["instructions"].(string)
	if !strings.Contains(instructions, "t128n/msoutlook-mcp") || !strings.Contains(strings.ToLower(instructions), "do not include") {
		t.Fatalf("instructions=%s", instructions)
	}
	template := report["template"].(string)
	for _, expected := range []string{"schema_fail", "API_SCHEMA_CHANGED", "0.3.1", "Microsoft Graph v1.0 /me/messages", "Expected array in Graph response.value"} {
		if !strings.Contains(template, expected) {
			t.Fatalf("template missing %q: %s", expected, template)
		}
	}
	parsedURL, err := url.Parse(report["newIssueUrl"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if parsedURL.Scheme+"://"+parsedURL.Host+parsedURL.Path != "https://github.com/t128n/msoutlook-mcp/issues/new" {
		t.Fatalf("url=%s", parsedURL.String())
	}
	query := parsedURL.Query()
	for key, expected := range map[string]string{
		"template":        "bug_report.yml",
		"diagnostic_code": "API_SCHEMA_CHANGED",
		"tool_name":       "schema_fail",
		"api_backend":     "Microsoft Graph v1.0",
	} {
		if query.Get(key) != expected {
			t.Fatalf("query %s=%q expected %q", key, query.Get(key), expected)
		}
	}
	if !strings.Contains(query.Get("title"), "API_SCHEMA_CHANGED") {
		t.Fatalf("title=%q", query.Get("title"))
	}
	if !strings.Contains(query.Get("error_details"), "Expected array in Graph response.value") {
		t.Fatalf("error_details=%q", query.Get("error_details"))
	}
	if !strings.Contains(query.Get("environment"), "0.3.1") || !strings.Contains(query.Get("environment"), runtime.Version()) {
		t.Fatalf("environment=%q", query.Get("environment"))
	}
	if query.Has("body") {
		t.Fatal("body param should be absent")
	}

	crashData := registry.Call("crash_fail", map[string]any{}).Data.(map[string]any)
	if crashData["error"] != "INTERNAL_ERROR" || crashData["docsUrl"] != diagnostics.DiagnosticDocsBase+"unknown" {
		t.Fatalf("crashData=%+v", crashData)
	}
	crashReport := crashData["reportIssue"].(map[string]any)
	if !strings.Contains(crashReport["template"].(string), "crash_fail") {
		t.Fatalf("template=%s", crashReport["template"])
	}
	crashURL, _ := url.Parse(crashReport["newIssueUrl"].(string))
	crashQuery := crashURL.Query()
	if crashQuery.Get("diagnostic_code") != "UNKNOWN" || crashQuery.Get("tool_name") != "crash_fail" || crashQuery.Get("api_backend") != "Unknown" || !strings.Contains(crashQuery.Get("error_details"), "Unexpected null pointer") {
		t.Fatalf("crash query=%v", crashQuery)
	}
}

func TestRedactsSecretsInErrorResponses(t *testing.T) {
	jwt := "eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJ1c2VyMTIzIn0.c2lnbmF0dXJl"
	bearer := "Bearer secret-oauth-token-xyz"
	cookie := "Set-Cookie: sessionid=super-secret-cookie-value; HttpOnly"
	email := "alice.smith@contoso.com"
	secretSubject := "Confidential Merger Plan"
	secretBody := "Private email body contents"
	registry := NewToolRegistry([]ToolDefinition{
		Tool("api_fail", "fails with sensitive upstream error", map[string]any{}, func(args map[string]any) ToolResponse {
			return Fail(string(types.APIError), "HTTP 500 for "+email+" with "+bearer+" and "+jwt+" ("+cookie+")", map[string]any{
				"subject": secretSubject,
				"body":    secretBody,
				"headers": map[string]any{"Authorization": bearer},
			})
		}),
	}, struct{ Version string }{"0.3.1"})
	res := registry.Call("api_fail", map[string]any{})
	if !res.IsError {
		t.Fatal("expected error")
	}
	data := res.Data.(map[string]any)
	serialized := string(mustJSON(data))
	for _, secret := range []string{jwt, "secret-oauth-token-xyz", "super-secret-cookie-value", email, secretSubject, secretBody} {
		if strings.Contains(serialized, secret) {
			t.Fatalf("serialized contains %q: %s", secret, serialized)
		}
	}
	message := data["message"].(string)
	if !strings.Contains(message, "[REDACTED_EMAIL]") || !strings.Contains(message, "Bearer [REDACTED]") || !strings.Contains(message, "[REDACTED_JWT]") {
		t.Fatalf("message=%s", message)
	}
	if data["subject"] != "[REDACTED]" || data["body"] != "[REDACTED]" {
		t.Fatalf("data=%+v", data)
	}
	if data["headers"].(map[string]any)["Authorization"] != "[REDACTED]" {
		t.Fatalf("headers=%+v", data["headers"])
	}
	report := data["reportIssue"].(map[string]any)
	if strings.Contains(report["template"].(string), "secret-oauth-token-xyz") || strings.Contains(report["newIssueUrl"].(string), "secret-oauth-token-xyz") {
		t.Fatalf("report leaked token: %+v", report)
	}
}
