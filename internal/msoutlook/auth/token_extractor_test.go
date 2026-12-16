package auth

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func makeTestJWT(aud string, expOffsetSec int, scp string) string {
	headerBytes, _ := json.Marshal(map[string]any{"alg": "none", "typ": "JWT"})
	payloadMap := map[string]any{
		"aud":  aud,
		"exp":  time.Now().Unix() + int64(expOffsetSec),
		"name": "Test User",
	}
	if scp != "" {
		payloadMap["scp"] = scp
	}
	payloadBytes, _ := json.Marshal(payloadMap)
	return base64.RawURLEncoding.EncodeToString(headerBytes) + "." + base64.RawURLEncoding.EncodeToString(payloadBytes) + ".sig"
}

func TestDecodeJwtPayload(t *testing.T) {
	jwt := makeTestJWT("https://graph.microsoft.com", 3600, "")
	decoded := DecodeJwtPayload(jwt)
	if decoded == nil || decoded["aud"] != "https://graph.microsoft.com" || decoded["name"] != "Test User" {
		t.Fatalf("decoded=%v", decoded)
	}
}

func TestExtractGraphToken(t *testing.T) {
	validGraph := makeTestJWT("https://graph.microsoft.com", 3600, "")
	state := &SessionState{
		Cookies: []Cookie{},
		Origins: []Origin{{
			Origin: "https://outlook.cloud.microsoft",
			LocalStorage: []LocalStorageItem{{
				Name:  "item1",
				Value: fmt.Sprintf(`{"credentialType":"AccessToken","target":"mail.read","secret":%q}`, validGraph),
			}},
		}},
	}
	info := ExtractGraphToken(state)
	if info == nil || info.Token != validGraph {
		t.Fatalf("info=%+v", info)
	}
}

func TestExtractSubstrateToken(t *testing.T) {
	substrateJWT := makeTestJWT("https://substrate.office.com", 3600, "")
	state := &SessionState{
		Cookies: []Cookie{},
		Origins: []Origin{{
			Origin: "https://outlook.cloud.microsoft",
			LocalStorage: []LocalStorageItem{{
				Name:  "item2",
				Value: fmt.Sprintf(`{"credentialType":"AccessToken","target":"https://substrate.office.com/substratesearch-internal.readwrite","secret":%q}`, substrateJWT),
			}},
		}},
	}
	info := ExtractSubstrateToken(state)
	if info == nil || info.Token != substrateJWT {
		t.Fatalf("info=%+v", info)
	}
}

func TestExtractOutlookServiceTokenAndScopes(t *testing.T) {
	graphJWT := makeTestJWT("https://graph.microsoft.com", 3600, "Mail.ReadWrite User.Read")
	outlookJWT := makeTestJWT("https://outlook.office.com/", 3600, "Mail.ReadWrite Calendars.ReadWrite")
	state := &SessionState{
		Cookies: []Cookie{},
		Origins: []Origin{{
			Origin: "https://outlook.cloud.microsoft",
			LocalStorage: []LocalStorageItem{
				{Name: "graph", Value: fmt.Sprintf(`{"credentialType":"AccessToken","target":"https://graph.microsoft.com/Mail.ReadWrite","secret":%q}`, graphJWT)},
				{Name: "outlook", Value: fmt.Sprintf(`{"credentialType":"AccessToken","target":"https://outlook.office.com/Mail.ReadWrite","secret":%q}`, outlookJWT)},
			},
		}},
	}
	info := ExtractOutlookServiceToken(state)
	if info == nil || info.Token != outlookJWT {
		t.Fatalf("info=%+v", info)
	}
	if !HasGraphMailScopes(graphJWT) {
		t.Fatal("expected graph mail scopes")
	}
	if HasGraphMailScopes(makeTestJWT("https://graph.microsoft.com", 3600, "Chat.Read User.Read")) {
		t.Fatal("unexpected graph mail scopes")
	}
}
