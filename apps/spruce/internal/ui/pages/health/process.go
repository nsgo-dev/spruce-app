package health

import (
	"spruce/apps/spruce/internal/ui/pages/health/locales"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
)

// sortColumn is the column a process list is sorted by, which its header emphasises.
type sortColumn uint8

const (
	byCPU sortColumn = iota
	byMemory
)

// listState is what a process list shows.
type listState uint8

const (
	listPending listState = iota
	listUnreadable
	listMeasuring
	listEmpty
	listReady
)

// numWidth is the width of a process list's CPU and memory columns.
const numWidth core.Points = 72

// processTable is one of the two top-process lists: name with PID, CPU and memory. It has no process controls.
type processTable struct {
	Title  string
	Sorted sortColumn
	TestID string
	// Latest is the newest sample, nil before the first.
	Latest func() *sysinfo.Vitals
}

func (t processTable) list() []sysinfo.ProcessUsage {
	l := t.Latest()
	if l == nil || l.Processes == nil {
		return nil
	}
	if t.Sorted == byCPU {
		return l.Processes.TopCPU
	}
	return l.Processes.TopMemory
}

func (t processTable) state() listState {
	l := t.Latest()
	switch {
	case l == nil || l.Skipped&sysinfo.WithProcesses != 0:
		return listPending
	case l.Processes == nil:
		return listUnreadable
	case len(t.list()) == 0:
		if l.MeasuringRates && t.Sorted == byCPU {
			return listMeasuring
		}
		return listEmpty
	}
	return listReady
}

// Render implements core.Node.
func (t processTable) Render(cx *core.Scope) core.Node {
	pal := kit.PaletteOf(cx)
	state := core.NewMemo(cx, t.state)
	note := func(s string) core.Node { return kit.Text(s, kit.FontBody, kit.Regular, pal.TextMuted) }
	body := core.Dynamic(func(*core.Scope) core.Node {
		switch state.Get() {
		case listPending:
			return kit.RankingPlaceholder(pal, 8, 29, func() string {
				if t.Latest() == nil {
					return locales.For(cx).Reading()
				}
				return locales.For(cx).WaitingProcesses()
			})
		case listUnreadable:
			return note(locales.For(cx).Unreadable())
		case listEmpty:
			return note(locales.For(cx).NoProcesses())
		case listMeasuring:
			return kit.RankingPlaceholder(pal, 8, 29, func() string { return locales.For(cx).Measuring() })
		}
		return t.rows(pal, locales.For(cx))
	})
	return core.View{Role: core.RoleRegion, Label: t.Title, TestID: t.TestID, Style: core.Style{MinWidth: core.Pt(0)}, Children: []core.Node{
		kit.Card{Padding: core.Symmetric(18, 20), Gap: 8, Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
			core.Text{Content: t.Title, Role: core.RoleHeader, Style: core.Style{FontFamily: kit.FontSans(), FontWeight: kit.Semibold,
				FontSize: kit.FontCardTitle, Color: pal.Text}},
			core.View{Role: core.RoleTable, Label: t.Title, Children: []core.Node{
				core.View{Role: core.RoleRow, Style: tableRow(), Children: []core.Node{
					headerCell(pal, locales.For(cx).ProcessColumn(), false, false), headerCell(pal, "CPU", t.Sorted == byCPU, true), headerCell(pal, locales.For(cx).MemoryColumn(), t.Sorted == byMemory, true),
				}},
				core.View{Style: core.Style{MinHeight: core.Pt(8 * 29)}, Children: []core.Node{body}},
			}},
		}},
	}}
}

// headerCell is a column header, emphasised when the list is sorted by it.
func headerCell(pal kit.Palette, text string, sorted bool, num bool) core.Node {
	st := core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontSmall, Color: pal.TextMuted}
	if sorted {
		st.FontFamily, st.FontWeight, st.Color = kit.FontSans(), kit.Semibold, pal.Text
	}
	if num {
		st.Width, st.TextAlign, st.FlexShrink = core.Pt(numWidth), core.TextAlignRight, core.NoShrink
	} else {
		st.FlexGrow, st.FlexShrink, st.MinWidth = 1, core.Shrink(1), core.Pt(0)
	}
	return core.Text{Content: text, Role: core.RoleColumnHeader, Style: st}
}

// numCell is a right-aligned figure of a row.
func numCell(pal kit.Palette, fn func() string) core.Node {
	return core.Text{ContentFunc: fn, Role: core.RoleCell, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: pal.Text,
		Width: core.Pt(numWidth), FlexShrink: core.NoShrink, TextAlign: core.TextAlignRight, FontVariant: core.FontTabularNums}}
}

func tableRow() core.Style {
	return core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(6, 4)}
}

func (t processTable) rows(pal kit.Palette, m locales.Messages) core.Node {
	key := func(p sysinfo.ProcessUsage) int32 { return p.PID }
	tint, _ := kit.ActivityColors(pal)
	shareOf := func(item sysinfo.ProcessUsage) float32 {
		list := t.list()
		if len(list) == 0 {
			return 0
		}
		var top, cur float64
		if t.Sorted == byCPU {
			if list[0].CPUPercent != nil {
				top = *list[0].CPUPercent
			}
			if item.CPUPercent != nil {
				cur = *item.CPUPercent
			}
		} else {
			if list[0].Memory != nil {
				top = float64(*list[0].Memory)
			}
			if item.Memory != nil {
				cur = float64(*item.Memory)
			}
		}
		if top <= 0 || cur <= 0 {
			return 0
		}
		return float32(min(1, cur/top) * 100)
	}
	return core.Each(t.list, key, func(cx *core.Scope, p func() sysinfo.ProcessUsage, _ func() int) core.Node {
		pid := p().PID
		st := tableRow()
		st.Position = core.Relative
		st.Borders, st.BorderColor = core.Edges{Top: 1}, pal.BorderSubtle
		bgBar := core.View{
			StyleFunc: func() core.Style {
				return core.Style{
					Position:     core.Absolute,
					Left:         core.Pt(0),
					Top:          core.Pt(2),
					Bottom:       core.Pt(2),
					Width:        core.Pct(shareOf(p())),
					CornerRadius: 5,
					Background:   withAlpha(tint, 0.08),
				}
			},
		}
		name := core.View{Role: core.RoleCell, LabelFunc: func() string { return m.ProcessName(p().Name, strconv.Itoa(int(pid))) }, Tooltip: kit.TooltipOf(pal, p().Name),
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, Gap: 8, FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
			Children: []core.Node{
				core.Text{ContentFunc: func() string { return p().Name }, MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
					Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: pal.Text, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}},
				core.Text{Content: "PID " + strconv.Itoa(int(pid)), Style: core.Style{FontFamily: kit.FontSans(), FontSize: 11, Color: pal.TextSection, FlexShrink: core.NoShrink}},
			}}
		var open func(core.PressEvent)
		if n := nav.Use(cx); n != nil {
			st.Hover = kit.HoverEntryOf(pal)
			st.Cursor = core.CursorPointer
			open = func(core.PressEvent) { n.GoProcess(p()) }
		}
		return core.View{OnPress: open, Role: core.RoleRow, TestID: t.TestID + "-" + strconv.Itoa(int(pid)), Style: st, Children: []core.Node{
			bgBar,
			name,
			numCell(pal, func() string { return ProcessCPU(p()) }),
			numCell(pal, func() string { return ProcessMemory(p()) }),
		}}
	})
}
