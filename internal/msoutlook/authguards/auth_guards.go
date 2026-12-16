package authguards

import (
	"time"

	"goutlook/internal/msoutlook/auth"
	"goutlook/internal/msoutlook/constants"
	"goutlook/internal/msoutlook/tokenrefresh"
	"goutlook/internal/msoutlook/types"
)

var (
	extractOutlookServiceToken = auth.ExtractOutlookServiceToken
	extractGraphToken          = auth.ExtractGraphToken
	extractSubstrateToken      = auth.ExtractSubstrateToken
	hasGraphMailScopes         = auth.HasGraphMailScopes
	refreshCoreTokens          = tokenrefresh.RefreshCoreTokens
	getValidSubstrateToken     = auth.GetValidSubstrateToken
)

type ApiTokenInfo struct {
	Token   string
	BaseURL string
}

func isFresh(expiry time.Time) bool {
	return expiry.UnixMilli()-time.Now().UnixMilli() >= constants.TokenRefreshThresholdMs
}

func RequireApiTokenAsync() types.Result[ApiTokenInfo] {
	outlook := extractOutlookServiceToken(nil)
	if outlook != nil && isFresh(outlook.Expiry) {
		return types.Ok(ApiTokenInfo{Token: outlook.Token, BaseURL: "https://outlook.office.com/api/v2.0"})
	}
	graph := extractGraphToken(nil)
	if graph != nil && isFresh(graph.Expiry) && hasGraphMailScopes(graph.Token) {
		return types.Ok(ApiTokenInfo{Token: graph.Token, BaseURL: "https://graph.microsoft.com/v1.0"})
	}
	refreshRes := refreshCoreTokens()
	if !refreshRes.OK {
		return types.Err[ApiTokenInfo](refreshRes.Err)
	}
	refreshedOutlook := extractOutlookServiceToken(nil)
	if refreshedOutlook != nil {
		return types.Ok(ApiTokenInfo{Token: refreshedOutlook.Token, BaseURL: "https://outlook.office.com/api/v2.0"})
	}
	refreshedGraph := extractGraphToken(nil)
	if refreshedGraph != nil {
		return types.Ok(ApiTokenInfo{Token: refreshedGraph.Token, BaseURL: "https://graph.microsoft.com/v1.0"})
	}
	return types.Err[ApiTokenInfo](types.CreateError(types.AuthRequired, "No valid Outlook or Graph token available. Call outlook_login."))
}

func RequireGraphTokenAsync() types.Result[string] {
	tokenInfo := RequireApiTokenAsync()
	if !tokenInfo.OK {
		return types.Err[string](tokenInfo.Err)
	}
	return types.Ok(tokenInfo.Value.Token)
}

func RequireSubstrateTokenAsync() types.Result[string] {
	extracted := extractSubstrateToken(nil)
	if extracted == nil || extracted.Expiry.UnixMilli()-time.Now().UnixMilli() < constants.TokenRefreshThresholdMs {
		refreshRes := refreshCoreTokens()
		if !refreshRes.OK {
			return types.Err[string](refreshRes.Err)
		}
	}
	token := getValidSubstrateToken()
	if token == "" {
		return types.Err[string](types.CreateError(types.AuthRequired, "No valid Substrate search token available. Call outlook_login."))
	}
	return types.Ok(token)
}
