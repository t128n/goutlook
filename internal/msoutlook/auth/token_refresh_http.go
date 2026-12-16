package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"goutlook/internal/msoutlook/constants"
	"goutlook/internal/msoutlook/types"
	"goutlook/internal/msoutlook/utils"
)

type RefreshResource string

const (
	RefreshGraph     RefreshResource = "graph"
	RefreshSubstrate RefreshResource = "substrate"
	RefreshOutlook   RefreshResource = "outlook"
)

var resourceScopes = map[RefreshResource]struct {
	Scopes string
	Label  string
}{
	RefreshGraph:     {constants.SCOPES.Graph, "Microsoft Graph"},
	RefreshSubstrate: {constants.SCOPES.Substrate, "Substrate Search"},
	RefreshOutlook:   {constants.SCOPES.OutlookService, "Outlook Service"},
}

type tokenResponse struct {
	AccessToken  string   `json:"access_token"`
	RefreshToken string   `json:"refresh_token"`
	TokenType    string   `json:"token_type"`
	ExpiresIn    float64  `json:"expires_in"`
	Scope        string   `json:"scope"`
	ExtExpiresIn *float64 `json:"ext_expires_in"`
}

type msalCacheInfo struct {
	RefreshToken    string
	ClientID        string
	TenantID        string
	HomeAccountID   string
	Environment     string
	RefreshTokenKey string
}

type msalRefreshToken struct {
	CredentialType string `json:"credentialType"`
	HomeAccountID  string `json:"homeAccountId"`
	Environment    string `json:"environment"`
	ClientID       string `json:"clientId"`
	Secret         string `json:"secret"`
	ExpiresOn      string `json:"expiresOn,omitempty"`
	LastUpdatedAt  string `json:"lastUpdatedAt,omitempty"`
}

type msalAccessToken struct {
	CredentialType    string `json:"credentialType"`
	HomeAccountID     string `json:"homeAccountId"`
	Environment       string `json:"environment"`
	ClientID          string `json:"clientId"`
	Realm             string `json:"realm"`
	TokenType         string `json:"tokenType"`
	Target            string `json:"target"`
	Secret            string `json:"secret"`
	ExpiresOn         string `json:"expiresOn"`
	ExtendedExpiresOn string `json:"extendedExpiresOn"`
	CachedAt          string `json:"cachedAt"`
}

var tokenEndpointTemplate = "https://login.microsoftonline.com/{tenantId}/oauth2/v2.0/token"

const refreshTimeoutMs = 15000

func extractMsalInfo(state *SessionState) (info *msalCacheInfo, missing string) {
	var refreshToken *msalRefreshToken
	refreshTokenKey := ""
	tenantID := ""
	for _, origin := range state.Origins {
		for _, item := range origin.LocalStorage {
			var entry map[string]any
			if err := json.Unmarshal([]byte(item.Value), &entry); err != nil {
				continue
			}
			if ct, _ := entry["credentialType"].(string); ct == "RefreshToken" {
				if secret, _ := entry["secret"].(string); secret != "" {
					rt := &msalRefreshToken{
						CredentialType: ct,
						Secret:         secret,
					}
					if v, ok := entry["homeAccountId"].(string); ok {
						rt.HomeAccountID = v
					}
					if v, ok := entry["environment"].(string); ok {
						rt.Environment = v
					}
					if v, ok := entry["clientId"].(string); ok {
						rt.ClientID = v
					}
					refreshToken = rt
					refreshTokenKey = item.Name
				}
			}
			if ct, _ := entry["credentialType"].(string); ct == "AccessToken" {
				if realm, ok := entry["realm"].(string); ok && realm != "" && tenantID == "" {
					tenantID = realm
				}
			}
		}
	}
	if refreshToken == nil || refreshTokenKey == "" || tenantID == "" {
		rtBool := refreshToken != nil
		tenantBool := tenantID != ""
		return nil, fmt.Sprintf("refreshToken: %t, tenantId: %t", rtBool, tenantBool)
	}
	clientID := refreshToken.ClientID
	if clientID == "" {
		clientID = constants.DefaultClientID
	}
	environment := refreshToken.Environment
	if environment == "" {
		environment = "login.windows.net"
	}
	return &msalCacheInfo{
		RefreshToken:    refreshToken.Secret,
		ClientID:        clientID,
		TenantID:        tenantID,
		HomeAccountID:   refreshToken.HomeAccountID,
		Environment:     environment,
		RefreshTokenKey: refreshTokenKey,
	}, ""
}

func refreshAccessToken(tenantID, clientID, refreshToken, scopes, origin string) types.Result[tokenResponse] {
	endpoint := strings.Replace(tokenEndpointTemplate, "{tenantId}", tenantID, 1)
	body := strings.Join([]string{
		"grant_type=" + url.QueryEscape("refresh_token"),
		"client_id=" + url.QueryEscape(clientID),
		"refresh_token=" + url.QueryEscape(refreshToken),
		"scope=" + url.QueryEscape(scopes),
	}, "&")

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(refreshTimeoutMs)*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		return types.Err[tokenResponse](types.CreateError(types.NetworkError, "Token refresh network error: "+err.Error(), types.ErrorOptions{Retryable: types.BoolPtr(true)}))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", origin)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return types.Err[tokenResponse](types.CreateError(types.Timeout, "Token refresh request timed out", types.ErrorOptions{Retryable: types.BoolPtr(true)}))
		}
		return types.Err[tokenResponse](types.CreateError(types.NetworkError, "Token refresh network error: "+err.Error(), types.ErrorOptions{Retryable: types.BoolPtr(true)}))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errorTextBytes, _ := io.ReadAll(resp.Body)
		errorText := string(errorTextBytes)
		errorDetail := fmt.Sprintf("HTTP %d", resp.StatusCode)
		var errorJSON map[string]any
		if err := json.Unmarshal(errorTextBytes, &errorJSON); err != nil {
			trimmed := errorText
			if len([]rune(trimmed)) > 200 {
				trimmed = string([]rune(trimmed)[:200])
			}
			errorDetail = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, trimmed)
		} else if desc, ok := errorJSON["error_description"].(string); ok && desc != "" {
			errorDetail = desc
		}
		isAuthError := resp.StatusCode == 400 || resp.StatusCode == 401
		code := types.Unknown
		if isAuthError {
			code = types.AuthExpired
		}
		return types.Err[tokenResponse](types.CreateError(code, "Token refresh failed: "+errorDetail, types.ErrorOptions{Retryable: types.BoolPtr(!isAuthError)}))
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return types.Err[tokenResponse](types.CreateError(types.NetworkError, "Token refresh network error: "+err.Error(), types.ErrorOptions{Retryable: types.BoolPtr(true)}))
	}
	var parsed tokenResponse
	if err := json.Unmarshal(data, &parsed); err != nil {
		return types.Err[tokenResponse](types.CreateError(types.NetworkError, "Token refresh network error: "+err.Error(), types.ErrorOptions{Retryable: types.BoolPtr(true)}))
	}
	return types.Ok(parsed)
}

func updateAccessTokenInCache(session *SessionState, resource RefreshResource, tokenResp tokenResponse, cacheInfo *msalCacheInfo) {
	primaryOrigin := GetOutlookOrigin(session)
	targetIndex := -1
	for i := range session.Origins {
		if session.Origins[i].Origin == primaryOrigin {
			targetIndex = i
			break
		}
	}
	if targetIndex == -1 && len(session.Origins) > 0 {
		targetIndex = 0
	}
	if targetIndex == -1 {
		return
	}
	now := time.Now().Unix()
	target := tokenResp.Scope
	if target == "" {
		target = resourceScopes[resource].Scopes
	}
	key := fmt.Sprintf("%s-%s-accesstoken-%s-%s-%s",
		cacheInfo.HomeAccountID, cacheInfo.Environment, cacheInfo.ClientID, cacheInfo.TenantID, strings.ToLower(target))
	expiresIn := int64(tokenResp.ExpiresIn)
	extExpires := expiresIn
	if tokenResp.ExtExpiresIn != nil {
		extExpires = int64(*tokenResp.ExtExpiresIn)
	}
	tokenType := tokenResp.TokenType
	if tokenType == "" {
		tokenType = "Bearer"
	}
	entry := msalAccessToken{
		CredentialType:    "AccessToken",
		HomeAccountID:     cacheInfo.HomeAccountID,
		Environment:       cacheInfo.Environment,
		ClientID:          cacheInfo.ClientID,
		Realm:             cacheInfo.TenantID,
		TokenType:         tokenType,
		Target:            target,
		Secret:            tokenResp.AccessToken,
		ExpiresOn:         strconv.FormatInt(now+expiresIn, 10),
		ExtendedExpiresOn: strconv.FormatInt(now+extExpires, 10),
		CachedAt:          strconv.FormatInt(now, 10),
	}
	encoded, _ := json.Marshal(entry)
	targetOrigin := &session.Origins[targetIndex]
	found := false
	for i := range targetOrigin.LocalStorage {
		if targetOrigin.LocalStorage[i].Name == key {
			targetOrigin.LocalStorage[i].Value = string(encoded)
			found = true
			break
		}
	}
	if !found {
		targetOrigin.LocalStorage = append(targetOrigin.LocalStorage, LocalStorageItem{Name: key, Value: string(encoded)})
	}
	if tokenResp.RefreshToken != "" {
		for oi := range session.Origins {
			for ii := range session.Origins[oi].LocalStorage {
				item := &session.Origins[oi].LocalStorage[ii]
				var parsed map[string]any
				if err := json.Unmarshal([]byte(item.Value), &parsed); err != nil {
					continue
				}
				if ct, _ := parsed["credentialType"].(string); ct == "RefreshToken" {
					parsed["secret"] = tokenResp.RefreshToken
					parsed["lastUpdatedAt"] = strconv.FormatInt(time.Now().UnixMilli(), 10)
					if updated, err := json.Marshal(parsed); err == nil {
						item.Value = string(updated)
					}
				}
			}
		}
	}
}

func RefreshTokensViaHTTP(resources ...RefreshResource) types.Result[struct{}] {
	if len(resources) == 0 {
		resources = []RefreshResource{RefreshGraph, RefreshSubstrate}
	}
	state := ReadSessionState()
	if state == nil {
		return types.Err[struct{}](types.CreateError(types.AuthRequired, "No session state found for refresh."))
	}
	cacheInfo, missing := extractMsalInfo(state)
	if cacheInfo == nil {
		return types.Err[struct{}](types.CreateError(types.AuthExpired, "Cannot refresh tokens: missing "+missing))
	}
	origin := GetOutlookOrigin(state)
	for _, resource := range resources {
		info := resourceScopes[resource]
		utils.Debug("token-refresh", fmt.Sprintf("Refreshing %s...", info.Label))
		result := refreshAccessToken(cacheInfo.TenantID, cacheInfo.ClientID, cacheInfo.RefreshToken, info.Scopes, origin)
		if !result.OK {
			utils.Warn("token-refresh", fmt.Sprintf("Failed refreshing %s: %s", resource, result.Err.Message))
			return types.Err[struct{}](result.Err)
		}
		updateAccessTokenInCache(state, resource, result.Value, cacheInfo)
	}
	if err := WriteSessionState(state); err != nil {
		return types.Err[struct{}](types.CreateError(types.Unknown, err.Error()))
	}
	ClearTokenCache()
	utils.Info("token-refresh", "Tokens refreshed successfully via HTTP.")
	return types.Ok(struct{}{})
}
