package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
	"sync/atomic"
)

const (
	ClientName            = "goutlook"
	ClientVersion         = "0.1.0"
	ProtocolVersionLatest = "2025-06-18"
)

// ErrClientClosed is returned by pending and subsequent calls after Close.
var ErrClientClosed = errors.New("mcp: client closed")

// RPCError is a JSON-RPC error object returned by the server.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("mcp: json-rpc error %d: %s", e.Code, e.Message)
}

type rpcResponse struct {
	Result json.RawMessage
	RPCErr *RPCError
	Err    error
}

type pendingCall struct {
	ch chan rpcResponse
}

type clientState struct {
	t io.ReadWriteCloser

	writeMu sync.Mutex

	mu           sync.Mutex
	pending      map[string]*pendingCall
	closed       bool
	transportErr error

	nextID     atomic.Int64
	readerDone chan struct{}
	readerOnce sync.Once

	initMu      sync.Mutex
	initialized bool
	serverInfo  *ServerInfo

	closeOnce sync.Once
	closeErr  error
}

// NewClient wraps an open newline-delimited JSON-RPC transport.
func NewClient(t io.ReadWriteCloser) *Client {
	st := &clientState{
		t:       t,
		pending: make(map[string]*pendingCall),
	}
	if t != nil {
		st.readerDone = make(chan struct{})
		go st.readLoop()
	}
	return &Client{state: st}
}

func (c *Client) st() *clientState {
	if c == nil {
		return nil
	}
	return c.state
}

func idKey(id any) string {
	// Normalize numbers and numeric strings to the same key. JSON-RPC servers
	// echo request ids, but some implementations stringify numeric ids.
	switch v := id.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(v), 'f', -1, 32)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case json.Number:
		return v.String()
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprintf("%v", v)
		}
		return string(b)
	}
}

func isJSONNull(raw json.RawMessage) bool {
	return len(raw) == 0 || string(raw) == "null"
}

func (s *clientState) readLoop() {
	defer close(s.readerDone)
	reader := bufio.NewReaderSize(s.t, 64*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			s.handleIncomingLine(line)
		}
		if err != nil {
			s.shutdown(err)
			return
		}
	}
}

func (s *clientState) handleIncomingLine(line []byte) {
	for len(line) > 0 && (line[len(line)-1] == '\n' || line[len(line)-1] == '\r' || line[len(line)-1] == ' ' || line[len(line)-1] == '\t') {
		line = line[:len(line)-1]
	}
	if len(line) == 0 {
		return
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(line, &envelope); err != nil {
		// Malformed lines (logs, noise, truncated JSON) are ignored.
		return
	}
	if _, hasMethod := envelope["method"]; hasMethod {
		// Server notifications (and server-initiated requests) are ignored.
		return
	}
	idRaw, hasID := envelope["id"]
	if !hasID || isJSONNull(idRaw) {
		return
	}
	var idVal any
	if err := json.Unmarshal(idRaw, &idVal); err != nil {
		return
	}
	key := idKey(idVal)

	resp := rpcResponse{}
	if errRaw, hasErr := envelope["error"]; hasErr && !isJSONNull(errRaw) {
		var rpcErr RPCError
		if err := json.Unmarshal(errRaw, &rpcErr); err != nil {
			return
		}
		resp.RPCErr = &rpcErr
	} else if resultRaw, ok := envelope["result"]; ok {
		resp.Result = append(json.RawMessage(nil), resultRaw...)
	} else {
		return
	}

	s.mu.Lock()
	p := s.pending[key]
	if p != nil {
		delete(s.pending, key)
	}
	s.mu.Unlock()
	if p != nil {
		p.ch <- resp
	}
}

func (s *clientState) shutdown(err error) {
	if err == nil {
		err = io.EOF
	}
	s.mu.Lock()
	if s.transportErr == nil {
		s.transportErr = err
	}
	failed := make([]*pendingCall, 0, len(s.pending))
	for key, p := range s.pending {
		delete(s.pending, key)
		failed = append(failed, p)
	}
	s.mu.Unlock()
	for _, p := range failed {
		p.ch <- rpcResponse{Err: err}
	}
}

func (s *clientState) writeJSON(message any) error {
	if s.t == nil {
		return errors.New("mcp: nil transport")
	}
	payload, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("mcp: encode message: %w", err)
	}
	payload = append(payload, '\n')
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	for len(payload) > 0 {
		n, err := s.t.Write(payload)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		payload = payload[n:]
	}
	return nil
}

func (s *clientState) request(ctx context.Context, method string, params any, out any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.t == nil {
		return errors.New("mcp: nil transport")
	}
	if params == nil {
		params = map[string]any{}
	}

	id := s.nextID.Add(1)
	key := idKey(id)
	p := &pendingCall{ch: make(chan rpcResponse, 1)}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ErrClientClosed
	}
	if s.transportErr != nil {
		err := s.transportErr
		s.mu.Unlock()
		return err
	}
	s.pending[key] = p
	s.mu.Unlock()

	req := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}
	if err := s.writeJSON(req); err != nil {
		s.removePending(key)
		return fmt.Errorf("mcp: write %s request: %w", method, err)
	}

	select {
	case resp := <-p.ch:
		if resp.Err != nil {
			return resp.Err
		}
		if resp.RPCErr != nil {
			return resp.RPCErr
		}
		if out != nil && len(resp.Result) > 0 && !isJSONNull(resp.Result) {
			if err := json.Unmarshal(resp.Result, out); err != nil {
				return fmt.Errorf("mcp: decode %s result: %w", method, err)
			}
		}
		return nil
	case <-ctx.Done():
		if s.removePending(key) {
			_ = s.writeJSON(map[string]any{
				"jsonrpc": "2.0",
				"method":  "notifications/cancelled",
				"params": map[string]any{
					"requestId": id,
					"reason":    ctx.Err().Error(),
				},
			})
		}
		return ctx.Err()
	}
}

func (s *clientState) removePending(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.pending[key]; ok {
		delete(s.pending, key)
		return true
	}
	return false
}

// Initialize performs the MCP initialize handshake and sends
// notifications/initialized. It is idempotent: later calls return the first
// successful result without sending another initialize request.
func (c *Client) Initialize(ctx context.Context) (*ServerInfo, error) {
	s := c.st()
	if s == nil {
		return nil, errors.New("mcp: nil client")
	}
	s.initMu.Lock()
	defer s.initMu.Unlock()
	if s.initialized && s.serverInfo != nil {
		info := *s.serverInfo
		return &info, nil
	}
	params := map[string]any{
		"protocolVersion": ProtocolVersionLatest,
		"capabilities":    map[string]any{},
		"clientInfo": map[string]any{
			"name":    ClientName,
			"version": ClientVersion,
		},
	}
	var result struct {
		ProtocolVersion string     `json:"protocolVersion"`
		ServerInfo      ServerInfo `json:"serverInfo"`
	}
	if err := s.request(ctx, "initialize", params, &result); err != nil {
		return nil, err
	}
	if err := s.writeJSON(map[string]any{
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	}); err != nil {
		return nil, fmt.Errorf("mcp: write notifications/initialized: %w", err)
	}
	info := result.ServerInfo
	info.ProtocolVersion = result.ProtocolVersion
	s.serverInfo = &info
	s.initialized = true
	out := info
	return &out, nil
}

func (c *Client) ensureInitialized(ctx context.Context) error {
	s := c.st()
	if s == nil {
		return errors.New("mcp: nil client")
	}
	s.initMu.Lock()
	initialized := s.initialized
	s.initMu.Unlock()
	if initialized {
		return nil
	}
	_, err := c.Initialize(ctx)
	return err
}

// ListTools calls tools/list, lazily initializing the session first.
func (c *Client) ListTools(ctx context.Context) ([]Tool, error) {
	if err := c.ensureInitialized(ctx); err != nil {
		return nil, err
	}
	var result struct {
		Tools []Tool `json:"tools"`
	}
	if err := c.st().request(ctx, "tools/list", map[string]any{}, &result); err != nil {
		return nil, err
	}
	if result.Tools == nil {
		result.Tools = []Tool{}
	}
	return result.Tools, nil
}

// CallTool calls tools/call, lazily initializing the session first.
func (c *Client) CallTool(ctx context.Context, name string, args map[string]any) (ToolResult, error) {
	if err := c.ensureInitialized(ctx); err != nil {
		return ToolResult{}, err
	}
	if args == nil {
		args = map[string]any{}
	}
	params := map[string]any{
		"name":      name,
		"arguments": args,
	}
	var result ToolResult
	if err := c.st().request(ctx, "tools/call", params, &result); err != nil {
		return ToolResult{}, err
	}
	return result, nil
}

// Close fails pending calls, closes the transport, and waits for the reader
// goroutine to exit. It is safe to call more than once.
func (c *Client) Close() error {
	s := c.st()
	if s == nil {
		return nil
	}
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		failed := make([]*pendingCall, 0, len(s.pending))
		for key, p := range s.pending {
			delete(s.pending, key)
			failed = append(failed, p)
		}
		s.mu.Unlock()
		for _, p := range failed {
			p.ch <- rpcResponse{Err: ErrClientClosed}
		}
		if s.t != nil {
			s.closeErr = s.t.Close()
		}
		if s.readerDone != nil {
			<-s.readerDone
		}
	})
	return s.closeErr
}
