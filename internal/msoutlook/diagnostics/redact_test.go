package diagnostics

import (
	"strings"
	"testing"
)

func TestRedactStringTokensAndJWT(t *testing.T) {
	jwt := "eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c"
	input := "Authorization: Bearer " + jwt + " failed; raw=" + jwt
	result := RedactString(input)
	if strings.Contains(result, "eyJhbGci") || strings.Contains(result, "SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c") {
		t.Fatalf("result=%s", result)
	}
	if !strings.Contains(result, "Bearer [REDACTED]") || !strings.Contains(result, "[REDACTED_JWT]") {
		t.Fatalf("result=%s", result)
	}
}

func TestRedactStringCookiesEmailsAndSensitiveParams(t *testing.T) {
	input := strings.Join([]string{
		"Cookie: ESTSAUTH=secret-cookie-123; rtFa=abc",
		"set-cookie: FedAuth=xyz; Path=/; HttpOnly",
		"Failed for alice.smith@contoso.com and bob+tag@example.co.uk",
		"https://login.microsoftonline.com/common/oauth2/v2.0/token?access_token=tok123&refresh_token=ref456&client_secret=sec789",
		"X-AnchorMailbox: alice.smith@contoso.com",
	}, "\n")
	result := RedactString(input)
	for _, secret := range []string{"secret-cookie-123", "FedAuth=xyz", "alice.smith@contoso.com", "bob+tag@example.co.uk", "tok123", "ref456", "sec789"} {
		if strings.Contains(result, secret) {
			t.Fatalf("result still contains %q: %s", secret, result)
		}
	}
	if !strings.Contains(result, "Cookie: [REDACTED]") || !strings.Contains(result, "set-cookie: [REDACTED]") || !strings.Contains(result, "[REDACTED_EMAIL]") {
		t.Fatalf("result=%s", result)
	}
}

func TestRedactStringGUIDPaths(t *testing.T) {
	tenantGuid := "12345678-90ab-cdef-1234-567890abcdef"
	userGuid := "ABCDEF12-3456-7890-ABCD-EF1234567890"
	tenantGuid2 := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	input := strings.Join([]string{
		"https://login.microsoftonline.com/" + tenantGuid + "/oauth2/v2.0/token",
		"https://graph.microsoft.com/v1.0/users/" + userGuid + "/messages",
		"https://api.example.com/tenants/" + tenantGuid2 + "/config",
		"https://login.microsoftonline.com/common/oauth2/v2.0/authorize",
	}, "\n")
	result := RedactString(input)
	for _, guid := range []string{tenantGuid, userGuid, tenantGuid2} {
		if strings.Contains(result, guid) {
			t.Fatalf("result still contains %s", guid)
		}
	}
	for _, expected := range []string{
		"https://login.microsoftonline.com/[REDACTED_GUID]/oauth2/v2.0/token",
		"https://graph.microsoft.com/v1.0/users/[REDACTED_GUID]/messages",
		"https://api.example.com/tenants/[REDACTED_GUID]/config",
		"https://login.microsoftonline.com/common/oauth2/v2.0/authorize",
	} {
		if !strings.Contains(result, expected) {
			t.Fatalf("missing %q in %s", expected, result)
		}
	}
}

func TestRedactValueRecursesAndHandlesCircular(t *testing.T) {
	payload := map[string]any{
		"status": 500,
		"headers": map[string]any{
			"Authorization":   "Bearer super-secret-token",
			"Set-Cookie":      "ESTSAUTH=abc",
			"X-AnchorMailbox": "user@contoso.com",
			"Content-Type":    "application/json",
		},
		"message": map[string]any{
			"subject":     "Confidential Q4 Merger",
			"bodyPreview": "Private details here",
			"from":        "ceo@contoso.com",
		},
		"details": []any{"Failed for bob@contoso.com"},
	}
	payload["self"] = payload
	redacted := RedactValue(payload).(map[string]any)
	if redacted["status"] != 500 {
		t.Fatalf("status=%v", redacted["status"])
	}
	headers := redacted["headers"].(map[string]any)
	if headers["Authorization"] != "[REDACTED]" || headers["Set-Cookie"] != "[REDACTED]" || headers["X-AnchorMailbox"] != "[REDACTED]" || headers["Content-Type"] != "application/json" {
		t.Fatalf("headers=%+v", headers)
	}
	message := redacted["message"].(map[string]any)
	if message["subject"] != "[REDACTED]" || message["bodyPreview"] != "[REDACTED]" || message["from"] != "[REDACTED]" {
		t.Fatalf("message=%+v", message)
	}
	details := redacted["details"].([]any)
	if details[0] != "Failed for [REDACTED_EMAIL]" {
		t.Fatalf("details=%v", details)
	}
	if redacted["self"] != "[Circular]" {
		t.Fatalf("self=%v", redacted["self"])
	}
}
