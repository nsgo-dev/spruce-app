// Package maintenance is the 维护 page: the platform's maintenance cards, the CPU alert banner, and the run button with its running and done overlays. It is the reference page every other page follows.
package maintenance

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/maintenance/locales"
	"spruce/apps/spruce/internal/ui/shared"
	"spruce/apps/spruce/internal/ui/store"
)

// Page is the 维护 page.
func Page(cx *core.Scope) core.Node {
	deps := DepsKey.Use(cx)
	perm := store.Use(cx).Permission
	s := NewState(cx, deps.Maintenance, perm.Recheck)
	// Full Disk Access changes in System Settings: it is read again as the page opens, and again after a run or a guide.
	perm.Recheck()
	runRef := new(core.Ref)
	// 完成 takes the card away with the phase, so the focus goes back to 运行 here rather than as the card closes.
	finish := func() {
		s.Finish()
		runRef.Focus()
	}
	// Nothing is asked for before the first check answers.
	missing := func() bool { return perm.Checked() && shared.NeedsFullDiskAccess(perm.FullDiskAccess()) }
	onGuided := func(st maintenance.PermissionState) {
		if st == maintenance.PermissionGranted {
			s.Guided.Set(true)
		}
	}

	lang := func() string { return i18n.Language(cx) }
	running := func() bool { return s.Phase.Get() == PhaseRunning }
	// The cards, the bar and the overlay take many of their texts once, as they are made, so another language makes them again.
	content := core.Dynamic(func(*core.Scope) core.Node {
		lang()
		return core.Func(func(cx *core.Scope) core.Node {
			m := locales.For(cx)
			grid := core.View{Role: core.RoleGroup, Label: m.GridLabel(), TestID: "task-grid",
				Busy:  func() bool { return s.Catalog.Get() == nil },
				Style: core.Style{Display: core.DisplayGrid, GridTemplateColumns: "repeat(auto-fit, minmax(250px, 1fr))", Gap: 14},
				Children: []core.Node{core.Each(s.Catalog.Get, func(t app.TaskView) string { return t.ID }, func(cx *core.Scope, task func() app.TaskView, index func() int) core.Node {
					// The cards come in one after another.
					return kit.Appear{Entrance: kit.EnterRise, Delay: kit.StaggerDelay(core.Untracked(cx, index)), Style: core.Style{MinWidth: core.Pt(0)},
						Children: []core.Node{taskCard(cx, kit.PaletteOf(cx), task(), s, missing, onGuided)}}
				})}}
			return grid
		})
	})
	bar := core.Dynamic(func(cx *core.Scope) core.Node {
		m := locales.For(cx)
		return kit.ActionBar{
			Start:  func() kit.Stat { return kit.Stat{Label: m.Selected(), Value: m.Tasks(len(s.Selected()))} },
			End:    func() kit.Stat { return kit.Stat{Label: m.Estimate(), Value: FormatEstimate(lang(), s.Estimate())} },
			Button: kit.ActionButton{Label: m.Run(), Ref: runRef, TestID: "run", OnPress: s.Run, Disabled: func() bool { return len(s.Selected()) == 0 }},
		}
	})

	overlay := core.Dynamic(func(*core.Scope) core.Node {
		lang()
		return core.Func(func(cx *core.Scope) core.Node {
			m := locales.For(cx)
			return kit.Overlay{Open: running, Title: m.Running(), TestID: "run-overlay",
				Ring: kit.ProgressRing{Label: m.RunningLabel()},
				Sub:  func() string { return RunSub(lang(), s.RunTasks.Get(), s.Progress.Get()) },
				Lines: func() []string {
					if s.Stopping.Get() {
						return []string{m.Stopping()}
					}
					return []string{RunStatusText(lang(), s.RunTasks.Get(), s.Progress.Get())}
				},
				Note: func() string {
					if !s.Stopping.Get() && AwaitingAdmin(s.RunTasks.Get(), s.Progress.Get()) {
						return m.AdminNote()
					}
					return ""
				},
				OnCancel: s.Stop,
			}
		})
	})

	done := core.Dynamic(func(cx *core.Scope) core.Node {
		if s.Phase.Get() != PhaseDone {
			return core.Group{}
		}
		lang()
		return core.Func(func(cx *core.Scope) core.Node { return doneCard(cx, s, missing, perm, onGuided, finish) })
	})

	live := kit.LiveStatus{Text: func() string {
		if s.Phase.Get() != PhaseRunning {
			return ""
		}
		return LiveText(lang(), s.RunTasks.Get(), s.Progress.Get())
	}}

	return core.Group{
		kit.Page{ScrollKey: nav.Maintenance, Header: kit.PageHeader{Route: nav.Maintenance}, Footer: bar, Children: []core.Node{shared.AlertBanner{}, content}},
		live, overlay, done,
	}
}

// taskCard is one maintenance card: the tile, the switch, the title and either the description or, for a task with a prerequisite, the hint in the warning color on a dashed card, and the Full Disk Access prompt while the task needs it and is on.
func taskCard(cx *core.Scope, p kit.Palette, t app.TaskView, s *State, missing func() bool, onGuided func(maintenance.PermissionState)) core.Node {
	variant, text, color := kit.CardDefault, t.Description, p.TextMuted
	if !t.Hint.IsZero() {
		variant, text, color = kit.CardHint, t.Hint, p.Warning
	}
	on := func() bool { return s.On(t) }
	children := []core.Node{
		kit.Text(engmsg.For(cx, t.Title), kit.FontCardTitle, kit.Semibold, p.Text),
		core.Text{Content: engmsg.For(cx, text), Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5, Color: color}},
	}
	if NeedsFullDiskAccess(t.ID) {
		children = append(children, core.Show{When: func() bool { return on() && missing() }, Then: func(*core.Scope) core.Node {
			return shared.PermissionAction{Text: locales.AccessNeeded(cx), Start: true, OnGuided: onGuided}
		}})
	}
	return kit.Card{Variant: variant, Padding: core.Symmetric(24, 22), Gap: 18, TestID: "task-" + t.ID, Style: core.Style{FlexGrow: 1}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignStart}, Children: []core.Node{
			kit.TaskTile(string(t.Icon)),
			kit.Switch{Label: engmsg.For(cx, t.Title), TestID: "switch-" + t.ID, Checked: on, OnChange: func(v bool) { s.Toggle(t.ID, v) }},
		}},
		core.View{Style: core.Style{Gap: 4}, Children: children},
	}}
}

// doneCard is the card at the end of a run: its big number counts the tasks that completed, then a grid of every task with how it ended and its own message, those needing attention first, in a scroll view that keeps the card inside the window. A run that could not start says why. When tasks were left unfinished, 重新运行未完成的项目 runs just those again. 完成 returns the page to idle and the focus to 运行.
func doneCard(cx *core.Scope, s *State, missing func() bool, perm *store.Permission, onGuided func(maintenance.PermissionState), finish func()) core.Node {
	open := func() bool { return s.Phase.Get() == PhaseDone }
	sum := s.Summary.GetUntracked()
	m, lang := locales.For(cx), i18n.Language(cx)
	if sum == nil {
		var lines []string
		if err := s.RunErr.GetUntracked(); err != nil {
			lines = []string{app.ErrorText(lang, err)}
		}
		return kit.DoneDialog{Open: open, Title: m.DoneNotRun(), Big: m.Tasks(0), Lines: lines, OnClose: finish, TestID: "done"}
	}
	var lines []string
	if sum.Interrupted {
		lines = []string{m.Interrupted()}
	}
	children := []core.Node{core.Scroll{Style: core.Style{FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), AlignSelf: core.AlignStretch, Margin: core.Edges{Top: 6}},
		Children: []core.Node{TaskGrid(TaskLines(lang, sum.Results, s.Catalog.GetUntracked()), core.Style{TextAlign: core.TextAlignStart}, "done-tasks")}}}
	if FullDiskAccessBlocked(sum.Results) {
		children = append(children, core.Dynamic(func(cx *core.Scope) core.Node {
			switch {
			case missing():
				return core.Func(func(*core.Scope) core.Node {
					return shared.PermissionAction{Text: m.AccessNeeded(), OnGuided: onGuided}
				})
			case perm.FullDiskAccess() == maintenance.PermissionGranted && s.Guided.Get():
				return core.Text{Content: m.AccessGranted(), Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5,
					Color: kit.PaletteOf(cx).TextMuted}}
			}
			return core.Group{}
		}))
	}
	if unfinished := Unfinished(sum.Results); len(unfinished) > 0 {
		children = append(children, core.View{Style: core.Style{Margin: core.Edges{Top: 6}, FlexShrink: core.NoShrink}, Children: []core.Node{
			kit.Button{Text: m.Rerun(), Variant: kit.ButtonGhost, TestID: "rerun", OnPress: func() { s.Rerun(unfinished) }},
		}})
	}
	return kit.DoneDialog{Open: open, Title: DoneTitle(lang, *sum), Big: m.Tasks(OKCount(*sum)),
		Lines: lines, Succeeded: OKCount(*sum) > 0, Children: children, OnClose: finish,
		TestID: "done"}
}

// TaskGrid lists a run's tasks in one grid of three columns, so the statuses and messages line up whatever the length of a title, which wraps past half the width to leave the messages room: each task's title (TestID task-<id>), how it ended (in the warning color when it needs attention; task-<id>-status) and its message (task-<id>-message). st adds to the grid's own style (its padding, its text alignment). The cells align at the start, not on their baseline: baseline alignment in a grid misplaces whole rows when a cell's text can wrap (https://github.com/nsgo-dev/nsgo/issues/280), so the smaller status is set on the title's baseline here.
func TaskGrid(lines []TaskLine, st core.Style, testID string) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		p := kit.PaletteOf(cx)
		gridStyle := st
		gridStyle.Display, gridStyle.GridTemplateColumns, gridStyle.ColumnGap, gridStyle.RowGap, gridStyle.AlignItems = core.DisplayGrid, "fit-content(50%) max-content minmax(120px, 1fr)", 12, 8, core.AlignStart
		var cells []core.Node
		for _, l := range lines {
			cells = append(cells, taskCells(p, l)...)
		}
		return core.View{Style: gridStyle, TestID: testID, Children: cells}
	})
}

// taskCells are one task's three cells of TaskGrid.
func taskCells(p kit.Palette, l TaskLine) []core.Node {
	id := "task-" + l.TaskID
	text := func(content string, size core.Points, weight core.FontWeight, color core.Color, st core.Style, testID string) core.Node {
		st.FontFamily, st.FontWeight, st.FontSize, st.LineHeightMultiple, st.Color = kit.FontSans(), weight, size, 1.5, color
		return core.Text{Content: content, TestID: testID, Style: st}
	}
	status := p.TextMuted
	if l.Attention {
		status = p.Warning
	}
	return []core.Node{
		text(l.Title, kit.FontBody, kit.Semibold, p.Text, core.Style{}, id),
		// The smaller status sits on the title's baseline: its line starts lower by what the larger lines take more.
		text(l.Status, kit.FontSmall, kit.Regular, status, core.Style{Padding: core.Edges{Top: (kit.FontBody - kit.FontSmall) * 1.5}}, id+"-status"),
		text(l.Message, kit.FontBody, kit.Regular, p.TextSecondary, core.Style{MinWidth: core.Pt(0)}, id+"-message"),
	}
}
