package utils

import (
	"bytes"
	"encoding/json"
	"strings"
)

// JSONStringify formats a value like JSON.stringify(value, null, indent) without HTML escaping.
func JSONStringify(value any, indent string) string {
	if value == nil {
		return "null"
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if indent != "" {
		enc.SetIndent("", indent)
	}
	if err := enc.Encode(value); err != nil {
		return ""
	}
	return strings.TrimSuffix(buf.String(), "\n")
}
