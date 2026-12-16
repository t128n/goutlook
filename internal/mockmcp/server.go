package mockmcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// Options configures an in-process mock MCP server.
type Options struct {
	AllowSend bool
	Now       func() time.Time
	Seed      int64
}

// Server is a stateful, deterministic in-process MCP server implementing all
// 29 tools of msoutlook-mcp over the newline-delimited JSON-RPC 2.0 protocol.
type Server struct {
	mu        sync.Mutex
	allowSend bool
	seed      int64
	nowFn     func() time.Time

	folders  []*folder
	mails    map[string]*mail
	events   map[string]*calendarEvent
	contacts []*contact
	rules    []*rule

	draftSeq int
	replySeq int
	eventSeq int
	ruleSeq  int
}

var (
	supportedProtocolVersions = []string{
		"2025-11-25",
		"2025-06-18",
		"2025-03-26",
		"2024-11-05",
		"2024-10-07",
	}
	latestProtocolVersion = "2025-11-25"
)

// NewServer builds a mock server seeded with deterministic fixtures relative
// to Options.Now (default time.Now).
func NewServer(opts Options) *Server {
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	s := &Server{
		allowSend: opts.AllowSend,
		seed:      opts.Seed,
		nowFn:     nowFn,
	}
	base := nowFn().UTC()
	s.seedFixtures(base)
	return s
}

func (s *Server) currentTime() time.Time {
	return s.nowFn().UTC()
}

// ToolNames returns the ordered list of tools exposed by the mock server.
func (s *Server) ToolNames() []string {
	out := make([]string, 0, len(toolOrder))
	out = append(out, toolOrder...)
	return out
}

// Snapshot returns a small read-only view of server state for tests.
func (s *Server) Snapshot() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	folders := make([]map[string]any, 0, len(s.folders))
	for _, f := range s.folders {
		total, unread := s.folderCountsLocked(f.ID)
		folders = append(folders, map[string]any{
			"id":           f.ID,
			"name":         f.Name,
			"parent_id":    f.ParentID,
			"unread_count": unread,
			"total_count":  total,
		})
	}
	return map[string]any{
		"allow_send":    s.allowSend,
		"seed":          s.seed,
		"folders":       folders,
		"mail_count":    len(s.mails),
		"event_count":   len(s.events),
		"contact_count": len(s.contacts),
		"rule_count":    len(s.rules),
	}
}

type toolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolCallResult struct {
	Content []toolContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

func successToolResult(data any) toolCallResult {
	text, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return errorToolResult(errInternal(fmt.Sprintf("failed to encode tool result: %v", err)))
	}
	return toolCallResult{
		Content: []toolContent{{Type: "text", Text: string(text)}},
	}
}

func errorToolResult(e *mcpError) toolCallResult {
	text, err := json.MarshalIndent(e.asMap(), "", "  ")
	if err != nil {
		text = []byte(`{"error":"INTERNAL_ERROR","message":"failed to encode tool error"}`)
	}
	return toolCallResult{
		Content: []toolContent{{Type: "text", Text: string(text)}},
		IsError: true,
	}
}

func (s *Server) callTool(name string, args map[string]any) (res toolCallResult) {
	if args == nil {
		args = map[string]any{}
	}
	def, ok := toolRegistry[name]
	if !ok {
		return errorToolResult(errInvalid(fmt.Sprintf("unknown tool %q", name)))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	defer func() {
		if recovered := recover(); recovered != nil {
			switch e := recovered.(type) {
			case *mcpError:
				res = errorToolResult(e)
			case error:
				res = errorToolResult(errInternal(e.Error()))
			default:
				res = errorToolResult(errInternal(fmt.Sprint(recovered)))
			}
		}
	}()
	res = successToolResult(def.Handler(s, args))
	return res
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func isRawNull(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	return trimmed == "" || trimmed == "null"
}

func (s *Server) handleLine(line string) []byte {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal([]byte(line), &envelope); err != nil {
		return nil
	}
	methodRaw, hasMethod := envelope["method"]
	if !hasMethod {
		return nil
	}
	var method string
	if err := json.Unmarshal(methodRaw, &method); err != nil {
		return nil
	}
	params := map[string]any{}
	if paramsRaw, ok := envelope["params"]; ok && !isRawNull(paramsRaw) {
		var decoded map[string]any
		if err := json.Unmarshal(paramsRaw, &decoded); err == nil && decoded != nil {
			params = decoded
		}
	}
	idRaw, hasID := envelope["id"]
	if !hasID {
		// notifications/initialized, notifications/cancelled, etc.
		return nil
	}
	result, rpcErr := s.handleRequest(method, params)
	resp := map[string]any{
		"jsonrpc": "2.0",
		"id":      json.RawMessage(append([]byte(nil), idRaw...)),
	}
	if rpcErr != nil {
		resp["error"] = rpcErr
	} else {
		resp["result"] = result
	}
	payload, err := json.Marshal(resp)
	if err != nil {
		return nil
	}
	payload = append(payload, '\n')
	return payload
}

func (s *Server) handleRequest(method string, params map[string]any) (any, *rpcError) {
	switch method {
	case "initialize":
		requested, _ := params["protocolVersion"].(string)
		protocolVersion := latestProtocolVersion
		for _, supported := range supportedProtocolVersions {
			if requested == supported {
				protocolVersion = requested
				break
			}
		}
		return map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities": map[string]any{
				"tools":     map[string]any{},
				"resources": map[string]any{},
			},
			"serverInfo": map[string]any{
				"name":    "msoutlook-mcp",
				"version": mockVersion,
			},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": toolListEntries()}, nil
	case "tools/call":
		name, ok := params["name"].(string)
		if !ok {
			return nil, &rpcError{Code: -32602, Message: "Invalid tools/call request: name is required"}
		}
		args := map[string]any{}
		if rawArgs, exists := params["arguments"]; exists && rawArgs != nil {
			argMap, ok := rawArgs.(map[string]any)
			if !ok {
				return nil, &rpcError{Code: -32602, Message: "Invalid tools/call request: arguments must be an object"}
			}
			args = argMap
		}
		return s.callTool(name, args), nil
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
		}, nil
	case "resources/read":
		uri, _ := params["uri"].(string)
		if uri != "outlook://status" {
			return nil, &rpcError{Code: -32603, Message: fmt.Sprintf("Unknown resource: %s", uri)}
		}
		text, _ := json.MarshalIndent(map[string]any{
			"hasSession":  true,
			"tokenValid":  true,
			"tokenExpiry": formatTime(s.currentTime().Add(time.Hour)),
		}, "", "  ")
		return map[string]any{
			"contents": []any{
				map[string]any{
					"uri":      uri,
					"mimeType": "application/json",
					"text":     string(text),
				},
			},
		}, nil
	default:
		return nil, &rpcError{Code: -32601, Message: "Method not found"}
	}
}

// NewClientTransport returns the client end of an in-process pipe pair
// connected to a server goroutine serving the newline-delimited JSON-RPC
// protocol. Closing the transport cleanly stops the server goroutine.
func (s *Server) NewClientTransport() io.ReadWriteCloser {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	tr := &clientTransport{
		readR:        s2cR,
		writeW:       c2sW,
		serverReadR:  c2sR,
		serverWriteW: s2cW,
		serverDone:   make(chan struct{}),
	}
	go func() {
		defer close(tr.serverDone)
		defer s2cW.Close()
		s.serveStream(c2sR, s2cW)
	}()
	return tr
}

func (s *Server) serveStream(r io.Reader, w io.Writer) {
	reader := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			if resp := s.handleLine(string(line)); len(resp) > 0 {
				if _, writeErr := w.Write(resp); writeErr != nil {
					return
				}
			}
		}
		if err != nil {
			return
		}
	}
}

type clientTransport struct {
	readR        *io.PipeReader
	writeW       *io.PipeWriter
	serverReadR  *io.PipeReader
	serverWriteW *io.PipeWriter
	serverDone   chan struct{}
	closeOnce    sync.Once
}

func (t *clientTransport) Read(p []byte) (int, error) {
	return t.readR.Read(p)
}

func (t *clientTransport) Write(p []byte) (int, error) {
	return t.writeW.Write(p)
}

func (t *clientTransport) Close() error {
	t.closeOnce.Do(func() {
		_ = t.writeW.Close()
		_ = t.serverWriteW.Close()
		_ = t.serverReadR.Close()
		_ = t.readR.Close()
		<-t.serverDone
	})
	return nil
}
