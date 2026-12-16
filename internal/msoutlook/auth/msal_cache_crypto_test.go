package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"golang.org/x/crypto/hkdf"
	"net/url"
	"strings"
	"testing"
	"time"
)

const testClientID = "5e3ce6c0-2b1f-4285-8d4b-75ee78787346"
const testTenant = "11111111-2222-3333-4444-555555555555"

func b64url(bytes []byte) string {
	return base64.RawURLEncoding.EncodeToString(bytes)
}

func fakeJwt(expSeconds int64) string {
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return b64url(b)
	}
	return enc(map[string]any{"alg": "none", "typ": "JWT"}) + "." +
		enc(map[string]any{"exp": expSeconds, "aud": "https://substrate.office.com"}) + ".fakesig"
}

func msalEncryptHelper(t *testing.T, baseKey []byte, plain, context string) (nonce string, data string) {
	t.Helper()
	nonceBytes := make([]byte, 16)
	if _, err := rand.Read(nonceBytes); err != nil {
		t.Fatal(err)
	}
	derived := make([]byte, 32)
	r := hkdf.New(sha256.New, baseKey, nonceBytes, []byte(context))
	if _, err := r.Read(derived); err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(derived)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	iv := make([]byte, 12)
	sealed := gcm.Seal(nil, iv, []byte(plain), nil)
	return b64url(nonceBytes), b64url(sealed)
}

type msalFixture struct {
	baseKey        []byte
	id             string
	cookieValue    string
	tokenKey       string
	plaintext      string
	encryptedValue string
}

func newMsalFixture(t *testing.T) msalFixture {
	t.Helper()
	baseKey := make([]byte, 32)
	if _, err := rand.Read(baseKey); err != nil {
		t.Fatal(err)
	}
	id := "fake-key-id"
	cookieJSON, _ := json.Marshal(map[string]any{"id": id, "key": b64url(baseKey)})
	cookieValue := url.QueryEscape(string(cookieJSON))
	// encodeURIComponent does not encode spaces as +; QueryEscape does, but this JSON has none.
	cookieValue = strings.ReplaceAll(cookieValue, "+", "%20")
	tokenKey := fmt.Sprintf("msal.2|uid.utid|login.windows.net|accesstoken|%s|%s|https://substrate.office.com/substratesearch-internal.readwrite|", testClientID, testTenant)
	secret := fakeJwt(time.Now().Unix() + 3600)
	plaintext := fmt.Sprintf(`{"credentialType":"AccessToken","clientId":%q,"realm":%q,"target":"https://substrate.office.com/substratesearch-internal.readwrite","secret":%q}`, testClientID, testTenant, secret)
	nonce, data := msalEncryptHelper(t, baseKey, plaintext, testClientID)
	envelope, _ := json.Marshal(map[string]any{
		"id": id, "nonce": nonce, "data": data, "lastUpdatedAt": fmt.Sprintf("%d", time.Now().UnixMilli()),
	})
	return msalFixture{
		baseKey:        baseKey,
		id:             id,
		cookieValue:    cookieValue,
		tokenKey:       tokenKey,
		plaintext:      plaintext,
		encryptedValue: string(envelope),
	}
}

func TestParseEncryptedEnvelope(t *testing.T) {
	f := newMsalFixture(t)
	if ParseEncryptedEnvelope(f.encryptedValue) == nil {
		t.Fatal("expected envelope")
	}
	if ParseEncryptedEnvelope(f.plaintext) != nil {
		t.Fatal("plaintext should not parse as envelope")
	}
	if ParseEncryptedEnvelope("not json") != nil {
		t.Fatal("invalid json should not parse as envelope")
	}
}

func TestDecryptMsalValue(t *testing.T) {
	f := newMsalFixture(t)
	keys := FindEncryptionKeys([]Cookie{{"name": MsalEncryptionCookie, "value": f.cookieValue}})
	if len(keys) != 1 {
		t.Fatalf("keys=%d", len(keys))
	}
	plain := DecryptMsalValue(f.tokenKey, f.encryptedValue, keys)
	if plain == nil || *plain != f.plaintext {
		t.Fatalf("plain=%v", plain)
	}
}

func TestDecryptEmptyContext(t *testing.T) {
	f := newMsalFixture(t)
	nonce, data := msalEncryptHelper(t, f.baseKey, `{"x":1}`, "")
	envelope, _ := json.Marshal(map[string]any{"id": f.id, "nonce": nonce, "data": data})
	keys := FindEncryptionKeys([]Cookie{{"name": MsalEncryptionCookie, "value": f.cookieValue}})
	plain := DecryptMsalValue("msal.account.keys", string(envelope), keys)
	if plain == nil || *plain != `{"x":1}` {
		t.Fatalf("plain=%v", plain)
	}
}

func TestWrongOrMissingKeysKeepEntries(t *testing.T) {
	f := newMsalFixture(t)
	wrong := make([]byte, 32)
	for i := range wrong {
		wrong[i] = 7
	}
	wrongJSON, _ := json.Marshal(map[string]any{"id": f.id, "key": b64url(wrong)})
	wrongCookie := strings.ReplaceAll(url.QueryEscape(string(wrongJSON)), "+", "%20")
	cookieSets := [][]Cookie{
		{},
		{{"name": MsalEncryptionCookie, "value": wrongCookie}},
	}
	for _, cookies := range cookieSets {
		state := &SessionState{
			Cookies: cookies,
			Origins: []Origin{{
				Origin:       "https://outlook.cloud.microsoft",
				LocalStorage: []LocalStorageItem{{Name: f.tokenKey, Value: f.encryptedValue}},
			}},
		}
		stats := DecryptStorageState(state)
		if stats != (DecryptStats{Encrypted: 1, Decrypted: 0}) {
			t.Fatalf("stats=%+v", stats)
		}
		if state.Origins[0].LocalStorage[0].Value != f.encryptedValue {
			t.Fatal("encrypted value was modified")
		}
	}
}

func TestEncryptedSubstrateTokenExtractable(t *testing.T) {
	f := newMsalFixture(t)
	state := &SessionState{
		Cookies: []Cookie{{"name": MsalEncryptionCookie, "value": f.cookieValue, "domain": "outlook.cloud.microsoft"}},
		Origins: []Origin{{
			Origin: "https://outlook.cloud.microsoft",
			LocalStorage: []LocalStorageItem{
				{Name: "unrelated", Value: "plain-string"},
				{Name: f.tokenKey, Value: f.encryptedValue},
			},
		}},
	}
	if ExtractSubstrateToken(state) != nil {
		t.Fatal("expected nil before decrypt")
	}
	if stats := DecryptStorageState(state); stats != (DecryptStats{Encrypted: 1, Decrypted: 1}) {
		t.Fatalf("stats=%+v", stats)
	}
	if GetOutlookOrigin(state) != "https://outlook.cloud.microsoft" {
		t.Fatal("wrong origin")
	}
	info := ExtractSubstrateToken(state)
	if info == nil {
		t.Fatal("expected token")
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(f.plaintext), &parsed); err != nil {
		t.Fatal(err)
	}
	if info.Token != parsed["secret"].(string) {
		t.Fatal("token mismatch")
	}
}
