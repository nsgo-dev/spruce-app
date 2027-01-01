package menubar

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/menubar/locales"
	"spruce/apps/spruce/internal/ui/pages/health"
	healthmsg "spruce/apps/spruce/internal/ui/pages/health/locales"
)

// board builds the sections of the panels from the samples.
type board struct {
	cx      *core.Scope
	st      *state
	l       look
	m       locales.Messages
	inspect func(sysinfo.ProcessUsage)
}

func newBoard(cx *core.Scope, st *state, inspect func(sysinfo.ProcessUsage)) board {
	return board{cx: cx, st: st, l: lookOf(kit.PaletteOf(cx)), m: locales.For(cx), inspect: inspect}
}

// has is whether the latest sample fulfils a condition; there is none before the first.
func (b board) has(check func(*sysinfo.Vitals) bool) func() bool {
	return func() bool { v := b.st.latest(); return v != nil && check(v) }
}

// say reads a figure from the latest sample, a dash where it has none.
func (b board) say(read func(*sysinfo.Vitals) string) func() string {
	return func() string {
		if v := b.st.latest(); v != nil {
			if s := read(v); s != "" {
				return s
			}
		}
		return "—"
	}
}

func (b board) metric(k Kind) func() string {
	return b.say(func(v *sysinfo.Vitals) string { return metricValue(k, v) })
}

// of is one share of the latest sample in a colour.
func (b board) of(tint core.Color, part func(*sysinfo.Vitals) float64) func() []share {
	return func() []share {
		if v := b.st.latest(); v != nil {
			return []share{{part(v), tint}}
		}
		return nil
	}
}

func percent(n float64) string { return fmt.Sprintf("%.0f%%", n) }
func degrees(n float64) string { return fmt.Sprintf("%.0f°", n) }

// Every system counts the memory in 1024s.
func memorySize(n uint64) string { return format.BytesIn(int64(n), true) }
func diskSize(n uint64) string   { return format.Bytes(int64(n)) }

func (b board) processor(height core.Points) core.Node {
	c := b.l.hues[KindCPU]
	bars := screen(c, "core-bars", height, nil, func(d *core.Drawing, w, h float32) {
		if v := b.st.latest(); v != nil && v.CPU != nil {
			coreBars(d, v.CPU.PerCore, 0, 0, w, h, c.main)
		}
	})
	bars.Style.Width = core.Pt(44)
	chart := history(c, "popover-cpu-matrix", height, func() []band { return cpuBands(b.st.samples.Get(), c) })
	chart.Style.FlexGrow, chart.Style.FlexBasis, chart.Style.MinWidth = 1, core.Pt(0), core.Pt(0)
	return horizontal(2, chart, core.Show{When: b.has(func(v *sysinfo.Vitals) bool { return v.CPU != nil && len(v.CPU.PerCore) > 0 }), Then: func(*core.Scope) core.Node { return bars }})
}

func gap(height core.Points) core.Node {
	return core.View{Style: core.Style{Height: core.Pt(height), FlexShrink: core.NoShrink}}
}

func hasCPU(v *sysinfo.Vitals) bool  { return v.CPU != nil }
func hasLoad(v *sysinfo.Vitals) bool { return v.CPU != nil && v.CPU.Load != nil }

// The sensors and the graphics come with a later sample than the rest: their place is kept, so a panel does not grow then.
func hasHeat(v *sysinfo.Vitals) bool {
	_, ok := v.CPUHeat()
	return ok || v.Skipped&sysinfo.WithSensors != 0
}
func hasGraphics(v *sysinfo.Vitals) bool {
	return v.GPU != nil || v.Skipped&sysinfo.WithGPU != 0
}

func (b board) uptime() func() string {
	return b.say(func(v *sysinfo.Vitals) string {
		if info := b.st.info.Get(); info != nil && !info.BootTime.IsZero() {
			return formatUptime(b.m, info.BootTime, v.At)
		}
		return ""
	})
}

func (b board) graphicsName() string {
	if v := b.st.latest(); v != nil && v.GPU != nil && v.GPU.Model != "" {
		return v.GPU.Model
	}
	return "GPU"
}

// busyRow is the processor's use, in the warning colour once it stays nearly full.
func (b board) busyRow() core.Node {
	v := row(b.l, 0, "CPU", b.metric(KindCPU))
	value := v.Children[len(v.Children)-1].(core.Text)
	value.StyleFunc = func() core.Style {
		if strained(b.st.samples.Get()) {
			return core.Style{Color: b.l.warning}
		}
		return core.Style{Color: b.l.value}
	}
	v.Children[len(v.Children)-1] = value
	return v
}

func (b board) graphicsRow(name string) core.Node {
	return levelRow(b.l, b.l.hues[KindGPU], name, b.metric(KindGPU), b.of(b.l.hues[KindGPU].main.line, func(v *sysinfo.Vitals) float64 { return scalar(KindGPU, v) / 100 }))
}

func (b board) cpu() []section {
	when := func(check func(*sysinfo.Vitals) bool, r core.Node) core.Node {
		return core.Show{When: b.has(check), Then: func(*core.Scope) core.Node { return r }}
	}
	cpu := func(read func(*sysinfo.CPUStats) float64) func() string {
		return b.say(func(v *sysinfo.Vitals) string {
			if v.CPU == nil {
				return ""
			}
			return percent(read(v.CPU))
		})
	}
	load := func(tint core.Color, read func(*sysinfo.LoadAverage) float64) core.Node {
		v := horizontal(5, swatch(tint), figure(b.say(func(v *sysinfo.Vitals) string {
			if !hasLoad(v) {
				return ""
			}
			return fmt.Sprintf("%.2f", read(v.CPU.Load))
		}), b.l.label))
		v.Style.Height, v.Style.FlexGrow, v.Style.FlexBasis = core.Pt(rowHeight), 1, core.Pt(0)
		return v
	}
	c := b.l.hues[KindCPU]
	return []section{
		{title: "CPU", shown: b.has(hasCPU), body: []core.Node{b.processor(64)}},
		{id: "cpu-parts", shown: b.has(hasCPU), over: b.cores, body: []core.Node{
			row(b.l, c.main.line, b.m.CpuUser(), cpu(func(c *sysinfo.CPUStats) float64 { return c.UserPercent })),
			row(b.l, c.deep.line, b.m.CpuSystem(), cpu(func(c *sysinfo.CPUStats) float64 { return c.SystemPercent })),
			row(b.l, b.l.rest, b.m.CpuIdle(), cpu(func(c *sysinfo.CPUStats) float64 { return max(0, 100-c.Percent) })),
		}},
		{shown: b.has(func(v *sysinfo.Vitals) bool { return hasCPU(v) && hasHeat(v) }), body: []core.Node{
			row(b.l, 0, b.m.CpuTemperature(), b.say(func(v *sysinfo.Vitals) string {
				if t, ok := v.CPUHeat(); ok {
					return degrees(t)
				}
				return ""
			})),
		}},
		b.leading(KindCPU),
		{titled: b.graphicsName, shown: b.has(hasGraphics), body: []core.Node{b.graphicsRow(b.m.Processor())}},
		{title: b.m.LoadAverage(), shown: b.has(hasLoad), body: []core.Node{
			loadChart(b.l, b.st, b.m.PeakLoad), gap(4),
			horizontal(0, load(c.main.line, func(a *sysinfo.LoadAverage) float64 { return a.One }), load(c.deep.line, func(a *sysinfo.LoadAverage) float64 { return a.Five }), load(b.l.rest, func(a *sysinfo.LoadAverage) float64 { return a.Fifteen })),
		}},
		{title: b.m.Uptime(), shown: func() bool {
			info := b.st.info.Get()
			return hasReading(b.st) && info != nil && !info.BootTime.IsZero()
		}, body: []core.Node{
			when(hasCPU, figure(b.uptime(), b.l.label)),
		}},
	}
}

func hasReading(st *state) bool { v := st.latest(); return v != nil && v.CPU != nil }

// cores is the history of every logical core. The efficiency cores come first, as the system numbers them.
func (b board) cores(cx *core.Scope) core.Node {
	v := core.Untracked(cx, b.st.latest)
	if v == nil || v.CPU == nil {
		return nil
	}
	count, columns := len(v.CPU.PerCore), 1
	switch {
	case count > 24:
		columns = 3
	case count > 6:
		columns = 2
	}
	height := core.Points(64)
	if columns > 1 {
		height = 44
	}
	grid := func(from, to int) []core.Node {
		var rows []core.Node
		for i := from; i < to; i += columns {
			line := horizontal(6)
			for j := i; j < i+columns; j++ {
				if j >= to {
					line.Children = append(line.Children, spacerCell())
					continue
				}
				chart := history(b.l.hues[KindCPU], fmt.Sprintf("core-%d", j), height, func() []band {
					return []band{{values: coreValues(b.st.samples.Get(), j), tone: b.l.hues[KindCPU].main}}
				})
				chart.Style.FlexGrow, chart.Style.FlexBasis, chart.Style.MinWidth = 1, core.Pt(0), core.Pt(0)
				line.Children = append(line.Children, chart)
			}
			if i > from {
				rows = append(rows, gap(6))
			}
			rows = append(rows, line)
		}
		return rows
	}
	efficiency, performance := 0, 0
	if info := core.Untracked(cx, b.st.info.Get); info != nil {
		efficiency, performance = info.EfficiencyCores, info.PerformanceCores
	}
	if _, _, ok := coreGroupAverages(v.CPU.PerCore, efficiency, performance); !ok {
		return sheet(cx, b.l, nil, []section{{title: b.m.Cores(), body: grid(0, count)}})
	}
	average := func(name string, first bool) core.Node {
		return row(b.l, 0, name, b.say(func(v *sysinfo.Vitals) string {
			if v.CPU == nil {
				return ""
			}
			e, p, _ := coreGroupAverages(v.CPU.PerCore, efficiency, performance)
			if first {
				return percent(e)
			}
			return percent(p)
		}))
	}
	return sheet(cx, b.l, nil, []section{
		{title: b.m.EfficiencyShort(), body: append(grid(0, efficiency), gap(3), average(b.m.AverageShort(), true))},
		{title: b.m.PerformanceShort(), body: append(grid(efficiency, count), gap(3), average(b.m.AverageShort(), false))},
	})
}

func spacerCell() core.Node {
	return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}}
}

func hasMemory(v *sysinfo.Vitals) bool { return v.Memory != nil && v.Memory.Total > 0 }

func (b board) memoryRow() core.Node {
	c := b.l.hues[KindMemory]
	return levelRow(b.l, c, b.m.Memory(), b.metric(KindMemory), func() []share {
		v := b.st.latest()
		if v == nil || !hasMemory(v) {
			return nil
		}
		m, total := v.Memory, float64(v.Memory.Total)
		if m.App+m.Wired+m.Compressed == 0 {
			return []share{{float64(m.Used) / total, c.main.line}}
		}
		return []share{{float64(m.App) / total, c.main.line}, {float64(m.Wired) / total, c.deep.line}, {float64(m.Compressed) / total, c.pale.line}}
	})
}

// pressureRow shows how hard the system works to hand out memory, or only names it where the system gives no figure. A strained system changes the colour.
func (b board) pressureRow() core.Node {
	known := func(v *sysinfo.Vitals) bool { return v.Memory != nil && v.Memory.PressurePercent != nil }
	tint := func(usual core.Color) core.Color {
		if v := b.st.latest(); v != nil && v.Memory != nil {
			switch health.PressureLevel(v.Memory.Pressure) {
			case health.LevelWarning:
				return b.l.warning
			case health.LevelCritical:
				return b.l.danger
			}
		}
		return usual
	}
	named := func(*core.Scope) core.Node {
		v := row(b.l, 0, b.m.PressureTitle(), b.say(func(v *sysinfo.Vitals) string {
			if v.Memory == nil {
				return ""
			}
			return health.PressureText(healthmsg.For(b.cx), v.Memory.Pressure)
		}))
		value := v.Children[len(v.Children)-1].(core.Text)
		value.StyleFunc = func() core.Style { return core.Style{Color: tint(b.l.value)} }
		v.Children[len(v.Children)-1] = value
		return v
	}
	return core.Show{When: b.has(func(v *sysinfo.Vitals) bool { return v.Memory != nil && (v.Memory.Pressure != "" || known(v)) }), Then: func(*core.Scope) core.Node {
		return core.Show{When: b.has(known), Then: func(*core.Scope) core.Node {
			return levelRow(b.l, b.l.hues[KindMemory], b.m.PressureTitle(), b.say(func(v *sysinfo.Vitals) string {
				if !known(v) {
					return ""
				}
				return percent(*v.Memory.PressurePercent)
			}), func() []share {
				if v := b.st.latest(); v != nil && known(v) {
					return []share{{*v.Memory.PressurePercent / 100, tint(b.l.hues[KindMemory].main.line)}}
				}
				return nil
			})
		}, Else: named}
	}}
}

func (b board) memory() []section {
	size := func(read func(*sysinfo.MemoryStats) uint64) func() string {
		return b.say(func(v *sysinfo.Vitals) string {
			if v.Memory == nil {
				return ""
			}
			return memorySize(read(v.Memory))
		})
	}
	swap := b.has(func(v *sysinfo.Vitals) bool { return v.Memory != nil && v.Memory.Swap != nil })
	c := b.l.hues[KindMemory]
	return []section{
		{title: b.m.Memory(), shown: b.has(hasMemory), body: []core.Node{
			history(c, "popover-memory-matrix", 64, func() []band { return memoryBands(b.st.samples.Get(), c) }), gap(6),
			b.pressureRow(), b.memoryRow(),
		}},
		{shown: b.has(hasMemory), body: []core.Node{
			row(b.l, c.main.line, b.m.AppsShort(), size(func(m *sysinfo.MemoryStats) uint64 { return m.App })),
			row(b.l, c.deep.line, b.m.MemoryWired(), size(func(m *sysinfo.MemoryStats) uint64 { return m.Wired })),
			row(b.l, c.pale.line, b.m.MemoryCompressed(), size(func(m *sysinfo.MemoryStats) uint64 { return m.Compressed })),
			row(b.l, b.l.rest, b.m.MemoryAvailable(), size(func(m *sysinfo.MemoryStats) uint64 { return m.Available })),
		}},
		b.leading(KindMemory),
		{title: b.m.MemorySwap(), shown: swap, body: []core.Node{
			row(b.l, 0, b.m.UsedTotal(), b.say(func(v *sysinfo.Vitals) string {
				if v.Memory == nil || v.Memory.Swap == nil {
					return ""
				}
				return memorySize(v.Memory.Swap.Used) + " / " + memorySize(v.Memory.Swap.Total)
			})),
			gap(2),
			level(c, 0, b.of(c.main.line, func(v *sysinfo.Vitals) float64 {
				if v.Memory == nil || v.Memory.Swap == nil || v.Memory.Swap.Total == 0 {
					return 0
				}
				return float64(v.Memory.Swap.Used) / float64(v.Memory.Swap.Total)
			})),
		}},
	}
}

// flows is the rates of both directions side by side.
func (b board) flows(k Kind, first, second string) core.Node {
	flow := func(sign string, first bool) core.Node {
		v := horizontal(4, label(sign, b.l.label), spacer(), figure(b.say(func(v *sysinfo.Vitals) string { return reading(k, flowRate(k, v, first)) }), b.l.value))
		v.Style.Height, v.Style.FlexGrow, v.Style.FlexBasis, v.Style.MinWidth = core.Pt(rowHeight), 1, core.Pt(0), core.Pt(0)
		return v
	}
	return horizontal(12, flow(second, false), flow(first, true))
}

func hasNetwork(v *sysinfo.Vitals) bool { return v.Network != nil }

func (b board) networkChart() []core.Node {
	return []core.Node{flowChart(b.l, b.st, KindNetwork, "popover-network-matrix", "↑", "↓", b.m.PeakShort()), gap(4), b.flows(KindNetwork, "↓", "↑")}
}

func (b board) network() []section {
	return []section{
		{title: b.m.Network(), shown: b.has(hasNetwork), body: b.networkChart()},
		b.leading(KindNetwork),
		{title: b.m.Interfaces(), shown: b.has(func(v *sysinfo.Vitals) bool { return len(busyInterfaces(v)) > 0 }), body: []core.Node{core.Dynamic(func(*core.Scope) core.Node {
			v := b.st.latest()
			if v == nil {
				return nil
			}
			var rows []core.Node
			for _, it := range busyInterfaces(v) {
				rows = append(rows, row(b.l, 0, it.Name, func() string {
					return "↑ " + formatRate(it.Rate.UploadPerSec) + "   ↓ " + formatRate(it.Rate.DownloadPerSec)
				}))
			}
			return core.View{Children: rows}
		})}},
	}
}

// busyInterfaces are the first few that move anything.
func busyInterfaces(v *sysinfo.Vitals) (list []sysinfo.Interface) {
	for _, it := range v.Interfaces {
		if r := it.Rate; r != nil && r.DownloadPerSec+r.UploadPerSec > 0 && len(list) < 3 {
			list = append(list, it)
		}
	}
	return list
}

func (b board) diskSpace(wide bool) core.Node {
	c := b.l.hues[KindDisk]
	used := b.of(c.main.line, func(v *sysinfo.Vitals) float64 {
		if v.Disk == nil {
			return 0
		}
		return health.DiskUsedPercent(*v.Disk) / 100
	})
	if !wide {
		return levelRow(b.l, c, b.m.SystemDisk(), b.say(func(v *sysinfo.Vitals) string {
			if v.Disk == nil {
				return ""
			}
			return percent(health.DiskUsedPercent(*v.Disk))
		}), used)
	}
	return core.View{Children: []core.Node{
		row(b.l, 0, b.m.SystemDisk(), b.say(func(v *sysinfo.Vitals) string {
			if v.Disk == nil {
				return ""
			}
			return b.m.DiskFreeUnit(diskSize(v.Disk.Free))
		})),
		gap(2), level(c, 0, used),
	}}
}

func hasDisk(v *sysinfo.Vitals) bool { return v.Disk != nil || v.DiskIO != nil }

func (b board) disk() []section {
	return []section{
		{title: b.m.Disk(), shown: b.has(hasDisk), body: []core.Node{b.diskSpace(true)}},
		{shown: b.has(func(v *sysinfo.Vitals) bool { return v.DiskIO != nil }), body: []core.Node{
			flowChart(b.l, b.st, KindDisk, "popover-disk-matrix", b.m.DiskWrite(), b.m.DiskRead(), b.m.PeakShort()), gap(4), b.flows(KindDisk, b.m.DiskRead(), b.m.DiskWrite()),
		}},
		b.leading(KindDisk),
	}
}

func (b board) graphics() []section {
	return []section{
		{titled: b.graphicsName, shown: b.has(func(v *sysinfo.Vitals) bool { return v.GPU != nil }), body: []core.Node{
			history(b.l.hues[KindGPU], "popover-gpu-matrix", 64, func() []band {
				return []band{{values: metricValues(b.st.samples.Get(), KindGPU, maxHistory), tone: b.l.hues[KindGPU].main}}
			}), gap(6),
			b.graphicsRow(b.m.Processor()),
		}},
		{shown: b.has(func(v *sysinfo.Vitals) bool { return len(graphicsFacts(b.cx, v)) > 0 }), body: []core.Node{b.facts(graphicsFacts)}},
	}
}

// fact is a reading that only some machines have.
type fact struct{ label, value string }

func (b board) facts(read func(*core.Scope, *sysinfo.Vitals) []fact) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		v := b.st.latest()
		if v == nil {
			return nil
		}
		var rows []core.Node
		for _, f := range read(cx, v) {
			rows = append(rows, row(b.l, 0, f.label, func() string { return f.value }))
		}
		return core.View{Children: rows}
	})
}

func graphicsFacts(cx *core.Scope, v *sysinfo.Vitals) (facts []fact) {
	g := v.GPU
	if g == nil {
		return nil
	}
	add := func(label, value string) { facts = append(facts, fact{label, value}) }
	bytes := func(label string, n uint64) {
		if n > 0 {
			add(label, memorySize(n))
		}
	}
	share := func(label string, n float64) {
		if n > 0 {
			add(label, percent(n))
		}
	}
	m := locales.For(cx)
	share(m.RendererUse(), g.RendererPercent)
	share(m.TilerUse(), g.TilerPercent)
	bytes(m.UsedGraphics(), g.MemoryInUse)
	bytes(m.AllocatedVideo(), g.MemoryAllocated)
	bytes(m.SharedVideo(), g.SharedMemory)
	if g.Device == nil || g.Device.Temperature == nil {
		if t, ok := v.GPUHeat(); ok {
			add(m.GraphicsHeat(), degrees(t))
		}
	}
	if d := g.Device; d != nil {
		if d.FreeVRAM != nil {
			add(m.FreeVideo(), memorySize(*d.FreeVRAM))
		}
		counter := func(name string, val *float64, unit string) {
			if val != nil {
				add(name, fmt.Sprintf("%.0f%s", *val, unit))
			}
		}
		counter(m.GraphicsHeat(), d.Temperature, "°")
		counter(m.GraphicsPower(), d.Power, " W")
		counter(m.CoreClock(), d.CoreMHz, " MHz")
		counter(m.VideoClock(), d.MemoryMHz, " MHz")
		counter(m.FanSpeed(), d.FanRPM, " rpm")
	}
	for _, e := range g.Engines[:min(len(g.Engines), 6)] {
		add(engmsg.For(cx, e.Name), percent(e.Percent))
	}
	return facts
}

// hottest is where a sensor's bar is full, in degrees.
const hottest = 110

func (b board) heatRow(name string, read func(*sysinfo.Vitals) (float64, bool)) core.Node {
	return levelRow(b.l, b.l.hues[KindTemperature], name, b.say(func(v *sysinfo.Vitals) string {
		if t, ok := read(v); ok {
			return degrees(t)
		}
		return ""
	}), b.of(b.l.hues[KindTemperature].main.line, func(v *sysinfo.Vitals) float64 { t, _ := read(v); return t / hottest }))
}

func (b board) temperature() []section {
	return []section{
		{title: b.m.Sensors(), shown: b.has(func(v *sysinfo.Vitals) bool { _, ok := v.Hottest(); return ok }), body: []core.Node{
			history(b.l.hues[KindTemperature], "popover-temperature-matrix", 64, func() []band {
				values := metricValues(b.st.samples.Get(), KindTemperature, maxHistory)
				for i := range values {
					values[i] *= 100. / hottest
				}
				return []band{{values: values, tone: b.l.hues[KindTemperature].main}}
			}),
			gap(6),
			core.Dynamic(func(*core.Scope) core.Node {
				v := b.st.latest()
				if v == nil {
					return nil
				}
				var rows []core.Node
				list := v.Temperatures()
				for _, s := range list[:min(12, len(list))] {
					rows = append(rows, b.heatRow(s.Name, func(*sysinfo.Vitals) (float64, bool) { return s.Celsius, true }))
				}
				return core.View{Children: rows}
			}),
		}},
	}
}

func hasBattery(v *sysinfo.Vitals) bool { return v.Battery != nil && v.Battery.Present }

func (b board) batteryLevel() []core.Node {
	state := func() string {
		if v := b.st.latest(); v != nil && v.Battery != nil {
			if s := health.BatteryStateText(healthmsg.For(b.cx), v.Battery.State); s != "" {
				return s
			}
		}
		return b.m.Battery()
	}
	name := label("", b.l.label)
	name.Content, name.ContentFunc = "", state
	head := horizontal(5, name, spacer(), figure(b.metric(KindBattery), b.l.value))
	head.Style.Height = core.Pt(rowHeight)
	left := func() string {
		if v := b.st.latest(); v != nil && v.Battery != nil {
			return health.BatteryTimeText(healthmsg.For(b.cx), v.Battery.State, v.Battery.MinutesRemaining)
		}
		return ""
	}
	return []core.Node{head, gap(2), level(b.l.hues[KindBattery], 0, func() []share {
		v := b.st.latest()
		if v == nil || !hasBattery(v) {
			return nil
		}
		tint := b.l.hues[KindBattery].main.line
		if health.BatteryLevel(*v.Battery) != health.LevelNormal {
			tint = b.l.danger
		}
		return []share{{v.Battery.Percent / 100, tint}}
	}), core.Show{When: func() bool { return left() != "" }, Then: func(*core.Scope) core.Node {
		t := figure(left, b.l.label)
		t.Style.Margin = core.Edges{Top: 3}
		return t
	}}}
}

func batteryFacts(cx *core.Scope, v *sysinfo.Vitals) (facts []fact) {
	b := v.Battery
	if b == nil {
		return nil
	}
	m := locales.For(cx)
	if b.HealthPercent != nil {
		facts = append(facts, fact{m.CapacityShort(), percent(*b.HealthPercent)})
	}
	if b.CycleCount != nil {
		facts = append(facts, fact{m.CyclesShort(), fmt.Sprint(*b.CycleCount)})
	}
	if b.PowerWatts != nil {
		facts = append(facts, fact{m.BatteryPower(), fmt.Sprintf("%.1f W", *b.PowerWatts)})
	}
	if b.SystemWatts != nil {
		facts = append(facts, fact{m.SystemPower(), fmt.Sprintf("%.1f W", *b.SystemWatts)})
	}
	return facts
}

func (b board) battery() []section {
	return []section{
		{title: b.m.Battery(), shown: b.has(hasBattery), body: b.batteryLevel()},
		{shown: b.has(func(v *sysinfo.Vitals) bool { return hasBattery(v) && len(batteryFacts(b.cx, v)) > 0 }), body: []core.Node{b.facts(batteryFacts)}},
	}
}

// leading is the section of the processes that use the most of k.
func (b board) leading(k Kind) section {
	s := section{title: b.m.Processes(), bleed: true}
	switch k {
	case KindCPU, KindMemory:
		s.shown = b.has(func(v *sysinfo.Vitals) bool { return scalar(k, v) >= 0 })
		s.body = []core.Node{leaderList(b.cx, b.st, b.l, func(cx *core.Scope) ([]leader, string, bool) { return leaders(cx, b.st, k) }, b.inspect)}
	default:
		s.body = []core.Node{trafficLeaders(b.cx, b.st, b.l, k == KindNetwork, b.inspect)}
	}
	return s
}

// detail is everything about one metric, and why there is nothing where the machine does not give it.
func (b board) detail(k Kind) []section {
	var list []section
	switch k {
	case KindCPU:
		list = b.cpu()
	case KindMemory:
		list = b.memory()
	case KindGPU:
		list = b.graphics()
	case KindDisk:
		list = b.disk()
	case KindNetwork:
		list = b.network()
	case KindTemperature:
		list = b.temperature()
	case KindBattery:
		list = b.battery()
	}
	name := indicatorInfo(b.cx, k).name
	missing := section{title: name, shown: func() bool { return !list[0].shown() }, body: []core.Node{kit.TextFunc(func() string {
		v := b.st.latest()
		switch {
		case v == nil:
			return b.m.Reading()
		case k == KindGPU && v.Skipped&sysinfo.WithGPU != 0:
			return b.m.ReadingGraphics()
		case k == KindBattery && v.Battery != nil:
			return b.m.BatteryMissing()
		}
		return b.m.MissingMetric(name)
	}, 12, kit.Regular, b.l.label)}}
	return append([]section{missing}, list...)
}

// overview is every metric in short. Each section tells the rest beside the panel, and goes to its page of the window.
func (b board) overview(open func(Kind), summary func() string) []section {
	more := func(k Kind, name string, check func(*sysinfo.Vitals) bool, body ...core.Node) section {
		return section{title: name, id: "summary-" + string(k), shown: b.has(check), body: body, press: func() { open(k) },
			spoke: func() string { return indicatorInfo(b.cx, k).name + " " + metricValue(k, b.st.latest()) },
			over: func(cx *core.Scope) core.Node {
				cx.Cleanup(b.st.request(k))
				return sheet(cx, b.l, nil, newBoard(cx, b.st, b.inspect).detail(k))
			}}
	}
	load := row(b.l, 0, b.m.LoadAverage(), b.say(func(v *sysinfo.Vitals) string {
		if !hasLoad(v) {
			return ""
		}
		return fmt.Sprintf("%.2f", v.CPU.Load.One)
	}))
	waiting := func(v *sysinfo.Vitals) bool { return v.Skipped&sysinfo.WithSensors != 0 }
	heat := func(name string, read func(*sysinfo.Vitals) (float64, bool), shown func(*sysinfo.Vitals) bool) core.Node {
		return core.Show{When: b.has(shown), Then: func(*core.Scope) core.Node { return b.heatRow(name, read) }}
	}
	known := func(read func(*sysinfo.Vitals) (float64, bool)) func(*sysinfo.Vitals) bool {
		return func(v *sysinfo.Vitals) bool { _, ok := read(v); return ok || waiting(v) }
	}
	cpuHeat, gpuHeat := known((*sysinfo.Vitals).CPUHeat), known((*sysinfo.Vitals).GPUHeat)
	list := []section{
		more(KindCPU, "CPU", hasCPU, b.processor(64), gap(4), b.busyRow(),
			core.Show{When: b.has(hasLoad), Then: func(*core.Scope) core.Node { return load }},
			row(b.l, 0, b.m.Uptime(), b.uptime())),
		more(KindGPU, "GPU", hasGraphics, b.graphicsRow(b.m.Processor())),
		more(KindTemperature, b.m.Sensors(), known((*sysinfo.Vitals).Hottest),
			heat("CPU", (*sysinfo.Vitals).CPUHeat, cpuHeat), heat("GPU", (*sysinfo.Vitals).GPUHeat, gpuHeat),
			heat(b.m.Hottest(), (*sysinfo.Vitals).Hottest, func(v *sysinfo.Vitals) bool { return !cpuHeat(v) && !gpuHeat(v) })),
		more(KindNetwork, b.m.Network(), hasNetwork, b.networkChart()...),
		more(KindDisk, b.m.Disk(), hasDisk, b.diskSpace(false), b.flows(KindDisk, b.m.DiskRead(), b.m.DiskWrite())),
		more(KindMemory, b.m.Memory(), hasMemory, b.pressureRow(), b.memoryRow()),
		more(KindBattery, b.m.Battery(), hasBattery, b.batteryLevel()...),
		{title: b.m.DashboardTitle(), shown: func() bool { return b.st.latest() == nil }, body: []core.Node{label(b.m.Reading(), b.l.label)}},
	}
	if summary != nil {
		caption := label("", b.l.label)
		caption.Content, caption.ContentFunc = "", summary
		list = append(list, section{id: "panel-cleanup", press: func() { open(KindOverview) }, spoke: func() string { return summary() + " " + b.m.CleanupLink() },
			body: []core.Node{horizontal(6, caption, spacer(), kit.Glyph{Name: "chevron-right", Size: 12, Color: b.l.label})}})
	}
	return list
}
