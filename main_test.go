package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"goutlook/internal/mockmcp"
	"goutlook/internal/outlook"
)

func TestParseArgsDefaults(t *testing.T) {
	opts, err := parseArgs(nil)
	if err != nil {
		t.Fatalf("parseArgs(nil): %v", err)
	}
	if opts.dev || opts.allowSend || opts.analyze || opts.analyzeReal || opts.json || opts.help {
		t.Fatalf("unexpected defaults: %+v", opts)
	}
	if opts.mcpCmd != "msoutlook-mcp" || opts.mcpCmdSet || opts.analyzeFormat != "text" {
		t.Fatalf("unexpected defaults: %+v", opts)
	}
}

func TestParseArgsToleratesLauncherArguments(t *testing.T) {
	opts, err := parseArgs([]string{
		"-psn_0_12345",
		"-AppleLanguages", "(en)",
		"positional",
		"--dev",
		"--allow-send",
		"--",
		"--analyze",
	})
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if !opts.dev || !opts.allowSend {
		t.Fatalf("expected dev+allowSend, got %+v", opts)
	}
	if opts.analyze {
		t.Fatalf("arguments after -- must be ignored: %+v", opts)
	}
}

func TestParseArgsValuesAndEquality(t *testing.T) {
	opts, err := parseArgs([]string{
		"--dev=false",
		"--analyze",
		"--json=false",
		"--mcp-cmd", "/opt/bin/msoutlook-mcp",
		"--analyze-format=json",
		"--analyze-real",
	})
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if opts.dev || !opts.analyze || opts.json || !opts.analyzeReal {
		t.Fatalf("unexpected bool parsing: %+v", opts)
	}
	if opts.mcpCmd != "/opt/bin/msoutlook-mcp" || !opts.mcpCmdSet || opts.analyzeFormat != "json" {
		t.Fatalf("unexpected string parsing: %+v", opts)
	}
}

func TestParseArgsErrors(t *testing.T) {
	cases := [][]string{
		{"--unknown-flag"},
		{"--mcp-cmd"},
		{"--dev=maybe"},
		{"--analyze-format", "xml"},
	}
	for _, args := range cases {
		if _, err := parseArgs(args); err == nil {
			t.Errorf("parseArgs(%v) succeeded, want error", args)
		}
	}
}

func TestResolveDevEnv(t *testing.T) {
	t.Setenv("MYGO_DEV", "")
	t.Setenv("GOUTLOOK_DEV", "")
	if resolveDev(false) {
		t.Fatal("resolveDev(false) true without env")
	}
	t.Setenv("MYGO_DEV", "1")
	if !resolveDev(false) {
		t.Fatal("MYGO_DEV=1 did not enable dev mode")
	}
	t.Setenv("MYGO_DEV", "")
	t.Setenv("GOUTLOOK_DEV", "1")
	if !resolveDev(false) {
		t.Fatal("GOUTLOOK_DEV=1 did not enable dev mode")
	}
}

func TestBuildServiceRealModeRunsInProcess(t *testing.T) {
	t.Setenv("MSOUTLOOK_MCP_HOME", t.TempDir())
	// Prove real mode needs no external msoutlook-mcp binary on PATH.
	t.Setenv("PATH", t.TempDir())

	svc, cleanup, err := buildService(false, "msoutlook-mcp", false, false)
	if err != nil {
		t.Fatalf("buildService real in-process: %v", err)
	}
	defer cleanup()
	ctx := context.Background()

	guardrails, err := svc.Guardrails(ctx)
	if err != nil {
		t.Fatalf("Guardrails: %v", err)
	}
	if guardrails.AllowSendDirect {
		t.Fatalf("allow_send_direct = true by default: %+v", guardrails)
	}

	if err := svc.SendDraft(ctx, "draft-1", true); !outlook.IsCode(err, "ALLOW_SEND_DISABLED") {
		t.Fatalf("SendDraft err = %v, want ALLOW_SEND_DISABLED", err)
	}
	if err := svc.MoveMail(ctx, "entry-1", "Archive", false); !outlook.IsCode(err, "CONFIRM_REQUIRED") {
		t.Fatalf("MoveMail err = %v, want CONFIRM_REQUIRED", err)
	}
}

func TestBuildServiceMCPCmdFallbackStartsExternalServer(t *testing.T) {
	t.Setenv("MSOUTLOOK_MCP_HOME", t.TempDir())
	t.Setenv("GO_WANT_GLOUTLOOK_MCP_HELPER", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	script := filepath.Join(t.TempDir(), "fake-msoutlook-mcp")
	quoted := "'" + strings.ReplaceAll(exe, "'", `'\''`) + "'"
	body := fmt.Sprintf("#!/bin/sh\nexec %s -test.run=TestHelperMCPProcess\n", quoted)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write helper script: %v", err)
	}

	svc, cleanup, err := buildService(false, script, true, false)
	if err != nil {
		t.Fatalf("buildService external fallback: %v", err)
	}
	defer cleanup()

	guardrails, err := svc.Guardrails(context.Background())
	if err != nil {
		t.Fatalf("Guardrails over external fallback: %v", err)
	}
	if guardrails.AllowSendDirect {
		t.Fatalf("external fallback guardrails = %+v", guardrails)
	}
}

func TestBuildServiceExplicitMissingMCPCmdFails(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing-msoutlook-mcp")
	_, _, err := buildService(false, missing, true, false)
	if err == nil {
		t.Fatal("expected error for missing explicit --mcp-cmd")
	}
	if !strings.Contains(err.Error(), "start MCP server") || !strings.Contains(err.Error(), missing) {
		t.Fatalf("unhelpful error: %v", err)
	}
}

// TestHelperMCPProcess is re-executed by TestBuildServiceMCPCmdFallback via a
// shell script to serve the mock MCP server over stdio as an external binary.
func TestHelperMCPProcess(t *testing.T) {
	if os.Getenv("GO_WANT_GLOUTLOOK_MCP_HELPER") != "1" {
		return
	}
	srv := mockmcp.NewServer(mockmcp.Options{Now: time.Now})
	tr := srv.NewClientTransport()
	go func() {
		_, _ = io.Copy(tr, os.Stdin)
		_ = tr.Close()
	}()
	_, _ = io.Copy(os.Stdout, tr)
	os.Exit(0)
}
