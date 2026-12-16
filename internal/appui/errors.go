package appui

import (
	"context"
	"errors"
	"strings"

	"goutlook/internal/outlook"
)

const msgAllowSendDisabled = "Sending is disabled by msoutlook-mcp guardrails (allow_send is false). Save drafts instead or enable allow_send in config.json."

const msgSignInRequired = "Outlook couldn't refresh your session automatically. Open Account and choose Sign in."

// friendlyError maps service and transport errors to human messages.
func friendlyError(err error) string {
	if err == nil {
		return ""
	}
	var oe *outlook.Error
	if errors.As(err, &oe) {
		msg := strings.TrimSpace(oe.Message)
		switch oe.Code {
		case outlook.CodeAllowSendOff:
			return msgAllowSendDisabled
		case outlook.CodeAuthRequired, outlook.CodeAuthExpired:
			return msgSignInRequired
		case outlook.CodeConfirmRequired:
			return "This action needs confirmation. Please confirm and try again."
		case outlook.CodeInvalidArgument:
			if msg != "" {
				return "Invalid input: " + msg
			}
			return "Some of the details you entered are not valid."
		case outlook.CodeNotFound:
			if msg != "" {
				return "Not found: " + msg
			}
			return "That item could not be found."
		case outlook.CodeLoginFailed:
			if msg != "" {
				return "Sign in failed: " + msg
			}
			return "Sign in failed. Check your Outlook configuration and try again."
		case outlook.CodeInternal:
			if msg != "" {
				return "Outlook returned an error: " + msg
			}
			return "Outlook returned an error. Please try again."
		default:
			if msg != "" {
				return msg
			}
			if oe.Code != "" {
				return "Outlook returned an error (" + oe.Code + ")."
			}
		}
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "The request timed out. Please try again."
	}
	text := strings.TrimSpace(err.Error())
	if text != "" {
		return "Couldn't reach Outlook: " + text + ". Check your connection and try again."
	}
	return "Couldn't reach Outlook. Check your connection and try again."
}
