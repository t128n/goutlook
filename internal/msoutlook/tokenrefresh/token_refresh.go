package tokenrefresh

import (
	"fmt"
	"sync"

	"goutlook/internal/msoutlook/auth"
	"goutlook/internal/msoutlook/browser"
	"goutlook/internal/msoutlook/types"
	"goutlook/internal/msoutlook/utils"
)

type refreshCall struct {
	done   chan struct{}
	result types.Result[struct{}]
}

var (
	refreshMu sync.Mutex
	inFlight  *refreshCall

	refreshTokensViaHTTP       = auth.RefreshTokensViaHTTP
	extractGraphToken          = auth.ExtractGraphToken
	extractOutlookServiceToken = auth.ExtractOutlookServiceToken
	extractSubstrateToken      = auth.ExtractSubstrateToken
	refreshViaHeadlessBrowser  = RefreshViaHeadlessBrowser
)

func hasAnyCoreToken() bool {
	return extractOutlookServiceToken(nil) != nil ||
		extractGraphToken(nil) != nil ||
		extractSubstrateToken(nil) != nil
}

// RefreshCoreTokens refreshes tokens over HTTP first and falls back to headless browser SSO.
func RefreshCoreTokens() types.Result[struct{}] {
	refreshMu.Lock()
	if inFlight != nil {
		call := inFlight
		refreshMu.Unlock()
		<-call.done
		return call.result
	}
	call := &refreshCall{done: make(chan struct{})}
	inFlight = call
	refreshMu.Unlock()

	result := doRefreshCoreTokens()
	call.result = result

	refreshMu.Lock()
	if inFlight == call {
		inFlight = nil
	}
	refreshMu.Unlock()
	close(call.done)
	return result
}

func doRefreshCoreTokens() types.Result[struct{}] {
	httpResult := refreshTokensViaHTTP(auth.RefreshOutlook, auth.RefreshGraph, auth.RefreshSubstrate)
	if httpResult.OK && hasAnyCoreToken() {
		return types.Ok(struct{}{})
	}
	httpFailure := "HTTP refresh succeeded but tokens not found"
	if !httpResult.OK {
		httpFailure = httpResult.Err.Message
	}
	utils.Warn("token-refresh", fmt.Sprintf("HTTP refresh failed, falling back to headless browser: %s", httpFailure))

	browserResult := refreshViaHeadlessBrowser()
	if browserResult.OK {
		return browserResult
	}
	return types.Err[struct{}](types.CreateError(
		types.AuthExpired,
		fmt.Sprintf("Token refresh failed. Please call outlook_login to sign in.\nDetails: %s", browserResult.Err.Message),
		types.ErrorOptions{Suggestions: []string{"Call outlook_login to authenticate with Microsoft Outlook."}},
	))
}

func RefreshViaHeadlessBrowser() types.Result[struct{}] {
	manager, err := browser.CreateBrowserContext(true, false)
	if err != nil {
		return types.Err[struct{}](types.CreateError(types.AuthExpired, fmt.Sprintf("Browser headless SSO failed: %v", err)))
	}
	if err := browser.EnsureAuthenticated(manager.Page, manager.Context, func(msg string) {
		utils.Debug("token-refresh", msg)
	}, false, true, browser.DefaultLoginDeadline()); err != nil {
		_ = browser.CloseBrowser(manager)
		return types.Err[struct{}](types.CreateError(types.AuthExpired, fmt.Sprintf("Browser headless SSO failed: %v", err)))
	}
	_ = browser.CloseBrowser(manager)
	auth.ClearTokenCache()
	if !hasAnyCoreToken() {
		return types.Err[struct{}](types.CreateError(types.AuthExpired, "Browser refresh yielded no usable tokens."))
	}
	return types.Ok(struct{}{})
}
