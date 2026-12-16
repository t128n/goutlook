package tools

import (
	"testing"
	"time"

	"goutlook/internal/msoutlook/config"
)

func newTestRegistry(guardrails *config.Guardrails) *ToolRegistry {
	return CreateTools(ToolContext{
		Guardrails: guardrails,
		Paths:      config.DefaultPaths(),
		Version:    "0.3.1",
		Now:        time.Now,
	})
}

func TestRegistersAll29Tools(t *testing.T) {
	registry := newTestRegistry(config.NewGuardrails(config.Config{Version: 1, AllowSend: false}))
	names := map[string]bool{}
	for _, entry := range registry.List() {
		names[entry.Name] = true
	}
	expected := []string{
		"outlook_login", "outlook_status",
		"whoami", "list_folders", "list_mail", "read_mail", "search_mail", "download_attachment",
		"create_draft", "send_draft", "reply_mail", "move_mail", "mark_read", "flag_mail",
		"health_check", "guardrails_status",
		"list_events", "read_event", "find_freeslots", "find_freeslots_multi",
		"create_event_draft", "send_event_invites", "respond_meeting",
		"list_rules", "create_rule", "toggle_rule", "delete_rule",
		"search_contacts", "get_contact_details",
	}
	for _, name := range expected {
		if !names[name] {
			t.Fatalf("missing tool %s", name)
		}
	}
	if len(registry.List()) != 29 {
		t.Fatalf("tools=%d", len(registry.List()))
	}
}

func TestGuardrailsStatusSimplified(t *testing.T) {
	registry := newTestRegistry(config.NewGuardrails(config.Config{Version: 1, AllowSend: false}))
	res := registry.Call("guardrails_status", map[string]any{})
	if res.IsError {
		t.Fatalf("res=%+v", res)
	}
	data := res.Data.(map[string]any)
	if data["allow_send_direct"] != false {
		t.Fatalf("data=%+v", data)
	}
	if _, ok := data["allowed_recipients"]; ok {
		t.Fatal("allowed_recipients should be absent")
	}
	if _, ok := data["allowed_send_on_behalf_of"]; ok {
		t.Fatal("allowed_send_on_behalf_of should be absent")
	}
}

func TestSendDraftRequiresConfirmAndAllowSend(t *testing.T) {
	registry := newTestRegistry(config.NewGuardrails(config.Config{Version: 1, AllowSend: false}))
	res := registry.Call("send_draft", map[string]any{"entry_id": "draft123", "confirm": false})
	if !res.IsError || res.Data.(map[string]any)["error"] != "CONFIRM_REQUIRED" {
		t.Fatalf("res=%+v", res)
	}
	res = registry.Call("send_draft", map[string]any{"entry_id": "draft123", "confirm": true})
	if !res.IsError || res.Data.(map[string]any)["error"] != "ALLOW_SEND_DISABLED" {
		t.Fatalf("res=%+v", res)
	}
}

func TestGuardrailStatusReadsConfigEachTime(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MSOUTLOOK_MCP_HOME", dir)
	paths := config.DefaultPaths()
	registry := newTestRegistry(config.GuardrailsFromPaths(paths))
	res := registry.Call("guardrails_status", map[string]any{})
	if res.Data.(map[string]any)["allow_send_direct"] != false {
		t.Fatalf("res=%+v", res)
	}
	if err := config.SaveConfig(paths, config.Config{Version: 1, AllowSend: true}); err != nil {
		t.Fatal(err)
	}
	res = registry.Call("guardrails_status", map[string]any{})
	if res.Data.(map[string]any)["allow_send_direct"] != true {
		t.Fatalf("res=%+v", res)
	}
}
