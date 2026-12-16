package appui

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"goutlook/internal/outlook"
)

type accountState struct {
	status        *ui.Signal[outlook.AuthStatus]
	statusLoading *ui.Signal[bool]
	statusErr     *ui.Signal[string]
	statusLoaded  *ui.Signal[bool]
	statusGen     int

	health        *ui.Signal[outlook.Health]
	healthLoading *ui.Signal[bool]
	healthErr     *ui.Signal[string]
	healthLoaded  *ui.Signal[bool]
	healthGen     int

	guardrails        *ui.Signal[outlook.Guardrails]
	guardrailsLoading *ui.Signal[bool]
	guardrailsErr     *ui.Signal[string]
	guardrailsLoaded  *ui.Signal[bool]
	guardrailsGen     int

	loginBusy    *ui.Signal[bool]
	loginErr     *ui.Signal[string]
	loginMessage *ui.Signal[string]
	loginGen     int
}

func newAccountState() *accountState {
	return &accountState{
		status:        ui.NewSignal(outlook.AuthStatus{}),
		statusLoading: ui.NewSignal(false),
		statusErr:     ui.NewSignal(""),
		statusLoaded:  ui.NewSignal(false),

		health:        ui.NewSignal(outlook.Health{}),
		healthLoading: ui.NewSignal(false),
		healthErr:     ui.NewSignal(""),
		healthLoaded:  ui.NewSignal(false),

		guardrails:        ui.NewSignal(outlook.Guardrails{}),
		guardrailsLoading: ui.NewSignal(false),
		guardrailsErr:     ui.NewSignal(""),
		guardrailsLoaded:  ui.NewSignal(false),

		loginBusy:    ui.NewSignal(false),
		loginErr:     ui.NewSignal(""),
		loginMessage: ui.NewSignal(""),
	}
}

func (a *App) ensureAccountLoaded(c *ui.Context) {
	st := a.account
	if !st.healthLoaded.Peek() && !st.healthLoading.Peek() {
		a.loadHealth(c)
	}
	if !st.guardrailsLoaded.Peek() && !st.guardrailsLoading.Peek() {
		a.loadGuardrails(c)
	}
	if !st.statusLoaded.Peek() && !st.statusLoading.Peek() {
		a.loadAccountStatus(c)
	}
}

func (a *App) loadHealth(c *ui.Context) {
	st := a.account
	a.load(c, &st.healthGen, st.healthLoading, st.healthErr,
		func() (outlook.Health, error) { return a.svc.Health(context.Background()) },
		func(h outlook.Health) {
			st.health.Set(h)
			st.healthLoaded.Set(true)
		},
	)
}

func (a *App) loadGuardrails(c *ui.Context) {
	st := a.account
	a.load(c, &st.guardrailsGen, st.guardrailsLoading, st.guardrailsErr,
		func() (outlook.Guardrails, error) { return a.svc.Guardrails(context.Background()) },
		func(g outlook.Guardrails) {
			st.guardrails.Set(g)
			st.guardrailsLoaded.Set(true)
		},
	)
}

func (a *App) signIn(c *ui.Context, force bool) {
	st := a.account
	a.clearBanner()
	st.loginMessage.Set("")
	a.load(c, &st.loginGen, st.loginBusy, st.loginErr,
		func() (outlook.LoginResult, error) { return a.svc.Login(context.Background(), force) },
		func(res outlook.LoginResult) {
			msg := strings.TrimSpace(res.Message)
			if msg == "" {
				if strings.TrimSpace(res.Status) != "" {
					msg = "Sign in complete (" + res.Status + ")."
				} else {
					msg = "Signed in."
				}
			}
			st.loginMessage.Set(msg)
			c.Toast("Signed in")
			a.loadAccountStatus(c)
			a.loadHealth(c)
			a.loadGuardrails(c)
			a.loadProfile(c)
			a.loadFolders(c)
		},
	)
}

func (a *App) accountView() {
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Padding(14, 16)).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(12)).Children(func() {
				a.profileCard()
				a.healthCard()
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(12)).Children(func() {
				a.accountSessionCard()
				a.guardrailsCard()
			})
		})
	})
}

func (a *App) profileCard() {
	ui.Column().Style(stCard).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text("Profile").Style(stCardTitle)
			ui.Spacer()
			ui.Show(a.profileLoading, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Loading profile")
			})
		})
		ui.Dynamic(func() {
			if a.profileErr.Get() != "" {
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Text(a.profileErr).Style(stFieldErr)
					ui.Button("Retry").Style(stBtnCompact).OnClick(func() {
						a.clearBanner()
						a.loadProfile(ui.Current())
					})
				})
				return
			}
			p := a.profile.Get()
			name, email := profileStrings(p)
			signedIn := strings.TrimSpace(p.DisplayName) != "" || strings.TrimSpace(p.Email) != ""
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Avatar(name, nil).Style(s.Width(42), s.Height(42))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(name).Style(s.FontSize(15), s.FontWeight(s.Bold), s.SingleLine(true))
					if email != "" {
						ui.Text(email).Style(stSmall, s.SingleLine(true))
					}
				})
			})
			if signedIn {
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Badge(fmt.Sprintf("%d unread", p.InboxUnread)).Style(toneBadge(s.Palette.Accent))
					ui.Text(fmt.Sprintf("%d messages in inbox", p.InboxTotal)).Style(stSmall)
				})
			} else {
				ui.Text("Not signed in. Use Sign in on the right to authenticate with Outlook.").Style(stSmall)
			}
		})
	})
}

func (a *App) accountSessionCard() {
	st := a.account
	ui.Column().Style(stCard).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text("Session").Style(stCardTitle)
			ui.Spacer()
			ui.Show(st.statusLoading, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Loading session status")
			})
			ui.Dynamic(func() {
				stt := st.status.Get()
				label, col := authBadgeParts(stt)
				ui.Badge(label).Style(toneBadge(col))
			})
		})
		ui.Show(func() bool { return st.statusErr.Get() != "" }, func() {
			a.inlineErrorBox(st.statusErr, func() {
				a.clearBanner()
				a.loadAccountStatus(ui.Current())
			})
		}, func() {
			ui.Dynamic(func() {
				stt := st.status.Get()
				ui.Column().Style(s.Gap(4)).Children(func() {
					infoRow("Status", authStatusText(stt))
					infoRow("Outlook token", tokenLine(stt.OutlookToken, stt.OutlookExpiry))
					infoRow("Graph token", tokenLine(stt.GraphToken, stt.GraphExpiry))
					infoRow("Substrate token", yesNo(stt.SubstrateToken))
				})
			})
		})
		ui.Show(func() bool { return st.loginErr.Get() != "" }, func() {
			ui.Text(st.loginErr).Style(stFieldErr)
		})
		ui.Show(func() bool { return st.loginMessage.Get() != "" }, func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Icon(icCheck).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Success), s.NoShrink(true))
				ui.Text(st.loginMessage).Style(s.FontSize(12), s.TextColor(s.Palette.Success))
			})
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Show(st.loginBusy, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Signing in")
			})
			ui.Button("Force sign in").Style(stBtnCompact).Disabled(st.loginBusy).OnClick(func() {
				a.signIn(ui.Current(), true)
			})
			ui.PrimaryButton("Sign in").Style(stBtnCompact).Disabled(st.loginBusy).OnClick(func() {
				a.signIn(ui.Current(), false)
			})
		})
	})
}

func (a *App) healthCard() {
	st := a.account
	ui.Column().Style(stCard).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text("Health").Style(stCardTitle)
			ui.Spacer()
			ui.Show(st.healthLoading, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Checking health")
			})
		})
		ui.Show(func() bool { return st.healthErr.Get() != "" }, func() {
			a.inlineErrorBox(st.healthErr, func() {
				a.clearBanner()
				a.loadHealth(ui.Current())
			})
		}, func() {
			ui.Show(func() bool { return !st.healthLoaded.Get() }, func() {
				ui.Text("Checking Outlook health...").Style(stSmall)
			}, func() {
				ui.Dynamic(func() {
					h := st.health.Get()
					ui.Column().Style(s.Gap(4)).Children(func() {
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Text("Status").Style(s.Width(112), s.NoShrink(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
							label, col := healthBadgeParts(h.Status)
							ui.Badge(label).Style(toneBadge(col))
						})
						infoRow("Version", nonEmptyOr(h.Version, "unknown"))
						infoRow("Platform", nonEmptyOr(h.Platform, "unknown"))
						infoRow("Session present", yesNo(h.SessionPresent))
						infoRow("Token valid", yesNo(h.TokenValid))
						if strings.TrimSpace(h.TokenExpiry) != "" {
							infoRow("Token expiry", h.TokenExpiry)
						}
					})
				})
			})
		})
	})
}

func (a *App) guardrailsCard() {
	st := a.account
	ui.Column().Style(stCard).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icShield).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			ui.Text("Guardrails").Style(stCardTitle)
			ui.Spacer()
			ui.Show(st.guardrailsLoading, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Loading guardrails")
			})
		})
		ui.Show(func() bool { return st.guardrailsErr.Get() != "" }, func() {
			a.inlineErrorBox(st.guardrailsErr, func() {
				a.clearBanner()
				a.loadGuardrails(ui.Current())
			})
		}, func() {
			ui.Show(func() bool { return !st.guardrailsLoaded.Get() }, func() {
				ui.Text("Checking sending guardrails...").Style(stSmall)
			}, func() {
				ui.Dynamic(func() {
					g := st.guardrails.Get()
					ui.Column().Style(s.Gap(6)).Children(func() {
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
							if g.AllowSendDirect {
								ui.Badge("Sending enabled").Style(toneBadge(s.Palette.Success))
							} else {
								ui.Badge("Sending disabled").Style(toneBadge(s.Palette.Danger))
							}
							ui.Text("allow_send_direct").Style(stMono)
							ui.Text(fmt.Sprintf("%t", g.AllowSendDirect)).Style(s.FontSize(12), s.FontWeight(s.Semibold))
						})
						if g.AllowSendDirect {
							ui.Text("Outbound sending is allowed. Replies and new messages are sent only after you confirm.").Style(stSmallText)
						} else {
							ui.Text(msgAllowSendDisabled).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
						}
						if strings.TrimSpace(g.Policy) != "" {
							ui.Column().Style(s.Gap(2)).Children(func() {
								ui.Text("Policy").Style(stFieldLabel)
								ui.Text(g.Policy).Style(stMono, s.MaxLines(6))
							})
						}
					})
				})
			})
		})
	})
}

// ---------- Helpers ----------

func infoRow(label, value string) {
	ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8)).Children(func() {
		ui.Text(label).Style(s.Width(112), s.NoShrink(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(s.FontSize(12), s.Grow(1), s.MinWidth(0))
	})
}

func nonEmptyOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func yesNo(b bool) string {
	if b {
		return "Yes"
	}
	return "No"
}

func tokenLine(present bool, expiry string) string {
	out := yesNo(present)
	if present && strings.TrimSpace(expiry) != "" {
		out += " (expires " + expiry + ")"
	}
	return out
}

func authStatusText(st outlook.AuthStatus) string {
	if strings.TrimSpace(st.Status) != "" {
		return st.Status
	}
	if st.HasSession {
		return "AUTHENTICATED"
	}
	return "NOT_AUTHENTICATED"
}

func authBadgeParts(st outlook.AuthStatus) (string, s.Color) {
	raw := strings.ToUpper(strings.TrimSpace(st.Status))
	switch {
	case strings.Contains(raw, "NOT_AUTHENTICATED"), strings.Contains(raw, "AUTH_REQUIRED"), raw == "NONE":
		return "Not signed in", s.Palette.Danger
	case strings.Contains(raw, "NEEDS_REFRESH"), strings.Contains(raw, "EXPIRED"):
		return "Needs refresh", s.Palette.Warning
	case raw == "AUTHENTICATED", raw == "OK", raw == "AUTHENTICATED_OK":
		return "Authenticated", s.Palette.Success
	}
	if st.HasSession {
		return "Authenticated", s.Palette.Success
	}
	return "Not signed in", s.Palette.Danger
}

func healthBadgeParts(status string) (string, s.Color) {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "OK":
		return "OK", s.Palette.Success
	case "AUTH_REQUIRED":
		return "Sign in required", s.Palette.Danger
	case "NEEDS_REFRESH":
		return "Needs refresh", s.Palette.Warning
	case "":
		return "Unknown", s.Palette.TextMuted
	default:
		return status, s.Palette.TextMuted
	}
}
