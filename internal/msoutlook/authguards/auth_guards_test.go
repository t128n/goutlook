package authguards

import (
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"goutlook/internal/msoutlook/auth"
	"goutlook/internal/msoutlook/types"
)

func makeJWT(aud, scp string, expOffsetSec int) string {
	header, _ := json.Marshal(map[string]any{"alg": "none", "typ": "JWT"})
	payload, _ := json.Marshal(map[string]any{
		"aud": aud,
		"scp": scp,
		"exp": time.Now().Unix() + int64(expOffsetSec),
	})
	return base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
}

func withGuardStubs(t *testing.T, outlookFn func(*auth.SessionState) *auth.TokenInfo, graphFn func(*auth.SessionState) *auth.TokenInfo, substrateFn func(*auth.SessionState) *auth.TokenInfo, refreshFn func() types.Result[struct{}]) {
	t.Helper()
	oldOutlook := extractOutlookServiceToken
	oldGraph := extractGraphToken
	oldSubstrate := extractSubstrateToken
	oldRefresh := refreshCoreTokens
	extractOutlookServiceToken = outlookFn
	extractGraphToken = graphFn
	extractSubstrateToken = substrateFn
	refreshCoreTokens = refreshFn
	t.Cleanup(func() {
		extractOutlookServiceToken = oldOutlook
		extractGraphToken = oldGraph
		extractSubstrateToken = oldSubstrate
		refreshCoreTokens = oldRefresh
	})
}

func TestRefreshesInsteadOfUsingMailLessGraphToken(t *testing.T) {
	chatGraph := makeJWT("https://graph.microsoft.com", "Chat.Read User.Read", 3600)
	freshOutlook := makeJWT("https://outlook.office.com/", "Mail.ReadWrite Calendars.ReadWrite", 3600)
	future := time.Now().Add(time.Hour)
	outlookCalls := 0
	refreshCalls := 0
	withGuardStubs(t,
		func(*auth.SessionState) *auth.TokenInfo {
			outlookCalls++
			if outlookCalls == 1 {
				return nil
			}
			return &auth.TokenInfo{Token: freshOutlook, Expiry: future}
		},
		func(*auth.SessionState) *auth.TokenInfo { return &auth.TokenInfo{Token: chatGraph, Expiry: future} },
		func(*auth.SessionState) *auth.TokenInfo { return nil },
		func() types.Result[struct{}] { refreshCalls++; return types.Ok(struct{}{}) },
	)
	res := RequireApiTokenAsync()
	if !res.OK {
		t.Fatalf("res=%+v", res)
	}
	if refreshCalls != 1 {
		t.Fatalf("refreshCalls=%d", refreshCalls)
	}
	if res.Value.Token != freshOutlook || res.Value.BaseURL != "https://outlook.office.com/api/v2.0" {
		t.Fatalf("value=%+v", res.Value)
	}
}

func TestReturnsRefreshErrorInsteadOfMailLessGraph(t *testing.T) {
	chatGraph := makeJWT("https://graph.microsoft.com", "Chat.Read User.Read", 3600)
	future := time.Now().Add(time.Hour)
	authErr := types.CreateError(types.AuthExpired, "Token refresh failed", types.ErrorOptions{})
	withGuardStubs(t,
		func(*auth.SessionState) *auth.TokenInfo { return nil },
		func(*auth.SessionState) *auth.TokenInfo { return &auth.TokenInfo{Token: chatGraph, Expiry: future} },
		func(*auth.SessionState) *auth.TokenInfo { return nil },
		func() types.Result[struct{}] { return types.Err[struct{}](authErr) },
	)
	res := RequireApiTokenAsync()
	if res.OK || res.Err != authErr {
		t.Fatalf("res=%+v", res)
	}
}

func TestUsesGraphTokenWithMailScopesWithoutRefresh(t *testing.T) {
	mailGraph := makeJWT("https://graph.microsoft.com", "Mail.ReadWrite User.Read", 3600)
	future := time.Now().Add(time.Hour)
	refreshCalls := 0
	withGuardStubs(t,
		func(*auth.SessionState) *auth.TokenInfo { return nil },
		func(*auth.SessionState) *auth.TokenInfo { return &auth.TokenInfo{Token: mailGraph, Expiry: future} },
		func(*auth.SessionState) *auth.TokenInfo { return nil },
		func() types.Result[struct{}] { refreshCalls++; return types.Ok(struct{}{}) },
	)
	res := RequireApiTokenAsync()
	if !res.OK || refreshCalls != 0 {
		t.Fatalf("res=%+v refreshCalls=%d", res, refreshCalls)
	}
	if res.Value.Token != mailGraph || res.Value.BaseURL != "https://graph.microsoft.com/v1.0" {
		t.Fatalf("value=%+v", res.Value)
	}
}
