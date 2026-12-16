package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func makeTempPaths(t *testing.T) AppPaths {
	t.Helper()
	dir := t.TempDir()
	return ResolveAppPaths(map[string]string{"MSOUTLOOK_MCP_HOME": dir}, "")
}

func TestLoadConfigAutoCreatesDefaults(t *testing.T) {
	paths := makeTempPaths(t)
	loaded, err := LoadConfig(paths)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded, DefaultConfig) {
		t.Fatalf("loaded=%+v", loaded)
	}
	data, err := os.ReadFile(paths.ConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	var onDisk map[string]any
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatal(err)
	}
	expected := map[string]any{"version": float64(1), "allow_send": false}
	if !reflect.DeepEqual(onDisk, expected) {
		t.Fatalf("onDisk=%v", onDisk)
	}
}

func TestValidateConfigIgnoresLegacyKeys(t *testing.T) {
	legacy := map[string]any{
		"version":                1,
		"allow_send":             true,
		"port":                   28471,
		"allowed_recipients":     []any{"@example.com"},
		"shared_mailboxes":       []any{"shared@example.com"},
		"auto_launch_outlook":    false,
		"start_outlook_at_logon": true,
		"poll_interval_ms":       30000,
		"event_folders":          []any{"inbox"},
		"log_level":              "info",
		"extra_unknown_key":      "ignored",
	}
	validated, err := ValidateConfig(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if validated != (Config{Version: 1, AllowSend: true}) {
		t.Fatalf("validated=%+v", validated)
	}
}

func TestValidateConfigRejectsInvalid(t *testing.T) {
	cases := []any{
		map[string]any{"version": 2, "allow_send": false},
		map[string]any{"version": 1, "allow_send": "yes"},
		"not-an-object",
	}
	for _, input := range cases {
		_, err := ValidateConfig(input)
		var configErr *ConfigError
		if !errors.As(err, &configErr) {
			t.Fatalf("input %v: expected ConfigError, got %v", input, err)
		}
	}
}

func TestLoadConfigWithLegacyKeysOnDisk(t *testing.T) {
	paths := makeTempPaths(t)
	content := `{"version":1,"allow_send":true,"port":1234,"allowed_recipients":["a@b.com"]}`
	if err := os.WriteFile(paths.ConfigFile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadConfig(paths)
	if err != nil {
		t.Fatal(err)
	}
	if loaded != (Config{Version: 1, AllowSend: true}) {
		t.Fatalf("loaded=%+v", loaded)
	}
}

func TestTokenRoundTrip(t *testing.T) {
	paths := makeTempPaths(t)
	if _, err := ReadToken(paths); err == nil {
		t.Fatal("expected missing token error")
	}
	token, err := WriteToken(paths)
	if err != nil {
		t.Fatal(err)
	}
	if len(token) < 40 {
		t.Fatalf("unexpected token %q", token)
	}
	read, err := ReadToken(paths)
	if err != nil {
		t.Fatal(err)
	}
	if read != token {
		t.Fatalf("read=%q token=%q", read, token)
	}
	if !TokenExists(paths) {
		t.Fatal("token should exist")
	}
	info, err := os.Stat(paths.TokenFile)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode=%o", info.Mode().Perm())
	}
	PurgeConfigAndState(paths)
	if TokenExists(paths) || HasConfig(paths) {
		t.Fatal("purge failed")
	}
	_ = filepath.Separator
}

func TestValidateConfigNullAndLoadTrailingJSON(t *testing.T) {
	if _, err := ValidateConfig(map[string]any{"version": 1, "allow_send": nil}); err == nil {
		t.Fatal("null allow_send should error")
	}
	if _, err := ValidateConfig(map[string]any{"version": nil}); err == nil {
		t.Fatal("null version should error")
	}
	paths := makeTempPaths(t)
	if err := os.WriteFile(paths.ConfigFile, []byte(`{"version":1,"allow_send":false} trailing`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(paths); err == nil {
		t.Fatal("trailing JSON should error")
	}
}
