package auth

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

func TestRefreshTokensViaHTTPUpdatesMSALCache(t *testing.T) {
	t.Setenv("MSOUTLOOK_MCP_HOME", t.TempDir())
	ClearTokenCache()
	count := 0
	var mu sync.Mutex
	var receivedForms []url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		count++
		current := count
		mu.Unlock()
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		mu.Lock()
		receivedForms = append(receivedForms, form)
		mu.Unlock()
		if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.Header.Get("Origin") == "" {
			t.Errorf("missing headers: %v", r.Header)
		}
		w.Header().Set("Content-Type", "application/json")
		response := map[string]any{
			"access_token": "access-" + form.Get("scope"),
			"token_type":   "Bearer",
			"expires_in":   3600,
			"scope":        form.Get("scope"),
		}
		if current == 1 {
			response["refresh_token"] = "new-refresh-token"
			response["ext_expires_in"] = 7200
		}
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()
	oldEndpoint := tokenEndpointTemplate
	tokenEndpointTemplate = strings.Replace(server.URL, "http://", "http://", 1) + "/{tenantId}/oauth2/v2.0/token"
	t.Cleanup(func() { tokenEndpointTemplate = oldEndpoint })

	state := &SessionState{
		Cookies: []Cookie{},
		Origins: []Origin{{
			Origin: "https://outlook.cloud.microsoft",
			LocalStorage: []LocalStorageItem{
				{Name: "msal.2|uid.utid|login.windows.net|refreshtoken|clientid|tenant|scope|", Value: `{"credentialType":"RefreshToken","homeAccountId":"uid.utid","environment":"login.windows.net","clientId":"client-id","secret":"old-refresh","realm":"tenant-id"}`},
				{Name: "account", Value: `{"credentialType":"AccessToken","realm":"tenant-id","secret":"x"}`},
			},
		}},
	}
	if err := WriteSessionState(state); err != nil {
		t.Fatal(err)
	}
	result := RefreshTokensViaHTTP(RefreshOutlook, RefreshGraph)
	if !result.OK {
		t.Fatalf("result=%+v", result)
	}
	if len(receivedForms) != 2 {
		t.Fatalf("forms=%d", len(receivedForms))
	}
	if receivedForms[0].Get("grant_type") != "refresh_token" || receivedForms[0].Get("client_id") != "client-id" || receivedForms[0].Get("refresh_token") != "old-refresh" || receivedForms[0].Get("scope") != "https://outlook.office.com/.default offline_access" {
		t.Fatalf("form0=%v", receivedForms[0])
	}
	// Second resource request uses the original refresh token from cacheInfo, matching TS.
	if receivedForms[1].Get("refresh_token") != "old-refresh" {
		t.Fatalf("form1=%v", receivedForms[1])
	}
	updated := ReadSessionState()
	if updated == nil {
		t.Fatal("expected updated session")
	}
	foundOutlook := false
	foundGraph := false
	foundRefreshUpdated := false
	for _, item := range updated.Origins[0].LocalStorage {
		if strings.Contains(item.Name, "-accesstoken-") {
			var parsed map[string]any
			if err := json.Unmarshal([]byte(item.Value), &parsed); err != nil {
				t.Fatal(err)
			}
			if parsed["credentialType"] != "AccessToken" || parsed["realm"] != "tenant-id" || parsed["secret"] == nil {
				t.Fatalf("bad access token entry %v", parsed)
			}
			if strings.HasSuffix(item.Name, strings.ToLower("https://outlook.office.com/.default offline_access")) {
				foundOutlook = true
			}
			if strings.HasSuffix(item.Name, strings.ToLower("https://graph.microsoft.com/.default offline_access")) {
				foundGraph = true
			}
		}
		if parsedSecret, ok := item.Value, true; ok {
			var parsed map[string]any
			if json.Unmarshal([]byte(item.Value), &parsed) == nil && parsed["credentialType"] == "RefreshToken" {
				if parsed["secret"] == "new-refresh-token" {
					foundRefreshUpdated = true
					if _, ok := parsed["lastUpdatedAt"].(string); !ok {
						t.Fatal("lastUpdatedAt missing")
					}
				}
			}
			_ = parsedSecret
		}
	}
	if !foundOutlook || !foundGraph || !foundRefreshUpdated {
		t.Fatalf("outlook=%v graph=%v refresh=%v state=%+v", foundOutlook, foundGraph, foundRefreshUpdated, updated.Origins[0].LocalStorage)
	}
}

func TestRefreshTokensViaHTTPReportsAuthErrors(t *testing.T) {
	t.Setenv("MSOUTLOOK_MCP_HOME", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"refresh token expired"}`))
	}))
	defer server.Close()
	oldEndpoint := tokenEndpointTemplate
	tokenEndpointTemplate = server.URL + "/{tenantId}/oauth2/v2.0/token"
	t.Cleanup(func() { tokenEndpointTemplate = oldEndpoint })
	state := &SessionState{
		Cookies: []Cookie{},
		Origins: []Origin{{
			Origin: "https://outlook.cloud.microsoft",
			LocalStorage: []LocalStorageItem{
				{Name: "refresh", Value: `{"credentialType":"RefreshToken","secret":"old-refresh"}`},
				{Name: "access", Value: `{"credentialType":"AccessToken","realm":"tenant-id","secret":"x"}`},
			},
		}},
	}
	if err := WriteSessionState(state); err != nil {
		t.Fatal(err)
	}
	result := RefreshTokensViaHTTP(RefreshOutlook)
	if result.OK {
		t.Fatal("expected failure")
	}
	if result.Err.Code != "AUTH_EXPIRED" || !strings.Contains(result.Err.Message, "refresh token expired") {
		t.Fatalf("err=%+v", result.Err)
	}
}
