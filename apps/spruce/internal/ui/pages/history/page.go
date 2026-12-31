// Package history is the 操作历史 page: every recorded run, newest first and grouped by day, with filter chips by kind, the space the clean-ups freed, each run's details on demand, 放回原处 for recent moves to the Trash (macOS), and 清空历史.
package history

import (
	"context"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	enginehist "spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/history/locales"
	"spruce/apps/spruce/internal/ui/pages/maintenance"
	"spruce/apps/spruce/internal/ui/shared"
	"spruce/apps/spruce/internal/ui/store"
)

// Page is the 操作历史 page.
func Page(cx *core.Scope) core.Node {
	s := NewState(cx, store.Use(cx), DepsKey.Use(cx).Catalog, nav.Use(cx))
	clearing := core.NewSignal(cx, false)
	// The page is made again when the language or the clock the app shows changes, so it may write its texts as it builds; what the user chose is kept outside it.
	return core.Dynamic(func(cx *core.Scope) core.Node {
		i18n.WithHourCycle(cx, i18n.Language(cx))
		return core.Func(func(cx *core.Scope) core.Node { return page(cx, s, clearing) })
	})
}

func page(cx *core.Scope, s *State, clearing *core.Signal[bool]) core.Node {
	stores, m := s.stores, locales.For(cx)
	clearRef, searchRef := new(core.Ref), new(core.Ref)
	hasRuns := func() bool { return len(s.Runs.Get()) > 0 }
	nav.UseCommands(cx, nav.Commands{Find: searchRef.Focus})

	header := kit.PageHeader{Route: nav.History, Actions: []core.Node{core.Show{When: hasRuns, Then: func(*core.Scope) core.Node {
		return kit.Button{Text: m.Clear(), Variant: kit.ButtonGhost, Ref: clearRef, TestID: "clear-history", OnPress: func() { clearing.Set(true) }}
	}}}}

	loadErr := core.Show{When: func() bool { return s.LoadErr.Get() != nil }, Then: func(cx *core.Scope) core.Node {
		return core.View{TestID: "history-error", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 16}, Children: []core.Node{
			core.Text{ContentFunc: func() string {
				if err := s.LoadErr.Get(); err != nil {
					return m.LoadError(app.ErrorText(i18n.Language(cx), err))
				}
				return ""
			}, Role: core.RoleAlert, LiveRegion: core.LiveRegionPolite,
				Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: kit.PaletteOf(cx).Warning, FlexShrink: core.Shrink(1)}},
			kit.Button{Text: m.Retry(), Variant: kit.ButtonGhost, TestID: "history-retry", OnPress: s.Load},
		}}
	}}

	meta := nav.History.Meta()
	empty := core.Show{When: func() bool { return s.Loaded.Get() && s.LoadErr.Get() == nil && !hasRuns() }, Then: func(*core.Scope) core.Node {
		return kit.EmptyState{Title: m.EmptyTitle(), Description: m.EmptyDescription(), Tone: meta.Tone, Glyph: meta.Glyph,
			TestID: "history-empty"}
	}}

	content := core.Show{When: hasRuns, Then: func(cx *core.Scope) core.Node {
		p := kit.PaletteOf(cx)
		return core.Group{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 18}, Children: []core.Node{
				overview(p, m, s, stores.Settings),
				core.View{Style: core.Style{Direction: core.Row, FlexShrink: core.NoShrink, Width: core.Pt(240)}, Children: []core.Node{
					kit.SearchField{Label: m.Search(), TestID: "history-search", Value: s.Query.Get, OnChange: s.Query.Set, Ref: searchRef}}},
			}},
			core.Show{When: func() bool { return len(s.Shown()) == 0 }, Then: func(*core.Scope) core.Node { return kit.NoMatches{TestID: "history-no-matches"} }},
			core.Each(s.Groups, func(g DayGroup) string { return g.Key }, func(cx *core.Scope, g func() DayGroup, _ func() int) core.Node {
				return daySection(kit.PaletteOf(cx), s, g)
			}),
		}
	}}

	return core.Group{
		kit.Page{TestID: "history-page", ScrollKey: nav.History, Header: header,
			Toolbar: filters(s), Section: func() string { return string(s.Active()) }, Children: []core.Node{loadErr, empty, content}},
		shared.ClearHistoryDialog{Open: clearing.Get, Count: func() int { return len(s.Runs.Get()) }, OnClose: func() { clearing.Set(false) }, ReturnFocus: clearRef},
	}
}

// overview is the line above the list: the space the clean-ups freed (once there is one) and the count of records with the days the history keeps. While a search narrows the list both are about the runs it leaves, and the count says so.
func overview(p kit.Palette, m locales.Messages, s *State, settings *store.Settings) core.Node {
	counted := func() []enginehist.Run {
		if s.Searching() {
			return s.Shown()
		}
		return s.Runs.Get()
	}
	total := core.Show{When: func() bool { _, n := TotalFreed(counted()); return n > 0 }, Then: func(*core.Scope) core.Node {
		return core.View{TestID: "history-total", Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, Gap: 4}, Children: []core.Node{
			kit.Text(m.TotalFreed(), kit.FontCardTitle, kit.Regular, p.TextSecondary),
			kit.Tabular(core.Text{ContentFunc: func() string { b, _ := TotalFreed(counted()); return format.Bytes(b) },
				Style: core.Style{FontFamily: kit.FontSans(), FontWeight: kit.Bold, FontSize: kit.FontStat,
					LetterSpacingEm: kit.LetterSpacingStat, Color: p.Text}}),
		}}
	}}
	count := kit.TextFunc(func() string {
		if s.Searching() {
			return m.CountShown(len(s.Shown()), len(s.Runs.Get()))
		}
		v := settings.Value()
		return CountText(m, len(s.Runs.Get()), v.History.RetentionDays, settings.Loaded())
	}, kit.FontBody, kit.Regular, p.TextMuted)
	count.TestID = "history-count"
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignBaseline, RowGap: 6, ColumnGap: 18, FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
		Children: []core.Node{total, count}}
}

// filters is the row of filter chips, there while the runs hold more than one kind: 全部, then each kind in the sidebar's order.
func filters(s *State) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		m, lang := locales.For(cx), i18n.Language(cx)
		kinds := s.Kinds()
		if len(kinds) < 2 {
			return core.Group{}
		}
		options := []kit.Option[enginehist.Kind]{{Value: "", Label: m.FilterAll(), TestID: "chip-all"}}
		for _, k := range kinds {
			options = append(options, kit.Option[enginehist.Kind]{Value: k, Label: KindTitle(m, lang, k), TestID: "chip-" + string(k)})
		}
		return kit.Segmented[enginehist.Kind]{Options: options, Value: s.Active, OnChange: s.Filter.Set, Label: m.FilterLabel()}
	})
}

// daySection is one day: its label over a card listing its runs.
func daySection(p kit.Palette, s *State, g func() DayGroup) core.Node {
	day := g()
	rows := core.Each(func() []enginehist.Run { return g().Runs }, func(r enginehist.Run) string { return r.ID },
		func(cx *core.Scope, r func() enginehist.Run, index func() int) core.Node {
			return runRow(cx, s, r(), index)
		})
	return core.View{Role: core.RoleRegion, LabelFunc: func() string { return g().Label }, TestID: "day-" + day.Key, Style: core.Style{Gap: 8},
		Children: []core.Node{
			core.Text{ContentFunc: func() string { return g().Label }, Role: core.RoleHeader, Style: core.Style{FontFamily: kit.FontSans(),
				FontWeight: kit.Semibold, FontSize: kit.FontSection, LetterSpacingEm: kit.LetterSpacingSection, Color: p.TextSection}},
			kit.Card{Clip: true, Children: []core.Node{rows}},
		}}
}

// The row's line heights, which match the browser's normal line height for the title (15 points) and the summary (13) with the Chinese fallback font, so a row is 65 points tall over its 1-point separator, as in the design (Apple text rounds each line up to a whole point).
const (
	titleLineHeight   = 1.25
	summaryLineHeight = 1.5
)

// rowTitle is a row's title, the kind's page title.
func rowTitle(p kit.Palette, s string) core.Text {
	t := kit.Text(s, kit.FontCardTitle, kit.Semibold, p.Text)
	t.Style.LineHeightMultiple = titleLineHeight
	return t
}

// runRow is one run: a button with the kind's tile, title and summary line, the start time and a chevron, which shows or hides the run's details under it. A run 放回原处 can put back shows that button left of the time; it is a sibling of the row's button, not inside it, so the row's press area lies under the line and the line itself lets presses through to it.
// enterRows is how many rows of a day come in with a motion.
const enterRows = 12

func runRow(cx *core.Scope, s *State, run enginehist.Run, index func() int) core.Node {
	p, m, f := kit.PaletteOf(cx), locales.For(cx), format.For(cx)
	open := func() bool { return s.IsOpen(run.ID) }
	meta := KindMeta(run.Kind)
	title := RunTitle(m, i18n.Language(cx), run)
	summary := RunSummary(m, f, run)
	reduce := cx.Env().ReduceMotion
	head := core.View{Role: core.RoleButton, Label: m.RunLabel(title, summary, Clock(f, run.StartedAt)), TestID: "run-" + run.ID + "-head",
		Expanded: open,
		OnPress:  func(core.PressEvent) { s.SetOpen(run.ID, !s.open.GetUntracked()[run.ID]) },
		// A run 放回原处 can put back offers it on a right click as well, while nothing is being cleaned or put back.
		OnContextMenu: kit.RowMenu(cx, func() []desktop.MenuItem {
			if !core.Untracked(cx, func() bool { return s.CanRestore(run.ID) && s.Restoring.Get() == "" && !s.stores.Overview.Busy() }) {
				return nil
			}
			return []desktop.MenuItem{{Label: m.Restore(), OnSelect: func() { s.Restore(run.ID) }}}
		}),
		Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Cursor: core.CursorPointer,
			Hover:        &core.Style{Background: p.SurfaceRowHover},
			FocusVisible: kit.FocusRingOf(p, 2, -2)}}
	inert := func(st core.Style, children ...core.Node) core.Node {
		return core.View{PointerEvents: core.PointerEventsNone, Style: st, Children: children}
	}
	restoredNote := func() string { return RestoredNote(m, run, s.Runs.Get()) }
	note := core.Show{When: func() bool { return restoredNote() != "" }, Then: func(*core.Scope) core.Node {
		return core.Text{ContentFunc: restoredNote, TestID: "run-" + run.ID + "-restored", MaxLines: 1,
			Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: summaryLineHeight, Color: p.TextMuted, FlexShrink: core.NoShrink}}
	}}
	restore := core.Show{When: func() bool { return s.CanRestore(run.ID) }, Then: func(*core.Scope) core.Node {
		return kit.Button{Variant: kit.ButtonGhost, TestID: "run-" + run.ID + "-restore",
			TextFunc: func() string {
				if s.Restoring.Get() == run.ID {
					return m.Restoring()
				}
				return m.Restore()
			},
			Busy:     func() bool { return s.Restoring.Get() == run.ID },
			Disabled: func() bool { return s.Restoring.Get() != "" || s.stores.Overview.Busy() },
			OnPress:  func() { s.Restore(run.ID) }}
	}}
	line := core.View{PointerEvents: core.PointerEventsBoxNone,
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14, Padding: core.Symmetric(12, 18)},
		Children: []core.Node{
			inert(core.Style{FlexShrink: core.NoShrink}, kit.IconTile{Tone: meta.Tone, Size: 38, GlyphSize: 19, Glyph: meta.Glyph, Radius: kit.RadiusCardIcon}),
			inert(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2},
				rowTitle(p, title),
				core.View{Style: core.Style{Direction: core.Row, MinWidth: core.Pt(0)}, Children: []core.Node{
					// A summary too long for the line takes another: its end says what was not done.
					core.Text{Content: summary, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody,
						LineHeightMultiple: summaryLineHeight, Color: p.TextMuted, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}},
					note,
				}},
			),
			restore,
			inert(core.Style{FlexShrink: core.NoShrink}, kit.Tabular(kit.Text(Clock(f, run.StartedAt), kit.FontBody, kit.Regular, p.TextSecondary))),
			core.View{PointerEvents: core.PointerEventsNone, StyleFunc: func() core.Style {
				st := core.Style{FlexShrink: core.NoShrink, Color: p.TextMuted}
				if !reduce() {
					st.Transition = core.Transition{Duration: 150_000_000, Easing: core.Ease, Properties: core.TransitionTransform}
				}
				if open() {
					st.Transform.Rotate = 90
				}
				return st
			}, Children: []core.Node{kit.Glyph{Name: "chevron-right", Size: 16, Color: core.CurrentColor}}},
		}}
	details := core.Show{When: open, Then: func(cx *core.Scope) core.Node {
		return kit.Appear{Entrance: kit.EnterFade, Children: []core.Node{runDetails(cx, s, run)}}
	}}
	// The first rows come in one after another; the ones further down, out of view, just show.
	var enter *core.AnimatedStyle
	if i := core.Untracked(cx, index); i < enterRows {
		enter = kit.Enter(cx, kit.EnterRise, kit.StaggerDelay(i))
	}
	return core.View{TestID: "run-" + run.ID, StyleFunc: func() core.Style {
		if index() == 0 {
			return core.Style{Animated: enter}
		}
		return core.Style{Borders: core.Edges{Top: 1}, BorderColor: p.BorderSubtle, Animated: enter}
	}, Children: []core.Node{core.View{Children: []core.Node{head, line}}, details}}
}

// runDetails is what a run's row shows when open: a maintenance run's tasks with how each ended, another run's detail lines, and the run's start, end and duration, all selectable to copy. A line that names a path offers 在访达中显示 and 拷贝路径 on a right click.
func runDetails(cx *core.Scope, s *State, run enginehist.Run) core.Node {
	p, m, lang := kit.PaletteOf(cx), locales.For(cx), i18n.Language(cx)
	list := core.Style{Gap: 8, Padding: core.Edges{Top: 8}}
	var body core.Node = core.Group{}
	if run.Kind == enginehist.KindMaintenance {
		// The grid is made again when the catalog (the titles) arrives.
		body = core.Dynamic(func(*core.Scope) core.Node {
			return maintenance.TaskGrid(maintenance.TaskLines(lang, run.Results, s.Catalog.Get()), core.Style{Padding: core.Edges{Top: 8}}, "run-tasks")
		})
	} else if deps := DepsKey.Use(cx); len(run.Lines)+len(run.Details) > 0 {
		recorded := RunLines(run, deps.Home)
		lines := make([]core.Node, len(recorded))
		for i, line := range recorded {
			lines[i] = detailLine(cx, p, s, deps, run.ID, line, "run-line-"+strconv.Itoa(i))
		}
		body = core.View{Style: list, TestID: "run-lines", Children: lines}
	}
	times := kit.Tabular(kit.Text(RunTimes(m, format.For(cx), run),
		kit.FontSmall, kit.Regular, p.TextMuted))
	times.Style.Margin = core.Edges{Top: 10}
	times.TestID = "run-times"
	return core.View{TestID: "run-details", Selectable: true, Style: core.Style{Padding: core.Edges{Top: 4, Right: 18, Bottom: 16, Left: 70}, Background: p.SurfaceList,
		Borders: core.Edges{Top: 1}, BorderColor: p.BorderSubtle}, Children: []core.Node{body, times}}
}

// detailLine is one line of the details of the run with ID id. One that names a path reveals it or copies it from its right-click menu; a reveal that fails says so in the toast. A path something was moved from is not revealed while the run can put it back, since the item is then in the Trash.
func detailLine(cx *core.Scope, p kit.Palette, s *State, deps Deps, id string, line enginehist.Line, testID string) core.Node {
	text := core.Text{Content: engmsg.Line(i18n.Language(cx), line), TestID: testID, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5,
		Color: p.TextSecondary}}
	path, moved := line.Path, line.Moved
	if path == "" {
		return text
	}
	toasts := s.stores.Toasts
	reveal := func() {
		async.Do(cx, cx.Context(), func(ctx context.Context) (struct{}, error) { return struct{}{}, deps.Files.Reveal(ctx, path) },
			func(_ struct{}, err error) {
				if err != nil {
					toasts.Show(store.Toast{Text: app.ErrorText(i18n.Language(cx), err), Duration: toastShort})
				}
			})
	}
	return core.View{OnContextMenu: kit.RowMenu(cx, func() []desktop.MenuItem {
		if moved && core.Untracked(cx, func() bool { return s.CanRestore(id) }) {
			return []desktop.MenuItem{kit.CopyPathItem(cx, path)}
		}
		return []desktop.MenuItem{kit.RevealItem(cx, format.For(cx).FileManager(), reveal), kit.CopyPathItem(cx, path)}
	}), Children: []core.Node{text}}
}
