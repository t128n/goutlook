package analyze

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"goutlook/internal/mcp"
	"goutlook/internal/mockmcp"
)

func (r *runner) protocolChecks() {
	const section = "protocol.mcp"

	r.check(section, "initialize", func(ctx context.Context) (string, error) {
		srv := mockmcp.NewServer(mockmcp.Options{Now: func() time.Time { return r.now }, Seed: r.seed})
		client := mcp.NewClient(srv.NewClientTransport())
		defer client.Close()
		info, err := client.Initialize(ctx)
		if err != nil {
			return "", fmt.Errorf("initialize: %w", err)
		}
		if info == nil {
			return "", fmt.Errorf("initialize returned nil server info")
		}
		if info.Name != "msoutlook-mcp" {
			return "", fmt.Errorf("server name = %q, want msoutlook-mcp", info.Name)
		}
		if info.ProtocolVersion != mcp.ProtocolVersionLatest {
			return "", fmt.Errorf("protocolVersion = %q, want %q", info.ProtocolVersion, mcp.ProtocolVersionLatest)
		}
		if info.Version == "" {
			return "", fmt.Errorf("server version is empty")
		}
		// A second initialize must be idempotent.
		info2, err := client.Initialize(ctx)
		if err != nil {
			return "", fmt.Errorf("second initialize: %w", err)
		}
		if info2 == nil || *info2 != *info {
			return "", fmt.Errorf("second initialize returned %+v, want %+v", info2, info)
		}
		return fmt.Sprintf("server=%s version=%s protocol=%s", info.Name, info.Version, info.ProtocolVersion), nil
	})

	r.check(section, "tools/list returns 29 expected tools", func(ctx context.Context) (string, error) {
		srv := mockmcp.NewServer(mockmcp.Options{Now: func() time.Time { return r.now }, Seed: r.seed})
		client := mcp.NewClient(srv.NewClientTransport())
		defer client.Close()
		if _, err := client.Initialize(ctx); err != nil {
			return "", fmt.Errorf("initialize: %w", err)
		}
		tools, err := client.ListTools(ctx)
		if err != nil {
			return "", fmt.Errorf("tools/list: %w", err)
		}
		names := make([]string, 0, len(tools))
		for _, t := range tools {
			names = append(names, t.Name)
			if strings.TrimSpace(t.Description) == "" {
				return "", fmt.Errorf("tool %s has empty description", t.Name)
			}
			if t.InputSchema == nil {
				return "", fmt.Errorf("tool %s has nil inputSchema", t.Name)
			}
		}
		if err := compareToolCatalog(names); err != nil {
			return "", err
		}
		return "29 tools with descriptions and input schemas", nil
	})

	r.check(section, "unknown tool returns INVALID_ARGUMENT error result", func(ctx context.Context) (string, error) {
		srv := mockmcp.NewServer(mockmcp.Options{Now: func() time.Time { return r.now }, Seed: r.seed})
		client := mcp.NewClient(srv.NewClientTransport())
		defer client.Close()
		res, err := client.CallTool(ctx, "definitely_not_a_tool", map[string]any{})
		if err != nil {
			return "", fmt.Errorf("call unknown tool: %w", err)
		}
		if !res.IsError {
			return "", fmt.Errorf("unknown tool returned success: %+v", res)
		}
		text := ""
		if len(res.Content) > 0 {
			text = res.Content[0].Text
		}
		var payload struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal([]byte(text), &payload); err != nil {
			return "", fmt.Errorf("error payload is not JSON: %v (text %q)", err, text)
		}
		if payload.Error != "INVALID_ARGUMENT" {
			return "", fmt.Errorf("error code = %q, want INVALID_ARGUMENT", payload.Error)
		}
		if payload.Message == "" {
			return "", fmt.Errorf("error message is empty")
		}
		return "isError=true code=INVALID_ARGUMENT", nil
	})

	r.check(section, "whoami tool decodes over raw client", func(ctx context.Context) (string, error) {
		srv := mockmcp.NewServer(mockmcp.Options{Now: func() time.Time { return r.now }, Seed: r.seed})
		client := mcp.NewClient(srv.NewClientTransport())
		defer client.Close()
		res, err := client.CallTool(ctx, "whoami", nil)
		if err != nil {
			return "", fmt.Errorf("whoami: %w", err)
		}
		if res.IsError {
			return "", fmt.Errorf("whoami returned tool error: %+v", res.Content)
		}
		if len(res.Content) == 0 {
			return "", fmt.Errorf("whoami returned no content")
		}
		var profile struct {
			DisplayName string `json:"display_name"`
			Email       string `json:"email"`
			InboxUnread int    `json:"inbox_unread"`
			InboxTotal  int    `json:"inbox_total"`
		}
		if err := json.Unmarshal([]byte(res.Content[0].Text), &profile); err != nil {
			return "", fmt.Errorf("decode whoami: %w", err)
		}
		if profile.DisplayName == "" || profile.Email == "" {
			return "", fmt.Errorf("whoami profile missing name/email: %+v", profile)
		}
		if profile.InboxTotal <= 0 || profile.InboxUnread < 0 {
			return "", fmt.Errorf("whoami inbox counts invalid: %+v", profile)
		}
		return fmt.Sprintf("%s <%s> inbox=%d unread=%d", profile.DisplayName, profile.Email, profile.InboxTotal, profile.InboxUnread), nil
	})
}

func (r *runner) realProtocolChecks() {
	const section = "protocol.real"
	cmd := strings.TrimSpace(r.opts.RealCommand)

	r.check(section, "real server initialize + tools/list", func(ctx context.Context) (string, error) {
		tr, err := mcp.NewExecTransport(cmd)
		if err != nil {
			return "", fmt.Errorf("cannot start %q: %w (build/install msoutlook-mcp or pass --mcp-cmd <path>)", cmd, err)
		}
		client := mcp.NewClient(tr)
		defer client.Close()
		info, err := client.Initialize(ctx)
		if err != nil {
			return "", fmt.Errorf("initialize %q: %w", cmd, err)
		}
		if info == nil || info.Name == "" {
			return "", fmt.Errorf("real server returned incomplete initialize info: %+v", info)
		}
		tools, err := client.ListTools(ctx)
		if err != nil {
			return "", fmt.Errorf("tools/list %q: %w", cmd, err)
		}
		names := make([]string, 0, len(tools))
		for _, t := range tools {
			names = append(names, t.Name)
		}
		if err := compareToolCatalog(names); err != nil {
			return "", fmt.Errorf("real server catalog: %w", err)
		}
		return fmt.Sprintf("server=%s version=%s protocol=%s tools=%d (initialize + tools/list only)", info.Name, info.Version, info.ProtocolVersion, len(tools)), nil
	})
}
