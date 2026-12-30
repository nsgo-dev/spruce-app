package menubar

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/menubar/locales"
)

const (
	panelWidth     core.Points = 336
	panelMaxHeight core.Points = 640
)

func panelShell(children ...core.Node) core.Node {
	return core.View{
		Style: core.Style{
			Padding: core.All(14),
			Gap:     10,
			Width:   core.Pt(panelWidth),
		},
		Children: children,
	}
}

// cpuPanel is Spruce's original glass-cockpit CPU popover: hero 270-degree dial + user/system bar, capsule telemetry chart, temperature-colored core heatmap, inline-bar top processes, and load/uptime footer.
func cpuPanel(cx *core.Scope, st *state, onOpen, onSettings func()) core.Node {
	msgs := locales.For(cx)
	pal := kit.PaletteOf(cx)
	c := colorsFor(pal)

	cpuFrac := func() float64 {
		v := st.latest()
		if v == nil || v.CPU == nil {
			return 0
		}
		return v.CPU.Percent / 100
	}
	headline := func() string {
		v := st.latest()
		if v == nil || v.CPU == nil {
			return "—"
		}
		return fmt.Sprintf("%.0f%%", math.Round(v.CPU.Percent))
	}
	cpuBadge := core.Dynamic(func(*core.Scope) core.Node {
		v := st.latest()
		if v == nil || v.CPU == nil {
			return nil
		}
		switch {
		case v.CPU.Percent >= 85:
			return statusPill(msgs.LoadHigh(), withAlpha(c.badgeCrit, 0.16), c.badgeCrit)
		case v.CPU.Percent >= 50:
			return statusPill(msgs.LoadActive(), withAlpha(c.badgeWarn, 0.16), c.badgeWarn)
		default:
			return statusPill(msgs.LoadSteady(), c.badgeOKBg, c.badgeOKFg)
		}
	})
	userVal := func() string {
		v := st.latest()
		if v == nil || v.CPU == nil {
			return "—"
		}
		return fmt.Sprintf("%.0f%%", math.Round(v.CPU.UserPercent))
	}
	sysVal := func() string {
		v := st.latest()
		if v == nil || v.CPU == nil {
			return "—"
		}
		return fmt.Sprintf("%.0f%%", math.Round(v.CPU.SystemPercent))
	}
	cpuSplitSegs := func() []barSegment {
		v := st.latest()
		if v == nil || v.CPU == nil {
			return nil
		}
		return []barSegment{
			{Fraction: v.CPU.UserPercent / 100, Color: c.cpuUser},
			{Fraction: v.CPU.SystemPercent / 100, Color: c.cpuSys},
		}
	}

	hero := cockpitCard(cx,
		core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14},
			Children: []core.Node{
				arcGauge(cx, cpuFrac, c.cpuUser, headline, func() string { return "CPU" }),
				core.View{
					Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 8},
					Children: []core.Node{
						core.View{
							Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 6},
							Children: []core.Node{
								core.Text{
									Content: msgs.Processor(),
									Style: core.Style{
										FontFamily: kit.FontSans(),
										FontWeight: kit.Semibold,
										FontSize:   14,
										Color:      pal.Text,
										FlexShrink: core.Shrink(1),
										MinWidth:   core.Pt(0),
									},
								},
								cpuBadge,
							},
						},
						segmentBar(cx, cpuSplitSegs),
						core.View{
							Style: core.Style{Direction: core.Row, Gap: 10},
							Children: []core.Node{
								chipStat(cx, c.cpuUser, msgs.CpuUser(), userVal),
								chipStat(cx, c.cpuSys, msgs.CpuSystem(), sysVal),
							},
						},
					},
				},
			},
		},
		CapsuleChart{
			TestID: "popover-cpu-matrix",
			Series: func() []TelemetrySeries { return cpuMatrixSeries(st.samples.Get(), c) },
		},
	)

	perCore := func() []float64 {
		v := st.latest()
		if v == nil || v.CPU == nil {
			return nil
		}
		return v.CPU.PerCore
	}
	effCount := func() int {
		if info := st.info.Get(); info != nil {
			return info.EfficiencyCores
		}
		return 0
	}
	coreSummary := func() string {
		info := st.info.Get()
		cores := perCore()
		if info != nil {
			if e, p, ok := coreGroupAverages(cores, info.EfficiencyCores, info.PerformanceCores); ok {
				return msgs.CoreGroups(wholePercent(e), wholePercent(p))
			}
		}
		if len(cores) > 0 {
			return msgs.CoreCount(len(cores))
		}
		return ""
	}
	loadStr := func() string {
		v := st.latest()
		if v == nil || v.CPU == nil || v.CPU.Load == nil {
			return "—"
		}
		l := v.CPU.Load
		return fmt.Sprintf("%.2f · %.2f · %.2f", l.One, l.Five, l.Fifteen)
	}
	uptimeStr := func() string {
		info := st.info.Get()
		if info == nil || info.BootTime.IsZero() {
			return "—"
		}
		now := time.Now()
		if v := st.latest(); v != nil && !v.At.IsZero() {
			now = v.At
		}
		return formatUptime(msgs, info.BootTime, now)
	}

	coreCard := core.Show{
		When: func() bool { return len(perCore()) > 0 },
		Then: func(cx *core.Scope) core.Node {
			return cockpitCard(cx,
				sectionHeading(cx, msgs.Cores(), coreSummary),
				coreHeatmap(cx, perCore, effCount),
				core.View{
					Style: core.Style{Gap: 4},
					Children: []core.Node{
						kvRow(cx, msgs.SystemLoad(), loadStr),
						kvRow(cx, msgs.Uptime(), uptimeStr),
					},
				},
			)
		},
	}

	topCPU := func() []sysinfo.ProcessUsage {
		v := st.latest()
		if v == nil || v.Processes == nil {
			return nil
		}
		return v.Processes.TopCPU
	}
	cpuWeight := func(p sysinfo.ProcessUsage) float64 {
		if p.CPUPercent == nil {
			return 0
		}
		return *p.CPUPercent
	}

	procCard := cockpitCard(cx,
		sectionHeading(cx, msgs.TopProcesses(), nil),
		processBars(cx, topCPU, c.cpuUser, cpuWeight, formatCPUProcess),
	)

	return panelShell(hero, coreCard, procCard, panelFooter(cx, onOpen, onSettings))
}

// memoryPanel is Spruce's original glass-cockpit Memory popover: hero gauge + pressure pill, 4-segment breakdown bar with 2x2 grid, capsule trend chart, and inline-bar top memory processes.
func memoryPanel(cx *core.Scope, st *state, onOpen, onSettings func()) core.Node {
	msgs := locales.For(cx)
	pal := kit.PaletteOf(cx)
	c := colorsFor(pal)

	memFrac := func() float64 {
		v := st.latest()
		if v == nil || v.Memory == nil {
			return 0
		}
		return v.Memory.Percent / 100
	}
	pctLabel := func() string {
		v := st.latest()
		if v == nil || v.Memory == nil {
			return "—"
		}
		return fmt.Sprintf("%.0f%%", math.Round(v.Memory.Percent))
	}
	usedSummary := func() string {
		v := st.latest()
		if v == nil || v.Memory == nil {
			return msgs.Reading()
		}
		return format.Bytes(int64(v.Memory.Used)) + " / " + format.Bytes(int64(v.Memory.Total))
	}
	pressureBadge := core.Dynamic(func(*core.Scope) core.Node {
		v := st.latest()
		if v == nil || v.Memory == nil || v.Memory.Pressure == "" {
			return nil
		}
		switch v.Memory.Pressure {
		case sysinfo.PressureWarning:
			return statusPill(msgs.PressureWarning(), withAlpha(c.badgeWarn, 0.16), c.badgeWarn)
		case sysinfo.PressureCritical:
			return statusPill(msgs.PressureCritical(), withAlpha(c.badgeCrit, 0.16), c.badgeCrit)
		default:
			return statusPill(msgs.PressureNormal(), c.badgeOKBg, c.badgeOKFg)
		}
	})
	segments := func() []barSegment {
		v := st.latest()
		if v == nil || v.Memory == nil || v.Memory.Total == 0 {
			return nil
		}
		m := v.Memory
		tot := float64(m.Total)
		if m.App == 0 && m.Wired == 0 && m.Compressed == 0 {
			return []barSegment{{Fraction: float64(m.Used) / tot, Color: c.memApp}}
		}
		return []barSegment{
			{Fraction: float64(m.App) / tot, Color: c.memApp},
			{Fraction: float64(m.Wired) / tot, Color: c.memWired},
			{Fraction: float64(m.Compressed) / tot, Color: c.memComp},
			{Fraction: float64(m.Cached) / tot, Color: c.memCached},
		}
	}
	memField := func(pick func(*sysinfo.MemoryStats) uint64) func() string {
		return func() string {
			v := st.latest()
			if v == nil || v.Memory == nil {
				return "—"
			}
			return format.Bytes(int64(pick(v.Memory)))
		}
	}
	swapStr := func() string {
		v := st.latest()
		if v == nil || v.Memory == nil || v.Memory.Swap == nil {
			return "—"
		}
		return format.Bytes(int64(v.Memory.Swap.Used))
	}

	hero := cockpitCard(cx,
		core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14},
			Children: []core.Node{
				arcGauge(cx, memFrac, c.memApp, pctLabel, msgs.Memory),
				core.View{
					Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 7},
					Children: []core.Node{
						core.View{
							Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 6},
							Children: []core.Node{
								core.Text{
									Content: msgs.MemoryUsage(),
									Style: core.Style{
										FontFamily: kit.FontSans(),
										FontWeight: kit.Semibold,
										FontSize:   14,
										Color:      pal.Text,
										FlexShrink: core.Shrink(1),
										MinWidth:   core.Pt(0),
									},
								},
								pressureBadge,
							},
						},
						kit.Tabular(core.Text{
							ContentFunc: usedSummary,
							Style:       core.Style{FontFamily: kit.FontSans(), FontSize: 12, Color: pal.TextSecondary},
						}),
						segmentBar(cx, segments),
					},
				},
			},
		},
		core.View{
			Style: core.Style{Gap: 5},
			Children: []core.Node{
				core.View{
					Style: core.Style{Direction: core.Row, Gap: 14},
					Children: []core.Node{
						chipStat(cx, c.memApp, msgs.MemoryApp(), memField(func(m *sysinfo.MemoryStats) uint64 { return m.App })),
						chipStat(cx, c.memWired, msgs.MemoryWired(), memField(func(m *sysinfo.MemoryStats) uint64 { return m.Wired })),
					},
				},
				core.View{
					Style: core.Style{Direction: core.Row, Gap: 14},
					Children: []core.Node{
						chipStat(cx, c.memComp, msgs.MemoryCompressed(), memField(func(m *sysinfo.MemoryStats) uint64 { return m.Compressed })),
						chipStat(cx, c.memCached, msgs.MemoryCached(), memField(func(m *sysinfo.MemoryStats) uint64 { return m.Cached })),
					},
				},
			},
		},
		CapsuleChart{
			TestID: "popover-memory-matrix",
			Series: func() []TelemetrySeries { return memoryMatrixSeries(st.samples.Get(), c) },
		},
		core.View{
			Style: core.Style{Direction: core.Row, Gap: 14},
			Children: []core.Node{
				core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{kvRow(cx, msgs.MemoryAvailable(), memField(func(m *sysinfo.MemoryStats) uint64 { return m.Available }))}},
				core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{kvRow(cx, msgs.MemorySwap(), swapStr)}},
			},
		},
	)

	topMem := func() []sysinfo.ProcessUsage {
		v := st.latest()
		if v == nil || v.Processes == nil {
			return nil
		}
		return v.Processes.TopMemory
	}
	memWeight := func(p sysinfo.ProcessUsage) float64 {
		if p.Memory == nil {
			return 0
		}
		return float64(*p.Memory)
	}
	formatMemProcess := func(p sysinfo.ProcessUsage) string {
		if p.Memory == nil {
			return "—"
		}
		return format.Bytes(int64(*p.Memory))
	}

	procCard := cockpitCard(cx,
		sectionHeading(cx, msgs.TopProcesses(), nil),
		processBars(cx, topMem, c.memApp, memWeight, formatMemProcess),
	)

	return panelShell(hero, procCard, panelFooter(cx, onOpen, onSettings))
}

// networkPanel is Spruce's original glass-cockpit Network popover.
func networkPanel(cx *core.Scope, st *state, onOpen, onSettings func()) core.Node {
	msgs := locales.For(cx)
	pal := kit.PaletteOf(cx)
	c := colorsFor(pal)

	dlFull := func() string {
		v := st.latest()
		if v == nil || v.Network == nil {
			return "—"
		}
		return formatRate(v.Network.DownloadPerSec)
	}
	ulFull := func() string {
		v := st.latest()
		if v == nil || v.Network == nil {
			return "—"
		}
		return formatRate(v.Network.UploadPerSec)
	}

	card := cockpitCard(cx,
		core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween},
			Children: []core.Node{
				core.View{
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
					Children: []core.Node{
						kit.IconTile{Tone: kit.ToneBlue, Size: 26, GlyphSize: 14, Glyph: "network", Radius: 7},
						core.Text{
							Content: msgs.NetworkThroughput(),
							Style: core.Style{
								FontFamily: kit.FontSans(),
								FontWeight: kit.Semibold,
								FontSize:   14,
								Color:      pal.Text,
								FlexShrink: core.Shrink(1),
								MinWidth:   core.Pt(0),
							},
						},
					},
				},
				statusPill(msgs.Live(), withAlpha(c.netDown, 0.14), c.netDown),
			},
		},
		core.View{
			Style: core.Style{Direction: core.Row, Gap: 12},
			Children: []core.Node{
				rateTile(cx, c.netDown, msgs.Download(), dlFull),
				rateTile(cx, c.netUp, msgs.Upload(), ulFull),
			},
		},
		CapsuleChart{
			TestID: "popover-network-matrix",
			Series: func() []TelemetrySeries { return networkMatrixSeries(st.samples.Get(), c) },
		},
	)

	return panelShell(card, trafficLeaders(cx, st, true), panelFooter(cx, onOpen, onSettings))
}

// diskPanel is Spruce's original glass-cockpit Disk popover.
func diskPanel(cx *core.Scope, st *state, onOpen, onSettings func()) core.Node {
	msgs := locales.For(cx)
	pal := kit.PaletteOf(cx)
	c := colorsFor(pal)

	diskFrac := func() float64 {
		v := st.latest()
		if v == nil || v.Disk == nil || v.Disk.Total == 0 {
			return 0
		}
		return float64(v.Disk.Used) / float64(v.Disk.Total)
	}
	freeVal := func() string {
		v := st.latest()
		if v == nil || v.Disk == nil {
			return "—"
		}
		val, _ := splitBytes(v.Disk.Free)
		return val
	}
	freeUnit := func() string {
		v := st.latest()
		if v == nil || v.Disk == nil {
			return ""
		}
		_, unit := splitBytes(v.Disk.Free)
		return msgs.DiskFreeUnit(unit)
	}
	totalCaption := func() string {
		v := st.latest()
		if v == nil || v.Disk == nil {
			return msgs.Reading()
		}
		return msgs.DiskUsed(format.Bytes(int64(v.Disk.Used)), format.Bytes(int64(v.Disk.Total)))
	}
	readRate := func() string {
		v := st.latest()
		if v == nil || v.DiskIO == nil {
			return "—"
		}
		return formatRate(v.DiskIO.ReadPerSec)
	}
	writeRate := func() string {
		v := st.latest()
		if v == nil || v.DiskIO == nil {
			return "—"
		}
		return formatRate(v.DiskIO.WritePerSec)
	}

	card := cockpitCard(cx,
		core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14},
			Children: []core.Node{
				arcGauge(cx, diskFrac, c.diskRead, freeVal, freeUnit),
				core.View{
					Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 6},
					Children: []core.Node{
						core.Text{
							Content: msgs.SystemDisk(),
							Style: core.Style{
								FontFamily: kit.FontSans(),
								FontWeight: kit.Semibold,
								FontSize:   14,
								Color:      pal.Text,
							},
						},
						kit.Tabular(core.Text{
							ContentFunc: totalCaption,
							Style:       core.Style{FontFamily: kit.FontSans(), FontSize: 11.5, Color: pal.TextSecondary},
						}),
						// Under each other: two rates such as 120.5 MB/s are too wide to stand beside the dial with their names.
						core.View{
							Style: core.Style{Gap: 4},
							Children: []core.Node{
								chipStat(cx, c.diskRead, msgs.DiskRead(), readRate),
								chipStat(cx, c.diskWrite, msgs.DiskWrite(), writeRate),
							},
						},
					},
				},
			},
		},
		CapsuleChart{
			TestID: "popover-disk-matrix",
			Series: func() []TelemetrySeries { return diskMatrixSeries(st.samples.Get(), c) },
		},
	)

	return panelShell(card, trafficLeaders(cx, st, false), panelFooter(cx, onOpen, onSettings))
}

func rateTile(cx *core.Scope, tint core.Color, label string, value func() string) core.Node {
	pal := kit.PaletteOf(cx)
	return core.View{
		Style: core.Style{
			FlexGrow:     1,
			MinWidth:     core.Pt(0),
			Padding:      core.Symmetric(8, 10),
			CornerRadius: 9,
			Background:   withAlpha(tint, 0.10),
			Gap:          2,
		},
		Children: []core.Node{
			core.Text{
				Content: label,
				Style: core.Style{
					FontFamily: kit.FontSans(),
					FontWeight: kit.Medium,
					FontSize:   11,
					Color:      tint,
				},
			},
			kit.Tabular(core.Text{
				ContentFunc: value,
				Style: core.Style{
					FontFamily: kit.FontSans(),
					FontWeight: kit.Semibold,
					FontSize:   14,
					Color:      pal.Text,
				},
			}),
		},
	}
}

func heatTitle(v *sysinfo.Vitals) string {
	if v == nil || len(v.Sensors) == 0 {
		return "—"
	}
	return fmt.Sprintf("%.0f°C", v.Sensors[0].Celsius)
}

func heatFraction(v *sysinfo.Vitals) float64 {
	if v == nil || len(v.Sensors) == 0 {
		return 0
	}
	return clamp01(v.Sensors[0].Celsius / 100)
}

func temperaturePanel(cx *core.Scope, st *state, onOpen, onSettings func()) core.Node {
	msgs := locales.For(cx)
	pal := kit.PaletteOf(cx)
	return panelShell(cockpitCard(cx,
		sectionHeading(cx, msgs.TemperatureHighest(), func() string { return heatTitle(st.latest()) }),
		CapsuleChart{TestID: "popover-temperature-matrix", Series: func() []TelemetrySeries {
			var values []float64
			for _, v := range st.samples.Get() {
				values = append(values, heatFraction(&v))
			}
			return []TelemetrySeries{{Values: values, Color: pal.ChartCPU}}
		}},
		core.Dynamic(func(cx *core.Scope) core.Node {
			v := st.latest()
			if v == nil || len(v.Sensors) == 0 {
				return kit.Text(msgs.TemperatureNone(), kit.FontBody, kit.Regular, pal.TextMuted)
			}
			var nodes []core.Node
			for _, sensor := range v.Sensors[:min(6, len(v.Sensors))] {
				nodes = append(nodes, kvRow(cx, sensor.Name, func() string { return fmt.Sprintf("%.1f °C", sensor.Celsius) }))
			}
			return core.View{Style: core.Style{Gap: 6}, Children: nodes}
		}),
	), panelFooter(cx, onOpen, onSettings))
}

// The network panel reads numeric socket counters only while visible.
func trafficLeaders(cx *core.Scope, st *state, network bool) core.Node {
	msgs := locales.For(cx)
	window := cx.CurrentWindow()
	return core.Show{When: func() bool { return window != nil && window.Visible() && (!network || st.runner != nil) }, Then: func(cx *core.Scope) core.Node {
		pal := kit.PaletteOf(cx)
		rates := core.NewSignalFunc[map[int32]sysinfo.NetworkIO](cx, nil, nil)
		title := msgs.TopDisk()
		if network {
			title = msgs.TopNetwork()
			var prev sysinfo.TrafficSnapshot
			var sample func()
			sample = func() {
				async.Do(cx, cx.Context(), func(ctx context.Context) (sysinfo.TrafficSnapshot, error) { return sysinfo.Connections(ctx, st.runner) }, func(v sysinfo.TrafficSnapshot, _ error) {
					rates.Set(v.Rates(prev))
					prev = sysinfo.TrafficSnapshot{At: v.At, Totals: v.Totals}
					cx.AfterFunc(2*time.Second, sample)
				})
			}
			sample()
		}
		return cockpitCard(cx, sectionHeading(cx, title, nil), core.Dynamic(func(cx *core.Scope) core.Node {
			current := st.latest()
			if current == nil || current.Processes == nil {
				return nil
			}
			sums := map[string]float64{}
			for _, p := range current.Processes.All {
				if network {
					if r, ok := rates.Get()[p.PID]; ok {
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
				return kit.Text(msgs.RatesNone(), kit.FontSmall, kit.Regular, pal.TextMuted)
			}
			var rows []core.Node
			for _, name := range names[:min(len(names), 5)] {
				rows = append(rows, kvRow(cx, name, func() string { return formatRate(sums[name]) }))
			}
			return core.View{Style: core.Style{Gap: 6}, Children: rows}
		}))
	}}
}
