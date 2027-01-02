package health

import (
	"cmp"
	"runtime"
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

const (
	// rankRow is the height of a ranking's row, and rankWidth the width of its columns of figures.
	rankRow   core.Points = 30
	rankWidth core.Points = 92
	// rankBleed is what a row's highlight reaches beyond its texts, which line up with the title.
	rankBleed core.Points = 12
)

// listState is what a ranking shows.
type listState uint8

const (
	listPending listState = iota
	listUnreadable
	listMeasuring
	listEmpty
	listReady
)

// ranking is a card with the apps that use the most of something. Pressing one opens it in 进程, sorted by what it was ranked by.
type ranking struct {
	TestID, Title string
	// By ranks the apps and draws the bars. Columns are the figures shown, By alone when nil.
	By      column
	Columns []column
	Count   int
	// Bar is the width of the bars, narrow when 0.
	Bar core.Points
	// Rows are the apps, the first ones of the most, and State what stands in for them while there are none.
	Rows  func() []processRow
	State func() listState
	// Failed is what the card says while it is unreadable, 无法读取 when "".
	Failed string
	// More is the link under the rows.
	More core.Node
}

// appRanking ranks the apps of the sample s shows by a column of the processes.
func appRanking(cx *core.Scope, s *State, id, title string, count int, by column, columns ...column) ranking {
	rows := core.NewMemoFunc(cx, func() []processRow {
		return ranked(byApp(allProcesses(s.WithProcesses()), nil, nil, processOrder{by: by, descending: true}), by, count)
	}, nil)
	return ranking{TestID: id, Title: title, By: by, Columns: columns, Count: count, Rows: rows.Get, State: func() listState {
		v := s.WithProcesses()
		switch {
		case v == nil || v.Skipped&sysinfo.WithProcesses != 0:
			return listPending
		case v.Processes == nil:
			return listUnreadable
		case len(rows.Get()) > 0:
			return listReady
		case v.MeasuringRates && by != colMemory:
			return listMeasuring
		}
		return listEmpty
	}}
}

// ranked are the first count rows that use any of by, whose order rows has.
func ranked(rows []processRow, by column, count int) []processRow {
	for i, r := range rows {
		if i == count || rowValue(r, by) < least(by) {
			return rows[:i]
		}
	}
	return rows
}

// least is the smallest figure a ranking by the column lists: what shows as 0 says nothing.
func least(by column) float64 {
	switch by {
	case colCPU, colMemory:
		return 0
	case colEnergy:
		return 0.0005
	}
	return 1
}

// sortKey is the column of 进程 that sorts by what c ranks by.
func (c column) sortKey() string {
	switch c {
	case colRead, colWrite:
		return string(colDisk)
	case colDown, colUp:
		return string(colNetwork)
	}
	return string(c)
}

// oneCoreNote says what a process's CPU percent is a share of.
func oneCoreNote(m locales.Messages, goos string) string {
	if goos == "windows" {
		return m.CpuOfOneCoreWindows()
	}
	return m.CpuOfOneCore()
}

// Render implements core.Node.
func (r ranking) Render(cx *core.Scope) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	if len(r.Columns) == 0 {
		r.Columns = []column{r.By}
	}
	state, icons := core.NewMemo(cx, r.State), programIconsOf(cx)
	note := func(s string) core.Node { return kit.Text(s, kit.FontBody, kit.Regular, p.TextMuted) }
	waiting := func(status string) core.Node {
		return kit.RankingPlaceholder(p, r.Count, rankRow, func() string { return status })
	}
	body := core.Dynamic(func(*core.Scope) core.Node {
		switch state.Get() {
		case listPending:
			return waiting(m.WaitingProcesses())
		case listMeasuring:
			return waiting(m.Measuring())
		case listUnreadable:
			if r.Failed != "" {
				return note(r.Failed)
			}
			return note(m.Unreadable())
		case listEmpty:
			return note(m.Idle())
		}
		return core.Each(r.Rows, func(a processRow) string { return a.Name }, func(cx *core.Scope, app func() processRow, _ func() int) core.Node {
			return r.row(cx, p, m, icons, app)
		})
	})
	var columns []listColumn
	for _, c := range r.Columns {
		switch {
		case c == colCPU:
			columns = append(columns, listColumn{c.title(m), kit.TooltipOf(p, oneCoreNote(m, runtime.GOOS))})
		case len(r.Columns) > 1:
			// The title says it of a column on its own.
			columns = append(columns, listColumn{title: c.title(m)})
		}
	}
	head := listHead(p, r.Title, columns...)
	children := []core.Node{core.View{Role: core.RoleTable, Label: r.Title, Style: core.Style{Gap: 8}, Children: []core.Node{
		head, core.View{Style: core.Style{MinHeight: core.Pt(rankRow * core.Points(r.Count))}, Children: []core.Node{body}},
	}}}
	if r.More != nil {
		children = append(children, r.More)
	}
	return core.View{Role: core.RoleRegion, Label: r.Title, TestID: r.TestID, Style: core.Style{MinWidth: core.Pt(0)}, Children: []core.Node{
		kit.Card{Padding: core.Edges{Top: 16, Left: 20, Right: 20, Bottom: 12}, Gap: 8, Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)}, Children: children},
	}}
}

// listColumn is a column of figures beside a list's title.
type listColumn struct {
	title string
	tip   core.Node
}

// listHead is the first line of a card with a list: its title at the left, and the names of the columns over their figures.
func listHead(p kit.Palette, title string, columns ...listColumn) core.Node {
	head := line(flexible(cardTitle(p, title)))
	for _, c := range columns {
		label := kit.Text(c.title, kit.FontSmall, kit.Regular, p.TextSecondary)
		label.Style.TextAlign = core.TextAlignRight
		head.Children = append(head.Children, core.View{Role: core.RoleColumnHeader, Label: c.title, Tooltip: c.tip, Style: core.Style{Width: core.Pt(rankWidth), FlexShrink: core.NoShrink}, Children: []core.Node{label}})
	}
	return head
}

// row is one app: its icon and name, the bar beside the figure it is ranked by, and the other figures.
func (r ranking) row(cx *core.Scope, p kit.Palette, m locales.Messages, icons *programIcons, app func() processRow) core.Node {
	blue, _ := kit.ActivityColors(p)
	share := func() float32 {
		rows := r.Rows()
		if len(rows) == 0 {
			return 0
		}
		if top, v := rowValue(rows[0], r.By), rowValue(app(), r.By); top > 0 && v > 0 {
			return float32(min(1, v/top) * 100)
		}
		return 0
	}
	name := app().Name
	children := []core.Node{
		icons.icon(cx, 18, func() program { return programOf(app().ProcessUsage) }),
		flexible(clipped(name, p.Text)),
		bar(p, blue, cmp.Or(r.Bar, 64), share),
	}
	for _, c := range r.Columns {
		value := kit.Tabular(kit.TextFunc(func() string { return figure(app(), c) }, kit.FontBody, kit.Medium, p.Text))
		if c != r.By && c != colDown && c != colUp {
			value.Style.FontWeight, value.Style.Color = kit.Regular, p.TextSecondary
		}
		value.Role, value.Style.Width, value.Style.FlexShrink, value.Style.TextAlign = core.RoleCell, core.Pt(rankWidth), core.NoShrink, core.TextAlignRight
		children = append(children, value)
	}
	label := func() string {
		values := make([]string, len(r.Columns))
		for i, c := range r.Columns {
			values[i] = figure(app(), c)
		}
		return m.AboutLine(name, strings.Join(values, m.ListSeparator()))
	}
	var open func()
	if n := nav.Use(cx); n != nil {
		open = func() { n.GoApp(name, r.By.sortKey()) }
	}
	return pressRow(cx, p, core.RoleRow, r.TestID+"-"+name, label, kit.TooltipOf(p, name), open, rankRow, children...)
}

// figure is an app's cell in a ranking, with the unit the table's column has in its title.
func figure(r processRow, by column) string {
	if by == colCPU {
		return ProcessCPU(r.ProcessUsage)
	}
	return rowText(r, by)
}

// bar is a thin bar of percent of width.
func bar(p kit.Palette, tint core.Color, width core.Points, percent func() float32) core.Node {
	return core.View{Style: core.Style{Width: core.Pt(width), Height: core.Pt(5), CornerRadius: 3, Background: withAlpha(tint, .15), FlexShrink: core.NoShrink, Overflow: core.Hidden}, Children: []core.Node{
		core.View{StyleFunc: func() core.Style {
			return core.Style{Width: core.Pct(percent()), Height: core.Pt(5), CornerRadius: 3, Background: tint}
		}},
	}}
}

// pressRow is a row of a list in a card that leads somewhere: a hairline over it, a highlight wider than its texts, and a chevron in the card's margin while it is pointed at or has the keyboard. Without open it is a plain row.
func pressRow(cx *core.Scope, p kit.Palette, role core.Role, id string, label func() string, tooltip core.Node, open func(), height core.Points, children ...core.Node) core.Node {
	pointed, focused := core.NewSignal(cx, false), core.NewSignal(cx, false)
	st := core.Style{Position: core.Relative, Direction: core.Row, AlignItems: core.AlignCenter, Gap: lineGap, MinHeight: core.Pt(height), MinWidth: core.Pt(0),
		Margin: core.Edges{Left: -rankBleed, Right: -rankBleed}, Padding: core.Symmetric(0, rankBleed), CornerRadius: 7}
	rule := core.View{Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(rankBleed), Right: core.Pt(rankBleed), Height: core.Pt(1), Background: p.BorderSubtle}}
	row := core.View{Role: role, TestID: id, LabelFunc: label, Tooltip: tooltip, Style: st, Children: append([]core.Node{rule}, children...)}
	if open == nil {
		return row
	}
	row.Style.Cursor, row.Style.Hover, row.Style.FocusVisible = core.CursorPointer, &core.Style{Background: p.SurfaceRowHover}, kit.FocusRingOf(p, 2, -2)
	row.OnPress = func(core.PressEvent) { open() }
	row.OnMouseEnter, row.OnMouseLeave = func(core.MouseEvent) { pointed.Set(true) }, func(core.MouseEvent) { pointed.Set(false) }
	row.OnFocus, row.OnBlur = func() { focused.Set(true) }, func() { focused.Set(false) }
	row.Children = append(row.Children, core.Show{When: func() bool { return pointed.Get() || focused.Get() }, Then: func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Position: core.Absolute, Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0), JustifyContent: core.JustifyCenter}, Children: []core.Node{
			kit.Glyph{Name: "chevron-right", Size: 12, Color: p.TextMuted}}}
	}})
	return row
}
