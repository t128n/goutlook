package appui

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"goutlook/internal/outlook"
)

type contactsState struct {
	query      *ui.Signal[string]
	results    *ui.Signal[[]outlook.Contact]
	loading    *ui.Signal[bool]
	err        *ui.Signal[string]
	searched   *ui.Signal[bool]
	queryLabel *ui.Signal[string]
	gen        int

	selectedID    *ui.Signal[string]
	detail        *ui.Signal[outlook.Contact]
	detailLoading *ui.Signal[bool]
	detailErr     *ui.Signal[string]
	detailLoaded  *ui.Signal[bool]
	detailGen     int
}

func newContactsState() *contactsState {
	return &contactsState{
		query:      ui.NewSignal(""),
		results:    newSliceSignal[outlook.Contact](),
		loading:    ui.NewSignal(false),
		err:        ui.NewSignal(""),
		searched:   ui.NewSignal(false),
		queryLabel: ui.NewSignal(""),

		selectedID:    ui.NewSignal(""),
		detail:        ui.NewSignal(outlook.Contact{}),
		detailLoading: ui.NewSignal(false),
		detailErr:     ui.NewSignal(""),
		detailLoaded:  ui.NewSignal(false),
	}
}

func (a *App) clearContactSelection() {
	st := a.contacts
	st.detailGen++
	st.selectedID.Set("")
	st.detail.Set(outlook.Contact{})
	st.detailLoaded.Set(false)
	st.detailLoading.Set(false)
	st.detailErr.Set("")
}

func (a *App) searchContacts(c *ui.Context) {
	st := a.contacts
	q := strings.TrimSpace(st.query.Peek())
	if q == "" {
		st.gen++
		st.searched.Set(false)
		st.loading.Set(false)
		st.err.Set("")
		st.results.Set([]outlook.Contact{})
		st.queryLabel.Set("")
		a.clearContactSelection()
		return
	}
	a.clearContactSelection()
	a.clearBanner()
	st.queryLabel.Set(q)
	st.searched.Set(true)
	st.err.Set("")
	st.loading.Set(true)
	st.results.Set([]outlook.Contact{})
	a.load(c, &st.gen, st.loading, st.err,
		func() ([]outlook.Contact, error) {
			return a.svc.SearchContacts(context.Background(), q, 20)
		},
		func(cs []outlook.Contact) {
			if st.queryLabel.Peek() != q {
				return
			}
			if cs == nil {
				cs = []outlook.Contact{}
			}
			st.results.Set(cs)
		},
	)
}

func (a *App) selectContact(c *ui.Context, entryID string) {
	st := a.contacts
	st.selectedID.Set(entryID)
	st.detail.Set(outlook.Contact{})
	st.detailLoaded.Set(false)
	st.detailErr.Set("")
	a.loadContactDetail(c, entryID)
}

func (a *App) loadContactDetail(c *ui.Context, entryID string) {
	st := a.contacts
	a.load(c, &st.detailGen, st.detailLoading, st.detailErr,
		func() (outlook.Contact, error) {
			return a.svc.GetContactDetails(context.Background(), entryID)
		},
		func(ct outlook.Contact) {
			if st.selectedID.Peek() != entryID {
				return
			}
			st.detail.Set(ct)
			st.detailLoaded.Set(true)
		},
	)
}

func (a *App) contactsView() {
	st := a.contacts
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.MinWidth(0), s.Padding(14, 16), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.SearchField(st.query).Placeholder("Search contacts by name or email").
				OnSubmit(func() { a.searchContacts(ui.Current()) }).
				Label("Search contacts").Style(s.Grow(1), s.MinWidth(0), s.MaxWidth(540))
			ui.Button("Search").Style(stBtnCompact).OnClick(func() { a.searchContacts(ui.Current()) })
		})
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Gap(12), s.Align(s.Stretch)).Children(func() {
			// Results list.
			ui.Column().Style(stCard, s.Width(300), s.NoShrink(true), s.MinHeight(0), s.Padding(0), s.Gap(0)).Children(func() {
				ui.Row().Style(stPaneHeader).Children(func() {
					ui.Dynamic(func() {
						if !st.searched.Get() {
							ui.Text("Contacts").Style(stPaneTitle)
							return
						}
						n := len(st.results.Get())
						ui.Column().Style(s.Gap(0), s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text(fmt.Sprintf("Results for \"%s\"", st.queryLabel.Get())).Style(stPaneTitle)
							ui.Text(contactCountLabel(n)).Style(stSmall)
						})
					})
					ui.Show(st.loading, func() {
						ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Searching contacts")
					})
				})
				ui.Show(func() bool { return st.err.Get() != "" }, func() {
					ui.Column().Style(s.Padding(10)).Children(func() {
						a.inlineErrorBox(st.err, func() {
							a.clearBanner()
							a.searchContacts(ui.Current())
						})
					})
				})
				ui.Show(func() bool { return st.err.Get() == "" && !st.searched.Get() }, func() {
					ui.Column().Style(stEmpty).Children(func() {
						ui.Icon(icContacts).Style(s.Width(30), s.Height(30), s.TextColor(s.Palette.TextMuted))
						ui.Text("Search your contacts").Style(stEmptyTitle)
						ui.Text("Type a name or email address above, then press Enter or Search.").Style(stEmptyBody)
					})
				})
				ui.Show(func() bool {
					return st.err.Get() == "" && st.searched.Get() && st.loading.Get() && len(st.results.Get()) == 0
				}, func() {
					ui.Column().Style(stEmpty).Children(func() {
						ui.Spinner().Style(s.Width(22), s.Height(22)).Label("Searching contacts")
						ui.Text("Searching contacts...").Style(stSmall)
					})
				})
				ui.Show(func() bool {
					return st.err.Get() == "" && st.searched.Get() && !st.loading.Get() && len(st.results.Get()) == 0
				}, func() {
					ui.Column().Style(stEmpty).Children(func() {
						ui.Icon(icContacts).Style(s.Width(28), s.Height(28), s.TextColor(s.Palette.TextMuted))
						ui.Text("No contacts found").Style(stEmptyTitle)
						ui.Text("Try a different name or email address.").Style(stEmptyBody)
					})
				})
				ui.Show(func() bool { return st.err.Get() == "" && len(st.results.Get()) > 0 }, func() {
					ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(6)).Children(func() {
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.For(st.results, func(ct outlook.Contact) string { return ct.EntryID }, func(ct outlook.Contact) {
								a.contactRow(ct)
							})
						})
					})
				})
			})

			// Contact detail.
			ui.Column().Style(stCard, s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Padding(16)).Children(func() {
				ui.Show(func() bool { return st.selectedID.Get() == "" }, func() {
					ui.Column().Style(stEmpty).Children(func() {
						ui.Icon(icContacts).Style(s.Width(32), s.Height(32), s.TextColor(s.Palette.TextMuted))
						ui.Text("Select a contact to see details").Style(stEmptyTitle)
						ui.Text("Search for someone, then pick them from the list.").Style(stEmptyBody)
					})
				}, func() {
					ui.Show(func() bool { return st.detailErr.Get() != "" }, func() {
						a.inlineErrorBox(st.detailErr, func() {
							a.clearBanner()
							if id := st.selectedID.Peek(); id != "" {
								a.loadContactDetail(ui.Current(), id)
							}
						})
					}, func() {
						ui.Show(func() bool { return !st.detailLoaded.Get() }, func() {
							ui.Column().Style(stEmpty).Children(func() {
								ui.Spinner().Style(s.Width(22), s.Height(22)).Label("Loading contact")
								ui.Text("Loading contact...").Style(stSmall)
							})
						}, func() {
							a.loadedContactView()
						})
					})
				})
			})
		})
	})
}

func (a *App) contactRow(ct outlook.Contact) {
	st := a.contacts
	sel := func() bool { return st.selectedID.Get() == ct.EntryID }
	name := strings.TrimSpace(ct.Name)
	if name == "" {
		name = strings.TrimSpace(ct.Email)
	}
	if name == "" {
		name = "Unknown contact"
	}
	ui.Row().Style(
		stRow,
		s.When(sel,
			s.Background(s.Palette.Accent.Alpha(0.13)),
			s.Hover(s.Background(s.Palette.Accent.Alpha(0.18))),
		),
	).Focusable().Role(ui.RoleButton).OnClick(func() {
		a.selectContact(ui.Current(), ct.EntryID)
	}).Children(func() {
		ui.Avatar(name, nil)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(name).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
			if strings.TrimSpace(ct.Email) != "" {
				ui.Text(ct.Email).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			}
		})
	})
}

func (a *App) loadedContactView() {
	st := a.contacts
	ui.Dynamic(func() {
		ct := st.detail.Get()
		name := strings.TrimSpace(ct.Name)
		if name == "" {
			name = strings.TrimSpace(ct.Email)
		}
		if name == "" {
			name = "Unknown contact"
		}
		ui.Column().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Avatar(name, nil).Style(s.Width(52), s.Height(52))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(name).Style(s.FontSize(19), s.FontWeight(s.Bold), s.MaxLines(2))
					if title := joinNonEmpty(" · ", ct.JobTitle, ct.CompanyName); title != "" {
						ui.Text(title).Style(stMuted, s.FontSize(13))
					}
					if strings.TrimSpace(ct.Email) != "" {
						ui.Text(ct.Email).Style(stSmall)
					}
				})
			})
			ui.Divider().Style(s.Background(s.Palette.Border))
			ui.Column().Style(s.Gap(8)).Children(func() {
				contactDetailRow("Email", ct.Email)
				contactDetailRow("Job title", ct.JobTitle)
				contactDetailRow("Department", ct.Department)
				contactDetailRow("Company", ct.CompanyName)
				contactDetailRow("Mobile", ct.MobilePhone)
			})
		})
	})
}

func contactDetailRow(label, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		value = "—"
	}
	ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(10)).Children(func() {
		ui.Text(label).Style(s.Width(92), s.NoShrink(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(s.FontSize(13), s.Grow(1), s.MinWidth(0))
	})
}

func contactCountLabel(n int) string {
	if n == 1 {
		return "1 contact"
	}
	return fmt.Sprintf("%d contacts", n)
}

func joinNonEmpty(sep string, parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}
