package types

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ErrorCode is the diagnostic error taxonomy for MCP operations.
type ErrorCode string

const (
	AuthRequired     ErrorCode = "AUTH_REQUIRED"
	AuthExpired      ErrorCode = "AUTH_EXPIRED"
	AccessDenied     ErrorCode = "ACCESS_DENIED"
	RateLimited      ErrorCode = "RATE_LIMITED"
	NotFound         ErrorCode = "NOT_FOUND"
	InvalidInput     ErrorCode = "INVALID_INPUT"
	APIError         ErrorCode = "API_ERROR"
	APISchemaChanged ErrorCode = "API_SCHEMA_CHANGED"
	BrowserError     ErrorCode = "BROWSER_ERROR"
	NetworkError     ErrorCode = "NETWORK_ERROR"
	Timeout          ErrorCode = "TIMEOUT"
	GuardrailBlocked ErrorCode = "GUARDRAIL_BLOCKED"
	Unknown          ErrorCode = "UNKNOWN"
)

// AllErrorCodes preserves the catalog order.
var AllErrorCodes = []ErrorCode{
	AuthRequired,
	AuthExpired,
	AccessDenied,
	RateLimited,
	NotFound,
	InvalidInput,
	APIError,
	APISchemaChanged,
	BrowserError,
	NetworkError,
	Timeout,
	GuardrailBlocked,
	Unknown,
}

type ErrorOptions struct {
	Retryable    *bool
	RetryAfterMs *int64
	Suggestions  []string
}

// McpError matches the internal error shape used by the TypeScript runtime.
type McpError struct {
	Code         ErrorCode `json:"code"`
	Message      string    `json:"message"`
	Retryable    bool      `json:"retryable"`
	RetryAfterMs *int64    `json:"retryAfterMs,omitempty"`
	Suggestions  []string  `json:"suggestions"`
}

func (e *McpError) Error() string { return e.Message }

func CreateError(code ErrorCode, message string, opts ...ErrorOptions) *McpError {
	var o ErrorOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	retryable := isRetryableByDefault(code)
	if o.Retryable != nil {
		retryable = *o.Retryable
	}
	suggestions := o.Suggestions
	if suggestions == nil {
		suggestions = defaultSuggestions(code)
	}
	return &McpError{
		Code:         code,
		Message:      message,
		Retryable:    retryable,
		RetryAfterMs: o.RetryAfterMs,
		Suggestions:  suggestions,
	}
}

func BoolPtr(v bool) *bool    { return &v }
func Int64Ptr(v int64) *int64 { return &v }

func isRetryableByDefault(code ErrorCode) bool {
	switch code {
	case RateLimited, NetworkError, Timeout, APIError:
		return true
	default:
		return false
	}
}

func defaultSuggestions(code ErrorCode) []string {
	switch code {
	case AuthRequired, AuthExpired:
		return []string{"Call outlook_login to authenticate with Microsoft Outlook."}
	case RateLimited:
		return []string{"Wait before retrying.", "Reduce request frequency."}
	case GuardrailBlocked:
		return []string{"Check recipient allowlist or set confirm=true / allow-send config."}
	case NotFound:
		return []string{"Verify the ID or search query and ensure the item exists."}
	case InvalidInput:
		return []string{"Check the input arguments and parameter constraints."}
	default:
		return []string{"Verify input arguments and try again."}
	}
}

var schemaChangedPattern = regexp.MustCompile(`(?i)schema|unexpected response shape|missing expected|invalid json|unexpected token`)

func ClassifyHTTPError(status int, message string) ErrorCode {
	switch status {
	case 401:
		return AuthExpired
	case 403:
		return AccessDenied
	case 404:
		return NotFound
	case 429:
		return RateLimited
	case 400, 422:
		return InvalidInput
	}
	if status >= 500 {
		return APIError
	}
	if message != "" && schemaChangedPattern.MatchString(message) {
		return APISchemaChanged
	}
	if strings.Contains(message, "timeout") {
		return Timeout
	}
	if strings.Contains(message, "network") || strings.Contains(message, "ECONNRESET") {
		return NetworkError
	}
	return Unknown
}

func ExtractRetryAfter(headers http.Header) *int64 {
	if headers == nil {
		return nil
	}
	retryAfter := headers.Get("Retry-After")
	if retryAfter == "" {
		return nil
	}
	trimmed := strings.TrimSpace(retryAfter)
	if trimmed != "" {
		i := 0
		if trimmed[0] == '+' || trimmed[0] == '-' {
			i = 1
		}
		j := i
		for j < len(trimmed) && trimmed[j] >= '0' && trimmed[j] <= '9' {
			j++
		}
		if j > i {
			if seconds, err := strconv.Atoi(trimmed[:j]); err == nil {
				ms := int64(seconds) * 1000
				return &ms
			}
		}
	}
	if date, err := http.ParseTime(retryAfter); err == nil {
		ms := date.UnixMilli() - time.Now().UnixMilli()
		if ms < 0 {
			ms = 0
		}
		return &ms
	}
	// JS Date.parse also accepts a few non-HTTP-date forms; try RFC3339-like.
	if t, err := time.Parse(time.RFC1123, retryAfter); err == nil {
		ms := t.UnixMilli() - time.Now().UnixMilli()
		if ms < 0 {
			ms = 0
		}
		return &ms
	}
	return nil
}

func StringOf(v any) string {
	switch x := v.(type) {
	case nil:
		return "undefined"
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprint(x)
	}
}
