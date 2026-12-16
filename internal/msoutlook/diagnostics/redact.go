package diagnostics

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

var (
	bearerPattern   = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9\-._~+/]+=*`)
	jwtPattern      = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*\b`)
	cookieHeader    = regexp.MustCompile(`(?i)\b(set-cookie|cookie)\s*:\s*[^\r\n]*`)
	emailPattern    = regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b`)
	sensitiveParam  = regexp.MustCompile(`(?i)\b(access_token|refresh_token|id_token|client_secret|password|secret|api_key|apikey|token|authorization)=([^&\s"']+)`)
	guidPathPattern = regexp.MustCompile(`(?i)(login\.microsoftonline\.com\/|\/(?:tenants?|users?)\/)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
)

var sensitiveKeys = map[string]bool{
	"authorization": true, "cookie": true, "setcookie": true, "token": true,
	"accesstoken": true, "refreshtoken": true, "idtoken": true, "secret": true,
	"clientsecret": true, "password": true, "apikey": true, "xanchormailbox": true,
	"email": true, "emailaddress": true, "from": true, "sender": true, "to": true,
	"cc": true, "bcc": true, "recipients": true, "torecipients": true,
	"ccrecipients": true, "bccrecipients": true, "subject": true, "body": true,
	"bodypreview": true, "tenantid": true, "userid": true,
}

func normalizeKey(key string) string {
	lower := strings.ToLower(key)
	lower = strings.ReplaceAll(lower, "-", "")
	lower = strings.ReplaceAll(lower, "_", "")
	return lower
}

// RedactString replaces secrets and PII from free-form text before it leaves the process.
func RedactString(input string) string {
	out := bearerPattern.ReplaceAllString(input, "Bearer [REDACTED]")
	out = jwtPattern.ReplaceAllString(out, "[REDACTED_JWT]")
	out = cookieHeader.ReplaceAllString(out, "${1}: [REDACTED]")
	out = emailPattern.ReplaceAllString(out, "[REDACTED_EMAIL]")
	out = sensitiveParam.ReplaceAllString(out, "${1}=[REDACTED]")
	out = guidPathPattern.ReplaceAllString(out, "${1}[REDACTED_GUID]")
	return out
}

type seenSet map[uintptr]bool

// RedactValue recursively redacts strings and sensitive fields in structured details.
func RedactValue(value any) any {
	return redactValueSeen(value, make(seenSet))
}

func redactValueSeen(value any, seen seenSet) any {
	if value == nil {
		return nil
	}
	if s, ok := value.(string); ok {
		return RedactString(s)
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Pointer:
		if rv.IsNil() {
			return nil
		}
	case reflect.Map, reflect.Slice, reflect.Array:
		// handled below
	default:
		if err, ok := value.(error); ok {
			return map[string]any{
				"name":    "Error",
				"message": RedactString(err.Error()),
			}
		}
		return value
	}
	if err, ok := value.(error); ok {
		return map[string]any{
			"name":    "Error",
			"message": RedactString(err.Error()),
		}
	}
	// Circular reference detection uses the underlying pointer for maps/slices.
	ptr := uintptr(0)
	if rv.Kind() == reflect.Map || rv.Kind() == reflect.Slice || rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return value
		}
		ptr = rv.Pointer()
		if ptr != 0 {
			if seen[ptr] {
				return "[Circular]"
			}
			seen[ptr] = true
		}
	}

	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, entry := range v {
			if sensitiveKeys[normalizeKey(key)] {
				out[key] = "[REDACTED]"
			} else {
				out[key] = redactValueSeen(entry, seen)
			}
		}
		return out
	case map[string]string:
		out := make(map[string]any, len(v))
		for key, entry := range v {
			if sensitiveKeys[normalizeKey(key)] {
				out[key] = "[REDACTED]"
			} else {
				out[key] = RedactString(entry)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = redactValueSeen(item, seen)
		}
		return out
	case []string:
		out := make([]string, len(v))
		for i, item := range v {
			out[i] = RedactString(item)
		}
		return out
	}

	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = redactValueSeen(rv.Index(i).Interface(), seen)
		}
		return out
	case reflect.Map:
		out := make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			key := fmt.Sprint(iter.Key().Interface())
			if sensitiveKeys[normalizeKey(key)] {
				out[key] = "[REDACTED]"
			} else {
				out[key] = redactValueSeen(iter.Value().Interface(), seen)
			}
		}
		return out
	case reflect.Pointer:
		return redactValueSeen(rv.Elem().Interface(), seen)
	}
	return value
}
