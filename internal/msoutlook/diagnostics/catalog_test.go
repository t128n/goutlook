package diagnostics

import (
	"strings"
	"testing"

	"goutlook/internal/msoutlook/types"
)

func TestCatalogDefinesEveryErrorCode(t *testing.T) {
	allCodes := types.AllErrorCodes
	if len(DiagnosticCodes) != len(allCodes) {
		t.Fatalf("codes=%d expected=%d", len(DiagnosticCodes), len(allCodes))
	}
	for _, code := range allCodes {
		found := false
		for _, candidate := range DiagnosticCodes {
			if candidate == code {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing code %s", code)
		}
		diag := CreateDiagnostic(code)
		if diag.Code != string(code) {
			t.Fatalf("diag code=%s", diag.Code)
		}
		expectedDocs := "https://t128n.github.io/msoutlook-mcp/reference/errors/#" + strings.ToLower(string(code))
		if diag.Docs != expectedDocs {
			t.Fatalf("docs=%s expected=%s", diag.Docs, expectedDocs)
		}
		if diag.Why == "" || diag.Fix == "" {
			t.Fatalf("empty text for %s", code)
		}
		meta := GetDiagnosticMetadata(code)
		if meta.DocsURL != diag.Docs || meta.Retryable != diag.Data.Retryable || meta.Reportable != diag.Data.Reportable {
			t.Fatalf("meta mismatch for %s", code)
		}
	}
}

func TestReportableClassification(t *testing.T) {
	nonReportable := []types.ErrorCode{
		types.AuthRequired, types.AuthExpired, types.AccessDenied, types.RateLimited,
		types.NotFound, types.InvalidInput, types.Timeout, types.GuardrailBlocked,
	}
	reportable := []types.ErrorCode{
		types.APIError, types.APISchemaChanged, types.BrowserError, types.NetworkError, types.Unknown,
	}
	for _, code := range nonReportable {
		if GetDiagnosticMetadata(code).Reportable {
			t.Fatalf("%s should not be reportable", code)
		}
	}
	for _, code := range reportable {
		if !GetDiagnosticMetadata(code).Reportable {
			t.Fatalf("%s should be reportable", code)
		}
	}
}

func TestCreateDiagnosticRedactsDetailAndCause(t *testing.T) {
	diag := CreateDiagnostic(types.APISchemaChanged, DiagnosticOptions{
		Detail: "Unexpected response for alice@contoso.com with Bearer secret-tok-123",
		Cause: map[string]any{
			"headers": map[string]any{"Authorization": "Bearer secret-tok-123"},
			"email":   "alice@contoso.com",
		},
	})
	if strings.Contains(diag.Why, "alice@contoso.com") || strings.Contains(diag.Why, "secret-tok-123") {
		t.Fatalf("why not redacted: %s", diag.Why)
	}
	if !strings.Contains(diag.Why, "[REDACTED_EMAIL]") || !strings.Contains(diag.Why, "Bearer [REDACTED]") {
		t.Fatalf("why missing markers: %s", diag.Why)
	}
	cause := diag.Cause.(map[string]any)
	headers := cause["headers"].(map[string]any)
	if headers["Authorization"] != "[REDACTED]" || cause["email"] != "[REDACTED]" {
		t.Fatalf("cause=%+v", cause)
	}
}
