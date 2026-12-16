package appui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"goutlook/internal/outlook"
)

const boardColumnLimit = 50

// boardDrag is the comparable payload dragged from a board card to a column.
type boardDrag struct {
	EntryID      string
	FromFolderID string
}

type boardColumnState struct {
	items     *ui.Signal[[]outlook.MailSummary]
	loading   *ui.Signal[bool]
	err       *ui.Signal[string]
	loaded    *ui.Signal[bool]
	truncated *ui.Signal[bool]
	over      *ui.Signal[bool]
	gen       int
}

type boardColumnChoice struct {
	Folder  outlook.Folder
	Checked *ui.Signal[bool]
}

type boardState struct {
	order       *ui.Signal[[]string]
	initialized bool
	cols        map[string]*boardColumnState
	moving      map[string]bool

	colsOpen    *ui.Signal[bool]
	colsChoices *ui.Signal[[]boardColumnChoice]

	detailOpen    *ui.Signal[bool]
	detailID      *ui.Signal[string]
	detail        *ui.Signal[outlook.Mail]
	detailLoading *ui.Signal[bool]
	detailErr     *ui.Signal[string]
	detailLoaded  *ui.Signal[bool]
	detailGen     int

	moveOpen    *ui.Signal[bool]
	moveEntryID *ui.Signal[string]
	moveFromID  *ui.Signal[string]
	moveSubject *ui.Signal[string]
	moveTargets *ui.Signal[[]string]
	moveTarget  *ui.Signal[string]
	moveErr     *ui.Signal[string]
	moveBusy    *ui.Signal[bool]
}

func newBoardState() *boardState {
	return &boardState{
		order:  ui.NewSignalFunc([]string{}, slices.Equal),
		cols:   map[string]*boardColumnState{},
		moving: map[string]bool{},

		colsOpen:    ui.NewSignal(false),
		colsChoices: newSliceSignal[boardColumnChoice](),

		detailOpen:    ui.NewSignal(false),
		detailID:      ui.NewSignal(""),
		detail:        ui.NewSignalFunc(outlook.Mail{}, nil),
		detailLoading: ui.NewSignal(false),
		detailErr:     ui.NewSignal(""),
		detailLoaded:  ui.NewSignal(false),

		moveOpen:    ui.NewSignal(false),
		moveEntryID: ui.NewSignal(""),
		moveFromID:  ui.NewSignal(""),
		moveSubject: ui.NewSignal(""),
		moveTargets: ui.NewSignalFunc([]string{}, slices.Equal),
		moveTarget:  ui.NewSignal(""),
		moveErr:     ui.NewSignal(""),
		moveBusy:    ui.NewSignal(false),
	}
}

func (st *boardState) column(id string) *boardColumnState {
	if c := st.cols[id]; c != nil {
		return c
	}
	c := &boardColumnState{
		items:     newSliceSignal[outlook.MailSummary](),
		loading:   ui.NewSignal(false),
		err:       ui.NewSignal(""),
		loaded:    ui.NewSignal(false),
		truncated: ui.NewSignal(false),
		over:      ui.NewSignal(false),
	}
	st.cols[id] = c
	return c
}

// ---------- Default columns helper ----------

func isInboxFolder(f outlook.Folder) bool {
	return strings.EqualFold(strings.TrimSpace(f.Name), "Inbox") ||
		strings.EqualFold(strings.TrimSpace(f.ID), "inbox")
}

// isSystemFolderName reports whether a folder name is one of the standard
// mailbox folders that do not make a useful default board column.
func isSystemFolderName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	if strings.Contains(lower, "conversation history") {
		return true
	}
	tokens := strings.FieldsFunc(lower, func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'))
	})
	for _, tok := range tokens {
		switch tok {
		case "sent", "sentitems", "draft", "drafts", "deleted", "deleteditems",
			"junk", "outbox", "rss", "sync":
			return true
		}
	}
	return false
}

// defaultBoardColumns picks the default board columns: Inbox first if
// present, then up to four top-level non-system folders in input order. When
// there is no Inbox and no non-system top-level folder, it falls back to the
// top-level folders so the board still starts with something.
func defaultBoardColumns(folders []outlook.Folder) []outlook.Folder {
	out := make([]outlook.Folder, 0, 5)
	seen := make(map[string]bool)
	add := func(f outlook.Folder) {
		if len(out) >= 5 {
			return
		}
		if f.ID != "" && seen[f.ID] {
			return
		}
		if f.ID != "" {
			seen[f.ID] = true
		}
		out = append(out, f)
	}
	for _, f := range folders {
		if isInboxFolder(f) {
			add(f)
			break
		}
	}
	for _, f := range folders {
		if f.ParentID != "" || isInboxFolder(f) || isSystemFolderName(f.Name) {
			continue
		}
		add(f)
	}
	if len(out) == 0 {
		for _, f := range folders {
			if f.ParentID != "" || isInboxFolder(f) {
				continue
			}
			add(f)
		}
	}
	return out
}

// ---------- Loading ----------

func (a *App) ensureBoardInitialized() bool {
	st := a.board
	if st.initialized {
		return true
	}
	folders := a.mail.folders.Peek()
	if len(folders) == 0 {
		return false
	}
	defs := defaultBoardColumns(folders)
	ids := make([]string, 0, len(defs))
	for _, f := range defs {
		ids = append(ids, f.ID)
	}
	st.order.Set(ids)
	st.initialized = true
	return true
}

func (a *App) boardOnFoldersLoaded(c *ui.Context) {
	if a.screen.Peek() != screenBoard {
		return
	}
	if !a.mail.foldersLoaded.Peek() {
		return
	}
	if !a.board.initialized && a.ensureBoardInitialized() {
		a.loadBoard(c)
	}
}

func (a *App) loadBoard(c *ui.Context) {
	ids := a.board.order.Peek()
	if len(ids) == 0 {
		return
	}
	for _, id := range ids {
		a.loadColumn(c, id)
	}
}

func (a *App) loadColumn(c *ui.Context, folderID string) {
	if folderID == "" {
		return
	}
	col := a.board.column(folderID)
	col.gen++
	myGen := col.gen
	col.loading.Set(true)
	col.err.Set("")
	col.over.Set(false)
	go func() {
		res, err := a.svc.ListMail(context.Background(), outlook.ListMailOptions{
			Folder: folderID,
			Limit:  boardColumnLimit,
			Sort:   "newest",
		})
		c.Post(func() {
			if myGen != col.gen {
				return
			}
			col.loading.Set(false)
			if err != nil {
				col.err.Set(friendlyError(err))
				a.reportError(c, err)
				return
			}
			items := res.Items
			if items == nil {
				items = []outlook.MailSummary{}
			}
			col.items.Set(items)
			col.truncated.Set(res.Truncated)
			col.loaded.Set(true)
		})
	}()
}

// ---------- Actions ----------

func (a *App) openBoardMail(c *ui.Context, entryID string) {
	st := a.board
	st.detailID.Set(entryID)
	st.detail.Set(outlook.Mail{})
	st.detailLoaded.Set(false)
	st.detailErr.Set("")
	st.detailOpen.Set(true)
	a.loadBoardMail(c, entryID)
}

func (a *App) loadBoardMail(c *ui.Context, entryID string) {
	st := a.board
	a.load(c, &st.detailGen, st.detailLoading, st.detailErr,
		func() (outlook.Mail, error) {
			return a.svc.ReadMail(context.Background(), outlook.ReadMailOptions{
				EntryID:     entryID,
				Attachments: "metadata",
			})
		},
		func(msg outlook.Mail) {
			if !st.detailOpen.Peek() || st.detailID.Peek() != entryID {
				return
			}
			st.detail.Set(msg)
			st.detailLoaded.Set(true)
		},
	)
}

func (a *App) openBoardMove(entryID, fromID, subject string) {
	st := a.board
	targets := make([]string, 0, len(st.order.Peek()))
	for _, id := range st.order.Peek() {
		if id != fromID {
			targets = append(targets, id)
		}
	}
	st.moveEntryID.Set(entryID)
	st.moveFromID.Set(fromID)
	st.moveSubject.Set(subject)
	st.moveTargets.Set(targets)
	st.moveTarget.Set("")
	st.moveErr.Set("")
	st.moveBusy.Set(false)
	st.moveOpen.Set(true)
}

func (a *App) confirmBoardMove(c *ui.Context) {
	st := a.board
	entry := st.moveEntryID.Peek()
	from := st.moveFromID.Peek()
	target := st.moveTarget.Peek()
	if entry == "" || target == "" || target == from || st.moveBusy.Peek() || st.moving[entry] {
		return
	}
	st.moveErr.Set("")
	st.moveBusy.Set(true)
	a.moveBoardCard(c, entry, from, target)
}

// moveBoardCard persists a card move with move_mail(confirm=true), then
// reloads the board, folders and profile so counts and columns stay fresh.
func (a *App) moveBoardCard(c *ui.Context, entryID, fromFolderID, destFolderID string) {
	if entryID == "" || destFolderID == "" || destFolderID == fromFolderID {
		return
	}
	st := a.board
	if st.moving[entryID] {
		return
	}
	st.moving[entryID] = true
	a.clearBanner()
	go func() {
		err := a.svc.MoveMail(context.Background(), entryID, destFolderID, true)
		c.Post(func() {
			delete(st.moving, entryID)
			if err != nil {
				msg := friendlyError(err)
				if st.moveOpen.Peek() && st.moveEntryID.Peek() == entryID {
					st.moveBusy.Set(false)
					st.moveErr.Set(msg)
				}
				a.reportError(c, err)
				return
			}
			if st.moveOpen.Peek() && st.moveEntryID.Peek() == entryID {
				st.moveOpen.Set(false)
				st.moveTarget.Set("")
				st.moveErr.Set("")
			}
			st.moveBusy.Set(false)
			c.Toast("Moved to " + folderNameByID(a.mail.folders.Peek(), destFolderID))
			a.loadFolders(c)
			a.loadProfile(c)
			a.loadBoard(c)
		})
	}()
}

func (a *App) openBoardColumnsDialog() {
	st := a.board
	folders := a.mail.folders.Peek()
	selected := make(map[string]bool, len(folders))
	if st.initialized {
		for _, id := range st.order.Peek() {
			selected[id] = true
		}
	} else {
		for _, f := range defaultBoardColumns(folders) {
			selected[f.ID] = true
		}
	}
	choices := make([]boardColumnChoice, 0, len(folders))
	for _, f := range folders {
		choices = append(choices, boardColumnChoice{
			Folder:  f,
			Checked: ui.NewSignal(selected[f.ID]),
		})
	}
	st.colsChoices.Set(choices)
	st.colsOpen.Set(true)
}

func (a *App) resetBoardColumnsDefaults() {
	st := a.board
	folders := a.mail.folders.Peek()
	def := make(map[string]bool)
	for _, f := range defaultBoardColumns(folders) {
		def[f.ID] = true
	}
	for _, ch := range st.colsChoices.Peek() {
		if ch.Checked != nil {
			ch.Checked.Set(def[ch.Folder.ID])
		}
	}
}

func (a *App) applyBoardColumns(c *ui.Context) {
	st := a.board
	choices := st.colsChoices.Peek()
	if len(choices) == 0 {
		return
	}
	ids := make([]string, 0, len(choices))
	for _, ch := range choices {
		if ch.Checked != nil && ch.Checked.Peek() {
			ids = append(ids, ch.Folder.ID)
		}
	}
	st.order.Set(ids)
	st.initialized = true
	st.colsOpen.Set(false)
	a.clearBanner()
	a.loadBoard(c)
}

// ---------- Board view ----------

func (a *App) boardView(c *ui.Context) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.MinWidth(0)).Children(func() {
		ui.Row().Style(stBoardToolbar).Children(func() {
			ui.Text("Drag cards between folder columns, or use Move to file a message.").
				Style(stSmall, s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			ui.Button("Columns").Style(stBtnCompact).Tooltip("Choose board columns").OnClick(func() {
				a.openBoardColumnsDialog()
			})
		})

		ui.Show(func() bool {
			return a.mail.foldersErr.Get() != "" && len(a.board.order.Get()) == 0
		}, func() {
			ui.Column().Style(s.Padding(14)).Children(func() {
				a.inlineErrorBox(a.mail.foldersErr, func() {
					a.clearBanner()
					a.loadFolders(ui.Current())
				})
			})
		})

		ui.Show(func() bool {
			return !a.mail.foldersLoaded.Get() && a.mail.foldersLoading.Get() && a.mail.foldersErr.Get() == ""
		}, func() {
			ui.Column().Style(stEmpty).Children(func() {
				ui.Spinner().Style(s.Width(22), s.Height(22)).Label("Loading folders")
				ui.Text("Loading folders...").Style(stSmall)
			})
		})

		ui.Show(func() bool {
			return a.mail.foldersErr.Get() == "" && a.mail.foldersLoaded.Get() && len(a.board.order.Get()) == 0
		}, func() {
			ui.Column().Style(stEmpty).Children(func() {
				ui.Icon(icBoard).Style(s.Width(30), s.Height(30), s.TextColor(s.Palette.TextMuted))
				ui.Dynamic(func() {
					if len(a.mail.folders.Get()) == 0 {
						ui.Text("No folders found.").Style(stEmptyTitle)
						ui.Text("Folders from Outlook will appear here once available.").Style(stEmptyBody)
						return
					}
					ui.Text("No columns selected.").Style(stEmptyTitle)
					ui.Text("Choose Columns to pick the folders to show on the board.").Style(stEmptyBody)
				})
			})
		})

		ui.Show(func() bool { return len(a.board.order.Get()) > 0 }, func() {
			ui.Row().Style(stBoardRow).Children(func() {
				ui.For(a.board.order, func(id string) string { return id }, func(folderID string) {
					a.boardColumnView(folderID)
				})
			})
		})
	})
}

func (a *App) boardColumnView(folderID string) {
	col := a.board.column(folderID)
	ui.Column().Style(
		stBoardColumn,
		s.Dynamic(func() s.Attr {
			if col.over.Get() {
				return s.Of(
					s.BorderColor(s.Palette.Accent),
					s.Background(s.Palette.Accent.Alpha(0.07)),
				)
			}
			return s.Attr{}
		}),
	).Role(ui.RoleGroup).Label("Column " + folderID).
		OnDragOver(func(v boardDrag, over bool) {
			col.over.Set(over && v.FromFolderID != folderID)
		}).
		OnDrop(func(v boardDrag, _ ui.Point) {
			col.over.Set(false)
			if v.FromFolderID == folderID {
				return
			}
			a.moveBoardCard(ui.Current(), v.EntryID, v.FromFolderID, folderID)
		}).
		Children(func() {
			a.boardColumnHeader(folderID, col)
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(6, 8, 10, 8)).Children(func() {
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Show(func() bool { return col.err.Get() != "" }, func() {
						ui.Column().Style(stErrorBox).Children(func() {
							ui.Text(col.err).Style(stErrorText)
							ui.Row().Style(s.Direction(s.Horizontal), s.Justify(s.End)).Children(func() {
								ui.Button("Retry").Style(stBtnCompact).OnClick(func() {
									a.clearBanner()
									a.loadColumn(ui.Current(), folderID)
								})
							})
						})
					})
					ui.Show(func() bool {
						return col.err.Get() == "" && !col.loaded.Get()
					}, func() {
						ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(16, 8)).Children(func() {
							ui.Spinner().Style(s.Width(18), s.Height(18)).Label("Loading column")
							ui.Text("Loading...").Style(stSmall)
						})
					})
					ui.Show(func() bool {
						return col.err.Get() == "" && col.loaded.Get() && len(col.items.Get()) == 0
					}, func() {
						ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(18, 10)).Children(func() {
							ui.Icon(icMail).Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.TextMuted))
							ui.Text("No messages in this folder.").Style(stSmall)
						})
					})
					ui.Show(func() bool {
						return col.err.Get() == "" && col.loaded.Get() && len(col.items.Get()) > 0
					}, func() {
						ui.For(col.items, func(msg outlook.MailSummary) string { return msg.EntryID }, func(msg outlook.MailSummary) {
							a.boardCard(folderID, msg)
						})
					})
				})
			})
		})
}

func (a *App) boardColumnHeader(folderID string, col *boardColumnState) {
	ui.Row().Style(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Padding(10, 12),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
		s.NoShrink(true),
	).Children(func() {
		ui.Dynamic(func() {
			f, ok := findFolderByID(a.mail.folders.Get(), folderID)
			name := folderID
			if ok {
				name = f.Name
			}
			if strings.TrimSpace(name) == "" {
				name = "Folder"
			}
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Icon(folderIcon(name)).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					ui.Text(name).Style(stPaneTitle)
				})
				ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
					if ok && f.UnreadCount > 0 {
						ui.Badge(fmt.Sprint(f.UnreadCount)).Style(
							s.Background(s.Palette.Accent),
							s.TextColor(s.Palette.AccentText),
						)
					}
					total := 0
					if ok && f.TotalCount > 0 {
						total = f.TotalCount
					}
					ui.Text(fmt.Sprintf("%d total", total)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					if col.truncated.Get() {
						ui.Text("50 newest").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					}
				})
			})
		})
		ui.Show(col.loading, func() {
			ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Loading column")
		})
	})
}

func (a *App) boardCard(folderID string, msg outlook.MailSummary) {
	dragging := ui.NewSignal(false)
	subject := strings.TrimSpace(msg.Subject)
	if subject == "" {
		subject = "(no subject)"
	}
	w := unreadWeight(msg.IsRead)
	ui.Column().Style(
		stBoardCard,
		s.Dynamic(func() s.Attr {
			if dragging.Get() {
				return s.Of(s.Opacity(0.45))
			}
			return s.Attr{}
		}),
	).Focusable().Role(ui.RoleButton).
		OnClick(func() {
			a.openBoardMail(ui.Current(), msg.EntryID)
		}).
		Drag(boardDrag{EntryID: msg.EntryID, FromFolderID: folderID}).
		OnDragging(dragging.Set).
		Children(func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
				if !msg.IsRead {
					ui.Box().Style(stUnreadDot)
				}
				ui.Text(senderDisplay(msg)).Style(
					s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12),
					s.FontWeight(w), s.TextColor(s.Palette.Text),
				)
				if msg.Importance == "high" {
					ui.Text("!").Style(
						s.FontSize(12), s.FontWeight(s.Bold),
						s.TextColor(s.Palette.Danger), s.NoShrink(true),
					).Tooltip("High importance")
				}
				if msg.HasAttachments {
					ui.Icon(icPaperclip).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				}
			})
			ui.Text(subject).Style(
				s.FontSize(12), s.Grow(1), s.MinWidth(0), s.MaxLines(2),
				s.FontWeight(w), s.TextColor(s.Palette.Text),
			)
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
				ui.Text(formatMailTime(msg.ReceivedTime)).Style(
					s.FontSize(11), s.TextColor(s.Palette.TextMuted),
					s.Grow(1), s.MinWidth(0), s.SingleLine(true),
				)
				ui.Button("Move").Style(stBtnCompact).OnClick(func() {
					a.openBoardMove(msg.EntryID, folderID, subject)
				})
			})
		})
}

// ---------- Dialogs ----------

func (a *App) boardDialogs(c *ui.Context) {
	st := a.board

	ui.Dialog(st.colsOpen, func(panel ui.Element) {
		panel.Label("Board columns").Style(s.Width(420), s.MaxWidth(520))
		ui.Text("Board columns").Style(s.FontSize(17), s.FontWeight(s.Bold))
		ui.Text("Choose folders to show as columns. Moving a card files the mail in that folder.").Style(stHint)
		ui.Show(func() bool { return len(st.colsChoices.Get()) == 0 }, func() {
			ui.Text("No folders available yet.").Style(stSmall)
		}, func() {
			ui.ScrollView().Style(s.MaxHeight(280), s.MinHeight(0), s.Padding(2)).Children(func() {
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.For(st.colsChoices, func(ch boardColumnChoice) string { return ch.Folder.ID }, func(ch boardColumnChoice) {
						ui.Checkbox(ch.Checked, ch.Folder.Name)
					})
				})
			})
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
			ui.Button("Cancel").Style(stBtnCompact).OnClick(func() { st.colsOpen.Set(false) })
			noChoices := func() bool { return len(st.colsChoices.Get()) == 0 }
			ui.Button("Reset defaults").Style(stBtnCompact).Disabled(noChoices).OnClick(func() {
				a.resetBoardColumnsDefaults()
			})
			ui.PrimaryButton("Apply").Style(stBtnCompact).Disabled(noChoices).OnClick(func() {
				a.applyBoardColumns(c)
			})
		})
	})

	ui.Dialog(st.moveOpen, func(panel ui.Element) {
		panel.Label("Move card").Style(s.Width(400), s.MaxWidth(460))
		ui.Text("Move card").Style(s.FontSize(17), s.FontWeight(s.Bold))
		ui.Text(func() string {
			subj := strings.TrimSpace(st.moveSubject.Get())
			if subj == "" {
				subj = "(no subject)"
			}
			return "Choose a column for \"" + subj + "\"."
		}).Style(stSmallText, s.MaxLines(2))
		ui.Show(func() bool { return len(st.moveTargets.Get()) == 0 }, func() {
			ui.Text("No other columns on the board. Use Columns to add folders.").Style(stSmall)
		}, func() {
			ui.ScrollView().Style(s.MaxHeight(240), s.MinHeight(0), s.Padding(2)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.For(st.moveTargets, func(id string) string { return id }, func(id string) {
						a.boardMoveRow(id)
					})
				})
			})
		})
		ui.Show(func() bool { return st.moveErr.Get() != "" }, func() {
			ui.Text(st.moveErr).Style(stFieldErr)
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
			ui.Show(st.moveBusy, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Moving card")
			})
			ui.Button("Cancel").Style(stBtnCompact).OnClick(func() { st.moveOpen.Set(false) })
			ui.PrimaryButton("Move here").Style(stBtnCompact).
				Disabled(func() bool { return st.moveTarget.Get() == "" || st.moveBusy.Get() }).
				OnClick(func() { a.confirmBoardMove(c) })
		})
	})

	ui.Dialog(st.detailOpen, func(panel ui.Element) {
		panel.Label("Message").Style(s.Width(560), s.MaxWidth(640))
		ui.Text("Message").Style(s.FontSize(17), s.FontWeight(s.Bold))
		ui.Show(func() bool { return st.detailErr.Get() != "" }, func() {
			a.inlineErrorBox(st.detailErr, func() {
				a.clearBanner()
				if id := st.detailID.Peek(); id != "" {
					a.loadBoardMail(ui.Current(), id)
				}
			})
		}, func() {
			ui.Show(func() bool { return !st.detailLoaded.Get() }, func() {
				ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(18, 8)).Children(func() {
					ui.Spinner().Style(s.Width(20), s.Height(20)).Label("Loading message")
					ui.Text("Loading message...").Style(stSmall)
				})
			}, func() {
				a.boardDetailContent()
			})
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Button("Close").Style(stBtnCompact).OnClick(func() { st.detailOpen.Set(false) })
		})
	})
}

func (a *App) boardMoveRow(id string) {
	st := a.board
	sel := func() bool { return st.moveTarget.Get() == id }
	ui.Row().Style(
		stFolderRow,
		s.When(sel,
			s.Background(s.Palette.Accent.Alpha(0.14)),
			s.Hover(s.Background(s.Palette.Accent.Alpha(0.18))),
		),
	).Focusable().Role(ui.RoleButton).OnClick(func() {
		st.moveTarget.Set(id)
	}).Children(func() {
		ui.Icon(icFolder).Style(
			s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(s.Palette.TextMuted),
			s.When(sel, s.TextColor(s.Palette.Accent)),
		)
		ui.Text(func() string { return folderNameByID(a.mail.folders.Get(), id) }).
			Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		ui.Show(sel, func() {
			ui.Icon(icCheck).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent))
		})
	})
}

func (a *App) boardDetailContent() {
	st := a.board
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.MaxHeight(360)).Children(func() {
		ui.Column().Style(s.Gap(10), s.Padding(0, 0, 8, 0)).Children(func() {
			ui.Dynamic(func() {
				msg := st.detail.Get()
				subj := strings.TrimSpace(msg.Subject)
				if subj == "" {
					subj = "(no subject)"
				}
				ui.Text(subj).Style(s.FontSize(18), s.FontWeight(s.Bold), s.LineHeight(1.25))
				name := senderDisplay(msg.MailSummary)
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
			ui.Text(func() string { return mailBodyText(st.detail.Get()) }).
				Style(s.FontSize(13), s.LineHeight(1.45)).Selectable()
			ui.Dynamic(func() {
				msg := st.detail.Get()
				if len(msg.Attachments) == 0 {
					return
				}
				ui.Column().Style(stCard, s.Padding(12), s.Gap(8)).Children(func() {
					ui.Text(fmt.Sprintf("Attachments (%d)", len(msg.Attachments))).Style(stFieldLabel)
					for i, att := range msg.Attachments {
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
						})
					}
				})
			})
		})
	})
}

// ---------- Shared helper ----------

func findFolderByID(folders []outlook.Folder, id string) (outlook.Folder, bool) {
	for _, f := range folders {
		if f.ID == id {
			return f, true
		}
	}
	return outlook.Folder{}, false
}
