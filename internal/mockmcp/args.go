package mockmcp

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Argument parsing helpers mirror the validation semantics of the real
// msoutlook-mcp server (internal/tools/args.go). Errors are raised by
// panicking with *mcpError and recovered at the tools/call boundary.

func requireString(args map[string]any, key string) string {
	value, exists := args[key]
	if !exists {
		panic(errInvalid(fmt.Sprintf("%s must be a non-empty string", key)))
	}
	s, ok := value.(string)
	if !ok || strings.TrimSpace(s) == "" {
		panic(errInvalid(fmt.Sprintf("%s must be a non-empty string", key)))
	}
	return strings.TrimSpace(s)
}

func optionalString(args map[string]any, key string) string {
	value, exists := args[key]
	if !exists || value == nil {
		return ""
	}
	s, ok := value.(string)
	if !ok {
		panic(errInvalid(fmt.Sprintf("%s must be a string", key)))
	}
	return strings.TrimSpace(s)
}

func jsNumber(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0, true
		}
		if strings.HasPrefix(trimmed, "0x") || strings.HasPrefix(trimmed, "0X") {
			if n, err := strconv.ParseInt(trimmed[2:], 16, 64); err == nil {
				return float64(n), true
			}
			return 0, false
		}
		f, err := strconv.ParseFloat(trimmed, 64)
		if err != nil {
			return 0, false
		}
		return f, true
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	case nil:
		return 0, true
	default:
		return 0, false
	}
}

func integerArg(args map[string]any, key string, fallback, min, max int) int {
	value, exists := args[key]
	if !exists || value == nil {
		return fallback
	}
	if s, ok := value.(string); ok && s == "" {
		return fallback
	}
	parsed, ok := jsNumber(value)
	if !ok || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed != math.Trunc(parsed) {
		panic(errInvalid(fmt.Sprintf("%s must be an integer", key)))
	}
	if parsed < float64(min) || parsed > float64(max) {
		panic(errInvalid(fmt.Sprintf("%s must be between %d and %d", key, min, max)))
	}
	return int(parsed)
}

func booleanArg(args map[string]any, key string, fallback bool) bool {
	value, exists := args[key]
	if !exists || value == nil {
		return fallback
	}
	if b, ok := value.(bool); ok {
		return b
	}
	if s, ok := value.(string); ok {
		switch s {
		case "true", "1", "on":
			return true
		case "false", "0", "off":
			return false
		}
	}
	panic(errInvalid(fmt.Sprintf("%s must be true or false", key)))
}

var listSplitPattern = regexp.MustCompile(`[,;]`)

func stringListArg(args map[string]any, key string) []string {
	value, exists := args[key]
	if !exists || value == nil {
		return []string{}
	}
	if s, ok := value.(string); ok && s == "" {
		return []string{}
	}
	switch v := value.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				panic(errInvalid(fmt.Sprintf("%s must be a list of strings", key)))
			}
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	case []string:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if trimmed := strings.TrimSpace(item); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	case string:
		parts := listSplitPattern.Split(v, -1)
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	default:
		panic(errInvalid(fmt.Sprintf("%s must be a list of strings", key)))
	}
}

func oneOfArg(args map[string]any, key string, allowed []string, fallback string) string {
	value, exists := args[key]
	if !exists || value == nil {
		return fallback
	}
	s, ok := value.(string)
	if !ok {
		panic(errInvalid(fmt.Sprintf("%s must be one of: %s", key, strings.Join(allowed, ", "))))
	}
	if s == "" {
		return fallback
	}
	for _, candidate := range allowed {
		if s == candidate {
			return s
		}
	}
	panic(errInvalid(fmt.Sprintf("%s must be one of: %s", key, strings.Join(allowed, ", "))))
}

func confirmArg(args map[string]any) bool {
	return booleanArg(args, "confirm", false)
}

func splitRecipients(value string) []string {
	if value == "" {
		return []string{}
	}
	value = strings.ReplaceAll(value, "\n", ",")
	value = strings.ReplaceAll(value, ";", ",")
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func splitCommaSemicolon(value string) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ';' })
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
