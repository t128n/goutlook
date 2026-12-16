package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// TestHelperProcess is re-executed as a tiny stdio MCP server by the exec
// transport tests. It only runs when GO_WANT_MCP_HELPER=1 is set.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_MCP_HELPER") != "1" {
		return
	}
	mode := os.Getenv("GO_WANT_MCP_HELPER_MODE")
	if mode == "stuck" {
		// Intentionally ignore stdin and outlive Close's grace period.
		time.Sleep(10 * time.Minute)
		os.Exit(0)
	}
	fmt.Fprintln(os.Stderr, "helper: fake msoutlook-mcp log line on stderr")
	reader := bufio.NewReader(os.Stdin)
	writer := bufio.NewWriter(os.Stdout)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			var env map[string]json.RawMessage
			if json.Unmarshal(line, &env) == nil {
				methodRaw, hasMethod := env["method"]
				idRaw, hasID := env["id"]
				if hasMethod && hasID {
					var method string
					_ = json.Unmarshal(methodRaw, &method)
					var result any
					switch method {
					case "initialize":
						result = map[string]any{
							"protocolVersion": "2025-06-18",
							"capabilities":    map[string]any{"tools": map[string]any{}},
							"serverInfo":      map[string]any{"name": "helper-mcp", "version": "1.0.0"},
						}
					case "tools/list":
						result = map[string]any{"tools": []any{}}
					case "tools/call":
						result = map[string]any{
							"content": []any{map[string]any{"type": "text", "text": "helper-ok"}},
						}
					default:
						result = map[string]any{}
					}
					resp, _ := json.Marshal(map[string]any{
						"jsonrpc": "2.0",
						"id":      json.RawMessage(append([]byte(nil), idRaw...)),
						"result":  result,
					})
					_, _ = writer.Write(resp)
					_ = writer.WriteByte('\n')
					_ = writer.Flush()
				}
			}
		}
		if err != nil {
			os.Exit(0)
		}
	}
}

func TestExecTransportRoundTrip(t *testing.T) {
	t.Setenv("GO_WANT_MCP_HELPER", "1")
	t.Setenv("GO_WANT_MCP_HELPER_MODE", "echo")
	tr, err := NewExecTransport(os.Args[0], "-test.run=TestHelperProcess")
	if err != nil {
		t.Fatalf("NewExecTransport: %v", err)
	}
	client := NewClient(tr)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	info, err := client.Initialize(ctx)
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if info.Name != "helper-mcp" || info.Version != "1.0.0" {
		t.Fatalf("info=%+v", info)
	}
	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools) != 0 {
		t.Fatalf("tools=%+v", tools)
	}
	res, err := client.CallTool(ctx, "anything", map[string]any{})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if len(res.Content) != 1 || res.Content[0].Text != "helper-ok" {
		t.Fatalf("res=%+v", res)
	}
	if err := client.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := client.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestExecTransportMissingBinaryError(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	tr, err := NewExecTransport("")
	if err == nil {
		t.Fatalf("expected error, got transport %T", tr)
	}
	msg := err.Error()
	if !strings.Contains(msg, "msoutlook-mcp") || !strings.Contains(msg, "installed") || !strings.Contains(msg, "PATH") {
		t.Fatalf("unhelpful default-command error: %v", err)
	}
	tr, err = NewExecTransport("definitely-not-a-real-msoutlook-binary")
	if err == nil {
		t.Fatalf("expected error, got transport %T", tr)
	}
	if !strings.Contains(err.Error(), "definitely-not-a-real-msoutlook-binary") {
		t.Fatalf("error missing command name: %v", err)
	}
}

func TestExecTransportCloseKillsStuckProcess(t *testing.T) {
	oldGrace := execGracePeriod
	execGracePeriod = 50 * time.Millisecond
	defer func() { execGracePeriod = oldGrace }()

	t.Setenv("GO_WANT_MCP_HELPER", "1")
	t.Setenv("GO_WANT_MCP_HELPER_MODE", "stuck")
	tr, err := NewExecTransport(os.Args[0], "-test.run=TestHelperProcess")
	if err != nil {
		t.Fatalf("NewExecTransport: %v", err)
	}
	client := NewClient(tr)
	done := make(chan error, 1)
	go func() {
		_, err := client.Initialize(context.Background())
		done <- err
	}()

	// Wait until the request is registered as pending.
	deadline := time.Now().Add(time.Second)
	for {
		client.state.mu.Lock()
		pending := len(client.state.pending)
		client.state.mu.Unlock()
		if pending > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("request was never registered as pending")
		}
		time.Sleep(time.Millisecond)
	}

	start := time.Now()
	if err := client.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("Close took too long: %v", elapsed)
	}
	select {
	case err := <-done:
		if !errors.Is(err, ErrClientClosed) {
			t.Fatalf("pending err=%v want ErrClientClosed", err)
		}
	case <-time.After(time.Second):
		t.Fatal("pending call did not fail on Close")
	}
}
