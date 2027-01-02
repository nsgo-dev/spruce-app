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

// processor is the history of the processor's use over what its parts are now.
func (b board) processor(height core.Points) []core.Node {
	share := func(read func(*sysinfo.CPUStats) float64) func() string {
		return b.say(func(v *sysinfo.Vitals) string {
			if v.CPU == nil {
				return ""
			}
			return percent(read(v.CPU))
		})
	}
	return []core.Node{
		history(b.st, "popover-cpu-matrix", height, func(samples []sysinfo.Vitals) []part { return cpuParts(samples, b.l) }), gap(4),
		pair(row(b.l, b.l.main, b.m.CpuUser(), share(func(c *sysinfo.CPUStats) float64 { return c.UserPercent })),
			row(b.l, b.l.second, b.m.CpuSystem(), share(func(c *sysinfo.CPUStats) float64 { return c.SystemPercent }))),
	}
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

// busy is the processor's use, in the warning colour once it stays nearly full.
func (b board) busy() core.Node {
	value := figure(b.metric(KindCPU), b.l.value)
	value.StyleFunc = func() core.Style {
		if strained(b.st.samples.Get()) {
			return core.Style{Color: b.l.warning}
		}
		return core.Style{Color: b.l.value}
	}
	return value
}

// used is the use of the graphics as a part of a ring.
func (b board) used() func() []share {
	return b.of(b.l.main, func(v *sysinfo.Vitals) float64 { return scalar(KindGPU, v) / 100 })
}

func (b board) cpu() []section {
	load := func(tint core.Color, read func(*sysinfo.LoadAverage) float64) core.Node {
		v := horizontal(5, dot(tint), figure(b.say(func(v *sysinfo.Vitals) string {
			if !hasLoad(v) {
				return ""
			}
			return fmt.Sprintf("%.2f", read(v.CPU.Load))
		}), b.l.value))
		v.Style.Height = core.Pt(rowHeight)
		return v
	}
	return []section{
		{title: "CPU", reading: b.busy(), shown: b.has(hasCPU), body: b.processor(64)},
		{id: "cpu-parts", shown: b.has(hasCores), over: b.cores, body: b.coreRings()},
		{shown: b.has(func(v *sysinfo.Vitals) bool { return hasCPU(v) && hasHeat(v) }), body: []core.Node{b.heatRow(b.m.CpuTemperature(), (*sysinfo.Vitals).CPUHeat)}},
		b.leading(KindCPU),
		{titled: b.graphicsName, shown: b.has(hasGraphics), body: []core.Node{dialRow(b.l, b.m.Processor(), b.metric(KindGPU), b.used())}},
		{title: b.m.LoadAverage(), shown: b.has(hasLoad), body: []core.Node{
			loadChart(b.l, b.st), gap(4),
			justified(load(b.l.main, func(a *sysinfo.LoadAverage) float64 { return a.One }), load(b.l.second, func(a *sysinfo.LoadAverage) float64 { return a.Five }), load(b.l.third, func(a *sysinfo.LoadAverage) float64 { return a.Fifteen })),
		}},
		{shown: func() bool {
			info := b.st.info.Get()
			return hasReading(b.st) && info != nil && !info.BootTime.IsZero()
		}, body: []core.Node{
			row(b.l, 0, b.m.Uptime(), b.uptime()),
		}},
	}
}

func justified(nodes ...core.Node) core.View {
	v := horizontal(0, nodes...)
	v.Style.JustifyContent = core.JustifySpaceBetween
	return v
}

func hasCores(v *sysinfo.Vitals) bool { return v.CPU != nil && len(v.CPU.PerCore) > 0 }

// coreKinds is how many efficiency cores there are, which the system numbers first, and performance cores; ok is false where it does not tell them apart.
func (b board) coreKinds(perCore []float64) (efficiency, performance int, ok bool) {
	if info := b.st.info.Get(); info != nil {
		efficiency, performance = info.EfficiencyCores, info.PerformanceCores
	}
	_, _, ok = coreGroupAverages(perCore, efficiency, performance)
	return efficiency, performance, ok
}

// coreAverage is the mean use of the cores of one kind.
func (b board) coreAverage(saving bool) func() string {
	return b.say(func(v *sysinfo.Vitals) string {
		if v.CPU == nil {
			return ""
		}
		efficiency, performance, _ := b.coreKinds(v.CPU.PerCore)
		e, p, ok := coreGroupAverages(v.CPU.PerCore, efficiency, performance)
		switch {
		case !ok:
			return ""
		case saving:
			return percent(e)
		}
		return percent(p)
	})
}

// coreRings shows the use of every logical core as it is now, up to twelve in a line.
func (b board) coreRings() []core.Node {
	const most = 12
	count := core.NewMemo(b.cx, func() int {
		if v := b.st.latest(); v != nil && v.CPU != nil {
			return len(v.CPU.PerCore)
		}
		return 0
	})
	known := func() bool {
		v := b.st.latest()
		if v == nil || v.CPU == nil {
			return false
		}
		_, _, ok := b.coreKinds(v.CPU.PerCore)
		return ok
	}
	rings := core.Dynamic(func(*core.Scope) core.Node {
		lines := (count.Get() + most - 1) / most
		if lines == 0 {
			return nil
		}
		inLine := (count.Get() + lines - 1) / lines
		return canvas("core-rings", core.Points(lines)*(coreSize+5)-5, func(d *core.Drawing, w, _ float32) {
			v := b.st.latest()
			if v == nil || v.CPU == nil {
				return
			}
			efficiency, _, ok := b.coreKinds(v.CPU.PerCore)
			step := float32(coreSize + 8)
			if inLine > 1 {
				step = min(step, (w-float32(coreSize))/float32(inLine-1))
			}
			for i, n := range v.CPU.PerCore {
				tint := b.l.main
				if ok && i < efficiency {
					tint = b.l.second
				}
				drawRing(d, step*float32(i%inLine), float32(i/inLine)*float32(coreSize+5), float32(coreSize), 3.5, []share{{n / 100, tint}}, b.l.rest)
			}
		})
	})
	return []core.Node{rings, core.Show{When: known, Then: func(*core.Scope) core.Node {
		return core.View{Children: []core.Node{gap(5), row(b.l, b.l.second, b.m.EfficiencyShort(), b.coreAverage(true)), row(b.l, b.l.main, b.m.PerformanceShort(), b.coreAverage(false))}}
	}}}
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
		height = 30
	}
	grid := func(from, to int, tint core.Color) []core.Node {
		var rows []core.Node
		for i := from; i < to; i += columns {
			line := horizontal(10)
			for j := i; j < i+columns; j++ {
				if j >= to {
					line.Children = append(line.Children, spacerCell())
					continue
				}
				chart := canvas(fmt.Sprintf("core-%d", j), height, func(d *core.Drawing, w, h float32) {
					d.SetFillColor(b.l.rest).FillRect(0, h-1, w, 1)
					samples := b.st.samples.Get()
					bars(d, samples, []part{{values: coreValues(samples, j), tint: tint}}, w, h-1, h-1, 3, barsSpan)
				})
				chart.Style.FlexGrow, chart.Style.FlexBasis, chart.Style.MinWidth = 1, core.Pt(0), core.Pt(0)
				line.Children = append(line.Children, chart)
			}
			if i > from {
				rows = append(rows, gap(8))
			}
			rows = append(rows, line)
		}
		return rows
	}
	efficiency, _, ok := b.coreKinds(v.CPU.PerCore)
	if !ok {
		return sheet(cx, b.l, nil, []section{{title: b.m.Cores(), body: grid(0, count, b.l.main)}})
	}
	return sheet(cx, b.l, nil, []section{
		{title: b.m.EfficiencyShort(), reading: figure(b.coreAverage(true), b.l.value), body: grid(0, efficiency, b.l.second)},
		{title: b.m.PerformanceShort(), reading: figure(b.coreAverage(false), b.l.value), body: grid(efficiency, count, b.l.main)},
	})
}

func spacerCell() core.Node {
	return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}}
}

func hasMemory(v *sysinfo.Vitals) bool { return v.Memory != nil && v.Memory.Total > 0 }

// memoryDials are the pressure, where the system tells it, and what the parts of the memory hold.
func (b board) memoryDials(size, line core.Points) core.Node {
	known := func(v *sysinfo.Vitals) bool { return v.Memory != nil && v.Memory.PressurePercent != nil }
	tint := func() core.Color {
		if v := b.st.latest(); v != nil && v.Memory != nil {
			switch health.PressureLevel(v.Memory.Pressure) {
			case health.LevelWarning:
				return b.l.warning
			case health.LevelCritical:
				return b.l.second
			}
		}
		return b.l.main
	}
	// Where there is no figure the ring is full, in the colour of the state that it names.
	pressure := dial(b.l, size, line, b.m.PressureTitle(), b.say(func(v *sysinfo.Vitals) string {
		switch {
		case known(v):
			return percent(*v.Memory.PressurePercent)
		case v.Memory == nil:
			return ""
		}
		return health.PressureText(healthmsg.For(b.cx), v.Memory.Pressure)
	}), true, func() []share {
		v := b.st.latest()
		switch {
		case v == nil:
			return nil
		case known(v):
			return []share{{*v.Memory.PressurePercent / 100, tint()}}
		}
		return []share{{1, tint()}}
	})
	parts := dial(b.l, size, line, b.m.Memory(), b.metric(KindMemory), true, func() []share {
		v := b.st.latest()
		if v == nil || !hasMemory(v) {
			return nil
		}
		m, total := v.Memory, float64(v.Memory.Total)
		if m.App+m.Wired+m.Compressed == 0 {
			return []share{{float64(m.Used) / total, b.l.main}}
		}
		return []share{{float64(m.App) / total, b.l.main}, {float64(m.Wired) / total, b.l.second}, {float64(m.Compressed) / total, b.l.third}}
	})
	return dials(core.Show{When: b.has(func(v *sysinfo.Vitals) bool { return v.Memory != nil && (v.Memory.Pressure != "" || known(v)) }), Then: func(*core.Scope) core.Node { return pressure }}, parts)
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
	return []section{
		{title: b.m.Memory(), shown: b.has(hasMemory), body: []core.Node{b.memoryDials(100, 7)}},
		{shown: b.has(hasMemory), body: []core.Node{
			row(b.l, b.l.main, b.m.AppsShort(), size(func(m *sysinfo.MemoryStats) uint64 { return m.App })),
			row(b.l, b.l.second, b.m.MemoryWired(), size(func(m *sysinfo.MemoryStats) uint64 { return m.Wired })),
			row(b.l, b.l.third, b.m.MemoryCompressed(), size(func(m *sysinfo.MemoryStats) uint64 { return m.Compressed })),
			row(b.l, b.l.rest, b.m.MemoryAvailable(), size(func(m *sysinfo.MemoryStats) uint64 { return m.Available })),
			gap(8), history(b.st, "popover-memory-matrix", 48, func(samples []sysinfo.Vitals) []part { return memoryParts(samples, b.l) }),
		}},
		b.leading(KindMemory),
		{title: b.m.MemorySwap(), shown: swap, body: []core.Node{
			dialRow(b.l, b.m.UsedTotal(), b.say(func(v *sysinfo.Vitals) string {
				if v.Memory == nil || v.Memory.Swap == nil {
					return ""
				}
				return memorySize(v.Memory.Swap.Used) + " / " + memorySize(v.Memory.Swap.Total)
			}), b.of(b.l.main, func(v *sysinfo.Vitals) float64 {
				if v.Memory == nil || v.Memory.Swap == nil || v.Memory.Swap.Total == 0 {
					return 0
				}
				return float64(v.Memory.Swap.Used) / float64(v.Memory.Swap.Total)
			})),
		}},
	}
}

// flows is the rates of both directions side by side, what goes out first.
func (b board) flows(k Kind, in, out string) core.Node {
	flow := func(tint core.Color, name string, first bool) core.View {
		return row(b.l, tint, name, b.say(func(v *sysinfo.Vitals) string { return reading(k, flowRate(k, v, first)) }))
	}
	return pair(flow(b.l.second, out, false), flow(b.l.main, in, true))
}

func hasNetwork(v *sysinfo.Vitals) bool { return v.Network != nil }

func (b board) networkChart() []core.Node {
	return []core.Node{flowChart(b.l, b.st, KindNetwork, "popover-network-matrix", "↑", "↓", b.m.PeakShort()), b.flows(KindNetwork, "↓", "↑")}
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

// diskSpace is the use of the system disk, or with free what is left of it.
func (b board) diskSpace(free bool) core.Node {
	return dialRow(b.l, b.m.SystemDisk(), b.say(func(v *sysinfo.Vitals) string {
		switch {
		case v.Disk == nil:
			return ""
		case free:
			return b.m.DiskFreeUnit(diskSize(v.Disk.Free))
		}
		return percent(health.DiskUsedPercent(*v.Disk))
	}), b.of(b.l.main, func(v *sysinfo.Vitals) float64 {
		if v.Disk == nil {
			return 0
		}
		return health.DiskUsedPercent(*v.Disk) / 100
	}))
}

func hasDisk(v *sysinfo.Vitals) bool { return v.Disk != nil || v.DiskIO != nil }

func (b board) disk() []section {
	return []section{
		{title: b.m.Disk(), shown: b.has(hasDisk), body: []core.Node{b.diskSpace(true)}},
		{shown: b.has(func(v *sysinfo.Vitals) bool { return v.DiskIO != nil }), body: []core.Node{
			flowChart(b.l, b.st, KindDisk, "popover-disk-matrix", b.m.DiskWrite(), b.m.DiskRead(), b.m.PeakShort()), b.flows(KindDisk, b.m.DiskRead(), b.m.DiskWrite()),
		}},
		b.leading(KindDisk),
	}
}

func (b board) graphics() []section {
	return []section{
		{titled: b.graphicsName, shown: b.has(func(v *sysinfo.Vitals) bool { return v.GPU != nil }), body: []core.Node{
			dials(dial(b.l, 84, 3, b.m.Processor(), b.metric(KindGPU), true, b.used()),
				core.Show{When: b.has(func(v *sysinfo.Vitals) bool { _, ok := v.GPUHeat(); return ok }), Then: func(*core.Scope) core.Node {
					return b.heatDial(84, b.m.Temperature(), true, (*sysinfo.Vitals).GPUHeat)
				}}),
			gap(8), history(b.st, "popover-gpu-matrix", 64, func(samples []sysinfo.Vitals) []part {
				return []part{{values: metricValues(samples, KindGPU, maxHistory), tint: b.l.main}}
			}),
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

// hottest is where a sensor's ring is full, in degrees.
const hottest = 110

func heatText(read func(*sysinfo.Vitals) (float64, bool)) func(*sysinfo.Vitals) string {
	return func(v *sysinfo.Vitals) string {
		if t, ok := read(v); ok {
			return degrees(t)
		}
		return ""
	}
}

func (b board) heat(read func(*sysinfo.Vitals) (float64, bool)) func() []share {
	return b.of(b.l.main, func(v *sysinfo.Vitals) float64 { t, _ := read(v); return t / hottest })
}

func (b board) heatRow(name string, read func(*sysinfo.Vitals) (float64, bool)) core.Node {
	return dialRow(b.l, name, b.say(heatText(read)), b.heat(read))
}

func (b board) heatDial(size core.Points, name string, large bool, read func(*sysinfo.Vitals) (float64, bool)) core.Node {
	return dial(b.l, size, 3, name, b.say(heatText(read)), large, b.heat(read))
}

// heatDials are the processor's temperature and the graphics', or the highest where there is neither.
func (b board) heatDials(size core.Points) []core.Node {
	// The sensors come with a later sample, and the place of both is kept.
	known := func(read func(*sysinfo.Vitals) (float64, bool)) func(*sysinfo.Vitals) bool {
		return func(v *sysinfo.Vitals) bool { _, ok := read(v); return ok || v.Skipped&sysinfo.WithSensors != 0 }
	}
	one := func(name string, read func(*sysinfo.Vitals) (float64, bool), shown func(*sysinfo.Vitals) bool) core.Node {
		return core.Show{When: b.has(shown), Then: func(*core.Scope) core.Node { return b.heatDial(size, name, false, read) }}
	}
	cpu, gpu := known((*sysinfo.Vitals).CPUHeat), known((*sysinfo.Vitals).GPUHeat)
	return []core.Node{one("CPU", (*sysinfo.Vitals).CPUHeat, cpu), one("GPU", (*sysinfo.Vitals).GPUHeat, gpu),
		one(b.m.Hottest(), (*sysinfo.Vitals).Hottest, func(v *sysinfo.Vitals) bool { _, ok := v.Hottest(); return ok && !cpu(v) && !gpu(v) })}
}

func (b board) temperature() []section {
	measured := b.has(func(v *sysinfo.Vitals) bool { _, ok := v.Hottest(); return ok })
	return []section{
		{title: b.m.Sensors(), shown: measured, body: []core.Node{dials(b.heatDials(78)...), gap(8),
			history(b.st, "popover-temperature-matrix", 48, func(samples []sysinfo.Vitals) []part {
				values := metricValues(samples, KindTemperature, maxHistory)
				for i := range values {
					values[i] *= 100. / hottest
				}
				return []part{{values: values, tint: b.l.main}}
			}),
		}},
		{title: b.m.Temperature(), shown: measured, body: []core.Node{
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

// charge is the battery's charge as a part of a ring, in the warning colour when it is low.
func (b board) charge() []share {
	v := b.st.latest()
	if v == nil || !hasBattery(v) {
		return nil
	}
	tint := b.l.main
	if health.BatteryLevel(*v.Battery) != health.LevelNormal {
		tint = b.l.warning
	}
	return []share{{v.Battery.Percent / 100, tint}}
}

// batteryState says what the battery does and for how long, with its charge in the short form.
func (b board) batteryState(short bool) []core.Node {
	state := func() string {
		if v := b.st.latest(); v != nil && v.Battery != nil {
			if s := health.BatteryStateText(healthmsg.For(b.cx), v.Battery.State); s != "" {
				return s
			}
		}
		return b.m.Battery()
	}
	left := func() string {
		if v := b.st.latest(); v != nil && v.Battery != nil {
			return health.BatteryTimeText(healthmsg.For(b.cx), v.Battery.State, v.Battery.MinutesRemaining)
		}
		return ""
	}
	name := label("", b.l.label)
	name.Content, name.ContentFunc = "", state
	head := horizontal(6, name)
	if short {
		head.Children = append(head.Children, spacer(), figure(b.metric(KindBattery), b.l.value), ring(b.l, dialSize, 2.5, b.charge))
	}
	head.Style.Height = core.Pt(rowHeight)
	return []core.Node{head, core.Show{When: func() bool { return left() != "" }, Then: func(*core.Scope) core.Node {
		t := label("", b.l.label)
		t.Content, t.ContentFunc = "", left
		return t
	}}}
}

func hasHealth(v *sysinfo.Vitals) bool { return hasBattery(v) && v.Battery.HealthPercent != nil }

func batteryFacts(cx *core.Scope, v *sysinfo.Vitals) (facts []fact) {
	b := v.Battery
	if b == nil {
		return nil
	}
	m := locales.For(cx)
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
		{title: b.m.Battery(), shown: b.has(hasBattery), body: append([]core.Node{dials(
			dial(b.l, 100, 7, b.m.Battery(), b.metric(KindBattery), true, b.charge),
			core.Show{When: b.has(hasHealth), Then: func(*core.Scope) core.Node {
				return dial(b.l, 100, 7, b.m.CapacityShort(), b.say(func(v *sysinfo.Vitals) string {
					if !hasHealth(v) {
						return ""
					}
					return percent(*v.Battery.HealthPercent)
				}), true, b.of(b.l.second, func(v *sysinfo.Vitals) float64 {
					if !hasHealth(v) {
						return 0
					}
					return *v.Battery.HealthPercent / 100
				}))
			}}), gap(4)}, b.batteryState(false)...)},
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
	processor := more(KindCPU, "CPU", hasCPU, append(b.processor(48),
		core.Show{When: b.has(hasLoad), Then: func(*core.Scope) core.Node { return load }},
		row(b.l, 0, b.m.Uptime(), b.uptime()))...)
	processor.reading = b.busy()
	// The rings name themselves, so the two sections need no titles and share a line.
	graphics := more(KindGPU, "", hasGraphics, dial(b.l, 62, 3, "GPU", b.metric(KindGPU), false, b.used()))
	sensors := more(KindTemperature, "", func(v *sysinfo.Vitals) bool { _, ok := v.Hottest(); return ok || waiting(v) }, horizontal(besideGap, b.heatDials(62)...))
	graphics.beside = &sensors
	list := []section{
		processor, graphics,
		more(KindMemory, b.m.Memory(), hasMemory, b.memoryDials(84, 6)),
		more(KindNetwork, b.m.Network(), hasNetwork, b.networkChart()...),
		more(KindDisk, b.m.Disk(), hasDisk, b.diskSpace(false), b.flows(KindDisk, b.m.DiskRead(), b.m.DiskWrite())),
		more(KindBattery, b.m.Battery(), hasBattery, b.batteryState(true)...),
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
