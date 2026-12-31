package menubar

import (
	"cmp"
	"fmt"
	"slices"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/menubar/locales"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/health"
	healthmsg "spruce/apps/spruce/internal/ui/pages/health/locales"
)

func heatTitle(v *sysinfo.Vitals) string     { return metricValue(KindTemperature, v) }
func heatFraction(v *sysinfo.Vitals) float64 { return clamp01(scalar(KindTemperature, v) / 100) }

// The network panel reads numeric socket counters only while visible.
func trafficLeaders(cx *core.Scope, st *state, network bool) core.Node {
	window := cx.CurrentWindow()
	return core.Show{When: func() bool { return window != nil && window.Visible() && (!network || st.runner != nil) }, Then: func(cx *core.Scope) core.Node {
		pal := kit.PaletteOf(cx)
		var get func() (map[int32]sysinfo.NetworkIO, string)
		title := locales.For(cx).TopDisk()
		if network {
			title = locales.For(cx).TopNetwork()
			get = health.TrafficRates(cx, st.runner)
		}
		return section(cx, sectionHeading(cx, title, nil), core.View{Style: core.Style{MinHeight: core.Pt(99)}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			current := st.latest()
			if current == nil || current.Skipped&sysinfo.WithProcesses != 0 {
				return kit.Text(locales.For(cx).ProcessesPending(), 12, kit.Regular, pal.TextMuted)
			}
			if current.Processes == nil {
				return kit.Text(locales.For(cx).ProcessError(), 12, kit.Regular, pal.TextMuted)
			}
			var rates map[int32]sysinfo.NetworkIO
			if get != nil {
				var status string
				rates, status = get()
				if status != "" {
					return kit.Text(status, 12, kit.Regular, pal.TextMuted)
				}
			} else if current.MeasuringRates {
				return kit.Text(locales.For(cx).Measuring(), 12, kit.Regular, pal.TextMuted)
			}
			sums := map[string]float64{}
			for _, p := range current.Processes.All {
				if network {
					if r, ok := rates[p.PID]; ok {
						sums[p.Name] += r.DownloadPerSec + r.UploadPerSec
					}
				} else if p.Disk != nil {
					sums[p.Name] += p.Disk.ReadPerSec + p.Disk.WritePerSec
				}
			}
			var names []string
			for name := range sums {
				names = append(names, name)
			}
			slices.SortFunc(names, func(a, b string) int { return cmp.Or(cmp.Compare(sums[b], sums[a]), cmp.Compare(a, b)) })
			if len(names) == 0 {
				return kit.Text(locales.For(cx).RatesNone(), kit.FontSmall, kit.Regular, pal.TextMuted)
			}
			var rows []core.Node
			for _, name := range names[:min(len(names), 5)] {
				rows = append(rows, kvRow(cx, name, func() string { return formatRate(sums[name]) }))
			}
			return core.View{Style: core.Style{Gap: 6}, Children: rows}
		})}})
	}}
}

const (
	panelWidth     core.Points = 328
	panelMaxHeight core.Points = 640
)

func horizontal(gap core.Points, nodes ...core.Node) core.View {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: gap}, Children: nodes}
}
func spacer() core.View { return core.View{Style: core.Style{FlexGrow: 1}} }

func monitorPanel(cx *core.Scope, st *state, initial Kind, cfg Config, hide func()) core.Node {
	p := kit.PaletteOf(cx)
	active := core.NewSignal(cx, initial)
	open := func(k Kind) {
		if hide != nil {
			hide()
		}
		if cfg.OpenKind != nil {
			cfg.OpenKind(k)
		} else if cfg.OpenHealth != nil {
			cfg.OpenHealth()
		}
	}
	var tabs []core.Node
	for _, k := range panelKinds {
		info := indicatorInfo(cx, k)
		selected := func() bool { return active.Get() == k }
		tabs = append(tabs, base.Tab{Label: info.name, TestID: "tab-" + string(k), Selected: selected, OnPress: func(core.PressEvent) { active.Set(k) }, StyleFunc: func() core.Style {
			style := core.Style{FlexGrow: 1, Height: core.Pt(28), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Color: p.TextSecondary, CornerRadius: 7, Cursor: core.CursorPointer, FocusVisible: kit.FocusRingOf(p, 2, 1)}
			if selected() {
				style.Background = p.SurfaceCard
				style.Color = p.Accent
				style.Shadows = []core.BoxShadow{{Offset: core.Point{Y: 1}, Blur: 3, Color: core.RGBA(0x102443, 0.13)}}
			} else {
				style.Hover = kit.HoverEntryOf(p)
			}
			return style
		}, Children: []core.Node{core.View{Tooltip: kit.TooltipOf(p, info.name), Children: []core.Node{kit.Glyph{Name: info.glyph, Size: 16, Color: core.CurrentColor}}}}})
	}
	settings := kit.IconButton{Glyph: "page/settings", Label: locales.For(cx).TrayTitle(), TestID: "panel-settings", OnPress: func() {
		if hide != nil {
			hide()
		}
		if cfg.OpenSettings != nil {
			cfg.OpenSettings()
		}
	}}
	header := core.Dynamic(func(cx *core.Scope) core.Node {
		k := active.Get()
		if k == KindDashboard {
			return horizontal(7, kit.Logo(22), kit.Text("Spruce", 16, kit.Semibold, p.Text), spacer(), kit.Tabular(kit.TextFunc(func() string {
				if v := st.latest(); v != nil {
					return v.At.Local().Format("15:04:05")
				}
				return locales.For(cx).Loading()
			}, 12, kit.Regular, p.TextSecondary)))
		}
		info := indicatorInfo(cx, k)
		strip := base.Tabs{Label: locales.For(cx).IndicatorsTitle(), Style: core.Style{Direction: core.Row, Gap: 2, Padding: core.All(2), CornerRadius: 9, Background: p.SurfaceBanner}, Children: tabs}
		title := horizontal(7, kit.Text(info.name, 16, kit.Semibold, p.Text), spacer(), headline(p, k, st))
		return core.View{Style: core.Style{Gap: 9}, Children: []core.Node{strip, title}}
	})
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		k := active.Get()
		cx.Cleanup(st.request(k))
		if k == KindDashboard {
			return summaryPanel(cx, st, active.Set, cfg.Summary, open)
		}
		var inspect func(sysinfo.ProcessUsage)
		if cfg.OpenProcess != nil {
			inspect = func(p sysinfo.ProcessUsage) {
				if hide != nil {
					hide()
				}
				cfg.OpenProcess(p)
			}
		}
		return detailPanel(cx, st, k, inspect)
	})
	footer := horizontal(6, kit.Button{Text: locales.For(cx).OpenApp(), Variant: kit.ButtonGhost, TestID: "panel-open", OnPress: func() { open(active.Get()) }}, spacer(),
		kit.Button{TextFunc: func() string {
			if active.Get() == KindNetwork {
				return locales.For(cx).ConnectionsLink()
			}
			return locales.For(cx).AllProcesses()
		}, Variant: kit.ButtonLink, TestID: "panel-list", OnPress: func() {
			if active.Get() == KindNetwork {
				open(KindConnections)
			} else {
				open(KindProcesses)
			}
		}}, settings)
	footer.Style.Padding = core.Edges{Top: 7}
	footer.Style.Borders = core.Edges{Top: 1}
	footer.Style.BorderColor = p.BorderSubtle
	return core.View{TestID: "monitor-panel", Style: core.Style{Width: core.Pt(panelWidth), Padding: core.Edges{Left: 15, Right: 15, Top: 13, Bottom: 10}, Gap: 9, Background: p.SurfaceCard, FontFamily: kit.FontSans()}, Children: []core.Node{header, body, footer}}
}

func headline(p kit.Palette, k Kind, st *state) core.Node {
	number := func() string {
		n := scalar(k, st.latest())
		if n < 0 {
			return "—"
		}
		if k == KindNetwork || k == KindDisk {
			v, _ := splitBytes(uint64(n))
			return v
		}
		return fmt.Sprintf("%.0f", n)
	}
	unit := func() string {
		n := scalar(k, st.latest())
		if n < 0 {
			return ""
		}
		if k == KindNetwork || k == KindDisk {
			_, u := splitBytes(uint64(n))
			return " " + u + "/s"
		}
		if k == KindTemperature {
			return "°C"
		}
		return "%"
	}
	suffix := kit.TextFunc(unit, 13, kit.Semibold, p.TextMuted)
	suffix.Style.Margin = core.Edges{Bottom: 3}
	row := horizontal(1, kit.Tabular(kit.TextFunc(number, 27, kit.Bold, p.Text)), suffix)
	row.Style.AlignItems = core.AlignEnd
	return row
}

func seriesFor(k Kind, samples []sysinfo.Vitals, p kit.Palette) []TelemetrySeries {
	c := colorsFor(p)
	switch k {
	case KindCPU:
		return cpuMatrixSeries(samples, c)
	case KindMemory:
		return memoryMatrixSeries(samples, c)
	case KindDisk:
		return diskMatrixSeries(samples, c)
	case KindNetwork:
		return networkMatrixSeries(samples, c)
	}
	values := make([]float64, len(samples))
	for i := range samples {
		values[i] = clamp01(scalar(k, &samples[i]) / 100)
	}
	return []TelemetrySeries{{Values: values, Color: c.primary}}
}

func detailPanel(cx *core.Scope, st *state, k Kind, inspect func(sysinfo.ProcessUsage)) core.Node {
	p := kit.PaletteOf(cx)
	chart := activityChart{Height: 48, TestID: "popover-" + string(k) + "-matrix", Tint: p.TextMuted, Series: func() []TelemetrySeries { return seriesFor(k, st.samples.Get(), p) }}
	nodes := []core.Node{chart}
	if k == KindCPU {
		nodes = append(nodes, processorStats(cx, st), processList(cx, st, k, inspect), gpuMeters(cx, st), processorFoot(cx, st))
	} else {
		stats := sectionHeading(cx, locales.For(cx).LastMinute(), func() string { return extremes(cx, k, st.samples.Get()) })
		nodes = append(nodes, stats, core.Dynamic(func(cx *core.Scope) core.Node { return breakdown(cx, st, k) }))
		switch k {
		case KindMemory:
			nodes = append(nodes, processList(cx, st, k, inspect))
		case KindNetwork, KindDisk:
			nodes = append(nodes, trafficLeaders(cx, st, k == KindNetwork))
		}
	}
	return core.View{Style: core.Style{Gap: 10}, Children: nodes}
}

func extremes(cx *core.Scope, k Kind, samples []sysinfo.Vitals) string {
	total, peak, count := 0., 0., 0
	for i := range samples {
		if n := scalar(k, &samples[i]); n >= 0 {
			count++
			peak = max(peak, n)
			total += n
		}
	}
	if count == 0 {
		return locales.For(cx).NoData()
	}
	return locales.For(cx).AveragePeak(reading(k, total/float64(count)), reading(k, peak))
}

func breakdown(cx *core.Scope, st *state, k Kind) core.Node {
	p := kit.PaletteOf(cx)
	v := st.latest()
	if v == nil {
		return kit.Text(locales.For(cx).Reading(), 12, kit.Regular, p.TextMuted)
	}
	var rows []core.Node
	add := func(label, value string) { rows = append(rows, kvRow(cx, label, func() string { return value })) }
	c := colorsFor(p)
	key := func(label, value string, tint core.Color) {
		line := kvRow(cx, label, func() string { return value })
		line.Style.FlexGrow = 1
		rows = append(rows, horizontal(7, core.View{Style: core.Style{Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 2, Background: tint}}, line))
	}
	bytes := func(n uint64) string { return format.Bytes(int64(n)) }
	// Every system counts the memory in 1024s.
	memory := func(n uint64) string { return format.BytesIn(int64(n), true) }
	switch k {
	case KindMemory:
		if m := v.Memory; m != nil {
			add(locales.For(cx).UsedTotal(), memory(m.Used)+"  /  "+memory(m.Total))
			if m.Pressure != "" {
				add(locales.For(cx).PressureTitle(), health.PressureText(healthmsg.For(cx), m.Pressure))
			}
			key(locales.For(cx).AppsShort(), memory(m.App), c.primary)
			key(locales.For(cx).MemoryWired(), memory(m.Wired), c.secondary)
			key(locales.For(cx).MemoryCompressed(), memory(m.Compressed), c.compressed)
			add(locales.For(cx).MemoryCached(), memory(m.Cached))
			add(locales.For(cx).MemoryAvailable(), memory(m.Available))
			if m.Swap != nil {
				add(locales.For(cx).SwapUsed(), memory(m.Swap.Used))
			}
		}
	case KindGPU:
		if v.Skipped&sysinfo.WithGPU != 0 {
			return kit.Text(locales.For(cx).ReadingGraphics(), 12, kit.Regular, p.TextMuted)
		}
		if g := v.GPU; g != nil {
			if g.Model != "" {
				add(locales.For(cx).GraphicsModel(), g.Model)
			}
			if g.MemoryInUse > 0 {
				add(locales.For(cx).UsedGraphics(), memory(g.MemoryInUse))
			}
			if g.MemoryAllocated > 0 {
				add(locales.For(cx).AllocatedVideo(), memory(g.MemoryAllocated))
			}
			if g.Device == nil || g.Device.Temperature == nil {
				if t, ok := v.GPUHeat(); ok {
					add(locales.For(cx).GraphicsHeat(), fmt.Sprintf("%.0f °C", t))
				}
			}
			if g.SharedMemory > 0 {
				add(locales.For(cx).SharedVideo(), memory(g.SharedMemory))
			}
			if d := g.Device; d != nil {
				if d.FreeVRAM != nil {
					add(locales.For(cx).FreeVideo(), memory(*d.FreeVRAM))
				}
				counter := func(name string, val *float64, unit string) {
					if val != nil {
						add(name, fmt.Sprintf("%.0f %s", *val, unit))
					}
				}
				counter(locales.For(cx).GraphicsHeat(), d.Temperature, "°C")
				counter(locales.For(cx).GraphicsPower(), d.Power, "W")
				counter(locales.For(cx).CoreClock(), d.CoreMHz, "MHz")
				counter(locales.For(cx).VideoClock(), d.MemoryMHz, "MHz")
				counter(locales.For(cx).FanSpeed(), d.FanRPM, "RPM")
			}
			for _, e := range g.Engines[:min(len(g.Engines), 6)] {
				add(engmsg.For(cx, e.Name), reading(k, e.Percent))
			}
		}
	case KindDisk:
		if d := v.Disk; d != nil {
			add(locales.For(cx).AvailableTotal(), bytes(d.Free)+"  /  "+bytes(d.Total))
		}
		if d := v.DiskIO; d != nil {
			key(locales.For(cx).DiskRead(), formatRate(d.ReadPerSec), c.primary)
			key(locales.For(cx).DiskWrite(), formatRate(d.WritePerSec), c.secondary)
		}
	case KindNetwork:
		if n := v.Network; n != nil {
			key(locales.For(cx).DownloadRateShort(), formatRate(n.DownloadPerSec), c.primary)
			key(locales.For(cx).UploadRateShort(), formatRate(n.UploadPerSec), c.secondary)
		}
		shown := 0
		for _, it := range v.Interfaces {
			if r := it.Rate; r != nil && r.DownloadPerSec+r.UploadPerSec > 0 {
				add(it.Name, "↓ "+formatRate(r.DownloadPerSec)+"   ↑ "+formatRate(r.UploadPerSec))
				shown++
				if shown >= 3 {
					break
				}
			}
		}
	case KindTemperature:
		sensors := v.Temperatures()
		for _, sensor := range sensors[:min(8, len(sensors))] {
			add(sensor.Name, fmt.Sprintf("%.1f °C", sensor.Celsius))
		}
	case KindBattery:
		if b := v.Battery; b != nil && b.Present {
			if caption := health.BatteryCaption(healthmsg.For(cx), *b); caption != "" {
				add(locales.For(cx).StateTitle(), caption)
			}
			if b.HealthPercent != nil {
				add(locales.For(cx).CapacityShort(), reading(k, *b.HealthPercent))
			}
			if b.CycleCount != nil {
				add(locales.For(cx).CyclesShort(), fmt.Sprint(*b.CycleCount))
			}
			if b.PowerWatts != nil {
				add(locales.For(cx).BatteryPower(), fmt.Sprintf("%.1f W", *b.PowerWatts))
			}
			if b.SystemWatts != nil {
				add(locales.For(cx).SystemPower(), fmt.Sprintf("%.1f W", *b.SystemWatts))
			}
		} else if b != nil {
			add(locales.For(cx).Battery(), locales.For(cx).BatteryMissing())
		}
	}
	if len(rows) == 0 {
		return kit.Text(locales.For(cx).MissingMetric(indicatorInfo(cx, k).name), 12, kit.Regular, p.TextMuted)
	}
	return core.View{Style: core.Style{Padding: core.Symmetric(0, 5), Gap: 5}, Children: rows}
}
