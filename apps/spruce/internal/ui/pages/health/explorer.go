package health

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

type processRow struct {
	sysinfo.ProcessUsage
	Count int
}

// column is a column of the process list, or what an app is ranked by.
type column uint8

const (
	colName column = iota
	colPID
	colCPU
	colMemory
	colRead
	colWrite
	colEnergy
)

// title is what the list writes over the column.
func (c column) title(m locales.Messages) string {
	switch c {
	case colName:
		return m.ColumnName()
	case colPID:
		return "PID"
	case colCPU:
		return "CPU"
	case colMemory:
		return m.MemoryColumn()
	case colRead:
		return m.ColumnRead()
	case colWrite:
		return m.ColumnWrite()
	case colEnergy:
		return "W"
	}
	return ""
}

type order struct {
	column  column
	reverse bool
}

func allProcesses(v *sysinfo.Vitals) []sysinfo.ProcessUsage {
	if v == nil || v.Processes == nil {
		return nil
	}
	return v.Processes.All
}

func sum[T uint64 | float64](a, b *T) *T {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	v := *a + *b
	return &v
}

func processRows(list []sysinfo.ProcessUsage, query string, group bool, sort order) []processRow {
	q := strings.ToLower(strings.TrimSpace(query))
	var rows []processRow
	indices := map[string]int{}
	for _, p := range list {
		if q != "" && !strings.Contains(strings.ToLower(p.Name+" "+p.Command+" "+p.Executable+" "+strconv.Itoa(int(p.PID))), q) {
			continue
		}
		if i, ok := indices[p.Name]; group && ok {
			g := &rows[i]
			g.Count++
			g.PID, g.Created = 0, 0
			g.CPUPercent = sum(g.CPUPercent, p.CPUPercent)
			g.Memory = sum(g.Memory, p.Memory)
			g.Watts = sum(g.Watts, p.Watts)
			if io := p.Disk; io != nil {
				d := *io
				if g.Disk != nil {
					d.ReadPerSec += g.Disk.ReadPerSec
					d.WritePerSec += g.Disk.WritePerSec
				}
				g.Disk = &d
			}
			continue
		}
		indices[p.Name] = len(rows)
		rows = append(rows, processRow{p, 1})
	}
	slices.SortFunc(rows, func(a, b processRow) int {
		var c int
		switch sort.column {
		case colName:
			c = strings.Compare(a.Name, b.Name)
		case colPID:
			c = cmp.Compare(a.PID, b.PID)
		default:
			av, bv := rowValue(a, sort.column), rowValue(b, sort.column)
			if (av < 0) != (bv < 0) {
				return cmp.Compare(bv, av)
			}
			c = cmp.Compare(bv, av)
		}
		if c != 0 {
			if sort.reverse {
				return -c
			}
			return c
		}
		if c = strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return cmp.Compare(a.PID, b.PID)
	})
	return rows
}

func rowValue(p processRow, by column) float64 {
	switch by {
	case colCPU:
		if p.CPUPercent != nil {
			return *p.CPUPercent
		}
	case colMemory:
		if p.Memory != nil {
			return float64(*p.Memory)
		}
	case colRead:
		if p.Disk != nil {
			return p.Disk.ReadPerSec
		}
	case colWrite:
		if p.Disk != nil {
			return p.Disk.WritePerSec
		}
	case colEnergy:
		if p.Watts != nil {
			return *p.Watts
		}
	}
	return -1
}

func ioText(v float64) string {
	if v < 0 {
		return "—"
	}
	return FormatRate(v)
}

// lineGap is the space between the parts of a line.
const lineGap core.Points = 10

func line(nodes ...core.Node) core.View {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: lineGap, MinWidth: core.Pt(0)}, Children: nodes}
}
func flexible(n core.Node) core.View {
	return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}, Children: []core.Node{n}}
}
func clipped(text string, color core.Color) core.Text {
	return clippedFunc(func() string { return text }, color)
}
func clippedFunc(text func() string, color core.Color) core.Text {
	return core.Text{ContentFunc: text, MaxLines: 1, EllipsizeMode: core.EllipsizeTail, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: color, MinWidth: core.Pt(0), FlexShrink: core.Shrink(1)}}
}

const pageSize = 12

func pageBounds(count, requested int) (int, int) {
	start := min(max(requested, 0), max(0, count-1)/pageSize) * pageSize
	return start, min(count, start+pageSize)
}

func pager(pal kit.Palette, m locales.Messages, page *core.Signal[int], count func() int) core.Node {
	bounds := func() (int, int) { return pageBounds(count(), page.Get()) }
	return line(flexible(kit.TextFunc(func() string {
		start, end := bounds()
		if end == 0 {
			return m.PagerNone()
		}
		return fmt.Sprintf("%d – %d  /  %d", start+1, end, count())
	}, kit.FontSmall, kit.Medium, pal.TextSecondary)),
		kit.Button{Text: m.PagerPrevious(), TestID: "previous", Disabled: func() bool { start, _ := bounds(); return start == 0 }, OnPress: func() { start, _ := bounds(); page.Set(start/pageSize - 1) }},
		kit.Button{Text: m.PagerNext(), TestID: "next", Disabled: func() bool { _, end := bounds(); return end >= count() }, OnPress: func() { start, _ := bounds(); page.Set(start/pageSize + 1) }})
}

func processIcon(cx *core.Scope, p sysinfo.ProcessUsage, cache map[string]*core.Signal[string]) core.Node {
	deps := DepsKey.Use(cx)
	url := cache[p.Executable]
	if url == nil {
		url = core.NewSignal(cx, "")
		cache[p.Executable] = url
		if deps.Icon != nil && p.Executable != "" {
			async.Do(cx, cx.Context(), func(ctx context.Context) (string, error) { return deps.Icon(ctx, p.Executable), nil }, func(s string, _ error) { url.Set(s) })
		}
	}
	return core.Dynamic(func(*core.Scope) core.Node {
		if u := url.Get(); u != "" {
			return core.Image{Source: core.Src(u), ResizeMode: core.Contain, ElementsHidden: true, Style: core.Style{Width: core.Pt(22), Height: core.Pt(22)}}
		}
		glyph, tone := "app", kit.ToneSlate
		switch strings.ToLower(strings.TrimSuffix(p.Command, ".exe")) {
		case "node", "nodejs":
			glyph, tone = "category/node", kit.ToneGreen
		case "claude":
			glyph, tone = "category/build", kit.ToneOrange
		}
		return kit.IconTile{Glyph: glyph, Tone: tone, Size: 22, GlyphSize: 14, Radius: 6}
	})
}

// ProcessesPage is the 进程 page.
func ProcessesPage(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	l := processList{query: core.NewSignal(cx, ""), grouped: core.NewSignal(cx, false), sorting: core.NewSignal(cx, order{column: colCPU}),
		selected: core.NewSignal[*sysinfo.ProcessUsage](cx, nil), page: core.NewSignal(cx, 0)}
	return translated(func(cx *core.Scope) core.Node { return processesPage(cx, s, l) })
}

// processList is what the user chose on the 进程 page.
type processList struct {
	query    *core.Signal[string]
	grouped  *core.Signal[bool]
	sorting  *core.Signal[order]
	selected *core.Signal[*sysinfo.ProcessUsage]
	page     *core.Signal[int]
}

func processesPage(cx *core.Scope, s *State, l processList) core.Node {
	deps := DepsKey.Use(cx)
	pal, m := kit.PaletteOf(cx), locales.For(cx)
	q, grouped, sorting, selected, page := l.query, l.grouped, l.sorting, l.selected, l.page
	if n := nav.Use(cx); n != nil {
		cx.Effect(func() {
			if target := n.TakeProcess(); target != nil {
				selected.Set(target)
				q.Set(strconv.Itoa(int(target.PID)))
				grouped.Set(false)
				page.Set(0)
			}
		})
	}
	icons := map[string]*core.Signal[string]{}
	rows := core.NewMemoFunc(cx, func() []processRow {
		return processRows(allProcesses(s.Latest()), q.Get(), grouped.Get(), sorting.Get())
	}, nil)
	search := kit.Field{TestID: "process-search", Placeholder: m.ProcessSearchHint(), Label: m.ProcessSearch(), Value: q.Get, OnChange: func(v string) { q.Set(v); page.Set(0) }}
	mode := kit.Chips[bool]{Label: locales.For(cx).DisplayMode(), Value: grouped.Get, OnChange: func(v bool) { grouped.Set(v); page.Set(0) },
		Options: []kit.Option[bool]{{Value: false, Label: locales.For(cx).ByProcess(), TestID: "process-separate"}, {Value: true, Label: locales.For(cx).ProcessGroup(), TestID: "process-group"}}}
	toolbar := line(mode, search)
	toolbar.Style.Padding.Bottom = 10
	var headings []core.Node
	for _, col := range []column{colName, colPID, colCPU, colMemory, colRead, colWrite} {
		// A title may take the gap before its column too, where a longer word than CPU needs it.
		st := core.Style{Width: core.Pt(numWidth + lineGap), AlignItems: core.AlignEnd}
		if col == colName {
			st = core.Style{FlexGrow: 1, MinWidth: core.Pt(0), FlexBasis: core.Pt(0), AlignItems: core.AlignStart}
		}
		headings = append(headings, core.View{Style: st, Children: []core.Node{kit.Button{TextFunc: func() string {
			o := sorting.Get()
			if col != o.column {
				return col.title(m)
			}
			if o.reverse != (col == colName || col == colPID) {
				return col.title(m) + " ↑"
			}
			return col.title(m) + " ↓"
		}, Variant: kit.ButtonLink, OnPress: func() { o := sorting.Get(); sorting.Set(order{col, col == o.column && !o.reverse}); page.Set(0) }}}})
	}
	titles := line(headings...)
	titles.Style.Gap = 0
	table := core.Dynamic(func(*core.Scope) core.Node {
		items := rows.Get()
		if v := s.Latest(); v == nil || v.Skipped&sysinfo.WithProcesses != 0 {
			return kit.Text(locales.For(cx).WaitingProcesses(), kit.FontBody, kit.Regular, pal.TextMuted)
		} else if v.Processes == nil {
			return kit.Text(locales.For(cx).ProcessError(), kit.FontBody, kit.Regular, pal.TextMuted)
		}
		start, end := pageBounds(len(items), page.Get())
		var body []core.Node
		for _, r := range items[start:end] {
			p := r.ProcessUsage
			name, pid := p.Name, strconv.Itoa(int(p.PID))
			if !grouped.Get() && p.Command != "" {
				name = p.Command
			}
			if r.Count > 1 {
				pid = m.ProcessCount(r.Count)
			}
			cell := func(value string) core.Node { return numCell(pal, func() string { return value }) }
			entry := line(flexible(line(processIcon(cx, p, icons), clipped(name, pal.Text))), cell(pid), cell(ProcessCPU(p)), cell(ProcessMemory(p)), cell(ioText(rowValue(r, colRead))), cell(ioText(rowValue(r, colWrite))))
			entry.Role, entry.Label = core.RoleButton, name+" "+pid
			entry.TestID = "process-" + pid
			if r.Count > 1 {
				entry.TestID = "process-group-" + p.Name
			}
			entry.Tooltip = kit.TooltipOf(pal, cmp.Or(p.Executable, p.Name))
			entry.Style.MinHeight = core.Pt(37)
			entry.Style.Cursor = core.CursorPointer
			entry.Style.Hover = &core.Style{Background: pal.SurfaceRowHover}
			entry.Style.FocusVisible = kit.FocusRingOf(pal, 2, 2)
			entry.Style.Borders, entry.Style.BorderColor = core.Edges{Top: 1}, pal.BorderSubtle
			if sel := selected.Get(); sel != nil && sel.PID == p.PID && sel.Created == p.Created {
				entry.Style.Background = pal.SurfaceNavActive
			}
			entry.OnPress = func(core.PressEvent) {
				if r.Count > 1 {
					grouped.Set(false)
					q.Set(p.Name)
					page.Set(0)
					return
				}
				selected.Set(&p)
			}
			body = append(body, entry)
		}
		return core.View{Children: body}
	})
	return kit.Page{TestID: "processes-page", Header: kit.PageHeader{Route: nav.Processes}, Toolbar: toolbar,
		Section: func() string {
			var pid int32
			if sel := selected.Get(); sel != nil {
				pid = sel.PID
			}
			return fmt.Sprintf("%t/%d/%d/%s", grouped.Get(), page.Get(), pid, q.Get())
		},
		Children: []core.Node{
			watchErrorBanner(s), inspector(cx, s, selected, deps), kit.Card{Gap: 4, Padding: core.Symmetric(12, 18), Children: []core.Node{
				titles, table, pager(pal, m, page, func() int { return len(rows.Get()) }),
			}}, foot(pal, func() string {
				if runtime.GOOS == "windows" {
					return m.ProcessNoteWindows()
				}
				return m.ProcessNote()
			}),
		}}
}

func matchProcess(v *sysinfo.Vitals, target sysinfo.ProcessUsage) *sysinfo.ProcessUsage {
	for _, p := range allProcesses(v) {
		if p.PID == target.PID && p.Created == target.Created && p.Executable == target.Executable {
			return &p
		}
	}
	return nil
}

// quitNote is what the inspector says after a quit.
type quitNote uint8

const (
	quitNoNote quitNote = iota
	quitChanged
	quitFailed
	quitSent
	forceQuitSent
)

func (n quitNote) text(m locales.Messages) string {
	switch n {
	case quitChanged:
		return m.QuitChanged()
	case quitFailed:
		return m.QuitFailed()
	case quitSent:
		return m.QuitSent()
	case forceQuitSent:
		return m.ForceQuitSent()
	}
	return ""
}

// relative is a process that started another, or that it started.
type relative struct {
	sysinfo.ProcessUsage
	child bool
}

// relatives are p's parent and children among list; none of nil.
func relatives(list []sysinfo.ProcessUsage, p *sysinfo.ProcessUsage) []relative {
	if p == nil {
		return nil
	}
	var out []relative
	for _, other := range list {
		if other.PID == p.Parent && other.Created <= p.Created {
			out = append(out, relative{other, false})
		}
		if other.Parent == p.PID && other.Created >= p.Created {
			out = append(out, relative{other, true})
		}
	}
	return out
}

func inspector(cx *core.Scope, s *State, selected *core.Signal[*sysinfo.ProcessUsage], deps Deps) core.Node {
	pal, m := kit.PaletteOf(cx), locales.For(cx)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		target := selected.Get()
		if target == nil {
			return core.Group{}
		}
		live := func() *sysinfo.ProcessUsage { return matchProcess(s.Latest(), *target) }
		closeBtn := kit.Button{Variant: kit.ButtonLink, Text: m.InspectorClose(), TestID: "inspector-close", OnPress: func() { selected.Set(nil) }}
		title := fmt.Sprintf("%s   ·   PID %d", cmp.Or(target.Command, target.Name), target.PID)
		label := line(flexible(kit.Text(title, kit.FontCardTitle, kit.Semibold, pal.Text)), closeBtn)
		graph := func(memory bool) core.Node {
			color := pal.ChartCPU
			if memory {
				color = pal.ChartMemory
			}
			return flexible(core.View{Style: core.Style{Gap: 5}, Children: []core.Node{
				kit.TextFunc(func() string {
					p := live()
					if p == nil {
						return "—"
					}
					if memory {
						return m.InspectorMemory(ProcessMemory(*p))
					}
					return "CPU   " + ProcessCPU(*p)
				}, kit.FontBody, kit.Semibold, color),
				Sparkline{Series: []chartSeries{{color, withAlpha(color, 0.14)}}, Chart: func() Chart {
					return ChartData(s.Samples.Get(), func(v sysinfo.Vitals) (float64, bool) {
						p := matchProcess(&v, *target)
						if p == nil {
							return 0, false
						}
						if memory && p.Memory != nil {
							return float64(*p.Memory), true
						}
						if !memory && p.CPUPercent != nil {
							return *p.CPUPercent, true
						}
						return 0, false
					})
				}},
			}})
		}
		// Each button stays with its process: in a list built anew, a press would go to the process that took its place.
		family := core.Show{When: func() bool { return live() == nil }, Then: func(*core.Scope) core.Node {
			return kit.TextFunc(func() string {
				if v := s.Latest(); v == nil || v.Skipped&sysinfo.WithProcesses != 0 {
					return m.WaitingProcesses()
				}
				return m.InspectorGone()
			}, kit.FontSmall, kit.Regular, pal.TextMuted)
		}, Else: func(*core.Scope) core.Node {
			return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, ColumnGap: 14}, Children: []core.Node{
				core.Each(func() []relative { return relatives(allProcesses(s.Latest()), live()) }, func(r relative) string { return fmt.Sprint(r.child, " ", r.PID, " ", r.Created) },
					func(rcx *core.Scope, r func() relative, _ func() int) core.Node {
						return kit.Button{Variant: kit.ButtonLink, TextFunc: func() string {
							r := r()
							name, pid := cmp.Or(r.Command, r.Name), strconv.Itoa(int(r.PID))
							if r.child {
								return m.InspectorChild(name, pid)
							}
							return m.InspectorParent(name, pid)
						}, OnPress: func() { p := core.Untracked(rcx, r).ProcessUsage; selected.Set(&p) }}
					}),
			}}
		}}
		note := core.NewSignal(cx, quitNoNote)
		busy := core.NewSignal(cx, false)
		quitButton := func(force bool) core.Node {
			text, ask, sent := m.Quit(), m.QuitTitle(), quitSent
			id := "quit-process"
			if force {
				text, ask, sent = m.ForceQuit(), m.ForceQuitTitle(), forceQuitSent
				id = "force-quit-process"
			}
			open := core.NewSignal(cx, false)
			disabled := func() bool {
				return busy.Get() || live() == nil || target.Created <= 0 || target.PID <= 1 || target.Executable == "" || int(target.PID) == os.Getpid() || deps.Quit == nil
			}
			return core.Group{
				kit.Button{Text: text, TestID: id, Disabled: disabled, OnPress: func() {
					if !disabled() {
						open.Set(true)
					}
				}},
				kit.ConfirmDialog{Open: open.Get, Title: ask, Lines: []string{title, m.QuitMessage()}, ConfirmLabel: text, Danger: true, TestID: id + "-dialog", OnCancel: func() { open.Set(false) }, OnConfirm: func() {
					if !open.Get() {
						return
					}
					open.Set(false)
					if disabled() {
						note.Set(quitChanged)
						return
					}
					busy.Set(true)
					async.Do(cx, cx.Context(), func(ctx context.Context) (struct{}, error) { return struct{}{}, deps.Quit(ctx, *target, force) }, func(_ struct{}, err error) {
						busy.Set(false)
						if err != nil {
							note.Set(quitFailed)
							return
						}
						note.Set(sent)
					})
				}},
			}
		}
		return kit.Card{TestID: "process-inspector", Gap: 8, Padding: core.Symmetric(14, 18), Children: []core.Node{
			label, clipped(startedText(cx, m, *target), pal.TextMuted), line(graph(false), graph(true)), family,
			line(flexible(kit.TextFunc(func() string { return note.Get().text(m) }, kit.FontSmall, kit.Regular, pal.TextSecondary)), quitButton(false), quitButton(true)),
		}}
	})
}
