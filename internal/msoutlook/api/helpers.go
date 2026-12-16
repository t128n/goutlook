package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf16"

	"goutlook/internal/msoutlook/types"
)

func encodeURIComponent(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

type queryPair struct{ key, value string }

func buildQuery(pairs ...queryPair) string {
	parts := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		parts = append(parts, url.QueryEscape(pair.key)+"="+url.QueryEscape(pair.value))
	}
	return strings.Join(parts, "&")
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0
	case int:
		return x != 0
	case int64:
		return x != 0
	default:
		return true
	}
}

func getMap(m map[string]any, keys ...string) map[string]any {
	if m == nil {
		return nil
	}
	for _, key := range keys {
		if v, ok := m[key]; ok && truthy(v) {
			if mm, ok := v.(map[string]any); ok {
				return mm
			}
		}
	}
	return nil
}

func getString(m map[string]any, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, key := range keys {
		if v, ok := m[key]; ok && truthy(v) {
			if s, ok := v.(string); ok {
				return s
			}
			return fmt.Sprint(v)
		}
	}
	return ""
}

func firstTruthyValue(m map[string]any, keys ...string) any {
	if m == nil {
		return nil
	}
	var last any
	found := false
	for _, key := range keys {
		if v, ok := m[key]; ok {
			last = v
			found = true
			if truthy(v) {
				return v
			}
		}
	}
	if found {
		return last
	}
	return nil
}

func getAny(m map[string]any, keys ...string) any {
	if m == nil {
		return nil
	}
	for _, key := range keys {
		if v, ok := m[key]; ok && truthy(v) {
			return v
		}
	}
	return nil
}

func coalesceBool(m map[string]any, keys ...string) bool {
	if m == nil {
		return false
	}
	for _, key := range keys {
		if v, ok := m[key]; ok && v != nil {
			b, _ := v.(bool)
			return b
		}
	}
	return false
}

func coalesceNumber(m map[string]any, keys ...string) any {
	if m == nil {
		return nil
	}
	for _, key := range keys {
		if v, ok := m[key]; ok && v != nil {
			return v
		}
	}
	return nil
}

func asNumber(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case json.Number:
		f, _ := x.Float64()
		return f
	default:
		return 0
	}
}

func asArray(v any) []any {
	if arr, ok := v.([]any); ok {
		return arr
	}
	return nil
}

func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func slicesToStrings(v any) []string {
	switch arr := v.(type) {
	case []string:
		out := make([]string, len(arr))
		copy(out, arr)
		return out
	case []any:
		out := make([]string, 0, len(arr))
		for _, item := range arr {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return []string{}
	}
}

var (
	htmlTagPattern   = regexp.MustCompile(`<[^>]+>`)
	whitespaceRegexp = regexp.MustCompile(`\s+`)
)

func stripHTML(value string) string {
	replaced := htmlTagPattern.ReplaceAllString(value, " ")
	replaced = whitespaceRegexp.ReplaceAllString(replaced, " ")
	return strings.TrimSpace(replaced)
}

func jsSubstring(s string, maxUnits int) string {
	if maxUnits <= 0 {
		return ""
	}
	units := utf16.Encode([]rune(s))
	if len(units) <= maxUnits {
		return s
	}
	return string(utf16.Decode(units[:maxUnits]))
}

func jsLength(s string) int {
	return len(utf16.Encode([]rune(s)))
}

func expectGraphList(data any, context string) types.Result[[]any] {
	m, ok := data.(map[string]any)
	if !ok {
		return types.Err[[]any](types.CreateError(
			types.APISchemaChanged,
			fmt.Sprintf("Unexpected response shape from %s: missing expected \"value\" array.", context),
			types.ErrorOptions{Retryable: types.BoolPtr(false)},
		))
	}
	value, ok := m["value"].([]any)
	if !ok {
		return types.Err[[]any](types.CreateError(
			types.APISchemaChanged,
			fmt.Sprintf("Unexpected response shape from %s: missing expected \"value\" array.", context),
			types.ErrorOptions{Retryable: types.BoolPtr(false)},
		))
	}
	return types.Ok(value)
}

func readAttachmentBytesFromDataURL(data string) ([]byte, error) {
	return io.ReadAll(strings.NewReader(data))
}
