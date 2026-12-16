// Package analyze implements Goutlook's headless self-check. It exercises the
// real MCP client against the in-process mock server, the typed Outlook
// service workflows and guardrails, deterministic property checks, the native
// UI through ui.Tester, and optionally the real msoutlook-mcp protocol.
package analyze

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"goutlook/internal/mcp"
	"goutlook/internal/mockmcp"
	"goutlook/internal/outlook"
)

// DefaultNow is the fixed clock used when Options.Now is zero so that dates,
// event windows and relative fixtures are deterministic across runs.
var DefaultNow = time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)

// DefaultSeed is used when Options.Seed is zero.
const DefaultSeed int64 = 1

// Options configures Run.
type Options struct {
	// AllowSend configures the UI smoke mock's sending guardrail. The workflow
	// checks always exercise both false and true explicitly.
	AllowSend bool
	// Now is the reference clock. Zero means DefaultNow.
	Now time.Time
	// Seed is the deterministic seed for randomized property checks. Zero
	// means DefaultSeed.
	Seed int64
	// RealCommand, when non-empty, additionally runs a protocol-only check
	// against the real MCP server command (initialize + tools/list only).
	RealCommand string
}

// Check is one recorded self-check result.
type Check struct {
	Section    string `json:"section,omitempty"`
	Name       string `json:"name"`
	Passed     bool   `json:"passed"`
	Detail     string `json:"detail"`
	DurationMs int64  `json:"duration_ms,omitempty"`
}

// Report is the result of Run.
type Report struct {
	OK      bool    `json:"ok"`
	Summary string  `json:"summary"`
	Checks  []Check `json:"checks"`
}

// FormatText renders a human-readable report with section headers, one
// PASS/FAIL line per check, and a final summary.
func FormatText(r Report) string {
	var b strings.Builder
	lastSection := ""
	for _, c := range r.Checks {
		section := c.Section
		if section == "" {
			section = "checks"
		}
		if section != lastSection {
			if lastSection != "" {
				b.WriteString("\n")
			}
			fmt.Fprintf(&b, "[%s]\n", section)
			lastSection = section
		}
		status := "PASS"
		if !c.Passed {
			status = "FAIL"
		}
		detail := c.Detail
		if detail == "" {
			detail = "-"
		}
		fmt.Fprintf(&b, "  %s %s — %s\n", status, c.Name, detail)
	}
	if lastSection != "" {
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "%s\n", r.Summary)
	return b.String()
}

// ExpectedTools is the ordered catalog exposed by msoutlook-mcp and the mock.
var ExpectedTools = []string{
	"outlook_login", "outlook_status",
	"list_folders", "list_mail", "read_mail", "search_mail", "download_attachment",
	"create_draft", "send_draft", "reply_mail", "move_mail", "mark_read", "flag_mail",
	"health_check", "guardrails_status", "whoami",
	"list_events", "read_event", "find_freeslots", "find_freeslots_multi",
	"create_event_draft", "send_event_invites", "respond_meeting",
	"list_rules", "create_rule", "toggle_rule", "delete_rule",
	"search_contacts", "get_contact_details",
}

type runner struct {
	ctx  context.Context
	opts Options
	now  time.Time
	seed int64
	done []Check
}

// Run executes all checks and returns a Report. Check panics are recovered into
// failing checks; Run itself does not panic on check failures.
func Run(ctx context.Context, opts Options) Report {
	if ctx == nil {
		ctx = context.Background()
	}
	now := opts.Now
	if now.IsZero() {
		now = DefaultNow
	}
	now = now.UTC()
	seed := opts.Seed
	if seed == 0 {
		seed = DefaultSeed
	}
	r := &runner{ctx: ctx, opts: opts, now: now, seed: seed}

	r.protocolChecks()
	r.accountChecks()
	r.mailReadChecks()
	r.mailWriteChecks()
	r.calendarChecks()
	r.contactsRulesChecks()
	r.propertyChecks()
	r.uiChecks()
	if strings.TrimSpace(opts.RealCommand) != "" {
		r.realProtocolChecks()
	}

	passed := 0
	for _, c := range r.done {
		if c.Passed {
			passed++
		}
	}
	total := len(r.done)
	return Report{
		OK:      total > 0 && passed == total,
		Summary: fmt.Sprintf("%d/%d checks passed", passed, total),
		Checks:  r.done,
	}
}

func (r *runner) check(section, name string, fn func(ctx context.Context) (string, error)) {
	start := time.Now()
	ck := Check{Section: section, Name: name}
	defer func() {
		if rec := recover(); rec != nil {
			ck.Passed = false
			ck.Detail = fmt.Sprintf("panic: %v", rec)
		}
		ck.DurationMs = time.Since(start).Milliseconds()
		if ck.Detail == "" {
			if ck.Passed {
				ck.Detail = "ok"
			} else {
				ck.Detail = "failed"
			}
		}
		ck.Detail = oneLine(ck.Detail, 500)
		r.done = append(r.done, ck)
	}()
	cctx, cancel := context.WithTimeout(r.ctx, 20*time.Second)
	defer cancel()
	detail, err := fn(cctx)
	if err != nil {
		ck.Passed = false
		ck.Detail = err.Error()
		return
	}
	ck.Passed = true
	if detail != "" {
		ck.Detail = detail
	} else {
		ck.Detail = "ok"
	}
}

func oneLine(s string, max int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > max {
		s = s[:max-3] + "..."
	}
	return s
}

// newService creates a fresh in-process mock server, a real MCP client over
// its JSON-RPC transport, and a typed service. The returned cleanup closes the
// client and transport.
func newService(now time.Time, allowSend bool, seed int64) (*outlook.MCPService, func()) {
	srv := mockmcp.NewServer(mockmcp.Options{
		AllowSend: allowSend,
		Now:       func() time.Time { return now },
		Seed:      seed,
	})
	tr := srv.NewClientTransport()
	client := mcp.NewClient(tr)
	return outlook.NewMCPService(client), func() {
		_ = client.Close()
	}
}

func withService(ctx context.Context, now time.Time, allowSend bool, seed int64, fn func(context.Context, *outlook.MCPService) error) error {
	svc, cleanup := newService(now, allowSend, seed)
	defer cleanup()
	return fn(ctx, svc)
}

func expectCode(err error, code string) error {
	if err == nil {
		return fmt.Errorf("expected %s error, got nil", code)
	}
	if !outlook.IsCode(err, code) {
		return fmt.Errorf("expected %s error, got code %q (%v)", code, outlook.ErrorCode(err), err)
	}
	return nil
}

func expectNoErr(err error, what string) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

func require(cond bool, format string, args ...any) error {
	if !cond {
		return fmt.Errorf(format, args...)
	}
	return nil
}

func toolNameSet(names []string) map[string]bool {
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[n] = true
	}
	return out
}

func compareToolCatalog(actual []string) error {
	if len(actual) != len(ExpectedTools) {
		return fmt.Errorf("got %d tools, want %d: %v", len(actual), len(ExpectedTools), actual)
	}
	want := toolNameSet(ExpectedTools)
	got := toolNameSet(actual)
	var missing, extra []string
	for _, n := range ExpectedTools {
		if !got[n] {
			missing = append(missing, n)
		}
	}
	for _, n := range actual {
		if !want[n] {
			extra = append(extra, n)
		}
	}
	if len(missing) > 0 || len(extra) > 0 {
		return fmt.Errorf("tool catalog mismatch: missing=%v extra=%v", missing, extra)
	}
	// Duplicate names would keep the count at 29 while hiding another tool.
	if len(got) != len(actual) {
		return fmt.Errorf("duplicate tool names in catalog: %v", actual)
	}
	return nil
}

func sortedIDs(ids []string) []string {
	out := append([]string(nil), ids...)
	sort.Strings(out)
	return out
}
