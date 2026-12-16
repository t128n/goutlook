package analyze

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestRunDefaultIsDeterministicAndPasses(t *testing.T) {
	ctx := context.Background()
	first := Run(ctx, Options{})
	if !first.OK {
		t.Fatalf("Run failed: %s\n%s", first.Summary, FormatText(first))
	}
	if first.Summary != "46/46 checks passed" {
		t.Fatalf("summary = %q", first.Summary)
	}
	second := Run(ctx, Options{Seed: DefaultSeed})
	if len(first.Checks) != len(second.Checks) {
		t.Fatalf("check count changed: %d vs %d", len(first.Checks), len(second.Checks))
	}
	for i := range first.Checks {
		if first.Checks[i].Name != second.Checks[i].Name || first.Checks[i].Passed != second.Checks[i].Passed {
			t.Fatalf("check %d changed between runs: %+v vs %+v", i, first.Checks[i], second.Checks[i])
		}
	}
	text := FormatText(first)
	if !strings.Contains(text, "[protocol.mcp]") || !strings.Contains(text, "46/46 checks passed") {
		t.Fatalf("unexpected text report:\n%s", text)
	}
	data, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	var decoded Report
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	if !decoded.OK || len(decoded.Checks) != len(first.Checks) {
		t.Fatalf("json roundtrip mismatch: %+v", decoded)
	}
}

func TestRunAllowSendUI(t *testing.T) {
	report := Run(context.Background(), Options{AllowSend: true})
	if !report.OK {
		t.Fatalf("allow-send analyze failed: %s\n%s", report.Summary, FormatText(report))
	}
}

func TestRunRealCommandMissingFailsGracefully(t *testing.T) {
	report := Run(context.Background(), Options{RealCommand: "/definitely/not/a/real/msoutlook-mcp-binary"})
	if report.OK {
		t.Fatalf("expected failure for missing real command")
	}
	found := false
	for _, c := range report.Checks {
		if c.Section == "protocol.real" {
			found = true
			if c.Passed {
				t.Fatalf("real check passed with missing binary: %+v", c)
			}
			if !strings.Contains(c.Detail, "cannot start") {
				t.Fatalf("real failure detail not clear: %q", c.Detail)
			}
		}
	}
	if !found {
		t.Fatalf("no protocol.real check recorded")
	}
}
