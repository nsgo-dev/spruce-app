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
		m := locales.For(cx)
		return core.View{Role: core.RoleAlert, LiveRegion: core.LiveRegionPolite, TestID: "watch-error",
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 16},
			Children: []core.Node{
				kit.Text(m.WatchError(), kit.FontBody, kit.Regular, kit.PaletteOf(cx).Warning),
				kit.Button{Text: m.Retry(), Variant: kit.ButtonGhost, TestID: "watch-retry", OnPress: s.Retry},
			}}
	}}
}

// heroDial renders a large 270-degree precision dial used on dedicated hardware detail pages.
func heroDial(cx *core.Scope, tint core.Color, frac func() float64, value, label func() string) core.Node {
	pal := kit.PaletteOf(cx)
	const size core.Points = 104
	canvas := core.Canvas{
		Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), FlexShrink: core.NoShrink},
		Draw: func(d *core.Drawing, sz core.Size) {
			cxp, cyp := float32(sz.Width)/2, float32(sz.Height)/2
			r := float32(min(sz.Width, sz.Height))/2 - 7
			const (
				start = float32(0.75 * math.Pi)
				span  = float32(1.5 * math.Pi)
			)
			d.SetLineWidth(8).SetLineCap(core.CapRound)
			d.BeginPath().Arc(cxp, cyp, r, start, start+span, false).SetStrokeColor(pal.CoreBarTrack).Stroke()
			f := frac()
			if math.IsNaN(f) || f < 0 {
				f = 0
			}
			if f > 1 {
				f = 1
			}
			if f > 0.005 {
				d.BeginPath().Arc(cxp, cyp, r, start, start+span*float32(f), false).SetStrokeColor(tint).Stroke()
			}
		},
	}
	return core.View{
		Style: core.Style{
			Width:          core.Pt(size),
			Height:         core.Pt(size),
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			FlexShrink:     core.NoShrink,
		},
		Children: []core.Node{
			canvas,
			core.View{
				Style: core.Style{Position: core.Absolute, AlignItems: core.AlignCenter},
				Children: []core.Node{
					kit.Tabular(core.Text{
						ContentFunc: value,
						Style: core.Style{
							FontFamily:      kit.FontSans(),
							FontWeight:      kit.Bold,
							FontSize:        22,
							LetterSpacingEm: -0.02,
							Color:           pal.Text,
						},
					}),
					// A longer state, such as Plugged in, not charging, takes a second line in the dial's opening rather than cross its ring.
					core.Text{
						ContentFunc:   label,
						MaxLines:      2,
						EllipsizeMode: core.EllipsizeTail,
						Style: core.Style{
							MaxWidth:   core.Pt(size - 24),
							TextAlign:  core.TextAlignCenter,
							FontFamily: kit.FontSans(),
							FontWeight: kit.Medium,
							FontSize:   11,
							Color:      pal.TextMuted,
						},
					},
				},
			},
		},
	}
}

func statBox(cx *core.Scope, label string, value func() string, tint core.Color) core.Node {
	pal := kit.PaletteOf(cx)
	valColor := pal.Text
	if tint != 0 {
		valColor = tint
	}
	return core.View{
		Style: core.Style{
			FlexGrow:     1,
			MinWidth:     core.Pt(120),
			Padding:      core.Symmetric(12, 14),
			CornerRadius: 10,
			Background:   pal.SurfaceCardMuted,
			BorderWidth:  1,
			BorderColor:  pal.BorderSubtle,
			Gap:          4,
		},
		Children: []core.Node{
			core.Text{Content: label, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontSmall, Color: pal.TextMuted}},
			kit.Tabular(core.Text{
				ContentFunc: value,
				Style: core.Style{
					FontFamily: kit.FontSans(),
					FontWeight: kit.Semibold,
					FontSize:   16,
					Color:      valColor,
				},
			}),
		},
	}
}

// CPUPage is the dedicated 硬件 → CPU page.
func CPUPage(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	return translated(func(cx *core.Scope) core.Node { return cpuPage(cx, s) })
}

func cpuPage(cx *core.Scope, s *State) core.Node {
	pal, m := kit.PaletteOf(cx), locales.For(cx)
	c := newCards(cx, s)

	hero := kit.Card{
		Padding: core.Symmetric(20, 22),
		Gap:     16,
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 20},
				Children: []core.Node{
					heroDial(cx, pal.ChartCPU,
						func() float64 { return c.cpuStats().Percent / 100 },
						func() string {
							if l := s.Latest(); l == nil || l.CPU == nil {
								return "—"
							}
							return fmt.Sprintf("%.0f%%", math.Round(c.cpuStats().Percent))
						},
						m.DialTotal,
					),
					core.View{
						Style: core.Style{Direction: core.Row, Wrap: core.Wrap, FlexGrow: 1, MinWidth: core.Pt(0), Gap: 10},
						Children: []core.Node{
							statBox(cx, m.CpuUserLabel(), func() string {
								l := s.Latest()
								if l == nil || l.CPU == nil {
									return "—"
								}
								return FormatPercent(l.CPU.UserPercent)
							}, pal.ChartCPU),
							statBox(cx, m.CpuSystemLabel(), func() string {
								l := s.Latest()
								if l == nil || l.CPU == nil {
									return "—"
								}
								return FormatPercent(l.CPU.SystemPercent)
							}, pal.Danger),
							statBox(cx, m.LoadLabel(), func() string {
								l := s.Latest()
								if l == nil || l.CPU == nil || l.CPU.Load == nil {
									return "—"
								}
								return FormatLoad(*l.CPU.Load)
							}, 0),
						},
					},
				},
			},
			Sparkline{Chart: c.cpu.Get, Series: cpuSeries(pal), Max: 100, TestID: "cpu-page-chart"},
			detailRow{Label: m.CpuTemperature(), Value: func() string {
				if t, ok := s.Latest().CPUHeat(); ok {
					return fmt.Sprintf("%.1f °C", t)
				}
				return "—"
			}},
			core.Show{When: func() bool { return CPUFoot(m, c.info()) != "" }, Then: func(*core.Scope) core.Node {
				return foot(pal, func() string { return CPUFoot(m, c.info()) })
			}},
		},
	}

	return kit.Page{TestID: "cpu-page", ScrollKey: nav.CPU, Header: kit.PageHeader{Route: nav.CPU}, Children: []core.Node{
		cpuAlert(),
		watchErrorBanner(s),
		hero,
		coreDetails(cx, c), topApps(cx, s, m.AppsByCPU(), colCPU),
		processTable{Title: m.TopCPUProcesses(), Sorted: byCPU, TestID: "cpu-page-top", Latest: s.Latest},
	}}
}

// MemoryPage is the dedicated 硬件 → 内存 page.
func MemoryPage(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	return translated(func(cx *core.Scope) core.Node { return memoryPage(cx, s) })
}

func memoryPage(cx *core.Scope, s *State) core.Node {
	pal, m := kit.PaletteOf(cx), locales.For(cx)
	c := newCards(cx, s)

	hero := kit.Card{
		Padding: core.Symmetric(20, 22),
		Gap:     16,
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 20},
				Children: []core.Node{
					heroDial(cx, pal.ChartMemory,
						func() float64 { return c.memoryStats().Percent / 100 },
						func() string {
							l := s.Latest()
							if l == nil || l.Memory == nil {
								return "—"
							}
							return fmt.Sprintf("%.0f%%", math.Round(l.Memory.Percent))
						},
						func() string {
							l := s.Latest()
							if l == nil || l.Memory == nil {
								return m.CardMemory()
							}
							return FormatBytes(float64(l.Memory.Used))
						},
					),
					core.View{
						Style: core.Style{Direction: core.Row, Wrap: core.Wrap, FlexGrow: 1, MinWidth: core.Pt(0), Gap: 10},
						Children: []core.Node{
							statBox(cx, m.MemoryTotal(), func() string {
								l := s.Latest()
								if l == nil || l.Memory == nil {
									return "—"
								}
								return FormatBytes(float64(l.Memory.Total))
							}, 0),
							statBox(cx, m.MemoryAvailable(), func() string {
								l := s.Latest()
								if l == nil || l.Memory == nil {
									return "—"
								}
								return FormatBytes(float64(l.Memory.Available))
							}, pal.PressureNormal),
							statBox(cx, SwapLabel(m, runtime.GOOS), func() string {
								l := s.Latest()
								if l == nil || l.Memory == nil || l.Memory.Swap == nil {
									return "—"
								}
								return FormatBytes(float64(l.Memory.Swap.Used))
							}, 0),
						},
					},
				},
			},
			meter(m.MemoryUsed(), func() float64 { return c.memoryStats().Percent }, func() Level { return PressureLevel(c.memoryStats().Pressure) }, "memory-page-meter"),
			memoryBreakdownRow(pal, m, c.memoryStats),
			detailRow{Label: m.MemoryPressure(), Value: func() string {
				mem := c.memoryStats()
				if mem.StallPercent != nil {
					return m.MemoryStall(fmt.Sprintf("%.2f", *mem.StallPercent))
				}
				if mem.Pressure != "" {
					return PressureText(m, mem.Pressure)
				}
				return "—"
			}},
			Sparkline{Chart: c.memory.Get, Series: memorySeries(pal), Max: 100, TestID: "memory-page-chart"},
		},
	}

	return kit.Page{TestID: "memory-page", ScrollKey: nav.Memory, Header: kit.PageHeader{Route: nav.Memory}, Children: []core.Node{
		watchErrorBanner(s),
		hero,
		topApps(cx, s, m.AppsByMemory(), colMemory),
		processTable{Title: m.TopMemoryProcesses(), Sorted: byMemory, TestID: "memory-page-top", Latest: s.Latest},
	}}
}

// GPUPage is the dedicated 硬件 → GPU page.
func GPUPage(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	return translated(func(cx *core.Scope) core.Node { return gpuPage(cx, s) })
}

func gpuPage(cx *core.Scope, s *State) core.Node {
	pal, m := kit.PaletteOf(cx), locales.For(cx)

	gpuChart := core.NewMemoFunc(cx, func() Chart {
		return ChartData(s.Samples.Get(), func(v sysinfo.Vitals) (float64, bool) {
			if v.GPU == nil {
				return 0, false
			}
			return v.GPU.UtilizationPercent, true
		})
	}, nil)

	gpuStats := func() *sysinfo.GPUStats {
		if l := s.Latest(); l != nil {
			return l.GPU
		}
		return nil
	}

	body := core.Dynamic(func(cx *core.Scope) core.Node {
		l := s.Latest()
		if l == nil {
			return kit.Card{Padding: core.Symmetric(20, 22), Children: []core.Node{
				kit.Text(m.GpuReading(), kit.FontBody, kit.Regular, pal.TextMuted),
			}}
		}
		if l.GPU == nil {
			return kit.Card{Padding: core.Symmetric(20, 22), Children: []core.Node{
				kit.Text(m.GpuUnavailable(), kit.FontBody, kit.Regular, pal.TextMuted),
			}}
		}
		tint := pal.ChartGPU
		return kit.Card{
			Padding: core.Symmetric(20, 22),
			Gap:     16,
			Children: []core.Node{
				core.View{
					Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 20},
					Children: []core.Node{
						heroDial(cx, tint,
							func() float64 {
								if g := gpuStats(); g != nil {
									return g.UtilizationPercent / 100
								}
								return 0
							},
							func() string {
								if g := gpuStats(); g != nil {
									return fmt.Sprintf("%.0f%%", math.Round(g.UtilizationPercent))
								}
								return "—"
							},
							func() string { return "GPU" },
						),
						core.View{
							Style: core.Style{Direction: core.Row, Wrap: core.Wrap, FlexGrow: 1, MinWidth: core.Pt(0), Gap: 10},
							Children: []core.Node{
								statBox(cx, m.GpuModel(), func() string {
									if g := gpuStats(); g != nil && g.Model != "" {
										return g.Model
									}
									return "—"
								}, 0),
								statBox(cx, m.GpuMemoryInUse(), func() string {
									if g := gpuStats(); g != nil && g.MemoryInUse > 0 {
										return FormatBytes(float64(g.MemoryInUse))
									}
									return "—"
								}, tint),
								statBox(cx, map[string]string{"linux": m.GpuMemoryTotal(), "darwin": m.GpuMemoryAllocated(), "windows": m.GpuMemoryShared()}[runtime.GOOS], func() string {
									if g := gpuStats(); g != nil && g.SharedMemory > 0 {
										return FormatBytes(float64(g.SharedMemory))
									}
									if g := gpuStats(); g != nil && g.MemoryAllocated > 0 {
										return FormatBytes(float64(g.MemoryAllocated))
									}
									return "—"
								}, 0),
							},
						},
					},
				},
				Sparkline{Chart: gpuChart.Get, Series: []chartSeries{{tint, withAlpha(tint, 0.16)}}, Max: 100, TestID: "gpu-page-chart"},
				core.Dynamic(func(*core.Scope) core.Node {
					var rows []core.Node
					if g := gpuStats(); g != nil {
						for _, e := range g.Engines {
							name := engmsg.For(cx, e.Name)
							rows = append(rows, metricLine(pal, name, FormatPercent(e.Percent)), meter(name, func() float64 { return e.Percent }, func() Level { return UsageLevel(e.Percent) }, "engine-"+cmp.Or(e.Name.Key, e.Name.Text)))
						}
					}
					return core.View{Style: core.Style{Gap: 6}, Children: rows}
				}),
			},
		}
	})

	return kit.Page{TestID: "gpu-page", ScrollKey: nav.GPU, Header: kit.PageHeader{Route: nav.GPU}, Children: []core.Node{
		watchErrorBanner(s),
		body,
	}}
}

// DiskPage is the dedicated 硬件 → 磁盘 page.
func DiskPage(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	return translated(func(cx *core.Scope) core.Node { return diskPage(cx, s) })
}

func diskPage(cx *core.Scope, s *State) core.Node {
	pal, m := kit.PaletteOf(cx), locales.For(cx)
	c := newCards(cx, s)

	hero := kit.Card{
		Padding: core.Symmetric(20, 22),
		Gap:     16,
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 20},
				Children: []core.Node{
					heroDial(cx, pal.ChartDiskRead,
						func() float64 { return DiskUsedPercent(c.diskUsage()) / 100 },
						func() string {
							l := s.Latest()
							if l == nil || l.Disk == nil {
								return "—"
							}
							return fmt.Sprintf("%.0f%%", math.Round(DiskUsedPercent(*l.Disk)))
						},
						m.DialUsed,
					),
					core.View{
						Style: core.Style{Direction: core.Row, Wrap: core.Wrap, FlexGrow: 1, MinWidth: core.Pt(0), Gap: 10},
						Children: []core.Node{
							statBox(cx, m.DiskAvailable(), func() string {
								l := s.Latest()
								if l == nil || l.Disk == nil {
									return "—"
								}
								return FormatBytes(float64(l.Disk.Free))
							}, pal.PressureNormal),
							statBox(cx, m.DiskReadSpeed(), func() string {
								if io := c.diskIO(); io != nil {
									return FormatRate(io.ReadPerSec)
								}
								return "—"
							}, pal.ChartDiskRead),
							statBox(cx, m.DiskWriteSpeed(), func() string {
								if io := c.diskIO(); io != nil {
									return FormatRate(io.WritePerSec)
								}
								return "—"
							}, pal.ChartDiskWrite),
						},
					},
				},
			},
			meter(m.SystemDiskUsed(), func() float64 { return DiskUsedPercent(c.diskUsage()) }, func() Level { return UsageLevel(DiskUsedPercent(c.diskUsage())) }, "disk-page-meter"),
			Sparkline{Chart: c.disk.Get, Series: diskSeries(pal), MinTop: minRateTop, TestID: "disk-page-chart"},
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 8},
				Children: []core.Node{
					foot(pal, func() string {
						d := c.diskUsage()
						if d.Total == 0 {
							return ""
						}
						return m.UsedOfTotal(FormatBytes(float64(d.Used)), FormatBytes(float64(d.Total)))
					}),
					core.Show{When: func() bool { return runtime.GOOS != "linux" }, Then: func(*core.Scope) core.Node {
						return kit.Button{Text: m.DiskOpenSpace(nav.Space.Title(cx)), Variant: kit.ButtonGhost, OnPress: func() {
							if n := nav.Use(cx); n != nil {
								n.Go(nav.Space)
							}
						}}
					}},
				},
			},
		},
	}

	return kit.Page{TestID: "disk-page", ScrollKey: nav.Disk, Header: kit.PageHeader{Route: nav.Disk}, Children: []core.Node{
		watchErrorBanner(s),
		hero, volumes(cx), topApps(cx, s, m.AppsByWrite(), colWrite), topApps(cx, s, m.AppsByRead(), colRead),
	}}
}

// NetworkPage is the dedicated 硬件 → 网络 page.
func NetworkPage(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	return translated(func(cx *core.Scope) core.Node { return networkPage(cx, s) })
}

func networkPage(cx *core.Scope, s *State) core.Node {
	pal, m := kit.PaletteOf(cx), locales.For(cx)
	c := newCards(cx, s)

	hero := kit.Card{
		Padding: core.Symmetric(20, 22),
		Gap:     16,
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 12},
				Children: []core.Node{
					statBox(cx, m.NetworkDownload(), func() string {
						l := s.Latest()
						if l == nil || l.Network == nil {
							return "—"
						}
						return FormatRate(l.Network.DownloadPerSec)
					}, pal.ChartNetDown),
					statBox(cx, m.NetworkUpload(), func() string {
						l := s.Latest()
						if l == nil || l.Network == nil {
							return "—"
						}
						return FormatRate(l.Network.UploadPerSec)
					}, pal.ChartNetUp),
				},
			},
			Sparkline{Chart: c.net.Get, Series: networkSeries(pal), MinTop: minRateTop, TestID: "network-page-chart"},
			legend(pal,
				legendItem{pal.ChartNetDown, func() string { return m.DownloadRate(FormatRate(c.network().DownloadPerSec)) }},
				legendItem{pal.ChartNetUp, func() string { return m.UploadRate(FormatRate(c.network().UploadPerSec)) }},
			),
		},
	}

	return kit.Page{TestID: "network-page", ScrollKey: nav.Network, Header: kit.PageHeader{Route: nav.Network}, Children: []core.Node{
		watchErrorBanner(s),
		hero, kit.Button{Text: m.NetworkConnections(), OnPress: func() { nav.Use(cx).Go(nav.Connections) }}, interfaces(cx, s), appTraffic(cx, s),
	}}
}

// EnergyPage is the dedicated 硬件 → 能耗 page.
func EnergyPage(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	return translated(func(cx *core.Scope) core.Node { return energyPage(cx, s) })
}

func energyPage(cx *core.Scope, s *State) core.Node {
	pal, m := kit.PaletteOf(cx), locales.For(cx)
	c := newCards(cx, s)

	batteryCard := core.Dynamic(func(cx *core.Scope) core.Node {
		l := s.Latest()
		if l == nil {
			return kit.Card{Padding: core.Symmetric(20, 22), Children: []core.Node{
				kit.Text(m.EnergyReading(), kit.FontBody, kit.Regular, pal.TextMuted),
			}}
		}
		if l.Battery == nil || !l.Battery.Present {
			return kit.Card{Padding: core.Symmetric(20, 22), Children: []core.Node{
				kit.Text(m.EnergyNoBattery(), kit.FontBody, kit.Regular, pal.TextMuted),
			}}
		}
		return kit.Card{
			Padding: core.Symmetric(20, 22),
			Gap:     16,
			Children: []core.Node{
				core.View{
					Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 20},
					Children: []core.Node{
						heroDial(cx, pal.PressureNormal,
							func() float64 { return c.battery().Percent / 100 },
							func() string { return fmt.Sprintf("%.0f%%", math.Round(c.battery().Percent)) },
							m.BatteryDial,
						),
						core.View{
							Style: core.Style{Direction: core.Row, Wrap: core.Wrap, FlexGrow: 1, MinWidth: core.Pt(0), Gap: 10},
							Children: []core.Node{
								statBox(cx, m.BatteryStatus(), func() string {
									if cap := BatteryCaption(m, c.battery()); cap != "" {
										return cap
									}
									return BatteryStateText(m, c.battery().State)
								}, 0),
								statBox(cx, m.BatteryHealth(), func() string {
									if b := c.battery(); b.HealthPercent != nil {
										return FormatPercent(*b.HealthPercent)
									}
									return "—"
								}, pal.PressureNormal),
								statBox(cx, m.BatteryCycleCount(), func() string {
									if b := c.battery(); b.CycleCount != nil {
										return m.BatteryCyclesValue(*b.CycleCount)
									}
									return "—"
								}, 0),
							},
						},
					},
				},
			},
		}
	})

	return kit.Page{TestID: "energy-page", ScrollKey: nav.Energy, Header: kit.PageHeader{Route: nav.Energy}, Children: []core.Node{
		cpuAlert(),
		energyAlert(cx),
		watchErrorBanner(s),
		batteryCard, energyDetails(cx, s),
		processTable{Title: m.TopCPUProcesses(), Sorted: byCPU, TestID: "energy-page-top", Latest: s.Latest},
	}}
}
