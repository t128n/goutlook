package inprocess

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"goutlook/internal/outlook"
)

// expectedTools mirrors the 29-tool msoutlook-mcp catalog.
var expectedTools = []string{
	"outlook_login", "outlook_status",
	"list_folders", "list_mail", "read_mail", "search_mail", "download_attachment",
	"create_draft", "send_draft", "reply_mail", "move_mail", "mark_read", "flag_mail",
	"health_check", "guardrails_status", "whoami",
	"list_events", "read_event", "find_freeslots", "find_freeslots_multi",
	"create_event_draft", "send_event_invites", "respond_meeting",
	"list_rules", "create_rule", "toggle_rule", "delete_rule",
	"search_contacts", "get_contact_details",
}

func setupHome(t *testing.T, configJSON string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("MSOUTLOOK_MCP_HOME", home)
	if configJSON != "" {
		// configDir == home when MSOUTLOOK_MCP_HOME is set on Unix.
		if err := os.WriteFile(filepath.Join(home, "config.json"), []byte(configJSON), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func newService(t *testing.T) (*outlook.MCPService, func()) {
	t.Helper()
	client := NewClient()
	return outlook.NewMCPService(client), func() {
		if err := client.Close(); err != nil {
			t.Errorf("close client: %v", err)
		}
	}
}

func TestInProcessProtocolCatalog(t *testing.T) {
	setupHome(t, "")
	client := NewClient()
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	info, err := client.Initialize(ctx)
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if info.Name != "msoutlook-mcp" || info.Version == "" {
		t.Fatalf("serverInfo = %+v", info)
	}
	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools) != len(expectedTools) {
		t.Fatalf("got %d tools, want %d", len(tools), len(expectedTools))
	}
	got := make(map[string]bool, len(tools))
	for _, tool := range tools {
		got[tool.Name] = true
		if strings.TrimSpace(tool.Description) == "" || tool.InputSchema == nil {
			t.Fatalf("tool %q missing description/schema", tool.Name)
		}
	}
	for _, name := range expectedTools {
		if !got[name] {
			t.Errorf("missing tool %q", name)
		}
	}
}

func TestInProcessServiceSuccess(t *testing.T) {
	setupHome(t, "")
	svc, cleanup := newService(t)
	defer cleanup()
	ctx := context.Background()

	guardrails, err := svc.Guardrails(ctx)
	if err != nil {
		t.Fatalf("Guardrails: %v", err)
	}
	if guardrails.AllowSendDirect {
		t.Fatalf("allow_send_direct = true by default: %+v", guardrails)
	}
	if guardrails.Policy == "" {
		t.Fatalf("empty guardrails policy: %+v", guardrails)
	}

	status, err := svc.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.Status != "NOT_AUTHENTICATED" || status.HasSession {
		t.Fatalf("status = %+v", status)
	}

	health, err := svc.Health(ctx)
	if err != nil {
		t.Fatalf("Health: %v", err)
	}
	if health.Version == "" || health.Platform == "" || health.Status != "AUTH_REQUIRED" {
		t.Fatalf("health = %+v", health)
	}
}

func TestInProcessGuardrailsAllowSendConfig(t *testing.T) {
	setupHome(t, `{"version":1,"allow_send":true}`)
	svc, cleanup := newService(t)
	defer cleanup()

	guardrails, err := svc.Guardrails(context.Background())
	if err != nil {
		t.Fatalf("Guardrails: %v", err)
	}
	if !guardrails.AllowSendDirect {
		t.Fatalf("allow_send_direct = false, want true: %+v", guardrails)
	}
}

func TestInProcessServiceToolErrorMessage(t *testing.T) {
	setupHome(t, "")
	svc, cleanup := newService(t)
	defer cleanup()
	ctx := context.Background()

	// move_mail requires confirm=true; confirm=false is rejected by the
	// vendored tool layer before any Outlook API call.
	err := svc.MoveMail(ctx, "entry-1", "Archive", false)
	if !outlook.IsCode(err, "CONFIRM_REQUIRED") {
		t.Fatalf("MoveMail err = %v (code %q), want CONFIRM_REQUIRED", err, outlook.ErrorCode(err))
	}

	// Malformed arguments are mapped to INVALID_ARGUMENT tool errors.
	err = svc.MoveMail(ctx, "entry-1", "", true)
	if !outlook.IsCode(err, "INVALID_ARGUMENT") {
		t.Fatalf("MoveMail empty folder err = %v, want INVALID_ARGUMENT", err)
	}
}

func TestInProcessServiceGuardrailError(t *testing.T) {
	setupHome(t, "")
	svc, cleanup := newService(t)
	defer cleanup()
	ctx := context.Background()

	// confirm=true passes the confirmation gate, then allow_send=false blocks
	// sending before any network call.
	err := svc.SendDraft(ctx, "draft-1", true)
	if !outlook.IsCode(err, "ALLOW_SEND_DISABLED") {
		t.Fatalf("SendDraft err = %v (code %q), want ALLOW_SEND_DISABLED", err, outlook.ErrorCode(err))
	}
}

func TestInProcessRawToolErrorEnvelope(t *testing.T) {
	setupHome(t, "")
	client := NewClient()
	defer client.Close()
	ctx := context.Background()

	res, err := client.CallTool(ctx, "not_a_real_tool", map[string]any{})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !res.IsError || len(res.Content) == 0 || !strings.Contains(res.Content[0].Text, "INVALID_ARGUMENT") {
		t.Fatalf("unexpected error result: %+v", res)
	}
}

func TestInProcessConcurrentCallsAndClose(t *testing.T) {
	setupHome(t, `{"version":1,"allow_send":false}`)
	client := NewClient()
	ctx := context.Background()
	errCh := make(chan error, 4)
	for i := 0; i < 4; i++ {
		go func() {
			res, err := client.CallTool(ctx, "guardrails_status", map[string]any{})
			if err == nil && res.IsError {
				err = context.Canceled
			}
			errCh <- err
		}()
	}
	for i := 0; i < 4; i++ {
		if err := <-errCh; err != nil {
			t.Fatalf("concurrent CallTool: %v", err)
		}
	}
	if err := client.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}
