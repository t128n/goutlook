package appui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"goutlook/internal/outlook"
)

type calState struct {
	rng     *ui.Signal[int]
	events  *ui.Signal[[]outlook.Event]
	groups  *ui.Signal[[]outlook.DayGroup]
	loading *ui.Signal[bool]
	err     *ui.Signal[string]
	loaded  *ui.Signal[bool]
	gen     int

	selectedEventID *ui.Signal[string]
	detail          *ui.Signal[outlook.EventDetail]
	detailLoading   *ui.Signal[bool]
	detailErr       *ui.Signal[string]
	detailLoaded    *ui.Signal[bool]
	detailGen       int

	freeDuration  *ui.Signal[string]
	freeDays      *ui.Signal[string]
	freeAttendees *ui.Signal[string]
	freeErr       *ui.Signal[string]
	freeSlots     *ui.Signal[[]outlook.FreeSlot]
	freeSearched  *ui.Signal[bool]
	freeLoading   *ui.Signal[bool]
	freeGen       int

	newOpen       *ui.Signal[bool]
	newSubject    *ui.Signal[string]
	newStart      *ui.Signal[string]
	newEnd        *ui.Signal[string]
	newLocation   *ui.Signal[string]
	newAttendees  *ui.Signal[string]
	newBody       *ui.Signal[string]
	newSubjectErr *ui.Signal[string]
	newStartErr   *ui.Signal[string]
	newEndErr     *ui.Signal[string]
	newFormErr    *ui.Signal[string]
	newBusy       *ui.Signal[bool]
	newGen        int

	respondOpen    *ui.Signal[bool]
	respondKind    *ui.Signal[string]
	respondID      *ui.Signal[string]
	respondSubject *ui.Signal[string]
	respondComment *ui.Signal[string]
	respondErr     *ui.Signal[string]
	respondBusy    *ui.Signal[bool]
	respondGen     int

	invitesOpen    *ui.Signal[bool]
	invitesID      *ui.Signal[string]
	invitesSubject *ui.Signal[string]
	invitesErr     *ui.Signal[string]
	invitesBusy    *ui.Signal[bool]
	invitesGen     int
}

func newCalState() *calState {
	return &calState{
		rng:     ui.NewSignal(0),
		events:  newSliceSignal[outlook.Event](),
		groups:  newSliceSignal[outlook.DayGroup](),
		loading: ui.NewSignal(false),
		err:     ui.NewSignal(""),
		loaded:  ui.NewSignal(false),

		selectedEventID: ui.NewSignal(""),
		detail:          ui.NewSignalFunc(outlook.EventDetail{}, nil),
		detailLoading:   ui.NewSignal(false),
		detailErr:       ui.NewSignal(""),
		detailLoaded:    ui.NewSignal(false),

		freeDuration:  ui.NewSignal("30"),
		freeDays:      ui.NewSignal("7"),
		freeAttendees: ui.NewSignal(""),
		freeErr:       ui.NewSignal(""),
		freeSlots:     newSliceSignal[outlook.FreeSlot](),
		freeSearched:  ui.NewSignal(false),
		freeLoading:   ui.NewSignal(false),

		newOpen:       ui.NewSignal(false),
		newSubject:    ui.NewSignal(""),
		newStart:      ui.NewSignal(""),
		newEnd:        ui.NewSignal(""),
		newLocation:   ui.NewSignal(""),
		newAttendees:  ui.NewSignal(""),
		newBody:       ui.NewSignal(""),
		newSubjectErr: ui.NewSignal(""),
		newStartErr:   ui.NewSignal(""),
		newEndErr:     ui.NewSignal(""),
		newFormErr:    ui.NewSignal(""),
		newBusy:       ui.NewSignal(false),

		respondOpen:    ui.NewSignal(false),
		respondKind:    ui.NewSignal("accept"),
		respondID:      ui.NewSignal(""),
		respondSubject: ui.NewSignal(""),
		respondComment: ui.NewSignal(""),
		respondErr:     ui.NewSignal(""),
		respondBusy:    ui.NewSignal(false),

		invitesOpen:    ui.NewSignal(false),
		invitesID:      ui.NewSignal(""),
		invitesSubject: ui.NewSignal(""),
		invitesErr:     ui.NewSignal(""),
		invitesBusy:    ui.NewSignal(false),
	}
}

// ---------- Loading ----------

func (a *App) loadEvents(c *ui.Context) {
	st := a.cal
	days := 7
	if st.rng.Peek() == 1 {
		days = 30
	}
	a.load(c, &st.gen, st.loading, st.err,
		func() ([]outlook.Event, error) {
			return a.svc.ListEvents(context.Background(), outlook.ListEventsOptions{DaysAhead: days, Limit: 100})
		},
		func(evs []outlook.Event) {
			if evs == nil {
				evs = []outlook.Event{}
			}
			st.events.Set(evs)
			st.groups.Set(outlook.GroupEventsByDay(evs, time.Local))
			st.loaded.Set(true)
			if id := st.selectedEventID.Peek(); id != "" {
				found := false
				for _, ev := range evs {
					if ev.EntryID == id {
						found = true
						break
					}
				}
				if !found {
					a.clearEventSelection()
				}
			}
		},
	)
}

func (a *App) clearEventSelection() {
	st := a.cal
	st.detailGen++
	st.selectedEventID.Set("")
	st.detail.Set(outlook.EventDetail{})
	st.detailLoaded.Set(false)
	st.detailLoading.Set(false)
	st.detailErr.Set("")
}

func (a *App) selectEvent(c *ui.Context, entryID string) {
	st := a.cal
	st.selectedEventID.Set(entryID)
	st.detailLoaded.Set(false)
	st.detailErr.Set("")
	st.detail.Set(outlook.EventDetail{})
	a.loadEventDetail(c, entryID)
}

func (a *App) loadEventDetail(c *ui.Context, entryID string) {
	st := a.cal
	a.load(c, &st.detailGen, st.detailLoading, st.detailErr,
		func() (outlook.EventDetail, error) {
			return a.svc.ReadEvent(context.Background(), entryID)
		},
		func(ev outlook.EventDetail) {
			if st.selectedEventID.Peek() != entryID {
				return
			}
			st.detail.Set(ev)
			st.detailLoaded.Set(true)
		},
	)
}

func (a *App) findFreeSlots(c *ui.Context) {
	st := a.cal
	dur, err1 := strconv.Atoi(strings.TrimSpace(st.freeDuration.Peek()))
	days, err2 := strconv.Atoi(strings.TrimSpace(st.freeDays.Peek()))
	if err1 != nil || dur <= 0 {
		st.freeErr.Set("Enter a duration in minutes greater than 0.")
		return
	}
	if err2 != nil || days <= 0 {
		st.freeErr.Set("Enter days ahead as a whole number greater than 0.")
		return
	}
	attendees := outlook.SplitRecipients(st.freeAttendees.Peek())
	st.freeErr.Set("")
	st.freeSlots.Set([]outlook.FreeSlot{})
	st.freeSearched.Set(false)
	st.freeLoading.Set(true)
	a.clearBanner()
	a.load(c, &st.freeGen, st.freeLoading, st.freeErr,
		func() ([]outlook.FreeSlot, error) {
			if len(attendees) > 0 {
				return a.svc.FindFreeSlotsMulti(context.Background(), outlook.FreeSlotsMultiOptions{
					Attendees:       attendees,
					DurationMinutes: dur,
					DaysAhead:       days,
					Limit:           10,
				})
			}
			return a.svc.FindFreeSlots(context.Background(), outlook.FreeSlotsOptions{
				DurationMinutes: dur,
				DaysAhead:       days,
				Limit:           10,
			})
		},
		func(slots []outlook.FreeSlot) {
			if slots == nil {
				slots = []outlook.FreeSlot{}
			}
			st.freeSlots.Set(slots)
			st.freeSearched.Set(true)
		},
	)
}

func defaultEventWindow(now time.Time) (string, string) {
	loc := now.Location()
	y, mo, d := now.Date()
	start := time.Date(y, mo, d+1, 9, 0, 0, 0, loc)
	end := start.Add(time.Hour)
	return start.Format(time.RFC3339), end.Format(time.RFC3339)
}

func (a *App) openNewEvent() {
	st := a.cal
	start, end := defaultEventWindow(a.now())
	st.newSubject.Set("")
	st.newStart.Set(start)
	st.newEnd.Set(end)
	st.newLocation.Set("")
	st.newAttendees.Set("")
	st.newBody.Set("")
	st.newSubjectErr.Set("")
	st.newStartErr.Set("")
	st.newEndErr.Set("")
	st.newFormErr.Set("")
	st.newOpen.Set(true)
}

func (a *App) validateNewEvent() (outlook.CreateEventDraftOptions, bool) {
	st := a.cal
	opts := outlook.CreateEventDraftOptions{
		Subject:   strings.TrimSpace(st.newSubject.Peek()),
		Start:     strings.TrimSpace(st.newStart.Peek()),
		End:       strings.TrimSpace(st.newEnd.Peek()),
		Location:  strings.TrimSpace(st.newLocation.Peek()),
		Body:      st.newBody.Peek(),
		Attendees: outlook.SplitRecipients(st.newAttendees.Peek()),
	}
	err := outlook.ValidateEventDraft(opts)
	subjectErr, startErr, endErr, formErr := "", "", "", ""
	if opts.Subject == "" {
		subjectErr = "Subject is required."
	}
	start, e1 := time.Parse(time.RFC3339, opts.Start)
	if e1 != nil {
		startErr = "Start must be a valid RFC3339 date and time (e.g. 2026-01-05T09:00:00Z)."
	}
	end, e2 := time.Parse(time.RFC3339, opts.End)
	if e2 != nil {
		endErr = "End must be a valid RFC3339 date and time (e.g. 2026-01-05T10:00:00Z)."
	} else if e1 == nil && !end.After(start) {
		endErr = "End must be after the start time."
	}
	if err != nil && subjectErr == "" && startErr == "" && endErr == "" {
		formErr = friendlyError(err)
	}
	st.newSubjectErr.Set(subjectErr)
	st.newStartErr.Set(startErr)
	st.newEndErr.Set(endErr)
	st.newFormErr.Set(formErr)
	return opts, err == nil && subjectErr == "" && startErr == "" && endErr == ""
}

func (a *App) submitNewEvent(c *ui.Context) {
	st := a.cal
	opts, ok := a.validateNewEvent()
	if !ok {
		return
	}
	a.clearBanner()
	a.load(c, &st.newGen, st.newBusy, st.newFormErr,
		func() (string, error) {
			return a.svc.CreateEventDraft(context.Background(), opts)
		},
		func(_ string) {
			st.newOpen.Set(false)
			c.Toast("Event draft created")
			a.loadEvents(c)
		},
	)
}

func (a *App) openRespond(kind string) {
	st := a.cal
	ev := st.detail.Peek()
	id := st.selectedEventID.Peek()
	if id == "" || !st.detailLoaded.Peek() {
		return
	}
	st.respondKind.Set(kind)
	st.respondID.Set(id)
	st.respondSubject.Set(ev.Subject)
	st.respondComment.Set("")
	st.respondErr.Set("")
	st.respondOpen.Set(true)
}

func (a *App) confirmRespond(c *ui.Context) {
	st := a.cal
	id := st.respondID.Peek()
	kind := st.respondKind.Peek()
	if id == "" {
		return
	}
	comment := st.respondComment.Peek()
	a.clearBanner()
	a.load(c, &st.respondGen, st.respondBusy, st.respondErr,
		func() (string, error) {
			return kind, a.svc.RespondMeeting(context.Background(), outlook.RespondMeetingOptions{
				EntryID:      id,
				Response:     kind,
				SendResponse: true,
				Comment:      comment,
				Confirm:      true,
			})
		},
		func(k string) {
			st.respondOpen.Set(false)
			c.Toast("Response sent: " + respondLabel(k))
			a.loadEvents(c)
			if sel := st.selectedEventID.Peek(); sel != "" {
				a.loadEventDetail(c, sel)
			}
		},
	)
}

func (a *App) openInvites() {
	st := a.cal
	ev := st.detail.Peek()
	id := st.selectedEventID.Peek()
	if id == "" || !st.detailLoaded.Peek() {
		return
	}
	st.invitesID.Set(id)
	st.invitesSubject.Set(ev.Subject)
	st.invitesErr.Set("")
	st.invitesOpen.Set(true)
}

func (a *App) confirmInvites(c *ui.Context) {
	st := a.cal
	id := st.invitesID.Peek()
	if id == "" {
		return
	}
	a.clearBanner()
	a.load(c, &st.invitesGen, st.invitesBusy, st.invitesErr,
		func() (string, error) {
			return id, a.svc.SendEventInvites(context.Background(), id, true)
		},
		func(_ string) {
			st.invitesOpen.Set(false)
			c.Toast("Invites sent")
			a.loadEvents(c)
			if sel := st.selectedEventID.Peek(); sel != "" {
				a.loadEventDetail(c, sel)
			}
		},
	)
}

// ---------- Calendar view ----------

func (a *App) calendarView(c *ui.Context) {
	st := a.cal
	ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
		// Agenda column.
		ui.Column().Style(
			s.Width(356), s.MinWidth(250), s.MinHeight(0), s.NoShrink(true),
			s.Background(s.Palette.Surface),
			s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border),
		).Children(func() {
			ui.Row().Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(10, 12),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border), s.NoShrink(true),
			).Children(func() {
				ui.Segmented(st.rng, "7 days", "30 days").Label("Date range")
				ui.Spacer()
				ui.PrimaryButton("New event").Style(stBtnCompact).OnClick(func() { a.openNewEvent() })
			})
			ui.Show(func() bool { return st.err.Get() != "" }, func() {
				ui.Column().Style(s.Padding(12)).Children(func() {
					a.inlineErrorBox(st.err, func() {
						a.clearBanner()
						a.loadEvents(ui.Current())
					})
				})
			}, func() {
				ui.Show(func() bool { return !st.loaded.Get() }, func() {
					ui.Column().Style(stEmpty).Children(func() {
						ui.Spinner().Style(s.Width(22), s.Height(22)).Label("Loading events")
						ui.Text("Loading events...").Style(stSmall)
					})
				}, func() {
					ui.Show(func() bool { return len(st.events.Get()) == 0 }, func() {
						ui.Column().Style(stEmpty).Children(func() {
							ui.Icon(icCalendar).Style(s.Width(30), s.Height(30), s.TextColor(s.Palette.TextMuted))
							ui.Text("No events in this range").Style(stEmptyTitle)
							ui.Text("Choose 30 days to look further ahead, or create a new event draft.").Style(stEmptyBody)
						})
					}, func() {
						ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(8, 10, 12, 10)).Children(func() {
							ui.Column().Style(s.Gap(4)).Children(func() {
								ui.For(st.groups, func(g outlook.DayGroup) string { return g.Day.Format("2006-01-02") }, func(g outlook.DayGroup) {
									ui.Column().Style(s.Gap(2), s.Padding(0, 0, 6, 0)).Children(func() {
										ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
											ui.Text(g.Label).Style(stDayHeader, s.Grow(1))
											ui.Text(fmt.Sprintf("%d", len(g.Events))).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
										})
										for _, ev := range g.Events {
											a.eventRow(ev)
										}
									})
								})
							})
						})
					})
				})
			})
		})

		// Detail + free-time column.
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(14, 16, 8, 16)).Children(func() {
				ui.Column().Style(stCard, s.Grow(1), s.MinHeight(0), s.Padding(14)).Children(func() {
					a.eventDetailView(c)
				})
			})
			ui.Column().Style(s.NoShrink(true), s.Padding(0, 16, 14, 16)).Children(func() {
				a.freeSlotsCard(c)
			})
		})
	})
}

func (a *App) eventRow(ev outlook.Event) {
	st := a.cal
	sel := func() bool { return st.selectedEventID.Get() == ev.EntryID }
	subject := strings.TrimSpace(ev.Subject)
	if subject == "" {
		subject = "(no subject)"
	}
	ui.Row().Style(
		stRow,
		s.Align(s.Start),
		s.Gap(8),
		s.When(sel,
			s.Background(s.Palette.Accent.Alpha(0.13)),
			s.Hover(s.Background(s.Palette.Accent.Alpha(0.18))),
		),
	).Focusable().Role(ui.RoleButton).OnClick(func() {
		a.selectEvent(ui.Current(), ev.EntryID)
	}).Children(func() {
		ui.Column().Style(s.Width(56), s.NoShrink(true), s.Gap(2)).Children(func() {
			ui.Text(eventStartClock(ev)).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent), s.SingleLine(true))
			ui.Text(eventDurationLabel(ev)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(subject).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontWeight(s.Medium), s.FontSize(12))
				if label, col := responseBadgeParts(ev.ResponseStatus); label != "" {
					ui.Badge(label).Style(toneBadge(col))
				}
			})
			if strings.TrimSpace(ev.Location) != "" {
				ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Icon(icPin).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					ui.Text(ev.Location).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
				})
			}
		})
	})
}

func (a *App) eventDetailView(c *ui.Context) {
	st := a.cal
	ui.Show(func() bool { return st.selectedEventID.Get() == "" }, func() {
		ui.Column().Style(stEmpty).Children(func() {
			ui.Icon(icCalendar).Style(s.Width(32), s.Height(32), s.TextColor(s.Palette.TextMuted))
			ui.Text("Select an event to see details").Style(stEmptyTitle)
			ui.Text("Pick an event from the agenda on the left to view its details and respond.").Style(stEmptyBody)
		})
	}, func() {
		ui.Show(func() bool { return st.detailErr.Get() != "" }, func() {
			a.inlineErrorBox(st.detailErr, func() {
				a.clearBanner()
				if id := st.selectedEventID.Peek(); id != "" {
					a.loadEventDetail(ui.Current(), id)
				}
			})
		}, func() {
			ui.Show(func() bool { return !st.detailLoaded.Get() }, func() {
				ui.Column().Style(stEmpty).Children(func() {
					ui.Spinner().Style(s.Width(22), s.Height(22)).Label("Loading event")
					ui.Text("Loading event...").Style(stSmall)
				})
			}, func() {
				a.loadedEventDetail(c)
			})
		})
	})
}

func (a *App) loadedEventDetail(c *ui.Context) {
	st := a.cal
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(8)).Children(func() {
		ui.Dynamic(func() {
			ev := st.detail.Get()
			subj := strings.TrimSpace(ev.Subject)
			if subj == "" {
				subj = "(no subject)"
			}
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8)).Children(func() {
				ui.Text(subj).Style(s.FontSize(17), s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.MaxLines(2))
				if label, col := responseBadgeParts(ev.ResponseStatus); label != "" {
					ui.Badge(label).Style(toneBadge(col))
				}
			})
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Icon(icClock).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				ui.Text(formatEventFullTime(ev.Start, ev.End, ev.IsAllDay)).Style(stSmall)
			})
			if strings.TrimSpace(ev.Location) != "" {
				ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Icon(icPin).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					ui.Text(ev.Location).Style(stSmall, s.SingleLine(true))
				})
			}
			if strings.TrimSpace(ev.Organizer) != "" {
				ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Icon(icUsers).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					ui.Text("Organizer: "+ev.Organizer).Style(stSmall, s.SingleLine(true))
				})
			}
		})
		ui.Divider().Style(s.Background(s.Palette.Border))
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Gap(10), s.Padding(0, 0, 6, 0)).Children(func() {
				ui.Dynamic(func() {
					ev := st.detail.Get()
					if strings.TrimSpace(ev.Body) == "" {
						ui.Text("No description provided.").Style(stSmall)
						return
					}
					ui.Text(ev.Body).Style(s.FontSize(13), s.LineHeight(1.4)).Selectable()
				})
				ui.Dynamic(func() {
					ev := st.detail.Get()
					if len(ev.Attendees) == 0 {
						return
					}
					ui.Column().Style(s.Gap(5)).Children(func() {
						ui.Text(fmt.Sprintf("Attendees (%d)", len(ev.Attendees))).Style(stFieldLabel)
						for _, at := range ev.Attendees {
							at := at
							name := strings.TrimSpace(at.Name)
							if name == "" {
								name = at.Address
							}
							if name == "" {
								name = "Guest"
							}
							ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Avatar(name, nil).Style(s.Width(22), s.Height(22))
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(0)).Children(func() {
									ui.Text(name).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true))
									if at.Address != "" && at.Address != name {
										ui.Text(at.Address).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
									}
								})
								if label, col := responseBadgeParts(at.ResponseStatus); label != "" {
									ui.Badge(label).Style(toneBadge(col))
								}
							})
						}
					})
				})
			})
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.Wrap(true), s.NoShrink(true)).Children(func() {
			ui.PrimaryButton("Accept").Style(stBtnCompact).OnClick(func() { a.openRespond("accept") })
			ui.Button("Tentative").Style(stBtnCompact).OnClick(func() { a.openRespond("tentative") })
			ui.Button("Decline").Style(stBtnCompact).OnClick(func() { a.openRespond("decline") })
			ui.Spacer()
			ui.Button("Send invites").Style(stBtnCompact).OnClick(func() { a.openInvites() })
		})
	})
}

func (a *App) freeSlotsCard(c *ui.Context) {
	st := a.cal
	ui.Column().Style(stCard, s.Padding(12, 14), s.Gap(8), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(icClock).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			ui.Text("Find free time").Style(stCardTitle)
			ui.Spacer()
			ui.Show(st.freeLoading, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Finding free slots")
			})
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.End), s.Wrap(true)).Children(func() {
			fieldBlock("Duration (min)", func() {
				ui.TextInput(st.freeDuration).Label("Free slot duration").Style(s.Width(76))
			}, nil)
			fieldBlock("Days ahead", func() {
				ui.TextInput(st.freeDays).Label("Free slot days").Style(s.Width(64))
			}, nil)
			ui.Column().Style(s.Grow(1), s.MinWidth(120), s.Gap(4)).Children(func() {
				ui.Text("Attendees (optional)").Style(stFieldLabel)
				ui.TextInput(st.freeAttendees).Placeholder("alice@example.com, bob@example.com").Label("Free slot attendees").Style(s.Width(s.Fill))
			})
			ui.PrimaryButton("Find free slots").Style(stBtnCompact).OnClick(func() { a.findFreeSlots(c) })
		})
		ui.Show(func() bool { return st.freeErr.Get() != "" }, func() {
			ui.Text(st.freeErr).Style(stFieldErr)
		})
		ui.Show(st.freeSearched, func() {
			ui.Show(func() bool { return len(st.freeSlots.Get()) == 0 }, func() {
				ui.Text("No free slots found for that window.").Style(stSmall)
			}, func() {
				ui.ScrollView().Style(s.MaxHeight(84), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.For(st.freeSlots, func(slot outlook.FreeSlot) string { return slot.Start + "|" + slot.End }, func(slot outlook.FreeSlot) {
							ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(3, 8), s.Radius(6), s.Background(s.Palette.Background)).Children(func() {
								ui.Icon(icCheck).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Success), s.NoShrink(true))
								ui.Text(formatSlotRange(slot.Start, slot.End)).Style(s.FontSize(12), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
							})
						})
					})
				})
			})
		})
	})
}

// ---------- Dialogs ----------

func (a *App) calendarDialogs(c *ui.Context) {
	st := a.cal

	ui.Dialog(st.newOpen, func(panel ui.Element) {
		panel.Label("New event").Style(s.Width(520), s.MaxWidth(600))
		ui.Text("New event").Style(s.FontSize(17), s.FontWeight(s.Bold))
		fieldBlock("Subject", func() {
			ui.TextInput(st.newSubject).Placeholder("Meeting title").Label("Event subject").Style(s.Width(s.Fill))
		}, st.newSubjectErr)
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				fieldBlock("Start (RFC3339)", func() {
					ui.TextInput(st.newStart).Placeholder("2026-01-05T09:00:00Z").Label("Event start").Style(s.Width(s.Fill))
				}, st.newStartErr)
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				fieldBlock("End (RFC3339)", func() {
					ui.TextInput(st.newEnd).Placeholder("2026-01-05T10:00:00Z").Label("Event end").Style(s.Width(s.Fill))
				}, st.newEndErr)
			})
		})
		ui.Text("Times use RFC3339, e.g. 2026-01-05T09:00:00Z or 2026-01-05T09:00:00+01:00.").Style(stHint)
		fieldBlock("Location", func() {
			ui.TextInput(st.newLocation).Placeholder("Optional").Label("Event location").Style(s.Width(s.Fill))
		}, nil)
		fieldBlock("Attendees", func() {
			ui.TextInput(st.newAttendees).Placeholder("alice@example.com, bob@example.com").Label("Event attendees").Style(s.Width(s.Fill))
		}, nil)
		fieldBlock("Description", func() {
			ui.TextArea(st.newBody).Placeholder("Optional agenda or notes").Label("Event description").Style(s.Width(s.Fill), s.Height(76), s.MinHeight(60))
		}, nil)
		ui.Show(func() bool { return st.newFormErr.Get() != "" }, func() {
			ui.Text(st.newFormErr).Style(stFieldErr)
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
			ui.Show(st.newBusy, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Creating event draft")
			})
			ui.Button("Cancel").Style(stBtnCompact).OnClick(func() { st.newOpen.Set(false) })
			ui.PrimaryButton("Create draft").Style(stBtnCompact).Disabled(st.newBusy).OnClick(func() { a.submitNewEvent(c) })
		})
	})

	ui.Dialog(st.respondOpen, func(panel ui.Element) {
		panel.Label("Respond to invite").Style(s.Width(420), s.MaxWidth(480))
		ui.Text("Respond to invite").Style(s.FontSize(17), s.FontWeight(s.Bold))
		ui.Text(func() string {
			return fmt.Sprintf("Send \"%s\" for \"%s\"?", respondLabel(st.respondKind.Get()), st.respondSubject.Get())
		}).Style(stSmallText, s.MaxLines(3))
		fieldBlock("Comment (optional)", func() {
			ui.TextInput(st.respondComment).Placeholder("Add a note to the organizer").Label("Response comment").Style(s.Width(s.Fill))
		}, nil)
		ui.Show(func() bool { return st.respondErr.Get() != "" }, func() {
			ui.Text(st.respondErr).Style(stFieldErr)
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
			ui.Show(st.respondBusy, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Sending response")
			})
			ui.Button("Cancel").Style(stBtnCompact).OnClick(func() { st.respondOpen.Set(false) })
			ui.PrimaryButton("Send response").Style(stBtnCompact).Disabled(st.respondBusy).OnClick(func() { a.confirmRespond(c) })
		})
	})

	ui.Dialog(st.invitesOpen, func(panel ui.Element) {
		panel.Label("Send invites").Style(s.Width(420), s.MaxWidth(480))
		ui.Text("Send invites").Style(s.FontSize(17), s.FontWeight(s.Bold))
		ui.Text(func() string {
			return fmt.Sprintf("Send meeting invites for \"%s\"?", st.invitesSubject.Get())
		}).Style(stSmallText, s.MaxLines(3))
		ui.Text("Attendees will receive an invitation email.").Style(stHint)
		ui.Show(func() bool { return st.invitesErr.Get() != "" }, func() {
			ui.Text(st.invitesErr).Style(stFieldErr)
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
			ui.Show(st.invitesBusy, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Sending invites")
			})
			ui.Button("Cancel").Style(stBtnCompact).OnClick(func() { st.invitesOpen.Set(false) })
			ui.PrimaryButton("Send invites now").Style(stBtnCompact).Disabled(st.invitesBusy).OnClick(func() { a.confirmInvites(c) })
		})
	})
}

// ---------- Helpers ----------

func respondLabel(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "accept", "accepted":
		return "Accept"
	case "tentative", "tentativelyaccepted":
		return "Tentative"
	case "decline", "declined":
		return "Decline"
	default:
		return kind
	}
}

func responseBadgeParts(status string) (string, s.Color) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "none", "notresponded", "not responded":
		return "", s.Palette.TextMuted
	case "accepted", "accept":
		return "Accepted", s.Palette.Success
	case "declined", "decline":
		return "Declined", s.Palette.Danger
	case "tentative", "tentativelyaccepted", "tentatively accepted":
		return "Tentative", s.Palette.Warning
	case "organizer":
		return "Organizer", s.Palette.Accent
	default:
		return status, s.Palette.TextMuted
	}
}

func toneBadge(col s.Color) s.Attr {
	return s.Of(
		s.Padding(1, 7),
		s.Radius(999),
		s.Background(col.Alpha(0.14)),
		s.TextColor(col),
		s.FontSize(11),
		s.FontWeight(s.Semibold),
	)
}

func parseEventTime(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		t, err = time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return time.Time{}, false
		}
	}
	return t.Local(), true
}

func eventStartClock(ev outlook.Event) string {
	if ev.IsAllDay {
		return "All day"
	}
	t, ok := parseEventTime(ev.Start)
	if !ok {
		return ev.Start
	}
	return t.Format("15:04")
}

func eventDurationLabel(ev outlook.Event) string {
	if ev.IsAllDay {
		return "All day"
	}
	st, ok1 := parseEventTime(ev.Start)
	en, ok2 := parseEventTime(ev.End)
	if !ok1 || !ok2 {
		return ""
	}
	if st.Format("2006-01-02") == en.Format("2006-01-02") {
		return en.Format("15:04")
	}
	return en.Format("Jan 2 15:04")
}

func formatEventFullTime(startRaw, endRaw string, allDay bool) string {
	st, ok1 := parseEventTime(startRaw)
	if !ok1 {
		if startRaw == "" {
			return "Time not set"
		}
		return startRaw
	}
	if allDay {
		return st.Format("Mon, Jan 2") + " - All day"
	}
	en, ok2 := parseEventTime(endRaw)
	if !ok2 {
		return st.Format("Mon, Jan 2 - 15:04")
	}
	if st.Format("2006-01-02") == en.Format("2006-01-02") {
		return st.Format("Mon, Jan 2 - 15:04") + " - " + en.Format("15:04")
	}
	return st.Format("Mon, Jan 2 - 15:04") + " - " + en.Format("Mon, Jan 2 - 15:04")
}

func formatSlotRange(startRaw, endRaw string) string {
	st, ok1 := parseEventTime(startRaw)
	en, ok2 := parseEventTime(endRaw)
	if !ok1 {
		return startRaw
	}
	if !ok2 {
		return st.Format("Mon, Jan 2 - 15:04")
	}
	if st.Format("2006-01-02") == en.Format("2006-01-02") {
		return st.Format("Mon, Jan 2 - 15:04") + " - " + en.Format("15:04")
	}
	return st.Format("Mon, Jan 2 - 15:04") + " - " + en.Format("Mon, Jan 2 - 15:04")
}
