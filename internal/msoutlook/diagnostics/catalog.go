package diagnostics

import (
	"strings"

	"goutlook/internal/msoutlook/types"
)

const DiagnosticDocsBase = "https://t128n.github.io/msoutlook-mcp/reference/errors/#"

type DiagnosticData struct {
	Retryable   bool     `json:"retryable"`
	Reportable  bool     `json:"reportable"`
	Suggestions []string `json:"suggestions"`
}

type DiagnosticMetadata struct {
	Code        types.ErrorCode `json:"code"`
	DocsURL     string          `json:"docsUrl"`
	Why         string          `json:"why"`
	Fix         string          `json:"fix"`
	Retryable   bool            `json:"retryable"`
	Reportable  bool            `json:"reportable"`
	Suggestions []string        `json:"suggestions"`
}

type catalogEntry struct {
	why         string
	fix         string
	retryable   bool
	reportable  bool
	suggestions []string
}

var catalogEntries = map[types.ErrorCode]catalogEntry{
	types.AuthRequired: {
		why:         "Authentication is required because no valid Outlook, Graph, or Substrate session token is available.",
		fix:         "Call outlook_login to authenticate with Microsoft Outlook and persist a session.",
		retryable:   false,
		reportable:  false,
		suggestions: []string{"Call outlook_login to authenticate with Microsoft Outlook."},
	},
	types.AuthExpired: {
		why:         "The cached authentication session or OAuth token has expired or been rejected (HTTP 401).",
		fix:         "Call outlook_login to refresh or re-establish your Microsoft Outlook session.",
		retryable:   false,
		reportable:  false,
		suggestions: []string{"Call outlook_login to authenticate with Microsoft Outlook."},
	},
	types.AccessDenied: {
		why:        "Microsoft Outlook rejected the request due to insufficient permissions or tenant policy (HTTP 403).",
		fix:        "Verify account permissions for the target mailbox, folder, or calendar and re-authenticate if needed.",
		retryable:  false,
		reportable: false,
		suggestions: []string{
			"Verify you have permission to access the requested mailbox or resource.",
			"Call outlook_login if your session permissions recently changed.",
		},
	},
	types.RateLimited: {
		why:         "Microsoft APIs throttled the request because too many requests were sent in a short window (HTTP 429).",
		fix:         "Wait for the Retry-After interval before retrying and reduce request frequency.",
		retryable:   true,
		reportable:  false,
		suggestions: []string{"Wait before retrying.", "Reduce request frequency."},
	},
	types.NotFound: {
		why:         "The requested email, event, contact, folder, or attachment could not be found (HTTP 404).",
		fix:         "Verify the entry ID or search query and confirm the item still exists.",
		retryable:   false,
		reportable:  false,
		suggestions: []string{"Verify the ID or search query and ensure the item exists."},
	},
	types.InvalidInput: {
		why:         "The tool arguments or request payload failed validation or were rejected by the server (HTTP 400/422).",
		fix:         "Check the tool parameter schema, required fields, and value constraints.",
		retryable:   false,
		reportable:  false,
		suggestions: []string{"Check the input arguments and parameter constraints."},
	},
	types.APIError: {
		why:        "An upstream Microsoft API (Exchange REST, Graph, or Substrate) returned an unexpected server error.",
		fix:        "Retry the operation; if the error persists, report the diagnostic to t128n/msoutlook-mcp.",
		retryable:  true,
		reportable: true,
		suggestions: []string{
			"Retry the request in case of a transient upstream outage.",
			"If persistent, file a bug report using the provided template.",
		},
	},
	types.APISchemaChanged: {
		why:        "The upstream Microsoft API response did not match the expected contract or schema.",
		fix:        "Report this schema/contract drift to t128n/msoutlook-mcp so the client parser can be updated.",
		retryable:  false,
		reportable: true,
		suggestions: []string{
			"Do not retry repeatedly; the upstream response shape likely changed.",
			"File a bug report at t128n/msoutlook-mcp with the redacted diagnostic template.",
		},
	},
	types.BrowserError: {
		why:        "Playwright browser automation failed while authenticating or interacting with Outlook Web.",
		fix:        "Check local browser/Playwright installation and retry; if persistent, report the issue.",
		retryable:  false,
		reportable: true,
		suggestions: []string{
			"Verify Playwright Chromium is installed and Outlook Web is reachable.",
			"If persistent, file a bug report using the provided template.",
		},
	},
	types.NetworkError: {
		why:        "A network connectivity or transport error prevented reaching Microsoft Outlook endpoints.",
		fix:        "Check internet/VPN/proxy connectivity and retry the request.",
		retryable:  true,
		reportable: true,
		suggestions: []string{
			"Check network connectivity, DNS, and proxy settings.",
			"Retry the operation; report if it persists across healthy networks.",
		},
	},
	types.Timeout: {
		why:         "The request or browser operation exceeded the configured timeout.",
		fix:         "Retry the operation or reduce the requested page size / date range.",
		retryable:   true,
		reportable:  false,
		suggestions: []string{"Retry the operation.", "Reduce limit/page size or narrow the query."},
	},
	types.GuardrailBlocked: {
		why:         "A safety guardrail (allow_send or confirm=true) blocked this write.",
		fix:         "Set allow_send: true in config.json or pass confirm=true when intentionally sending.",
		retryable:   false,
		reportable:  false,
		suggestions: []string{"Set confirm=true or enable allow_send in config.json."},
	},
	types.Unknown: {
		why:        "An unexpected or unclassified error occurred inside msoutlook-mcp.",
		fix:        "Inspect the diagnostic details and report the issue to t128n/msoutlook-mcp if reproducible.",
		retryable:  false,
		reportable: true,
		suggestions: []string{
			"Verify input arguments and try again.",
			"If reproducible, file a bug report using the provided template.",
		},
	},
}

// DiagnosticCodes lists the catalog codes in canonical order.
var DiagnosticCodes = []types.ErrorCode{
	types.AuthRequired, types.AuthExpired, types.AccessDenied, types.RateLimited,
	types.NotFound, types.InvalidInput, types.APIError, types.APISchemaChanged,
	types.BrowserError, types.NetworkError, types.Timeout, types.GuardrailBlocked, types.Unknown,
}

func hasCatalogCode(code types.ErrorCode) bool {
	_, ok := catalogEntries[code]
	return ok
}

func DiagnosticDocsURL(code types.ErrorCode) string {
	return DiagnosticDocsBase + strings.ToLower(string(code))
}

func GetDiagnosticMetadata(code types.ErrorCode) DiagnosticMetadata {
	entry, ok := catalogEntries[code]
	resolved := code
	if !ok {
		entry = catalogEntries[types.Unknown]
		resolved = types.Unknown
	}
	suggestions := append([]string(nil), entry.suggestions...)
	return DiagnosticMetadata{
		Code:        resolved,
		DocsURL:     DiagnosticDocsURL(resolved),
		Why:         entry.why,
		Fix:         entry.fix,
		Retryable:   entry.retryable,
		Reportable:  entry.reportable,
		Suggestions: suggestions,
	}
}

type Diagnostic struct {
	Code  string         `json:"code"`
	Docs  string         `json:"docs"`
	Why   string         `json:"why"`
	Fix   string         `json:"fix"`
	Data  DiagnosticData `json:"data"`
	Cause any            `json:"cause,omitempty"`
}

type DiagnosticOptions struct {
	Detail string
	Cause  any
}

func CreateDiagnostic(code types.ErrorCode, options ...DiagnosticOptions) Diagnostic {
	var opts DiagnosticOptions
	if len(options) > 0 {
		opts = options[0]
	}
	resolved := code
	if !hasCatalogCode(resolved) {
		resolved = types.Unknown
	}
	entry := catalogEntries[resolved]
	why := entry.why
	if opts.Detail != "" {
		why = entry.why + " (" + RedactString(opts.Detail) + ")"
	}
	var cause any
	if opts.Cause != nil {
		cause = RedactValue(opts.Cause)
	}
	return Diagnostic{
		Code: string(resolved),
		Docs: DiagnosticDocsURL(resolved),
		Why:  why,
		Fix:  entry.fix,
		Data: DiagnosticData{
			Retryable:   entry.retryable,
			Reportable:  entry.reportable,
			Suggestions: append([]string(nil), entry.suggestions...),
		},
		Cause: cause,
	}
}
