package tokenrefresh

import (
	"testing"
	"time"

	"goutlook/internal/msoutlook/auth"
	"goutlook/internal/msoutlook/types"
)

func withStubs(t *testing.T, httpFn func(...auth.RefreshResource) types.Result[struct{}], extractGraph func(*auth.SessionState) *auth.TokenInfo, extractOutlook func(*auth.SessionState) *auth.TokenInfo, extractSubstrate func(*auth.SessionState) *auth.TokenInfo, browserFn func() types.Result[struct{}]) {
	t.Helper()
	oldHTTP := refreshTokensViaHTTP
	oldGraph := extractGraphToken
	oldOutlook := extractOutlookServiceToken
	oldSubstrate := extractSubstrateToken
	oldBrowser := refreshViaHeadlessBrowser
	refreshTokensViaHTTP = httpFn
	extractGraphToken = extractGraph
	extractOutlookServiceToken = extractOutlook
	extractSubstrateToken = extractSubstrate
	refreshViaHeadlessBrowser = browserFn
	t.Cleanup(func() {
		refreshTokensViaHTTP = oldHTTP
		extractGraphToken = oldGraph
		extractOutlookServiceToken = oldOutlook
		extractSubstrateToken = oldSubstrate
		refreshViaHeadlessBrowser = oldBrowser
	})
}

func TestRefreshRequestsAllResourcesViaHTTP(t *testing.T) {
	var called []auth.RefreshResource
	browserCalled := false
	future := time.Now().Add(time.Hour)
	withStubs(t,
		func(resources ...auth.RefreshResource) types.Result[struct{}] {
			called = append(called, resources...)
			return types.Ok(struct{}{})
		},
		func(*auth.SessionState) *auth.TokenInfo { return nil },
		func(*auth.SessionState) *auth.TokenInfo { return &auth.TokenInfo{Token: "outlook-tok", Expiry: future} },
		func(*auth.SessionState) *auth.TokenInfo { return nil },
		func() types.Result[struct{}] { browserCalled = true; return types.Ok(struct{}{}) },
	)
	res := RefreshCoreTokens()
	if !res.OK {
		t.Fatalf("result=%+v", res)
	}
	if len(called) != 3 || called[0] != auth.RefreshOutlook || called[1] != auth.RefreshGraph || called[2] != auth.RefreshSubstrate {
		t.Fatalf("called=%v", called)
	}
	if browserCalled {
		t.Fatal("browser should not be called")
	}
}

func TestRefreshFallsBackToBrowserWhenHTTPFails(t *testing.T) {
	browserCalled := 0
	withStubs(t,
		func(...auth.RefreshResource) types.Result[struct{}] {
			return types.Err[struct{}](types.CreateError(types.AuthExpired, "expired", types.ErrorOptions{}))
		},
		func(*auth.SessionState) *auth.TokenInfo { return nil },
		func(*auth.SessionState) *auth.TokenInfo { return nil },
		func(*auth.SessionState) *auth.TokenInfo { return nil },
		func() types.Result[struct{}] {
			browserCalled++
			return types.Err[struct{}](types.CreateError(types.AuthExpired, "no browser", types.ErrorOptions{}))
		},
	)
	res := RefreshCoreTokens()
	if res.OK {
		t.Fatal("expected failure")
	}
	if browserCalled != 1 {
		t.Fatalf("browserCalled=%d", browserCalled)
	}
	if res.Err.Code != types.AuthExpired {
		t.Fatalf("err=%+v", res.Err)
	}
}
