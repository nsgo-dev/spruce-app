package health

import (
	"cmp"
	"maps"
	"runtime"
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/kit/table"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

// processTableID is the TestID of the table of processes.
const processTableID = "process-table"

// ProcessesPage is the 进程 page.
func ProcessesPage(cx *core.Scope) core.Node {
	l := newProcessList(cx, NewState(cx, DepsKey.Use(cx).Sysinfo))
	return translated(l.page)
}

// target is what the inspector shows: a process, or an app when App is set. Process is then empty, and nothing can be quit.
type target struct {
	App     string
	Process sysinfo.ProcessUsage
}

func (t target) key() string {
	if t.App != "" {
		return appKey(t.App)
	}
	return processKey(t.Process)
}

// members are the target's processes in v, none once it is gone.
func (t target) members(v *sysinfo.Vitals) []sysinfo.ProcessUsage {
	if t.App == "" {
		if p := matchProcess(v, t.Process); p != nil {
			return []sysinfo.ProcessUsage{*p}
		}
		return nil
	}
	var out []sysinfo.ProcessUsage
	for _, p := range allProcesses(v) {
		if p.Name == t.App {
			out = append(out, p)
		}
	}
	return out
}

// quitAsk is a quit the user asked for, before the confirmation.
type quitAsk struct {
	key   string
	force bool
}

// processList is the 进程 page's own state.
type processList struct {
	s    *State
	deps Deps
	// query, apps, sorting and open are what the user chose to see: the search, the processes by app, the order and the apps whose processes show.
	query    *core.Signal[string]
	apps     *core.Signal[bool]
	sorting  *core.Signal[table.Sort]
	open     *core.Signal[map[string]bool]
	selected *core.Signal[*target]
	ask      *core.Signal[quitAsk]
	note     *core.Signal[quitNote]
	traffic  func() map[int32]sysinfo.NetworkIO
	icons    *programIcons
	search   *core.Ref
	aside    *aside
	shown    *core.Memo[shownProcesses]
}

// shownProcesses are the rows and how many processes the search left of all.
type shownProcesses struct {
	rows       []processRow
	found, all int
}

func newProcessList(cx *core.Scope, s *State) *processList {
	deps := DepsKey.Use(cx)
	l := &processList{s: s, deps: deps, query: core.NewSignal(cx, ""), apps: core.NewSignal(cx, false),
		sorting: core.NewSignal(cx, table.Sort{Key: string(colCPU), Descending: true}), open: core.NewSignalFunc(cx, map[string]bool{}, nil),
		selected: core.NewSignal[*target](cx, nil), ask: core.NewSignal(cx, quitAsk{}), note: core.NewSignal(cx, quitNoNote),
		icons: newProgramIcons(cx), search: new(core.Ref), aside: newAside(cx)}
	if runtime.GOOS == "darwin" {
		l.traffic = hold(cx, s, watchTraffic(cx, deps.Runner, false).rates.Get, func(map[int32]sysinfo.NetworkIO) bool { return true })
	} else {
		l.traffic = func() map[int32]sysinfo.NetworkIO { return nil }
	}
	l.shown = core.NewMemoFunc(cx, l.list, nil)
	if n := nav.Use(cx); n != nil {
		// A process pressed elsewhere is shown here, whatever a search or a pause leaves out.
		cx.Effect(func() {
			if p := n.TakeProcess(); p != nil {
				cx.Batch(func() {
					l.query.Set("")
					if core.Untracked(cx, s.Paused) {
						s.TogglePause()
					}
					l.relate(*p)
				})
			}
		})
	}
	return l
}

func (l *processList) list() shownProcesses {
	all := allProcesses(l.s.Latest())
	net := l.traffic()
	found := matching(all, l.query.Get())
	sort := l.sorting.Get()
	order := processOrder{by: column(sort.Key), descending: sort.Descending}
	out := shownProcesses{found: len(found), all: len(all)}
	if l.apps.Get() {
		out.rows = byApp(found, net, l.open.Get(), order)
	} else {
		out.rows = eachProcess(found, net, order)
	}
	return out
}

// selectKey selects the row of key, "" for none.
func (l *processList) selectKey(key string) {
	if key == "" {
		l.choose(nil)
		return
	}
	rows := core.Untracked(l.s.cx, l.shown.Get).rows
	i := slices.IndexFunc(rows, func(r processRow) bool { return r.Key == key })
	switch {
	case i < 0:
	case rows[i].Count > 0:
		l.choose(&target{App: rows[i].Name})
	default:
		l.choose(&target{Process: rows[i].ProcessUsage})
	}
}

// choose shows t in the inspector, nil for no row.
func (l *processList) choose(t *target) {
	l.s.cx.Batch(func() {
		l.ask.Set(quitAsk{})
		l.note.Set(quitNoNote)
		l.selected.Set(t)
		l.aside.show()
	})
}

// relate selects a relative of the process shown, whose app opens so the row is there.
func (l *processList) relate(p sysinfo.ProcessUsage) {
	l.s.cx.Batch(func() {
		l.setOpen(appKey(p.Name), true)
		l.choose(&target{Process: p})
	})
}

func (l *processList) setOpen(key string, open bool) {
	next := maps.Clone(l.open.GetUntracked())
	if open {
		next[key] = true
	} else {
		delete(next, key)
	}
	l.open.Set(next)
}

// program is the path of the selected row's program, "" for none.
func (l *processList) program(t target, v *sysinfo.Vitals) string {
	if t.App == "" {
		return t.Process.Executable
	}
	return together(t.members(v)).Executable
}

// selectedKey is the key of the selected row, "" for none (tracked).
func (l *processList) selectedKey() string {
	if t := l.selected.Get(); t != nil {
		return t.key()
	}
	return ""
}

// inspecting reports whether the inspector shows (tracked).
func (l *processList) inspecting() bool { return l.selected.Get() != nil && !l.aside.shut.Get() }

func (l *processList) page(cx *core.Scope) core.Node {
	m := locales.For(cx)
	selectedProgram := func() string {
		if t := l.selected.Get(); t != nil {
			return l.program(*t, l.s.Latest())
		}
		return ""
	}
	var reveal func()
	if l.deps.Reveal != nil {
		reveal = func() { l.reveal(core.Untracked(cx, selectedProgram)) }
	}
	useSearchAndReveal(cx, l.search, reveal, func() bool { return selectedProgram() != "" })
	return tablePage{TestID: "processes-page", Problem: watchErrorBanner(l.s), Panel: l.inspector(), PanelShown: l.inspecting, ClosePanel: l.aside.close,
		Header: kit.PageHeader{Route: nav.Processes, Subtitle: func() string { return l.counts(m) }},
		Toolbar: line(
			kit.Segmented[bool]{Label: m.DisplayMode(), Value: l.apps.Get, OnChange: l.apps.Set, Options: []kit.Option[bool]{
				{Value: false, Label: m.ByProcess(), TestID: "process-separate"}, {Value: true, Label: m.ProcessGroup(), TestID: "process-group"}}},
			kit.SearchField{TestID: "process-search", Label: m.ProcessSearchHint(), Value: l.query.Get, OnChange: l.query.Set, Ref: l.search, OnEscape: l.escape,
				OnMove: func(delta int) {
					l.selectKey(core.Untracked(cx, func() string {
						return moved(l.shown.Get().rows, func(r processRow) string { return r.Key }, l.selectedKey(), delta)
					}))
				}},
			pauseButton(m, l.s),
		),
		// One by one there is no tree, whose rows leave room for its chevrons: another table.
		Table: core.Dynamic(func(cx *core.Scope) core.Node { return l.table(cx, l.apps.Get()) }),
	}
}

// escape is Escape in the empty search.
func (l *processList) escape() {
	if core.Untracked(l.s.cx, l.inspecting) {
		l.aside.close()
	}
}

// table shows the rows, by app as a tree.
func (l *processList) table(cx *core.Scope, apps bool) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	columns := l.columns(m)
	out := table.Table[processRow]{TestID: processTableID, Label: func() string { return nav.Processes.Title(cx) },
		Columns: func() []table.Column[processRow] { return columns },
		Rows:    func() []processRow { return l.shown.Get().rows }, Key: func(r processRow) string { return r.Key },
		Sort: l.sorting.Get, OnSort: l.sorting.Set,
		Selected: l.selectedKey, OnSelect: l.selectKey, OnPress: func(string) { l.aside.show() }, OnActivate: func(string) { l.aside.show() }, Ref: &l.aside.table,
		OnContextMenu: func(_ string, at core.Point) { popMenu(cx, l.menu(cx, m), at) },
		Empty: tableNote(cx, func() string {
			switch v := l.s.Latest(); {
			case v == nil, v.Skipped&sysinfo.WithProcesses != 0:
				return m.Reading()
			case v.Processes == nil:
				return m.ProcessError()
			}
			return m.NoMatches()
		}),
		Footer: &table.Footer{Text: func() string {
			if s := l.shown.Get(); s.found < s.all {
				return m.ProcessFound(s.found)
			}
			return ""
		}, Note: func() string {
			// The panel leaves no room for it.
			switch {
			case l.inspecting():
				return ""
			case runtime.GOOS == "windows":
				return m.ProcessNoteWindows()
			}
			return m.ProcessNote()
		}, Trailing: l.totals(p, m)},
	}
	if apps {
		out.Tree = func(r processRow) table.TreeRow {
			n := table.TreeRow{Expandable: r.Count > 0, Expanded: r.Count > 0 && l.open.Get()[r.Key], Count: r.Count}
			if r.Under {
				n.Level = 1
			}
			return n
		}
		out.OnToggle = l.setOpen
	}
	return out
}

// counts is the line under the page's name.
func (l *processList) counts(m locales.Messages) string {
	v := l.s.Latest()
	switch {
	case v == nil:
		return m.Reading()
	case v.Counts == nil:
		return m.ProcessCount(len(allProcesses(v)))
	case v.Counts.Threads == 0:
		return m.ProcessCount(v.Counts.Processes)
	}
	return m.ProcessCounts(v.Counts.Processes, v.Counts.Threads)
}

// totals are the whole machine's figures, whatever the search leaves.
func (l *processList) totals(p kit.Palette, m locales.Messages) []core.Node {
	return []core.Node{
		total(p, "CPU", func() string {
			if v := l.s.Latest(); v != nil && v.CPU != nil {
				return FormatPercent(v.CPU.Percent)
			}
			return ""
		}),
		total(p, m.MemoryColumn(), func() string {
			if v := l.s.Latest(); v != nil && v.Memory != nil {
				return FormatMemory(v.Memory.Used)
			}
			return ""
		}),
		total(p, m.ColumnPower(), func() string {
			if v := l.s.Latest(); v != nil && v.Battery != nil && v.Battery.LoadWatts != nil {
				return powerText(*v.Battery.LoadWatts)
			}
			return ""
		}),
	}
}

// busy is the share of a core from which a process's CPU stands out.
const busy = 50

func (l *processList) columns(m locales.Messages) []table.Column[processRow] {
	number := func(by column, title string, width core.Points, rank int, tip func(processRow) string) table.Column[processRow] {
		return table.Column[processRow]{Drop: rank, Key: string(by), Title: title, Width: width, Align: table.AlignEnd, DescendingFirst: true, Tooltip: tip,
			Text: func(r processRow) string { return rowText(r, by) },
			Emphasis: func(r processRow) table.Emphasis {
				v := rowValue(r, by)
				switch {
				case by == colPID:
					return table.Secondary
				case by == colCPU && v >= busy:
					return table.Highlight
				case v < 0, by == colCPU && v < 0.05, rowText(r, by) == "0":
					return table.Muted
				}
				return table.Normal
			}}
	}
	columns := []table.Column[processRow]{
		{Key: string(colName), Title: m.ColumnName(), Flexible: true, MinWidth: 150,
			Text: func(r processRow) string { return r.Title }, Tooltip: func(r processRow) string { return cmp.Or(r.Executable, r.Name) },
			Render: func(cx *core.Scope, c table.Cell[processRow]) core.Node {
				return iconAndName(cx, l.icons, c, func(r processRow) (string, string) { return r.Executable, r.Command })
			}},
		number(colCPU, "% CPU", 78, 0, func(processRow) string { return m.CpuOfOneCore() }),
		number(colMemory, m.MemoryColumn(), 82, 0, nil),
		number(colDisk, m.CardDisk(), 84, 3, func(r processRow) string {
			if r.Disk == nil {
				return ""
			}
			read, write := FormatRate(r.Disk.ReadPerSec), FormatRate(r.Disk.WritePerSec)
			if runtime.GOOS == "windows" {
				return m.DiskOfProcessWindows(read, write)
			}
			return m.DiskOfProcess(read, write)
		}),
	}
	if runtime.GOOS == "darwin" {
		columns = append(columns,
			number(colNetwork, m.CardNetwork(), 84, 4, func(r processRow) string {
				if r.Net == nil {
					return ""
				}
				return "↓ " + FormatRate(r.Net.DownloadPerSec) + "   ↑ " + FormatRate(r.Net.UploadPerSec)
			}),
			number(colEnergy, m.ColumnPower(), 72, 2, nil))
	}
	return append(columns,
		number(colThreads, m.ColumnThreads(), 76, 5, nil),
		number(colTime, m.ColumnCPUTime(), 84, 7, nil),
		number(colPID, "PID", 60, 1, nil),
		table.Column[processRow]{Drop: 6, Key: string(colUser), Title: m.ColumnUser(), Width: 84,
			Text: func(r processRow) string { return r.User }, Emphasis: func(processRow) table.Emphasis { return table.Secondary }},
	)
}

// menu is the selected row's.
func (l *processList) menu(cx *core.Scope, m locales.Messages) []desktop.MenuItem {
	t := l.selected.GetUntracked()
	if t == nil {
		return nil
	}
	var items []desktop.MenuItem
	if path := core.Untracked(cx, func() string { return l.program(*t, l.s.Latest()) }); path != "" {
		if l.deps.Reveal != nil {
			items = append(items, kit.RevealItem(cx, core.Untracked(cx, func() string { return format.For(cx).FileManager() }), func() { l.reveal(path) }))
		}
		items = append(items, kit.CopyPathItem(cx, path))
	}
	if t.App != "" {
		return items
	}
	pid := strconv.Itoa(int(t.Process.PID))
	items = append(items, desktop.MenuItem{Label: m.CopyPID(), OnSelect: func() { cx.SetClipboard(pid) }}, desktop.MenuItem{Separator: true})
	disabled := core.Untracked(cx, func() bool { return !l.canQuit(*t) })
	quit := func(label string, force bool) desktop.MenuItem {
		return desktop.MenuItem{Label: label, Disabled: disabled, OnSelect: func() { l.askQuit(*t, force) }}
	}
	return append(items, quit(m.QuitAsk(), false), quit(m.ForceQuitAsk(), true))
}

// askQuit opens the confirmation of a quit of t, unless t cannot be quit any more.
func (l *processList) askQuit(t target, force bool) {
	if now := l.selected.GetUntracked(); now == nil || now.key() != t.key() || !core.Untracked(l.s.cx, func() bool { return l.canQuit(t) }) {
		return
	}
	l.ask.Set(quitAsk{key: t.key(), force: force})
}
