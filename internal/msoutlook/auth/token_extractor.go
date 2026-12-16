package auth

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
)

type TokenInfo struct {
	Token  string
	Expiry time.Time
}

var GraphAudiences = []string{"https://graph.microsoft.com", "00000003-0000-0000-c000-000000000000"}

func DecodeJwtPayload(token string) map[string]any {
	parts := strings.Split(token, ".")
	if len(parts) < 2 || parts[1] == "" {
		return nil
	}
	raw := strings.NewReplacer("-", "+", "_", "/").Replace(parts[1])
	raw = strings.TrimRight(raw, "=")
	bytes, err := base64.RawStdEncoding.DecodeString(raw)
	if err != nil {
		if bytes2, err2 := base64.StdEncoding.DecodeString(parts[1]); err2 == nil {
			bytes = bytes2
		} else {
			return nil
		}
	}
	var payload map[string]any
	if err := json.Unmarshal(bytes, &payload); err != nil {
		return nil
	}
	return payload
}

func isJwtToken(value any) bool {
	s, ok := value.(string)
	return ok && strings.HasPrefix(s, "ey")
}

func outlookLocalStorage(state *SessionState) []LocalStorageItem {
	s := state
	if s == nil {
		s = ReadSessionState()
	}
	if s == nil {
		return nil
	}
	entries := make([]LocalStorageItem, 0)
	primaryOrigin := GetOutlookOrigin(s)
	for _, orig := range s.Origins {
		if orig.Origin == primaryOrigin || strings.Contains(orig.Origin, "outlook") || strings.Contains(orig.Origin, "teams") {
			entries = append(entries, orig.LocalStorage...)
		}
	}
	return entries
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func bestJwt(state *SessionState, match func(entry, payload map[string]any) bool) *TokenInfo {
	var best *TokenInfo
	for _, item := range outlookLocalStorage(state) {
		var entry map[string]any
		if err := json.Unmarshal([]byte(item.Value), &entry); err != nil {
			continue
		}
		if !isJwtToken(entry["secret"]) {
			continue
		}
		secret := entry["secret"].(string)
		payload := DecodeJwtPayload(secret)
		if payload == nil {
			continue
		}
		exp, ok := payload["exp"].(float64)
		if !ok || !match(entry, payload) {
			continue
		}
		expiry := time.UnixMilli(int64(exp * 1000))
		if !expiry.After(time.Now()) {
			continue
		}
		if best == nil || expiry.After(best.Expiry) {
			best = &TokenInfo{Token: secret, Expiry: expiry}
		}
	}
	return best
}

func credentialTypeValue(entry map[string]any) (string, bool) {
	v, ok := entry["credentialType"]
	if !ok || !truthyValue(v) {
		return "", false
	}
	s, isStr := v.(string)
	if !isStr {
		return "", true
	}
	return s, true
}

func truthyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0
	default:
		return true
	}
}

func stringField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func ExtractGraphToken(state *SessionState) *TokenInfo {
	return bestJwt(state, func(entry, payload map[string]any) bool {
		credType, present := credentialTypeValue(entry)
		if present && credType != "AccessToken" {
			return false
		}
		return containsString(GraphAudiences, stringField(payload, "aud"))
	})
}

func ExtractSubstrateToken(state *SessionState) *TokenInfo {
	return bestJwt(state, func(entry, payload map[string]any) bool {
		target := strings.ToLower(stringField(entry, "target"))
		aud := strings.ToLower(stringField(payload, "aud"))
		return strings.Contains(target, "substratesearch") || strings.Contains(aud, "substrate.office.com")
	})
}

func HasGraphMailScopes(token string) bool {
	payload := DecodeJwtPayload(token)
	if payload == nil {
		return false
	}
	scp := strings.ToLower(stringField(payload, "scp"))
	return strings.Contains(scp, "mail.") || strings.Contains(scp, "calendars.")
}

func ExtractOutlookServiceToken(state *SessionState) *TokenInfo {
	return bestJwt(state, func(entry, payload map[string]any) bool {
		credType, present := credentialTypeValue(entry)
		if present && credType != "AccessToken" {
			return false
		}
		audRaw := stringField(payload, "aud")
		if containsString(GraphAudiences, audRaw) {
			return false
		}
		target := strings.ToLower(stringField(entry, "target"))
		aud := strings.ToLower(audRaw)
		scp := strings.ToLower(stringField(payload, "scp"))
		return strings.Contains(target, "mail.readwrite") || strings.Contains(scp, "mail.readwrite") || strings.Contains(aud, "outlook.office.com")
	})
}

func GetValidOutlookServiceToken() string {
	extracted := ExtractOutlookServiceToken(nil)
	if extracted == nil {
		return ""
	}
	return extracted.Token
}

func GetValidGraphToken() string {
	cache := ReadTokenCache()
	if cache != nil && cache.GraphToken != "" && cache.GraphTokenExpiry != 0 && cache.GraphTokenExpiry > time.Now().UnixMilli() {
		return cache.GraphToken
	}
	extracted := ExtractGraphToken(nil)
	if extracted == nil {
		return ""
	}
	var next TokenCache
	if cache != nil {
		next = *cache
	}
	next.GraphToken = extracted.Token
	next.GraphTokenExpiry = extracted.Expiry.UnixMilli()
	next.ExtractedAt = time.Now().UnixMilli()
	WriteTokenCache(next)
	return extracted.Token
}

func GetValidSubstrateToken() string {
	cache := ReadTokenCache()
	if cache != nil && cache.SubstrateToken != "" && cache.SubstrateTokenExpiry != 0 && cache.SubstrateTokenExpiry > time.Now().UnixMilli() {
		return cache.SubstrateToken
	}
	extracted := ExtractSubstrateToken(nil)
	if extracted == nil {
		return ""
	}
	var next TokenCache
	if cache != nil {
		next = *cache
	}
	next.SubstrateToken = extracted.Token
	next.SubstrateTokenExpiry = extracted.Expiry.UnixMilli()
	next.ExtractedAt = time.Now().UnixMilli()
	WriteTokenCache(next)
	return extracted.Token
}

func ExtractCanary(state *SessionState) string {
	s := state
	if s == nil {
		s = ReadSessionState()
	}
	if s == nil {
		return ""
	}
	for _, c := range s.Cookies {
		if name, _ := c["name"].(string); name == "X-OWA-CANARY" {
			if value, ok := c["value"].(string); ok {
				return value
			}
		}
	}
	return ""
}

// ISOString formats a time like JavaScript Date.prototype.toISOString.
func ISOString(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}
