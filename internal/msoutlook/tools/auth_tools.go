package tools

import (
	"time"

	"goutlook/internal/msoutlook/auth"
	"goutlook/internal/msoutlook/browser"
	"goutlook/internal/msoutlook/tokenrefresh"
)

func AuthTools(ctx ToolContext) []ToolDefinition {
	return []ToolDefinition{
		Tool(
			"outlook_login",
			"Trigger manual Outlook login flow via browser. Opens a browser window for sign-in if needed.",
			SchemaObject(map[string]any{
				"force": BooleanProp("clear existing local credentials and sign in from scratch", map[string]any{"default": false}),
			}, nil),
			func(args map[string]any) ToolResponse {
				force := Boolean(args, "force", false)
				if force {
					auth.ClearAllLocalData()
				}
				if !force && auth.HasSessionState() {
					refreshRes := tokenrefresh.RefreshCoreTokens()
					if refreshRes.OK {
						return OK(map[string]any{
							"status":  "ALREADY_AUTHENTICATED",
							"message": "Existing session refreshed successfully.",
						})
					}
				}
				manager, err := browser.CreateBrowserContext(false, force)
				if err != nil {
					return Fail("LOGIN_FAILED", err.Error())
				}
				if err := browser.EnsureAuthenticated(manager.Page, manager.Context, nil, true, false, browser.DefaultLoginDeadline()); err != nil {
					_ = browser.CloseBrowser(manager)
					return Fail("LOGIN_FAILED", err.Error())
				}
				if err := browser.CloseBrowser(manager); err != nil {
					return Fail("LOGIN_FAILED", err.Error())
				}
				return OK(map[string]any{
					"status":  "SUCCESS",
					"message": "Outlook login completed and session saved.",
				})
			},
		),
		Tool(
			"outlook_status",
			"Check Outlook authentication and session state.",
			SchemaObject(map[string]any{}, nil),
			func(args map[string]any) ToolResponse {
				hasSession := auth.HasSessionState()
				outlookToken := auth.ExtractOutlookServiceToken(nil)
				graphToken := auth.ExtractGraphToken(nil)
				substrateToken := auth.ExtractSubstrateToken(nil)
				now := time.Now()
				outlookValid := outlookToken != nil && outlookToken.Expiry.After(now)
				graphValid := graphToken != nil && graphToken.Expiry.After(now)
				apiValid := outlookValid || (graphToken != nil && graphValid && auth.HasGraphMailScopes(graphToken.Token))
				var outlookExpiry any
				if outlookToken != nil {
					outlookExpiry = auth.ISOString(outlookToken.Expiry)
				}
				var graphExpiry any
				if graphToken != nil {
					graphExpiry = auth.ISOString(graphToken.Expiry)
				}
				status := "NOT_AUTHENTICATED"
				if apiValid {
					status = "AUTHENTICATED"
				} else if hasSession {
					status = "NEEDS_REFRESH"
				}
				return OK(map[string]any{
					"has_session":     hasSession,
					"outlook_token":   outlookValid,
					"outlook_expiry":  outlookExpiry,
					"graph_token":     graphValid,
					"graph_expiry":    graphExpiry,
					"substrate_token": substrateToken != nil && substrateToken.Expiry.After(now),
					"status":          status,
				})
			},
		),
	}
}
