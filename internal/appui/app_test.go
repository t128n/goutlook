package appui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"goutlook/internal/outlook"
)

// ---------- Fake service ----------

type fakeService struct {
	mu     sync.Mutex
	fail   map[string]error
	calls  []string
	allow  bool
	nextID int

	profile      outlook.Profile
	status       outlook.AuthStatus
	health       outlook.Health
	guardrails   outlook.Guardrails
	loginResult  outlook.LoginResult
	loginCalls   []bool
	blockKey     string
	entered      chan struct{}
	finished     chan struct{}
	release      chan struct{}
	folders      []outlook.Folder
	mails        map[string][]outlook.MailSummary
	bodies       map[string]outlook.Mail
	draftOpts    []outlook.CreateDraftOptions
	sendCalls    []sendCall
	replyCalls   []outlook.ReplyMailOptions
	markCalls    []markCall
	flagCalls    []flagCall
	moveCalls    []moveCall
	downloadCall []downloadCall

	events          []outlook.Event
	eventDetails    map[string]outlook.EventDetail
	respondCalls    []outlook.RespondMeetingOptions
	inviteCalls     []inviteCall
	createEventOpts []outlook.CreateEventDraftOptions
	freeCalls       []outlook.FreeSlotsOptions
	freeMultiCalls  []outlook.FreeSlotsMultiOptions

	contacts []outlook.Contact

	rules           []outlook.Rule
	createRuleCalls []outlook.CreateRuleOptions
	toggleCalls     []toggleCall
	deleteCalls     []deleteCall
}

type sendCall struct {
	id      string
	confirm bool
}

type markCall struct {
	id      string
	unread  bool
	confirm bool
}

type flagCall struct {
	id     string
	status string
	conf   bool
}

type moveCall struct {
	id      string
	folder  string
	confirm bool
}

type downloadCall struct {
	entryID string
	index   int
	destDir string
}

type inviteCall struct {
	id      string
	confirm bool
}

type toggleCall struct {
	id      string
	enabled bool
	confirm bool
}

type deleteCall struct {
	id      string
	confirm bool
}

func newFake() *fakeService {
	f := &fakeService{
		fail: map[string]error{},
		profile: outlook.Profile{
			DisplayName: "Ada Lovelace",
			Email:       "ada@example.com",
			InboxUnread: 1,
			InboxTotal:  3,
		},
		status: outlook.AuthStatus{
			HasSession:    true,
			OutlookToken:  true,
			OutlookExpiry: "2026-03-10T12:00:00Z",
			GraphToken:    true,
			Status:        "AUTHENTICATED",
		},
		health: outlook.Health{
			Version:        "0.1.0",
			Platform:       "darwin",
			SessionPresent: true,
			TokenValid:     true,
			TokenExpiry:    "2026-03-10T12:00:00Z",
			Status:         "OK",
		},
		guardrails: outlook.Guardrails{
			AllowSendDirect: false,
			Policy:          "send disabled unless allow_send is true in config.json",
		},
		loginResult: outlook.LoginResult{Status: "OK", Message: "Signed in as ada@example.com"},
		folders: []outlook.Folder{
			{ID: "inbox", Name: "Inbox", UnreadCount: 1, TotalCount: 3},
			{ID: "sent", Name: "Sent", TotalCount: 2},
			{ID: "drafts", Name: "Drafts", TotalCount: 0},
			{ID: "archive", Name: "Archive", TotalCount: 1},
		},
		mails:        map[string][]outlook.MailSummary{},
		bodies:       map[string]outlook.Mail{},
		eventDetails: map[string]outlook.EventDetail{},
	}
	f.mails["inbox"] = []outlook.MailSummary{
		{EntryID: "m1", Subject: "Quarterly report", SenderName: "Grace Hopper", SenderAddress: "grace@example.com", To: []string{"ada@example.com"}, ReceivedTime: "2026-03-10T08:15:00Z", HasAttachments: true, IsRead: false, Importance: "high"},
		{EntryID: "m2", Subject: "Lunch plans", SenderName: "Alan Turing", SenderAddress: "alan@example.com", ReceivedTime: "2026-03-09T12:00:00Z", IsRead: true},
		{EntryID: "m3", Subject: "Budget review", SenderName: "Katherine Johnson", SenderAddress: "katherine@example.com", ReceivedTime: "2026-03-08T15:30:00Z", IsRead: true},
	}
	f.mails["sent"] = []outlook.MailSummary{
		{EntryID: "m5", Subject: "Re: Welcome aboard", SenderName: "Ada Lovelace", SenderAddress: "ada@example.com", ReceivedTime: "2026-03-07T10:00:00Z", IsRead: true},
	}
	f.mails["drafts"] = []outlook.MailSummary{}
	f.mails["archive"] = []outlook.MailSummary{
		{EntryID: "m4", Subject: "Archived invoice", SenderName: "Finance Team", SenderAddress: "finance@example.com", ReceivedTime: "2026-03-01T10:00:00Z", HasAttachments: true, IsRead: true},
	}
	f.bodies["m1"] = outlook.Mail{
		MailSummary: f.mails["inbox"][0],
		Body:        "Please find the quarterly report attached.\n\nLet me know if anything is missing.",
		Attachments: []outlook.Attachment{{ID: "att1", Name: "report.pdf", Size: 2048, ContentType: "application/pdf"}},
	}
	f.bodies["m2"] = outlook.Mail{MailSummary: f.mails["inbox"][1], Body: "Shall we meet for lunch at noon?"}
	f.bodies["m3"] = outlook.Mail{MailSummary: f.mails["inbox"][2], Body: "The budget review is scheduled for Friday."}
	f.bodies["m4"] = outlook.Mail{MailSummary: f.mails["archive"][0], Body: "Invoice attached.", Attachments: []outlook.Attachment{{ID: "att2", Name: "invoice.pdf", Size: 4096}}}
	f.bodies["m5"] = outlook.Mail{MailSummary: f.mails["sent"][0], Body: "Welcome aboard!"}

	f.events = []outlook.Event{
		{EntryID: "e1", Subject: "Design review", Start: "2026-03-11T09:00:00Z", End: "2026-03-11T10:00:00Z", Location: "Room 4", Organizer: "grace@example.com", ResponseStatus: "none"},
		{EntryID: "e2", Subject: "Sprint planning", Start: "2026-03-11T14:00:00Z", End: "2026-03-11T15:00:00Z", Location: "Zoom", Organizer: "ada@example.com", ResponseStatus: "organizer"},
		{EntryID: "e3", Subject: "1:1 with Alan", Start: "2026-03-12T11:00:00Z", End: "2026-03-12T11:30:00Z", ResponseStatus: "accepted"},
	}
	f.eventDetails["e1"] = outlook.EventDetail{
		Event: f.events[0],
		Body:  "Agenda for design review: walk through the new mail layout.",
		Attendees: []outlook.Attendee{
			{Name: "Ada Lovelace", Address: "ada@example.com", ResponseStatus: "accepted"},
			{Name: "Grace Hopper", Address: "grace@example.com", ResponseStatus: "organizer"},
		},
	}
	f.eventDetails["e2"] = outlook.EventDetail{
		Event: f.events[1],
		Body:  "Plan the next sprint.",
		Attendees: []outlook.Attendee{
			{Name: "Ada Lovelace", Address: "ada@example.com", ResponseStatus: "organizer"},
		},
	}
	f.eventDetails["e3"] = outlook.EventDetail{
		Event: f.events[2],
		Body:  "Quick catch up.",
		Attendees: []outlook.Attendee{
			{Name: "Alan Turing", Address: "alan@example.com", ResponseStatus: "accepted"},
		},
	}

	f.contacts = []outlook.Contact{
		{EntryID: "c1", Name: "Ada Lovelace", Email: "ada@example.com", JobTitle: "Mathematician", Department: "Computing", CompanyName: "Analytical Engines Ltd", MobilePhone: "+44 20 7946 0001"},
		{EntryID: "c2", Name: "Alan Turing", Email: "alan@example.com", JobTitle: "Cryptanalyst", Department: "Research", CompanyName: "Bletchley Park"},
		{EntryID: "c3", Name: "Grace Hopper", Email: "grace@example.com", JobTitle: "Rear Admiral", Department: "Compilers", CompanyName: "US Navy"},
	}

	f.rules = []outlook.Rule{
		{ID: "r1", DisplayName: "Newsletter filter", Sequence: 1, IsEnabled: true, Conditions: map[string]any{"fromAddresses": []any{map[string]any{"emailAddress": map[string]any{"address": "news@example.com"}}}}, Actions: map[string]any{"moveToFolder": "Archive"}},
		{ID: "r2", DisplayName: "Flag from boss", Sequence: 2, IsEnabled: false, Conditions: map[string]any{"fromAddresses": []any{map[string]any{"emailAddress": map[string]any{"address": "boss@example.com"}}}}, Actions: map[string]any{"markImportance": "high"}},
		{ID: "r3", DisplayName: "Mute alerts", Sequence: 3, IsEnabled: true, Conditions: map[string]any{"subjectContains": []string{"alert"}}, Actions: map[string]any{"delete": true}},
	}
	f.nextID = 100
	return f
}

func (f *fakeService) failFor(method string) error {
	if e, ok := f.fail[method]; ok && e != nil {
		return e
	}
	return nil
}

func (f *fakeService) record(method string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, method)
}

func (f *fakeService) hasCall(method string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c == method {
			return true
		}
	}
	return false
}

func (f *fakeService) setFail(method string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err == nil {
		delete(f.fail, method)
		return
	}
	f.fail[method] = err
}

func (f *fakeService) setAllowSend(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.allow = on
}

func (f *fakeService) folderIdx(id string) int {
	for i := range f.folders {
		if f.folders[i].ID == id {
			return i
		}
	}
	return -1
}

func (f *fakeService) addDraftLocked(id, subject, body string, to, cc, bcc []string, received string) {
	sum := outlook.MailSummary{
		EntryID:       id,
		Subject:       subject,
		SenderName:    "Ada Lovelace",
		SenderAddress: "ada@example.com",
		To:            to,
		Cc:            cc,
		ReceivedTime:  received,
		IsRead:        true,
	}
	f.mails["drafts"] = append(f.mails["drafts"], sum)
	f.bodies[id] = outlook.Mail{MailSummary: sum, Body: body, Bcc: bcc}
	if i := f.folderIdx("drafts"); i >= 0 {
		f.folders[i].TotalCount = len(f.mails["drafts"])
	}
}

func (f *fakeService) findMailLocked(id string) (folder string, idx int, ok bool) {
	for folderID, list := range f.mails {
		for i, m := range list {
			if m.EntryID == id {
				return folderID, i, true
			}
		}
	}
	return "", -1, false
}

func (f *fakeService) Status(ctx context.Context) (outlook.AuthStatus, error) {
	f.record("Status")
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.failFor("Status"); e != nil {
		return outlook.AuthStatus{}, e
	}
	return f.status, nil
}

func (f *fakeService) Health(ctx context.Context) (outlook.Health, error) {
	f.record("Health")
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.failFor("Health"); e != nil {
		return outlook.Health{}, e
	}
	return f.health, nil
}

func (f *fakeService) Guardrails(ctx context.Context) (outlook.Guardrails, error) {
	f.record("Guardrails")
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.failFor("Guardrails"); e != nil {
		return outlook.Guardrails{}, e
	}
	return f.guardrails, nil
}

func (f *fakeService) WhoAmI(ctx context.Context) (outlook.Profile, error) {
	f.record("WhoAmI")
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.failFor("WhoAmI"); e != nil {
		return outlook.Profile{}, e
	}
	return f.profile, nil
}

func (f *fakeService) Login(ctx context.Context, force bool) (outlook.LoginResult, error) {
	f.record("Login")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.loginCalls = append(f.loginCalls, force)
	if e := f.failFor("Login"); e != nil {
		return outlook.LoginResult{}, e
	}
	f.status = outlook.AuthStatus{HasSession: true, OutlookToken: true, GraphToken: true, SubstrateToken: true, Status: "AUTHENTICATED", OutlookExpiry: "2026-03-10T18:00:00Z"}
	f.health.SessionPresent = true
	f.health.TokenValid = true
	f.health.Status = "OK"
	return f.loginResult, nil
}

func (f *fakeService) ListFolders(ctx context.Context, maxDepth int) ([]outlook.Folder, error) {
	f.record("ListFolders")
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.failFor("ListFolders"); e != nil {
		return nil, e
	}
	out := make([]outlook.Folder, len(f.folders))
	copy(out, f.folders)
	return out, nil
}

func (f *fakeService) blockOnce(callKey string) (entered, finished <-chan struct{}, release func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	enteredCh := make(chan struct{})
	finishedCh := make(chan struct{})
	releaseCh := make(chan struct{})
	f.blockKey = callKey
	f.entered = enteredCh
	f.finished = finishedCh
	f.release = releaseCh
	var once sync.Once
	return enteredCh, finishedCh, func() { once.Do(func() { close(releaseCh) }) }
}

func (f *fakeService) ListMail(ctx context.Context, opts outlook.ListMailOptions) (outlook.MailList, error) {
	f.record("ListMail")
	f.mu.Lock()
	err := f.failFor("ListMail")
	if err == nil {
		err = f.failFor("ListMail:" + opts.Folder)
	}
	items := f.mails[opts.Folder]
	start := 0
	if opts.Cursor != "" {
		if n, convErr := strconv.Atoi(opts.Cursor); convErr == nil && n >= 0 {
			start = n
		}
	}
	if start > len(items) {
		start = len(items)
	}
	pageSize := opts.Limit
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 100
	}
	end := start + pageSize
	truncated := false
	next := ""
	if end < len(items) {
		truncated = true
		next = strconv.Itoa(end)
	} else {
		end = len(items)
	}
	out := make([]outlook.MailSummary, end-start)
	copy(out, items[start:end])
	var entered, finished, release chan struct{}
	if f.blockKey == "ListMail:"+opts.Folder {
		f.blockKey = ""
		entered, finished, release = f.entered, f.finished, f.release
	}
	f.mu.Unlock()
	if err != nil {
		return outlook.MailList{}, err
	}
	if release != nil {
		if entered != nil {
			close(entered)
		}
		<-release
		if finished != nil {
			close(finished)
		}
	}
	return outlook.MailList{Folder: opts.Folder, Count: len(out), Truncated: truncated, NextCursor: next, Items: out}, nil
}

func (f *fakeService) ReadMail(ctx context.Context, opts outlook.ReadMailOptions) (outlook.Mail, error) {
	f.record("ReadMail")
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.failFor("ReadMail"); e != nil {
		return outlook.Mail{}, e
	}
	m, ok := f.bodies[opts.EntryID]
	if !ok {
		return outlook.Mail{}, &outlook.Error{Code: outlook.CodeNotFound, Message: "message not found"}
	}
	return m, nil
}

func (f *fakeService) SearchMail(ctx context.Context, opts outlook.SearchMailOptions) (outlook.SearchResult, error) {
	f.record("SearchMail")
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.failFor("SearchMail"); e != nil {
		return outlook.SearchResult{}, e
	}
	q := strings.ToLower(strings.TrimSpace(opts.Query))
	var out []outlook.MailSummary
	for _, folder := range []string{"inbox", "sent", "drafts", "archive"} {
		for _, m := range f.mails[folder] {
			body := strings.ToLower(f.bodies[m.EntryID].Body)
			if strings.Contains(strings.ToLower(m.Subject), q) || strings.Contains(strings.ToLower(m.SenderName), q) || strings.Contains(strings.ToLower(m.SenderAddress), q) || strings.Contains(body, q) {
				out = append(out, m)
			}
		}
	}
	if out == nil {
		out = []outlook.MailSummary{}
	}
	return outlook.SearchResult{Query: opts.Query, Count: len(out), Items: out}, nil
}

func (f *fakeService) DownloadAttachment(ctx context.Context, entryID string, index int, destDir string) (outlook.AttachmentDownload, error) {
	f.record("DownloadAttachment")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.downloadCall = append(f.downloadCall, downloadCall{entryID: entryID, index: index, destDir: destDir})
	if e := f.failFor("DownloadAttachment"); e != nil {
		return outlook.AttachmentDownload{}, e
	}
	name := "attachment.bin"
	if m, ok := f.bodies[entryID]; ok && index >= 0 && index < len(m.Attachments) && m.Attachments[index].Name != "" {
		name = m.Attachments[index].Name
	}
	return outlook.AttachmentDownload{Path: filepath.Join(destDir, name), Name: name, Size: 2048}, nil
}

func (f *fakeService) CreateDraft(ctx context.Context, opts outlook.CreateDraftOptions) (outlook.DraftResult, error) {
	f.record("CreateDraft")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.draftOpts = append(f.draftOpts, opts)
	if e := f.failFor("CreateDraft"); e != nil {
		return outlook.DraftResult{}, e
	}
	if err := outlook.ValidateDraft(opts); err != nil {
		return outlook.DraftResult{}, err
	}
	f.nextID++
	id := fmt.Sprintf("draft-%d", f.nextID)
	f.addDraftLocked(id, opts.Subject, opts.Body, outlook.SplitRecipients(opts.To), outlook.SplitRecipients(opts.Cc), outlook.SplitRecipients(opts.Bcc), "2026-03-10T09:05:00Z")
	return outlook.DraftResult{OK: true, EntryID: id, Subject: opts.Subject, Folder: "drafts"}, nil
}

func (f *fakeService) SendDraft(ctx context.Context, entryID string, confirm bool) error {
	f.record("SendDraft")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sendCalls = append(f.sendCalls, sendCall{id: entryID, confirm: confirm})
	if e := f.failFor("SendDraft"); e != nil {
		return e
	}
	if !confirm {
		return &outlook.Error{Code: outlook.CodeConfirmRequired, Message: "confirm=true is required"}
	}
	if !f.allow {
		return &outlook.Error{Code: outlook.CodeAllowSendOff, Message: "sending is disabled"}
	}
	folder, idx, ok := f.findMailLocked(entryID)
	if !ok || folder != "drafts" {
		return &outlook.Error{Code: outlook.CodeNotFound, Message: "draft not found"}
	}
	sum := f.mails[folder][idx]
	f.mails[folder] = append(f.mails[folder][:idx], f.mails[folder][idx+1:]...)
	delete(f.bodies, entryID)
	if i := f.folderIdx("drafts"); i >= 0 {
		f.folders[i].TotalCount = len(f.mails["drafts"])
	}
	f.mails["sent"] = append(f.mails["sent"], sum)
	if i := f.folderIdx("sent"); i >= 0 {
		f.folders[i].TotalCount = len(f.mails["sent"])
	}
	return nil
}

func (f *fakeService) ReplyMail(ctx context.Context, opts outlook.ReplyMailOptions) (outlook.ReplyResult, error) {
	f.record("ReplyMail")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.replyCalls = append(f.replyCalls, opts)
	if e := f.failFor("ReplyMail"); e != nil {
		return outlook.ReplyResult{}, e
	}
	if strings.TrimSpace(opts.Body) == "" {
		return outlook.ReplyResult{}, &outlook.Error{Code: outlook.CodeInvalidArgument, Message: "body is required"}
	}
	if opts.Send && !opts.Confirm {
		return outlook.ReplyResult{}, &outlook.Error{Code: outlook.CodeConfirmRequired, Message: "confirm=true is required"}
	}
	orig, ok := f.bodies[opts.EntryID]
	if !ok {
		return outlook.ReplyResult{}, &outlook.Error{Code: outlook.CodeNotFound, Message: "message not found"}
	}
	f.nextID++
	id := fmt.Sprintf("reply-%d", f.nextID)
	subject := orig.Subject
	if !strings.HasPrefix(strings.ToLower(subject), "re:") {
		subject = "Re: " + subject
	}
	f.addDraftLocked(id, subject, opts.Body, []string{orig.SenderAddress}, nil, nil, "2026-03-10T09:06:00Z")
	return outlook.ReplyResult{OK: true, EntryID: id, Sent: false}, nil
}

func (f *fakeService) MoveMail(ctx context.Context, entryID, folder string, confirm bool) error {
	f.record("MoveMail")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.moveCalls = append(f.moveCalls, moveCall{id: entryID, folder: folder, confirm: confirm})
	if e := f.failFor("MoveMail"); e != nil {
		return e
	}
	if !confirm {
		return &outlook.Error{Code: outlook.CodeConfirmRequired, Message: "confirm=true is required"}
	}
	if f.folderIdx(folder) < 0 {
		return &outlook.Error{Code: outlook.CodeNotFound, Message: "folder not found"}
	}
	src, idx, ok := f.findMailLocked(entryID)
	if !ok {
		return &outlook.Error{Code: outlook.CodeNotFound, Message: "message not found"}
	}
	sum := f.mails[src][idx]
	f.mails[src] = append(f.mails[src][:idx], f.mails[src][idx+1:]...)
	f.mails[folder] = append(f.mails[folder], sum)
	if si, ti := f.folderIdx(src), f.folderIdx(folder); si >= 0 && ti >= 0 && src != folder {
		if !sum.IsRead {
			f.folders[si].UnreadCount--
		}
		f.folders[si].TotalCount = len(f.mails[src])
		f.folders[ti].TotalCount = len(f.mails[folder])
		if !sum.IsRead {
			f.folders[ti].UnreadCount++
		}
	}
	return nil
}

func (f *fakeService) MarkRead(ctx context.Context, entryID string, unread, confirm bool) error {
	f.record("MarkRead")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.markCalls = append(f.markCalls, markCall{id: entryID, unread: unread, confirm: confirm})
	if e := f.failFor("MarkRead"); e != nil {
		return e
	}
	if !confirm {
		return &outlook.Error{Code: outlook.CodeConfirmRequired, Message: "confirm=true is required"}
	}
	folder, idx, ok := f.findMailLocked(entryID)
	if !ok {
		return &outlook.Error{Code: outlook.CodeNotFound, Message: "message not found"}
	}
	old := f.mails[folder][idx].IsRead
	nowRead := !unread
	f.mails[folder][idx].IsRead = nowRead
	if b, ok := f.bodies[entryID]; ok {
		b.IsRead = nowRead
		f.bodies[entryID] = b
	}
	if fi := f.folderIdx(folder); fi >= 0 {
		if old && !nowRead {
			f.folders[fi].UnreadCount++
		} else if !old && nowRead && f.folders[fi].UnreadCount > 0 {
			f.folders[fi].UnreadCount--
		}
	}
	return nil
}

func (f *fakeService) FlagMail(ctx context.Context, entryID, flagStatus string, confirm bool) error {
	f.record("FlagMail")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.flagCalls = append(f.flagCalls, flagCall{id: entryID, status: flagStatus, conf: confirm})
	if e := f.failFor("FlagMail"); e != nil {
		return e
	}
	if !confirm {
		return &outlook.Error{Code: outlook.CodeConfirmRequired, Message: "confirm=true is required"}
	}
	return nil
}

func (f *fakeService) ListEvents(ctx context.Context, opts outlook.ListEventsOptions) ([]outlook.Event, error) {
	f.record("ListEvents")
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.failFor("ListEvents"); e != nil {
		return nil, e
	}
	out := make([]outlook.Event, len(f.events))
	copy(out, f.events)
	return out, nil
}

func (f *fakeService) ReadEvent(ctx context.Context, entryID string) (outlook.EventDetail, error) {
	f.record("ReadEvent")
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.failFor("ReadEvent"); e != nil {
		return outlook.EventDetail{}, e
	}
	det, ok := f.eventDetails[entryID]
	if !ok {
		return outlook.EventDetail{}, &outlook.Error{Code: outlook.CodeNotFound, Message: "event not found"}
	}
	for _, ev := range f.events {
		if ev.EntryID == entryID {
			det.Event = ev
		}
	}
	return det, nil
}

func (f *fakeService) FindFreeSlots(ctx context.Context, opts outlook.FreeSlotsOptions) ([]outlook.FreeSlot, error) {
	f.record("FindFreeSlots")
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.failFor("FindFreeSlots"); e != nil {
		return nil, e
	}
	f.freeCalls = append(f.freeCalls, opts)
	return []outlook.FreeSlot{
		{Start: "2026-03-12T09:00:00Z", End: "2026-03-12T09:30:00Z"},
		{Start: "2026-03-12T10:00:00Z", End: "2026-03-12T10:30:00Z"},
	}, nil
}

func (f *fakeService) FindFreeSlotsMulti(ctx context.Context, opts outlook.FreeSlotsMultiOptions) ([]outlook.FreeSlot, error) {
	f.record("FindFreeSlotsMulti")
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.failFor("FindFreeSlotsMulti"); e != nil {
		return nil, e
	}
	f.freeMultiCalls = append(f.freeMultiCalls, opts)
	return []outlook.FreeSlot{{Start: "2026-03-13T13:00:00Z", End: "2026-03-13T13:30:00Z"}}, nil
}

func (f *fakeService) CreateEventDraft(ctx context.Context, opts outlook.CreateEventDraftOptions) (string, error) {
	f.record("CreateEventDraft")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createEventOpts = append(f.createEventOpts, opts)
	if e := f.failFor("CreateEventDraft"); e != nil {
		return "", e
	}
	if err := outlook.ValidateEventDraft(opts); err != nil {
		return "", err
	}
	f.nextID++
	id := fmt.Sprintf("ev-new-%d", f.nextID)
	ev := outlook.Event{EntryID: id, Subject: opts.Subject, Start: opts.Start, End: opts.End, Location: opts.Location, Organizer: "ada@example.com", ResponseStatus: "organizer"}
	f.events = append(f.events, ev)
	det := outlook.EventDetail{Event: ev, Body: opts.Body}
	for _, a := range opts.Attendees {
		det.Attendees = append(det.Attendees, outlook.Attendee{Address: a, ResponseStatus: "none"})
	}
	f.eventDetails[id] = det
	return id, nil
}

func (f *fakeService) SendEventInvites(ctx context.Context, entryID string, confirm bool) error {
	f.record("SendEventInvites")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inviteCalls = append(f.inviteCalls, inviteCall{id: entryID, confirm: confirm})
	if e := f.failFor("SendEventInvites"); e != nil {
		return e
	}
	if !confirm {
		return &outlook.Error{Code: outlook.CodeConfirmRequired, Message: "confirm=true is required"}
	}
	if _, ok := f.eventDetails[entryID]; !ok {
		return &outlook.Error{Code: outlook.CodeNotFound, Message: "event not found"}
	}
	return nil
}

func (f *fakeService) RespondMeeting(ctx context.Context, opts outlook.RespondMeetingOptions) error {
	f.record("RespondMeeting")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.respondCalls = append(f.respondCalls, opts)
	if e := f.failFor("RespondMeeting"); e != nil {
		return e
	}
	if !opts.Confirm {
		return &outlook.Error{Code: outlook.CodeConfirmRequired, Message: "confirm=true is required"}
	}
	var status string
	switch opts.Response {
	case "accept":
		status = "accepted"
	case "decline":
		status = "declined"
	case "tentative":
		status = "tentative"
	default:
		return &outlook.Error{Code: outlook.CodeInvalidArgument, Message: "invalid response"}
	}
	found := false
	for i := range f.events {
		if f.events[i].EntryID == opts.EntryID {
			f.events[i].ResponseStatus = status
			found = true
		}
	}
	if det, ok := f.eventDetails[opts.EntryID]; ok {
		det.ResponseStatus = status
		f.eventDetails[opts.EntryID] = det
	}
	if !found {
		return &outlook.Error{Code: outlook.CodeNotFound, Message: "event not found"}
	}
	return nil
}

func (f *fakeService) SearchContacts(ctx context.Context, query string, limit int) ([]outlook.Contact, error) {
	f.record("SearchContacts")
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.failFor("SearchContacts"); e != nil {
		return nil, e
	}
	q := strings.ToLower(strings.TrimSpace(query))
	out := []outlook.Contact{}
	for _, c := range f.contacts {
		if strings.Contains(strings.ToLower(c.Name), q) || strings.Contains(strings.ToLower(c.Email), q) {
			out = append(out, c)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (f *fakeService) GetContactDetails(ctx context.Context, entryID string) (outlook.Contact, error) {
	f.record("GetContactDetails")
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.failFor("GetContactDetails"); e != nil {
		return outlook.Contact{}, e
	}
	for _, c := range f.contacts {
		if c.EntryID == entryID {
			return c, nil
		}
	}
	return outlook.Contact{}, &outlook.Error{Code: outlook.CodeNotFound, Message: "contact not found"}
}

func (f *fakeService) ListRules(ctx context.Context) ([]outlook.Rule, error) {
	f.record("ListRules")
	f.mu.Lock()
	defer f.mu.Unlock()
	if e := f.failFor("ListRules"); e != nil {
		return nil, e
	}
	out := make([]outlook.Rule, len(f.rules))
	copy(out, f.rules)
	return out, nil
}

func (f *fakeService) CreateRule(ctx context.Context, opts outlook.CreateRuleOptions) (string, error) {
	f.record("CreateRule")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createRuleCalls = append(f.createRuleCalls, opts)
	if e := f.failFor("CreateRule"); e != nil {
		return "", e
	}
	if !opts.Confirm {
		return "", &outlook.Error{Code: outlook.CodeConfirmRequired, Message: "confirm=true is required"}
	}
	if strings.TrimSpace(opts.Name) == "" {
		return "", &outlook.Error{Code: outlook.CodeInvalidArgument, Message: "name is required"}
	}
	f.nextID++
	id := fmt.Sprintf("r%d", f.nextID)
	f.rules = append(f.rules, outlook.Rule{ID: id, DisplayName: opts.Name, Sequence: opts.Sequence, IsEnabled: true, Conditions: opts.Conditions, Actions: opts.Actions})
	return id, nil
}

func (f *fakeService) ToggleRule(ctx context.Context, ruleID string, enabled, confirm bool) error {
	f.record("ToggleRule")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.toggleCalls = append(f.toggleCalls, toggleCall{id: ruleID, enabled: enabled, confirm: confirm})
	if e := f.failFor("ToggleRule"); e != nil {
		return e
	}
	if !confirm {
		return &outlook.Error{Code: outlook.CodeConfirmRequired, Message: "confirm=true is required"}
	}
	for i := range f.rules {
		if f.rules[i].ID == ruleID {
			f.rules[i].IsEnabled = enabled
			return nil
		}
	}
	return &outlook.Error{Code: outlook.CodeNotFound, Message: "rule not found"}
}

func (f *fakeService) DeleteRule(ctx context.Context, ruleID string, confirm bool) error {
	f.record("DeleteRule")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleteCalls = append(f.deleteCalls, deleteCall{id: ruleID, confirm: confirm})
	if e := f.failFor("DeleteRule"); e != nil {
		return e
	}
	if !confirm {
		return &outlook.Error{Code: outlook.CodeConfirmRequired, Message: "confirm=true is required"}
	}
	for i := range f.rules {
		if f.rules[i].ID == ruleID {
			f.rules = append(f.rules[:i], f.rules[i+1:]...)
			return nil
		}
	}
	return &outlook.Error{Code: outlook.CodeNotFound, Message: "rule not found"}
}

// ---------- Test helpers ----------

var testNow = time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)

func testOptions() Options {
	return Options{Now: func() time.Time { return testNow }}
}

func startApp(t *testing.T, opts Options, w, h float32) (*App, *fakeService, *ui.Tester) {
	t.Helper()
	fake := newFake()
	app := New(fake, opts)
	tt := ui.NewTester(app.View, w, h)
	t.Cleanup(tt.Close)
	return app, fake, tt
}

func waitFor(t *testing.T, tt *ui.Tester, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		tt.Frame()
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s\ntexts: %q", desc, tt.Texts())
		}
		runtime.Gosched()
		time.Sleep(200 * time.Microsecond)
	}
}

func waitText(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	waitFor(t, tt, fmt.Sprintf("text %q", s), func() bool { return tt.HasText(s) })
}

func waitGoneText(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	waitFor(t, tt, fmt.Sprintf("text %q to go", s), func() bool { return !tt.HasExactText(s) })
}

func clickOK(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	if err := tt.Click(s); err != nil {
		t.Fatalf("Click(%q): %v\ntexts: %q", s, err, tt.Texts())
	}
}

func focusType(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	if err := tt.Focus(label); err != nil {
		t.Fatalf("Focus(%q): %v\ntexts: %q", label, err, tt.Texts())
	}
	tt.Type(text)
}

func replaceText(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	if err := tt.Focus(label); err != nil {
		t.Fatalf("Focus(%q): %v\ntexts: %q", label, err, tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(text)
}

func assertClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if m := tt.DisposedMemos(); len(m) > 0 {
		t.Errorf("disposed memos used: %v", m)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("signal writes in owned scope: %v", w)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static watches/effects: %v", e)
	}
}

func waitInbox(t *testing.T, tt *ui.Tester) {
	t.Helper()
	waitText(t, tt, "Quarterly report")
	waitText(t, tt, "Ada Lovelace")
}

// ---------- Tests ----------

func TestInitialLoadAndInbox(t *testing.T) {
	app, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)

	if app.CurrentScreen() != screenMail {
		t.Errorf("CurrentScreen = %q, want mail", app.CurrentScreen())
	}
	for _, want := range []string{"Mail", "Calendar", "Contacts", "Rules", "Account", "Compose", "Inbox", "Sent", "Drafts", "Archive", "Lunch plans", "Budget review"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in initial view", want)
		}
	}
	if tt.HasText("DEV") {
		t.Error("DEV badge shown without Dev option")
	}
	if !fake.hasCall("WhoAmI") || !fake.hasCall("Status") || !fake.hasCall("ListFolders") || !fake.hasCall("ListMail") {
		t.Errorf("initial service calls missing: %v", fake.calls)
	}
	assertClean(t, tt)
}

func TestDevBadgeAndDarkSmoke(t *testing.T) {
	fake := newFake()
	opts := testOptions()
	opts.Dev = true
	app := New(fake, opts)
	tt := ui.NewTesterWith(app.View, 1200, 800, ui.TesterOptions{Dark: true})
	t.Cleanup(tt.Close)
	waitInbox(t, tt)
	if !tt.HasText("DEV") {
		t.Error("DEV badge missing with Dev option")
	}
	assertClean(t, tt)
}

func (f *fakeService) countCall(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c == method {
			n++
		}
	}
	return n
}

func textCount(tt *ui.Tester, s string) int {
	n := 0
	for _, x := range tt.Texts() {
		if x == s {
			n++
		}
	}
	return n
}

func TestSelectMailReadAndActions(t *testing.T) {
	_, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)

	clickOK(t, tt, "Quarterly report")
	waitText(t, tt, "Please find the quarterly report attached.")
	waitText(t, tt, "report.pdf")
	waitText(t, tt, "Grace Hopper")
	waitText(t, tt, "Mark read")

	// Mark read.
	clickOK(t, tt, "Mark read")
	waitText(t, tt, "Marked as read")
	waitText(t, tt, "Mark unread")
	fake.mu.Lock()
	if len(fake.markCalls) != 1 {
		t.Fatalf("markCalls = %+v", fake.markCalls)
	}
	mc := fake.markCalls[0]
	inboxUnread := fake.folders[fake.folderIdx("inbox")].UnreadCount
	fake.mu.Unlock()
	if mc.id != "m1" || mc.unread || !mc.confirm {
		t.Errorf("MarkRead call = %+v, want id m1 unread=false confirm=true", mc)
	}
	if inboxUnread != 0 {
		t.Errorf("inbox unread = %d, want 0", inboxUnread)
	}

	// Flag and unflag.
	clickOK(t, tt, "Flag")
	waitText(t, tt, "Message flagged")
	waitText(t, tt, "Unflag")
	clickOK(t, tt, "Unflag")
	waitText(t, tt, "Flag removed")
	fake.mu.Lock()
	if len(fake.flagCalls) != 2 || fake.flagCalls[0].status != "flagged" || fake.flagCalls[1].status != "notFlagged" || !fake.flagCalls[0].conf || !fake.flagCalls[1].conf {
		t.Errorf("flag calls = %+v", fake.flagCalls)
	}
	fake.mu.Unlock()

	// Download attachment.
	clickOK(t, tt, "Download")
	waitText(t, tt, "Attachment downloaded")
	fake.mu.Lock()
	if len(fake.downloadCall) != 1 {
		t.Fatalf("download calls = %+v", fake.downloadCall)
	}
	dc := fake.downloadCall[0]
	fake.mu.Unlock()
	if dc.entryID != "m1" || dc.index != 0 || !strings.HasSuffix(dc.destDir, filepath.Join("Downloads", "goutlook")) {
		t.Errorf("download call = %+v", dc)
	}

	// Move to Archive.
	clickOK(t, tt, "Move")
	waitText(t, tt, "Move message")
	waitText(t, tt, "Choose a destination folder.")
	clickOK(t, tt, "Archive")
	clickOK(t, tt, "Move here")
	waitText(t, tt, "Moved to Archive")
	waitFor(t, tt, "moved message to leave inbox list", func() bool { return !tt.HasText("Quarterly report") })
	waitText(t, tt, "Select a message to read")
	fake.mu.Lock()
	if len(fake.moveCalls) != 1 || fake.moveCalls[0].folder != "archive" || !fake.moveCalls[0].confirm {
		t.Errorf("move calls = %+v", fake.moveCalls)
	}
	fake.mu.Unlock()

	// Open another folder and read a message there.
	clickOK(t, tt, "Archive")
	waitText(t, tt, "Archived invoice")
	clickOK(t, tt, "Archived invoice")
	waitText(t, tt, "Invoice attached.")
	assertClean(t, tt)
}

func TestMailSearchAndClear(t *testing.T) {
	_, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)

	focusType(t, tt, "Search mail", "budget")
	clickOK(t, tt, "Search")
	waitText(t, tt, `Results for "budget"`)
	waitText(t, tt, "Budget review")
	waitFor(t, tt, "inbox rows hidden while searching", func() bool { return !tt.HasText("Quarterly report") })

	// Escape in the field clears the search and returns to the folder list.
	focusType(t, tt, "Search mail", "")
	if err := tt.Focus("Search mail"); err != nil {
		t.Fatalf("Focus search: %v", err)
	}
	tt.Key(0, ui.KeyEscape)
	waitText(t, tt, "Quarterly report")
	waitFor(t, tt, "search results header to go", func() bool { return !tt.HasText("Results for") })
	if got := fake.countCall("SearchMail"); got != 1 {
		t.Errorf("SearchMail calls = %d, want 1", got)
	}

	// No results.
	focusType(t, tt, "Search mail", "zzz-nothing")
	clickOK(t, tt, "Search")
	waitText(t, tt, "No messages match your search.")

	// Selecting a folder leaves search mode.
	clickOK(t, tt, "Sent")
	waitText(t, tt, "Re: Welcome aboard")
	waitFor(t, tt, "search mode ended", func() bool { return !tt.HasText("No messages match your search.") })
	assertClean(t, tt)
}

func TestComposeValidationDraftAndSend(t *testing.T) {
	_, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)

	clickOK(t, tt, "Compose")
	waitText(t, tt, "Message body")
	clickOK(t, tt, "Save draft")
	waitText(t, tt, "At least one recipient is required.")
	waitText(t, tt, "Subject is required.")
	waitText(t, tt, "Message body is required.")
	fake.mu.Lock()
	if len(fake.draftOpts) != 0 {
		t.Errorf("CreateDraft called with invalid form: %+v", fake.draftOpts)
	}
	fake.mu.Unlock()

	focusType(t, tt, "To recipients", "bob@example.com, carol@example.com")
	focusType(t, tt, "Draft subject", "Project update")
	focusType(t, tt, "Message body", "Hello team, here is the update.")
	clickOK(t, tt, "Save draft")
	waitText(t, tt, "Draft saved")
	waitFor(t, tt, "compose dialog closed", func() bool { return !tt.HasText("Message body") })
	fake.mu.Lock()
	if len(fake.draftOpts) != 1 {
		t.Fatalf("CreateDraft calls = %d, want 1", len(fake.draftOpts))
	}
	do := fake.draftOpts[0]
	fake.mu.Unlock()
	if do.To != "bob@example.com, carol@example.com" || do.Subject != "Project update" || do.Body != "Hello team, here is the update." {
		t.Errorf("CreateDraft opts = %+v", do)
	}

	// Save and send: must ask for confirmation, then hit the guardrail.
	clickOK(t, tt, "Compose")
	waitText(t, tt, "Message body")
	focusType(t, tt, "To recipients", "bob@example.com")
	focusType(t, tt, "Draft subject", "Blocked send")
	focusType(t, tt, "Message body", "This should not send.")
	clickOK(t, tt, "Save & Send...")
	waitText(t, tt, "Send this message?")
	fake.mu.Lock()
	if len(fake.sendCalls) != 0 {
		t.Errorf("SendDraft called before confirmation: %+v", fake.sendCalls)
	}
	fake.mu.Unlock()
	clickOK(t, tt, "Send now")
	waitText(t, tt, msgAllowSendDisabled)
	fake.mu.Lock()
	if len(fake.sendCalls) != 1 || !fake.sendCalls[0].confirm || !strings.HasPrefix(fake.sendCalls[0].id, "draft-") {
		t.Errorf("SendDraft call = %+v", fake.sendCalls)
	}
	for _, m := range fake.mails["sent"] {
		if m.Subject == "Blocked send" {
			t.Error("message was sent despite disabled guardrail")
		}
	}
	fake.mu.Unlock()
	clickOK(t, tt, "Cancel")
	waitText(t, tt, "Saved as draft; not sent")
	waitFor(t, tt, "send dialog closed", func() bool { return !tt.HasText("Send this message?") })

	// With sending allowed, confirmation sends the message.
	fake.setAllowSend(true)
	clickOK(t, tt, "Compose")
	waitText(t, tt, "Message body")
	focusType(t, tt, "To recipients", "bob@example.com")
	focusType(t, tt, "Draft subject", "Sent message")
	focusType(t, tt, "Message body", "Now it sends.")
	clickOK(t, tt, "Save & Send...")
	waitText(t, tt, "Send this message?")
	clickOK(t, tt, "Send now")
	waitText(t, tt, "Message sent")
	waitFor(t, tt, "send dialog closed after send", func() bool { return !tt.HasText("Send this message?") })
	fake.mu.Lock()
	found := false
	for _, m := range fake.mails["sent"] {
		if m.Subject == "Sent message" {
			found = true
		}
	}
	fake.mu.Unlock()
	if !found {
		t.Error("sent message not in fake Sent folder")
	}
	assertClean(t, tt)
}

func TestReplyFlow(t *testing.T) {
	_, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)
	clickOK(t, tt, "Quarterly report")
	waitText(t, tt, "Please find the quarterly report attached.")

	clickOK(t, tt, "Reply")
	waitText(t, tt, "Save reply")
	clickOK(t, tt, "Save reply")
	waitText(t, tt, "Reply body is required.")
	focusType(t, tt, "Reply body", "Thanks Grace, will review.")
	clickOK(t, tt, "Save reply")
	waitText(t, tt, "Reply saved as draft")
	waitFor(t, tt, "reply dialog closed", func() bool { return !tt.HasText("Reply body") })
	fake.mu.Lock()
	if len(fake.replyCalls) != 1 {
		t.Fatalf("ReplyMail calls = %d", len(fake.replyCalls))
	}
	rc := fake.replyCalls[0]
	fake.mu.Unlock()
	if rc.EntryID != "m1" || rc.ReplyAll || rc.Send || rc.Confirm || rc.Body != "Thanks Grace, will review." {
		t.Errorf("ReplyMail opts = %+v", rc)
	}

	clickOK(t, tt, "Reply all")
	waitText(t, tt, "Reply & Send...")
	focusType(t, tt, "Reply body", "Adding everyone.")
	clickOK(t, tt, "Reply & Send...")
	waitText(t, tt, "Send this message?")
	clickOK(t, tt, "Send now")
	waitText(t, tt, msgAllowSendDisabled)
	fake.mu.Lock()
	if len(fake.replyCalls) != 2 || !fake.replyCalls[1].ReplyAll || fake.replyCalls[1].Send {
		t.Errorf("reply calls = %+v", fake.replyCalls)
	}
	if len(fake.sendCalls) != 1 || !fake.sendCalls[0].confirm {
		t.Errorf("send calls = %+v", fake.sendCalls)
	}
	fake.mu.Unlock()
	assertClean(t, tt)
}

func TestCalendarEventsDetailRespondInvitesFreeSlotsNewEvent(t *testing.T) {
	_, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)
	clickOK(t, tt, "Calendar")
	waitText(t, tt, "Design review")
	waitText(t, tt, "Sprint planning")
	waitText(t, tt, "1:1 with Alan")

	fake.mu.Lock()
	evs := append([]outlook.Event(nil), fake.events...)
	fake.mu.Unlock()
	groups := outlook.GroupEventsByDay(evs, time.Local)
	if len(groups) == 0 {
		t.Fatal("fake fixture has no event groups")
	}
	waitText(t, tt, groups[0].Label)

	clickOK(t, tt, "Design review")
	waitText(t, tt, "Agenda for design review: walk through the new mail layout.")
	waitText(t, tt, "Room 4")
	waitText(t, tt, "Organizer: grace@example.com")
	waitText(t, tt, "Grace Hopper")

	clickOK(t, tt, "Accept")
	waitText(t, tt, `Send "Accept" for "Design review"?`)
	clickOK(t, tt, "Send response")
	waitText(t, tt, "Response sent: Accept")
	waitFor(t, tt, "detail shows accepted badge", func() bool { return tt.HasText("Accepted") })
	fake.mu.Lock()
	if len(fake.respondCalls) != 1 {
		t.Fatalf("RespondMeeting calls = %d", len(fake.respondCalls))
	}
	rc := fake.respondCalls[0]
	fake.mu.Unlock()
	if rc.EntryID != "e1" || rc.Response != "accept" || !rc.Confirm || !rc.SendResponse {
		t.Errorf("RespondMeeting opts = %+v", rc)
	}

	// Decline the same event after it reloads.
	clickOK(t, tt, "Decline")
	waitText(t, tt, `Send "Decline" for "Design review"?`)
	clickOK(t, tt, "Send response")
	waitText(t, tt, "Response sent: Decline")
	waitFor(t, tt, "detail shows declined badge", func() bool { return tt.HasText("Declined") })

	// Send invites for the selected event.
	clickOK(t, tt, "Send invites")
	waitText(t, tt, "Send invites now")
	clickOK(t, tt, "Send invites now")
	waitText(t, tt, "Invites sent")
	fake.mu.Lock()
	if len(fake.inviteCalls) != 1 || fake.inviteCalls[0].id != "e1" || !fake.inviteCalls[0].confirm {
		t.Errorf("SendEventInvites calls = %+v", fake.inviteCalls)
	}
	fake.mu.Unlock()

	// Free slots for just the user.
	clickOK(t, tt, "Find free slots")
	waitText(t, tt, formatSlotRange("2026-03-12T09:00:00Z", "2026-03-12T09:30:00Z"))
	fake.mu.Lock()
	if len(fake.freeCalls) != 1 || fake.freeCalls[0].DurationMinutes != 30 || fake.freeCalls[0].DaysAhead != 7 || fake.freeCalls[0].Limit != 10 {
		t.Errorf("FindFreeSlots calls = %+v", fake.freeCalls)
	}
	fake.mu.Unlock()

	// Free slots with attendees.
	focusType(t, tt, "Free slot attendees", "grace@example.com, alan@example.com")
	clickOK(t, tt, "Find free slots")
	waitText(t, tt, formatSlotRange("2026-03-13T13:00:00Z", "2026-03-13T13:30:00Z"))
	fake.mu.Lock()
	if len(fake.freeMultiCalls) != 1 {
		t.Fatalf("FindFreeSlotsMulti calls = %d", len(fake.freeMultiCalls))
	}
	mc := fake.freeMultiCalls[0]
	fake.mu.Unlock()
	if len(mc.Attendees) != 2 || mc.Attendees[0] != "grace@example.com" || mc.Attendees[1] != "alan@example.com" || mc.DurationMinutes != 30 || mc.DaysAhead != 7 {
		t.Errorf("FindFreeSlotsMulti opts = %+v", mc)
	}

	// Invalid duration is caught before calling the service.
	replaceText(t, tt, "Free slot duration", "abc")
	clickOK(t, tt, "Find free slots")
	waitText(t, tt, "Enter a duration in minutes greater than 0.")
	replaceText(t, tt, "Free slot duration", "30")

	// New event dialog validation.
	clickOK(t, tt, "New event")
	waitText(t, tt, "Create draft")
	clickOK(t, tt, "Create draft")
	waitText(t, tt, "Subject is required.")
	focusType(t, tt, "Event subject", "Team lunch")
	replaceText(t, tt, "Event start", "not-a-date")
	clickOK(t, tt, "Create draft")
	waitText(t, tt, "Start must be a valid RFC3339 date and time")
	fake.mu.Lock()
	if len(fake.createEventOpts) != 0 {
		t.Errorf("CreateEventDraft called with invalid start: %+v", fake.createEventOpts)
	}
	fake.mu.Unlock()
	start, end := defaultEventWindow(testNow)
	replaceText(t, tt, "Event start", start)
	replaceText(t, tt, "Event end", end)
	focusType(t, tt, "Event attendees", "alice@example.com, bob@example.com")
	clickOK(t, tt, "Create draft")
	waitText(t, tt, "Event draft created")
	fake.mu.Lock()
	if len(fake.createEventOpts) != 1 {
		t.Fatalf("CreateEventDraft calls = %d", len(fake.createEventOpts))
	}
	ce := fake.createEventOpts[0]
	fake.mu.Unlock()
	if ce.Subject != "Team lunch" || ce.Start != start || ce.End != end || len(ce.Attendees) != 2 || ce.Attendees[0] != "alice@example.com" {
		t.Errorf("CreateEventDraft opts = %+v", ce)
	}
	waitFor(t, tt, "new event appears in agenda", func() bool { return tt.HasText("Team lunch") })

	// Range switch reloads events.
	before := fake.countCall("ListEvents")
	clickOK(t, tt, "30 days")
	waitFor(t, tt, "ListEvents called again after range change", func() bool { return fake.countCall("ListEvents") > before })
	assertClean(t, tt)
}

func TestContactsSearchAndDetail(t *testing.T) {
	_, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)
	clickOK(t, tt, "Contacts")
	waitText(t, tt, "Search your contacts")

	focusType(t, tt, "Search contacts", "grace")
	clickOK(t, tt, "Search")
	waitText(t, tt, "Grace Hopper")
	waitText(t, tt, "grace@example.com")
	clickOK(t, tt, "Grace Hopper")
	waitText(t, tt, "Rear Admiral")
	waitText(t, tt, "US Navy")
	waitText(t, tt, "Compilers")
	if tt.HasText("Select a contact to see details") {
		t.Error("detail placeholder still shown after selecting a contact")
	}

	replaceText(t, tt, "Search contacts", "turing")
	clickOK(t, tt, "Search")
	waitText(t, tt, "Alan Turing")
	clickOK(t, tt, "Alan Turing")
	waitText(t, tt, "Cryptanalyst")
	waitText(t, tt, "Bletchley Park")

	replaceText(t, tt, "Search contacts", "zzz")
	clickOK(t, tt, "Search")
	waitText(t, tt, "No contacts found")

	fake.mu.Lock()
	if len(fake.contacts) != 3 {
		t.Errorf("contacts fixture changed")
	}
	fake.mu.Unlock()
	assertClean(t, tt)
}

func TestRulesListToggleDeleteCreate(t *testing.T) {
	_, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)
	clickOK(t, tt, "Rules")
	waitText(t, tt, "Newsletter filter")
	waitText(t, tt, "Flag from boss")
	waitText(t, tt, "Mute alerts")
	waitText(t, tt, "Sequence 1")

	// Toggle first rule (enabled -> disabled).
	clickOK(t, tt, "Disable")
	waitText(t, tt, "Rule disabled")
	fake.mu.Lock()
	if len(fake.toggleCalls) != 1 || fake.toggleCalls[0].id != "r1" || fake.toggleCalls[0].enabled || !fake.toggleCalls[0].confirm {
		t.Errorf("ToggleRule calls = %+v", fake.toggleCalls)
	}
	fake.mu.Unlock()

	// Delete first rule with confirmation.
	clickOK(t, tt, "Delete")
	waitText(t, tt, "Delete rule?")
	waitText(t, tt, `Delete "Newsletter filter"? This cannot be undone.`)
	clickOK(t, tt, "Delete rule")
	waitText(t, tt, "Rule deleted")
	waitFor(t, tt, "deleted rule gone from list", func() bool { return !tt.HasText("Newsletter filter") })
	fake.mu.Lock()
	if len(fake.deleteCalls) != 1 || fake.deleteCalls[0].id != "r1" || !fake.deleteCalls[0].confirm {
		t.Errorf("DeleteRule calls = %+v", fake.deleteCalls)
	}
	fake.mu.Unlock()

	// Create rule dialog validation.
	clickOK(t, tt, "New rule")
	waitText(t, tt, "Create rule")
	clickOK(t, tt, "Create rule")
	waitText(t, tt, "Rule name is required.")
	focusType(t, tt, "Rule name", "Mute alerts copy")
	replaceText(t, tt, "Rule sequence", "0")
	replaceText(t, tt, "Rule conditions JSON", "{bad json")
	clickOK(t, tt, "Create rule")
	waitText(t, tt, "Sequence must be a whole number from 1 to 100.")
	waitText(t, tt, "Conditions must be a valid JSON object.")
	fake.mu.Lock()
	if len(fake.createRuleCalls) != 0 {
		t.Errorf("CreateRule called with invalid form: %+v", fake.createRuleCalls)
	}
	fake.mu.Unlock()

	replaceText(t, tt, "Rule sequence", "4")
	replaceText(t, tt, "Rule conditions JSON", defaultRuleConditions)
	clickOK(t, tt, "Create rule")
	waitText(t, tt, "Rule created")
	fake.mu.Lock()
	if len(fake.createRuleCalls) != 1 {
		t.Fatalf("CreateRule calls = %d", len(fake.createRuleCalls))
	}
	cr := fake.createRuleCalls[0]
	fake.mu.Unlock()
	if cr.Name != "Mute alerts copy" || cr.Sequence != 4 || !cr.Confirm || cr.Conditions == nil || cr.Actions == nil {
		t.Errorf("CreateRule opts = %+v", cr)
	}
	waitText(t, tt, "Mute alerts copy")
	waitFor(t, tt, "new rule dialog closed", func() bool { return !tt.HasText("Create rule") })
	assertClean(t, tt)
}

func TestAccountInfoSignIn(t *testing.T) {
	_, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)
	clickOK(t, tt, "Account")
	waitText(t, tt, "Guardrails")
	waitText(t, tt, "0.1.0")
	waitText(t, tt, "darwin")
	waitText(t, tt, "AUTHENTICATED")
	waitText(t, tt, "Sending disabled")
	waitText(t, tt, "allow_send_direct")
	waitText(t, tt, msgAllowSendDisabled)
	waitText(t, tt, "send disabled unless allow_send is true in config.json")
	waitText(t, tt, "Sign in")

	clickOK(t, tt, "Sign in")
	waitText(t, tt, "Signed in as ada@example.com")
	waitFor(t, tt, "Login called", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return len(fake.loginCalls) == 1 && fake.loginCalls[0] == false
	})
	clickOK(t, tt, "Force sign in")
	waitFor(t, tt, "force Login called", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return len(fake.loginCalls) == 2 && fake.loginCalls[1] == true
	})

	statusCalls := fake.countCall("Status")
	if statusCalls < 2 {
		t.Errorf("status not reloaded after sign in: %d calls", statusCalls)
	}
	assertClean(t, tt)
}

func TestErrorBannerAndRetry(t *testing.T) {
	_, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)

	// Auth error maps to a sign-in prompt in the banner.
	fake.setFail("SearchMail", &outlook.Error{Code: outlook.CodeAuthRequired, Message: "session expired"})
	focusType(t, tt, "Search mail", "budget")
	clickOK(t, tt, "Search")
	waitText(t, tt, msgSignInRequired)
	if got := textCount(tt, msgSignInRequired); got < 2 {
		t.Errorf("expected banner + inline error, got %d occurrences", got)
	}
	// Banner offers a Sign in shortcut.
	clickOK(t, tt, "Dismiss")
	waitFor(t, tt, "banner dismissed", func() bool { return textCount(tt, msgSignInRequired) == 1 })

	// Retry succeeds once the failure is cleared.
	fake.setFail("SearchMail", nil)
	clickOK(t, tt, "Retry")
	waitText(t, tt, `Results for "budget"`)
	waitText(t, tt, "Budget review")

	// Transport errors get a friendly network message.
	fake.setFail("SearchMail", errors.New("connection refused"))
	replaceText(t, tt, "Search mail", "lunch")
	clickOK(t, tt, "Search")
	waitText(t, tt, "Couldn't reach Outlook: connection refused")

	// Invalid arguments are surfaced.
	fake.setFail("SearchMail", &outlook.Error{Code: outlook.CodeInvalidArgument, Message: "bad query"})
	clickOK(t, tt, "Search")
	waitText(t, tt, "Invalid input: bad query")
	assertClean(t, tt)
}

func TestFriendlyErrorMessages(t *testing.T) {
	if got := friendlyError(&outlook.Error{Code: outlook.CodeAllowSendOff, Message: "nope"}); got != msgAllowSendDisabled {
		t.Errorf("allow send mapping = %q", got)
	}
	if got := friendlyError(&outlook.Error{Code: outlook.CodeAuthRequired}); !strings.Contains(got, "Sign in") {
		t.Errorf("auth mapping = %q", got)
	}
	if got := friendlyError(&outlook.Error{Code: outlook.CodeAuthExpired}); !strings.Contains(got, "Sign in") {
		t.Errorf("auth expired mapping = %q", got)
	}
	if got := friendlyError(&outlook.Error{Code: outlook.CodeInvalidArgument, Message: "bad"}); !strings.Contains(got, "Invalid input: bad") {
		t.Errorf("invalid mapping = %q", got)
	}
	if got := friendlyError(&outlook.Error{Code: outlook.CodeLoginFailed, Message: "no token"}); !strings.Contains(got, "Sign in failed: no token") {
		t.Errorf("login mapping = %q", got)
	}
	if got := friendlyError(context.DeadlineExceeded); !strings.Contains(got, "timed out") {
		t.Errorf("timeout mapping = %q", got)
	}
	if got := friendlyError(errors.New("boom")); !strings.Contains(got, "Couldn't reach Outlook") {
		t.Errorf("transport mapping = %q", got)
	}
}

func TestSmallWindowSmoke(t *testing.T) {
	_, _, tt := startApp(t, testOptions(), 900, 600)
	waitInbox(t, tt)

	assertVisible := func(label string) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Errorf("%q not found at 900x600\ntexts: %q", label, tt.Texts())
			return
		}
		if r.W <= 0 || r.H <= 0 || r.X < -1 || r.Y < -1 || r.X+r.W > 901 || r.Y+r.H > 601 {
			t.Errorf("%q bounds out of window: %+v", label, r)
		}
	}
	for _, label := range []string{"Mail", "Calendar", "Contacts", "Rules", "Account", "Compose", "Refresh", "Search mail", "Inbox"} {
		assertVisible(label)
	}

	clickOK(t, tt, "Calendar")
	waitText(t, tt, "Design review")
	for _, label := range []string{"7 days", "30 days", "New event", "Find free slots", "Find free slots"} {
		assertVisible(label)
	}
	clickOK(t, tt, "Design review")
	waitText(t, tt, "Agenda for design review")
	for _, label := range []string{"Accept", "Tentative", "Decline", "Send invites"} {
		assertVisible(label)
	}

	clickOK(t, tt, "Contacts")
	waitText(t, tt, "Search your contacts")
	assertVisible("Search contacts")
	assertVisible("Search")

	clickOK(t, tt, "Rules")
	waitText(t, tt, "Newsletter filter")
	assertVisible("New rule")
	assertVisible("Disable")

	clickOK(t, tt, "Account")
	waitText(t, tt, "Sending disabled")
	assertVisible("Sign in")
	assertVisible("Force sign in")

	assertClean(t, tt)
}

func TestIdleFrameBudget(t *testing.T) {
	_, _, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)
	clickOK(t, tt, "Quarterly report")
	waitText(t, tt, "Please find the quarterly report attached.")
	// Let any settling (toasts, scroll into view) finish.
	tt.Advance(100 * time.Millisecond)
	waitFor(t, tt, "no pending frame", func() bool { return !tt.FrameRequested() && !tt.Animating() })
	before := tt.Stats()
	tt.Frame()
	tt.Frame()
	after := tt.Stats()
	if after.Made != before.Made {
		t.Errorf("idle frames made %d nodes", after.Made-before.Made)
	}
	if after.Shaped != before.Shaped {
		t.Errorf("idle frames shaped %d texts", after.Shaped-before.Shaped)
	}
	if after.Frames != before.Frames {
		t.Errorf("idle frames painted/layed out %d times", after.Frames-before.Frames)
	}
	if tt.Untracked() != nil && len(tt.Untracked()) > 0 {
		t.Errorf("untracked reads: %v", tt.Untracked())
	}
	if len(tt.DisposedMemos()) > 0 {
		t.Errorf("disposed memos: %v", tt.DisposedMemos())
	}
}

func TestLazyScreenLoading(t *testing.T) {
	_, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)
	for _, method := range []string{"ListEvents", "ListRules", "Health", "Guardrails", "SearchContacts", "SearchMail"} {
		if fake.hasCall(method) {
			t.Errorf("%s called before its screen was visited", method)
		}
	}
	clickOK(t, tt, "Rules")
	waitText(t, tt, "Newsletter filter")
	if !fake.hasCall("ListRules") {
		t.Error("ListRules not called on Rules visit")
	}
	clickOK(t, tt, "Account")
	waitText(t, tt, "Sending disabled")
	if !fake.hasCall("Health") || !fake.hasCall("Guardrails") {
		t.Errorf("account calls missing: %v", fake.calls)
	}
	assertClean(t, tt)
}

func TestNilNowOption(t *testing.T) {
	fake := newFake()
	app := New(fake, Options{})
	tt := ui.NewTester(app.View, 1200, 800)
	t.Cleanup(tt.Close)
	waitInbox(t, tt)
	clickOK(t, tt, "Compose")
	waitText(t, tt, "Message body")
	assertClean(t, tt)
}

func TestStaleListResponseIgnored(t *testing.T) {
	_, fake, tt := startApp(t, testOptions(), 1200, 800)
	waitInbox(t, tt)

	entered, finished, release := fake.blockOnce("ListMail:archive")
	clickOK(t, tt, "Archive")
	waitFor(t, tt, "Archive ListMail to start", func() bool {
		select {
		case <-entered:
			return true
		default:
			return false
		}
	})

	// Switch to Sent while the Archive request is still in flight.
	clickOK(t, tt, "Sent")
	waitText(t, tt, "Re: Welcome aboard")
	waitText(t, tt, "1 message")

	// Let the stale Archive reply arrive; it must be discarded.
	release()
	waitFor(t, tt, "Archive reply to finish", func() bool {
		select {
		case <-finished:
			return true
		default:
			return false
		}
	})
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	if !tt.HasText("Re: Welcome aboard") {
		t.Error("Sent list lost after stale reply")
	}
	if tt.HasText("Archived invoice") {
		t.Error("stale Archive reply overwrote the Sent list")
	}
	assertClean(t, tt)
}
