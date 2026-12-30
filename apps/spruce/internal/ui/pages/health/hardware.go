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
	c := newCards(cx, s)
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
		return facts(p, items...)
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
	c := newCards(cx, s)
	lead := mainReading(p, locales.For(cx).MemoryUse(), func() string {
		if m := c.memoryStats(); m.Total > 0 {
			return FormatPercent(m.Percent)
		}
		return "—"
	}, func() string {
		if m := c.memoryStats(); m.Total > 0 {
			return locales.For(cx).UsedSize(capacity(m.Used))
		}
		return locales.For(cx).WaitingSample()
	})
	stats := core.Dynamic(func(*core.Scope) core.Node {
		m := c.memoryStats()
		if m.Total == 0 {
			return nil
		}
		items := []fact{{locales.For(cx).MemoryTotal(), capacity(m.Total)}, {locales.For(cx).FreeShort(), capacity(m.Available)}}
		if m.Swap != nil {
			items = append(items, fact{SwapLabel(locales.For(cx), runtime.GOOS), capacity(m.Swap.Used)})
		}
		if m.StallPercent != nil {
			items = append(items, fact{locales.For(cx).StallRatio(), fmt.Sprintf("%.2f%%", *m.StallPercent)})
		} else if m.Pressure != "" {
			items = append(items, fact{locales.For(cx).MemoryPressure(), PressureText(locales.For(cx), m.Pressure)})
		}
		rows := []core.Node{facts(p, items...)}
		if runtime.GOOS == "darwin" && (m.App > 0 || m.Compressed > 0 || m.Wired > 0) {
			rows = append(rows, facts(p, fact{locales.For(cx).AppsShort(), capacity(m.App)}, fact{locales.For(cx).WiredShort(), capacity(m.Wired)}, fact{locales.For(cx).CompressedShort(), capacity(m.Compressed)}, fact{locales.For(cx).CacheShort(), capacity(m.Cached)}))
		} else if runtime.GOOS == "linux" && m.Cached > 0 {
			rows = append(rows, metricLine(p, locales.For(cx).CacheShort(), capacity(m.Cached)))
		}
		return core.View{TestID: "memory-page-meter", Style: core.Style{Gap: 14}, Children: rows}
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
		return ChartData(s.Samples.Get(), func(v sysinfo.Vitals) (float64, bool) {
			if v.GPU == nil {
				return 0, false
			}
			return v.GPU.UtilizationPercent, true
		})
	}, nil)
	model := func() string {
		if v := s.Latest(); v != nil && v.GPU != nil {
			return v.GPU.Model
		}
		return ""
	}
	stats := core.Dynamic(func(*core.Scope) core.Node {
		v := s.Latest()
		if v == nil || v.GPU == nil {
			return nil
		}
		g := v.GPU
		var items []fact
		if g.MemoryInUse > 0 {
			items = append(items, fact{locales.For(cx).UsedVideo(), capacity(g.MemoryInUse)})
		}
		if d := g.Device; d != nil && d.FreeVRAM != nil {
			items = append(items, fact{locales.For(cx).FreeVideo(), capacity(*d.FreeVRAM)})
		}
		if g.SharedMemory > 0 {
			items = append(items, fact{locales.For(cx).GpuMemoryShared(), capacity(g.SharedMemory)})
		}
		if g.MemoryAllocated > 0 {
			label := locales.For(cx).GpuMemoryAllocated()
			if runtime.GOOS == "linux" {
				label = locales.For(cx).GpuMemoryTotal()
			}
			items = append(items, fact{label, capacity(g.MemoryAllocated)})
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
	plot := func(title, id string, unit plotUnit, read func(*sysinfo.GPUDevice) *float64, suffix string) core.Node {
		data := core.NewMemoFunc(cx, func() Chart {
			return ChartData(s.Samples.Get(), func(v sysinfo.Vitals) (float64, bool) {
				if v.GPU != nil && v.GPU.Device != nil {
					if n := read(v.GPU.Device); n != nil {
						return *n, true
					}
				}
				return 0, false
			})
		}, nil)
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
	thermal := plot(locales.For(cx).GraphicsHeat(), "gpu-temperature", temperaturePlot, func(d *sysinfo.GPUDevice) *float64 { return d.Temperature }, "°C")
	power := plot(locales.For(cx).GraphicsPower(), "gpu-power", powerPlot, func(d *sysinfo.GPUDevice) *float64 { return d.Power }, "W")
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
	c := newCards(cx, s)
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
		stats := facts(p, fact{locales.For(cx).VolumeUse(), FormatPercent(DiskUsedPercent(d))}, fact{locales.For(cx).DialUsed(), capacity(d.Used)}, fact{locales.For(cx).FreeShort(), capacity(d.Free)}, fact{locales.For(cx).MemoryTotal(), capacity(d.Total)})
		return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{stats, meter(locales.For(cx).SystemDiskUsed(), func() float64 { return DiskUsedPercent(d) }, func() Level { return UsageLevel(DiskUsedPercent(d)) }, "disk-page-meter")}}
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
	c := newCards(cx, s)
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
	c := newCards(cx, s)
	battery := core.NewMemoFunc(cx, func() Chart {
		return ChartData(s.Samples.Get(), func(v sysinfo.Vitals) (float64, bool) {
			if v.Battery == nil || !v.Battery.Present {
				return 0, false
			}
			return v.Battery.Percent, true
		})
	}, nil)
	present := core.NewMemo(cx, func() bool { return c.battery().Present })
	heat := core.NewMemoFunc(cx, func() Chart {
		return ChartData(s.Samples.Get(), func(v sysinfo.Vitals) (float64, bool) { return v.CPUHeat() })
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
			return facts(p, items...)
		})
		return chartCard(cx, historyPlot{s, "energy-page-chart", battery.Get, percentPlot}, lead, stats)
	})
	model := func() string {
		if s.Latest() != nil && !present.Get() {
			return locales.For(cx).BatteryAbsent()
		}
		return ""
	}
	return kit.Page{TestID: "energy-page", ScrollKey: nav.Energy, Header: hardwareHeader(cx, nav.Energy, s, model), Children: []core.Node{
		cpuAlert(), watchErrorBanner(s), card, energyDetails(cx, s), energyAlert(cx),
	}}
}
