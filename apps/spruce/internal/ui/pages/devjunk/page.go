// Package devjunk is the 开发者 drill-down view of 概览, in two tabs over 概览's latest check: 项目, each project's build output with its last activity and Git status (a project with uncommitted changes can never be checked), and 工具缓存, the developer tools' caches. It never scans; its clean, its confirmation (commands, permanent deletions and the Trash counted apart), the cleaning overlay and the toast are the shared drill-down view's (cleanflow.Drill) over store.Overview.
package devjunk

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/cleanup"
	engdev "spruce/apps/spruce/internal/engine/devjunk"
	"spruce/apps/spruce/internal/ui/cleanflow"
	flow "spruce/apps/spruce/internal/ui/cleanflow/locales"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/devjunk/locales"
	"spruce/apps/spruce/internal/ui/pages/overview"
	"spruce/apps/spruce/internal/ui/store"
)

// Page is the 开发者 view.
func Page(cx *core.Scope) core.Node {
	deps := DepsKey.Use(cx)
	d := cleanflow.NewDrill(cx, string(nav.DevJunk), overview.CleanToast)
	k := keptKey.Use(cx)
	// A link that asks for a tab or a category opens on it with every project shown; otherwise the view opens as it was left.
	if t, asked := firstTab(nav.Use(cx), d.Reveal); asked {
		k.tab.Set(t)
		k.filter.Set(FilterAll)
	}
	rev := revealer(deps.Files)
	l := newLists(cx, d, store.Use(cx).Settings, k.filter, k.sort)
	cleanRef := new(core.Ref)
	return cleanflow.InLanguage(func(cx *core.Scope) core.Node { return view(cx, d, l, k, rev, cleanRef) })
}

// view is the page over d, in the language the app shows.
func view(cx *core.Scope, d *cleanflow.Drill, l *lists, k *kept, rev reveal, cleanRef *core.Ref) core.Node {
	tab := k.tab
	tabs := kit.Tabs[nav.DevTab]{Label: nav.DevJunk.Title(cx), Value: tab.Get, OnChange: tab.Set, Options: []kit.Option[nav.DevTab]{
		{Value: nav.DevProjects, Label: locales.TabProjects(cx), Glyph: "folder", TestID: "tab-projects"},
		{Value: nav.DevTools, Label: locales.TabTools(cx), Glyph: "category/cache", TestID: "tab-tools"},
	}}
	body := core.Show{When: func() bool { return d.Result() != nil }, Then: func(*core.Scope) core.Node {
		return core.Dynamic(func(*core.Scope) core.Node {
			if tab.Get() == nav.DevTools {
				return core.Func(func(cx *core.Scope) core.Node { return toolsTab(cx, d, l, rev) })
			}
			return core.Func(func(cx *core.Scope) core.Node { return projectsTab(cx, d, l, k.filter, k.sort, rev) })
		})
	}}
	// The bar of the tab shown stays pinned under the page while it lists something.
	barOf := core.NewMemo(cx, func() nav.DevTab {
		switch t := tab.Get(); {
		case d.Result() == nil:
		case t == nav.DevTools && len(l.tools.Get()) > 0, t == nav.DevProjects && len(l.projects.Get()) > 0:
			return t
		}
		return ""
	})
	footer := core.Dynamic(func(*core.Scope) core.Node {
		switch barOf.Get() {
		case nav.DevTools:
			return core.Func(func(cx *core.Scope) core.Node { return toolsBar(cx, d, l, cleanRef) })
		case nav.DevProjects:
			return core.Func(func(cx *core.Scope) core.Node { return projectsBar(cx, d, l, cleanRef) })
		}
		return core.Group{}
	})
	return core.Group{
		kit.Page{TestID: "drill-dev-junk", Ref: d.Page, ScrollKey: nav.DevJunk, Header: kit.PageHeader{Route: nav.DevJunk, Reread: cleanflow.DrillRecheck(d)},
			Tabs:    core.Show{When: func() bool { return d.Result() != nil }, Then: func(*core.Scope) core.Node { return tabs }},
			Section: func() string { return string(tab.Get()) }, Footer: footer, Children: []core.Node{
				cleanflow.DrillStatus(cx, d), cleanflow.DrillNotices(cx, d, DeniedNotice), body,
			}},
		cleanflow.DrillLayers(cx, d),
	}
}

// lists are the view's lists over the latest check, which its tabs and the bar pinned under them read.
type lists struct {
	tools, artifacts *core.Memo[[]cleanup.Category]
	projects         *core.Memo[[]engdev.Project]
	// byProject is each project's build output (ArtifactsByProject), made once per result.
	byProject *core.Memo[map[string][]ProjectArtifact]
	// shown are the projects the 项目 filter shows, in its order, and shownArtifacts their build output: what the bar of 项目 counts and cleans.
	shown          *core.Memo[[]engdev.Project]
	shownArtifacts *core.Memo[[]cleanup.Category]
}

// newLists makes the view's lists in cx, with the projects shown under filter by the idle days of set, in the order order.
func newLists(cx *core.Scope, d *cleanflow.Drill, set *store.Settings, filter *core.Signal[ProjectFilter], order *core.Signal[ProjectSort]) *lists {
	l := &lists{
		tools:     core.NewMemoFunc(cx, func() []cleanup.Category { t, _ := SplitGroups(d.Categories()); return t }, nil),
		artifacts: core.NewMemoFunc(cx, func() []cleanup.Category { _, a := SplitGroups(d.Categories()); return a }, nil),
		projects: core.NewMemoFunc(cx, func() []engdev.Project {
			if r := d.Result(); r != nil {
				return r.Projects
			}
			return nil
		}, nil),
	}
	l.byProject = core.NewMemoFunc(cx, func() map[string][]ProjectArtifact { return ArtifactsByProject(l.projects.Get(), l.artifacts.Get()) }, nil)
	now := timeNow()
	l.shown = core.NewMemoFunc(cx, func() []engdev.Project {
		return SortProjects(FilterProjects(l.projects.Get(), filter.Get(), set.Value().Cleanup.DevArtifactMinAgeDays, now), order.Get())
	}, nil)
	l.shownArtifacts = core.NewMemoFunc(cx, func() []cleanup.Category { return ArtifactsOf(l.shown.Get(), l.artifacts.Get()) }, nil)
	return l
}

// toolsBar is 工具缓存's bar: what is checked among the tools' caches, and 清理.
func toolsBar(cx *core.Scope, d *cleanflow.Drill, l *lists, cleanRef *core.Ref) core.Node {
	totals := func() cleanflow.Totals { return cleanflow.SelectedTotals(l.tools.Get(), d.Selection.Get()) }
	return cleanflow.DrillBar(d,
		func() kit.Stat { return kit.Stat{Label: flow.Selected(cx), Value: flow.Items(cx, totals().Count)} },
		func() kit.Stat { return kit.Stat{Label: flow.SelectedSize(cx), Value: format.Bytes(totals().Bytes)} },
		l.tools.Get,
		func() {
			cats := l.tools.GetUntracked()
			d.RequestClean(cats, cleanflow.CleanPlanDialog, overlaySub(cats, d.Selection.GetUntracked()), cleanRef)
		}, cleanRef)
}

// projectsBar is 项目's bar: the projects checked among those the filter shows, and 清理, which cleans only those.
func projectsBar(cx *core.Scope, d *cleanflow.Drill, l *lists, cleanRef *core.Ref) core.Node {
	totals := func() cleanflow.Totals { return cleanflow.SelectedTotals(l.shownArtifacts.Get(), d.Selection.Get()) }
	return cleanflow.DrillBar(d,
		func() kit.Stat {
			return kit.Stat{Label: flow.Selected(cx), Value: locales.ProjectsSelected(cx, SelectedProjects(l.shown.Get(), d.Selection.Get()))}
		},
		func() kit.Stat { return kit.Stat{Label: flow.SelectedSize(cx), Value: format.Bytes(totals().Bytes)} },
		l.shownArtifacts.Get,
		func() {
			cats, shown := l.shownArtifacts.GetUntracked(), l.shown.GetUntracked()
			confirm := func(lang string, cats []cleanup.Category, sel cleanflow.Selection) kit.ConfirmDialog {
				return cleanflow.PlanDialog(lang, cleanflow.CleanConfirmation(lang, cats, sel), ProjectPlan(shown, cats, sel))
			}
			d.RequestClean(cats, confirm, overlaySub(cats, d.Selection.GetUntracked()), cleanRef)
		}, cleanRef)
}

// overlaySub is OverlaySub of the plan of sel, for the clean to write in the language shown.
func overlaySub(cats []cleanup.Category, sel cleanflow.Selection) func(lang string) string {
	plan := cleanflow.CleanPlan(cats, sel)
	return func(lang string) string { return OverlaySub(lang, plan) }
}

// firstTab is the tab a link asks the view to open on, and whether one asks: the tab it names (nav.Navigator.GoDevTab), else the tab of the category it reveals, 工具缓存 for a tool's and 项目 for build output.
func firstTab(n *nav.Navigator, reveal string) (nav.DevTab, bool) {
	if n != nil {
		if t := n.TakeDevTab(); t != "" {
			return t, true
		}
	}
	_, id, ok := strings.Cut(reveal, ":")
	switch {
	case !ok:
		return "", false
	case strings.HasPrefix(id, "artifact-"):
		return nav.DevProjects, true
	}
	return nav.DevTools, true
}

// toolsTab is 工具缓存: the tools' caches in one CategoryList, whose 推荐, 全选 and 全不选 act on them only; its 清理 is in the pinned bar (toolsBar).
func toolsTab(cx *core.Scope, d *cleanflow.Drill, l *lists, rev reveal) core.Node {
	tools := l.tools
	empty := core.NewMemo(cx, func() bool { return len(tools.Get()) == 0 })
	failed, checking := core.NewMemo(cx, d.Failed), core.NewMemo(cx, d.Checking)
	meta := nav.DevJunk.Meta()
	return core.Dynamic(func(*core.Scope) core.Node {
		if empty.Get() && failed.Get() {
			return core.Func(func(cx *core.Scope) core.Node { return cleanflow.DrillFailed(cx, d) })
		}
		if empty.Get() && checking.Get() {
			return core.Group{}
		}
		if empty.Get() {
			return core.Func(func(*core.Scope) core.Node {
				return kit.EmptyState{Title: locales.ToolsEmptyTitle(cx), Description: locales.ToolsEmptyDescription(cx), Tone: meta.Tone, Glyph: meta.Glyph, TestID: "drill-empty"}
			})
		}
		return core.Func(func(*core.Scope) core.Node {
			return core.View{TestID: "section-tools", Style: core.Style{Gap: 10, FlexShrink: core.NoShrink}, Children: []core.Node{
				cleanflow.CategoryList{Categories: tools.Get, Selection: d.Selection.Get, Label: locales.TabTools(cx), Reveal: rev, Disabled: d.Cleaning, Open: d.Open, OnOpen: d.SetOpen,
					OnChange: func(next cleanflow.Selection) {
						d.Change(cleanflow.WithinGroup(d.Selection.GetUntracked(), tools.GetUntracked(), next))
					},
					OnRecommend: func() { d.Recommend(tools.GetUntracked()) }, CanUndo: d.CanUndo, Expand: d.Reveal, Scroll: d.ScrollTo, TestID: "list-tools"},
			}}
		})
	})
}
