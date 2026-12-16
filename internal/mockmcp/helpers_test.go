package mockmcp

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"goutlook/internal/mcp"
)

var fixedNow = time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

type fataler interface {
	Fatalf(format string, args ...any)
}

func newFixedServer(opts Options) *Server {
	if opts.Now == nil {
		opts.Now = func() time.Time { return fixedNow }
	}
	return NewServer(opts)
}

func newTestClient(t *testing.T, s *Server) *mcp.Client {
	t.Helper()
	c := mcp.NewClient(s.NewClientTransport())
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func resultText(res mcp.ToolResult) string {
	if len(res.Content) == 0 {
		return ""
	}
	return res.Content[0].Text
}

func clientCall(t fataler, c *mcp.Client, name string, args map[string]any) mcp.ToolResult {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := c.CallTool(ctx, name, args)
	if err != nil {
		t.Fatalf("CallTool %s transport error: %v", name, err)
		return mcp.ToolResult{}
	}
	return res
}

func parseResult(t fataler, res mcp.ToolResult) any {
	if res.IsError {
		t.Fatalf("tool returned unexpected error: %s", resultText(res))
		return nil
	}
	if len(res.Content) == 0 {
		t.Fatalf("tool result has no content")
		return nil
	}
	var out any
	if err := json.Unmarshal([]byte(res.Content[0].Text), &out); err != nil {
		t.Fatalf("decode tool result %q: %v", res.Content[0].Text, err)
		return nil
	}
	return out
}

func callAny(t fataler, c *mcp.Client, name string, args map[string]any) any {
	return parseResult(t, clientCall(t, c, name, args))
}

func callMap(t fataler, c *mcp.Client, name string, args map[string]any) map[string]any {
	v := callAny(t, c, name, args)
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("expected object from %s, got %T (%v)", name, v, v)
		return nil
	}
	return m
}

func callArr(t fataler, c *mcp.Client, name string, args map[string]any) []any {
	v := callAny(t, c, name, args)
	a, ok := v.([]any)
	if !ok {
		t.Fatalf("expected array from %s, got %T (%v)", name, v, v)
		return nil
	}
	return a
}

func callErr(t fataler, c *mcp.Client, name string, args map[string]any) map[string]any {
	res := clientCall(t, c, name, args)
	if !res.IsError {
		t.Fatalf("expected tool error from %s, got %s", name, resultText(res))
		return nil
	}
	if len(res.Content) == 0 || res.Content[0].Type != "text" {
		t.Fatalf("error result content unexpected: %+v", res.Content)
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(res.Content[0].Text), &out); err != nil {
		t.Fatalf("decode error %q: %v", res.Content[0].Text, err)
		return nil
	}
	return out
}

func expectErrCode(t fataler, c *mcp.Client, name string, args map[string]any, want string) map[string]any {
	errObj := callErr(t, c, name, args)
	code, _ := errObj["error"].(string)
	if code != want {
		t.Fatalf("%s error code=%q want %q (error=%v)", name, code, want, errObj)
	}
	if msg, _ := errObj["message"].(string); msg == "" {
		t.Fatalf("%s error missing message: %v", name, errObj)
	}
	return errObj
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asMaps(v any) []map[string]any {
	arr, _ := v.([]any)
	out := make([]map[string]any, 0, len(arr))
	for _, item := range arr {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func asStrings(v any) []string {
	arr, _ := v.([]any)
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func num(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case int64:
		return int(x)
	default:
		return 0
	}
}

func boolVal(v any) bool {
	b, _ := v.(bool)
	return b
}

func folderCounts(t fataler, c *mcp.Client) map[string]map[string]int {
	folders := callArr(t, c, "list_folders", map[string]any{"max_depth": 6})
	out := make(map[string]map[string]int, len(folders))
	for _, raw := range folders {
		f := asMap(raw)
		name, _ := f["name"].(string)
		out[name] = map[string]int{
			"total":  num(f["total_count"]),
			"unread": num(f["unread_count"]),
		}
	}
	return out
}

func stateFingerprint(s *Server) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	type snap struct {
		Folders  []*folder
		Mails    map[string]*mail
		Events   map[string]*calendarEvent
		Contacts []*contact
		Rules    []*rule
		DraftSeq int
		ReplySeq int
		EventSeq int
		RuleSeq  int
	}
	b, err := json.Marshal(snap{
		Folders:  s.folders,
		Mails:    s.mails,
		Events:   s.events,
		Contacts: s.contacts,
		Rules:    s.rules,
		DraftSeq: s.draftSeq,
		ReplySeq: s.replySeq,
		EventSeq: s.eventSeq,
		RuleSeq:  s.ruleSeq,
	})
	if err != nil {
		panic(err)
	}
	return string(b)
}
