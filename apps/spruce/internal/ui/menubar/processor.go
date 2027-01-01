package menubar

import (
	"context"
	"fmt"
	"spruce/apps/spruce/internal/ui/menubar/locales"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
)

// coreBars draws the load of every logical core. The efficiency cores come first, as the system numbers them, apart from the performance cores.
func coreBars(perCore []float64, efficiency int, c indicatorColors) core.Node {
	return core.Canvas{TestID: "core-bars", ElementsHidden: true, Style: core.Style{Height: core.Pt(36)}, Draw: func(d *core.Drawing, size core.Size) {
		width, height := float32(size.Width), float32(size.Height)
		apart := float32(0)
		if efficiency > 0 && efficiency < len(perCore) {
			apart = 10
		}
		n := float32(len(perCore))
		bar := min(10, (width-apart)/n*.6)
		// The first and the last bar end where the texts do.
		step := float32(0)
		if n > 1 {
			step = (width - apart - bar) / (n - 1)
		}
		for i, pct := range perCore {
			x, tint := step*float32(i), c.primary
			if i < efficiency {
				tint = c.secondary
			} else {
				x += apart
			}
			d.BeginPath().RoundRect(x, 0, bar, height, bar/2).SetFillColor(withAlpha(tint, .16)).Fill()
			// The track cuts the level, so a low one keeps its true height.
			level := height * float32(clamp01(pct/100))
			d.Save().BeginPath().RoundRect(x, 0, bar, height, bar/2).Clip()
			d.SetFillColor(tint).FillRect(x, height-level, bar, level).Restore()
		}
	}}
}

// coreSection is nil where the system gives no reading per core.
func coreSection(cx *core.Scope, st *state) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		p, v := kit.PaletteOf(cx), st.latest()
		if v == nil || v.CPU == nil || len(v.CPU.PerCore) == 0 {
			return nil
		}
		perCore, efficiency, performance := v.CPU.PerCore, 0, 0
		if info := st.info.Get(); info != nil {
			efficiency, performance = info.EfficiencyCores, info.PerformanceCores
		}
		c := colorsFor(p)
		heading := sectionHeading(cx, locales.For(cx).Distribution(), func() string { return locales.For(cx).LogicalCount(len(perCore)) })
		e, f, ok := coreGroupAverages(perCore, efficiency, performance)
		if !ok {
			return card(p, heading, coreBars(perCore, 0, c))
		}
		group := func(name string, load float64, tint core.Color) core.Node {
			label := kit.Text(name, 11, kit.Regular, p.TextMuted)
			label.MaxLines = 1
			return horizontal(5, swatch(tint), label, kit.Tabular(kit.Text(reading(KindCPU, load), 11, kit.Semibold, p.Text)))
		}
		return card(p, heading, coreBars(perCore, efficiency, c), horizontal(14, group(locales.For(cx).EfficiencyShort(), e, c.secondary), group(locales.For(cx).PerformanceShort(), f, c.primary)))
	})
}

const (
	leaderRows   = 5
	leaderHeight = core.Points(24)
)

// leader is a process, or the busiest process of an app, with what it uses of the metric the list is about.
type leader struct {
	proc  sysinfo.ProcessUsage
	usage float64
	value string
}

// leaders are the heaviest processes in the latest sample. A status in their place says why there are none, and pending that they are on the way.
func leaders(cx *core.Scope, st *state, k Kind) (list []leader, status string, pending bool) {
	v := st.latest()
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
func leaderList(cx *core.Scope, st *state, title, note string, read func(*core.Scope) ([]leader, string, bool), inspect func(sysinfo.ProcessUsage)) core.Node {
	p := kit.PaletteOf(cx)
	// Only resolve icons while this panel is visible. Retain those of the rows on show across updates.
	icons := map[string]*core.Signal[string]{}
	rows := core.Dynamic(func(*core.Scope) core.Node {
		list, status, pending := read(cx)
		if pending {
			return kit.RankingPlaceholder(p, leaderRows, leaderHeight, func() string { return status })
		}
		if len(list) == 0 {
			line := kit.Text(status, 12, kit.Regular, p.TextMuted)
			return core.View{Style: core.Style{Height: core.Pt(leaderHeight), JustifyContent: core.JustifyCenter}, Children: []core.Node{line}}
		}
		next := map[string]*core.Signal[string]{}
		var rows []core.Node
		for _, l := range list[:min(leaderRows, len(list))] {
			exe := l.proc.Executable
			url := icons[exe]
			if url == nil {
				url = next[exe]
			}
			if url == nil {
				url = core.NewSignal(cx, "")
				if exe != "" && st.icon != nil {
					async.Do(cx, cx.Context(), func(ctx context.Context) (string, error) { return st.icon(ctx, exe), nil }, func(s string, _ error) { url.Set(s) })
				}
			}
			next[exe] = url
			// Compare the rows against the first, as a process can use several cores.
			ratio := 0.
			if peak := list[0].usage; peak > 0 {
				ratio = clamp01(l.usage / peak)
			}
			rows = append(rows, leaderRow(cx, l, ratio, url.Get, inspect))
		}
		icons = next
		return core.View{Children: rows}
	})
	return card(p, sectionHeading(cx, title, func() string { return note }), core.View{TestID: "popover-process-rows", Style: core.Style{Height: core.Pt(leaderRows * leaderHeight)}, Children: []core.Node{rows}})
}

func leaderRow(cx *core.Scope, l leader, ratio float64, image func() string, inspect func(sysinfo.ProcessUsage)) core.Node {
	p := kit.PaletteOf(cx)
	icon := core.Dynamic(func(*core.Scope) core.Node {
		if u := image(); u != "" {
			return core.Image{Source: core.Src(u), ResizeMode: core.Contain, ElementsHidden: true, Style: core.Style{Width: core.Pt(16), Height: core.Pt(16)}}
		}
		glyph, tone := "app", kit.ToneSlate
		switch strings.ToLower(l.proc.Name) {
		case "node", "nodejs":
			glyph, tone = "category/node", kit.ToneSlate
		case "xcode", "go", "compile", "link":
			glyph, tone = "category/build", kit.ToneBlue
		default:
			if initial, _ := utf8.DecodeRuneInString(l.proc.Name); initial != utf8.RuneError {
				return core.View{Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), CornerRadius: 4, Background: p.SurfaceBanner, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{kit.Text(strings.ToUpper(string(initial)), 10, kit.Semibold, p.TextSecondary)}}
			}
		}
		return kit.IconTile{Size: 16, GlyphSize: 12, Radius: 4, Glyph: glyph, Tone: tone}
	})
	name := kit.Text(l.proc.Name, 13, kit.Regular, p.Text)
	name.Style.FlexGrow, name.Style.FlexShrink, name.Style.MinWidth = 1, core.Shrink(1), core.Pt(0)
	name.MaxLines = 1
	tint := colorsFor(p).primary
	bar := core.View{Style: core.Style{Width: core.Pt(46), Height: core.Pt(4), CornerRadius: 2, Background: withAlpha(tint, .14)}, Children: []core.Node{core.View{Style: core.Style{Width: core.Pt(core.Points(46 * ratio)), Height: core.Pt(4), CornerRadius: 2, Background: tint}}}}
	number := core.View{Style: core.Style{Width: core.Pt(69), AlignItems: core.AlignEnd}, Children: []core.Node{kit.Tabular(kit.Text(l.value, 12, kit.Medium, p.TextSecondary))}}
	row := horizontal(8, icon, name, bar, number)
	row.Style.Height = core.Pt(leaderHeight)
	if inspect != nil {
		pid := strconv.Itoa(int(l.proc.PID))
		row.TestID = "inspect-" + pid
		row.Role, row.Label = core.RoleButton, l.proc.Name+" "+l.value
		row.Style.Hover = kit.HoverEntryOf(p)
		row.Style.FocusVisible = kit.FocusRingOf(p, 2, 1)
		row.Style.CornerRadius, row.Style.Cursor = 6, core.CursorPointer
		row.Tooltip = kit.TooltipOf(p, locales.For(cx).InspectProcess(pid))
		row.OnPress = func(core.PressEvent) { inspect(l.proc) }
	}
	return row
}
