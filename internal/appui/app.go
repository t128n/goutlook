package appui

import (
	"context"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"goutlook/internal/outlook"
)

const (
	screenMail     = "mail"
	screenBoard    = "board"
	screenCalendar = "calendar"
	screenContacts = "contacts"
	screenRules    = "rules"
	screenAccount  = "account"
)

// Options configures the app view.
type Options struct {
	// Dev shows a DEV badge in the header for mock/development runs.
	Dev bool
	// Now is the clock the UI uses for date defaults and labels. Nil means
	// time.Now.
	Now func() time.Time
}

// App holds the state of the Goutlook native UI.
type App struct {
	svc  outlook.Service
	opts Options
	now  func() time.Time

	initialOnce sync.Once

	// Shell.
	screen         *ui.Signal[string]
	bannerText     *ui.Signal[string]
	bannerAuth     *ui.Signal[bool]
	profile        *ui.Signal[outlook.Profile]
	profileLoading *ui.Signal[bool]
	profileErr     *ui.Signal[string]
	profileGen     int

	mail     *mailState
	board    *boardState
	cal      *calState
	contacts *contactsState
	rules    *rulesState
	account  *accountState
}

// New makes the app UI on top of the Outlook service.
func New(svc outlook.Service, opts Options) *App {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	a := &App{
		svc:  svc,
		opts: opts,
		now:  now,

		screen:         ui.NewSignal(screenMail),
		bannerText:     ui.NewSignal(""),
		bannerAuth:     ui.NewSignal(false),
		profile:        ui.NewSignal(outlook.Profile{}),
		profileLoading: ui.NewSignal(false),
		profileErr:     ui.NewSignal(""),

		mail:     newMailState(),
		board:    newBoardState(),
		cal:      newCalState(),
		contacts: newContactsState(),
		rules:    newRulesState(),
		account:  newAccountState(),
	}
	return a
}

// CurrentScreen returns the visible screen identifier for analyzers and tests.
func (a *App) CurrentScreen() string {
	return a.screen.Peek()
}

func screenTitle(screen string) string {
	switch screen {
	case screenMail:
		return "Mail"
	case screenBoard:
		return "Board"
	case screenCalendar:
		return "Calendar"
	case screenContacts:
		return "Contacts"
	case screenRules:
		return "Rules"
	case screenAccount:
		return "Account"
	default:
		return "Goutlook"
	}
}

// View is the MyGo view function. Pass it to a window with ui.View(a.View).
func (a *App) View() {
	c := ui.Current()
	a.initialOnce.Do(func() {
		// Start loading in a handler-like posted callback so the view body
		// itself writes no signals.
		c.Post(func() {
			a.loadProfile(c)
			a.loadAccountStatus(c)
			a.loadFolders(c)
		})
	})

	// Clearing the mail search field returns to the folder's message list.
	ui.Watch(a.mail.query.Get, func(q, prev string) {
		if q == "" && prev != "" && a.mail.searchActive.Peek() {
			a.clearMailSearch()
		}
	})
	// Changing the calendar range reloads events if the calendar was visited.
	ui.Watch(a.cal.rng.Get, func(_, _ int) {
		if a.cal.loaded.Peek() {
			a.loadEvents(c)
		}
	})

	ui.Row().Style(stRoot).Children(func() {
		a.navRail()
		ui.Column().Style(stMain).Children(func() {
			a.header()
			a.bannerView()
			ui.Show(func() bool { return a.screen.Get() == screenMail }, a.mailView)
			ui.Show(func() bool { return a.screen.Get() == screenBoard }, func() { a.boardView(c) })
			ui.Show(func() bool { return a.screen.Get() == screenCalendar }, func() { a.calendarView(c) })
			ui.Show(func() bool { return a.screen.Get() == screenContacts }, a.contactsView)
			ui.Show(func() bool { return a.screen.Get() == screenRules }, a.rulesView)
			ui.Show(func() bool { return a.screen.Get() == screenAccount }, a.accountView)
		})
		a.dialogs(c)
	})
}

func (a *App) dialogs(c *ui.Context) {
	a.mailDialogs(c)
	a.boardDialogs(c)
	a.calendarDialogs(c)
	a.rulesDialogs(c)
}

func (a *App) navRail() {
	items := []struct {
		id    string
		icon  *ui.SVG
		label string
	}{
		{screenMail, icMail, "Mail"},
		{screenBoard, icBoard, "Board"},
		{screenCalendar, icCalendar, "Calendar"},
		{screenContacts, icContacts, "Contacts"},
		{screenRules, icRules, "Rules"},
		{screenAccount, icAccount, "Account"},
	}
	ui.Column().Style(stRail).Role(ui.RoleNavigation).Label("Sections").Children(func() {
		ui.Box().Style(stBrand).Children(func() {
			ui.Text("G").Style(stBrandText)
		})
		for _, it := range items {
			it := it
			sel := func() bool { return a.screen.Get() == it.id }
			ui.Column().Style(
				stNavItem,
				s.When(sel,
					s.Background(s.Palette.Accent.Alpha(0.13)),
					s.Hover(s.Background(s.Palette.Accent.Alpha(0.18))),
				),
			).Focusable().Role(ui.RoleButton).Label(it.label).OnClick(func() {
				a.goScreen(ui.Current(), it.id)
			}).Children(func() {
				ui.Icon(it.icon).Style(
					s.Width(19), s.Height(19), s.NoShrink(true),
					s.TextColor(s.Palette.TextMuted),
					s.When(sel, s.TextColor(s.Palette.Accent)),
				)
				ui.Text(it.label).Style(stNavLabel, s.When(sel, s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold)))
			})
		}
	})
}

func (a *App) header() {
	ui.Row().Style(stHeader).Role(ui.RoleBanner).Label("Header").Children(func() {
		ui.Text(func() string { return screenTitle(a.screen.Get()) }).Style(stScreenTitle)
		ui.Spacer()
		ui.Show(func() bool { return a.opts.Dev }, func() {
			ui.Badge("DEV").Style(
				s.Background(s.Palette.Accent),
				s.TextColor(s.Palette.AccentText),
				s.FontWeight(s.Semibold),
			)
		})
		ui.Button("Refresh").Style(stBtnCompact).Tooltip("Refresh this screen").OnClick(func() {
			a.refreshScreen(ui.Current())
		})
		ui.Dynamic(func() {
			p := a.profile.Get()
			name, email := profileStrings(p)
			if name == "" && email == "" {
				return
			}
			ui.Avatar(name, nil)
			ui.Column().Style(s.Gap(0), s.MinWidth(0), s.MaxWidth(180)).Children(func() {
				ui.Text(name).Style(stProfileName)
				ui.Text(email).Style(stProfileMail)
			})
		})
	})
}

func profileStrings(p outlook.Profile) (name, email string) {
	name = strings.TrimSpace(p.DisplayName)
	email = strings.TrimSpace(p.Email)
	if name == "" {
		name = email
	}
	if name == "" {
		name = "Not signed in"
	}
	return name, email
}

func (a *App) bannerView() {
	ui.Show(func() bool { return a.bannerText.Get() != "" }, func() {
		ui.Row().Style(stBanner).Role(ui.RoleAlert).Children(func() {
			ui.Icon(icAlert).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Danger), s.NoShrink(true))
			ui.Text(a.bannerText).Style(stBannerText)
			ui.Show(a.bannerAuth, func() {
				ui.Button("Sign in").Style(stBtnCompact).OnClick(func() {
					a.signInFromBanner(ui.Current())
				})
			})
			ui.Button("Dismiss").Style(stBtnCompact).OnClick(func() {
				a.clearBanner()
			})
		})
	})
}

func (a *App) clearBanner() {
	a.bannerText.Set("")
	a.bannerAuth.Set(false)
}

func (a *App) reportError(c *ui.Context, err error) {
	msg := friendlyError(err)
	a.bannerText.Set(msg)
	a.bannerAuth.Set(outlook.IsAuthError(err))
	c.AddToast(ui.Toast{Title: "Action failed", Description: msg, Type: "error"})
}

func (a *App) goScreen(c *ui.Context, screen string) {
	if a.screen.Peek() == screen {
		return
	}
	a.screen.Set(screen)
	a.ensureScreenLoaded(c, screen)
}

func (a *App) ensureScreenLoaded(c *ui.Context, screen string) {
	switch screen {
	case screenMail:
		if !a.mail.foldersLoaded.Peek() && !a.mail.foldersLoading.Peek() {
			a.loadFolders(c)
		}
	case screenBoard:
		if !a.mail.foldersLoaded.Peek() {
			if !a.mail.foldersLoading.Peek() {
				a.loadFolders(c)
			}
			return
		}
		if a.ensureBoardInitialized() {
			a.loadBoard(c)
		}
	case screenCalendar:
		if !a.cal.loaded.Peek() && !a.cal.loading.Peek() {
			a.loadEvents(c)
		}
	case screenRules:
		if !a.rules.loaded.Peek() && !a.rules.loading.Peek() {
			a.loadRules(c)
		}
	case screenAccount:
		a.ensureAccountLoaded(c)
	}
}

func (a *App) signInFromBanner(c *ui.Context) {
	a.goScreen(c, screenAccount)
	a.signIn(c, false)
}

func (a *App) refreshScreen(c *ui.Context) {
	a.clearBanner()
	switch a.screen.Peek() {
	case screenMail:
		a.loadProfile(c)
		a.loadFolders(c)
		if q := strings.TrimSpace(a.mail.query.Peek()); q != "" && a.mail.searchActive.Peek() {
			a.searchMail(c)
		} else if id := a.mail.selectedFolder.Peek(); id != "" {
			a.loadMailList(c, id)
		}
		if id := a.mail.selectedMailID.Peek(); id != "" {
			a.readMail(c, id)
		}
	case screenBoard:
		a.loadProfile(c)
		a.loadFolders(c)
		if a.ensureBoardInitialized() {
			a.loadBoard(c)
		}
	case screenCalendar:
		a.loadEvents(c)
		if id := a.cal.selectedEventID.Peek(); id != "" {
			a.loadEventDetail(c, id)
		}
	case screenContacts:
		if q := strings.TrimSpace(a.contacts.query.Peek()); q != "" {
			a.searchContacts(c)
		}
	case screenRules:
		a.loadRules(c)
	case screenAccount:
		a.loadProfile(c)
		a.loadAccountStatus(c)
		a.loadHealth(c)
		a.loadGuardrails(c)
	}
}

// load runs fetch on a goroutine and applies its result on the UI thread.
// A generation counter discards stale replies; errors are mapped to a
// friendly message shown inline, in the banner and as an error toast.
func (a *App) load[T any](
	c *ui.Context,
	gen *int,
	loading *ui.Signal[bool],
	errSig *ui.Signal[string],
	fetch func() (T, error),
	apply func(T),
) {
	*gen = *gen + 1
	myGen := *gen
	c.Post(func() {
		if myGen != *gen {
			return
		}
		loading.Set(true)
		errSig.Set("")
		go func() {
			v, err := fetch()
			c.Post(func() {
				if myGen != *gen {
					return
				}
				loading.Set(false)
				if err != nil {
					msg := friendlyError(err)
					errSig.Set(msg)
					a.reportError(c, err)
					return
				}
				apply(v)
			})
		}()
	})
}

func (a *App) loadProfile(c *ui.Context) {
	a.load(c, &a.profileGen, a.profileLoading, a.profileErr,
		func() (outlook.Profile, error) { return a.svc.WhoAmI(context.Background()) },
		func(p outlook.Profile) { a.profile.Set(p) },
	)
}

func (a *App) loadAccountStatus(c *ui.Context) {
	a.load(c, &a.account.statusGen, a.account.statusLoading, a.account.statusErr,
		func() (outlook.AuthStatus, error) { return a.svc.Status(context.Background()) },
		func(st outlook.AuthStatus) {
			a.account.status.Set(st)
			a.account.statusLoaded.Set(true)
		},
	)
}
