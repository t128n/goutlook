package setup

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"goutlook/internal/msoutlook/config"
	"goutlook/internal/msoutlook/tools"
)

type recordedCall struct {
	name string
	args map[string]any
}

type mockCaller struct {
	calls []recordedCall
	fn    func(name string, args map[string]any) tools.ToolResponse
}

func (m *mockCaller) Call(name string, args map[string]any) tools.ToolResponse {
	m.calls = append(m.calls, recordedCall{name: name, args: args})
	return m.fn(name, args)
}

func makeTempPaths(t *testing.T) config.AppPaths {
	t.Helper()
	return config.ResolveAppPaths(map[string]string{"MSOUTLOOK_MCP_HOME": t.TempDir()}, "")
}

func TestRunSetupAuthSkipsLoginAndPrintsSnippet(t *testing.T) {
	paths := makeTempPaths(t)
	mock := &mockCaller{fn: func(name string, args map[string]any) tools.ToolResponse {
		if name == "outlook_status" {
			return tools.OK(map[string]any{"status": "AUTHENTICATED"})
		}
		t.Fatalf("unexpected tool call: %s", name)
		return tools.ToolResponse{}
	}}
	output := make([]string, 0)
	err := RunSetup(SetupOptions{
		Paths:    &paths,
		Registry: mock,
		Log:      func(msg string) { output = append(output, msg) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(mock.calls) != 1 || mock.calls[0].name != "outlook_status" {
		t.Fatalf("calls=%+v", mock.calls)
	}
	data, err := os.ReadFile(paths.ConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	var onDisk map[string]any
	_ = json.Unmarshal(data, &onDisk)
	if !reflect.DeepEqual(onDisk, map[string]any{"version": float64(1), "allow_send": false}) {
		t.Fatalf("onDisk=%v", onDisk)
	}
	printed := strings.Join(output, "\n")
	if !strings.Contains(printed, `"command": "msoutlook-mcp"`) || !strings.Contains(printed, paths.ConfigFile) || !strings.Contains(printed, "allow_send") {
		t.Fatalf("printed=%s", printed)
	}
}

func TestRunSetupRunsLoginWhenNotAuthenticated(t *testing.T) {
	paths := makeTempPaths(t)
	mock := &mockCaller{fn: func(name string, args map[string]any) tools.ToolResponse {
		switch name {
		case "outlook_status":
			return tools.OK(map[string]any{"status": "NOT_AUTHENTICATED"})
		case "outlook_login":
			return tools.OK(map[string]any{"status": "SUCCESS"})
		default:
			t.Fatalf("unexpected tool call: %s", name)
		}
		return tools.ToolResponse{}
	}}
	err := RunSetup(SetupOptions{Paths: &paths, Registry: mock, Log: func(string) {}})
	if err != nil {
		t.Fatal(err)
	}
	if len(mock.calls) != 2 || mock.calls[0].name != "outlook_status" || mock.calls[1].name != "outlook_login" {
		t.Fatalf("calls=%+v", mock.calls)
	}
	if mock.calls[1].args["force"] != false {
		t.Fatalf("args=%+v", mock.calls[1].args)
	}
}

func TestRunSetupForceRunsLoginWithForce(t *testing.T) {
	paths := makeTempPaths(t)
	mock := &mockCaller{fn: func(name string, args map[string]any) tools.ToolResponse {
		if name == "outlook_login" {
			return tools.OK(map[string]any{"status": "SUCCESS"})
		}
		t.Fatalf("unexpected tool call: %s", name)
		return tools.ToolResponse{}
	}}
	if err := RunSetup(SetupOptions{Force: true, Paths: &paths, Registry: mock, Log: func(string) {}}); err != nil {
		t.Fatal(err)
	}
	if len(mock.calls) != 1 || mock.calls[0].name != "outlook_login" || mock.calls[0].args["force"] != true {
		t.Fatalf("calls=%+v", mock.calls)
	}
}

func TestRunSetupThrowsWhenLoginFails(t *testing.T) {
	paths := makeTempPaths(t)
	mock := &mockCaller{fn: func(name string, args map[string]any) tools.ToolResponse {
		if name == "outlook_status" {
			return tools.OK(map[string]any{"status": "NOT_AUTHENTICATED"})
		}
		return tools.ToolResponse{
			IsError: true,
			Data:    map[string]any{"error": "LOGIN_FAILED", "message": "Browser closed by user"},
		}
	}}
	err := RunSetup(SetupOptions{Paths: &paths, Registry: mock, Log: func(string) {}})
	if err == nil || !strings.Contains(err.Error(), "Browser closed by user") {
		t.Fatalf("err=%v", err)
	}
	_ = errors.New
}
