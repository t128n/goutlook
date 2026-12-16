package mockmcp

import "fmt"

// mcpError is a structured tool error encoded into ToolResult.Content text.
type mcpError struct {
	Code        string
	Message     string
	Suggestions []string
	Retryable   bool
	Hint        string
}

func (e *mcpError) asMap() map[string]any {
	out := map[string]any{
		"error":     e.Code,
		"message":   e.Message,
		"retryable": e.Retryable,
	}
	if len(e.Suggestions) > 0 {
		out["suggestions"] = e.Suggestions
	}
	if e.Hint != "" {
		out["hint"] = e.Hint
	}
	return out
}

func errInvalid(message string) *mcpError {
	return &mcpError{
		Code:        "INVALID_ARGUMENT",
		Message:     message,
		Suggestions: []string{"Check the input arguments and parameter constraints."},
	}
}

func errNotFound(message string) *mcpError {
	return &mcpError{
		Code:        "NOT_FOUND",
		Message:     message,
		Suggestions: []string{"Verify the ID or search query and ensure the item exists."},
	}
}

func errInternal(message string) *mcpError {
	return &mcpError{
		Code:        "INTERNAL_ERROR",
		Message:     message,
		Suggestions: []string{"Verify input arguments and try again."},
	}
}

func errConfirmRequired(tool string) *mcpError {
	return &mcpError{
		Code:        "CONFIRM_REQUIRED",
		Message:     "A safety guardrail (allow_send or confirm=true) blocked this write.",
		Suggestions: []string{"Set confirm=true or enable allow_send in config.json."},
		Hint:        "Call " + tool + " with confirm=true. It changes Outlook state.",
	}
}

func errAllowSendDisabled() *mcpError {
	return &mcpError{
		Code: "ALLOW_SEND_DISABLED",
		Message: "Sending is disabled. The draft is still saved; review it in Outlook and click Send, " +
			"or enable sending by setting allow_send: true in config.json.",
		Suggestions: []string{"Set confirm=true or enable allow_send in config.json."},
	}
}

func argError(key, format string, args ...any) *mcpError {
	return errInvalid(fmt.Sprintf("%s "+format, append([]any{key}, args...)...))
}
