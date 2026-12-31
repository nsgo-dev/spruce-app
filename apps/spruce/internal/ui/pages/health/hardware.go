package health

import (
	"cmp"
	"fmt"
	"math"
	"runtime"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/pages/health/locales"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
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

// Each column needs space for a process name, PID and two numeric columns.
func tablePair(left, right core.Node) core.Node {
	return core.View{Style: core.Style{Display: core.DisplayGrid, GridTemplateColumns: "repeat(auto-fit, minmax(316px, 1fr))", Gap: 14}, Children: []core.Node{left, right}}
}

func usageLead(cx *core.Scope, s *State, p kit.Palette, title string, chart func() Chart, format func(float64) string) core.Node {
	return mainReading(p, title, func() string {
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
			if c.X[len(c.X)-1]-x <= float64(s.span.Get()) && !math.IsNaN(n) && !math.IsInf(n, 0) {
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
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	return translated(func(cx *core.Scope) core.Node { return cpuPage(cx, s) })
}
func cpuPage(cx *core.Scope, s *State) core.Node {
	p := kit.PaletteOf(cx)
	c := hardwareCards(cx, s)
	stats := core.Dynamic(func(*core.Scope) core.Node {
		v := s.Latest()
		if v == nil || v.CPU == nil {
			return nil
		}
		cpu := v.CPU
		items := []fact{{locales.For(cx).CpuUserLabel(), FormatPercent(cpu.UserPercent)}, {locales.For(cx).CpuSystemLabel(), FormatPercent(cpu.SystemPercent)}}
		if temp, ok := v.CPUHeat(); ok {
			items = append(items, fact{locales.For(cx).HeatShort(), fmt.Sprintf("%.1f °C", temp)})
		}
		if cpu.Load != nil {
			items = append(items, fact{locales.For(cx).LoadShort(), FormatLoad(*cpu.Load)})
		}
		var work []fact
		if n := v.Counts; n != nil {
			work = append(work, fact{locales.For(cx).Processes(), count(cx, n.Processes)})
			if n.Threads > 0 {
				work = append(work, fact{locales.For(cx).ColumnThreads(), count(cx, n.Threads)})
			}
			if booted(c.info().BootTime) {
				work = append(work, fact{locales.For(cx).SystemUptime(), UptimeText(locales.For(cx), c.info(), v)})
			}
		}
		return factRows(p, items, work)
	})
	chart := chartCard(cx, historyPlot{s, "cpu-page-chart", c.cpu.Get, percentPlot}, usageLead(cx, s, p, locales.For(cx).ProcessorUse(), c.cpu.Get, FormatPercent), stats)
	return kit.Page{TestID: "cpu-page", ScrollKey: nav.CPU, Header: hardwareHeader(cx, nav.CPU, s, func() string { return CPUFoot(locales.For(cx), c.info()) }), Children: []core.Node{
		cpuAlert(), watchErrorBanner(s), chart, coreDetails(cx, c), tablePair(topApps(cx, s, colCPU), processTable{Title: locales.For(cx).ProcessRank(), Sorted: byCPU, TestID: "cpu-page-top", Latest: s.Latest}),
	}}
}

func capacity(n uint64) string { return FormatBytes(float64(n)) }

func MemoryPage(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	return translated(func(cx *core.Scope) core.Node { return memoryPage(cx, s) })
}
func memoryPage(cx *core.Scope, s *State) core.Node {
	p := kit.PaletteOf(cx)
	c := hardwareCards(cx, s)
	lead := mainReading(p, locales.For(cx).MemoryUse(), func() string {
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
		items := []fact{{locales.For(cx).MemoryTotal(), FormatMemory(m.Total)}, {locales.For(cx).FreeShort(), FormatMemory(m.Available)}}
		if m.Swap != nil {
			items = append(items, fact{SwapLabel(locales.For(cx), runtime.GOOS), FormatMemory(m.Swap.Used)})
		}
		if m.StallPercent != nil {
			items = append(items, fact{locales.For(cx).StallRatio(), fmt.Sprintf("%.2f%%", *m.StallPercent)})
		} else if m.Pressure != "" {
			text := PressureText(locales.For(cx), m.Pressure)
			if m.PressurePercent != nil {
				text += " " + FormatPercent(*m.PressurePercent)
			}
			items = append(items, fact{locales.For(cx).MemoryPressure(), text})
		}
		if m.PageInsPerSec != nil && m.PageOutsPerSec != nil {
			pages := func(n float64) string {
				return locales.For(cx).PerSecond(cmp.Or(count(cx, int(math.Round(n))), "0"))
			}
			items = append(items, fact{locales.For(cx).PageIns(), pages(*m.PageInsPerSec)}, fact{locales.For(cx).PageOuts(), pages(*m.PageOutsPerSec)})
		}
		var kinds []fact
		var cache core.Node
		if runtime.GOOS == "darwin" && (m.App > 0 || m.Compressed > 0 || m.Wired > 0) {
			kinds = append(kinds, fact{locales.For(cx).AppsShort(), FormatMemory(m.App)}, fact{locales.For(cx).WiredShort(), FormatMemory(m.Wired)}, fact{locales.For(cx).CompressedShort(), FormatMemory(m.Compressed)}, fact{locales.For(cx).CacheShort(), FormatMemory(m.Cached)})
		} else if runtime.GOOS == "linux" && m.Cached > 0 {
			cache = metricLine(p, locales.For(cx).CacheShort(), FormatMemory(m.Cached))
		}
		return core.View{TestID: "memory-page-meter", Style: core.Style{Gap: 14}, Children: []core.Node{factRows(p, items, kinds), cache}}
	})
	chart := chartCard(cx, historyPlot{s, "memory-page-chart", c.memory.Get, percentPlot}, lead, stats)
	return kit.Page{TestID: "memory-page", ScrollKey: nav.Memory, Header: hardwareHeader(cx, nav.Memory, s, nil), Children: []core.Node{
		watchErrorBanner(s), chart, tablePair(topApps(cx, s, colMemory), processTable{Title: locales.For(cx).ProcessRank(), Sorted: byMemory, TestID: "memory-page-top", Latest: s.Latest}),
	}}
}

func GPUPage(cx *core.Scope) core.Node {
	s := newState(cx, DepsKey.Use(cx).Sysinfo, sysinfo.WithGPU)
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
			items = append(items, fact{locales.For(cx).UsedVideo(), FormatMemory(g.MemoryInUse)})
		}
		if d := g.Device; d != nil && d.FreeVRAM != nil {
			items = append(items, fact{locales.For(cx).FreeVideo(), FormatMemory(*d.FreeVRAM)})
		}
		if g.SharedMemory > 0 {
			items = append(items, fact{locales.For(cx).GpuMemoryShared(), FormatMemory(g.SharedMemory)})
		}
		if g.MemoryAllocated > 0 {
			label := locales.For(cx).GpuMemoryAllocated()
			if runtime.GOOS == "linux" {
				label = locales.For(cx).GpuMemoryTotal()
			}
			items = append(items, fact{label, FormatMemory(g.MemoryAllocated)})
		}
		if g.Device == nil || g.Device.Temperature == nil {
			if t, ok := v.GPUHeat(); ok {
				items = append(items, fact{locales.For(cx).HeatShort(), fmt.Sprintf("%.1f °C", t)})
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
		return chartCard(cx, historyPlot{s, "gpu-page-chart", chart.Get, percentPlot}, usageLead(cx, s, p, locales.For(cx).GraphicsUse(), chart.Get, FormatPercent), stats)
	})
	engines := core.Dynamic(func(*core.Scope) core.Node {
		v := s.Latest()
		if v == nil || v.GPU == nil {
			return nil
		}
		g := v.GPU
		var nodes []core.Node
		add := func(name string, value float64) {
			nodes = append(nodes, metricLine(p, name, FormatPercent(value)), meter(name, func() float64 { return value }, func() Level { return UsageLevel(value) }, "engine-"+name))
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
		return section(p, locales.For(cx).EngineUsage(), func() []core.Node { return nodes })
	})
	return kit.Page{TestID: "gpu-page", ScrollKey: nav.GPU, Header: hardwareHeader(cx, nav.GPU, s, model), Children: []core.Node{watchErrorBanner(s), body, gpuTelemetry(cx, s), engines}}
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
			return kit.Card{Padding: core.Symmetric(15, 20), Gap: 11, Children: []core.Node{top, historyPlot{s, id, data.Get, unit}}}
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
				items = append(items, fact{name, fmt.Sprintf("%.0f %s", *v, unit)})
			}
		}
		add(locales.For(cx).CoreClock(), d.CoreMHz, "MHz")
		add(locales.For(cx).VideoClock(), d.MemoryMHz, "MHz")
		add(locales.For(cx).FanSpeed(), d.FanRPM, "RPM")
		if len(items) == 0 {
			return nil
		}
		return kit.Card{Padding: core.Symmetric(16, 22), Children: []core.Node{facts(p, items...)}}
	})
	return core.Show{When: func() bool { return device() != nil }, Then: func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Gap: 14}, Children: []core.Node{tablePair(thermal, power), clocks}}
	}}
}

func hardwareNotice(p kit.Palette, icon, text string) core.Node {
	return kit.Card{Padding: core.Symmetric(20, 22), Children: []core.Node{line(kit.Glyph{Name: icon, Size: 20, Color: p.TextMuted}, kit.Text(text, 13, kit.Regular, p.TextSecondary))}}
}

func DiskPage(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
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
	usage := core.Dynamic(func(*core.Scope) core.Node {
		d := c.diskUsage()
		if d.Total == 0 {
			return nil
		}
		stats := []fact{{locales.For(cx).VolumeUse(), FormatPercent(DiskUsedPercent(d))}, {locales.For(cx).DialUsed(), capacity(d.Used)}, {locales.For(cx).FreeShort(), capacity(d.Free)}, {locales.For(cx).MemoryTotal(), capacity(d.Total)}}
		var moved []fact
		if v := s.Latest(); v != nil && v.DiskTotals != nil {
			moved = []fact{{locales.For(cx).ReadTotal(), capacity(v.DiskTotals.Read)}, {locales.For(cx).Written(), capacity(v.DiskTotals.Written)}}
		}
		return core.View{Style: core.Style{Gap: 14}, Children: []core.Node{factRows(p, stats, moved), meter(locales.For(cx).SystemDiskUsed(), func() float64 { return DiskUsedPercent(d) }, func() Level { return UsageLevel(DiskUsedPercent(d)) }, "disk-page-meter")}}
	})
	var actions []core.Node
	if runtime.GOOS != "linux" {
		actions = append(actions, kit.Button{Text: locales.For(cx).OpenSpace(), Variant: kit.ButtonGhost, OnPress: func() {
			if n := nav.Use(cx); n != nil {
				n.Go(nav.Space)
			}
		}})
	}
	return kit.Page{TestID: "disk-page", ScrollKey: nav.Disk, Header: hardwareHeader(cx, nav.Disk, s, nil, actions...), Children: []core.Node{
		watchErrorBanner(s), chartCard(cx, historyPlot{s, "disk-page-chart", c.disk.Get, ratePlot}, lead, usage), volumes(cx), tablePair(topApps(cx, s, colRead), topApps(cx, s, colWrite)),
	}}
}

func NetworkPage(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	return translated(func(cx *core.Scope) core.Node { return networkPage(cx, s) })
}
func networkPage(cx *core.Scope, s *State) core.Node {
	p := kit.PaletteOf(cx)
	c := hardwareCards(cx, s)
	lead := pairedRates(p, locales.For(cx).Download(), locales.For(cx).Upload(), func() (string, string) {
		if l := s.Latest(); l != nil && l.Network != nil {
			return FormatRate(l.Network.DownloadPerSec), FormatRate(l.Network.UploadPerSec)
		}
		return "—", "—"
	})
	action := kit.Button{Text: locales.For(cx).NetworkConnections(), OnPress: func() { nav.Use(cx).Go(nav.Connections) }}
	return kit.Page{TestID: "network-page", ScrollKey: nav.Network, Header: hardwareHeader(cx, nav.Network, s, nil, action), Children: []core.Node{
		watchErrorBanner(s), chartCard(cx, historyPlot{s, "network-page-chart", c.net.Get, ratePlot}, lead), interfaces(cx, s), appTraffic(cx, s),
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
	heat := core.NewMemoFunc(cx, func() Chart {
		return PointChart(s.Points(), func(p sysinfo.Point) (float64, bool) { return p.CPUCelsius, p.HasCPUHeat })
	}, nil)
	hasHeat := core.NewMemo(cx, func() bool { _, ok := s.Latest().CPUHeat(); return ok })
	card := core.Dynamic(func(cx *core.Scope) core.Node {
		if !present.Get() {
			if !hasHeat.Get() {
				return nil
			}
			lead := usageLead(cx, s, p, locales.For(cx).CpuTemperature(), heat.Get, func(v float64) string { return fmt.Sprintf("%.0f°C", v) })
			return chartCard(cx, historyPlot{s, "energy-page-chart", heat.Get, temperaturePlot}, lead)
		}
		lead := mainReading(p, locales.For(cx).BatteryRemaining(), func() string { return FormatPercent(c.battery().Percent) }, func() string {
			return cmp.Or(BatteryCaption(locales.For(cx), c.battery()), locales.For(cx).PowerUnknown())
		})
		stats := core.Dynamic(func(*core.Scope) core.Node {
			b := c.battery()
			var items []fact
			if b.HealthPercent != nil {
				items = append(items, fact{locales.For(cx).BatteryHealth(), FormatPercent(*b.HealthPercent)})
			}
			if b.CycleCount != nil {
				items = append(items, fact{locales.For(cx).BatteryCycles(), locales.For(cx).BatteryCyclesValue(*b.CycleCount)})
			}
			if b.PowerWatts != nil {
				items = append(items, fact{locales.For(cx).PowerBattery(), fmt.Sprintf("%.2f W", *b.PowerWatts)})
			}
			if b.SystemWatts != nil {
				items = append(items, fact{locales.For(cx).PowerInput(), fmt.Sprintf("%.2f W", *b.SystemWatts)})
			}
			var pack []fact
			capacity := func(label string, mAh, mWh *int) {
				if mAh != nil {
					pack = append(pack, fact{label, count(cx, *mAh) + " mAh"})
				} else if mWh != nil {
					pack = append(pack, fact{label, count(cx, *mWh) + " mWh"})
				}
			}
			capacity(locales.For(cx).BatteryCapacity(), b.FullChargeMAh, b.FullChargeMWh)
			capacity(locales.For(cx).BatteryDesign(), b.DesignMAh, b.DesignMWh)
			if b.Celsius != nil {
				pack = append(pack, fact{locales.For(cx).HeatShort(), fmt.Sprintf("%.1f °C", *b.Celsius)})
			}
			if b.AdapterWatts != nil {
				pack = append(pack, fact{locales.For(cx).PowerAdapter(), fmt.Sprintf("%.0f W", *b.AdapterWatts)})
			}
			return factRows(p, items, pack)
		})
		return chartCard(cx, historyPlot{s, "energy-page-chart", battery.Get, percentPlot}, lead, stats)
	})
	watts := core.NewMemoFunc(cx, func() Chart {
		return PointChart(s.Points(), func(p sysinfo.Point) (float64, bool) { return p.MachineWatts, p.HasMachineWatts })
	}, nil)
	power := core.Show{When: func() bool { _, ok := s.Latest().MachineWatts(); return ok }, Then: func(cx *core.Scope) core.Node {
		return chartCard(cx, historyPlot{s, "energy-page-power", watts.Get, powerPlot}, usageLead(cx, s, p, locales.For(cx).PowerMachine(), watts.Get, FormatWatts))
	}}
	model := func() string {
		if s.Latest() != nil && !present.Get() {
			return locales.For(cx).BatteryAbsent()
		}
		return ""
	}
	return kit.Page{TestID: "energy-page", ScrollKey: nav.Energy, Header: hardwareHeader(cx, nav.Energy, s, model), Children: []core.Node{
		cpuAlert(), watchErrorBanner(s), card, power, energyDetails(cx, s), energyAlert(cx),
	}}
}
