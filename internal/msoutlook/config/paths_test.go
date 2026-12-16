package config_test

import (
	"goutlook/internal/msoutlook/config"
	"os"
	"path/filepath"
	"testing"

	"goutlook/internal/msoutlook/constants"
)

func TestAppPathsXDGAndPlatform(t *testing.T) {
	customXdg := config.ResolveAppPaths(map[string]string{"XDG_STATE_HOME": "/tmp/xdg-state"}, "linux")
	if customXdg.StateDir != filepath.Join("/tmp/xdg-state", "msoutlook-mcp") {
		t.Fatalf("stateDir=%s", customXdg.StateDir)
	}
	if constants.GetConfigDir(map[string]string{"XDG_STATE_HOME": "/tmp/xdg-state"}, "linux") != filepath.Join("/tmp/xdg-state", "msoutlook-mcp") {
		t.Fatal("getConfigDir mismatch")
	}
	home, _ := os.UserHomeDir()
	defaultMac := config.ResolveAppPaths(map[string]string{}, "darwin")
	expected := filepath.Join(home, ".local", "state", "msoutlook-mcp")
	if defaultMac.StateDir != expected || constants.GetConfigDir(map[string]string{}, "darwin") != expected {
		t.Fatalf("defaultMac=%s expected=%s", defaultMac.StateDir, expected)
	}
}

func TestAppPathsWindowsLocalAppData(t *testing.T) {
	winEnv := map[string]string{"LOCALAPPDATA": `C:\Users\alice\AppData\Local`}
	winPaths := config.ResolveAppPaths(winEnv, "win32")
	expected := filepath.Join(`C:\Users\alice\AppData\Local`, "msoutlook-mcp")
	if winPaths.StateDir != expected {
		t.Fatalf("stateDir=%s expected=%s", winPaths.StateDir, expected)
	}
	if constants.GetConfigDir(winEnv, "win32") != expected {
		t.Fatal("getConfigDir mismatch")
	}
}

func TestAppPathsHomeOverride(t *testing.T) {
	homeDir := "/tmp/custom-msoutlook-home"
	linuxPaths := config.ResolveAppPaths(map[string]string{"MSOUTLOOK_MCP_HOME": homeDir, "XDG_STATE_HOME": "/tmp/xdg-state"}, "linux")
	if linuxPaths.StateDir != homeDir {
		t.Fatalf("stateDir=%s", linuxPaths.StateDir)
	}
	if constants.GetConfigDir(map[string]string{"MSOUTLOOK_MCP_HOME": homeDir, "XDG_STATE_HOME": "/tmp/xdg-state"}, "linux") != homeDir {
		t.Fatal("getConfigDir mismatch")
	}
	winPaths := config.ResolveAppPaths(map[string]string{"MSOUTLOOK_MCP_HOME": homeDir, "LOCALAPPDATA": `C:\Users\alice\AppData\Local`}, "win32")
	if winPaths.StateDir != homeDir {
		t.Fatalf("win stateDir=%s", winPaths.StateDir)
	}
}
