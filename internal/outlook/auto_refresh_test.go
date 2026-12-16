package outlook

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	"goutlook/internal/mcp"
)

func jsonToolResult(v any) mcp.ToolResult {
	b, _ := json.Marshal(v)
	return mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: string(b)}}}
}

func TestAutoRefreshOnAuthFailure(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		text string
	}{
		{"AUTH_EXPIRED", `{"error":"AUTH_EXPIRED","message":"token expired","retryable":true}`},
		{"AUTH_REQUIRED", `{"error":"AUTH_REQUIRED","message":"sign in"}`},
		{"SPA sign in message", `{"error":"UNKNOWN","message":"HTTP refresh failed, and a new sign in request must be sent by the SPA sign in page."}`},
		{"token refresh failed", `{"error":"INTERNAL_ERROR","message":"Token refresh failed: invalid_grant"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var calls []string
			var loginArgs map[string]any
			whoamiCalls := 0
			fake := &funcCaller{fn: func(ctx context.Context, name string, args map[string]any) (mcp.ToolResult, error) {
				mu.Lock()
				defer mu.Unlock()
				calls = append(calls, name)
				switch name {
				case "whoami":
					whoamiCalls++
					if whoamiCalls == 1 {
						return errorToolResult(tc.text), nil
					}
					return okResult(t, map[string]any{
						"display_name": "Ada Lovelace",
						"email":        "ada@example.com",
						"inbox_unread": 2,
						"inbox_total":  10,
					}), nil
				case "outlook_login":
					loginArgs = args
					return okResult(t, map[string]any{
						"status":  "ALREADY_AUTHENTICATED",
						"message": "Existing session refreshed successfully.",
					}), nil
				default:
					return mcp.ToolResult{IsError: true, Content: []mcp.Content{{Type: "text", Text: `{"error":"UNEXPECTED_TOOL","message":"` + name + `"}`}}}, nil
				}
			}}
			profile, err := NewMCPService(fake).WhoAmI(ctx)
			if err != nil {
				t.Fatalf("WhoAmI: %v", err)
			}
			if profile.DisplayName != "Ada Lovelace" || profile.Email != "ada@example.com" || profile.InboxUnread != 2 || profile.InboxTotal != 10 {
				t.Fatalf("profile = %+v", profile)
			}
			if strings.Join(calls, ",") != "whoami,outlook_login,whoami" {
				t.Fatalf("calls = %v, want whoami,outlook_login,whoami", calls)
			}
			if loginArgs["force"] != false {
				t.Fatalf("outlook_login args = %#v, want force=false", loginArgs)
			}
		})
	}
}

func TestAutoRefreshRetriesOnceAndReturnsOriginalError(t *testing.T) {
	ctx := context.Background()

	t.Run("refresh fails", func(t *testing.T) {
		var names []string
		fake := &funcCaller{fn: func(ctx context.Context, name string, args map[string]any) (mcp.ToolResult, error) {
			names = append(names, name)
			switch name {
			case "whoami":
				return errorToolResult(`{"error":"AUTH_EXPIRED","message":"http refresh failed"}`), nil
			case "outlook_login":
				return errorToolResult(`{"error":"LOGIN_FAILED","message":"browser failed"}`), nil
			}
			return mcp.ToolResult{}, nil
		}}
		_, err := NewMCPService(fake).WhoAmI(ctx)
		if !IsCode(err, CodeAuthExpired) {
			t.Fatalf("err = %#v, want AUTH_EXPIRED", err)
		}
		if strings.Join(names, ",") != "whoami,outlook_login" {
			t.Fatalf("calls = %v", names)
		}
	})

	t.Run("retry still auth failure", func(t *testing.T) {
		var whoami, login int
		fake := &funcCaller{fn: func(ctx context.Context, name string, args map[string]any) (mcp.ToolResult, error) {
			switch name {
			case "whoami":
				whoami++
				return errorToolResult(`{"error":"AUTH_EXPIRED","message":"token expired"}`), nil
			case "outlook_login":
				login++
				return okResult(t, map[string]any{"status": "SUCCESS", "message": "signed in"}), nil
			}
			return mcp.ToolResult{}, nil
		}}
		_, err := NewMCPService(fake).WhoAmI(ctx)
		if !IsCode(err, CodeAuthExpired) {
			t.Fatalf("err = %#v, want AUTH_EXPIRED", err)
		}
		if whoami != 2 || login != 1 {
			t.Fatalf("whoami=%d login=%d, want 2 and 1", whoami, login)
		}
	})

	t.Run("login tool is never auto-refreshed", func(t *testing.T) {
		var names []string
		fake := &funcCaller{fn: func(ctx context.Context, name string, args map[string]any) (mcp.ToolResult, error) {
			names = append(names, name)
			return errorToolResult(`{"error":"AUTH_EXPIRED","message":"http refresh failed"}`), nil
		}}
		_, err := NewMCPService(fake).Login(ctx, false)
		if !IsCode(err, CodeAuthExpired) {
			t.Fatalf("err = %#v", err)
		}
		if strings.Join(names, ",") != "outlook_login" {
			t.Fatalf("calls = %v", names)
		}
	})

	t.Run("non-auth error does not refresh", func(t *testing.T) {
		var names []string
		fake := &funcCaller{fn: func(ctx context.Context, name string, args map[string]any) (mcp.ToolResult, error) {
			names = append(names, name)
			return errorToolResult(`{"error":"NOT_FOUND","message":"message m-999 was not found"}`), nil
		}}
		_, err := NewMCPService(fake).ReadMail(ctx, ReadMailOptions{EntryID: "m-999"})
		if !IsCode(err, CodeNotFound) {
			t.Fatalf("err = %#v", err)
		}
		if strings.Join(names, ",") != "read_mail" {
			t.Fatalf("calls = %v", names)
		}
	})

	t.Run("invalid JSON does not refresh", func(t *testing.T) {
		var names []string
		fake := &funcCaller{fn: func(ctx context.Context, name string, args map[string]any) (mcp.ToolResult, error) {
			names = append(names, name)
			return mcp.ToolResult{Content: []mcp.Content{{Type: "text", Text: "not-json"}}}, nil
		}}
		_, err := NewMCPService(fake).ListFolders(ctx, 1)
		if !IsCode(err, CodeInternal) {
			t.Fatalf("err = %#v", err)
		}
		if strings.Join(names, ",") != "list_folders" {
			t.Fatalf("calls = %v", names)
		}
	})
}

type funcCaller struct {
	fn func(ctx context.Context, name string, args map[string]any) (mcp.ToolResult, error)
}

func (f *funcCaller) CallTool(ctx context.Context, name string, args map[string]any) (mcp.ToolResult, error) {
	return f.fn(ctx, name, args)
}

func TestAutoRefreshSingleFlightConcurrent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var loginCalls atomic.Int32
	var whoamiCalls atomic.Int32
	loginStarted := make(chan struct{})
	releaseLogin := make(chan struct{})
	var once sync.Once

	caller := &funcCaller{fn: func(ctx context.Context, name string, args map[string]any) (mcp.ToolResult, error) {
		switch name {
		case "whoami":
			whoamiCalls.Add(1)
			if loginCalls.Load() == 0 {
				return errorToolResult(`{"error":"AUTH_EXPIRED","message":"http refresh failed"}`), nil
			}
			return okResult(t, map[string]any{"display_name": "Ada", "email": "ada@example.com", "inbox_unread": 1, "inbox_total": 2}), nil
		case "outlook_login":
			loginCalls.Add(1)
			once.Do(func() { close(loginStarted) })
			<-releaseLogin
			return okResult(t, map[string]any{"status": "ALREADY_AUTHENTICATED", "message": "refreshed"}), nil
		}
		return mcp.ToolResult{}, nil
	}}
	svc := NewMCPService(caller)

	type result struct {
		p   Profile
		err error
	}
	ch := make(chan result, 2)
	start := func() {
		go func() {
			p, err := svc.WhoAmI(ctx)
			ch <- result{p, err}
		}()
	}
	start()
	select {
	case <-loginStarted:
	case <-ctx.Done():
		t.Fatal("outlook_login was not called")
	}
	start()
	// Let the second call hit its auth error and wait on the same refresh.
	deadline := time.After(2 * time.Second)
	for whoamiCalls.Load() < 2 {
		select {
		case <-deadline:
			t.Fatalf("second caller did not reach whoami; calls=%d", whoamiCalls.Load())
		case <-time.After(time.Millisecond):
		}
	}
	close(releaseLogin)
	for i := 0; i < 2; i++ {
		select {
		case r := <-ch:
			if r.err != nil {
				t.Fatalf("WhoAmI: %v", r.err)
			}
			if r.p.Email != "ada@example.com" {
				t.Fatalf("profile = %+v", r.p)
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for WhoAmI results")
		}
	}
	if got := loginCalls.Load(); got != 1 {
		t.Fatalf("outlook_login calls = %d, want 1", got)
	}
	if got := whoamiCalls.Load(); got != 3 {
		// One initial failure, one retry, and one success for the second caller.
		t.Fatalf("whoami calls = %d, want 3", got)
	}
}

func TestNeedsAutoRefreshProperty(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		tool := rapid.SampledFrom([]string{"whoami", "list_mail", "outlook_login", "read_mail"}).Draw(t, "tool")
		code := rapid.SampledFrom([]string{CodeAuthRequired, CodeAuthExpired, CodeNotFound, CodeInternal, CodeAllowSendOff, "BROWSER_ERROR"}).Draw(t, "code")
		msg := rapid.StringMatching(`[a-z0-9 .,!?]{0,80}`).Draw(t, "msg")
		suggestion := rapid.StringMatching(`[a-z0-9 .,!?]{0,40}`).Draw(t, "suggestion")
		err := &Error{Code: code, Message: msg, Hint: "", Suggestions: []string{suggestion}}
		got := needsAutoRefresh(tool, err)
		if tool == "outlook_login" {
			if got {
				t.Fatalf("outlook_login must never auto-refresh itself: %+v", err)
			}
			return
		}
		isAuth := code == CodeAuthRequired || code == CodeAuthExpired
		if isAuth && !got {
			t.Fatalf("auth code %q must auto-refresh: %+v", code, err)
		}
		if needsAutoRefresh("whoami", nil) {
			t.Fatal("nil error must not auto-refresh")
		}
		// Adding the reported SPA refresh failure text always triggers auto-refresh.
		withMessage := &Error{Code: code, Message: "HTTP refresh failed, and a new sign in request must be sent by the SPA sign in page."}
		if !needsAutoRefresh(tool, withMessage) {
			t.Fatalf("refresh failure message must auto-refresh: %+v", withMessage)
		}
		// A non-auth code with an unrelated safe message must not trigger.
		safe := &Error{Code: CodeNotFound, Message: "item was not found"}
		if needsAutoRefresh("whoami", safe) {
			t.Fatal("NOT_FOUND with unrelated message must not auto-refresh")
		}
		_ = got
	})
}
