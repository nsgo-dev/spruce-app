package devjunk

import (
	"path/filepath"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/i18n"

	engdev "spruce/apps/spruce/internal/engine/devjunk"
	"spruce/apps/spruce/internal/ui/cleanflow"
	flow "spruce/apps/spruce/internal/ui/cleanflow/locales"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/devjunk/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// projectsTab is 项目: the filters, the order and the projects with 全选 and 全不选 (which leave held projects alone), whose 清理 is in the pinned bar (projectsBar); or why there are none.
func projectsTab(cx *core.Scope, d *cleanflow.Drill, l *lists, filter *core.Signal[ProjectFilter], order *core.Signal[ProjectSort], rev reveal) core.Node {
	set := store.Use(cx).Settings
	none := core.NewMemo(cx, func() bool { return len(l.projects.Get()) == 0 })
	return core.Dynamic(func(*core.Scope) core.Node {
		if none.Get() {
			return core.Func(func(cx *core.Scope) core.Node { return noProjects(cx, d, set) })
		}
		return core.Func(func(cx *core.Scope) core.Node {
			return projectList(cx, d, set, l, filter, order, rev)
		})
	})
}

// noProjects is the 项目 tab without projects: no project folder set (with the way to 设置), the check of the source failed, or none found in them.
func noProjects(cx *core.Scope, d *cleanflow.Drill, set *store.Settings) core.Node {
	pal := kit.PaletteOf(cx)
	noRoots := func() bool { return set.Loaded() && len(set.Value().Cleanup.DevProjectRoots) == 0 }
	text := func(s func() string, testID string) core.Text {
		return core.Text{ContentFunc: s, TestID: testID, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5,
			Color: pal.TextSecondary, TextAlign: core.TextAlignCenter}}
	}
	box := core.Style{AlignItems: core.AlignCenter, Gap: 8, Padding: core.Symmetric(40, 0), FlexShrink: core.NoShrink}
	return core.Dynamic(func(*core.Scope) core.Node {
		if noRoots() {
			return core.Func(func(*core.Scope) core.Node {
				return core.View{TestID: "projects-roots", Style: box, Children: []core.Node{
					text(func() string { return locales.NoRoots(cx) }, ""),
					kit.Link{Text: func() string { return locales.GoToSettings(cx) }, OnPress: func() {
						if n := nav.Use(cx); n != nil {
							n.GoSettings(nav.SettingsCleanup)
						}
					}},
				}}
			})
		}
		if d.Failed() {
			return core.Func(func(cx *core.Scope) core.Node { return cleanflow.DrillFailed(cx, d) })
		}
		return core.Func(func(*core.Scope) core.Node {
			return core.View{Style: box, Children: []core.Node{
				text(func() string {
					return RootsNotice(i18n.Language(cx), set.Value().Cleanup.DevProjectRoots, set.Loaded())
				}, "projects-empty"),
			}}
		})
	})
}

// projectList is the 项目 tab with projects, under filter, in order.
func projectList(cx *core.Scope, d *cleanflow.Drill, set *store.Settings, l *lists, filter *core.Signal[ProjectFilter], order *core.Signal[ProjectSort], rev reveal) core.Node {
	days := func() int { return set.Value().Cleanup.DevArtifactMinAgeDays }
	shown, artifacts := l.shown, l.artifacts.Get
	revealPath := cleanflow.Revealer(cx, rev)
	disabled := d.Cleaning
	chips := core.Dynamic(func(*core.Scope) core.Node {
		idle := IdleLabel(i18n.Language(cx), days())
		return core.Func(func(*core.Scope) core.Node {
			return kit.Segmented[ProjectFilter]{Label: locales.FilterLabel(cx), Value: filter.Get, OnChange: filter.Set, Options: []kit.Option[ProjectFilter]{
				{Value: FilterAll, Label: locales.FilterAll(cx), TestID: "projects-filter-all"},
				{Value: FilterIdle, Label: idle, TestID: "projects-filter-idle"},
				{Value: FilterDirty, Label: locales.FilterDirty(cx), TestID: "projects-filter-dirty"},
			}}
		})
	})
	summary := func() string {
		var size int64
		for _, p := range shown.Get() {
			size += p.Size
		}
		return locales.ProjectsSummary(cx, len(shown.Get()), format.Bytes(size))
	}
	toolbar := core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, RowGap: 8, ColumnGap: 12, FlexShrink: core.NoShrink},
		Children: []core.Node{
			core.View{Style: core.Style{AutoMargin: core.SideRight, MaxWidth: core.Pct(100)}, Children: []core.Node{chips}},
			kit.Segmented[ProjectSort]{Label: locales.SortLabel(cx), Value: order.Get, OnChange: order.Set, Options: []kit.Option[ProjectSort]{
				{Value: SortSize, Label: locales.SortSize(cx), TestID: "projects-sort-size"},
				{Value: SortActive, Label: locales.SortActive(cx), TestID: "projects-sort-active"},
			}},
		}}
	tools := core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, RowGap: 8, ColumnGap: 12, FlexShrink: core.NoShrink},
		Children: []core.Node{
			core.View{Style: core.Style{AutoMargin: core.SideRight}, Children: []core.Node{
				kit.Tabular(kit.TextFunc(summary, kit.FontBody, kit.Regular, kit.PaletteOf(cx).TextSecondary))}},
			kit.Button{Text: flow.SelectAll(cx), Variant: kit.ButtonLink, Disabled: disabled, TestID: "select-all", OnPress: func() {
				d.Change(SetProjects(d.Selection.GetUntracked(), shown.GetUntracked(), core.Untracked(cx, artifacts), true))
			}},
			kit.Button{Text: flow.SelectNone(cx), Variant: kit.ButtonLink, Quiet: true, Disabled: disabled, TestID: "select-none", OnPress: func() {
				d.Change(SetProjects(d.Selection.GetUntracked(), shown.GetUntracked(), core.Untracked(cx, artifacts), false))
			}},
		}}
	// Past virtualAfter projects the list lays out at its full length in the page but mounts only the rows near view.
	long := core.NewMemo(cx, func() bool { return len(shown.Get()) > virtualAfter })
	rows := core.Dynamic(func(*core.Scope) core.Node {
		if !long.Get() {
			return core.Func(func(*core.Scope) core.Node {
				return core.Each(shown.Get, func(p engdev.Project) string { return p.ID }, func(cx *core.Scope, p func() engdev.Project, i func() int) core.Node {
					return projectRow(cx, d, l, p, i, disabled, revealPath)
				})
			})
		}
		return core.Func(func(*core.Scope) core.Node {
			return core.List{Viewport: core.ListViewportParent, EstimatedSize: projectRowHeight,
				Count: func() int { return len(shown.Get()) },
				Key:   func(i int) any { return shown.GetUntracked()[i].ID },
				Row: func(cx *core.Scope, r core.ListRow) core.Node {
					// A row's cell moves to another project as the list scrolls: the row is made again for the project it shows.
					return core.Dynamic(func(*core.Scope) core.Node {
						s, i := shown.Get(), r.Index()
						if i >= len(s) {
							return core.Group{}
						}
						p := s[i]
						return core.Func(func(cx *core.Scope) core.Node {
							return projectRow(cx, d, l, func() engdev.Project { return p }, r.Index, disabled, revealPath)
						})
					})
				}}
		})
	})
	list := kit.Card{Clip: true, TestID: "projects", Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{
		core.View{Role: core.RoleGroup, Label: locales.TabProjects(cx), Children: []core.Node{rows}},
	}}
	return core.Group{toolbar, tools, list}
}

// virtualAfter is how many projects the 项目 tab mounts at once; projectRowHeight is a closed row's height, the list's estimate.
const (
	virtualAfter                 = 40
	projectRowHeight core.Points = 74
)

// projectRow is one project: its checkbox (disabled, with the reason as its tooltip, for a held project), name, path and kinds of build output, Git status, last activity, size, and its build output once expanded.
func projectRow(cx *core.Scope, d *cleanflow.Drill, l *lists, p func() engdev.Project, index func() int, disabled func() bool, reveal func(string)) core.Node {
	pal, f, lang := kit.PaletteOf(cx), format.For(cx), i18n.Language(cx)
	id := core.Untracked(cx, p).ID
	key := cleanflow.ProjectKey(id)
	open := func() bool { return d.Open(key) }
	name := func() string { return filepath.Base(p().Path) }
	arts := core.NewMemoFunc(cx, func() []ProjectArtifact { return l.byProject.Get()[id] }, nil)
	state := core.NewMemo(cx, func() cleanflow.CheckState { return ProjectState(arts.Get(), d.Selection.Get()) }).Get
	checkable := func() bool { return Checkable(p(), arts.Get()) }
	setChecked := func(on bool) {
		d.Change(SetProjects(d.Selection.GetUntracked(), []engdev.Project{core.Untracked(cx, p)}, l.artifacts.GetUntracked(), on))
	}
	check := core.Dynamic(func(*core.Scope) core.Node {
		tip := HoldTip(lang, p())
		box := kit.Checkbox{Label: core.Untracked(cx, name), TestID: "project-" + id + "-check",
			Checked:       func() bool { return state() == cleanflow.CheckAll },
			Indeterminate: func() bool { return state() == cleanflow.CheckSome },
			Disabled:      func() bool { return disabled() || !checkable() },
			OnChange:      setChecked}
		return core.Func(func(*core.Scope) core.Node {
			if tip == "" {
				return box
			}
			return core.View{Tooltip: kit.TooltipOf(pal, tip), Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{box}}
		})
	})
	git := core.Dynamic(func(*core.Scope) core.Node {
		g := GitLabelOf(lang, p())
		return core.Func(func(*core.Scope) core.Node {
			switch {
			case g.Text == "":
				return core.Group{}
			case g.Badge:
				// The badge aligns itself to the start of its parent; a box of its own centres it in the row.
				return core.View{Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{
					kit.Badge{Text: g.Text, Glyph: "alert", Level: kit.LevelWarning, TestID: "project-" + id + "-git"},
				}}
			}
			// Beside a project's name a long status gives way first, cut with its whole text as the tooltip.
			t := kit.Text(g.Text, kit.FontSmall, kit.Regular, pal.TextMuted)
			t.TestID, t.MaxLines, t.EllipsizeMode = "project-"+id+"-git", 1, core.EllipsizeTail
			return core.View{Tooltip: kit.TooltipOf(pal, g.Text), Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{t}}
		})
	})
	ellipsis := func(t core.Text) core.Text {
		t.MaxLines, t.EllipsizeMode = 1, core.EllipsizeTail
		return t
	}
	toggle := func() { d.SetOpen(key, !core.Untracked(cx, open)) }
	menu := kit.RowMenu(cx, func() []desktop.MenuItem {
		path := core.Untracked(cx, p).Path
		items := []desktop.MenuItem{kit.RevealItem(cx, f.FileManager(), func() { reveal(path) }), kit.CopyPathItem(cx, path)}
		if core.Untracked(cx, disabled) || !core.Untracked(cx, checkable) {
			return items
		}
		label, on := flow.Select(cx), true
		if core.Untracked(cx, state) == cleanflow.CheckAll {
			label, on = flow.Deselect(cx), false
		}
		return append(items, desktop.MenuItem{Separator: true}, desktop.MenuItem{Label: label, OnSelect: func() { setChecked(on) }})
	})
	// The whole head opens and closes the build output; the chevron, last, stays the control the keyboard reaches.
	head := core.View{TestID: "project-" + id + "-head", NoFocus: true, OnPress: func(core.PressEvent) { toggle() }, OnContextMenu: menu,
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14, Padding: core.Symmetric(14, 18), Cursor: core.CursorPointer,
			Hover: &core.Style{Background: pal.SurfaceRowHover}},
		Children: []core.Node{
			check,
			core.View{Tooltip: kit.TooltipOf(pal, core.Untracked(cx, p).Path), Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(120), Gap: 2}, Children: []core.Node{
				ellipsis(kit.TextFunc(name, kit.FontCardTitle, kit.Semibold, pal.Text)),
				ellipsis(kit.TextFunc(func() string { return ProjectSub(p()) }, kit.FontSmall, kit.Regular, pal.TextMuted)),
			}},
			git,
			kit.Tabular(kit.TextFunc(func() string { return f.Relative(p().LastActive, timeNow()) }, kit.FontSmall, kit.Regular, pal.TextSecondary)),
			core.View{Style: core.Style{MinWidth: core.Pt(72), AlignItems: core.AlignEnd, FlexShrink: core.NoShrink}, Children: []core.Node{
				kit.Tabular(kit.TextFunc(func() string { return format.Bytes(p().Size) }, kit.FontCardTitle, kit.Bold, pal.Text)),
			}},
			kit.IconButton{Glyph: "reveal", Label: flow.ShowItem(cx, core.Untracked(cx, name), f.FileManager()), TestID: "project-" + id + "-reveal",
				OnPress: func() { reveal(core.Untracked(cx, p).Path) }},
			expandButton(cx, "project-"+id+"-expand", name, open, toggle),
		}}
	items := core.Show{When: open, Then: func(cx *core.Scope) core.Node {
		return core.View{Role: core.RoleGroup, Label: locales.ProjectItems(cx, core.Untracked(cx, name)), TestID: "project-" + id + "-items",
			Style: core.Style{Padding: core.Symmetric(4, 0), Background: pal.SurfaceList, Borders: core.Edges{Top: 1}, BorderColor: pal.BorderSubtle},
			Children: []core.Node{core.Each(arts.Get, func(a ProjectArtifact) string { return a.Category.ID + "/" + a.Item.ID },
				func(cx *core.Scope, a func() ProjectArtifact, _ func() int) core.Node {
					art := core.Untracked(cx, a)
					return cleanflow.ItemRow{Item: art.Item, Disabled: disabled, Reveal: reveal,
						Checked: func() bool { return d.Selection.Get().Has(art.Category.ID, art.Item.ID) },
						OnChange: func(on bool) {
							d.Change(cleanflow.SetItem(d.Selection.GetUntracked(), art.Category, art.Item.ID, on))
						}}
				})}}
	}}
	return core.View{Role: core.RoleGroup, LabelFunc: name, TestID: "project-" + id,
		StyleFunc: func() core.Style {
			st := core.Style{FlexShrink: core.NoShrink}
			if index() > 0 {
				st.Borders, st.BorderColor = core.Edges{Top: 1}, pal.BorderSubtle
			}
			return st
		},
		Children: []core.Node{head, items}}
}

// expandButton opens and closes a project's build output (.icon-button.category-expand): open reports whether it shows, toggle opens or closes it.
func expandButton(cx *core.Scope, testID string, title func() string, open func() bool, toggle func()) core.Node {
	pal := kit.PaletteOf(cx)
	return core.View{Role: core.RoleButton, TestID: testID, Expandable: func() bool { return true }, Expanded: open,
		LabelFunc: func() string {
			if open() {
				return flow.Collapse(cx, title())
			}
			return flow.Expand(cx, title())
		},
		Style: core.Style{Width: core.Pt(30), Height: core.Pt(30), FlexShrink: core.NoShrink, CornerRadius: 15, AlignItems: core.AlignCenter,
			JustifyContent: core.JustifyCenter, Color: pal.TextSecondary, Cursor: core.CursorPointer,
			FocusVisible: kit.FocusRingOf(pal, 2, 2),
			Hover:        &core.Style{Background: pal.SurfaceButtonGhost, Color: pal.Text}},
		OnPress: func(core.PressEvent) { toggle() },
		Children: []core.Node{core.Dynamic(func(*core.Scope) core.Node {
			glyph := "chevron-down"
			if open() {
				glyph = "chevron-up"
			}
			return core.Func(func(*core.Scope) core.Node { return kit.Glyph{Name: glyph, Size: 16, Color: core.CurrentColor} })
		})},
	}
}
