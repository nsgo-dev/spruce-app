// Package history is the 操作历史 page: every recorded run, newest first and grouped by day, with filter chips by kind, the space the clean-ups freed, each run's details on demand, 放回原处 for recent moves to the Trash (macOS), and 清空历史.
package history

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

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
	sharedlocales "spruce/apps/spruce/internal/ui/shared/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// Page is the 操作历史 page.
func Page(cx *core.Scope) core.Node {
	s := NewState(cx, store.Use(cx), DepsKey.Use(cx), nav.Use(cx))
	clearing := core.NewSignal(cx, false)
	// The page is made again when the language or the clock the app shows changes, so it may write its texts as it builds; what the user chose is kept outside it.
	return core.Dynamic(func(cx *core.Scope) core.Node {
		i18n.WithHourCycle(cx, i18n.Language(cx))
		return core.Func(func(cx *core.Scope) core.Node { return page(cx, s, clearing) })
	})
}

func page(cx *core.Scope, s *State, clearing *core.Signal[bool]) core.Node {
	m := locales.For(cx)
	clearRef, searchRef := new(core.Ref), new(core.Ref)
	hasRuns := func() bool { return len(s.Runs.Get()) > 0 }
	nav.UseCommands(cx, nav.Commands{Find: searchRef.Focus})

	header := kit.PageHeader{Route: nav.History, SubtitleNode: countLine(cx, s), Actions: []core.Node{openTrash(cx, s), core.Show{When: hasRuns, Then: func(*core.Scope) core.Node {
		// The link's own padding would leave its text short of the edge the search under it has.
		return core.View{Style: core.Style{Margin: core.Edges{Right: -4}}, Children: []core.Node{
			kit.Button{Text: m.Clear(), Variant: kit.ButtonLink, Quiet: true, Ref: clearRef, TestID: "clear-history", OnPress: func() { clearing.Set(true) }}}}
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
		return core.Group{
			totals(cx, s),
			core.Show{When: func() bool { return len(s.Shown()) == 0 }, Then: func(*core.Scope) core.Node { return kit.NoMatches{TestID: "history-no-matches"} }},
			core.Each(s.Groups, func(g DayGroup) string { return g.Key }, func(cx *core.Scope, g func() DayGroup, _ func() int) core.Node {
				return daySection(kit.PaletteOf(cx), s, g)
			}),
		}
	}}
	toolbar := core.Show{When: hasRuns, Then: func(*core.Scope) core.Node {
		return core.Func(func(cx *core.Scope) core.Node { return tools(cx, s, searchRef) })
	}}

	return core.Group{
		kit.Page{TestID: "history-page", ScrollKey: nav.History, Header: header,
			Toolbar: toolbar, Section: func() string { return string(s.Active()) }, Children: []core.Node{loadErr, empty, content}},
		shared.ClearHistoryDialog{Open: clearing.Get, Count: func() int { return len(s.Runs.Get()) }, OnClose: func() { clearing.Set(false) }, ReturnFocus: clearRef},
	}
}

// openTrash is the link to the Recycle Bin on Windows, the way back for what the runs moved there; where Spruce puts items back itself there is none.
func openTrash(cx *core.Scope, s *State) core.Node {
	bin, toasts := s.stores.Trash, s.stores.Toasts
	return core.Show{When: func() bool { _, trashed := Totals(s.Runs.Get()); return bin.CanOpen() && trashed > 0 }, Then: func(*core.Scope) core.Node {
		return kit.Button{Text: sharedlocales.For(cx).OpenTrash(format.For(cx).Trash()), Variant: kit.ButtonLink, TestID: "history-open-trash", OnPress: func() {
			bin.Open(func(err error) {
				if err != nil {
					toasts.Show(store.ErrorToast(err))
				}
			})
		}}
	}}
}

// countLine is the line under the page's title: the count of the records with the days the history keeps. It keeps its place until the runs are read, so the page does not move as they come, and is gone when there are none.
func countLine(cx *core.Scope, s *State) core.Node {
	m, settings := locales.For(cx), s.stores.Settings
	return core.Show{When: func() bool { return !s.Loaded.Get() || len(s.Runs.Get()) > 0 }, Then: func(*core.Scope) core.Node {
		t := kit.TextFunc(func() string {
			if !s.Loaded.Get() {
				return " "
			}
			return CountText(m, len(s.Runs.Get()), settings.Value().History.RetentionDays, settings.Loaded())
		}, kit.FontBody, kit.Regular, kit.PaletteOf(cx).TextSecondary)
		t.TestID = "history-count"
		return t
	}}
}

// searchWidth is the width of the search field, and toolGap its distance to the filter.
const (
	searchWidth core.Points = 240
	toolGap     core.Points = 14
)

// tools is the row that narrows the list: the kinds at the left, once the runs hold more than one, and the search at the right. The kinds are a Segmented, or a Select where a small window or a long language leaves it no room beside the search.
func tools(cx *core.Scope, s *State, searchRef *core.Ref) core.Node {
	m, lang := locales.For(cx), i18n.Language(cx)
	width := core.NewSignal[core.Points](cx, 0)
	filter := core.Dynamic(func(cx *core.Scope) core.Node {
		kinds, room := s.Kinds(), width.Get()
		if len(kinds) < 2 || room == 0 {
			return core.Group{}
		}
		options := []kit.Option[enginehist.Kind]{{Value: "", Label: m.FilterAll(), TestID: "chip-all"}}
		for _, k := range kinds {
			options = append(options, kit.Option[enginehist.Kind]{Value: k, Label: KindTitle(m, lang, k), TestID: "chip-" + string(k)})
		}
		segmented := kit.Segmented[enginehist.Kind]{Options: options, Value: s.Active, OnChange: s.Filter.Set, Label: m.FilterLabel()}
		if segmented.Width(cx) <= room-searchWidth-toolGap {
			return segmented
		}
		options[0].Label = m.FilterEvery()
		return kit.Select[enginehist.Kind]{Options: options, Value: s.Active, OnChange: s.Filter.Set, Label: m.FilterLabel(), Width: 220, TestID: "history-kinds"}
	})
	return core.View{OnLayout: func(b core.Bounds) { width.Set(b.Size.Width) },
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: toolGap}, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{filter}},
			core.View{Style: core.Style{Direction: core.Row, FlexShrink: core.NoShrink, Width: core.Pt(searchWidth)}, Children: []core.Node{
				kit.SearchField{Label: m.Search(), TestID: "history-search", Value: s.Query.Get, OnChange: s.Query.Set, Ref: searchRef}}},
		}}
}

// totals is the line above the list, about the runs it shows: the space they freed, or what they moved to the Trash when they freed none, and how many of all records they are while the filter or a search leaves some out.
func totals(cx *core.Scope, s *State) core.Node {
	p, m, trash := kit.PaletteOf(cx), locales.For(cx), format.For(cx).Trash()
	sum := func() (label string, bytes int64) {
		freed, trashed := Totals(s.Shown())
		if freed == 0 && trashed > 0 {
			return m.TotalTrashed(trash), trashed
		}
		return m.TotalFreed(), freed
	}
	total := core.Show{When: func() bool { _, b := sum(); return b > 0 }, Then: func(*core.Scope) core.Node {
		return core.View{TestID: "history-total", Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, Gap: 4}, Children: []core.Node{
			kit.TextFunc(func() string { l, _ := sum(); return l }, kit.FontCardTitle, kit.Regular, p.TextSecondary),
			kit.Tabular(core.Text{ContentFunc: func() string { _, b := sum(); return format.Bytes(b) },
				Style: core.Style{FontFamily: kit.FontSans(), FontWeight: kit.Bold, FontSize: kit.FontStat,
					LetterSpacingEm: kit.LetterSpacingStat, Color: p.Text}}),
		}}
	}}
	shown := core.Show{When: s.Narrowed, Then: func(*core.Scope) core.Node {
		t := kit.TextFunc(func() string { return m.CountShown(len(s.Shown()), len(s.Runs.Get())) }, kit.FontBody, kit.Regular, p.TextMuted)
		t.TestID, t.LiveRegion = "history-shown", core.LiveRegionPolite
		return t
	}}
	return core.Show{When: func() bool { _, b := sum(); return b > 0 || s.Narrowed() }, Then: func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignBaseline, RowGap: 6, ColumnGap: 18}, Children: []core.Node{total, shown}}
	}}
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

// rowTitle is a row's title, on one line: the end of an app's or a file's long name is cut.
func rowTitle(p kit.Palette, title func() string) core.Text {
	t := kit.TextFunc(title, kit.FontCardTitle, kit.Semibold, p.Text)
	t.Style.LineHeightMultiple = titleLineHeight
	t.MaxLines, t.EllipsizeMode = 1, core.EllipsizeTail
	return t
}

// runRow is one run: a button with the kind's tile, title and summary line, the start time and a chevron, which shows or hides the run's details under it. A run 放回原处 can put back shows that button left of the time; it is a sibling of the row's button, not inside it, so the row's press area lies under the line and the line itself lets presses through to it.
// enterRows is how many rows of a day come in with a motion.
const enterRows = 12

func runRow(cx *core.Scope, s *State, run enginehist.Run, index func() int) core.Node {
	p, m, f := kit.PaletteOf(cx), locales.For(cx), format.For(cx)
	open := func() bool { return s.IsOpen(run.ID) }
	meta := KindMeta(run.Kind)
	lang := i18n.Language(cx)
	// The catalog, which names a maintenance task, may come after the row.
	title := func() string { return RunTitle(m, lang, run, s.Catalog.Get(), s.home) }
	summary := RunSummary(m, f, lang, run)
	reduce := cx.Env().ReduceMotion
	head := core.View{Role: core.RoleButton, LabelFunc: func() string { return m.RunLabel(title(), summary.String(), Clock(f, run.StartedAt)) }, TestID: "run-" + run.ID + "-head",
		Expanded: open,
		OnPress:  func(core.PressEvent) { s.SetOpen(run.ID, !s.open.GetUntracked()[run.ID]) },
		// A run 放回原处 can put back offers it on a right click as well, while nothing is being cleaned or put back.
		OnContextMenu: kit.RowMenu(cx, func() []desktop.MenuItem {
			if !core.Untracked(cx, func() bool { return s.CanRestore(run.ID) && s.CanRestoreNow() }) {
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
	sentence := func(text func() string, color core.Color) core.Text {
		return core.Text{ContentFunc: text, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody,
			LineHeightMultiple: summaryLineHeight, Color: color, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}}
	}
	var line2 []core.Node
	if summary.Outcome != "" {
		line2 = append(line2, sentence(func() string { return summary.Outcome }, p.TextMuted))
	}
	if summary.Problem != "" {
		text, color := summary.Problem, p.TextMuted
		if summary.Outcome != "" {
			text = " · " + text
		}
		if summary.Attention {
			color = p.Warning
		}
		line2 = append(line2, sentence(func() string { return text }, color))
	}
	restoredNote := func() string { return RestoredNote(m, run, s.Runs.Get()) }
	line2 = append(line2, core.Show{When: func() bool { return restoredNote() != "" }, Then: func(*core.Scope) core.Node {
		t := sentence(func() string { return " · " + restoredNote() }, p.TextMuted)
		t.TestID = "run-" + run.ID + "-restored"
		return t
	}})
	restore := core.Show{When: func() bool { return s.CanRestore(run.ID) }, Then: func(*core.Scope) core.Node {
		return kit.Button{Variant: kit.ButtonGhost, TestID: "run-" + run.ID + "-restore",
			TextFunc: func() string {
				if s.RestoringRun(run.ID) {
					return m.Restoring()
				}
				return m.Restore()
			},
			Busy:     func() bool { return s.RestoringRun(run.ID) },
			Disabled: func() bool { return !s.CanRestoreNow() },
			OnPress:  func() { s.Restore(run.ID) }}
	}}
	line := core.View{PointerEvents: core.PointerEventsBoxNone,
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14, Padding: core.Symmetric(12, 18)},
		Children: []core.Node{
			inert(core.Style{FlexShrink: core.NoShrink}, kit.IconTile{Tone: meta.Tone, Size: 38, GlyphSize: 19, Glyph: meta.Glyph, Radius: kit.RadiusCardIcon}),
			inert(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2},
				rowTitle(p, title),
				// A summary too long for the line takes another: its end says what was not done.
				core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, MinWidth: core.Pt(0)}, Children: line2},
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
	}
	var children []core.Node
	if deps := DepsKey.Use(cx); run.Kind != enginehist.KindMaintenance {
		items := s.restorableItems(cx, run)
		var lines []core.Node
		for i, line := range RunLines(run, deps.Home) {
			// An item the list below offers to put back is not named twice.
			listed := func() bool {
				return line.Moved && slices.ContainsFunc(items.Get(), func(item app.RestorableItem) bool { return item.Path == line.Path })
			}
			lines = append(lines, core.Show{When: func() bool { return !listed() }, Then: func(cx *core.Scope) core.Node {
				return detailLine(cx, p, s, deps, run.ID, line, "run-line-"+strconv.Itoa(i))
			}})
		}
		if len(lines) > 0 {
			body = core.View{Style: list, TestID: "run-lines", Children: lines}
		}
		children = append(children, itemsInTrash(cx, s, run.ID, items.Get))
	}
	times := kit.Tabular(kit.Text(RunTimes(m, format.For(cx), run),
		kit.FontSmall, kit.Regular, p.TextMuted))
	times.Style.Margin = core.Edges{Top: 10}
	times.TestID = "run-times"
	return core.View{TestID: "run-details", Selectable: true, Style: core.Style{Padding: core.Edges{Top: 4, Right: 18, Bottom: 16, Left: 70}, Background: p.SurfaceList,
		Borders: core.Edges{Top: 1}, BorderColor: p.BorderSubtle}, Children: slices.Concat([]core.Node{body}, children, []core.Node{times})}
}

// maxItems is how many of the items still in the Trash a run lists, the largest ones.
const maxItems = 50

// itemsInTrash lists what 放回原处 can still put back of the run with ID id, each with a button for it alone. A run whose only item its title names already lists none.
func itemsInTrash(cx *core.Scope, s *State, id string, items func() []app.RestorableItem) core.Node {
	p, m, trash := kit.PaletteOf(cx), locales.For(cx), format.For(cx).Trash()
	shown := func() []app.RestorableItem { all := items(); return all[:min(len(all), maxItems)] }
	row := func(cx *core.Scope, item app.RestorableItem) core.Node {
		dir, name := filepath.Split(item.Path)
		put := func() { s.Restore(id, item.Path) }
		text := func(content string, color core.Color, st core.Style) core.Text {
			st.FontFamily, st.FontSize, st.Color = kit.FontSans(), kit.FontBody, color
			return core.Text{Content: content, MaxLines: 1, EllipsizeMode: core.EllipsizeMiddle, Style: st}
		}
		return core.View{TestID: "restore-item-" + name, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, MinHeight: core.Pt(28)},
			OnContextMenu: kit.RowMenu(cx, func() []desktop.MenuItem {
				menu := []desktop.MenuItem{kit.CopyPathItem(cx, item.Path)}
				if core.Untracked(cx, s.CanRestoreNow) {
					menu = slices.Insert(menu, 0, desktop.MenuItem{Label: m.Restore(), OnSelect: put})
				}
				return menu
			}),
			Children: []core.Node{
				text(name, p.Text, core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(80)}),
				text(shortDir(dir, s.home), p.TextMuted, core.Style{FlexGrow: 1, FlexShrink: core.Shrink(3), FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}),
				kit.Tabular(text(format.Bytes(item.Size), p.TextSecondary, core.Style{FlexShrink: core.NoShrink})),
				kit.Button{Text: m.Restore(), Label: m.RestoreItem(name), Variant: kit.ButtonLink, TestID: "restore-item-" + name + "-button",
					Busy: func() bool { return s.RestoringItem(id, item.Path) }, Disabled: func() bool { return !s.CanRestoreNow() }, OnPress: put},
			}}
	}
	return core.Show{When: func() bool { return len(items()) > 0 }, Then: func(*core.Scope) core.Node {
		return core.View{TestID: "run-items", Role: core.RoleGroup, Label: m.ItemsInTrash(trash), Style: core.Style{Margin: core.Edges{Top: 14}}, Children: []core.Node{
			core.View{Style: core.Style{Margin: core.Edges{Bottom: 4}}, Children: []core.Node{kit.Text(m.ItemsInTrash(trash), kit.FontSmall, kit.Semibold, p.TextMuted)}},
			core.Each(shown, func(i app.RestorableItem) string { return i.Path }, func(cx *core.Scope, item func() app.RestorableItem, _ func() int) core.Node {
				return row(cx, item())
			}),
			core.Show{When: func() bool { return len(items()) > maxItems }, Then: func(*core.Scope) core.Node {
				t := kit.TextFunc(func() string { return m.ItemsMore(len(items()) - maxItems) }, kit.FontSmall, kit.Regular, p.TextMuted)
				t.Style.Margin, t.TestID = core.Edges{Top: 6}, "run-items-more"
				return t
			}},
		}}
	}}
}

// shortDir is the folder dir without a closing separator, and with ~ for home.
func shortDir(dir, home string) string {
	dir = filepath.Clean(dir)
	if home == "" {
		return dir
	}
	if rest, ok := strings.CutPrefix(dir, filepath.Clean(home)); ok && (rest == "" || os.IsPathSeparator(rest[0])) {
		return "~" + rest
	}
	return dir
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
