package outlook

import (
	"encoding/json"
	"strings"
	"testing"

	"goutlook/internal/mcp"
	"pgregory.net/rapid"
)

func errorToolResult(text string) mcp.ToolResult {
	return mcp.ToolResult{
		IsError: true,
		Content: []mcp.Content{{Type: "text", Text: text}},
	}
}

func TestParseToolErrorArbitraryTextNeverPanics(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		text := rapid.String().Draw(t, "text")
		err := parseToolError(errorToolResult(text))
		if err == nil {
			t.Fatalf("parseToolError returned nil for %q", text)
		}
		e, ok := err.(*Error)
		if !ok {
			t.Fatalf("got %T, want *Error", err)
		}
		if e.Code == "" {
			t.Fatalf("empty code for %q", text)
		}
		if e.Error() == "" {
			t.Fatalf("empty Error() for %q", text)
		}
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			if e.Code != CodeInternal {
				t.Fatalf("empty text code = %q, want %q", e.Code, CodeInternal)
			}
			return
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(trimmed), &raw); err != nil || raw == nil {
			if e.Code != CodeInternal {
				t.Fatalf("invalid JSON code = %q, want %q (text %q)", e.Code, CodeInternal, text)
			}
			if e.Message != trimmed {
				t.Fatalf("invalid JSON message = %q, want %q", e.Message, trimmed)
			}
		}
	})
}

func TestParseToolErrorStructuredRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		code := "X_" + rapid.StringMatching(`[A-Z_]{1,18}`).Draw(t, "code")
		message := rapid.StringMatching(`[ -~]{0,40}`).Draw(t, "message")
		hint := rapid.StringMatching(`[ -~]{0,40}`).Draw(t, "hint")
		suggestions := rapid.SliceOfN(rapid.StringMatching(`[a-zA-Z0-9 _-]{1,20}`), 0, 3).Draw(t, "suggestions")
		retryable := rapid.Bool().Draw(t, "retryable")

		payload := map[string]any{
			"error":       code,
			"message":     message,
			"suggestions": suggestions,
			"retryable":   retryable,
			"hint":        hint,
		}
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal fixture: %v", err)
		}
		got := parseToolError(errorToolResult(string(b)))
		e, ok := got.(*Error)
		if !ok {
			t.Fatalf("got %T, want *Error", got)
		}
		if e.Code != code {
			t.Fatalf("code = %q, want %q", e.Code, code)
		}
		if e.Message != message {
			t.Fatalf("message = %q, want %q", e.Message, message)
		}
		if e.Hint != hint {
			t.Fatalf("hint = %q, want %q", e.Hint, hint)
		}
		if e.Retryable != retryable {
			t.Fatalf("retryable = %v, want %v", e.Retryable, retryable)
		}
		if len(e.Suggestions) != len(suggestions) {
			t.Fatalf("suggestions = %v, want %v", e.Suggestions, suggestions)
		}
		for i := range suggestions {
			if e.Suggestions[i] != suggestions[i] {
				t.Fatalf("suggestions[%d] = %q, want %q", i, e.Suggestions[i], suggestions[i])
			}
		}
	})
}

func TestParseToolErrorArbitraryJSONShapes(t *testing.T) {
	keys := []string{"error", "message", "suggestions", "retryable", "hint", "extra"}
	rapid.Check(t, func(t *rapid.T) {
		m := map[string]any{}
		n := rapid.IntRange(0, 6).Draw(t, "n")
		for i := 0; i < n; i++ {
			k := keys[rapid.IntRange(0, len(keys)-1).Draw(t, "k")]
			switch rapid.IntRange(0, 5).Draw(t, "vtype") {
			case 0:
				m[k] = rapid.String().Draw(t, "s")
			case 1:
				m[k] = rapid.IntRange(-100, 100).Draw(t, "i")
			case 2:
				m[k] = rapid.Bool().Draw(t, "b")
			case 3:
				m[k] = nil
			case 4:
				m[k] = []any{rapid.String().Draw(t, "as"), rapid.IntRange(0, 10).Draw(t, "ai")}
			case 5:
				m[k] = map[string]any{"nested": rapid.Bool().Draw(t, "nb")}
			}
		}
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatalf("marshal fixture: %v", err)
		}
		got := parseToolError(errorToolResult(string(b)))
		if got == nil {
			t.Fatalf("nil error")
		}
		e, ok := got.(*Error)
		if !ok {
			t.Fatalf("got %T, want *Error", got)
		}
		if e.Code == "" {
			t.Fatalf("empty code for %s", string(b))
		}
		if e.Error() == "" {
			t.Fatalf("empty Error() for %s", string(b))
		}
	})
}

func TestParseToolErrorCases(t *testing.T) {
	t.Run("full structured error", func(t *testing.T) {
		res := errorToolResult(`{
			"error":"CONFIRM_REQUIRED",
			"message":"confirm must be true",
			"suggestions":["Call send_draft with confirm=true."],
			"retryable":true,
			"hint":"Retry with confirm=true."
		}`)
		err := parseToolError(res)
		e, ok := err.(*Error)
		if !ok {
			t.Fatalf("got %T", err)
		}
		if e.Code != CodeConfirmRequired || e.Message != "confirm must be true" ||
			len(e.Suggestions) != 1 || e.Suggestions[0] != "Call send_draft with confirm=true." ||
			!e.Retryable || e.Hint != "Retry with confirm=true." {
			t.Fatalf("decoded = %+v", e)
		}
		if e.Error() != "confirm must be true" {
			t.Fatalf("Error() = %q", e.Error())
		}
	})

	t.Run("invalid json falls back", func(t *testing.T) {
		for _, text := range []string{"boom", `{"error":"X"`, "[1,2,3]", `null`, `"just a string"`} {
			err := parseToolError(errorToolResult(text))
			e, ok := err.(*Error)
			if !ok {
				t.Fatalf("%q: got %T", text, err)
			}
			if e.Code != CodeInternal || e.Message != text {
				t.Fatalf("%q: decoded %+v, want code=%q message=%q", text, e, CodeInternal, text)
			}
		}
	})

	t.Run("missing code becomes internal", func(t *testing.T) {
		err := parseToolError(errorToolResult(`{"message":"something odd"}`))
		e := err.(*Error)
		if e.Code != CodeInternal || e.Message != "something odd" {
			t.Fatalf("decoded = %+v", e)
		}
	})

	t.Run("non-string fields ignored", func(t *testing.T) {
		err := parseToolError(errorToolResult(`{"error":123,"message":false,"suggestions":"no","retryable":"yes","hint":5}`))
		e := err.(*Error)
		if e.Code != CodeInternal {
			t.Fatalf("code = %q, want %q", e.Code, CodeInternal)
		}
		if e.Retryable || len(e.Suggestions) != 0 || e.Hint != "" {
			t.Fatalf("unexpected fields: %+v", e)
		}
	})

	t.Run("unknown code preserved", func(t *testing.T) {
		err := parseToolError(errorToolResult(`{"error":"SOMETHING_NEW","message":"new failure"}`))
		e := err.(*Error)
		if e.Code != "SOMETHING_NEW" || e.Message != "new failure" {
			t.Fatalf("decoded = %+v", e)
		}
	})

	t.Run("empty content", func(t *testing.T) {
		err := parseToolError(mcp.ToolResult{IsError: true})
		e := err.(*Error)
		if e.Code != CodeInternal || e.Error() == "" {
			t.Fatalf("decoded = %+v", e)
		}
	})

	t.Run("picks first text block", func(t *testing.T) {
		res := mcp.ToolResult{
			IsError: true,
			Content: []mcp.Content{
				{Type: "image"},
				{Type: "text", Text: `{"error":"AUTH_EXPIRED","message":"expired"}`},
				{Type: "text", Text: `{"error":"OTHER","message":"second"}`},
			},
		}
		e := parseToolError(res).(*Error)
		if e.Code != CodeAuthExpired || e.Message != "expired" {
			t.Fatalf("decoded = %+v", e)
		}
	})

	t.Run("falls back to first block text", func(t *testing.T) {
		res := mcp.ToolResult{
			IsError: true,
			Content: []mcp.Content{{Type: "text/html", Text: `{"error":"LOGIN_FAILED","message":"bad"}`}},
		}
		e := parseToolError(res).(*Error)
		if e.Code != CodeLoginFailed || e.Message != "bad" {
			t.Fatalf("decoded = %+v", e)
		}
	})
}
