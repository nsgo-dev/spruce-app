package menubar

import (
	"cmp"
	"context"
	"fmt"
	"spruce/apps/spruce/internal/ui/menubar/locales"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/kit/brand"
)

const (
	leaderRows   = 5
	leaderHeight = core.Points(19)
)

// leader is a process, or the busiest process of an app, with what it uses of the metric the list is about.
type leader struct {
	proc  sysinfo.ProcessUsage
	usage float64
	value string
}

// leaders are the heaviest processes in the latest sample. A status in their place says why there are none, and pending that they are on the way.
func leaders(cx *core.Scope, st *state, k Kind) (list []leader, status string, pending bool) {
	v := st.withProcesses()
	if v == nil || v.Skipped&sysinfo.WithProcesses != 0 {
		return nil, locales.For(cx).ProcessesPending(), true
	}
	if v.Processes == nil {
		return nil, locales.For(cx).ProcessError(), false
	}
	top := v.Processes.TopCPU
	if k == KindMemory {
		top = v.Processes.TopMemory
	} else if v.MeasuringRates {
		return nil, locales.For(cx).Measuring(), true
	}
	for _, proc := range top {
		l := leader{proc: proc, value: "—"}
		switch {
		case k == KindMemory && proc.Memory != nil:
			l.usage, l.value = float64(*proc.Memory), format.Bytes(int64(*proc.Memory))
		case k == KindCPU && proc.CPUPercent != nil:
			l.usage, l.value = *proc.CPUPercent, fmt.Sprintf("%.1f%%", *proc.CPUPercent)
		}
		list = append(list, l)
	}
	if len(list) == 0 {
		return nil, locales.For(cx).NoProcesses(), false
	}
	return list, "", false
}

// leaderList keeps the height of its five rows whatever it shows, so the panel doesn't move under the pointer.
func leaderList(cx *core.Scope, st *state, l look, read func(*core.Scope) ([]leader, string, bool), inspect func(sysinfo.ProcessUsage)) core.Node {
	p := kit.PaletteOf(cx)
	// The blocks that stand for rows still to come are made for a card, which is lighter than the sheet.
	p.SurfaceBanner = withAlpha(l.value, .1)
	// Only resolve icons while this panel is visible. Retain those of the rows on show across updates.
	icons := map[string]*core.Signal[string]{}
	// The context of the rows would end with the next sample, and an icon that is still being read then with it.
	ctx := cx.Context()
	rows := core.Dynamic(func(*core.Scope) core.Node {
		list, status, pending := read(cx)
		if pending {
			return core.View{Style: core.Style{Padding: core.Symmetric(0, sheetMargin)}, Children: []core.Node{kit.RankingPlaceholder(p, leaderRows, leaderHeight, func() string { return status })}}
		}
		if len(list) == 0 {
			return core.View{Style: core.Style{Height: core.Pt(leaderHeight), JustifyContent: core.JustifyCenter, Padding: core.Symmetric(0, sheetMargin)}, Children: []core.Node{label(status, l.label)}}
		}
		next := map[string]*core.Signal[string]{}
		var rows []core.Node
		for _, it := range list[:min(leaderRows, len(list))] {
			exe := cmp.Or(it.proc.Owner, it.proc.Executable)
			url := icons[exe]
			if url == nil {
				url = next[exe]
			}
			if url == nil {
				url = core.NewSignal(cx, "")
				if exe != "" && st.icon != nil {
					async.Do(cx, ctx, func(ctx context.Context) (string, error) { return st.icon(ctx, exe), nil }, func(s string, _ error) { url.Set(s) })
				}
			}
			next[exe] = url
			rows = append(rows, leaderRow(cx, l, it, url.Get, inspect))
		}
		icons = next
		return core.View{Children: rows}
	})
	return core.View{TestID: "popover-process-rows", Style: core.Style{Height: core.Pt(leaderRows * leaderHeight)}, Children: []core.Node{rows}}
}

func leaderRow(cx *core.Scope, l look, it leader, image func() string, inspect func(sysinfo.ProcessUsage)) core.Node {
	p := kit.PaletteOf(cx)
	icon := core.Dynamic(func(*core.Scope) core.Node {
		if u := image(); u != "" {
			return core.Image{Source: core.Src(u), ResizeMode: core.Contain, ElementsHidden: true, Style: core.Style{Width: core.Pt(14), Height: core.Pt(14)}}
		}
		if mark := brand.Of(it.proc.Command, it.proc.Executable); mark != nil {
			return brand.Mark(mark, 14, l.value)
		}
		// A program without an icon of its own is a command.
		return core.View{AccessibilityElementsHidden: hidden, Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(12), Height: core.Pt(10), CornerRadius: 1.5, Background: l.label}, Children: []core.Node{
				core.Canvas{Style: core.Style{Height: core.Pt(9)}, Draw: func(d *core.Drawing, _ core.Size) {
					d.SetLineWidth(.9).SetStrokeColor(l.sheet)
					d.BeginPath().MoveTo(2, 2).LineTo(3.6, 3.4).LineTo(2, 4.8).Stroke()
					d.BeginPath().MoveTo(4.6, 5).LineTo(7, 5).Stroke()
				}},
			}},
		}}
	})
	line := horizontal(6, icon, label(it.proc.Name, l.label), spacer(), figure(func() string { return it.value }, l.value))
	line.Style.Height, line.Style.Padding = core.Pt(leaderHeight), core.Symmetric(0, sheetMargin)
	if inspect != nil {
		pid := strconv.Itoa(int(it.proc.PID))
		line.TestID = "inspect-" + pid
		line.Role, line.Label = core.RoleButton, it.proc.Name+" "+it.value
		line.Style.Hover = &core.Style{Background: l.over}
		line.Style.FocusVisible, line.Style.Cursor = l.focus, core.CursorPointer
		line.Tooltip = kit.TooltipOf(p, locales.For(cx).InspectProcess(pid))
		line.OnPress = func(core.PressEvent) { inspect(it.proc) }
	}
	return line
}
