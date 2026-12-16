package api

import "strings"

func IsExchangeRestBaseURL(baseURL string) bool {
	return strings.Contains(baseURL, "outlook.office.com")
}

var contentTypeMap = map[string]string{
	"text": "Text",
	"html": "HTML",
}

var attendeeTypeMap = map[string]string{
	"required": "Required",
	"optional": "Optional",
	"resource": "Resource",
}

var flagStatusMap = map[string]string{
	"flagged":    "Flagged",
	"complete":   "Complete",
	"notflagged": "NotFlagged",
}

var odataTypeMap = map[string]string{
	"#microsoft.graph.fileAttachment": "#Microsoft.OutlookServices.FileAttachment",
}

func toPascalKey(key string) string {
	if key == "" || strings.HasPrefix(key, "@") {
		return key
	}
	return strings.ToUpper(key[:1]) + key[1:]
}

func ToExchangeRestPayload(value any, parentKey ...string) any {
	parent := ""
	if len(parentKey) > 0 {
		parent = parentKey[0]
	}
	switch v := value.(type) {
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = ToExchangeRestPayload(item, parent)
		}
		return out
	case []string:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = ToExchangeRestPayload(item, parent)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, val := range v {
			pascalKey := toPascalKey(k)
			if k == "@odata.type" {
				if s, ok := val.(string); ok {
					if mapped, exists := odataTypeMap[s]; exists {
						out[k] = mapped
					} else {
						out[k] = s
					}
					continue
				}
			}
			if pascalKey == "ContentType" {
				if s, ok := val.(string); ok {
					if mapped, exists := contentTypeMap[strings.ToLower(s)]; exists {
						out[pascalKey] = mapped
					} else {
						out[pascalKey] = s
					}
					continue
				}
			}
			if pascalKey == "Type" && parent == "Attendees" {
				if s, ok := val.(string); ok {
					if mapped, exists := attendeeTypeMap[strings.ToLower(s)]; exists {
						out[pascalKey] = mapped
					} else {
						out[pascalKey] = s
					}
					continue
				}
			}
			if pascalKey == "FlagStatus" {
				if s, ok := val.(string); ok {
					if mapped, exists := flagStatusMap[strings.ToLower(s)]; exists {
						out[pascalKey] = mapped
					} else {
						out[pascalKey] = s
					}
					continue
				}
			}
			out[pascalKey] = ToExchangeRestPayload(val, pascalKey)
		}
		return out
	default:
		return value
	}
}
