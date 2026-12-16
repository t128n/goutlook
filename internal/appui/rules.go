package appui

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"goutlook/internal/outlook"
)

const (
	defaultRuleConditions = `{"fromAddresses":[{"emailAddress":{"address":"news@example.com"}}]}`
	defaultRuleActions    = `{"moveToFolder":"Archive"}`
)

type rulesState struct {
	list    *ui.Signal[[]outlook.Rule]
	loading *ui.Signal[bool]
	err     *ui.Signal[string]
	loaded  *ui.Signal[bool]
	gen     int

	toggleBusy *ui.Signal[bool]
	toggleErr  *ui.Signal[string]
	toggleGen  int

	deleteOpen *ui.Signal[bool]
	deleteID   *ui.Signal[string]
	deleteName *ui.Signal[string]
	deleteErr  *ui.Signal[string]
	deleteBusy *ui.Signal[bool]
	deleteGen  int

	newOpen       *ui.Signal[bool]
	newName       *ui.Signal[string]
	newSequence   *ui.Signal[string]
	newConditions *ui.Signal[string]
	newActions    *ui.Signal[string]
	newNameErr    *ui.Signal[string]
	newSeqErr     *ui.Signal[string]
	newCondErr    *ui.Signal[string]
	newActErr     *ui.Signal[string]
	newFormErr    *ui.Signal[string]
	newBusy       *ui.Signal[bool]
	newGen        int
}

func newRulesState() *rulesState {
	return &rulesState{
		list:    newSliceSignal[outlook.Rule](),
		loading: ui.NewSignal(false),
		err:     ui.NewSignal(""),
		loaded:  ui.NewSignal(false),

		toggleBusy: ui.NewSignal(false),
		toggleErr:  ui.NewSignal(""),

		deleteOpen: ui.NewSignal(false),
		deleteID:   ui.NewSignal(""),
		deleteName: ui.NewSignal(""),
		deleteErr:  ui.NewSignal(""),
		deleteBusy: ui.NewSignal(false),

		newOpen:       ui.NewSignal(false),
		newName:       ui.NewSignal(""),
		newSequence:   ui.NewSignal("1"),
		newConditions: ui.NewSignal(defaultRuleConditions),
		newActions:    ui.NewSignal(defaultRuleActions),
		newNameErr:    ui.NewSignal(""),
		newSeqErr:     ui.NewSignal(""),
		newCondErr:    ui.NewSignal(""),
		newActErr:     ui.NewSignal(""),
		newFormErr:    ui.NewSignal(""),
		newBusy:       ui.NewSignal(false),
	}
}

func (a *App) loadRules(c *ui.Context) {
	st := a.rules
	a.load(c, &st.gen, st.loading, st.err,
		func() ([]outlook.Rule, error) {
			return a.svc.ListRules(context.Background())
		},
		func(rs []outlook.Rule) {
			if rs == nil {
				rs = []outlook.Rule{}
			}
			st.list.Set(rs)
			st.loaded.Set(true)
		},
	)
}

func (a *App) toggleRule(c *ui.Context, r outlook.Rule) {
	st := a.rules
	enabled := !r.IsEnabled
	a.clearBanner()
	a.load(c, &st.toggleGen, st.toggleBusy, st.toggleErr,
		func() (bool, error) {
			return enabled, a.svc.ToggleRule(context.Background(), r.ID, enabled, true)
		},
		func(on bool) {
			if on {
				c.Toast("Rule enabled")
			} else {
				c.Toast("Rule disabled")
			}
			a.loadRules(c)
		},
	)
}

func (a *App) openDeleteRule(r outlook.Rule) {
	st := a.rules
	name := strings.TrimSpace(r.DisplayName)
	if name == "" {
		name = r.ID
	}
	st.deleteID.Set(r.ID)
	st.deleteName.Set(name)
	st.deleteErr.Set("")
	st.deleteOpen.Set(true)
}

func (a *App) confirmDeleteRule(c *ui.Context) {
	st := a.rules
	id := st.deleteID.Peek()
	if id == "" {
		return
	}
	a.clearBanner()
	a.load(c, &st.deleteGen, st.deleteBusy, st.deleteErr,
		func() (string, error) {
			return id, a.svc.DeleteRule(context.Background(), id, true)
		},
		func(_ string) {
			st.deleteOpen.Set(false)
			st.deleteID.Set("")
			c.Toast("Rule deleted")
			a.loadRules(c)
		},
	)
}

func (a *App) openNewRule() {
	st := a.rules
	st.newName.Set("")
	st.newSequence.Set("1")
	st.newConditions.Set(defaultRuleConditions)
	st.newActions.Set(defaultRuleActions)
	st.newNameErr.Set("")
	st.newSeqErr.Set("")
	st.newCondErr.Set("")
	st.newActErr.Set("")
	st.newFormErr.Set("")
	st.newOpen.Set(true)
}

func parseJSONObject(raw string) (map[string]any, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, false
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(trimmed), &m); err != nil {
		return nil, false
	}
	if m == nil {
		return nil, false
	}
	return m, true
}

func (a *App) validateNewRule() (outlook.CreateRuleOptions, bool) {
	st := a.rules
	name := strings.TrimSpace(st.newName.Peek())
	seqRaw := strings.TrimSpace(st.newSequence.Peek())
	condRaw := st.newConditions.Peek()
	actRaw := st.newActions.Peek()

	nameErr, seqErr, condErr, actErr, formErr := "", "", "", "", ""
	if name == "" {
		nameErr = "Rule name is required."
	}
	seq, seqOK := 0, false
	if n, err := strconv.Atoi(seqRaw); err == nil && n >= 1 && n <= 100 {
		seq, seqOK = n, true
	} else {
		seqErr = "Sequence must be a whole number from 1 to 100."
	}
	cond, condOK := parseJSONObject(condRaw)
	if !condOK {
		condErr = "Conditions must be a valid JSON object."
	}
	act, actOK := parseJSONObject(actRaw)
	if !actOK {
		actErr = "Actions must be a valid JSON object."
	}
	if nameErr == "" && seqErr == "" && condErr == "" && actErr == "" && (cond == nil || act == nil) {
		formErr = "Enter a name, a sequence, and JSON objects for conditions and actions."
	}
	st.newNameErr.Set(nameErr)
	st.newSeqErr.Set(seqErr)
	st.newCondErr.Set(condErr)
	st.newActErr.Set(actErr)
	st.newFormErr.Set(formErr)
	ok := nameErr == "" && seqErr == "" && condErr == "" && actErr == "" && seqOK && cond != nil && act != nil
	opts := outlook.CreateRuleOptions{
		Name:       name,
		Sequence:   seq,
		Conditions: cond,
		Actions:    act,
		Confirm:    true,
	}
	return opts, ok
}

func (a *App) submitNewRule(c *ui.Context) {
	st := a.rules
	opts, ok := a.validateNewRule()
	if !ok {
		return
	}
	a.clearBanner()
	a.load(c, &st.newGen, st.newBusy, st.newFormErr,
		func() (string, error) {
			return a.svc.CreateRule(context.Background(), opts)
		},
		func(_ string) {
			st.newOpen.Set(false)
			c.Toast("Rule created")
			a.loadRules(c)
		},
	)
}

func (a *App) rulesView() {
	st := a.rules
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.MinWidth(0), s.Padding(14, 16), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text("Inbox rules").Style(s.FontSize(16), s.FontWeight(s.Bold))
				ui.Text("Rules run in sequence order and apply to incoming mail.").Style(stSmall)
			})
			ui.Show(st.loading, func() {
				ui.Spinner().Style(s.Width(15), s.Height(15)).Label("Loading rules")
			})
			ui.PrimaryButton("New rule").Style(stBtnCompact).OnClick(func() { a.openNewRule() })
		})
		ui.Show(func() bool { return st.err.Get() != "" }, func() {
			a.inlineErrorBox(st.err, func() {
				a.clearBanner()
				a.loadRules(ui.Current())
			})
		}, func() {
			ui.Show(func() bool { return !st.loaded.Get() }, func() {
				ui.Column().Style(stEmpty).Children(func() {
					ui.Spinner().Style(s.Width(22), s.Height(22)).Label("Loading rules")
					ui.Text("Loading rules...").Style(stSmall)
				})
			}, func() {
				ui.Show(func() bool { return len(st.list.Get()) == 0 }, func() {
					ui.Column().Style(stEmpty).Children(func() {
						ui.Icon(icRules).Style(s.Width(32), s.Height(32), s.TextColor(s.Palette.TextMuted))
						ui.Text("No inbox rules").Style(stEmptyTitle)
						ui.Text("Create a rule to sort incoming mail automatically.").Style(stEmptyBody)
					})
				}, func() {
					ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
						ui.Column().Style(s.Gap(8)).Children(func() {
							ui.For(st.list, func(r outlook.Rule) string { return r.ID }, func(r outlook.Rule) {
								a.ruleRow(r)
							})
						})
					})
				})
			})
		})
	})
}

func (a *App) ruleRow(r outlook.Rule) {
	name := strings.TrimSpace(r.DisplayName)
	if name == "" {
		name = r.ID
	}
	ui.Column().Style(stCard, s.Padding(12, 14), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			if r.IsEnabled {
				ui.Badge("Enabled").Style(toneBadge(s.Palette.Success))
			} else {
				ui.Badge("Disabled").Style(toneBadge(s.Palette.TextMuted))
			}
			ui.Button(func() string {
				if r.IsEnabled {
					return "Disable"
				}
				return "Enable"
			}).Style(stBtnCompact).Label(func() string {
				if r.IsEnabled {
					return "Disable " + name
				}
				return "Enable " + name
			}).OnClick(func() {
				a.toggleRule(ui.Current(), r)
			})
			ui.Button("Delete").Style(stBtnDanger).Label("Delete " + name).OnClick(func() {
				a.openDeleteRule(r)
			})
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(fmt.Sprintf("Sequence %d", r.Sequence)).Style(stSmall, s.NoShrink(true))
			if cj := compactJSON(r.Conditions); cj != "" {
				ui.Text("If "+cj).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Tooltip(cj)
			}
		})
		if aj := compactJSON(r.Actions); aj != "" {
			ui.Text("Then "+aj).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		}
	})
}

func (a *App) rulesDialogs(c *ui.Context) {
	st := a.rules

	ui.Dialog(st.deleteOpen, func(panel ui.Element) {
		panel.Label("Delete rule").Style(s.Width(410), s.MaxWidth(470))
		ui.Text("Delete rule?").Style(s.FontSize(17), s.FontWeight(s.Bold))
		ui.Text(func() string {
			return fmt.Sprintf("Delete \"%s\"? This cannot be undone.", st.deleteName.Get())
		}).Style(stSmallText, s.MaxLines(3))
		ui.Show(func() bool { return st.deleteErr.Get() != "" }, func() {
			ui.Text(st.deleteErr).Style(stFieldErr)
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
			ui.Show(st.deleteBusy, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Deleting rule")
			})
			ui.Button("Cancel").Style(stBtnCompact).OnClick(func() { st.deleteOpen.Set(false) })
			ui.PrimaryButton("Delete rule").Style(
				stBtnCompact,
				s.Background(s.Palette.Danger),
				s.Hover(s.Background(s.Palette.Danger.Alpha(0.85))),
			).Disabled(st.deleteBusy).OnClick(func() { a.confirmDeleteRule(c) })
		})
	})

	ui.Dialog(st.newOpen, func(panel ui.Element) {
		panel.Label("New rule").Style(s.Width(540), s.MaxWidth(600))
		ui.Text("New rule").Style(s.FontSize(17), s.FontWeight(s.Bold))
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				fieldBlock("Name", func() {
					ui.TextInput(st.newName).Placeholder("e.g. Archive newsletters").Label("Rule name").Style(s.Width(s.Fill))
				}, st.newNameErr)
			})
			ui.Column().Style(s.Width(112), s.NoShrink(true)).Children(func() {
				fieldBlock("Sequence", func() {
					ui.TextInput(st.newSequence).Label("Rule sequence").Style(s.Width(s.Fill))
				}, st.newSeqErr)
			})
		})
		fieldBlock("Conditions (JSON)", func() {
			ui.TextArea(st.newConditions).Label("Rule conditions JSON").Style(s.Width(s.Fill), s.Height(68), s.MinHeight(56), s.Font("monospace"), s.FontSize(12))
		}, st.newCondErr)
		fieldBlock("Actions (JSON)", func() {
			ui.TextArea(st.newActions).Label("Rule actions JSON").Style(s.Width(s.Fill), s.Height(56), s.MinHeight(48), s.Font("monospace"), s.FontSize(12))
		}, st.newActErr)
		ui.Text("Conditions and actions must each be a JSON object, e.g. Graph RulePredicates and RuleActions.").Style(stHint)
		ui.Show(func() bool { return st.newFormErr.Get() != "" }, func() {
			ui.Text(st.newFormErr).Style(stFieldErr)
		})
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
			ui.Show(st.newBusy, func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Label("Creating rule")
			})
			ui.Button("Cancel").Style(stBtnCompact).OnClick(func() { st.newOpen.Set(false) })
			ui.PrimaryButton("Create rule").Style(stBtnCompact).Disabled(st.newBusy).OnClick(func() { a.submitNewRule(c) })
		})
	})
}

func compactJSON(v any) string {
	if v == nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) <= 2 {
		return ""
	}
	return string(b)
}
