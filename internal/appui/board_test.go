package appui

import (
	"errors"
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"goutlook/internal/outlook"
)

func boardHasEntry(app *App, folderID, entryID string) bool {
	col := app.board.cols[folderID]
	if col == nil {
		return false
	}
	for _, m := range col.items.Peek() {
		if m.EntryID == entryID {
			return true
		}
	}
	return false
}

func openBoardLoaded(t *testing.T, app *App, tt *ui.Tester) {
	t.Helper()
	clickOK(t, tt, "Board")
	waitText(t, tt, "Columns")
	waitText(t, tt, "Quarterly report")
	waitText(t, tt, "Archived invoice")
	waitFor(t, tt, "board columns loaded", func() bool {
		return boardHasEntry(app, "inbox", "m1") &&
			boardHasEntry(app, "inbox", "m2") &&
			boardHasEntry(app, "inbox", "m3") &&
			boardHasEntry(app, "archive", "m4")
	})
}

func assertBoardVisible(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Errorf("%q not found on board\ntexts: %q", label, tt.Texts())
		return
	}
	if r.W <= 0 || r.H <= 0 || r.X < -1 || r.Y < -1 || r.X+r.W > 901 || r.Y+r.H > 601 {
		t.Errorf("%q bounds out of window: %+v", label, r)
	}
}

func TestBoardDefaultColumnsAndDragMove(t *testing.T) {
	app, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)

	beforeList := fake.countCall("ListMail")
	beforeFolders := fake.countCall("ListFolders")
	beforeProfile := fake.countCall("WhoAmI")
	openBoardLoaded(t, app, tt)
	if app.CurrentScreen() != screenBoard {
		t.Fatalf("CurrentScreen = %q, want board", app.CurrentScreen())
	}
	for _, want := range []string{"Board", "Columns", "Inbox", "Archive", "Lunch plans", "Budget review"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q on board\ntexts: %q", want, tt.Texts())
		}
	}
	if fake.countCall("ListMail") <= beforeList {
		t.Error("board visit did not load column mail")
	}

	from, ok := tt.Find("Grace Hopper")
	if !ok {
		t.Fatalf("card sender not found\ntexts: %q", tt.Texts())
	}
	to, ok := tt.Find("Archive")
	if !ok {
		t.Fatalf("archive column header not found\ntexts: %q", tt.Texts())
	}
	tt.Drag(from.Center(), to.Center())

	waitText(t, tt, "Moved to Archive")
	waitFor(t, tt, "card moved to Archive column", func() bool {
		return !boardHasEntry(app, "inbox", "m1") &&
			boardHasEntry(app, "archive", "m1") &&
			!app.board.detailOpen.Peek()
	})
	if app.board.detailOpen.Peek() {
		t.Error("dragging a card opened the detail dialog")
	}
	if fake.countCall("ListFolders") <= beforeFolders {
		t.Error("ListFolders not reloaded after move")
	}
	if fake.countCall("WhoAmI") <= beforeProfile {
		t.Error("WhoAmI not reloaded after move")
	}
	fake.mu.Lock()
	if len(fake.moveCalls) != 1 {
		t.Fatalf("MoveMail calls = %+v", fake.moveCalls)
	}
	mc := fake.moveCalls[0]
	fake.mu.Unlock()
	if mc.id != "m1" || mc.folder != "archive" || !mc.confirm {
		t.Errorf("MoveMail call = %+v, want id m1 folder archive confirm=true", mc)
	}
	assertClean(t, tt)
}

func TestBoardSameColumnDropNoOp(t *testing.T) {
	app, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)
	openBoardLoaded(t, app, tt)

	from, ok := tt.Find("Grace Hopper")
	if !ok {
		t.Fatalf("card sender not found\ntexts: %q", tt.Texts())
	}
	to, ok := tt.Find("Inbox")
	if !ok {
		t.Fatalf("inbox column header not found\ntexts: %q", tt.Texts())
	}
	tt.Drag(from.Center(), to.Center())
	tt.Frame()
	tt.Frame()

	if got := fake.countCall("MoveMail"); got != 0 {
		t.Errorf("same-column drop called MoveMail %d times", got)
	}
	if !boardHasEntry(app, "inbox", "m1") || boardHasEntry(app, "archive", "m1") {
		t.Error("same-column drop changed card membership")
	}
	if app.board.detailOpen.Peek() {
		t.Error("same-column drop opened the detail dialog")
	}
	if tt.HasText("Moved to Archive") {
		t.Error("same-column drop showed a move toast")
	}
	assertClean(t, tt)
}

func TestBoardMoveButtonDialog(t *testing.T) {
	app, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)
	openBoardLoaded(t, app, tt)

	clickOK(t, tt, "Move")
	waitText(t, tt, "Move card")
	waitText(t, tt, "Choose a column for")
	targets := app.board.moveTargets.Peek()
	hasInbox, hasArchive := false, false
	for _, id := range targets {
		if id == "inbox" {
			hasInbox = true
		}
		if id == "archive" {
			hasArchive = true
		}
	}
	if hasInbox || !hasArchive {
		t.Fatalf("move targets = %v, want other columns only", targets)
	}
	clickOK(t, tt, "Archive")
	clickOK(t, tt, "Move here")
	waitText(t, tt, "Moved to Archive")
	waitFor(t, tt, "card moved through dialog", func() bool {
		return !boardHasEntry(app, "inbox", "m1") && boardHasEntry(app, "archive", "m1")
	})
	waitFor(t, tt, "move dialog closed", func() bool { return !app.board.moveOpen.Peek() })
	fake.mu.Lock()
	if len(fake.moveCalls) != 1 {
		t.Fatalf("MoveMail calls = %+v", fake.moveCalls)
	}
	mc := fake.moveCalls[0]
	fake.mu.Unlock()
	if mc.id != "m1" || mc.folder != "archive" || !mc.confirm {
		t.Errorf("MoveMail call = %+v, want id m1 folder archive confirm=true", mc)
	}
	assertClean(t, tt)
}

func TestBoardMoveErrorKeepsCardAndRetries(t *testing.T) {
	app, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)
	openBoardLoaded(t, app, tt)

	fake.setFail("MoveMail", &outlook.Error{Code: outlook.CodeNotFound, Message: "message not found"})
	from, ok := tt.Find("Grace Hopper")
	if !ok {
		t.Fatalf("card sender not found\ntexts: %q", tt.Texts())
	}
	to, ok := tt.Find("Archive")
	if !ok {
		t.Fatalf("archive header not found\ntexts: %q", tt.Texts())
	}
	tt.Drag(from.Center(), to.Center())
	waitText(t, tt, "Not found: message not found")
	waitFor(t, tt, "failed move recorded", func() bool { return fake.countCall("MoveMail") >= 1 })
	if !boardHasEntry(app, "inbox", "m1") || boardHasEntry(app, "archive", "m1") {
		t.Error("failed move changed card membership")
	}
	fake.mu.Lock()
	if len(fake.moveCalls) != 1 || !fake.moveCalls[0].confirm || fake.moveCalls[0].folder != "archive" {
		t.Errorf("MoveMail calls = %+v", fake.moveCalls)
	}
	fake.mu.Unlock()

	// Clearing the failure and moving again succeeds.
	fake.setFail("MoveMail", nil)
	from, ok = tt.Find("Grace Hopper")
	if !ok {
		t.Fatalf("card sender not found after error\ntexts: %q", tt.Texts())
	}
	to, ok = tt.Find("Archive")
	if !ok {
		t.Fatalf("archive header not found after error\ntexts: %q", tt.Texts())
	}
	tt.Drag(from.Center(), to.Center())
	waitText(t, tt, "Moved to Archive")
	waitFor(t, tt, "card moved after retry", func() bool {
		return !boardHasEntry(app, "inbox", "m1") && boardHasEntry(app, "archive", "m1")
	})
	assertClean(t, tt)
}

func TestBoardCardDetailDialog(t *testing.T) {
	_, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)
	clickOK(t, tt, "Board")
	waitText(t, tt, "Quarterly report")
	waitText(t, tt, "Archived invoice")

	clickOK(t, tt, "Quarterly report")
	waitText(t, tt, "Close")
	waitText(t, tt, "Please find the quarterly report attached.")
	waitText(t, tt, "report.pdf")
	waitText(t, tt, "Attachments (1)")
	waitText(t, tt, "To: ada@example.com")
	waitText(t, tt, "High importance")
	if !fake.hasCall("ReadMail") {
		t.Error("ReadMail not called for board card detail")
	}
	clickOK(t, tt, "Close")
	waitFor(t, tt, "detail dialog closed", func() bool {
		return !tt.HasText("report.pdf") && !tt.HasText("Please find the quarterly report attached.")
	})
	assertClean(t, tt)
}

func TestBoardColumnsPickerApplyCancelReset(t *testing.T) {
	app, _, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)
	openBoardLoaded(t, app, tt)

	clickOK(t, tt, "Columns")
	waitText(t, tt, "Board columns")
	for _, name := range []string{"Inbox", "Sent", "Drafts", "Archive"} {
		if !tt.HasText(name) {
			t.Errorf("columns dialog missing folder %q", name)
		}
	}
	if !tt.Checked("Inbox") || !tt.Checked("Archive") || tt.Checked("Sent") || tt.Checked("Drafts") {
		t.Error("initial column checkboxes do not match default columns")
	}
	clickOK(t, tt, "Sent")
	waitFor(t, tt, "Sent checkbox toggled in dialog", func() bool { return tt.Checked("Sent") })
	clickOK(t, tt, "Cancel")
	waitFor(t, tt, "columns dialog cancelled", func() bool { return !tt.HasText("Board columns") })
	if _, exists := app.board.cols["sent"]; exists {
		t.Error("cancelled columns dialog loaded Sent column")
	}
	if got := app.board.order.Peek(); len(got) != 2 || got[0] != "inbox" || got[1] != "archive" {
		t.Fatalf("order after cancel = %v", got)
	}

	// Add Sent (system folder, explicit inclusion) and the empty Drafts folder.
	clickOK(t, tt, "Columns")
	waitText(t, tt, "Board columns")
	clickOK(t, tt, "Sent")
	clickOK(t, tt, "Drafts")
	clickOK(t, tt, "Apply")
	waitFor(t, tt, "columns dialog closed after apply", func() bool { return !tt.HasText("Board columns") })
	waitText(t, tt, "Re: Welcome aboard")
	waitText(t, tt, "No messages in this folder.")
	waitFor(t, tt, "custom columns order applied", func() bool {
		got := app.board.order.Peek()
		return len(got) == 4 && got[0] == "inbox" && got[1] == "sent" && got[2] == "drafts" && got[3] == "archive"
	})
	waitFor(t, tt, "sent and drafts columns loaded", func() bool {
		sent := app.board.cols["sent"]
		drafts := app.board.cols["drafts"]
		return sent != nil && sent.loaded.Peek() && len(sent.items.Peek()) == 1 &&
			drafts != nil && drafts.loaded.Peek() && len(drafts.items.Peek()) == 0
	})

	// Reset defaults in the dialog resets the checkboxes to Inbox + Archive.
	clickOK(t, tt, "Columns")
	waitText(t, tt, "Board columns")
	clickOK(t, tt, "Reset defaults")
	waitFor(t, tt, "reset defaults checkboxes", func() bool {
		return tt.Checked("Inbox") && tt.Checked("Archive") && !tt.Checked("Sent") && !tt.Checked("Drafts")
	})
	clickOK(t, tt, "Apply")
	waitFor(t, tt, "columns dialog closed after reset", func() bool { return !tt.HasText("Board columns") })
	waitFor(t, tt, "default columns restored", func() bool {
		got := app.board.order.Peek()
		return len(got) == 2 && got[0] == "inbox" && got[1] == "archive"
	})
	waitFor(t, tt, "removed Sent column gone", func() bool { return !tt.HasText("Re: Welcome aboard") })
	assertClean(t, tt)
}

func TestBoardColumnLoadingErrorRetry(t *testing.T) {
	app, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)

	entered, finished, release := fake.blockOnce("ListMail:archive")
	clickOK(t, tt, "Board")
	waitFor(t, tt, "archive ListMail to start", func() bool {
		select {
		case <-entered:
			return true
		default:
			return false
		}
	})
	waitText(t, tt, "Quarterly report")
	waitFor(t, tt, "inbox column loaded while archive blocks", func() bool {
		col := app.board.cols["inbox"]
		return col != nil && col.loaded.Peek() && !col.loading.Peek()
	})
	if !tt.HasText("Loading...") {
		t.Error("loading column state not shown for blocked archive column")
	}
	if tt.HasText("Archived invoice") {
		t.Error("archive card shown before its load finished")
	}
	release()
	waitFor(t, tt, "archive reply to finish", func() bool {
		select {
		case <-finished:
			return true
		default:
			return false
		}
	})
	waitText(t, tt, "Archived invoice")

	// Per-column error: only Archive fails on refresh; Inbox stays rendered.
	fake.setFail("ListMail:archive", errors.New("connection refused"))
	clickOK(t, tt, "Refresh")
	waitText(t, tt, "Couldn't reach Outlook: connection refused")
	waitFor(t, tt, "archive column error set", func() bool {
		col := app.board.cols["archive"]
		return col != nil && col.err.Peek() != "" && !col.loading.Peek()
	})
	if !tt.HasText("Quarterly report") {
		t.Error("inbox cards disappeared when archive column failed")
	}
	if tt.HasText("Archived invoice") {
		t.Error("archive items shown while archive column is in error state")
	}

	// Retry reloads only the archive column and clears the error.
	fake.setFail("ListMail:archive", nil)
	clickOK(t, tt, "Retry")
	waitText(t, tt, "Archived invoice")
	waitFor(t, tt, "archive retry cleared", func() bool {
		col := app.board.cols["archive"]
		return col != nil && col.err.Peek() == "" && col.loaded.Peek() && !col.loading.Peek()
	})
	assertClean(t, tt)
}

func TestBoardFoldersErrorRetryAndEmpty(t *testing.T) {
	fake := newFake()
	fake.setFail("ListFolders", errors.New("connection refused"))
	app := New(fake, testOptions())
	tt := ui.NewTester(app.View, 1200, 800)
	t.Cleanup(tt.Close)
	clickOK(t, tt, "Board")
	waitText(t, tt, "Couldn't reach Outlook: connection refused")
	if app.CurrentScreen() != screenBoard {
		t.Fatalf("CurrentScreen = %q, want board", app.CurrentScreen())
	}
	fake.setFail("ListFolders", nil)
	clickOK(t, tt, "Retry")
	waitText(t, tt, "Quarterly report")
	waitText(t, tt, "Archived invoice")
	assertClean(t, tt)

	emptyFake := newFake()
	emptyFake.folders = []outlook.Folder{}
	emptyApp := New(emptyFake, testOptions())
	tt2 := ui.NewTester(emptyApp.View, 1200, 800)
	t.Cleanup(tt2.Close)
	clickOK(t, tt2, "Board")
	waitText(t, tt2, "No folders found.")
	clickOK(t, tt2, "Columns")
	waitText(t, tt2, "Board columns")
	waitText(t, tt2, "No folders available yet.")
	clickOK(t, tt2, "Cancel")
	waitFor(t, tt2, "empty columns dialog closed", func() bool { return !tt2.HasText("Board columns") })
	if len(emptyApp.board.order.Peek()) != 0 {
		t.Errorf("empty board order = %v, want none", emptyApp.board.order.Peek())
	}
	assertClean(t, tt2)
}

func TestBoardTruncatedHint(t *testing.T) {
	app, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)
	fake.mu.Lock()
	list := make([]outlook.MailSummary, 55)
	for i := range list {
		list[i] = outlook.MailSummary{
			EntryID:       fmt.Sprintf("a-%02d", i),
			Subject:       fmt.Sprintf("Archived item %02d", i),
			SenderName:    "Archive Team",
			SenderAddress: "archive@example.com",
			ReceivedTime:  "2026-03-01T10:00:00Z",
			IsRead:        true,
		}
	}
	fake.mails["archive"] = list
	fake.mu.Unlock()

	clickOK(t, tt, "Board")
	waitText(t, tt, "50 newest")
	waitText(t, tt, "Quarterly report")
	waitFor(t, tt, "archive column truncated to 50 newest", func() bool {
		col := app.board.cols["archive"]
		return col != nil && col.loaded.Peek() && col.truncated.Peek() && len(col.items.Peek()) == 50
	})
	waitText(t, tt, "Archived item 00")
	assertClean(t, tt)
}

func TestBoardSmallWindowSmoke(t *testing.T) {
	app, _, tt := startApp(t, testOptions(), 900, 600)
	waitInbox(t, tt)
	clickOK(t, tt, "Board")
	waitText(t, tt, "Quarterly report")
	waitText(t, tt, "Archived invoice")
	waitFor(t, tt, "board columns loaded", func() bool {
		return boardHasEntry(app, "inbox", "m1") && boardHasEntry(app, "archive", "m4")
	})

	for _, label := range []string{"Board", "Columns", "Inbox", "Archive", "Quarterly report", "Archived invoice"} {
		assertBoardVisible(t, tt, label)
	}
	for _, label := range []string{"Column inbox", "Column archive"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Errorf("%q not found at 900x600\ntexts: %q", label, tt.Texts())
			continue
		}
		if r.W < 260 || r.W > 310 {
			t.Errorf("%q width = %v, want ~280", label, r.W)
		}
		if r.H < 350 || r.Y+r.H < 560 {
			t.Errorf("%q does not fill board height: %+v", label, r)
		}
	}
	assertClean(t, tt)
}

func TestBoardDarkThemeSmoke(t *testing.T) {
	fake := newFake()
	app := New(fake, testOptions())
	tt := ui.NewTesterWith(app.View, 1200, 800, ui.TesterOptions{Dark: true})
	t.Cleanup(tt.Close)
	waitInbox(t, tt)
	clickOK(t, tt, "Board")
	waitText(t, tt, "Quarterly report")
	waitText(t, tt, "Archived invoice")
	assertClean(t, tt)
}
