package appui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"goutlook/internal/outlook"
)

type mailState struct {
	folders        *ui.Signal[[]outlook.Folder]
	foldersLoading *ui.Signal[bool]
	foldersErr     *ui.Signal[string]
	foldersLoaded  *ui.Signal[bool]
	foldersGen     int

	selectedFolder  *ui.Signal[string]
	messages        *ui.Signal[[]outlook.MailSummary]
	messagesLoading *ui.Signal[bool]
	messagesErr     *ui.Signal[string]
	messagesTrunc   *ui.Signal[bool]
	messagesFolder  *ui.Signal[string]
	messagesLoaded  *ui.Signal[bool]
	messagesGen     int

	query           *ui.Signal[string]
	searchActive    *ui.Signal[bool]
	searchLoading   *ui.Signal[bool]
	searchErr       *ui.Signal[string]
	searchQuery     *ui.Signal[string]
	searchResults   *ui.Signal[[]outlook.MailSummary]
	searchTruncated *ui.Signal[bool]
	searchGen       int

	selectedMailID *ui.Signal[string]
	selectedMail   *ui.Signal[outlook.Mail]
	mailLoading    *ui.Signal[bool]
	mailErr        *ui.Signal[string]
	mailLoaded     *ui.Signal[bool]
	mailGen        int
	flagged        *ui.Signal[bool]
	flagMap        map[string]bool

	markBusy *ui.Signal[bool]
	markErr  *ui.Signal[string]
	markGen  int
	flagBusy *ui.Signal[bool]
	flagErr  *ui.Signal[string]
	flagGen  int

	composeOpen       *ui.Signal[bool]
	composeTo         *ui.Signal[string]
	composeCc         *ui.Signal[string]
	composeBcc        *ui.Signal[string]
	composeSubject    *ui.Signal[string]
	composeBody       *ui.Signal[string]
	composeToErr      *ui.Signal[string]
	composeSubjectErr *ui.Signal[string]
	composeBodyErr    *ui.Signal[string]
	composeFormErr    *ui.Signal[string]
	composeBusy       *ui.Signal[bool]
	composeGen        int

	sendOpen    *ui.Signal[bool]
	sendID      *ui.Signal[string]
	sendTo      *ui.Signal[string]
	sendSubject *ui.Signal[string]
	sendErr     *ui.Signal[string]
	sendBusy    *ui.Signal[bool]
	sendGen     int

	replyOpen    *ui.Signal[bool]
	replyAll     *ui.Signal[bool]
	replyID      *ui.Signal[string]
	replySubject *ui.Signal[string]
	replyBody    *ui.Signal[string]
	replyBodyErr *ui.Signal[string]
	replyFormErr *ui.Signal[string]
	replyBusy    *ui.Signal[bool]
	replyGen     int

	moveOpen    *ui.Signal[bool]
	moveTarget  *ui.Signal[string]
	moveFolders *ui.Signal[[]outlook.Folder]
	moveErr     *ui.Signal[string]
	moveBusy    *ui.Signal[bool]
	moveGen     int
}

func newMailState() *mailState {
	return &mailState{
		folders:        newSliceSignal[outlook.Folder](),
		foldersLoading: ui.NewSignal(false),
		foldersErr:     ui.NewSignal(""),
		foldersLoaded:  ui.NewSignal(false),

		selectedFolder:  ui.NewSignal(""),
		messages:        newSliceSignal[outlook.MailSummary](),
		messagesLoading: ui.NewSignal(false),
		messagesErr:     ui.NewSignal(""),
		messagesTrunc:   ui.NewSignal(false),
		messagesFolder:  ui.NewSignal(""),
		messagesLoaded:  ui.NewSignal(false),

		query:           ui.NewSignal(""),
		searchActive:    ui.NewSignal(false),
		searchLoading:   ui.NewSignal(false),
		searchErr:       ui.NewSignal(""),
		searchQuery:     ui.NewSignal(""),
		searchResults:   newSliceSignal[outlook.MailSummary](),
		searchTruncated: ui.NewSignal(false),

		selectedMailID: ui.NewSignal(""),
		selectedMail:   ui.NewSignalFunc(outlook.Mail{}, nil),
		mailLoading:    ui.NewSignal(false),
		mailErr:        ui.NewSignal(""),
		mailLoaded:     ui.NewSignal(false),
		flagged:        ui.NewSignal(false),
		flagMap:        map[string]bool{},

		markBusy: ui.NewSignal(false),
		markErr:  ui.NewSignal(""),
		flagBusy: ui.NewSignal(false),
		flagErr:  ui.NewSignal(""),

		composeOpen:       ui.NewSignal(false),
		composeTo:         ui.NewSignal(""),
		composeCc:         ui.NewSignal(""),
		composeBcc:        ui.NewSignal(""),
		composeSubject:    ui.NewSignal(""),
		composeBody:       ui.NewSignal(""),
		composeToErr:      ui.NewSignal(""),
		composeSubjectErr: ui.NewSignal(""),
		composeBodyErr:    ui.NewSignal(""),
		composeFormErr:    ui.NewSignal(""),
		composeBusy:       ui.NewSignal(false),

		sendOpen:    ui.NewSignal(false),
		sendID:      ui.NewSignal(""),
		sendTo:      ui.NewSignal(""),
		sendSubject: ui.NewSignal(""),
		sendErr:     ui.NewSignal(""),
		sendBusy:    ui.NewSignal(false),

		replyOpen:    ui.NewSignal(false),
		replyAll:     ui.NewSignal(false),
		replyID:      ui.NewSignal(""),
		replySubject: ui.NewSignal(""),
		replyBody:    ui.NewSignal(""),
		replyBodyErr: ui.NewSignal(""),
		replyFormErr: ui.NewSignal(""),
		replyBusy:    ui.NewSignal(false),

		moveOpen:    ui.NewSignal(false),
		moveTarget:  ui.NewSignal(""),
		moveFolders: newSliceSignal[outlook.Folder](),
		moveErr:     ui.NewSignal(""),
		moveBusy:    ui.NewSignal(false),
	}
}

// ---------- Loading ----------

func (a *App) loadFolders(c *ui.Context) {
	m := a.mail
	a.load(c, &m.foldersGen, m.foldersLoading, m.foldersErr,
		func() ([]outlook.Folder, error) { return a.svc.ListFolders(context.Background(), 6) },
		func(fs []outlook.Folder) {
			if fs == nil {
				fs = []outlook.Folder{}
			}
			m.folders.Set(fs)
			m.foldersLoaded.Set(true)
			cur := m.selectedFolder.Peek()
			found := false
			for _, f := range fs {
				if f.ID == cur {
					found = true
					break
				}
			}
			if !found {
				def := ""
				for _, f := range fs {
					if strings.EqualFold(f.Name, "Inbox") || strings.EqualFold(f.ID, "inbox") {
						def = f.ID
						break
					}
				}
				if def == "" && len(fs) > 0 {
					def = fs[0].ID
				}
				if def != "" {
					m.selectedFolder.Set(def)
					a.clearMailSelection()
					a.loadMailList(c, def)
				} else {
					m.messages.Set(nil)
					m.messagesFolder.Set("")
				}
			} else if m.messagesFolder.Peek() == "" && !m.searchActive.Peek() {
				// A retry after the folder list failed before the first load.
				a.loadMailList(c, cur)
			}
			a.boardOnFoldersLoaded(c)
		},
	)
}

func (a *App) loadMailList(c *ui.Context, folderID string) {
	if folderID == "" {
		return
	}
	m := a.mail
	a.load(c, &m.messagesGen, m.messagesLoading, m.messagesErr,
		func() (outlook.MailList, error) {
			return outlook.ListAllMail(context.Background(), a.svc, outlook.ListMailOptions{Folder: folderID})
		},
		func(res outlook.MailList) {
			items := res.Items
			if items == nil {
				items = []outlook.MailSummary{}
			}
			m.messages.Set(items)
			m.messagesTrunc.Set(res.Truncated)
			m.messagesFolder.Set(folderID)
			m.messagesLoaded.Set(true)
		},
	)
}

func (a *App) selectFolder(c *ui.Context, folderID string) {
	m := a.mail
	if m.searchActive.Peek() || m.query.Peek() != "" {
		a.clearMailSearch()
	}
	m.selectedFolder.Set(folderID)
	a.clearMailSelection()
	m.messagesLoading.Set(true)
	m.messagesErr.Set("")
	m.messages.Set([]outlook.MailSummary{})
	m.messagesLoaded.Set(false)
	a.loadMailList(c, folderID)
}

func (a *App) searchMail(c *ui.Context) {
	m := a.mail
	q := strings.TrimSpace(m.query.Peek())
	if q == "" {
		a.clearMailSearch()
		return
	}
	a.clearBanner()
	m.searchActive.Set(true)
	m.searchQuery.Set(q)
	m.searchResults.Set([]outlook.MailSummary{})
	m.searchErr.Set("")
	m.searchTruncated.Set(false)
	m.searchLoading.Set(true)
	a.load(c, &m.searchGen, m.searchLoading, m.searchErr,
		func() (outlook.SearchResult, error) {
			return outlook.SearchAllMail(context.Background(), a.svc, outlook.SearchMailOptions{Query: q})
		},
		func(res outlook.SearchResult) {
			if m.searchQuery.Peek() != q {
				return
			}
			items := res.Items
			if items == nil {
				items = []outlook.MailSummary{}
			}
			m.searchResults.Set(items)
			m.searchTruncated.Set(res.Truncated)
		},
	)
}

// clearMailSearch leaves search mode and shows the selected folder again.
func (a *App) clearMailSearch() {
	m := a.mail
	m.searchGen++
	m.searchActive.Set(false)
	m.searchLoading.Set(false)
	m.searchErr.Set("")
	m.searchResults.Set([]outlook.MailSummary{})
	m.searchQuery.Set("")
	if m.query.Peek() != "" {
		m.query.Set("")
	}
}

func (a *App) clearMailSelection() {
	m := a.mail
	m.mailGen++
	m.selectedMailID.Set("")
	m.selectedMail.Set(outlook.Mail{})
	m.mailLoaded.Set(false)
	m.mailLoading.Set(false)
	m.mailErr.Set("")
	m.flagged.Set(false)
}

func (a *App) selectMail(c *ui.Context, entryID string) {
	m := a.mail
	m.selectedMailID.Set(entryID)
	m.mailLoaded.Set(false)
	m.mailErr.Set("")
	m.flagged.Set(m.flagMap[entryID])
	a.readMail(c, entryID)
}

func (a *App) readMail(c *ui.Context, entryID string) {
	m := a.mail
	a.load(c, &m.mailGen, m.mailLoading, m.mailErr,
		func() (outlook.Mail, error) {
			return a.svc.ReadMail(context.Background(), outlook.ReadMailOptions{EntryID: entryID, Attachments: "metadata"})
		},
		func(msg outlook.Mail) {
			if m.selectedMailID.Peek() != entryID {
				return
			}
			m.selectedMail.Set(msg)
			m.mailLoaded.Set(true)
			m.flagged.Set(m.flagMap[msg.EntryID])
		},
	)
}

// ---------- Actions ----------

func (a *App) toggleMarkRead(c *ui.Context) {
	m := a.mail
	msg := m.selectedMail.Peek()
	if msg.EntryID == "" || !m.mailLoaded.Peek() {
		return
	}
	id := msg.EntryID
	unread := msg.IsRead // read -> mark unread; unread -> mark read
	a.clearBanner()
	a.load(c, &m.markGen, m.markBusy, m.markErr,
		func() (bool, error) {
			return unread, a.svc.MarkRead(context.Background(), id, unread, true)
		},
		func(_ bool) {
			a.applyReadState(id, !unread)
			a.loadFolders(c)
			a.loadProfile(c)
			if unread {
				c.Toast("Marked as unread")
			} else {
				c.Toast("Marked as read")
			}
		},
	)
}

func (a *App) applyReadState(id string, read bool) {
	m := a.mail
	m.messages.Update(func(items []outlook.MailSummary) []outlook.MailSummary {
		out := slices.Clone(items)
		for i := range out {
			if out[i].EntryID == id {
				out[i].IsRead = read
			}
		}
		return out
	})
	m.searchResults.Update(func(items []outlook.MailSummary) []outlook.MailSummary {
		out := slices.Clone(items)
		for i := range out {
			if out[i].EntryID == id {
				out[i].IsRead = read
			}
		}
		return out
	})
	if m.selectedMail.Peek().EntryID == id {
		m.selectedMail.Update(func(msg outlook.Mail) outlook.Mail {
			msg.IsRead = read
			return msg
		})
	}
}

func (a *App) toggleFlag(c *ui.Context) {
	m := a.mail
	msg := m.selectedMail.Peek()
	if msg.EntryID == "" || !m.mailLoaded.Peek() {
		return
	}
	id := msg.EntryID
	on := !m.flagged.Peek()
	status := "notFlagged"
	if on {
		status = "flagged"
	}
	a.clearBanner()
	a.load(c, &m.flagGen, m.flagBusy, m.flagErr,
		func() (bool, error) {
			return on, a.svc.FlagMail(context.Background(), id, status, true)
		},
		func(v bool) {
			m.flagMap[id] = v
			m.flagged.Set(v)
			if v {
				c.Toast("Message flagged")
			} else {
				c.Toast("Flag removed")
			}
		},
	)
}

func (a *App) openMoveDialog() {
	m := a.mail
	if m.selectedMail.Peek().EntryID == "" || !m.mailLoaded.Peek() {
		return
	}
	cur := m.selectedFolder.Peek()
	list := make([]outlook.Folder, 0, len(m.folders.Peek()))
	for _, f := range m.folders.Peek() {
		if !m.searchActive.Peek() && f.ID == cur {
			continue
		}
		list = append(list, f)
	}
	m.moveFolders.Set(list)
	m.moveTarget.Set("")
	m.moveErr.Set("")
	m.moveOpen.Set(true)
}

func (a *App) confirmMove(c *ui.Context) {
	m := a.mail
	id := m.selectedMail.Peek().EntryID
	target := m.moveTarget.Peek()
	if id == "" || target == "" {
		return
	}
	a.clearBanner()
	a.load(c, &m.moveGen, m.moveBusy, m.moveErr,
		func() (string, error) {
			return target, a.svc.MoveMail(context.Background(), id, target, true)
		},
		func(dst string) {
			m.moveOpen.Set(false)
			m.moveTarget.Set("")
			a.clearMailSelection()
			c.Toast("Moved to " + folderNameByID(m.folders.Peek(), dst))
			a.loadFolders(c)
			a.loadProfile(c)
			if m.searchActive.Peek() {
				a.searchMail(c)
			} else if f := m.selectedFolder.Peek(); f != "" {
				a.loadMailList(c, f)
			}
		},
	)
}

func (a *App) openCompose() {
	m := a.mail
	m.composeTo.Set("")
	m.composeCc.Set("")
	m.composeBcc.Set("")
	m.composeSubject.Set("")
	m.composeBody.Set("")
	m.composeToErr.Set("")
	m.composeSubjectErr.Set("")
	m.composeBodyErr.Set("")
	m.composeFormErr.Set("")
	m.composeOpen.Set(true)
}

func (a *App) resetComposeFields() {
	m := a.mail
	m.composeTo.Set("")
	m.composeCc.Set("")
	m.composeBcc.Set("")
	m.composeSubject.Set("")
	m.composeBody.Set("")
	m.composeToErr.Set("")
	m.composeSubjectErr.Set("")
	m.composeBodyErr.Set("")
	m.composeFormErr.Set("")
}

func (a *App) validateComposeFields() (outlook.CreateDraftOptions, bool) {
	m := a.mail
	opts := outlook.CreateDraftOptions{
		To:      m.composeTo.Peek(),
		Cc:      m.composeCc.Peek(),
		Bcc:     m.composeBcc.Peek(),
		Subject: m.composeSubject.Peek(),
		Body:    m.composeBody.Peek(),
	}
	err := outlook.ValidateDraft(opts)
	toErr, subjErr, bodyErr, formErr := "", "", "", ""
	if len(outlook.SplitRecipients(opts.To)) == 0 {
		toErr = "At least one recipient is required."
	}
	if strings.TrimSpace(opts.Subject) == "" {
		subjErr = "Subject is required."
	}
	if strings.TrimSpace(opts.Body) == "" {
		bodyErr = "Message body is required."
	}
	if err != nil && toErr == "" && subjErr == "" && bodyErr == "" {
		formErr = friendlyError(err)
	}
	m.composeToErr.Set(toErr)
	m.composeSubjectErr.Set(subjErr)
	m.composeBodyErr.Set(bodyErr)
	m.composeFormErr.Set(formErr)
	return opts, err == nil && toErr == "" && subjErr == "" && bodyErr == ""
}

func (a *App) submitCompose(c *ui.Context, sendAfter bool) {
	m := a.mail
	opts, ok := a.validateComposeFields()
	if !ok {
		return
	}
	a.clearBanner()
	a.load(c, &m.composeGen, m.composeBusy, m.composeFormErr,
		func() (outlook.DraftResult, error) {
			return a.svc.CreateDraft(context.Background(), opts)
		},
		func(res outlook.DraftResult) {
			m.composeOpen.Set(false)
			a.resetComposeFields()
			if sendAfter {
				m.sendID.Set(res.EntryID)
				m.sendTo.Set(opts.To)
				m.sendSubject.Set(opts.Subject)
				m.sendErr.Set("")
				m.sendOpen.Set(true)
				return
			}
			c.Toast("Draft saved")
			a.afterDraftChange(c)
		},
	)
}

func (a *App) confirmSend(c *ui.Context) {
	m := a.mail
	id := m.sendID.Peek()
	if id == "" {
		return
	}
	a.clearBanner()
	a.load(c, &m.sendGen, m.sendBusy, m.sendErr,
		func() (string, error) {
			return id, a.svc.SendDraft(context.Background(), id, true)
		},
		func(_ string) {
			m.sendOpen.Set(false)
			m.sendID.Set("")
			c.Toast("Message sent")
			a.afterDraftChange(c)
		},
	)
}

func (a *App) cancelSend(c *ui.Context) {
	m := a.mail
	m.sendOpen.Set(false)
	m.sendID.Set("")
	m.sendErr.Set("")
	c.Toast("Saved as draft; not sent")
}

func (a *App) afterDraftChange(c *ui.Context) {
	m := a.mail
	a.loadFolders(c)
	a.loadProfile(c)
	if m.searchActive.Peek() {
		return
	}
	if f := m.selectedFolder.Peek(); isDraftsFolder(m.folders.Peek(), f) {
		a.loadMailList(c, f)
	}
}

func (a *App) openReply(all bool) {
	m := a.mail
	msg := m.selectedMail.Peek()
	if msg.EntryID == "" || !m.mailLoaded.Peek() {
		return
	}
	subject := msg.Subject
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(subject)), "re:") {
		subject = "Re: " + subject
	}
	m.replyAll.Set(all)
	m.replyID.Set(msg.EntryID)
	m.replySubject.Set(subject)
	m.replyBody.Set("")
	m.replyBodyErr.Set("")
	m.replyFormErr.Set("")
	m.replyOpen.Set(true)
}

func (a *App) submitReply(c *ui.Context, sendAfter bool) {
	m := a.mail
	body := m.replyBody.Peek()
	if strings.TrimSpace(body) == "" {
		m.replyBodyErr.Set("Reply body is required.")
		return
	}
	m.replyBodyErr.Set("")
	m.replyFormErr.Set("")
	id := m.replyID.Peek()
	all := m.replyAll.Peek()
	to := m.selectedMail.Peek().SenderAddress
	if to == "" {
		to = m.selectedMail.Peek().SenderName
	}
	subject := m.replySubject.Peek()
	a.clearBanner()
	a.load(c, &m.replyGen, m.replyBusy, m.replyFormErr,
		func() (outlook.ReplyResult, error) {
			return a.svc.ReplyMail(context.Background(), outlook.ReplyMailOptions{
				EntryID:  id,
				Body:     body,
				ReplyAll: all,
				Send:     false,
				Confirm:  false,
			})
		},
		func(res outlook.ReplyResult) {
			m.replyOpen.Set(false)
			if sendAfter {
				m.sendID.Set(res.EntryID)
				m.sendTo.Set(to)
				m.sendSubject.Set(subject)
				m.sendErr.Set("")
				m.sendOpen.Set(true)
				return
			}
			c.Toast("Reply saved as draft")
			a.afterDraftChange(c)
		},
	)
}

func (a *App) downloadAttachment(c *ui.Context, entryID string, index int, name string) {
	dest := downloadDir()
	go func() {
		dl, err := a.svc.DownloadAttachment(context.Background(), entryID, index, dest)
		c.Post(func() {
			if err != nil {
				a.reportError(c, err)
				return
			}
			path := dl.Path
			if path == "" {
				path = filepath.Join(dest, name)
			}
			c.AddToast(ui.Toast{Title: "Attachment downloaded", Description: path})
		})
	}()
}

func downloadDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "Downloads", "goutlook")
	}
	return filepath.Join(os.TempDir(), "goutlook")
}

// ---------- Mail view ----------

func (a *App) mailView() {
	ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
		a.folderSidebar()
		a.messageListPane()
		a.readingPane()
	})
}

func (a *App) folderSidebar() {
	m := a.mail
	ui.Column().Style(stSidebar).Children(func() {
		ui.Column().Style(s.Padding(10, 10, 6, 10), s.Gap(8)).Children(func() {
			ui.PrimaryButton("Compose").Style(s.Width(s.Fill)).OnClick(func() { a.openCompose() })
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(4, 12, 4, 12)).Children(func() {
			ui.Text("FOLDERS").Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.LetterSpacing(0.6), s.Grow(1))
			ui.Show(m.foldersLoading, func() {
				ui.Spinner().Style(s.Width(12), s.Height(12)).Label("Loading folders")
			})
		})
		ui.Show(func() bool { return m.foldersErr.Get() != "" }, func() {
			ui.Column().Style(s.Padding(4, 10), s.Gap(6)).Children(func() {
				ui.Text(m.foldersErr).Style(stFieldErr)
				ui.Button("Retry").Style(stBtnCompact).OnClick(func() {
					a.clearBanner()
					a.loadFolders(ui.Current())
				})
			})
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(6, 8, 10, 8)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.For(m.folders, func(f outlook.Folder) string { return f.ID }, func(f outlook.Folder) {
					a.folderRow(f)
				})
				ui.Show(func() bool {
					return !m.foldersLoading.Get() && m.foldersErr.Get() == "" && m.foldersLoaded.Get() && len(m.folders.Get()) == 0
				}, func() {
					ui.Text("No folders found.").Style(stSmall)
				})
			})
		})
	})
}

func (a *App) folderRow(f outlook.Folder) {
	m := a.mail
	sel := func() bool { return m.selectedFolder.Get() == f.ID && !m.searchActive.Get() }
	padLeft := float32(8)
	if f.ParentID != "" {
		padLeft = 22
	}
	ui.Row().Style(
		stFolderRow,
		s.Padding(6, 8, 6, padLeft),
		s.When(sel,
			s.Background(s.Palette.Accent.Alpha(0.13)),
			s.Hover(s.Background(s.Palette.Accent.Alpha(0.18))),
		),
	).Focusable().Role(ui.RoleButton).Label(f.Name).OnClick(func() {
		a.selectFolder(ui.Current(), f.ID)
	}).Children(func() {
		ui.Icon(folderIcon(f.Name)).Style(
			s.Width(15), s.Height(15), s.NoShrink(true),
			s.TextColor(s.Palette.TextMuted),
			s.When(sel, s.TextColor(s.Palette.Accent)),
		)
		ui.Text(f.Name).Style(
			s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontWeight(s.Medium),
			s.When(sel, s.TextColor(s.Palette.Accent)),
		)
		if f.UnreadCount > 0 {
			ui.Badge(fmt.Sprint(f.UnreadCount)).Style(
				s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText),
			)
		}
		if f.TotalCount > 0 {
			ui.Text(fmt.Sprint(f.TotalCount)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		}
	})
}

func (a *App) messageListPane() {
	m := a.mail
	ui.Column().Style(stListPane).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Padding(8, 10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.SearchField(m.query).Placeholder("Search mail").
				OnSubmit(func() { a.searchMail(ui.Current()) }).
				Label("Search mail").Style(s.Grow(1), s.MinWidth(0))
			ui.Button("Search").Style(stBtnCompact).OnClick(func() { a.searchMail(ui.Current()) })
		})
		ui.Row().Style(stPaneHeader, s.Padding(8, 12)).Children(func() {
			ui.Dynamic(func() {
				if m.searchActive.Get() {
					q := m.searchQuery.Get()
					n := len(m.searchResults.Get())
					ui.Column().Style(s.Gap(0), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text(fmt.Sprintf("Results for \"%s\"", q)).Style(stPaneTitle)
						ui.Text(messageCountLabel(n)).Style(stSmall)
					})
					return
				}
				name := folderNameByID(m.folders.Get(), m.selectedFolder.Get())
				n := len(m.messages.Get())
				ui.Column().Style(s.Gap(0), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(name).Style(stPaneTitle)
					ui.Text(messageCountLabel(n)).Style(stSmall)
				})
			})
			ui.Dynamic(func() {
				if m.searchActive.Get() {
					if m.searchLoading.Get() {
						ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Searching")
					}
					return
				}
				if m.messagesLoading.Get() {
					ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Loading messages")
				}
			})
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(6, 8, 10, 8)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Show(m.searchActive, func() {
					ui.Show(func() bool { return m.searchErr.Get() != "" }, func() {
						a.inlineErrorBox(m.searchErr, func() {
							a.clearBanner()
							a.searchMail(ui.Current())
						})
					})
					ui.Show(func() bool {
						return m.searchErr.Get() == "" && !m.searchLoading.Get() && len(m.searchResults.Get()) == 0 && m.searchQuery.Get() != ""
					}, func() {
						ui.Column().Style(stEmpty).Children(func() {
							ui.Icon(icMail).Style(s.Width(28), s.Height(28), s.TextColor(s.Palette.TextMuted))
							ui.Text("No messages match your search.").Style(stEmptyTitle)
						})
					})
					ui.For(m.searchResults, func(msg outlook.MailSummary) string { return msg.EntryID }, func(msg outlook.MailSummary) {
						a.messageRow(msg)
					})
				}, func() {
					ui.Show(func() bool { return m.messagesErr.Get() != "" }, func() {
						a.inlineErrorBox(m.messagesErr, func() {
							a.clearBanner()
							if f := m.selectedFolder.Peek(); f != "" {
								a.loadMailList(ui.Current(), f)
							}
						})
					})
					ui.Show(func() bool {
						return m.messagesErr.Get() == "" && !m.messagesLoading.Get() && len(m.messages.Get()) == 0
					}, func() {
						ui.Column().Style(stEmpty).Children(func() {
							ui.Icon(icFolder).Style(s.Width(28), s.Height(28), s.TextColor(s.Palette.TextMuted))
							ui.Text("This folder is empty.").Style(stEmptyTitle)
						})
					})
					ui.For(m.messages, func(msg outlook.MailSummary) string { return msg.EntryID }, func(msg outlook.MailSummary) {
						a.messageRow(msg)
					})
				})
			})
		})
	})
}

func (a *App) messageRow(msg outlook.MailSummary) {
	m := a.mail
	selected := func() bool { return m.selectedMailID.Get() == msg.EntryID }
	w := unreadWeight(msg.IsRead)
	ui.Row().Style(
		stMsgRow,
		s.When(selected,
			s.Background(s.Palette.Accent.Alpha(0.13)),
			s.Hover(s.Background(s.Palette.Accent.Alpha(0.18))),
		),
	).Focusable().Role(ui.RoleButton).OnClick(func() {
		a.selectMail(ui.Current(), msg.EntryID)
	}).Children(func() {
		ui.Box().Style(s.Width(10), s.Height(18), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			if !msg.IsRead {
				ui.Box().Style(stUnreadDot)
			}
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(senderDisplay(msg)).Style(
					s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12),
					s.FontWeight(w), s.TextColor(s.Palette.Text),
				)
				if msg.Importance == "high" {
					ui.Text("!").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger), s.NoShrink(true)).Tooltip("High importance")
				}
				if msg.HasAttachments {
					ui.Icon(icPaperclip).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				}
				ui.Text(formatMailTime(msg.ReceivedTime)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			})
			ui.Text(func() string {
				if strings.TrimSpace(msg.Subject) == "" {
					return "(no subject)"
				}
				return msg.Subject
			}).Style(
				s.FontSize(12), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
				s.FontWeight(w), s.TextColor(s.Palette.Text),
			)
		})
	})
}

func (a *App) readingPane() {
	m := a.mail
	ui.Column().Style(stDetail).Children(func() {
		ui.Show(func() bool { return m.selectedMailID.Get() == "" }, func() {
			ui.Column().Style(stEmpty).Children(func() {
				ui.Icon(icMail).Style(s.Width(34), s.Height(34), s.TextColor(s.Palette.TextMuted))
				ui.Text("Select a message to read").Style(stEmptyTitle)
				ui.Text("Pick a message from the list, search your mailbox, or compose a new message.").Style(stEmptyBody)
			})
		}, func() {
			ui.Show(func() bool { return m.mailErr.Get() != "" }, func() {
				ui.Column().Style(stDetailPad).Children(func() {
					a.inlineErrorBox(m.mailErr, func() {
						a.clearBanner()
						if id := m.selectedMailID.Peek(); id != "" {
							a.readMail(ui.Current(), id)
						}
					})
				})
			}, func() {
				ui.Show(func() bool { return !m.mailLoaded.Get() }, func() {
					ui.Column().Style(stEmpty).Children(func() {
						ui.Spinner().Style(s.Width(24), s.Height(24)).Label("Loading message")
						ui.Text("Loading message...").Style(stSmall)
					})
				}, func() {
					a.loadedMessageView()
				})
			})
		})
	})
}

func (a *App) loadedMessageView() {
	m := a.mail
	ui.Column().Style(stDetailPad).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true), s.NoShrink(true)).Children(func() {
			ui.Button("Reply").Style(stBtnCompact).OnClick(func() { a.openReply(false) })
			ui.Button("Reply all").Style(stBtnCompact).OnClick(func() { a.openReply(true) })
			ui.Button(func() string {
				if m.selectedMail.Get().IsRead {
					return "Mark unread"
				}
				return "Mark read"
			}).Style(stBtnCompact).OnClick(func() { a.toggleMarkRead(ui.Current()) })
			ui.Button(func() string {
				if m.flagged.Get() {
					return "Unflag"
				}
				return "Flag"
			}).Style(stBtnCompact).OnClick(func() { a.toggleFlag(ui.Current()) })
			ui.Button("Move").Style(stBtnCompact).OnClick(func() { a.openMoveDialog() })
			ui.Spacer()
			ui.Show(m.markBusy, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Updating")
			})
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Gap(12), s.Padding(0, 0, 14, 0)).Children(func() {
				ui.Text(func() string {
					subj := m.selectedMail.Get().Subject
					if strings.TrimSpace(subj) == "" {
						return "(no subject)"
					}
					return subj
				}).Style(s.FontSize(19), s.FontWeight(s.Bold), s.LineHeight(1.25))

				ui.Dynamic(func() {
					msg := m.selectedMail.Get()
					name := msg.SenderName
					if strings.TrimSpace(name) == "" {
						name = msg.SenderAddress
					}
					if strings.TrimSpace(name) == "" {
						name = "Unknown sender"
					}
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Start)).Children(func() {
						ui.Avatar(name, nil)
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
								ui.Text(formatMailTime(msg.ReceivedTime)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
							})
							if msg.SenderAddress != "" && msg.SenderAddress != name {
								ui.Text(msg.SenderAddress).Style(stSmall, s.SingleLine(true))
							}
							if to := formatRecipients(msg.To); to != "" {
								ui.Text("To: "+to).Style(stSmall, s.MaxLines(2))
							}
							if cc := formatRecipients(msg.Cc); cc != "" {
								ui.Text("Cc: "+cc).Style(stSmall, s.MaxLines(2))
							}
							if msg.Importance == "high" {
								ui.Text("High importance").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Danger))
							}
						})
					})
				})

				ui.Divider().Style(s.Background(s.Palette.Border))

				ui.Text(func() string {
					return mailBodyText(m.selectedMail.Get())
				}).Style(s.FontSize(13), s.LineHeight(1.45)).Selectable()

				ui.Dynamic(func() {
					msg := m.selectedMail.Get()
					if len(msg.Attachments) == 0 {
						return
					}
					ui.Column().Style(stCard, s.Padding(12), s.Gap(8)).Children(func() {
						ui.Text(fmt.Sprintf("Attachments (%d)", len(msg.Attachments))).Style(stFieldLabel)
						for i, att := range msg.Attachments {
							i, att := i, att
							name := strings.TrimSpace(att.Name)
							if name == "" {
								name = fmt.Sprintf("Attachment %d", i+1)
							}
							ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Icon(icPaperclip).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
								ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12))
								if att.Size > 0 {
									ui.Text(formatSize(att.Size)).Style(stSmall, s.NoShrink(true))
								}
								ui.Button("Download").Style(stBtnCompact).Label("Download " + name).OnClick(func() {
									a.downloadAttachment(ui.Current(), msg.EntryID, i, name)
								})
							})
						}
					})
				})
			})
		})
	})
}

// ---------- Dialogs ----------

func (a *App) mailDialogs(c *ui.Context) {
	m := a.mail

	ui.Dialog(m.composeOpen, func(panel ui.Element) {
		panel.Label("New message").Style(s.Width(560), s.MaxWidth(620))
		ui.Text("New message").Style(s.FontSize(17), s.FontWeight(s.Bold))
		fieldBlock("To", func() {
			ui.TextInput(m.composeTo).Placeholder("name@example.com").Label("To recipients").Style(s.Width(s.Fill))
		}, m.composeToErr)
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				fieldBlock("Cc", func() {
					ui.TextInput(m.composeCc).Placeholder("Optional").Label("Cc recipients").Style(s.Width(s.Fill))
				}, nil)
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				fieldBlock("Bcc", func() {
					ui.TextInput(m.composeBcc).Placeholder("Optional").Label("Bcc recipients").Style(s.Width(s.Fill))
				}, nil)
			})
		})
		fieldBlock("Subject", func() {
			ui.TextInput(m.composeSubject).Placeholder("Subject").Label("Draft subject").Style(s.Width(s.Fill))
		}, m.composeSubjectErr)
		fieldBlock("Body", func() {
			ui.TextArea(m.composeBody).Placeholder("Write your message...").Label("Message body").Style(s.Width(s.Fill), s.Height(104), s.MinHeight(84))
		}, m.composeBodyErr)
		ui.Show(func() bool { return m.composeFormErr.Get() != "" }, func() {
			ui.Text(m.composeFormErr).Style(stFieldErr)
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
			ui.Show(m.composeBusy, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Saving draft")
			})
			ui.Button("Cancel").Style(stBtnCompact).OnClick(func() { m.composeOpen.Set(false) })
			ui.Button("Save draft").Style(stBtnCompact).Disabled(m.composeBusy).OnClick(func() { a.submitCompose(c, false) })
			ui.PrimaryButton("Save & Send...").Style(stBtnCompact).Disabled(m.composeBusy).OnClick(func() { a.submitCompose(c, true) })
		})
	})

	ui.Dialog(m.replyOpen, func(panel ui.Element) {
		panel.Label(func() string {
			if m.replyAll.Get() {
				return "Reply all"
			}
			return "Reply"
		}).Style(s.Width(500), s.MaxWidth(580))
		ui.Text(func() string {
			if m.replyAll.Get() {
				return "Reply all"
			}
			return "Reply"
		}).Style(s.FontSize(17), s.FontWeight(s.Bold))
		ui.Text(m.replySubject).Style(stSmall, s.SingleLine(true))
		fieldBlock("Message", func() {
			ui.TextArea(m.replyBody).Placeholder("Write your reply...").Label("Reply body").Style(s.Width(s.Fill), s.Height(120), s.MinHeight(90))
		}, m.replyBodyErr)
		ui.Show(func() bool { return m.replyFormErr.Get() != "" }, func() {
			ui.Text(m.replyFormErr).Style(stFieldErr)
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
			ui.Show(m.replyBusy, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Saving reply")
			})
			ui.Button("Cancel").Style(stBtnCompact).OnClick(func() { m.replyOpen.Set(false) })
			ui.Button("Save reply").Style(stBtnCompact).Disabled(m.replyBusy).OnClick(func() { a.submitReply(c, false) })
			ui.PrimaryButton("Reply & Send...").Style(stBtnCompact).Disabled(m.replyBusy).OnClick(func() { a.submitReply(c, true) })
		})
	})

	ui.Dialog(m.sendOpen, func(panel ui.Element) {
		panel.Label("Send message").Style(s.Width(440), s.MaxWidth(500))
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icAlert).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Warning), s.NoShrink(true))
			ui.Text("Send this message?").Style(s.FontSize(16), s.FontWeight(s.Bold))
		})
		ui.Text(func() string {
			if to := strings.TrimSpace(m.sendTo.Get()); to != "" {
				return "To: " + to
			}
			return "To: (recipients)"
		}).Style(stSmallText, s.MaxLines(2))
		ui.Text(func() string { return "Subject: " + m.sendSubject.Get() }).Style(stSmallText, s.SingleLine(true))
		ui.Text("This sends the message now and cannot be undone.").Style(stHint)
		ui.Show(func() bool { return m.sendErr.Get() != "" }, func() {
			ui.Column().Style(stErrorBox).Children(func() {
				ui.Text(m.sendErr).Style(stFieldErr, s.Grow(1), s.MinWidth(0))
			})
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
			ui.Show(m.sendBusy, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Sending message")
			})
			ui.Button("Cancel").Style(stBtnCompact).Disabled(m.sendBusy).OnClick(func() { a.cancelSend(c) })
			ui.PrimaryButton("Send now").Style(stBtnCompact).Disabled(m.sendBusy).OnClick(func() { a.confirmSend(c) })
		})
	})

	ui.Dialog(m.moveOpen, func(panel ui.Element) {
		panel.Label("Move message").Style(s.Width(380), s.MaxWidth(440))
		ui.Text("Move message").Style(s.FontSize(17), s.FontWeight(s.Bold))
		ui.Text("Choose a destination folder.").Style(stHint)
		ui.ScrollView().Style(s.MaxHeight(240), s.MinHeight(0), s.Padding(2)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.For(m.moveFolders, func(f outlook.Folder) string { return f.ID }, func(f outlook.Folder) {
					a.moveFolderRow(f)
				})
			})
		})
		ui.Show(func() bool { return m.moveErr.Get() != "" }, func() {
			ui.Text(m.moveErr).Style(stFieldErr)
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
			ui.Show(m.moveBusy, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Moving message")
			})
			ui.Button("Cancel").Style(stBtnCompact).OnClick(func() { m.moveOpen.Set(false) })
			ui.PrimaryButton("Move here").Style(stBtnCompact).
				Disabled(func() bool { return m.moveTarget.Get() == "" || m.moveBusy.Get() }).
				OnClick(func() { a.confirmMove(c) })
		})
	})
}

func (a *App) moveFolderRow(f outlook.Folder) {
	m := a.mail
	sel := func() bool { return m.moveTarget.Get() == f.ID }
	ui.Row().Style(
		stFolderRow,
		s.When(sel,
			s.Background(s.Palette.Accent.Alpha(0.14)),
			s.Hover(s.Background(s.Palette.Accent.Alpha(0.18))),
		),
	).Focusable().Role(ui.RoleButton).OnClick(func() {
		m.moveTarget.Set(f.ID)
	}).Children(func() {
		ui.Icon(folderIcon(f.Name)).Style(
			s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(s.Palette.TextMuted),
			s.When(sel, s.TextColor(s.Palette.Accent)),
		)
		ui.Text(f.Name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		ui.Show(sel, func() {
			ui.Icon(icCheck).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent))
		})
	})
}

// ---------- Shared small views ----------

func (a *App) inlineErrorBox(msgSignal *ui.Signal[string], retry func()) {
	ui.Column().Style(stErrorBox).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icAlert).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Danger), s.NoShrink(true))
			ui.Text(msgSignal).Style(stErrorText)
			ui.Button("Retry").Style(stBtnCompact).OnClick(retry)
		})
	})
}

func fieldBlock(label string, control func(), err *ui.Signal[string]) {
	ui.Column().Style(s.Gap(4), s.MinWidth(0)).Children(func() {
		ui.Text(label).Style(stFieldLabel)
		control()
		if err != nil {
			ui.Show(func() bool { return err.Get() != "" }, func() {
				ui.Text(err).Style(stFieldErr)
			})
		}
	})
}

// ---------- Helpers ----------

func newSliceSignal[T any]() *ui.Signal[[]T] {
	return ui.NewSignalFunc([]T(nil), nil)
}

func folderIcon(name string) *ui.SVG {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "inbox":
		return icInbox
	case "sent", "sent items":
		return icSent
	case "drafts":
		return icDrafts
	}
	return icFolder
}

func messageCountLabel(n int) string {
	if n == 1 {
		return "1 message"
	}
	return fmt.Sprintf("%d messages", n)
}

func folderNameByID(fs []outlook.Folder, id string) string {
	for _, f := range fs {
		if f.ID == id {
			return f.Name
		}
	}
	return id
}

func isDraftsFolder(fs []outlook.Folder, id string) bool {
	for _, f := range fs {
		if f.ID == id {
			return strings.Contains(strings.ToLower(f.Name), "draft")
		}
	}
	return strings.Contains(strings.ToLower(id), "draft")
}

func senderDisplay(m outlook.MailSummary) string {
	if strings.TrimSpace(m.SenderName) != "" {
		return m.SenderName
	}
	if strings.TrimSpace(m.SenderAddress) != "" {
		return m.SenderAddress
	}
	return "Unknown sender"
}

func unreadWeight(read bool) s.Weight {
	if read {
		return s.Regular
	}
	return s.Bold
}

func formatMailTime(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		// Try a few common RFC3339 variants with fractional seconds.
		t, err = time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return raw
		}
	}
	return t.Local().Format("Jan 2, 15:04")
}

func formatRecipients(list []string) string {
	out := make([]string, 0, len(list))
	for _, r := range list {
		if r = strings.TrimSpace(r); r != "" {
			out = append(out, r)
		}
	}
	return strings.Join(out, ", ")
}

func formatSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func mailBodyText(m outlook.Mail) string {
	if b := strings.TrimSpace(m.Body); b != "" {
		return m.Body
	}
	if h := strings.TrimSpace(m.BodyHTML); h != "" {
		if text := stripHTML(h); text != "" {
			return text
		}
	}
	return "This message has no text body."
}

// stripHTML removes tags from a simple HTML body for a plain reading fallback.
func stripHTML(in string) string {
	var b strings.Builder
	depth := 0
	for _, r := range in {
		switch r {
		case '<':
			depth++
		case '>':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				b.WriteRune(r)
			}
		}
	}
	text := b.String()
	text = strings.ReplaceAll(text, "&nbsp;", " ")
	text = strings.ReplaceAll(text, "&amp;", "&")
	text = strings.ReplaceAll(text, "&lt;", "<")
	text = strings.ReplaceAll(text, "&gt;", ">")
	text = strings.ReplaceAll(text, "&quot;", `"`)
	text = strings.ReplaceAll(text, "&#39;", "'")
	return strings.Join(strings.Fields(text), " ")
}
