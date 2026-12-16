package tools

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

func RequireString(args map[string]any, key string) string {
	value, exists := args[key]
	if !exists {
		panic(&ToolArgumentError{Message: fmt.Sprintf("%s must be a non-empty string", key)})
	}
	s, ok := value.(string)
	if !ok || strings.TrimSpace(s) == "" {
		panic(&ToolArgumentError{Message: fmt.Sprintf("%s must be a non-empty string", key)})
	}
	return strings.TrimSpace(s)
}

func OptionalString(args map[string]any, key string) string {
	value, exists := args[key]
	if !exists || value == nil {
		return ""
	}
	s, ok := value.(string)
	if !ok {
		panic(&ToolArgumentError{Message: fmt.Sprintf("%s must be a string", key)})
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

func Integer(args map[string]any, key string, fallback, min, max int) int {
	value, exists := args[key]
	if !exists || value == nil {
		return fallback
	}
	if s, ok := value.(string); ok && s == "" {
		return fallback
	}
	parsed, ok := jsNumber(value)
	if !ok || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed != math.Trunc(parsed) {
		panic(&ToolArgumentError{Message: fmt.Sprintf("%s must be an integer", key)})
	}
	if parsed < float64(min) || parsed > float64(max) {
		panic(&ToolArgumentError{Message: fmt.Sprintf("%s must be between %d and %d", key, min, max)})
	}
	return int(parsed)
}

func Boolean(args map[string]any, key string, fallback bool) bool {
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
	panic(&ToolArgumentError{Message: fmt.Sprintf("%s must be true or false", key)})
}

var listSplitPattern = regexp.MustCompile(`[,;]`)

func StringList(args map[string]any, key string) []string {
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
				panic(&ToolArgumentError{Message: fmt.Sprintf("%s must be a list of strings", key)})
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
		panic(&ToolArgumentError{Message: fmt.Sprintf("%s must be a list of strings", key)})
	}
}

func OneOf(args map[string]any, key string, allowed []string, fallback string) string {
	value, exists := args[key]
	if !exists || value == nil {
		return fallback
	}
	s, ok := value.(string)
	if !ok {
		panic(&ToolArgumentError{Message: fmt.Sprintf("%s must be one of: %s", key, strings.Join(allowed, ", "))})
	}
	if s == "" {
		return fallback
	}
	for _, candidate := range allowed {
		if s == candidate {
			return s
		}
	}
	panic(&ToolArgumentError{Message: fmt.Sprintf("%s must be one of: %s", key, strings.Join(allowed, ", "))})
}

func RequireConfirm(args map[string]any) {
	if confirm, ok := args["confirm"].(bool); !ok || !confirm {
		panic(&ToolArgumentError{Message: "confirm must be true for this state-changing operation"})
	}
}

func SchemaObject(properties map[string]any, required []string) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{
		"type":       "object",
		"properties": properties,
		"required":   required,
	}
}

func mergeExtra(base map[string]any, extra map[string]any) map[string]any {
	for k, v := range extra {
		base[k] = v
	}
	return base
}

func StringProp(description string, extra ...map[string]any) map[string]any {
	prop := map[string]any{"type": "string", "description": description}
	if len(extra) > 0 {
		mergeExtra(prop, extra[0])
	}
	return prop
}

func NumberProp(description string, extra ...map[string]any) map[string]any {
	prop := map[string]any{"type": "integer", "description": description}
	if len(extra) > 0 {
		mergeExtra(prop, extra[0])
	}
	return prop
}

func BooleanProp(description string, extra ...map[string]any) map[string]any {
	prop := map[string]any{"type": "boolean", "description": description}
	if len(extra) > 0 {
		mergeExtra(prop, extra[0])
	}
	return prop
}

func ArrayProp(description string, extra ...map[string]any) map[string]any {
	prop := map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": description}
	if len(extra) > 0 {
		mergeExtra(prop, extra[0])
	}
	return prop
}
