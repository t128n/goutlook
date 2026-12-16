package diagnostics

import (
	"fmt"
	"net/url"
	"regexp"
	"runtime"
	"strings"

	"goutlook/internal/msoutlook/types"
)

var errorCodeMap = map[string]types.ErrorCode{
	"RECIPIENTS_NOT_ALLOWED":         types.GuardrailBlocked,
	"RECIPIENTS_NOT_ALLOWED_AT_SEND": types.GuardrailBlocked,
	"FROM_MAILBOX_NOT_ALLOWED":       types.GuardrailBlocked,
	"CONFIRM_REQUIRED":               types.GuardrailBlocked,
	"ALLOW_SEND_DISABLED":            types.GuardrailBlocked,
	"INVALID_ARGUMENT":               types.InvalidInput,
	"LOGIN_FAILED":                   types.BrowserError,
	"INTERNAL_ERROR":                 types.Unknown,
}

const IssueRepository = "t128n/msoutlook-mcp"
const bugReportTemplate = "bug_report.yml"

func ResolveDiagnosticCode(code string) types.ErrorCode {
	if hasCatalogCode(types.ErrorCode(code)) && code == string(types.ErrorCode(code)) {
		// Only exact uppercase catalog codes are known; map lookup confirms.
		if _, ok := catalogEntries[types.ErrorCode(code)]; ok {
			return types.ErrorCode(code)
		}
	}
	if mapped, ok := errorCodeMap[code]; ok {
		return mapped
	}
	return types.Unknown
}

type ReportIssuePayload struct {
	Repository   string `json:"repository"`
	Instructions string `json:"instructions"`
	Template     string `json:"template"`
	NewIssueURL  string `json:"newIssueUrl"`
}

type DiagnosticContext struct {
	ToolName   string
	Version    string
	APIContext string
}

type EnrichErrorOptions struct {
	Code       string
	Message    *string
	Detail     map[string]any
	ToolName   string
	Version    string
	APIContext string
}

var (
	exchangeRESTPattern = regexp.MustCompile(`(?i)exchange\s*rest`)
	graphPattern        = regexp.MustCompile(`(?i)graph`)
	substratePattern    = regexp.MustCompile(`(?i)substrate`)
	playwrightPattern   = regexp.MustCompile(`(?i)playwright|outlook\s*web|browser`)
)

func resolveAPIBackendOption(apiContext string) string {
	if apiContext == "" {
		return "Unknown"
	}
	if exchangeRESTPattern.MatchString(apiContext) {
		return "Exchange REST v2.0"
	}
	if graphPattern.MatchString(apiContext) {
		return "Microsoft Graph v1.0"
	}
	if substratePattern.MatchString(apiContext) {
		return "Substrate"
	}
	if playwrightPattern.MatchString(apiContext) {
		return "Outlook Web Playwright"
	}
	return "Unknown"
}

func buildReportIssue(diagnosticCode types.ErrorCode, rawCode, redactedMessage, toolName, version, apiContext string) ReportIssuePayload {
	toolLabel := "unknown"
	if toolName != "" {
		toolLabel = RedactString(toolName)
	}
	versionLabel := "unknown"
	if version != "" {
		versionLabel = RedactString(version)
	}
	apiLabel := "unspecified"
	if apiContext != "" {
		apiLabel = RedactString(apiContext)
	}
	apiBackend := resolveAPIBackendOption(apiContext)
	codeLabel := string(diagnosticCode)
	if rawCode != string(diagnosticCode) {
		codeLabel = fmt.Sprintf("%s (%s)", diagnosticCode, rawCode)
	}

	template := strings.Join([]string{
		"### Diagnostic Report",
		fmt.Sprintf("- **Diagnostic Code:** `%s`", codeLabel),
		fmt.Sprintf("- **Tool:** `%s`", toolLabel),
		fmt.Sprintf("- **Version:** `%s`", versionLabel),
		fmt.Sprintf("- **API Context:** %s", apiLabel),
		fmt.Sprintf("- **Runtime:** `%s`", runtime.Version()),
		"",
		"### Redacted Error Summary",
		"```",
		redactedMessage,
		"```",
		"",
		"### Steps to Reproduce",
		"1. ",
		"",
		"### Additional Context (Sanitized)",
		"_Do not include OAuth/bearer tokens, cookies, email addresses, message subjects/bodies, or tenant/user IDs._",
	}, "\n")

	shortSummary := string(diagnosticCode)
	if firstLine := strings.SplitN(redactedMessage, "\n", 2)[0]; firstLine != "" {
		runes := []rune(firstLine)
		if len(runes) > 80 {
			runes = runes[:80]
		}
		shortSummary = string(runes)
	}
	title := fmt.Sprintf("[%s] ", diagnosticCode)
	if toolName != "" {
		title += toolLabel + ": "
	}
	title += shortSummary

	errorDetailsLines := []string{fmt.Sprintf("Code: %s", codeLabel)}
	if apiContext != "" {
		errorDetailsLines = append(errorDetailsLines, fmt.Sprintf("API Context: %s", apiLabel))
	}
	errorDetailsLines = append(errorDetailsLines, fmt.Sprintf("Message: %s", redactedMessage))
	errorDetails := strings.Join(errorDetailsLines, "\n")

	environment := strings.Join([]string{
		fmt.Sprintf("- msoutlook-mcp version: %s", versionLabel),
		fmt.Sprintf("- Go version: %s", runtime.Version()),
		fmt.Sprintf("- OS: %s (%s)", runtime.GOOS, runtime.GOARCH),
	}, "\n")

	u := &url.URL{Scheme: "https", Host: "github.com", Path: "/" + IssueRepository + "/issues/new"}
	q := u.Query()
	q.Set("template", bugReportTemplate)
	q.Set("title", title)
	q.Set("diagnostic_code", string(diagnosticCode))
	q.Set("tool_name", toolLabel)
	q.Set("api_backend", apiBackend)
	q.Set("error_details", errorDetails)
	q.Set("environment", environment)
	u.RawQuery = q.Encode()

	return ReportIssuePayload{
		Repository: IssueRepository,
		Instructions: fmt.Sprintf(
			"Please report this issue at %s using the pre-filled template or newIssueUrl. "+
				"Do not include sensitive details such as OAuth/bearer tokens, cookies, email addresses, message subjects/bodies, or tenant/user IDs.",
			IssueRepository,
		),
		Template:    template,
		NewIssueURL: u.String(),
	}
}

func BuildEnrichedErrorData(options EnrichErrorOptions) map[string]any {
	resolvedCode := ResolveDiagnosticCode(options.Code)
	meta := GetDiagnosticMetadata(resolvedCode)

	redactedDetail := map[string]any{}
	if options.Detail != nil {
		if v, ok := RedactValue(options.Detail).(map[string]any); ok {
			redactedDetail = v
		}
	}

	rawMessage := meta.Why
	if options.Message != nil {
		rawMessage = *options.Message
	}
	redactedMessage := RedactString(rawMessage)

	retryable := meta.Retryable
	if v, ok := redactedDetail["retryable"].(bool); ok {
		retryable = v
	}

	suggestions := append([]string(nil), meta.Suggestions...)
	if rawSuggestions, ok := redactedDetail["suggestions"]; ok {
		if arr, ok := rawSuggestions.([]any); ok && len(arr) > 0 {
			suggestions = make([]string, 0, len(arr))
			for _, item := range arr {
				if s, ok := item.(string); ok {
					suggestions = append(suggestions, RedactString(s))
				} else {
					suggestions = append(suggestions, fmt.Sprint(item))
				}
			}
		} else if arr, ok := rawSuggestions.([]string); ok && len(arr) > 0 {
			suggestions = make([]string, 0, len(arr))
			for _, s := range arr {
				suggestions = append(suggestions, RedactString(s))
			}
		}
	}

	apiContext := options.APIContext
	if apiContext == "" {
		if s, ok := redactedDetail["apiContext"].(string); ok {
			apiContext = s
		}
	}

	out := make(map[string]any, len(redactedDetail)+6)
	for k, v := range redactedDetail {
		out[k] = v
	}
	out["error"] = options.Code
	out["message"] = redactedMessage
	out["docsUrl"] = meta.DocsURL
	out["retryable"] = retryable
	out["suggestions"] = suggestions
	if meta.Reportable {
		report := buildReportIssue(resolvedCode, options.Code, redactedMessage, options.ToolName, options.Version, apiContext)
		out["reportIssue"] = map[string]any{
			"repository":   report.Repository,
			"instructions": report.Instructions,
			"template":     report.Template,
			"newIssueUrl":  report.NewIssueURL,
		}
	}
	return out
}
