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

func heatTitle(v *sysinfo.Vitals) string { return metricValue(KindTemperature, v) }

// trafficLeaders are the apps that move the most data. The network's counters are read only while the panel shows.
func trafficLeaders(cx *core.Scope, st *state, network bool, inspect func(sysinfo.ProcessUsage)) core.Node {
	window := cx.CurrentWindow()
	return core.Show{When: func() bool { return window != nil && window.Visible() && (!network || st.runner != nil) }, Then: func(cx *core.Scope) core.Node {
		title := locales.For(cx).TopDisk()
		var traffic func() (map[int32]sysinfo.NetworkIO, string)
		if network {
			title = locales.For(cx).TopNetwork()
			traffic = health.TrafficRates(cx, st.runner)
		}
		return leaderList(cx, st, title, "", func(cx *core.Scope) ([]leader, string, bool) {
			v := st.latest()
			if v == nil || v.Skipped&sysinfo.WithProcesses != 0 {
				return nil, locales.For(cx).ProcessesPending(), true
			}
			if v.Processes == nil {
				return nil, locales.For(cx).ProcessError(), false
			}
			rate := func(p sysinfo.ProcessUsage) float64 {
				if p.Disk == nil {
					return 0
				}
				return p.Disk.ReadPerSec + p.Disk.WritePerSec
			}
			if network {
				rates, status := traffic()
				if status != "" {
					return nil, status, status == healthmsg.For(cx).Measuring()
				}
				rate = func(p sysinfo.ProcessUsage) float64 { r := rates[p.PID]; return r.DownloadPerSec + r.UploadPerSec }
			} else if v.MeasuringRates {
				return nil, locales.For(cx).Measuring(), true
			}
			list := busiestApps(v.Processes.All, rate)
			if len(list) == 0 {
				return nil, locales.For(cx).RatesNone(), false
			}
			return list, "", false
		}, inspect)
	}}
}

// busiestApps adds up the processes of the same name and stands each app for its busiest process. An app that moves less than a byte per second is left out.
func busiestApps(all []sysinfo.ProcessUsage, rate func(sysinfo.ProcessUsage) float64) []leader {
	apps, most := map[string]*leader{}, map[string]float64{}
	for _, p := range all {
		n := rate(p)
		if n <= 0 {
			continue
		}
		app := apps[p.Name]
		if app == nil {
			app = &leader{}
			apps[p.Name] = app
		}
		app.usage += n
		if n > most[p.Name] {
			app.proc, most[p.Name] = p, n
		}
	}
	var list []leader
	for _, app := range apps {
		if app.usage >= 1 {
			app.value = formatRate(app.usage)
			list = append(list, *app)
		}
	}
	slices.SortFunc(list, func(a, b leader) int {
		return cmp.Or(cmp.Compare(b.usage, a.usage), cmp.Compare(a.proc.Name, b.proc.Name))
	})
	return list
}

const (
	panelWidth     core.Points = 328
	panelMaxHeight core.Points = 640
	panelMargin    core.Points = 10
	// panelGap is between two cards.
	panelGap core.Points = 8
)

func horizontal(gap core.Points, nodes ...core.Node) core.View {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: gap}, Children: nodes}
}
func spacer() core.View { return core.View{Style: core.Style{FlexGrow: 1}} }

func monitorPanel(cx *core.Scope, st *state, initial Kind, cfg Config, hide func()) core.Node {
	p := kit.PaletteOf(cx)
	active := core.NewSignal(cx, initial)
	leave := func(to func()) {
		if hide != nil {
			hide()
		}
		if to != nil {
			to()
		}
	}
	open := func(k Kind) {
		if cfg.OpenKind != nil {
			leave(func() { cfg.OpenKind(k) })
		} else {
			leave(cfg.OpenHealth)
		}
	}
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		k := active.Get()
		cx.Cleanup(st.request(k))
		if k == KindDashboard {
			return summaryPanel(cx, st, active.Set, cfg.Summary, open)
		}
		var inspect func(sysinfo.ProcessUsage)
		if cfg.OpenProcess != nil {
			inspect = func(p sysinfo.ProcessUsage) { leave(func() { cfg.OpenProcess(p) }) }
		}
		return detailPanel(cx, st, k, inspect)
	})
	root := core.Style{Width: core.Pt(panelWidth), Padding: core.All(panelMargin), Gap: panelGap, FontFamily: kit.FontSans()}
	// The panel's own material shows through, but never so much that what is behind it takes the contrast from the texts.
	switch {
	case p.HighContrast:
		root.Background = p.SurfaceSidebar
	case p.Dark:
		root.Background = withAlpha(p.SurfaceSidebar, .82)
	default:
		root.Background = withAlpha(p.SurfaceSidebar, .72)
	}
	return core.View{TestID: "monitor-panel", Style: root, Children: []core.Node{metricTabs(cx, active), body, panelActions(cx, active.Get, open, func() { leave(cfg.OpenSettings) })}}
}

// metricTabs names only the metric that shows, so the row is also the panel's title.
func metricTabs(cx *core.Scope, active *core.Signal[Kind]) core.Node {
	p := kit.PaletteOf(cx)
	tabs := make([]core.Node, len(panelKinds))
	for i, k := range panelKinds {
		info := indicatorInfo(cx, k)
		selected := func() bool { return active.Get() == k }
		tabs[i] = base.Tab{Label: info.name, TestID: "tab-" + string(k), Selected: selected, OnPress: func(core.PressEvent) { active.Set(k) }, StyleFunc: func() core.Style {
			style := core.Style{Direction: core.Row, Gap: 5, FlexGrow: 1, Height: core.Pt(28), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Color: p.TextMuted, CornerRadius: 8, Cursor: core.CursorPointer, FocusVisible: kit.FocusRingOf(p, 2, 1)}
			if selected() {
				style.FlexGrow, style.Padding = 0, core.Symmetric(0, 10)
				style.Background, style.Color = p.SegmentSelected, kit.TileColor(p, info.tone)
				style.Shadows = []core.BoxShadow{{Offset: core.Point{Y: 1}, Blur: 3, Color: core.RGBA(0x102443, 0.13)}}
			} else {
				style.Hover = &core.Style{Background: p.SurfaceRowHover, Color: p.Text}
			}
			return style
		}, Children: []core.Node{
			core.View{Tooltip: kit.TooltipOf(p, info.name), Children: []core.Node{kit.Glyph{Name: info.glyph, Size: 16, Color: core.CurrentColor}}},
			core.Show{When: selected, Then: func(*core.Scope) core.Node {
				name := kit.Text(info.name, 13, kit.Semibold, p.Text)
				name.MaxLines = 1
				return name
			}},
		}}
	}
	return base.Tabs{Label: locales.For(cx).IndicatorsTitle(), Style: core.Style{Direction: core.Row, Gap: 1, Padding: core.All(2), CornerRadius: 10, Background: p.SegmentTrack}, Children: tabs}
}

// panelActions are the ways from the panel to the window.
func panelActions(cx *core.Scope, active func() Kind, open func(Kind), settings func()) core.Node {
	p := kit.PaletteOf(cx)
	action := func(id string, press func(), content core.Node) core.View {
		v := card(p, content)
		v.Role, v.TestID = core.RoleButton, id
		v.OnPress = func(core.PressEvent) { press() }
		v.Style.Height, v.Style.Padding = core.Pt(32), core.Symmetric(0, 10)
		v.Style.AlignItems, v.Style.JustifyContent = core.AlignCenter, core.JustifyCenter
		return pressable(p, v)
	}
	label := func(text func() string) core.Node {
		t := kit.TextFunc(text, 13, kit.Medium, p.Text)
		t.MaxLines = 1
		return t
	}
	wide := func(v core.View) core.View {
		v.Style.FlexGrow, v.Style.FlexBasis, v.Style.MinWidth = 1, core.Pt(0), core.Pt(0)
		return v
	}
	gear := action("panel-settings", settings, kit.Glyph{Name: "page/settings", Size: 16, Color: p.TextSecondary})
	gear.Label, gear.Tooltip = locales.For(cx).TrayTitle(), kit.TooltipOf(p, locales.For(cx).TrayTitle())
	return horizontal(panelGap,
		wide(action("panel-open", func() { open(active()) }, label(locales.For(cx).OpenApp))),
		wide(action("panel-list", func() {
			if active() == KindNetwork {
				open(KindConnections)
			} else {
				open(KindProcesses)
			}
		}, label(func() string {
			if active() == KindNetwork {
				return locales.For(cx).ConnectionsLink()
			}
			return locales.For(cx).AllProcesses()
		}))), gear)
}

// headline is the metric's figure, size points high, with a smaller unit.
func headline(p kit.Palette, k Kind, st *state, size core.Points) core.Node {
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
	suffix := kit.TextFunc(unit, max(11, size*.45), kit.Semibold, p.TextMuted)
	suffix.Style.Margin = core.Edges{Bottom: size * .11}
	figure := kit.Tabular(kit.TextFunc(number, size, kit.Bold, p.Text))
	figure.StyleFunc = func() core.Style {
		if strained(k, st.samples.Get()) {
			return core.Style{Color: p.Warning}
		}
		return core.Style{}
	}
	row := horizontal(1, figure, suffix)
	row.Style.AlignItems = core.AlignEnd
	return row
}

// strained is whether a reading deserves the warning colour: a processor that has been nearly full for ten seconds rather than for one busy moment, or a battery that is about to run out.
func strained(k Kind, samples []sysinfo.Vitals) bool {
	const busy, moment = 90, 5
	switch k {
	case KindCPU:
		if len(samples) < moment {
			return false
		}
		for i := range samples[len(samples)-moment:] {
			if scalar(k, &samples[len(samples)-moment+i]) < busy {
				return false
			}
		}
		return true
	case KindBattery:
		if len(samples) == 0 || samples[len(samples)-1].Battery == nil {
			return false
		}
		return health.BatteryLevel(*samples[len(samples)-1].Battery) != health.LevelNormal
	}
	return false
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
	return metricSeries(samples, k, c.primary, maxHistory)
}

func detailPanel(cx *core.Scope, st *state, k Kind, inspect func(sysinfo.ProcessUsage)) core.Node {
	p := kit.PaletteOf(cx)
	note := func(text func() string) core.Node {
		t := kit.Tabular(kit.TextFunc(text, 11, kit.Regular, p.TextMuted))
		t.MaxLines, t.Style.MinWidth, t.Style.FlexShrink = 1, core.Pt(0), core.Shrink(1)
		return t
	}
	average := note(func() string { return extremes(cx, k, st.samples.Get()) })
	chart := areaChart{Height: 56, TestID: "popover-" + string(k) + "-matrix", Tint: p.TextMuted, Series: func() []TelemetrySeries { return seriesFor(k, st.samples.Get(), p) }}
	hero := card(p,
		inset(headline(p, k, st, 30)),
		core.Dynamic(func(cx *core.Scope) core.Node {
			keyed, _ := breakdown(cx, st, k)
			if len(keyed) == 0 {
				return nil
			}
			return inset(figures(cx, keyed))
		}),
		core.View{Style: core.Style{Gap: 2, Padding: core.Edges{Top: 3}}, Children: []core.Node{inset(horizontal(8, note(locales.For(cx).LastMinute), spacer(), average)), chart}})
	hero.Style.Padding, hero.Style.Gap = core.Edges{Top: 8}, 6
	nodes := []core.Node{hero, core.Dynamic(func(cx *core.Scope) core.Node {
		keyed, facts := breakdown(cx, st, k)
		if len(facts) > 0 {
			return card(p, factRows(cx, facts))
		}
		if len(keyed) > 0 {
			return nil
		}
		status := locales.For(cx).MissingMetric(indicatorInfo(cx, k).name)
		if v := st.latest(); v == nil {
			status = locales.For(cx).Reading()
		} else if k == KindGPU && v.Skipped&sysinfo.WithGPU != 0 {
			status = locales.For(cx).ReadingGraphics()
		}
		return card(p, kit.Text(status, 12, kit.Regular, p.TextMuted))
	})}
	switch k {
	case KindCPU:
		nodes = append(nodes, coreSection(cx, st), leaderList(cx, st, locales.For(cx).LeadersTitle(), locales.For(cx).PerCoreNote(), func(cx *core.Scope) ([]leader, string, bool) { return leaders(cx, st, k) }, inspect))
	case KindMemory:
		nodes = append(nodes, leaderList(cx, st, locales.For(cx).LeadersTitle(), "", func(cx *core.Scope) ([]leader, string, bool) { return leaders(cx, st, k) }, inspect))
	case KindNetwork, KindDisk:
		nodes = append(nodes, trafficLeaders(cx, st, k == KindNetwork, inspect))
	}
	return core.View{Style: core.Style{Gap: panelGap}, Children: nodes}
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

// breakdown is what the metric consists of: the figures that stand over its chart, and the rest.
func breakdown(cx *core.Scope, st *state, k Kind) (keyed, facts []fact) {
	p := kit.PaletteOf(cx)
	v := st.latest()
	if v == nil {
		return nil, nil
	}
	add := func(label, value string) { facts = append(facts, fact{label: label, value: value}) }
	wide := func(label, value string) { facts = append(facts, fact{label: label, value: value, wide: true}) }
	c := colorsFor(p)
	key := func(label, value string, tint core.Color) {
		keyed = append(keyed, fact{label: label, value: value, key: tint})
	}
	bytes := func(n uint64) string { return format.Bytes(int64(n)) }
	// Every system counts the memory in 1024s.
	memory := func(n uint64) string { return format.BytesIn(int64(n), true) }
	switch k {
	case KindCPU:
		if cpu := v.CPU; cpu != nil {
			key(locales.For(cx).CpuUser(), reading(k, cpu.UserPercent), c.primary)
			key(locales.For(cx).CpuSystem(), reading(k, cpu.SystemPercent), c.secondary)
			if t, ok := v.CPUHeat(); ok {
				key(locales.For(cx).Temperature(), reading(KindTemperature, t), 0)
			} else if v.Skipped&sysinfo.WithSensors != 0 {
				// The sensors come with the next sample: hold its place, so the panel doesn't grow then.
				key(locales.For(cx).Temperature(), "—", 0)
			}
			if l := cpu.Load; l != nil {
				wide(locales.For(cx).LoadShort(), fmt.Sprintf("%.2f   %.2f   %.2f", l.One, l.Five, l.Fifteen))
			}
			if info := st.info.Get(); info != nil && !info.BootTime.IsZero() {
				wide(locales.For(cx).Uptime(), formatUptime(locales.For(cx), info.BootTime, v.At))
			}
		}
	case KindMemory:
		if m := v.Memory; m != nil {
			wide(locales.For(cx).UsedTotal(), memory(m.Used)+"  /  "+memory(m.Total))
			if m.Pressure != "" {
				pressure := fact{label: locales.For(cx).PressureTitle(), value: health.PressureText(healthmsg.For(cx), m.Pressure), wide: true}
				switch health.PressureLevel(m.Pressure) {
				case health.LevelWarning:
					pressure.alert = p.Warning
				case health.LevelCritical:
					pressure.alert = p.Danger
				}
				facts = append(facts, pressure)
			}
			key(locales.For(cx).AppsShort(), memory(m.App), c.primary)
			key(locales.For(cx).MemoryWired(), memory(m.Wired), c.secondary)
			key(locales.For(cx).MemoryCompressed(), memory(m.Compressed), c.compressed)
			add(locales.For(cx).MemoryCached(), memory(m.Cached))
			add(locales.For(cx).MemoryAvailable(), memory(m.Available))
			if m.Swap != nil {
				add(locales.For(cx).MemorySwap(), memory(m.Swap.Used))
			}
		}
	case KindGPU:
		if v.Skipped&sysinfo.WithGPU != 0 {
			return nil, nil
		}
		if g := v.GPU; g != nil {
			if g.Model != "" {
				wide(locales.For(cx).GraphicsModel(), g.Model)
			}
			if g.MemoryInUse > 0 {
				add(locales.For(cx).UsedGraphics(), memory(g.MemoryInUse))
			}
			if g.MemoryAllocated > 0 {
				add(locales.For(cx).AllocatedVideo(), memory(g.MemoryAllocated))
			}
			if g.RendererPercent > 0 {
				add(locales.For(cx).RendererUse(), reading(k, g.RendererPercent))
			}
			if g.TilerPercent > 0 {
				add(locales.For(cx).TilerUse(), reading(k, g.TilerPercent))
			}
			if g.Device == nil || g.Device.Temperature == nil {
				if t, ok := v.GPUHeat(); ok {
					add(locales.For(cx).GraphicsHeat(), reading(KindTemperature, t))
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
			wide(locales.For(cx).AvailableTotal(), bytes(d.Free)+"  /  "+bytes(d.Total))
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
				wide(it.Name, "↓ "+formatRate(r.DownloadPerSec)+"   ↑ "+formatRate(r.UploadPerSec))
				shown++
				if shown >= 3 {
					break
				}
			}
		}
	case KindTemperature:
		sensors := v.Temperatures()
		for _, sensor := range sensors[:min(8, len(sensors))] {
			add(sensor.Name, fmt.Sprintf("%.1f°C", sensor.Celsius))
		}
	case KindBattery:
		if b := v.Battery; b != nil && b.Present {
			if caption := health.BatteryCaption(healthmsg.For(cx), *b); caption != "" {
				wide(locales.For(cx).StateTitle(), caption)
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
			wide(locales.For(cx).Battery(), locales.For(cx).BatteryMissing())
		}
	}
	return keyed, facts
}
