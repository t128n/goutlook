package tools

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"goutlook/internal/msoutlook/config"
	"goutlook/internal/msoutlook/diagnostics"
	"goutlook/internal/msoutlook/types"
)

type JsonSchema map[string]any

type ToolResponse struct {
	Data    any  `json:"data"`
	IsError bool `json:"isError,omitempty"`
}

type ToolHandler func(args map[string]any) ToolResponse

type ToolDefinition struct {
	Name        string
	Description string
	InputSchema JsonSchema
	Handler     ToolHandler
}

type ToolContext struct {
	Guardrails *config.Guardrails
	Paths      config.AppPaths
	Version    string
	Now        func() time.Time
}

type ToolListEntry struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	InputSchema JsonSchema `json:"inputSchema"`
}

type ToolArgumentError struct {
	Message string
}

func (e *ToolArgumentError) Error() string { return e.Message }

func OK(data any) ToolResponse {
	return ToolResponse{Data: data}
}

func failInternal(code string, message *string, detail map[string]any, context ...DiagnosticContext) ToolResponse {
	var ctx DiagnosticContext
	if len(context) > 0 {
		ctx = context[0]
	}
	return ToolResponse{
		Data: diagnostics.BuildEnrichedErrorData(diagnostics.EnrichErrorOptions{
			Code:       code,
			Message:    message,
			Detail:     detail,
			ToolName:   ctx.ToolName,
			Version:    ctx.Version,
			APIContext: ctx.APIContext,
		}),
		IsError: true,
	}
}

// Fail returns an enriched tool error with an explicit message.
func Fail(code, message string, detail ...map[string]any) ToolResponse {
	var d map[string]any
	if len(detail) > 0 {
		d = detail[0]
	}
	msg := message
	return failInternal(code, &msg, d)
}

// FailNoMessage returns an enriched tool error using the catalog's why text.
func FailNoMessage(code string, detail ...map[string]any) ToolResponse {
	var d map[string]any
	if len(detail) > 0 {
		d = detail[0]
	}
	return failInternal(code, nil, d)
}

type DiagnosticContext = diagnostics.DiagnosticContext

// ResponseForError maps thrown values into enriched tool error responses.
func ResponseForError(e any, context ...DiagnosticContext) ToolResponse {
	var ctx DiagnosticContext
	if len(context) > 0 {
		ctx = context[0]
	}
	switch err := e.(type) {
	case *ToolArgumentError:
		return failInternal("INVALID_ARGUMENT", &err.Message, nil, ctx)
	case *types.McpError:
		detail := map[string]any{
			"retryable":   err.Retryable,
			"suggestions": err.Suggestions,
		}
		if err.RetryAfterMs != nil {
			detail["retryAfterMs"] = *err.RetryAfterMs
		}
		return failInternal(string(err.Code), &err.Message, detail, ctx)
	case error:
		msg := err.Error()
		return failInternal("INTERNAL_ERROR", &msg, nil, ctx)
	default:
		msg := fmt.Sprint(e)
		return failInternal("INTERNAL_ERROR", &msg, nil, ctx)
	}
}

type ToolRegistry struct {
	tools   map[string]ToolDefinition
	order   []string
	version string
}

func NewToolRegistry(definitions []ToolDefinition, options ...struct{ Version string }) *ToolRegistry {
	r := &ToolRegistry{tools: make(map[string]ToolDefinition)}
	if len(options) > 0 {
		r.version = options[0].Version
	}
	for _, def := range definitions {
		if _, exists := r.tools[def.Name]; exists {
			panic(fmt.Sprintf("duplicate tool %s", def.Name))
		}
		r.tools[def.Name] = def
		r.order = append(r.order, def.Name)
	}
	return r
}

func (r *ToolRegistry) List() []ToolListEntry {
	out := make([]ToolListEntry, 0, len(r.order))
	for _, name := range r.order {
		def := r.tools[name]
		out = append(out, ToolListEntry{
			Name:        def.Name,
			Description: def.Description,
			InputSchema: def.InputSchema,
		})
	}
	return out
}

func (r *ToolRegistry) Has(name string) bool {
	_, ok := r.tools[name]
	return ok
}

func (r *ToolRegistry) Call(name string, args map[string]any) (response ToolResponse) {
	if args == nil {
		args = map[string]any{}
	}
	context := DiagnosticContext{ToolName: name, Version: r.version}
	def, ok := r.tools[name]
	if !ok {
		return ResponseForError(&ToolArgumentError{Message: fmt.Sprintf("unknown tool %q", name)}, context)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			response = ResponseForError(recovered, context)
		}
	}()
	response = def.Handler(args)
	if response.IsError {
		if dataMap, ok := response.Data.(map[string]any); ok {
			if rawError, hasError := dataMap["error"]; hasError {
				rawData := dataMap
				code := fmt.Sprint(rawError)
				var messagePtr *string
				if messageValue, exists := rawData["message"]; exists {
					if messageStr, ok := messageValue.(string); ok {
						messagePtr = &messageStr
					}
				}
				rest := make(map[string]any, len(rawData))
				for k, v := range rawData {
					if k == "error" || k == "message" {
						continue
					}
					rest[k] = v
				}
				return failInternal(code, messagePtr, rest, context)
			}
		}
	}
	return response
}

func Tool(name, description string, inputSchema JsonSchema, handler ToolHandler) ToolDefinition {
	return ToolDefinition{Name: name, Description: description, InputSchema: inputSchema, Handler: handler}
}

func jsonNumberString(v any) string {
	switch x := v.(type) {
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.Number:
		return x.String()
	default:
		return fmt.Sprint(v)
	}
}
