package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/crypto/hkdf"
)

const MsalEncryptionCookie = "msal.cache.encryption"

type MsalEncryptionKey struct {
	ID  string
	Key []byte
}

type EncryptedEnvelope struct {
	ID    string
	Nonce string
	Data  string
}

var guidPattern = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

func decodeBase64Node(value string) []byte {
	std := strings.NewReplacer("-", "+", "_", "/").Replace(value)
	std = strings.TrimRight(std, "=")
	if out, err := base64.RawStdEncoding.DecodeString(std); err == nil {
		return out
	}
	// Node's Buffer.from(..., 'base64') is lenient; fall back to standard padded decode.
	if out, err := base64.StdEncoding.DecodeString(value); err == nil {
		return out
	}
	return nil
}

func ParseEncryptionCookie(value string) *MsalEncryptionKey {
	candidates := []string{value}
	if decoded, err := url.PathUnescape(value); err == nil && decoded != value {
		candidates = append(candidates, decoded)
	}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		var parsed map[string]any
		if err := json.Unmarshal([]byte(candidate), &parsed); err != nil {
			continue
		}
		id, ok1 := parsed["id"].(string)
		keyStr, ok2 := parsed["key"].(string)
		if ok1 && ok2 && keyStr != "" {
			key := decodeBase64Node(keyStr)
			if len(key) > 0 {
				return &MsalEncryptionKey{ID: id, Key: key}
			}
		}
	}
	return nil
}

func FindEncryptionKeys(cookies []Cookie) []MsalEncryptionKey {
	keys := make([]MsalEncryptionKey, 0)
	for _, cookie := range cookies {
		name, _ := cookie["name"].(string)
		if name != MsalEncryptionCookie {
			continue
		}
		value, _ := cookie["value"].(string)
		parsed := ParseEncryptionCookie(value)
		if parsed == nil {
			continue
		}
		duplicate := false
		for _, existing := range keys {
			if existing.ID == parsed.ID && string(existing.Key) == string(parsed.Key) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			keys = append(keys, *parsed)
		}
	}
	return keys
}

func ParseEncryptedEnvelope(value string) *EncryptedEnvelope {
	if value == "" || value[0] != '{' {
		return nil
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(value), &parsed); err != nil {
		return nil
	}
	if _, ok := parsed["secret"]; ok {
		return nil
	}
	if _, ok := parsed["credentialType"]; ok {
		return nil
	}
	id, ok1 := parsed["id"].(string)
	nonce, ok2 := parsed["nonce"].(string)
	data, ok3 := parsed["data"].(string)
	if !ok1 || !ok2 || !ok3 {
		return nil
	}
	return &EncryptedEnvelope{ID: id, Nonce: nonce, Data: data}
}

func tryDecryptMSAL(baseKey []byte, envelope *EncryptedEnvelope, context string) *string {
	salt := decodeBase64Node(envelope.Nonce)
	raw := decodeBase64Node(envelope.Data)
	if len(raw) <= 16 {
		return nil
	}
	derived := make([]byte, 32)
	r := hkdf.New(sha256.New, baseKey, salt, []byte(context))
	if _, err := r.Read(derived); err != nil {
		return nil
	}
	block, err := aes.NewCipher(derived)
	if err != nil {
		return nil
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil
	}
	nonce := make([]byte, 12)
	plain, err := gcm.Open(nil, nonce, raw, nil)
	if err != nil {
		return nil
	}
	text := string(plain)
	return &text
}

func DecryptMsalValue(cacheKey, value string, keys []MsalEncryptionKey) *string {
	envelope := ParseEncryptedEnvelope(value)
	if envelope == nil || len(keys) == 0 {
		return nil
	}
	contextSet := make(map[string]bool)
	contexts := make([]string, 0)
	for _, match := range guidPattern.FindAllString(cacheKey, -1) {
		if !contextSet[match] {
			contextSet[match] = true
			contexts = append(contexts, match)
		}
	}
	if !contextSet[""] {
		contexts = append(contexts, "")
	}
	ordered := make([]MsalEncryptionKey, 0, len(keys))
	for _, k := range keys {
		if k.ID == envelope.ID {
			ordered = append(ordered, k)
		}
	}
	for _, k := range keys {
		if k.ID != envelope.ID {
			ordered = append(ordered, k)
		}
	}
	for _, key := range ordered {
		for _, context := range contexts {
			if plain := tryDecryptMSAL(key.Key, envelope, context); plain != nil {
				return plain
			}
		}
	}
	return nil
}

type DecryptStats struct {
	Encrypted int `json:"encrypted"`
	Decrypted int `json:"decrypted"`
}

func DecryptStorageState(state *SessionState) DecryptStats {
	stats := DecryptStats{}
	if state == nil {
		return stats
	}
	keys := FindEncryptionKeys(state.Cookies)
	for oi := range state.Origins {
		for ii := range state.Origins[oi].LocalStorage {
			item := &state.Origins[oi].LocalStorage[ii]
			if ParseEncryptedEnvelope(item.Value) == nil {
				continue
			}
			stats.Encrypted++
			if plain := DecryptMsalValue(item.Name, item.Value, keys); plain != nil {
				item.Value = *plain
				stats.Decrypted++
			}
		}
	}
	return stats
}
