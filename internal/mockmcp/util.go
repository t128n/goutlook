package mockmcp

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf16"
)

const isoLayout = "2006-01-02T15:04:05.000Z"

func formatTime(t time.Time) string {
	return t.UTC().Format(isoLayout)
}

var isoLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05.000Z",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04:05.000",
	"2006-01-02 15:04:05",
	"2006-01-02",
}

func parseISOTime(value string) (time.Time, error) {
	trimmed := strings.TrimSpace(value)
	for _, layout := range isoLayouts {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, &time.ParseError{Layout: time.RFC3339, Value: value}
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

func jsLength(s string) int {
	return len(utf16.Encode([]rune(s)))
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

func truncateBody(body string, maxBodyBytes int) string {
	if maxBodyBytes == 0 || jsLength(body) <= maxBodyBytes {
		return body
	}
	return jsSubstring(body, maxBodyBytes)
}

func uniqueStrings(items []string, exclude ...string) []string {
	seen := make(map[string]bool)
	for _, ex := range exclude {
		seen[strings.ToLower(strings.TrimSpace(ex))] = true
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, trimmed)
	}
	return out
}
