// Package maintenance is the 维护 page: the platform's maintenance tasks as a list to choose from, the CPU alert banner, and the run button with its running and done overlays. It is the reference page every other page follows.
package maintenance

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/engine/taskresult"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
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
	s := NewState(cx, deps.Maintenance, store.Use(cx).History, perm.Recheck)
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
	// The list, the bar and the overlay take many of their texts once, as they are made, so another language makes them again.
	content := core.Dynamic(func(*core.Scope) core.Node {
		lang()
		return core.Func(func(cx *core.Scope) core.Node {
			m := locales.For(cx)
			return core.Show{When: func() bool { return s.Catalog.Get() != nil }, Then: func(*core.Scope) core.Node {
				return core.View{Role: core.RoleGroup, Label: m.GridLabel(), TestID: "tasks", Children: []core.Node{
					kit.Card{Clip: true, Children: []core.Node{
						core.Each(s.Catalog.Get, func(t app.TaskView) string { return t.ID }, func(cx *core.Scope, task func() app.TaskView, index func() int) core.Node {
							return taskRow(cx, kit.PaletteOf(cx), task(), core.Untracked(cx, index), s, missing, onGuided)
						}),
					}},
				}}
			}}
		})
	})
	bar := core.Dynamic(func(cx *core.Scope) core.Node {
		m := locales.For(cx)
		return kit.ActionBar{
			Start:  func() kit.Stat { return kit.Stat{Label: m.Selected(), Value: m.Tasks(len(s.Selected()))} },
			Button: kit.ActionButton{Label: m.Run(), Ref: runRef, TestID: "run", OnPress: s.Run, Disabled: func() bool { return len(s.Selected()) == 0 }},
		}
	})

	overlay := core.Dynamic(func(*core.Scope) core.Node {
		lang()
		return core.Func(func(cx *core.Scope) core.Node {
			m := locales.For(cx)
			// The prompt for administrator rights can wait long with nothing done; the ring's glint keeps turning meanwhile.
			share := func() (done, of int) { return s.Progress.Get().Done, total(s.RunTasks.Get(), s.Progress.Get()) }
			return kit.Overlay{Open: running, Title: m.Running(), TestID: "run-overlay",
				Ring: kit.ProgressRing{Label: m.RunningLabel(),
					Value: func() (float64, bool) { done, of := share(); return float64(done) / float64(max(of, 1)), true },
					Children: []core.Node{core.Text{ContentFunc: func() string {
						done, of := share()
						return strconv.Itoa(done) + "/" + strconv.Itoa(of)
					}}}},
				Sub: func() string {
					if s.Stopping.Get() {
						return m.Stopping()
					}
					return CurrentTask(lang(), s.RunTasks.Get(), s.Progress.Get())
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

// rowInset is where a row's texts start, past its padding, checkbox and tile.
const rowInset core.Points = rowPad + 20 + rowGap + 42 + rowGap

const (
	rowPad core.Points = 18
	rowGap core.Points = 14
)

// taskRow is one task: its checkbox, tile, title and description, the prerequisite it has, and at the right how it ended last and when. The whole row chooses the task. A last run that needs attention says why under the description, and the Full Disk Access prompt stands under a task that needs it while it is chosen.
func taskRow(cx *core.Scope, p kit.Palette, t app.TaskView, i int, s *State, missing func() bool, onGuided func(maintenance.PermissionState)) core.Node {
	m, lang, f := locales.For(cx), i18n.Language(cx), format.For(cx)
	on := func() bool { return s.On(t) }
	last := func() (TaskLine, string, bool) {
		l, ok := s.Last.Get()[t.ID]
		if !ok {
			return TaskLine{}, "", false
		}
		return TaskLines(lang, []taskresult.Result{l.Result}, nil)[0], f.Relative(l.At.Local(), cx.WallTime().Local()), true
	}
	attention := func() string {
		if l, _, _ := last(); l.Attention {
			return l.Message
		}
		return ""
	}
	title := engmsg.For(cx, t.Title)
	name := []core.Node{kit.Text(title, kit.FontCardTitle, kit.Semibold, p.Text)}
	if t.NeedsAdmin {
		name = append(name, core.View{Role: core.RoleImage, Label: m.NeedsAdmin(), Tooltip: kit.TooltipOf(p, m.NeedsAdmin()), TestID: "admin-" + t.ID, Children: []core.Node{kit.Glyph{Name: "lock", Size: 14, Color: p.TextMuted}}})
	}
	texts := []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: name},
		kit.Text(engmsg.For(cx, t.Description), kit.FontBody, kit.Regular, p.TextMuted),
	}
	if !t.Hint.IsZero() {
		texts = append(texts, core.Text{Content: engmsg.For(cx, t.Hint), TestID: "hint-" + t.ID, StyleFunc: func() core.Style {
			color := p.TextMuted
			if on() {
				color = p.Warning
			}
			return kit.Text("", kit.FontBody, kit.Regular, color).Style
		}})
	}
	texts = append(texts, core.Show{When: func() bool { return attention() != "" }, Then: func(*core.Scope) core.Node {
		why := kit.TextFunc(attention, kit.FontBody, kit.Regular, p.TextMuted)
		why.TestID = "last-why-" + t.ID
		return why
	}})
	ended := core.Show{When: func() bool { _, _, ok := last(); return ok }, Then: func(*core.Scope) core.Node {
		when := kit.TextFunc(func() string { _, at, _ := last(); return at }, kit.FontSmall, kit.Regular, p.TextMuted)
		return core.View{TestID: "last-" + t.ID, Role: core.RoleText, LabelFunc: func() string { l, at, _ := last(); return m.LastRun(l.Status, at) },
			Style: core.Style{AlignItems: core.AlignEnd, Gap: 2, FlexShrink: core.NoShrink}, Children: []core.Node{
				core.Text{ContentFunc: func() string { l, _, _ := last(); return l.Status }, StyleFunc: func() core.Style {
					color := p.TextSecondary
					if l, _, _ := last(); l.Attention {
						color = p.Warning
					}
					return kit.Text("", kit.FontBody, kit.Medium, color).Style
				}},
				when,
			}}
	}}
	toggle := func(on bool) { s.Toggle(t.ID, on) }
	head := core.View{NoFocus: true, OnPress: func(core.PressEvent) { toggle(!core.Untracked(cx, on)) },
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: rowGap, Padding: core.Symmetric(14, rowPad), Cursor: core.CursorPointer, Hover: &core.Style{Background: p.SurfaceRowHover}},
		Children: []core.Node{
			kit.Checkbox{Label: title, TestID: "check-" + t.ID, Checked: on, OnChange: toggle},
			kit.TaskTile(string(t.Icon)),
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 3}, Children: texts},
			ended,
		}}
	children := []core.Node{head}
	if NeedsFullDiskAccess(t.ID) {
		children = append(children, core.Show{When: func() bool { return on() && missing() }, Then: func(*core.Scope) core.Node {
			return core.View{Style: core.Style{Padding: core.Edges{Left: rowInset, Right: rowPad, Bottom: 14}}, Children: []core.Node{
				shared.PermissionAction{Text: m.AccessNeeded(), Start: true, OnGuided: onGuided}}}
		}})
	}
	st := core.Style{Animated: kit.Enter(cx, kit.EnterRise, kit.StaggerDelay(i))}
	if i > 0 {
		st.Borders, st.BorderColor = core.Edges{Top: 1}, p.BorderSubtle
	}
	return core.View{TestID: "task-" + t.ID, Style: st, Children: children}
}

// doneCard is the card at the end of a run. Its title and badge say whether everything was done, with the count in large type only then, over every task with how it ended and its own message, those needing attention first, in a scroll view that keeps the card inside the window. A run that could not start says why. When tasks were left unfinished, 重新运行未完成的项目 runs just those again. 完成 returns the page to idle and the focus to 运行.
func doneCard(cx *core.Scope, s *State, missing func() bool, perm *store.Permission, onGuided func(maintenance.PermissionState), finish func()) core.Node {
	open := func() bool { return s.Phase.Get() == PhaseDone }
	sum := s.Summary.GetUntracked()
	m, lang := locales.For(cx), i18n.Language(cx)
	if sum == nil {
		var lines []string
		if err := s.RunErr.GetUntracked(); err != nil {
			lines = []string{app.ErrorText(lang, err)}
		}
		return kit.DoneDialog{Open: open, Title: m.DoneNotRun(), Lines: lines, OnClose: finish, TestID: "done"}
	}
	var lines []string
	if sum.Interrupted {
		lines = []string{m.Interrupted()}
	}
	children := []core.Node{core.Scroll{Style: core.Style{FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), AlignSelf: core.AlignStretch, Margin: core.Edges{Top: 6}},
		Children: []core.Node{taskList(kit.PaletteOf(cx), TaskLines(lang, sum.Results, s.Catalog.GetUntracked()))}}}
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
	done := kit.DoneDialog{Open: open, Title: DoneTitle(lang, *sum), Lines: lines, Children: children, OnClose: finish, TestID: "done"}
	if unfinished := Unfinished(sum.Results); len(unfinished) > 0 {
		done.Action = kit.Button{Text: m.Rerun(), Variant: kit.ButtonGhost, Large: true, TestID: "rerun", OnPress: func() { s.Rerun(unfinished) }}
	}
	if ok := OKCount(sum.Results); ok == len(sum.Results) && !sum.Interrupted {
		done.Succeeded, done.Big = true, m.Tasks(ok)
	}
	return done
}

// taskList is the done card's tasks, each a mark, its title and its message under it, with how it ended at the right when that is not simply done.
func taskList(p kit.Palette, lines []TaskLine) core.Node {
	rows := make([]core.Node, len(lines))
	for i, l := range lines {
		id, glyph, color := "done-"+l.TaskID, "check", p.PressureNormal
		if l.Attention {
			glyph, color = "alert", p.Warning
		}
		mark := core.View{Role: core.RoleImage, Label: l.Status, TestID: id + "-mark", Style: core.Style{Padding: core.Edges{Top: 2}, FlexShrink: core.NoShrink}, Children: []core.Node{kit.Glyph{Name: glyph, Size: 16, StrokeWidth: 2.4, Color: color}}}
		title := kit.Text(l.Title, kit.FontBody, kit.Semibold, p.Text)
		title.TestID, title.Style.FlexShrink, title.Style.MinWidth = id, core.Shrink(1), core.Pt(0)
		head := []core.Node{title}
		if l.Attention {
			status := kit.Text(l.Status, kit.FontSmall, kit.Regular, p.Warning)
			status.TestID, status.Style.FlexShrink = id+"-status", core.NoShrink
			head = append(head, status)
		}
		message := kit.Text(l.Message, kit.FontBody, kit.Regular, p.TextMuted)
		message.TestID = id + "-message"
		rows[i] = core.View{Style: core.Style{Direction: core.Row, Gap: 10}, Children: []core.Node{mark,
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2}, Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, JustifyContent: core.JustifySpaceBetween, Gap: 12}, Children: head},
				message,
			}}}}
	}
	return core.View{TestID: "done-tasks", Style: core.Style{Gap: 12, TextAlign: core.TextAlignStart}, Children: rows}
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
