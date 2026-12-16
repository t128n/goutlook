package main

import "testing"

func TestParseArgsDefaults(t *testing.T) {
	opts, err := parseArgs(nil)
	if err != nil {
		t.Fatalf("parseArgs(nil): %v", err)
	}
	if opts.dev || opts.allowSend || opts.analyze || opts.analyzeReal || opts.json || opts.help {
		t.Fatalf("unexpected defaults: %+v", opts)
	}
	if opts.mcpCmd != "msoutlook-mcp" || opts.analyzeFormat != "text" {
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
	if opts.mcpCmd != "/opt/bin/msoutlook-mcp" || opts.analyzeFormat != "json" {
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
