package tools

import (
	"fmt"
	"time"

	"goutlook/internal/msoutlook/api"
	"goutlook/internal/msoutlook/auth"
	"goutlook/internal/msoutlook/config"
)

func HealthTools(ctx ToolContext) []ToolDefinition {
	return []ToolDefinition{
		Tool(
			"health_check",
			"Server diagnostic: Outlook web session state, active guardrails, and token status.",
			SchemaObject(map[string]any{}, nil),
			func(args map[string]any) ToolResponse {
				guardrailsStatus, err := ctx.Guardrails.Status()
				if err != nil {
					panic(err)
				}
				hasSession := auth.HasSessionState()
				outlookInfo := auth.ExtractOutlookServiceToken(nil)
				graphInfo := auth.ExtractGraphToken(nil)
				now := time.Now()
				outlookValid := outlookInfo != nil && outlookInfo.Expiry.After(now)
				graphMailValid := graphInfo != nil && graphInfo.Expiry.After(now) && auth.HasGraphMailScopes(graphInfo.Token)
				var tokenInfo *auth.TokenInfo
				if outlookValid {
					tokenInfo = outlookInfo
				} else if graphMailValid {
					tokenInfo = graphInfo
				} else if outlookInfo != nil {
					tokenInfo = outlookInfo
				} else {
					tokenInfo = graphInfo
				}
				tokenValid := outlookValid || graphMailValid
				var tokenExpiry any
				if tokenInfo != nil {
					tokenExpiry = auth.ISOString(tokenInfo.Expiry)
				}
				status := "AUTH_REQUIRED"
				if tokenValid {
					status = "OK"
				} else if hasSession {
					status = "NEEDS_REFRESH"
				}
				return OK(map[string]any{
					"version":         ctx.Version,
					"platform":        fmt.Sprintf("%s %s", config.CurrentPlatform(), config.CurrentArch()),
					"session_present": hasSession,
					"token_valid":     tokenValid,
					"token_expiry":    tokenExpiry,
					"guardrails": map[string]any{
						"allow_send_direct": guardrailsStatus.AllowSendDirect,
						"policy":            guardrailsStatus.Policy,
					},
					"status": status,
				})
			},
		),
		Tool(
			"guardrails_status",
			"Current guardrails configuration: sending switch and policies.",
			SchemaObject(map[string]any{}, nil),
			func(args map[string]any) ToolResponse {
				status, err := ctx.Guardrails.Status()
				if err != nil {
					panic(err)
				}
				return OK(map[string]any{
					"allow_send_direct": status.AllowSendDirect,
					"policy":            status.Policy,
				})
			},
		),
		Tool(
			"whoami",
			"Current Outlook user identity, email, and unread mail count.",
			SchemaObject(map[string]any{}, nil),
			func(args map[string]any) ToolResponse {
				res := api.WhoAmI()
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(res.Value)
			},
		),
	}
}
