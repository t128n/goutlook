package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"
)

type fakeRequest struct {
	Method string
	ID     json.RawMessage
	HasID  bool
	Params json.RawMessage
}

func (r fakeRequest) paramsMap() map[string]any {
	out := map[string]any{}
	if len(r.Params) > 0 {
		_ = json.Unmarshal(r.Params, &out)
	}
	return out
}

type fakeServer struct {
	t       *testing.T
	conn    net.Conn
	writeMu sync.Mutex
	done    chan struct{}
	handler func(req fakeRequest, fs *fakeServer)
}

func newFakeServer(t *testing.T, handler func(req fakeRequest, fs *fakeServer)) (*Client, *fakeServer) {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	fs := &fakeServer{t: t, conn: serverConn, done: make(chan struct{}), handler: handler}
	go fs.loop()
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
		select {
		case <-fs.done:
		case <-time.After(time.Second):
			t.Errorf("fake server goroutine did not stop")
		}
	})
	return NewClient(clientConn), fs
}

func (fs *fakeServer) loop() {
	defer close(fs.done)
	reader := bufio.NewReaderSize(fs.conn, 64*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			trimmed := strings.TrimSpace(string(line))
			if trimmed != "" {
				var req fakeRequest
				var env map[string]json.RawMessage
				if json.Unmarshal([]byte(trimmed), &env) == nil {
					_ = json.Unmarshal(env["method"], &req.Method)
					if idRaw, ok := env["id"]; ok {
						req.ID = append(json.RawMessage(nil), idRaw...)
						req.HasID = true
					}
					req.Params = env["params"]
					if fs.handler != nil {
						fs.handler(req, fs)
					}
				}
			}
		}
		if err != nil {
			return
		}
	}
}

func (fs *fakeServer) writeMessage(message any) {
	payload, err := json.Marshal(message)
	if err != nil {
		fs.t.Errorf("marshal fake response: %v", err)
		return
	}
	payload = append(payload, '\n')
	fs.writeMu.Lock()
	defer fs.writeMu.Unlock()
	_, _ = fs.conn.Write(payload)
}

func (fs *fakeServer) writeRaw(text string) {
	fs.writeMu.Lock()
	defer fs.writeMu.Unlock()
	_, _ = fs.conn.Write([]byte(text))
}

func (fs *fakeServer) respond(id json.RawMessage, result any) {
	fs.writeMessage(map[string]any{
		"jsonrpc": "2.0",
		"id":      json.RawMessage(append([]byte(nil), id...)),
		"result":  result,
	})
}

func (fs *fakeServer) respondError(id json.RawMessage, code int, message string) {
	fs.writeMessage(map[string]any{
		"jsonrpc": "2.0",
		"id":      json.RawMessage(append([]byte(nil), id...)),
		"error":   map[string]any{"code": code, "message": message},
	})
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

var initResult = map[string]any{
	"protocolVersion": "2025-06-18",
	"capabilities":    map[string]any{"tools": map[string]any{}},
	"serverInfo":      map[string]any{"name": "fake-mcp", "version": "9.9.9"},
}

func TestInitializeAndLazyInitIdempotent(t *testing.T) {
	var mu sync.Mutex
	var methods []string
	initCount := 0
	client, _ := newFakeServer(t, func(req fakeRequest, fs *fakeServer) {
		mu.Lock()
		methods = append(methods, req.Method)
		mu.Unlock()
		if !req.HasID {
			return
		}
		switch req.Method {
		case "initialize":
			params := parseParams(req.Params)
			if params["protocolVersion"] != "2025-06-18" {
				fs.respondError(req.ID, -32602, "bad protocolVersion")
				return
			}
			info, _ := params["clientInfo"].(map[string]any)
			if info["name"] != "goutlook" || info["version"] != "0.1.0" {
				fs.respondError(req.ID, -32602, "bad clientInfo")
				return
			}
			mu.Lock()
			initCount++
			mu.Unlock()
			fs.respond(req.ID, initResult)
		case "tools/list":
			fs.respond(req.ID, map[string]any{"tools": []any{
				map[string]any{"name": "echo", "description": "Echo text", "inputSchema": map[string]any{"type": "object"}},
			}})
		case "tools/call":
			fs.respond(req.ID, map[string]any{
				"content": []any{map[string]any{"type": "text", "text": "echoed"}},
			})
		default:
			fs.respondError(req.ID, -32601, "Method not found")
		}
	})
	ctx := testContext(t)
	defer client.Close()

	info, err := client.Initialize(ctx)
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if info.Name != "fake-mcp" || info.Version != "9.9.9" || info.ProtocolVersion != "2025-06-18" {
		t.Fatalf("unexpected info: %+v", info)
	}
	info2, err := client.Initialize(ctx)
	if err != nil || *info2 != *info {
		t.Fatalf("second Initialize: %+v %v", info2, err)
	}
	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools) != 1 || tools[0].Name != "echo" || tools[0].Description != "Echo text" {
		t.Fatalf("unexpected tools: %+v", tools)
	}
	res, err := client.CallTool(ctx, "echo", map[string]any{"text": "hi"})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError || len(res.Content) != 1 || res.Content[0].Text != "echoed" {
		t.Fatalf("unexpected result: %+v", res)
	}

	mu.Lock()
	defer mu.Unlock()
	if initCount != 1 {
		t.Fatalf("initialize sent %d times, want 1", initCount)
	}
	want := []string{"initialize", "notifications/initialized", "tools/list", "tools/call"}
	if len(methods) != len(want) {
		t.Fatalf("methods=%v want %v", methods, want)
	}
	for i := range want {
		if methods[i] != want[i] {
			t.Fatalf("methods=%v want %v", methods, want)
		}
	}
}

func TestConcurrentInitializeSendsOnce(t *testing.T) {
	var initCount atomic.Int32
	client, _ := newFakeServer(t, func(req fakeRequest, fs *fakeServer) {
		if !req.HasID {
			return
		}
		if req.Method == "initialize" {
			initCount.Add(1)
			fs.respond(req.ID, initResult)
		}
	})
	ctx := testContext(t)
	defer client.Close()

	const n = 8
	var wg sync.WaitGroup
	errs := make(chan error, n)
	results := make(chan *ServerInfo, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			info, err := client.Initialize(ctx)
			if err != nil {
				errs <- err
				return
			}
			results <- info
		}()
	}
	wg.Wait()
	close(errs)
	close(results)
	for err := range errs {
		t.Fatalf("Initialize err: %v", err)
	}
	count := 0
	for info := range results {
		count++
		if info.Name != "fake-mcp" {
			t.Fatalf("info=%+v", info)
		}
	}
	if count != n {
		t.Fatalf("results=%d", count)
	}
	if got := initCount.Load(); got != 1 {
		t.Fatalf("initCount=%d want 1", got)
	}
}

func TestListToolsLazyAutoInitialize(t *testing.T) {
	var sawInitialized atomic.Bool
	client, _ := newFakeServer(t, func(req fakeRequest, fs *fakeServer) {
		if !req.HasID {
			if req.Method == "notifications/initialized" {
				sawInitialized.Store(true)
			}
			return
		}
		switch req.Method {
		case "initialize":
			fs.respond(req.ID, initResult)
		case "tools/list":
			if !sawInitialized.Load() {
				fs.respondError(req.ID, -32000, "not initialized")
				return
			}
			fs.respond(req.ID, map[string]any{"tools": []any{}})
		}
	})
	ctx := testContext(t)
	defer client.Close()
	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools) != 0 {
		t.Fatalf("tools=%+v", tools)
	}
}

func parseParams(raw json.RawMessage) map[string]any {
	out := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func TestOutOfOrderConcurrentCallTool(t *testing.T) {
	type pendingReq struct {
		id  json.RawMessage
		n   int
		num int64
	}
	var mu sync.Mutex
	var collected []pendingReq
	var calls int
	client, _ := newFakeServer(t, func(req fakeRequest, fs *fakeServer) {
		if !req.HasID {
			return
		}
		if req.Method == "initialize" {
			fs.respond(req.ID, initResult)
			return
		}
		if req.Method == "tools/call" {
			params := parseParams(req.Params)
			args, _ := params["arguments"].(map[string]any)
			n := int(args["n"].(float64))
			var idNum int64
			_ = json.Unmarshal(req.ID, &idNum)
			mu.Lock()
			collected = append(collected, pendingReq{id: append([]byte(nil), req.ID...), n: n, num: idNum})
			calls++
			finished := calls == 8
			var batch []pendingReq
			if finished {
				batch = append([]pendingReq(nil), collected...)
			}
			mu.Unlock()
			if finished {
				// Respond in a shuffled deterministic order: reverse plus a swap.
				for i, j := 0, len(batch)-1; i < j; i, j = i+1, j-1 {
					batch[i], batch[j] = batch[j], batch[i]
				}
				if len(batch) > 2 {
					batch[0], batch[2] = batch[2], batch[0]
				}
				for _, p := range batch {
					fs.respond(p.id, map[string]any{
						"content": []any{map[string]any{"type": "text", "text": fmt.Sprintf("n=%d", p.n)}},
					})
				}
			}
		}
	})
	ctx := testContext(t)
	defer client.Close()
	if _, err := client.Initialize(ctx); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			res, err := client.CallTool(ctx, "echo", map[string]any{"n": n})
			if err != nil {
				errs <- err
				return
			}
			want := fmt.Sprintf("n=%d", n)
			if len(res.Content) != 1 || res.Content[0].Text != want {
				errs <- fmt.Errorf("call n=%d got %+v want %s", n, res.Content, want)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent call: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	seenIDs := map[int64]bool{}
	for _, p := range collected {
		if p.num == 0 || seenIDs[p.num] {
			t.Fatalf("bad or duplicate id %d", p.num)
		}
		seenIDs[p.num] = true
	}
}

func TestMalformedLinesNotificationsAndLargePayloadIgnored(t *testing.T) {
	bigDescription := strings.Repeat("x", 200*1024)
	client, _ := newFakeServer(t, func(req fakeRequest, fs *fakeServer) {
		if !req.HasID {
			return
		}
		fs.writeRaw("this is not json\n")
		fs.writeRaw("\n")
		fs.writeRaw("{\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\",\"params\":{\"progress\":1}}\n")
		fs.writeRaw("{\"jsonrpc\":\"2.0\",\"id\":999999,\"result\":{}}\n")
		fs.writeRaw("{\"jsonrpc\":\"2.0\",\"result\":{\"tools\":[]}}\n")
		fs.writeRaw("[{\"not\":\"an envelope\"}]\n")
		fs.writeRaw("{truncated json\n")
		if req.Method == "initialize" {
			fs.respond(req.ID, initResult)
		} else if req.Method == "tools/list" {
			fs.respond(req.ID, map[string]any{"tools": []any{
				map[string]any{"name": "big", "description": bigDescription},
			}})
		}
	})
	ctx := testContext(t)
	defer client.Close()
	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools) != 1 || tools[0].Description != bigDescription {
		t.Fatalf("large payload mismatch: len=%d", len(tools[0].Description))
	}
}

func TestStringifiedResponseIDMatches(t *testing.T) {
	client, _ := newFakeServer(t, func(req fakeRequest, fs *fakeServer) {
		if !req.HasID {
			return
		}
		// Return the request id as a JSON string, even though the client sent a number.
		var n json.Number
		_ = json.Unmarshal(req.ID, &n)
		stringID, _ := json.Marshal(n.String())
		if req.Method == "initialize" {
			fs.respond(json.RawMessage(stringID), initResult)
		} else if req.Method == "tools/call" {
			fs.respond(json.RawMessage(stringID), map[string]any{
				"content": []any{map[string]any{"type": "text", "text": "string-id-ok"}},
			})
		}
	})
	ctx := testContext(t)
	defer client.Close()
	res, err := client.CallTool(ctx, "anything", nil)
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if len(res.Content) != 1 || res.Content[0].Text != "string-id-ok" {
		t.Fatalf("res=%+v", res)
	}
}

func TestEOFFailsPendingCalls(t *testing.T) {
	client, _ := newFakeServer(t, func(req fakeRequest, s *fakeServer) {
		// Close the server side without responding.
		_ = s.conn.Close()
	})
	ctx := testContext(t)
	defer client.Close()
	_, err := client.Initialize(ctx)
	if err == nil {
		t.Fatal("expected error on EOF")
	}
	if !errors.Is(err, io.EOF) {
		t.Fatalf("err=%v want EOF", err)
	}
	// Subsequent calls fail fast with the transport error.
	start := time.Now()
	_, err = client.CallTool(ctx, "echo", map[string]any{})
	if err == nil {
		t.Fatal("expected error on subsequent call")
	}
	if time.Since(start) > time.Second {
		t.Fatalf("subsequent call took too long: %v", time.Since(start))
	}
	if !errors.Is(err, io.EOF) {
		t.Fatalf("subsequent err=%v want EOF", err)
	}
}

func TestCloseFailsPendingAndIsIdempotent(t *testing.T) {
	callReceived := make(chan struct{})
	client, _ := newFakeServer(t, func(req fakeRequest, fs *fakeServer) {
		if !req.HasID {
			return
		}
		if req.Method == "initialize" {
			fs.respond(req.ID, initResult)
			return
		}
		if req.Method == "tools/call" {
			close(callReceived)
			// Never respond.
		}
	})
	ctx := testContext(t)
	if _, err := client.Initialize(ctx); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := client.CallTool(ctx, "slow", map[string]any{})
		done <- err
	}()
	select {
	case <-callReceived:
	case <-time.After(time.Second):
		t.Fatal("server never received call")
	}
	if err := client.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, ErrClientClosed) {
			t.Fatalf("pending err=%v want ErrClientClosed", err)
		}
	case <-time.After(time.Second):
		t.Fatal("pending call did not fail after Close")
	}
	if err := client.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestCancellationSendsNotificationAndKeepsClientUsable(t *testing.T) {
	callReceived := make(chan json.RawMessage, 1)
	cancelled := make(chan json.RawMessage, 1)
	var client *Client
	var callCount atomic.Int32
	client, _ = newFakeServer(t, func(req fakeRequest, fs *fakeServer) {
		if !req.HasID {
			if req.Method == "notifications/cancelled" {
				params := parseParams(req.Params)
				raw, _ := json.Marshal(params["requestId"])
				select {
				case cancelled <- raw:
				default:
				}
			}
			return
		}
		switch req.Method {
		case "initialize":
			fs.respond(req.ID, initResult)
		case "tools/call":
			n := callCount.Add(1)
			if n == 1 {
				callReceived <- append([]byte(nil), req.ID...)
				// Leave the first call hanging until cancelled.
				return
			}
			fs.respond(req.ID, map[string]any{
				"content": []any{map[string]any{"type": "text", "text": "after-cancel"}},
			})
		}
	})
	defer client.Close()
	if _, err := client.Initialize(context.Background()); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := client.CallTool(ctx, "hang", map[string]any{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err=%v want deadline exceeded", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("cancellation took too long")
	}
	var sentID json.RawMessage
	select {
	case sentID = <-callReceived:
	case <-time.After(time.Second):
		t.Fatal("server did not receive hanging call")
	}
	select {
	case cancelledID := <-cancelled:
		var got, want any
		_ = json.Unmarshal(cancelledID, &got)
		_ = json.Unmarshal(sentID, &want)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("cancelled requestId=%v want %v", got, want)
		}
	case <-time.After(time.Second):
		t.Fatal("server did not receive notifications/cancelled")
	}
	// Pending map must be clean and the client must remain usable.
	client.state.mu.Lock()
	pendingLen := len(client.state.pending)
	client.state.mu.Unlock()
	if pendingLen != 0 {
		t.Fatalf("pending=%d want 0", pendingLen)
	}
	res, err := client.CallTool(context.Background(), "after", map[string]any{})
	if err != nil {
		t.Fatalf("CallTool after cancel: %v", err)
	}
	if len(res.Content) != 1 || res.Content[0].Text != "after-cancel" {
		t.Fatalf("res=%+v", res)
	}
}

func TestRPCErrorAndToolErrorPreserved(t *testing.T) {
	client, _ := newFakeServer(t, func(req fakeRequest, fs *fakeServer) {
		if !req.HasID {
			return
		}
		switch req.Method {
		case "initialize":
			fs.respond(req.ID, initResult)
		case "tools/list":
			fs.respondError(req.ID, -32601, "Method not found")
		case "tools/call":
			params := parseParams(req.Params)
			name, _ := params["name"].(string)
			if name == "bad_tool" {
				fs.respond(req.ID, map[string]any{
					"content": []any{map[string]any{"type": "text", "text": `{"error":"INVALID_ARGUMENT"}`}},
					"isError": true,
				})
				return
			}
			fs.respondError(req.ID, -32602, "Invalid params")
		}
	})
	ctx := testContext(t)
	defer client.Close()
	_, err := client.ListTools(ctx)
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != -32601 || rpcErr.Message != "Method not found" {
		t.Fatalf("ListTools err=%v", err)
	}
	res, err := client.CallTool(ctx, "bad_tool", nil)
	if err != nil {
		t.Fatalf("CallTool tool error should be in result, got %v", err)
	}
	if !res.IsError || len(res.Content) != 1 || res.Content[0].Text != `{"error":"INVALID_ARGUMENT"}` {
		t.Fatalf("res=%+v", res)
	}
	_, err = client.CallTool(ctx, "other", nil)
	if !errors.As(err, &rpcErr) || rpcErr.Code != -32602 {
		t.Fatalf("CallTool rpc err=%v", err)
	}
}

func TestContextCancelBeforeRequest(t *testing.T) {
	client, _ := newFakeServer(t, func(req fakeRequest, fs *fakeServer) {
		if req.HasID {
			fs.respond(req.ID, initResult)
		}
	})
	defer client.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Initialize(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v want context.Canceled", err)
	}
}

func TestIDKeyNormalizesNumbersAndStrings(t *testing.T) {
	if idKey(int64(7)) != "7" || idKey(float64(7)) != "7" || idKey("7") != "7" {
		t.Fatalf("numeric id keys differ")
	}
	if idKey("abc") == idKey("def") {
		t.Fatal("string ids collided")
	}
}

func TestNilTransportAndClient(t *testing.T) {
	c := NewClient(nil)
	if _, err := c.Initialize(context.Background()); err == nil {
		t.Fatal("expected nil transport error")
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close nil: %v", err)
	}
	var nilClient *Client
	if _, err := nilClient.Initialize(context.Background()); err == nil {
		t.Fatal("expected nil client error")
	}
	if err := nilClient.Close(); err != nil {
		t.Fatalf("Close nil client: %v", err)
	}
}

// echoTransport is a synchronous in-memory transport used by property tests.
type echoTransport struct {
	mu          sync.Mutex
	cond        *sync.Cond
	out         []byte
	closed      bool
	initCount   int
	initNotifs  int
	garbageLine func() []string
}

func newEchoTransport(garbage func() []string) *echoTransport {
	tr := &echoTransport{garbageLine: garbage}
	tr.cond = sync.NewCond(&tr.mu)
	return tr
}

func (tr *echoTransport) Read(p []byte) (int, error) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	for len(tr.out) == 0 && !tr.closed {
		tr.cond.Wait()
	}
	if len(tr.out) == 0 && tr.closed {
		return 0, io.EOF
	}
	n := copy(p, tr.out)
	tr.out = tr.out[n:]
	return n, nil
}

func (tr *echoTransport) Write(p []byte) (int, error) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	if tr.closed {
		return 0, io.ErrClosedPipe
	}
	line := strings.TrimSpace(string(p))
	if line == "" {
		return len(p), nil
	}
	var env map[string]json.RawMessage
	if err := json.Unmarshal([]byte(line), &env); err != nil {
		return len(p), nil
	}
	var method string
	_ = json.Unmarshal(env["method"], &method)
	var params map[string]any
	if raw, ok := env["params"]; ok {
		_ = json.Unmarshal(raw, &params)
	}
	idRaw, hasID := env["id"]
	switch method {
	case "initialize":
		tr.initCount++
		if hasID {
			tr.enqueue(map[string]any{
				"jsonrpc": "2.0", "id": json.RawMessage(append([]byte(nil), idRaw...)),
				"result": initResult,
			})
		}
	case "notifications/initialized":
		tr.initNotifs++
	case "tools/call":
		if !hasID {
			return len(p), nil
		}
		args, _ := params["arguments"].(map[string]any)
		text, _ := args["text"].(string)
		isErr, _ := args["isError"].(bool)
		result := map[string]any{
			"content": []any{map[string]any{"type": "text", "text": text}},
		}
		if isErr {
			result["isError"] = true
		}
		msg := map[string]any{
			"jsonrpc": "2.0",
			"id":      json.RawMessage(append([]byte(nil), idRaw...)),
			"result":  result,
		}
		payload, _ := json.Marshal(msg)
		payload = append(payload, '\n')
		if tr.garbageLine != nil {
			for _, g := range tr.garbageLine() {
				tr.out = append(tr.out, []byte(g+"\n")...)
			}
		}
		tr.out = append(tr.out, payload...)
		tr.cond.Broadcast()
	}
	return len(p), nil
}

func (tr *echoTransport) enqueue(message any) {
	payload, _ := json.Marshal(message)
	payload = append(payload, '\n')
	tr.out = append(tr.out, payload...)
	tr.cond.Broadcast()
}

func (tr *echoTransport) Close() error {
	tr.mu.Lock()
	tr.closed = true
	tr.cond.Broadcast()
	tr.mu.Unlock()
	return nil
}

func TestRapidFramingRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		text := rapid.String().Draw(t, "text")
		isErr := rapid.Bool().Draw(t, "isError")
		tr := newEchoTransport(nil)
		client := NewClient(tr)
		defer client.Close()
		res, err := client.CallTool(context.Background(), "echo", map[string]any{"text": text, "isError": isErr})
		if err != nil {
			t.Fatalf("CallTool: %v", err)
		}
		if len(res.Content) != 1 || res.Content[0].Type != "text" || res.Content[0].Text != text {
			t.Fatalf("content mismatch: got %+v want %q", res.Content, text)
		}
		if res.IsError != isErr {
			t.Fatalf("isError=%v want %v", res.IsError, isErr)
		}
		if tr.initCount != 1 || tr.initNotifs != 1 {
			t.Fatalf("initCount=%d initNotifs=%d", tr.initCount, tr.initNotifs)
		}
	})
}

func TestRapidMalformedLinesIgnored(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		text := rapid.StringMatching(`[A-Za-z0-9 _.-]{0,40}`).Draw(t, "text")
		junk := rapid.StringMatching(`[A-Za-z0-9{}\[\]:, ]{0,30}`).Draw(t, "junk")
		tr := newEchoTransport(func() []string {
			return []string{"LOG " + junk, "LOG " + junk, "LOG " + junk}
		})
		client := NewClient(tr)
		defer client.Close()
		res, err := client.CallTool(context.Background(), "echo", map[string]any{"text": text})
		if err != nil {
			t.Fatalf("CallTool: %v", err)
		}
		if len(res.Content) != 1 || res.Content[0].Text != text {
			t.Fatalf("content=%+v want %q", res.Content, text)
		}
	})
}

func TestRapidIDKeyStable(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.Int64().Draw(t, "n")
		if idKey(n) != idKey(float64(n)) && n <= 1<<53 && n >= -(1<<53) {
			t.Fatalf("int64/float64 id keys differ for %d", n)
		}
		if idKey(n) != idKey(fmt.Sprintf("%d", n)) {
			t.Fatalf("number/string id keys differ for %d", n)
		}
	})
}
