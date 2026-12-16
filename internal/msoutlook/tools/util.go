package tools

import (
	"sort"
	"strings"
)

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

func coverage(items []map[string]any) map[string]any {
	dates := make([]string, 0)
	for _, item := range items {
		if value, ok := item["received_time"].(string); ok && value != "" {
			dates = append(dates, value)
		}
	}
	sort.Strings(dates)
	var oldest any
	var newest any
	if len(dates) > 0 {
		oldest = dates[0]
		newest = dates[len(dates)-1]
	}
	return map[string]any{
		"oldest_received": oldest,
		"newest_received": newest,
	}
}
