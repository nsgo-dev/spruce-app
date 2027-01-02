package health

import (
	"cmp"
	"fmt"
	"math"
	"runtime"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

func watchErrorBanner(s *State) core.Node {
	return core.Show{When: s.Failed.Get, Then: func(cx *core.Scope) core.Node {
		return core.View{Role: core.RoleAlert, LiveRegion: core.LiveRegionPolite, TestID: "watch-error",
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 16},
			Children: []core.Node{
				kit.Text(locales.For(cx).WatchError(), kit.FontBody, kit.Regular, kit.PaletteOf(cx).Warning),
				kit.Button{Text: locales.For(cx).Retry(), Variant: kit.ButtonGhost, TestID: "watch-retry", OnPress: s.Retry},
			}}
	}}
}

// Each column needs space for an app's name, its bar and a column of figures.
func tablePair(tables ...core.Node) core.Node {
	return core.View{Style: core.Style{Display: core.DisplayGrid, GridTemplateColumns: "repeat(auto-fit, minmax(316px, 1fr))", Gap: 14}, Children: tables}
}

// usageLead is a chart's newest figure under head, with the average and the peak of what the chart shows.
func usageLead(cx *core.Scope, plot historyPlot, p kit.Palette, head core.Node, level func() kit.Level, format func(float64) string) core.Node {
	chart := plot.chart
	return reading(p, head, level, func() string {
		c := chart()
		if len(c.X) > 0 {
			v := c.Y[0][len(c.X)-1]
			if !math.IsNaN(v) && !math.IsInf(v, 0) {
				return format(v)
			}
		}
		return "—"
	}, func() string {
		c := chart()
		if len(c.X) == 0 {
			return locales.For(cx).WaitingSample()
		}
		var peak, sum float64
		var count int
		for i, x := range c.X {
			n := c.Y[0][i]
			if c.X[len(c.X)-1]-x <= float64(plot.seconds()) && !math.IsNaN(n) && !math.IsInf(n, 0) {
				sum += n
				peak = max(peak, n)
				count++
			}
		}
		if count == 0 {
			return locales.For(cx).NoData()
		}
		return locales.For(cx).AveragePeak(format(sum/float64(count)), format(peak))
	})
}

func CPUPage(cx *core.Scope) core.Node {
	s, heat := NewState(cx, DepsKey.Use(cx).Sysinfo), core.NewSignal(cx, false)
	return translated(func(cx *core.Scope) core.Node { return cpuPage(cx, s, heat) })
}

// cpuPage shows the CPU's use over time, or its temperature while showHeat is set and the system tells it.
func cpuPage(cx *core.Scope, s *State, showHeat *core.Signal[bool]) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	c := hardwareCards(cx, s)
	heat := heatChart(cx, s)
	hasHeat := core.NewMemo(cx, func() bool { _, ok := s.Latest().CPUHeat(); return ok })
	hot := core.NewMemo(cx, func() bool { return showHeat.Get() && hasHeat.Get() })
	chart := func() Chart {
		if hot.Get() {
			return heat.Get()
		}
		return c.cpu.Get()
	}
	head := core.Show{When: hasHeat.Get, Then: func(*core.Scope) core.Node {
		return kit.Segmented[bool]{Label: m.ProcessorUse() + " / " + m.CpuTemperature(), TestID: "cpu-shows", Value: hot.Get, OnChange: showHeat.Set,
			Options: []kit.Option[bool]{{Value: false, Label: m.UsageShort(), TestID: "cpu-shows-usage"}, {Value: true, Label: m.HeatShort(), TestID: "cpu-shows-heat"}}}
	}, Else: func(*core.Scope) core.Node { return leadLabel(p, m.ProcessorUse()) }}
	level := func() kit.Level {
		if hot.Get() {
			return kit.LevelNormal
		}
		return s.level(nav.CPU)()
	}
	lead := usageLead(cx, historyPlot{state: s, chart: chart}, p, head, level, func(v float64) string {
		if hot.Get() {
			return FormatHeat(v)
		}
		return FormatPercent(v)
	})
	plot := core.Dynamic(func(*core.Scope) core.Node {
		unit := percentPlot
		if hot.Get() {
			unit = temperaturePlot
		}
		return historyPlot{state: s, id: "cpu-page-chart", chart: chart, unit: unit}
	})
	stats := core.Dynamic(func(*core.Scope) core.Node {
		v := s.Latest()
		if v == nil || v.CPU == nil {
			return nil
		}
		cpu := v.CPU
		items := []fact{{name: m.CpuUserLabel(), value: FormatPercent(cpu.UserPercent)}, {name: m.CpuSystemLabel(), value: FormatPercent(cpu.SystemPercent)}}
		// The other of the two the chart can show.
		if hot.Get() {
			items = append(items, fact{name: m.ProcessorUse(), value: FormatPercent(cpu.Percent)})
		} else if temp, ok := v.CPUHeat(); ok {
			items = append(items, fact{name: m.HeatShort(), value: FormatHeat(temp)})
		}
		if cpu.Load != nil {
			items = append(items, fact{name: m.LoadShort(), value: FormatLoad(*cpu.Load)})
		}
		var work []fact
		if n := v.Counts; n != nil {
			work = append(work, fact{name: m.Processes(), value: count(cx, n.Processes)})
			if n.Threads > 0 {
				work = append(work, fact{name: m.ColumnThreads(), value: count(cx, n.Threads)})
			}
			if booted(c.info().BootTime) {
				work = append(work, fact{name: m.SystemUptime(), value: UptimeText(m, c.info(), v)})
			}
		}
		return factRows(p, items, work)
	})
	top := appRanking(cx, s, "cpu-page-top", m.TopCPU(), pageRanks, colCPU, colCPU, colMemory)
	top.Bar = wideBar
	top.More = pageLink(cx, m.DashboardAllProcesses(), "cpu-page-processes", func(n *nav.Navigator) { n.GoApp("", "") })
	return kit.Page{TestID: "cpu-page", ScrollKey: nav.CPU, Header: hardwareHeader(cx, nav.CPU, s, func() string { return CPUFoot(m, c.info()) }, nil), Children: []core.Node{
		cpuAlert(), watchErrorBanner(s), chartCard(cx, plot, lead, stats), coreDetails(cx, c), top,
	}}
}

// pageRanks is how many apps the ranking of a page about one kind of hardware lists.
const pageRanks = 8

// wideBar is the width of the bars in a ranking as wide as the page.
const wideBar core.Points = 180

// pageLink is the link under a list to the page that shows all of it.
func pageLink(cx *core.Scope, text, testID string, open func(*nav.Navigator)) core.Node {
	return kit.Link{Start: true, Text: always(text), TestID: testID, OnPress: func() {
		if n := nav.Use(cx); n != nil {
			open(n)
		}
	}}
}

// heatChart is the CPU's temperature over time.
func heatChart(cx *core.Scope, s *State) *core.Memo[Chart] {
	return core.NewMemoFunc(cx, func() Chart {
		return PointChart(s.Points(), func(p sysinfo.Point) (float64, bool) { return p.CPUCelsius, p.HasCPUHeat })
	}, nil)
}

func capacity(n uint64) string { return FormatBytes(float64(n)) }

func MemoryPage(cx *core.Scope) core.Node {
	s := newState(cx, DepsKey.Use(cx).Sysinfo, noSensors)
	return translated(func(cx *core.Scope) core.Node { return memoryPage(cx, s) })
}
func memoryPage(cx *core.Scope, s *State) core.Node {
	p := kit.PaletteOf(cx)
	c := hardwareCards(cx, s)
	lead := mainReading(p, locales.For(cx).MemoryUse(), s.level(nav.Memory), func() string {
		if m := c.memoryStats(); m.Total > 0 {
			return FormatPercent(m.Percent)
		}
		return "—"
	}, func() string {
		if m := c.memoryStats(); m.Total > 0 {
			return locales.For(cx).UsedSize(FormatMemory(m.Used))
		}
		return locales.For(cx).WaitingSample()
	})
	stats := core.Dynamic(func(*core.Scope) core.Node {
		m := c.memoryStats()
		if m.Total == 0 {
			return nil
		}
		items := []fact{{name: locales.For(cx).MemoryTotal(), value: FormatMemory(m.Total)}, {name: locales.For(cx).FreeShort(), value: FormatMemory(m.Available)}}
		if m.Swap != nil {
			items = append(items, fact{name: SwapLabel(locales.For(cx), runtime.GOOS), value: FormatMemory(m.Swap.Used)})
		}
		if m.StallPercent != nil {
			items = append(items, fact{name: locales.For(cx).StallRatio(), value: fmt.Sprintf("%.2f%%", *m.StallPercent)})
		} else if m.Pressure != "" {
			text := PressureText(locales.For(cx), m.Pressure)
			if m.PressurePercent != nil {
				text += " " + FormatPercent(*m.PressurePercent)
			}
			items = append(items, fact{name: locales.For(cx).MemoryPressure(), value: text})
		}
		if m.PageInsPerSec != nil && m.PageOutsPerSec != nil {
			pages := func(n float64) string {
				return locales.For(cx).PerSecond(cmp.Or(count(cx, int(math.Round(n))), "0"))
			}
			items = append(items, fact{name: locales.For(cx).PageIns(), value: pages(*m.PageInsPerSec)}, fact{name: locales.For(cx).PageOuts(), value: pages(*m.PageOutsPerSec)})
		}
		nodes := []core.Node{factRows(p, items)}
		if runtime.GOOS == "darwin" && (m.App > 0 || m.Compressed > 0 || m.Wired > 0) {
			kinds := []memoryKind{{locales.For(cx).AppsShort(), m.App, p.ChartMemory}, {locales.For(cx).WiredShort(), m.Wired, p.ChartCPU}, {locales.For(cx).CompressedShort(), m.Compressed, p.ChartNetDown}, {locales.For(cx).CacheShort(), m.Cached, p.TextMuted}}
			nodes = append(nodes, memoryBar(p, m.Total, kinds))
			row := make([]fact, len(kinds))
			for i, k := range kinds {
				row[i] = fact{name: k.name, value: FormatMemory(k.bytes), color: k.color}
			}
			nodes = append(nodes, facts(p, row...))
		} else if runtime.GOOS == "linux" && m.Cached > 0 {
			nodes = append(nodes, metricLine(p, locales.For(cx).CacheShort(), FormatMemory(m.Cached)))
		}
		return core.View{Style: core.Style{Gap: 14}, Children: nodes}
	})
	chart := chartCard(cx, historyPlot{state: s, id: "memory-page-chart", chart: c.memory.Get, unit: percentPlot}, lead, stats)
	top := appRanking(cx, s, "memory-page-top", locales.For(cx).TopMemory(), pageRanks, colMemory, colMemory, colCPU)
	top.Bar = wideBar
	top.More = pageLink(cx, locales.For(cx).DashboardAllProcesses(), "memory-page-processes", func(n *nav.Navigator) { n.GoApp("", string(colMemory)) })
	return kit.Page{TestID: "memory-page", ScrollKey: nav.Memory, Header: hardwareHeader(cx, nav.Memory, s, nil, nil), Children: []core.Node{
		watchErrorBanner(s), chart, top,
	}}
}

// memoryKind is what a part of the memory is used for, in the color the bar has for it.
type memoryKind struct {
	name  string
	bytes uint64
	color core.Color
}

// memoryBar parts the whole memory by its kinds; what is left of the track is free. The facts under it give the figures and name the colors.
func memoryBar(p kit.Palette, total uint64, kinds []memoryKind) core.Node {
	bar := core.View{TestID: "memory-page-meter", Style: core.Style{Direction: core.Row, Gap: 1, Height: core.Pt(8), CornerRadius: 4, Overflow: core.Hidden, Background: p.MeterTrack}}
	for _, k := range kinds {
		share := float32(min(1, float64(k.bytes)/float64(total)) * 100)
		bar.Children = append(bar.Children, core.View{Style: core.Style{Width: core.Pct(share), Height: core.Pt(8), Background: k.color}})
	}
	return bar
}

func GPUPage(cx *core.Scope) core.Node {
	s := newState(cx, DepsKey.Use(cx).Sysinfo, sysinfo.WithGPU|sysinfo.WithSensors)
	return translated(func(cx *core.Scope) core.Node { return gpuPage(cx, s) })
}
func gpuPage(cx *core.Scope, s *State) core.Node {
	p := kit.PaletteOf(cx)
	chart := core.NewMemoFunc(cx, func() Chart {
		return PointChart(s.Points(), func(p sysinfo.Point) (float64, bool) { return p.GPUPercent, p.HasGPU })
	}, nil)
	model := func() string {
		v := s.Latest()
		if v == nil || v.GPU == nil {
			return ""
		}
		if n := v.GPU.Cores; n > 0 {
			return v.GPU.Model + " · " + locales.For(cx).CoresPhysical(n)
		}
		return v.GPU.Model
	}
	stats := core.Dynamic(func(*core.Scope) core.Node {
		v := s.Latest()
		if v == nil || v.GPU == nil {
			return nil
		}
		g := v.GPU
		var items []fact
		if g.MemoryInUse > 0 {
			items = append(items, fact{name: locales.For(cx).UsedVideo(), value: FormatMemory(g.MemoryInUse)})
		}
		if d := g.Device; d != nil && d.FreeVRAM != nil {
			items = append(items, fact{name: locales.For(cx).FreeVideo(), value: FormatMemory(*d.FreeVRAM)})
		}
		if g.SharedMemory > 0 {
			items = append(items, fact{name: locales.For(cx).GpuMemoryShared(), value: FormatMemory(g.SharedMemory)})
		}
		if g.MemoryAllocated > 0 {
			label := locales.For(cx).GpuMemoryAllocated()
			if runtime.GOOS == "linux" {
				label = locales.For(cx).GpuMemoryTotal()
			}
			items = append(items, fact{name: label, value: FormatMemory(g.MemoryAllocated)})
		}
		if g.Device == nil || g.Device.Temperature == nil {
			if t, ok := v.GPUHeat(); ok {
				items = append(items, fact{name: locales.For(cx).HeatShort(), value: FormatHeat(t)})
			}
		}
		if len(items) == 0 {
			return nil
		}
		return facts(p, items...)
	})
	available := core.NewMemo(cx, func() int {
		v := s.Latest()
		if v == nil || v.Skipped&sysinfo.WithGPU != 0 {
			return 0
		}
		if v.GPU == nil {
			return 1
		}
		return 2
	})
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		if available.Get() != 2 {
			msg := locales.For(cx).ReadingGraphics()
			if available.Get() == 1 {
				msg = locales.For(cx).MissingGraphics()
			}
			return hardwareNotice(p, "gpu", msg)
		}
		plot := historyPlot{state: s, id: "gpu-page-chart", chart: chart.Get, unit: percentPlot}
		return chartCard(cx, plot, usageLead(cx, plot, p, leadLabel(p, locales.For(cx).GraphicsUse()), s.level(nav.GPU), FormatPercent), stats)
	})
	engines := core.Dynamic(func(*core.Scope) core.Node {
		v := s.Latest()
		if v == nil || v.GPU == nil {
			return nil
		}
		g := v.GPU
		var nodes []core.Node
		add := func(name string, value float64) {
			nodes = append(nodes, gaugeRow(p, name, "engine-"+name, value, FormatPercent(value)))
		}
		for _, e := range g.Engines {
			add(engmsg.For(cx, e.Name), e.Percent)
		}
		if len(g.Engines) == 0 && g.RendererPercent > 0 {
			add(locales.For(cx).RendererUse(), g.RendererPercent)
		}
		if len(g.Engines) == 0 && g.TilerPercent > 0 {
			add(locales.For(cx).TilerUse(), g.TilerPercent)
		}
		if len(nodes) == 0 {
			return nil
		}
		return gaugeCard(p, locales.For(cx).EngineUsage(), "gpu-engines", nodes)
	})
	return kit.Page{TestID: "gpu-page", ScrollKey: nav.GPU, Header: hardwareHeader(cx, nav.GPU, s, model, nil), Children: []core.Node{watchErrorBanner(s), body, gpuTelemetry(cx, s), engines}}
}

// Keep temperature and power on independent axes. Missing counters stay
// absent even on two cards from the same driver family.
func gpuTelemetry(cx *core.Scope, s *State) core.Node {
	p := kit.PaletteOf(cx)
	device := func() *sysinfo.GPUDevice {
		if v := s.Latest(); v != nil && v.GPU != nil {
			return v.GPU.Device
		}
		return nil
	}
	plot := func(title, id string, unit plotUnit, past func(sysinfo.Point) (float64, bool), read func(*sysinfo.GPUDevice) *float64, suffix string) core.Node {
		data := core.NewMemoFunc(cx, func() Chart { return PointChart(s.Points(), past) }, nil)
		value := func() string {
			if d := device(); d != nil {
				if n := read(d); n != nil {
					return fmt.Sprintf("%.0f %s", *n, suffix)
				}
			}
			return "—"
		}
		return core.Show{When: func() bool { d := device(); return d != nil && read(d) != nil }, Then: func(*core.Scope) core.Node {
			top := line(flexible(kit.Text(title, 14, kit.Semibold, p.TextSecondary)), kit.Tabular(kit.TextFunc(value, 22, kit.Semibold, p.Text)))
			return kit.Card{Padding: core.Symmetric(15, 20), Gap: 11, Children: []core.Node{top, historyPlot{state: s, id: id, chart: data.Get, unit: unit}}}
		}}
	}
	thermal := plot(locales.For(cx).GraphicsHeat(), "gpu-temperature", temperaturePlot, func(p sysinfo.Point) (float64, bool) { return p.GPUCelsius, p.HasGPUHeat }, func(d *sysinfo.GPUDevice) *float64 { return d.Temperature }, "°C")
	power := plot(locales.For(cx).GraphicsPower(), "gpu-power", powerPlot, func(p sysinfo.Point) (float64, bool) { return p.GPUWatts, p.HasGPUWatts }, func(d *sysinfo.GPUDevice) *float64 { return d.Power }, "W")
	clocks := core.Dynamic(func(*core.Scope) core.Node {
		d := device()
		if d == nil {
			return nil
		}
		var items []fact
		add := func(name string, v *float64, unit string) {
			if v != nil {
				items = append(items, fact{name: name, value: fmt.Sprintf("%.0f %s", *v, unit)})
			}
		}
		add(locales.For(cx).CoreClock(), d.CoreMHz, "MHz")
		add(locales.For(cx).VideoClock(), d.MemoryMHz, "MHz")
		add(locales.For(cx).FanSpeed(), d.FanRPM, "RPM")
		if len(items) == 0 {
			return nil
		}
		return kit.Card{Padding: core.Symmetric(16, 20), Children: []core.Node{facts(p, items...)}}
	})
	return core.Show{When: func() bool { return device() != nil }, Then: func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Gap: 14}, Children: []core.Node{tablePair(thermal, power), clocks}}
	}}
}

func hardwareNotice(p kit.Palette, icon, text string) core.Node {
	return kit.Card{Padding: core.Symmetric(20, 20), Children: []core.Node{line(kit.Glyph{Name: icon, Size: 20, Color: p.TextMuted}, kit.Text(text, 13, kit.Regular, p.TextSecondary))}}
}

func DiskPage(cx *core.Scope) core.Node {
	s := newState(cx, DepsKey.Use(cx).Sysinfo, noSensors)
	return translated(func(cx *core.Scope) core.Node { return diskPage(cx, s) })
}
func diskPage(cx *core.Scope, s *State) core.Node {
	p := kit.PaletteOf(cx)
	c := hardwareCards(cx, s)
	lead := pairedRates(p, locales.For(cx).ColumnRead(), locales.For(cx).ColumnWrite(), func() (string, string) {
		if io := c.diskIO(); io != nil {
			return FormatRate(io.ReadPerSec), FormatRate(io.WritePerSec)
		}
		return "—", "—"
	})
	totals := core.Show{When: func() bool { v := s.Latest(); return v != nil && v.DiskTotals != nil }, Then: func(cx *core.Scope) core.Node {
		return core.Dynamic(func(*core.Scope) core.Node {
			v := s.Latest()
			if v == nil || v.DiskTotals == nil {
				return nil
			}
			return facts(p, fact{name: locales.For(cx).ReadTotal(), value: capacity(v.DiskTotals.Read)}, fact{name: locales.For(cx).Written(), value: capacity(v.DiskTotals.Written)})
		})
	}}
	return kit.Page{TestID: "disk-page", ScrollKey: nav.Disk, Header: hardwareHeader(cx, nav.Disk, s, nil, nil), Children: []core.Node{
		watchErrorBanner(s), chartCard(cx, historyPlot{state: s, id: "disk-page-chart", chart: c.disk.Get, unit: ratePlot}, lead, totals), volumes(cx),
		tablePair(appRanking(cx, s, "disk-page-read", locales.For(cx).TopRead(), pageRanks, colRead), appRanking(cx, s, "disk-page-write", locales.For(cx).TopWrite(), pageRanks, colWrite)),
	}}
}

func NetworkPage(cx *core.Scope) core.Node {
	s, all := newState(cx, DepsKey.Use(cx).Sysinfo, noSensors), core.NewSignal(cx, false)
	return translated(func(cx *core.Scope) core.Node { return networkPage(cx, s, all) })
}

// networkPage lists every interface while all is set, else those that carry the computer's traffic.
func networkPage(cx *core.Scope, s *State, all *core.Signal[bool]) core.Node {
	p := kit.PaletteOf(cx)
	c := hardwareCards(cx, s)
	lead := pairedRates(p, locales.For(cx).Download(), locales.For(cx).Upload(), func() (string, string) {
		if l := s.Latest(); l != nil && l.Network != nil {
			return FormatRate(l.Network.DownloadPerSec), FormatRate(l.Network.UploadPerSec)
		}
		return "—", "—"
	})
	return kit.Page{TestID: "network-page", ScrollKey: nav.Network, Header: hardwareHeader(cx, nav.Network, s, nil, nil), Children: []core.Node{
		watchErrorBanner(s), chartCard(cx, historyPlot{state: s, id: "network-page-chart", chart: c.net.Get, unit: ratePlot}, lead), appTraffic(cx, s), interfaces(cx, s, all),
	}}
}

func EnergyPage(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	return translated(func(cx *core.Scope) core.Node { return energyPage(cx, s) })
}
func energyPage(cx *core.Scope, s *State) core.Node {
	p := kit.PaletteOf(cx)
	c := hardwareCards(cx, s)
	battery := core.NewMemoFunc(cx, func() Chart {
		return PointChart(s.Points(), func(p sysinfo.Point) (float64, bool) { return p.BatteryPercent, p.HasBattery })
	}, nil)
	present := core.NewMemo(cx, func() bool { return c.battery().Present })
	heat := heatChart(cx, s)
	hasHeat := core.NewMemo(cx, func() bool { _, ok := s.Latest().CPUHeat(); return ok })
	card := core.Dynamic(func(cx *core.Scope) core.Node {
		if !present.Get() {
			if !hasHeat.Get() {
				return nil
			}
			plot := historyPlot{state: s, id: "energy-page-chart", chart: heat.Get, unit: temperaturePlot}
			return chartCard(cx, plot, usageLead(cx, plot, p, leadLabel(p, locales.For(cx).CpuTemperature()), nil, FormatHeat))
		}
		lead := mainReading(p, locales.For(cx).BatteryRemaining(), s.level(nav.Energy), func() string { return FormatPercent(c.battery().Percent) }, func() string {
			return cmp.Or(BatteryCaption(locales.For(cx), c.battery()), locales.For(cx).PowerUnknown())
		})
		stats := core.Dynamic(func(*core.Scope) core.Node {
			b := c.battery()
			var items []fact
			if b.PowerWatts != nil {
				items = append(items, fact{name: locales.For(cx).PowerBattery(), value: FormatWatts(*b.PowerWatts)})
			}
			if b.SystemWatts != nil {
				items = append(items, fact{name: locales.For(cx).PowerInput(), value: FormatWatts(*b.SystemWatts)})
			}
			if b.HealthPercent != nil {
				items = append(items, fact{name: locales.For(cx).BatteryHealth(), value: FormatPercent(*b.HealthPercent)})
			}
			if b.CycleCount != nil {
				items = append(items, fact{name: locales.For(cx).BatteryCycles(), value: count(cx, *b.CycleCount)})
			}
			var pack []fact
			capacity := func(label string, mAh, mWh *int) {
				if mAh != nil {
					pack = append(pack, fact{name: label, value: count(cx, *mAh) + " mAh"})
				} else if mWh != nil {
					pack = append(pack, fact{name: label, value: count(cx, *mWh) + " mWh"})
				}
			}
			capacity(locales.For(cx).BatteryCapacity(), b.FullChargeMAh, b.FullChargeMWh)
			capacity(locales.For(cx).BatteryDesign(), b.DesignMAh, b.DesignMWh)
			if b.AdapterWatts != nil {
				pack = append(pack, fact{name: locales.For(cx).PowerAdapter(), value: fmt.Sprintf("%.0f W", *b.AdapterWatts)})
			}
			return factRows(p, items, pack)
		})
		return chartCard(cx, historyPlot{state: s, id: "energy-page-chart", chart: battery.Get, unit: percentPlot, hour: true}, lead, stats)
	})
	watts := core.NewMemoFunc(cx, func() Chart {
		return PointChart(s.Points(), func(p sysinfo.Point) (float64, bool) { return p.MachineWatts, p.HasMachineWatts })
	}, nil)
	power := core.Show{When: func() bool { _, ok := s.Latest().MachineWatts(); return ok }, Then: func(cx *core.Scope) core.Node {
		return core.Dynamic(func(cx *core.Scope) core.Node {
			plot := historyPlot{state: s, id: "energy-page-power", chart: watts.Get, unit: powerPlot, hour: present.Get()}
			return chartCard(cx, plot, usageLead(cx, plot, p, leadLabel(p, locales.For(cx).PowerMachine()), nil, FormatWatts))
		})
	}}
	// A battery's charge moves too slowly for less than an hour, so the whole page shows one and has no ranges to choose from.
	ranges := func() bool { return s.Latest() != nil && !present.Get() }
	model := func() string {
		if s.Latest() != nil && !present.Get() {
			return locales.For(cx).BatteryAbsent()
		}
		return ""
	}
	return kit.Page{TestID: "energy-page", ScrollKey: nav.Energy, Header: hardwareHeader(cx, nav.Energy, s, model, ranges), Children: []core.Node{
		cpuAlert(), watchErrorBanner(s), card, energyUse(cx, s), power, alertNote(cx),
	}}
}
