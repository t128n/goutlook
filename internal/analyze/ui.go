package analyze

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"goutlook/internal/appui"
	"goutlook/internal/outlook"
)

func (r *runner) uiChecks() {
	const section = "ui.tester"

	r.check(section, "headless app smoke (mail, calendar, contacts, rules, account)", func(ctx context.Context) (string, error) {
		svc, cleanup := newService(r.now, r.opts.AllowSend, r.seed)
		defer cleanup()
		app := appui.New(svc, appui.Options{
			Dev: true,
			Now: func() time.Time { return r.now },
		})
		tt := ui.NewTester(app.View, 1200, 800)
		defer tt.Close()

		wait := func(desc string, cond func() bool) error {
			deadline := time.Now().Add(5 * time.Second)
			for {
				tt.Frame()
				if cond() {
					return nil
				}
				if time.Now().After(deadline) {
					return fmt.Errorf("timed out waiting for %s; texts=%q", desc, oneLine(fmt.Sprint(tt.Texts()), 700))
				}
				runtime.Gosched()
				time.Sleep(200 * time.Microsecond)
			}
		}
		waitText := func(desc string) error {
			return wait(fmt.Sprintf("text %q", desc), func() bool { return tt.HasText(desc) })
		}
		click := func(target string) error {
			if err := tt.Click(target); err != nil {
				return fmt.Errorf("click %q: %w (texts=%q)", target, err, oneLine(fmt.Sprint(tt.Texts()), 500))
			}
			return nil
		}

		// Initial load: dev badge, profile, folders, inbox mail.
		for _, want := range []string{"DEV", "Avery Chen", "Inbox", "Drafts", "Q4 budget review — final numbers", "Mail"} {
			if err := waitText(want); err != nil {
				return "", fmt.Errorf("initial load: %w", err)
			}
		}
		if got := app.CurrentScreen(); got != "mail" {
			return "", fmt.Errorf("initial screen = %q, want mail", got)
		}

		// Select an inbox message and verify its reading pane.
		if err := click("Q4 budget review — final numbers"); err != nil {
			return "", err
		}
		for _, want := range []string{
			"I've attached the final Q4 budget numbers",
			"q4-budget.csv",
			"Attachments (2)",
			"Dana Whitfield",
		} {
			if err := waitText(want); err != nil {
				return "", fmt.Errorf("mail reading pane: %w", err)
			}
		}

		// Calendar screen: agenda + event detail.
		if err := click("Calendar"); err != nil {
			return "", err
		}
		if err := waitText("Q1 Planning Review"); err != nil {
			return "", fmt.Errorf("calendar screen: %w", err)
		}
		if err := click("Q1 Planning Review"); err != nil {
			return "", err
		}
		for _, want := range []string{"Review Q1 priorities", "Conference Room A"} {
			if err := waitText(want); err != nil {
				return "", fmt.Errorf("calendar detail: %w", err)
			}
		}

		// Contacts screen: search and select.
		if err := click("Contacts"); err != nil {
			return "", err
		}
		if err := waitText("Search your contacts"); err != nil {
			return "", fmt.Errorf("contacts screen: %w", err)
		}
		if err := tt.Focus("Search contacts"); err != nil {
			return "", fmt.Errorf("focus contact search: %w", err)
		}
		tt.Type("Dana")
		if err := click("Search"); err != nil {
			return "", err
		}
		for _, want := range []string{"Dana Whitfield", "dana.whitfield@contoso.com"} {
			if err := waitText(want); err != nil {
				return "", fmt.Errorf("contacts search: %w", err)
			}
		}
		if err := click("Dana Whitfield"); err != nil {
			return "", err
		}
		if err := waitText("Finance Director"); err != nil {
			return "", fmt.Errorf("contact detail: %w", err)
		}

		// Rules screen.
		if err := click("Rules"); err != nil {
			return "", err
		}
		for _, want := range []string{"Inbox rules", "Archive newsletters", "Sequence 1"} {
			if err := waitText(want); err != nil {
				return "", fmt.Errorf("rules screen: %w", err)
			}
		}

		// Account screen.
		if err := click("Account"); err != nil {
			return "", err
		}
		for _, want := range []string{"Profile", "Health", "Guardrails", "allow_send_direct", "AUTHENTICATED"} {
			if err := waitText(want); err != nil {
				return "", fmt.Errorf("account screen: %w", err)
			}
		}
		sendBadge := "Sending disabled"
		if r.opts.AllowSend {
			sendBadge = "Sending enabled"
		}
		if err := waitText(sendBadge); err != nil {
			return "", fmt.Errorf("account guardrails: %w", err)
		}
		if err := waitText("Avery Chen"); err != nil {
			return "", fmt.Errorf("account profile: %w", err)
		}

		// Tester hygiene.
		if u := tt.Untracked(); len(u) > 0 {
			return "", fmt.Errorf("untracked signal reads: %v", u)
		}
		if m := tt.DisposedMemos(); len(m) > 0 {
			return "", fmt.Errorf("disposed memos used: %v", m)
		}
		if w := tt.OwnedWrites(); len(w) > 0 {
			return "", fmt.Errorf("signal writes in owned scope: %v", w)
		}
		if e := tt.StaticEffects(); len(e) > 0 {
			return "", fmt.Errorf("static watches/effects: %v", e)
		}
		detail := "DEV badge, profile, folders, inbox, mail detail, calendar, contacts, rules, account; tester clean"
		if r.opts.AllowSend {
			detail += " (allowSend=true)"
		}
		return strings.TrimSpace(detail), nil
	})

	r.check(section, "board kanban drag/move persistence and card detail", func(ctx context.Context) (string, error) {
		svc, cleanup := newService(r.now, r.opts.AllowSend, r.seed)
		defer cleanup()
		app := appui.New(svc, appui.Options{
			Dev: true,
			Now: func() time.Time { return r.now },
		})
		tt := ui.NewTester(app.View, 1200, 800)
		defer tt.Close()

		wait := func(desc string, cond func() bool) error {
			deadline := time.Now().Add(5 * time.Second)
			for {
				tt.Frame()
				if cond() {
					return nil
				}
				if time.Now().After(deadline) {
					return fmt.Errorf("timed out waiting for %s; texts=%q", desc, oneLine(fmt.Sprint(tt.Texts()), 700))
				}
				runtime.Gosched()
				time.Sleep(200 * time.Microsecond)
			}
		}
		waitText := func(desc string) error {
			return wait(fmt.Sprintf("text %q", desc), func() bool { return tt.HasText(desc) })
		}
		click := func(target string) error {
			if err := tt.Click(target); err != nil {
				return fmt.Errorf("click %q: %w (texts=%q)", target, err, oneLine(fmt.Sprint(tt.Texts()), 500))
			}
			return nil
		}

		// Wait for the initial mail screen, then open the Board lazily.
		if err := waitText("Q4 budget review — final numbers"); err != nil {
			return "", fmt.Errorf("initial mail load: %w", err)
		}
		if err := click("Board"); err != nil {
			return "", err
		}
		if got := app.CurrentScreen(); got != "board" {
			return "", fmt.Errorf("board screen = %q, want board", got)
		}
		for _, want := range []string{"Columns", "Q4 budget review — final numbers", "2026 benefits enrollment", "Inbox", "Archive"} {
			if err := waitText(want); err != nil {
				return "", fmt.Errorf("board columns/cards: %w", err)
			}
		}

		// Move the newest inbox card through the accessible Move dialog.
		if err := click("Move"); err != nil {
			return "", fmt.Errorf("open card move dialog: %w", err)
		}
		if err := waitText("Move card"); err != nil {
			return "", fmt.Errorf("move dialog: %w", err)
		}
		if err := click("Archive"); err != nil {
			return "", fmt.Errorf("select Archive column: %w", err)
		}
		if err := click("Move here"); err != nil {
			return "", fmt.Errorf("confirm card move: %w", err)
		}
		if err := waitText("Moved to Archive"); err != nil {
			return "", fmt.Errorf("move toast: %w", err)
		}
		if err := wait("move dialog closed and counts reloaded", func() bool {
			return !tt.HasText("Move card") && tt.HasText("7 total") && tt.HasText("3 total")
		}); err != nil {
			return "", fmt.Errorf("after move: %w", err)
		}

		// The mock service state confirms move_mail persisted the card move.
		inboxList, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "inbox", Limit: 50, Sort: "newest"})
		if err != nil {
			return "", fmt.Errorf("ListMail inbox after move: %w", err)
		}
		archiveList, err := svc.ListMail(ctx, outlook.ListMailOptions{Folder: "archive", Limit: 50, Sort: "newest"})
		if err != nil {
			return "", fmt.Errorf("ListMail archive after move: %w", err)
		}
		containsEntry := func(items []outlook.MailSummary, id string) bool {
			for _, it := range items {
				if it.EntryID == id {
					return true
				}
			}
			return false
		}
		if containsEntry(inboxList.Items, "m-001") {
			return "", fmt.Errorf("m-001 still present in inbox after board move")
		}
		if !containsEntry(archiveList.Items, "m-001") {
			return "", fmt.Errorf("m-001 missing from archive after board move")
		}

		// The moved card opens its detail dialog with the message body.
		if err := click("Q4 budget review — final numbers"); err != nil {
			return "", fmt.Errorf("open card detail: %w", err)
		}
		for _, want := range []string{"I've attached the final Q4 budget numbers", "q4-budget.csv"} {
			if err := waitText(want); err != nil {
				return "", fmt.Errorf("board card detail: %w", err)
			}
		}
		if err := click("Close"); err != nil {
			return "", fmt.Errorf("close card detail: %w", err)
		}
		if err := wait("card detail dialog closed", func() bool { return !tt.HasText("q4-budget.csv") }); err != nil {
			return "", err
		}

		// Tester hygiene.
		if u := tt.Untracked(); len(u) > 0 {
			return "", fmt.Errorf("untracked signal reads: %v", u)
		}
		if m := tt.DisposedMemos(); len(m) > 0 {
			return "", fmt.Errorf("disposed memos used: %v", m)
		}
		if w := tt.OwnedWrites(); len(w) > 0 {
			return "", fmt.Errorf("signal writes in owned scope: %v", w)
		}
		if e := tt.StaticEffects(); len(e) > 0 {
			return "", fmt.Errorf("static watches/effects: %v", e)
		}
		return "board default columns, Move dialog moved m-001 to Archive via move_mail, counts reloaded, card detail opened; tester clean", nil
	})
}
