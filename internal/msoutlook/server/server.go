package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"goutlook/internal/msoutlook/auth"
	"goutlook/internal/msoutlook/config"
	"goutlook/internal/msoutlook/constants"
	"goutlook/internal/msoutlook/events"
	"goutlook/internal/msoutlook/tokenrefresh"
	"goutlook/internal/msoutlook/tools"
	"goutlook/internal/msoutlook/utils"
)

const eventsExtensionID = "io.modelcontextprotocol/events"

var supportedProtocolVersions = []string{
	"2025-11-25",
	"2025-06-18",
	"2025-03-26",
	"2024-11-05",
	"2024-10-07",
}

const latestProtocolVersion = "2025-11-25"

type OutlookServer struct {
	version       string
	registry      *tools.ToolRegistry
	toolContext   tools.ToolContext
	eventsConfig  events.EventsConfig
	eventsService *events.EventsService
}

func NewOutlookServer() *OutlookServer {
	paths := config.DefaultPaths()
	guardrails := config.GuardrailsFromPaths(paths)
	toolContext := tools.ToolContext{
		Guardrails: guardrails,
		Paths:      paths,
		Version:    constants.Version,
		Now:        time.Now,
	}
	return &OutlookServer{
		version:       constants.Version,
		registry:      tools.CreateTools(toolContext),
		toolContext:   toolContext,
		eventsConfig:  events.ResolveEventsConfig(nil),
		eventsService: events.NewEventsService(events.ResolveEventsConfig(nil)),
	}
}

func (s *OutlookServer) Version() string { return s.version }

func (s *OutlookServer) capabilities() map[string]any {
	capabilities := map[string]any{
		"tools":     map[string]any{},
		"resources": map[string]any{},
	}
	if s.eventsConfig.Enabled {
		capabilities["extensions"] = map[string]any{
			eventsExtensionID: map[string]any{"listChanged": false},
		}
	}
	return capabilities
}

type Session struct {
	server   *OutlookServer
	writer   io.Writer
	writeMu  sync.Mutex
	rootCtx  context.Context
	cancel   context.CancelFunc
	cancelMu sync.Mutex
	cancels  map[string]context.CancelFunc
	wg       sync.WaitGroup
	closed   bool
}

func (s *OutlookServer) NewSession(writer io.Writer) *Session {
	if s.eventsConfig.Enabled {
		utils.Info("events", fmt.Sprintf("MCP Events enabled (interval: %dms)", s.eventsConfig.IntervalMs))
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Session{
		server:  s,
		writer:  writer,
		rootCtx: ctx,
		cancel:  cancel,
		cancels: make(map[string]context.CancelFunc),
	}
}

func (s *Session) writeMessage(message any) error {
	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.closed {
		return errors.New("session closed")
	}
	_, err = s.writer.Write(payload)
	return err
}

type jsonRPCResult struct {
	Result  any    `json:"result"`
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type jsonRPCErrorResponse struct {
	JSONRPC string       `json:"jsonrpc"`
	ID      any          `json:"id"`
	Error   jsonRPCError `json:"error"`
}

type jsonRPCNotification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type requestInfo struct {
	ID     any
	Method string
	Params map[string]any
}

func idKey(id any) string {
	b, _ := json.Marshal(id)
	return string(b)
}

// HandleLine processes one JSON-RPC message line synchronously.
func (s *Session) HandleLine(line string) {
	line = strings.TrimSuffix(line, "\r")
	if strings.TrimSpace(line) == "" {
		return
	}
	var message map[string]any
	if err := json.Unmarshal([]byte(line), &message); err != nil {
		return
	}
	method, hasMethod := message["method"].(string)
	if !hasMethod {
		return
	}
	params, _ := message["params"].(map[string]any)
	id, hasID := message["id"]
	if !hasID {
		s.handleNotification(method, params)
		return
	}
	request := requestInfo{ID: id, Method: method, Params: params}
	ctx, cancel := context.WithCancel(s.rootCtx)
	key := idKey(id)
	s.cancelMu.Lock()
	s.cancels[key] = cancel
	s.cancelMu.Unlock()

	result, keepCancel, rpcErr := s.handleRequest(ctx, request)
	if rpcErr != nil {
		_ = s.writeMessage(jsonRPCErrorResponse{
			JSONRPC: "2.0",
			ID:      id,
			Error:   *rpcErr,
		})
	} else {
		_ = s.writeMessage(jsonRPCResult{Result: result, JSONRPC: "2.0", ID: id})
	}
	if !keepCancel {
		s.cancelMu.Lock()
		delete(s.cancels, key)
		s.cancelMu.Unlock()
		cancel()
	}
}

func (s *Session) handleNotification(method string, params map[string]any) {
	if method == "notifications/cancelled" {
		if rawID, ok := params["requestId"]; ok {
			key := idKey(rawID)
			s.cancelMu.Lock()
			cancel := s.cancels[key]
			delete(s.cancels, key)
			s.cancelMu.Unlock()
			if cancel != nil {
				cancel()
			}
		}
	}
}

func (s *Session) handleRequest(ctx context.Context, request requestInfo) (result any, keepCancel bool, rpcErr *jsonRPCError) {
	switch request.Method {
	case "initialize":
		requested, _ := request.Params["protocolVersion"].(string)
		protocolVersion := latestProtocolVersion
		for _, supported := range supportedProtocolVersions {
			if requested == supported {
				protocolVersion = requested
				break
			}
		}
		return map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    s.server.capabilities(),
			"serverInfo": map[string]any{
				"name":    "msoutlook-mcp",
				"version": s.server.version,
			},
		}, false, nil
	case "ping":
		return map[string]any{}, false, nil
	case "resources/list":
		return map[string]any{
			"resources": []any{
				map[string]any{
					"uri":         "outlook://status",
					"name":        "Authentication Status",
					"description": "Current authentication status for Outlook Web and Graph API",
					"mimeType":    "application/json",
				},
			},
		}, false, nil
	case "resources/read":
		uri, _ := request.Params["uri"].(string)
		if uri != "outlook://status" {
			return nil, false, &jsonRPCError{Code: -32603, Message: fmt.Sprintf("Unknown resource: %s", uri)}
		}
		text := s.server.statusResourceText()
		return map[string]any{
			"contents": []any{
				map[string]any{
					"uri":      uri,
					"mimeType": "application/json",
					"text":     text,
				},
			},
		}, false, nil
	case "tools/list":
		return map[string]any{"tools": s.server.registry.List()}, false, nil
	case "tools/call":
		name, ok := request.Params["name"].(string)
		if !ok {
			return nil, false, &jsonRPCError{Code: -32602, Message: "Invalid tools/call request: name is required"}
		}
		args := map[string]any{}
		if rawArgs, exists := request.Params["arguments"]; exists && rawArgs != nil {
			argMap, ok := rawArgs.(map[string]any)
			if !ok {
				return nil, false, &jsonRPCError{Code: -32602, Message: "Invalid tools/call request: arguments must be an object"}
			}
			args = argMap
		}
		return s.handleToolCall(name, args), false, nil
	case "events/list":
		if !s.server.eventsConfig.Enabled {
			return nil, false, &jsonRPCError{Code: -32601, Message: "Method not found"}
		}
		return struct {
			Events     []events.EventTypeDefinition `json:"events"`
			NextCursor any                          `json:"nextCursor"`
		}{Events: s.server.eventsService.List(), NextCursor: nil}, false, nil
	case "events/poll":
		if !s.server.eventsConfig.Enabled {
			return nil, false, &jsonRPCError{Code: -32601, Message: "Method not found"}
		}
		pollParams, err := parsePollParams(request.Params)
		if err != nil {
			return nil, false, &jsonRPCError{Code: -32602, Message: err.Error()}
		}
		pollResult, err := s.server.eventsService.Poll(pollParams)
		if err != nil {
			return nil, false, &jsonRPCError{Code: -32603, Message: err.Error()}
		}
		return pollResult, false, nil
	case "events/stream":
		if !s.server.eventsConfig.Enabled {
			return nil, false, &jsonRPCError{Code: -32601, Message: "Method not found"}
		}
		streamParams, err := parseStreamParams(request.Params)
		if err != nil {
			return nil, false, &jsonRPCError{Code: -32602, Message: err.Error()}
		}
		notify := func(method string, params map[string]any) error {
			return s.writeMessage(jsonRPCNotification{JSONRPC: "2.0", Method: method, Params: params})
		}
		streamResult, err := s.server.eventsService.Stream(request.ID, streamParams, notify, ctx)
		if err != nil {
			return nil, false, &jsonRPCError{Code: -32603, Message: err.Error()}
		}
		return streamResult, true, nil
	default:
		return nil, false, &jsonRPCError{Code: -32601, Message: "Method not found"}
	}
}

func parsePollParams(params map[string]any) (events.PollParams, error) {
	name, ok := params["name"].(string)
	if !ok || name == "" {
		return events.PollParams{}, errors.New("Invalid params: name is required")
	}
	out := events.PollParams{Name: name, Arguments: params["arguments"]}
	if cursor, ok := params["cursor"].(string); ok {
		out.Cursor = cursor
	}
	if maxAge, ok := paramPositiveInt(params["maxAgeMs"]); ok {
		out.MaxAgeMs = &maxAge
	} else if _, exists := params["maxAgeMs"]; exists && params["maxAgeMs"] != nil {
		return out, errors.New("Invalid params: maxAgeMs must be a positive integer")
	}
	if maxEvents, ok := paramPositiveInt(params["maxEvents"]); ok {
		out.MaxEvents = &maxEvents
	} else if _, exists := params["maxEvents"]; exists && params["maxEvents"] != nil {
		return out, errors.New("Invalid params: maxEvents must be a positive integer")
	}
	return out, nil
}

func parseStreamParams(params map[string]any) (events.StreamParams, error) {
	name, ok := params["name"].(string)
	if !ok || name == "" {
		return events.StreamParams{}, errors.New("Invalid params: name is required")
	}
	out := events.StreamParams{Name: name, Arguments: params["arguments"]}
	if cursor, ok := params["cursor"].(string); ok {
		out.Cursor = cursor
	}
	if maxAge, ok := paramPositiveInt(params["maxAgeMs"]); ok {
		out.MaxAgeMs = &maxAge
	} else if v, exists := params["maxAgeMs"]; exists && v != nil {
		return out, errors.New("Invalid params: maxAgeMs must be a positive integer")
	}
	if heartbeat, ok := paramPositiveInt(params["heartbeatMs"]); ok {
		out.HeartbeatMs = &heartbeat
	} else if v, exists := params["heartbeatMs"]; exists && v != nil {
		return out, errors.New("Invalid params: heartbeatMs must be a positive integer")
	}
	return out, nil
}

func paramPositiveInt(v any) (int, bool) {
	f, ok := v.(float64)
	if !ok || f <= 0 || f != float64(int(f)) {
		return 0, false
	}
	return int(f), true
}

func (s *Session) handleToolCall(name string, args map[string]any) (response any) {
	defer func() {
		if recovered := recover(); recovered != nil {
			errResponse := tools.ResponseForError(recovered, tools.DiagnosticContext{ToolName: name, Version: s.server.version})
			response = map[string]any{
				"content": []any{
					map[string]any{"type": "text", "text": utils.JSONStringify(errResponse.Data, "  ")},
				},
				"isError": true,
			}
		}
	}()
	result := s.server.registry.Call(name, args)
	if result.IsError && name != "outlook_login" && name != "outlook_status" {
		if errData, ok := result.Data.(map[string]any); ok {
			if errCode, ok := errData["error"].(string); ok && (errCode == "AUTH_EXPIRED" || errCode == "AUTH_REQUIRED") {
				utils.Warn("auto-refresh", fmt.Sprintf("Tool %s failed with %s. Refreshing tokens...", name, errCode))
				refreshRes := tokenrefresh.RefreshCoreTokens()
				if refreshRes.OK {
					utils.Info("auto-refresh", fmt.Sprintf("Tokens refreshed. Retrying %s...", name))
					result = s.server.registry.Call(name, args)
				}
			}
		}
	}
	content := map[string]any{
		"content": []any{
			map[string]any{"type": "text", "text": utils.JSONStringify(result.Data, "  ")},
		},
	}
	if result.IsError {
		content["isError"] = true
	}
	return content
}

type resourceStatus struct {
	HasSession  bool `json:"hasSession"`
	TokenValid  bool `json:"tokenValid"`
	TokenExpiry any  `json:"tokenExpiry"`
}

func (s *OutlookServer) statusResourceText() string {
	outlookToken := auth.ExtractOutlookServiceToken(nil)
	graphToken := auth.ExtractGraphToken(nil)
	now := time.Now()
	outlookValid := outlookToken != nil && outlookToken.Expiry.After(now)
	graphMailValid := graphToken != nil && graphToken.Expiry.After(now) && auth.HasGraphMailScopes(graphToken.Token)
	var token *auth.TokenInfo
	if outlookValid {
		token = outlookToken
	} else if graphMailValid {
		token = graphToken
	} else if outlookToken != nil {
		token = outlookToken
	} else {
		token = graphToken
	}
	valid := outlookValid || graphMailValid
	var expiry any
	if token != nil {
		expiry = auth.ISOString(token.Expiry)
	}
	return utils.JSONStringify(resourceStatus{
		HasSession:  auth.HasSessionState(),
		TokenValid:  valid,
		TokenExpiry: expiry,
	}, "  ")
}

func (s *Session) Close() {
	s.cancelMu.Lock()
	if s.closed {
		s.cancelMu.Unlock()
		return
	}
	s.closed = true
	for key, cancel := range s.cancels {
		cancel()
		delete(s.cancels, key)
	}
	s.cancelMu.Unlock()
	s.cancel()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
}

// ProcessReader reads newline-delimited JSON-RPC requests and dispatches them.
func (s *Session) ProcessReader(reader io.Reader) error {
	scanner := bufio.NewReader(reader)
	for {
		line, err := scanner.ReadString('\n')
		if len(line) > 0 {
			trimmed := strings.TrimRight(line, "\r\n")
			if strings.TrimSpace(trimmed) != "" {
				s.wg.Add(1)
				go func(text string) {
					defer s.wg.Done()
					s.HandleLine(text)
				}(trimmed)
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				s.wg.Wait()
				return nil
			}
			return err
		}
	}
}

func (s *OutlookServer) StartStdin() error {
	session := s.NewSession(os.Stdout)
	defer session.Close()
	utils.Info("server", fmt.Sprintf("Outlook MCP server running on stdio (v%s)", s.version))
	return session.ProcessReader(os.Stdin)
}
