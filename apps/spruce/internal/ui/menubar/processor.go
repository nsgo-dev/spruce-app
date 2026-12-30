package menubar

import (
	"context"
	"fmt"
	"math"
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

func ring(d *core.Drawing, x, y, r, line float32, frac float64, tint core.Color) {
	d.SetLineWidth(line).SetLineCap(core.CapRound)
	d.BeginPath().Arc(x, y, r, 0, 2*math.Pi, false).SetStrokeColor(withAlpha(tint, .16)).Stroke()
	if frac > 0 {
		d.BeginPath().Arc(x, y, r, -math.Pi/2, float32(2*math.Pi*clamp01(frac)-math.Pi/2), false).SetStrokeColor(tint).Stroke()
	}
}

func coreRings(perCore []float64, efficiency int, c indicatorColors) core.Node {
	// Use two rows for high core counts without growing the panel off-screen.
	rows := 1
	if len(perCore) > 16 {
		rows = 2
	}
	cols := (len(perCore) + rows - 1) / rows
	return core.Canvas{TestID: "core-rings", Style: core.Style{Height: core.Pt(24 * core.Points(rows))}, Draw: func(d *core.Drawing, size core.Size) {
		step := float32(size.Width) / float32(cols)
		diameter := min(18, step-3)
		if diameter < 2 {
			return
		}
		stroke := min(2, diameter/6)
		for i, pct := range perCore {
			tint := c.primary
			if i < efficiency {
				tint = c.secondary
			}
			x := step * (float32(i%cols) + .5)
			ring(d, x, float32(i/cols)*24+12, (diameter-stroke)/2, stroke, pct/100, tint)
		}
	}}
}

func processorStats(cx *core.Scope, st *state) core.Node {
	p := kit.PaletteOf(cx)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		v := st.latest()
		if v == nil || v.CPU == nil {
			return kit.Text(locales.For(cx).Reading(), 12, kit.Regular, p.TextMuted)
		}
		cpu := v.CPU
		c := colorsFor(p)
		stat := func(name, value string, tint core.Color) core.Node {
			nameText := kit.Text(name, 12, kit.Medium, p.TextSecondary)
			nameText.Style.FlexShrink, nameText.Style.MinWidth = core.Shrink(1), core.Pt(0)
			nameText.MaxLines = 1
			var label core.Node = nameText
			if tint != 0 {
				withKey := horizontal(4, core.View{Style: core.Style{Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 2, Background: tint}}, label)
				withKey.Style.FlexShrink, withKey.Style.MinWidth = core.Shrink(1), core.Pt(0)
				label = withKey
			}
			children := []core.Node{horizontal(5, label, kit.Tabular(kit.Text(value, 13, kit.Semibold, p.Text)))}
			return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), Gap: 2}, Children: children}
		}
		temp := "—"
		if c, ok := v.CPUHeat(); ok {
			temp = fmt.Sprintf("%.0f °C", c)
		}
		row := horizontal(6, stat(locales.For(cx).CpuUser(), reading(KindCPU, cpu.UserPercent), c.primary), stat(locales.For(cx).CpuSystem(), reading(KindCPU, cpu.SystemPercent), c.secondary), stat(locales.For(cx).Temperature(), temp, 0))
		row.Style.AlignItems = core.AlignStart
		row.Tooltip = kit.TooltipOf(p, extremes(cx, KindCPU, st.samples.Get()))
		if len(cpu.PerCore) == 0 {
			return row
		}
		eff, perf := 0, 0
		if info := st.info.Get(); info != nil {
			eff, perf = info.EfficiencyCores, info.PerformanceCores
		}
		e, f, ok := coreGroupAverages(cpu.PerCore, eff, perf)
		if !ok {
			eff = 0
		}
		nodes := []core.Node{sectionHeading(cx, locales.For(cx).Distribution(), func() string { return locales.For(cx).LogicalCount(len(cpu.PerCore)) }), coreRings(cpu.PerCore, eff, c)}
		if ok {
			legend := func(label string, avg float64, tint core.Color) core.Node {
				nameText := kit.Text(label, 13, kit.Medium, p.Text)
				nameText.Style.FlexShrink, nameText.Style.MinWidth = core.Shrink(1), core.Pt(0)
				nameText.MaxLines = 1
				key := horizontal(7, core.View{Style: core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4, Background: tint}}, nameText, spacer(), kit.Tabular(kit.Text(reading(KindCPU, avg), 13, kit.Medium, p.TextSecondary)))
				key.Style.FlexGrow, key.Style.FlexBasis, key.Style.MinWidth = 1, core.Pt(0), core.Pt(0)
				return key
			}
			nodes = append(nodes, horizontal(16, legend(locales.For(cx).EfficiencyShort(), e, c.secondary), legend(locales.For(cx).PerformanceShort(), f, c.primary)))
		}
		return core.View{Style: core.Style{Gap: 10}, Children: []core.Node{row, section(cx, nodes...)}}
	})
}

func processorFoot(cx *core.Scope, st *state) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		v := st.latest()
		if v == nil {
			return nil
		}
		var rows []core.Node
		if v.CPU != nil && v.CPU.Load != nil {
			l := v.CPU.Load
			rows = append(rows, kvRow(cx, locales.For(cx).LoadShort(), func() string { return fmt.Sprintf("%.2f   %.2f   %.2f", l.One, l.Five, l.Fifteen) }))
		}
		if info := st.info.Get(); info != nil && !info.BootTime.IsZero() {
			rows = append(rows, kvRow(cx, locales.For(cx).Uptime(), func() string { return formatUptime(messages(cx), info.BootTime, v.At) }))
		}
		if len(rows) == 0 {
			return nil
		}
		return core.View{Style: core.Style{Gap: 4}, Children: rows}
	})
}

func gpuMeters(cx *core.Scope, st *state) core.Node {
	p := kit.PaletteOf(cx)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		v := st.latest()
		group := func(model string, children ...core.Node) core.Node {
			row := horizontal(8, children...)
			row.Style.Padding = core.Symmetric(7, 10)
			row.Style.Height = core.Pt(52)
			row.Style.CornerRadius = 8
			row.Style.Background = p.SurfaceBanner
			return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{sectionHeading(cx, "GPU", func() string { return model }), row}}
		}
		if v == nil || v.GPU == nil {
			msg := locales.For(cx).GpuMissing()
			if v == nil || v.Skipped&sysinfo.WithGPU != 0 {
				msg = locales.For(cx).Reading()
			}
			return group("", kit.Text(msg, 12, kit.Regular, p.TextMuted))
		}
		gpu := v.GPU
		var meters []core.Node
		add := func(name, value string) {
			meters = append(meters, core.View{Style: core.Style{Gap: 3, FlexGrow: 1, FlexBasis: core.Pt(0)}, Children: []core.Node{kit.Text(name, 11, kit.Medium, p.TextSecondary), kit.Tabular(kit.Text(value, 15, kit.Semibold, p.Text))}})
		}
		add(locales.For(cx).UsageShort(), reading(KindGPU, gpu.UtilizationPercent))
		if gpu.MemoryAllocated > 0 {
			n := float64(gpu.MemoryInUse) / float64(gpu.MemoryAllocated)
			add(locales.For(cx).VideoShort(), reading(KindGPU, n*100))
		}
		if t, ok := v.GPUHeat(); ok {
			add(locales.For(cx).Temperature(), fmt.Sprintf("%.0f°C", t))
		}
		if d := gpu.Device; d != nil && d.Power != nil {
			add(locales.For(cx).PowerShort(), fmt.Sprintf("%.0f W", *d.Power))
		}
		if len(meters) < 4 && gpu.RendererPercent > 0 {
			add(locales.For(cx).RendererUse(), reading(KindGPU, gpu.RendererPercent))
		}
		if len(meters) < 4 && gpu.TilerPercent > 0 {
			add(locales.For(cx).TilerUse(), reading(KindGPU, gpu.TilerPercent))
		}
		return group(gpu.Model, meters...)
	})
}

func processList(cx *core.Scope, st *state, k Kind, inspect func(sysinfo.ProcessUsage)) core.Node {
	p := kit.PaletteOf(cx)
	// Only resolve icons while this panel is visible. Retain the current top five across updates.
	icons := map[string]*core.Signal[string]{}
	rows := core.Dynamic(func(*core.Scope) core.Node {
		v := st.latest()
		var list []sysinfo.ProcessUsage
		if v != nil && v.Processes != nil {
			list = v.Processes.TopCPU
			if k == KindMemory {
				list = v.Processes.TopMemory
			}
		}
		if len(list) == 0 {
			label := locales.For(cx).ProcessesPending()
			if v != nil && v.Skipped&sysinfo.WithProcesses == 0 {
				switch {
				case v.Processes == nil:
					label = locales.For(cx).ProcessError()
				case v.MeasuringRates:
					label = locales.For(cx).Measuring()
				default:
					label = locales.For(cx).NoProcesses()
				}
			}
			if v == nil || v.Skipped&sysinfo.WithProcesses != 0 || v.MeasuringRates {
				return kit.RankingPlaceholder(p, 5, 23, func() string { return label })
			}
			return kit.Text(label, 12, kit.Regular, p.TextMuted)
		}
		usage := func(proc sysinfo.ProcessUsage) float64 {
			if k == KindMemory && proc.Memory != nil {
				return float64(*proc.Memory)
			}
			if k == KindCPU && proc.CPUPercent != nil {
				return *proc.CPUPercent
			}
			return 0
		}
		peak := usage(list[0])
		next := map[string]*core.Signal[string]{}
		var rows []core.Node
		for _, proc := range list[:min(5, len(list))] {
			exe := proc.Executable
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
			icon := core.Dynamic(func(*core.Scope) core.Node {
				if u := url.Get(); u != "" {
					return core.Image{Source: core.Src(u), ResizeMode: core.Contain, ElementsHidden: true, Style: core.Style{Width: core.Pt(16), Height: core.Pt(16)}}
				}
				glyph, tone := "app", kit.ToneSlate
				switch strings.ToLower(proc.Name) {
				case "node", "nodejs":
					glyph, tone = "category/node", kit.ToneSlate
				case "xcode", "go", "compile", "link":
					glyph, tone = "category/build", kit.ToneBlue
				default:
					if initial, _ := utf8.DecodeRuneInString(proc.Name); initial != utf8.RuneError {
						return core.View{Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), CornerRadius: 4, Background: p.SurfaceBanner, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{kit.Text(strings.ToUpper(string(initial)), 10, kit.Semibold, p.TextSecondary)}}
					}
				}
				return kit.IconTile{Size: 16, GlyphSize: 12, Radius: 4, Glyph: glyph, Tone: tone}
			})
			value := formatCPUProcess(proc)
			if k == KindMemory {
				value = "—"
				if proc.Memory != nil {
					value = format.Bytes(int64(*proc.Memory))
				}
			}
			name := kit.Text(proc.Name, 13, kit.Medium, p.Text)
			name.Style.FlexGrow, name.Style.FlexShrink, name.Style.MinWidth = 1, core.Shrink(1), core.Pt(0)
			name.MaxLines = 1
			// Compare the visible processes against their leader, including multi-core loads over 100%.
			ratio := 0.
			if peak > 0 {
				ratio = clamp01(usage(proc) / peak)
			}
			tint := colorsFor(p).secondary
			bar := core.View{Style: core.Style{Width: core.Pt(46), Height: core.Pt(4), CornerRadius: 2, Background: withAlpha(tint, .1)}, Children: []core.Node{core.View{Style: core.Style{Width: core.Pt(core.Points(46 * ratio)), Height: core.Pt(4), CornerRadius: 2, Background: withAlpha(tint, .75)}}}}
			number := core.View{Style: core.Style{Width: core.Pt(69), AlignItems: core.AlignEnd}, Children: []core.Node{kit.Tabular(kit.Text(value, 13, kit.Medium, p.TextSecondary))}}
			row := horizontal(8, icon, name, bar, number)
			row.Style.Height = core.Pt(23)
			if inspect != nil {
				row.TestID = "inspect-" + strconv.Itoa(int(proc.PID))
				row.Role, row.Label = core.RoleButton, proc.Name+" "+value
				row.Style.Hover = kit.HoverEntryOf(p)
				row.Style.FocusVisible = kit.FocusRingOf(p, 2, 1)
				row.Style.CornerRadius, row.Style.Cursor = 6, core.CursorPointer
				row.Tooltip = kit.TooltipOf(p, locales.For(cx).InspectProcess(strconv.Itoa(int(proc.PID))))
				row.OnPress = func(core.PressEvent) { inspect(proc) }
			}
			rows = append(rows, row)
		}
		icons = next
		return core.View{Children: rows}
	})
	return core.View{Style: core.Style{Gap: 3}, Children: []core.Node{sectionHeading(cx, locales.For(cx).LeadersTitle(), func() string {
		if k == KindCPU {
			return locales.For(cx).PerCoreNote()
		}
		return ""
	}), core.View{TestID: "popover-process-rows", Style: core.Style{Height: core.Pt(5 * 23)}, Children: []core.Node{rows}}}}
}
