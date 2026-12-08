package health

import (
	"fmt"
	"math"
	"runtime"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
)

// performanceStrip is the top live performance cockpit on 健康监测: four compact telemetry gauges (CPU, Memory, Network, Disk) with a quick link to the macOS menu bar indicator settings.
type performanceStrip struct {
	s *State
}

// Render implements core.Node.
func (p performanceStrip) Render(cx *core.Scope) core.Node {
	pal := kit.PaletteOf(cx)
	c := newCards(cx, p.s)

	cpuGauge := miniGaugeTile(cx, miniGaugeSpec{
		Title: "CPU",
		Tint:  pal.ChartCPU,
		Frac:  func() float64 { return c.cpuStats().Percent / 100 },
		Value: func() string {
			if l := p.s.Latest(); l == nil || l.CPU == nil {
				return "—"
			}
			return fmt.Sprintf("%.0f%%", math.Round(c.cpuStats().Percent))
		},
		Sub: func() string {
			l := p.s.Latest()
			if l == nil || l.CPU == nil {
				return "正在采集…"
			}
			if l.CPU.UserPercent > 0 || l.CPU.SystemPercent > 0 {
				return fmt.Sprintf("用户 %.0f%% · 系统 %.0f%%", math.Round(l.CPU.UserPercent), math.Round(l.CPU.SystemPercent))
			}
			if l.CPU.Load != nil {
				return "负载 " + FormatLoad(*l.CPU.Load)
			}
			return "实时占用"
		},
	})

	memGauge := miniGaugeTile(cx, miniGaugeSpec{
		Title: "内存",
		Tint:  pal.ChartMemory,
		Frac:  func() float64 { return c.memoryStats().Percent / 100 },
		Value: func() string {
			if l := p.s.Latest(); l == nil || l.Memory == nil {
				return "—"
			}
			return fmt.Sprintf("%.0f%%", math.Round(c.memoryStats().Percent))
		},
		Sub: func() string {
			l := p.s.Latest()
			if l == nil || l.Memory == nil {
				return "正在采集…"
			}
			s := FormatBytes(float64(l.Memory.Used)) + " / " + FormatBytes(float64(l.Memory.Total))
			if l.Memory.Pressure != "" {
				s += " · " + PressureText(l.Memory.Pressure)
			}
			return s
		},
	})

	netTile := miniRateTile(cx, "网络", pal.ChartNetDown, pal.ChartNetUp,
		func() string {
			if l := p.s.Latest(); l == nil || l.Network == nil {
				return "↓ —"
			}
			return "↓ " + FormatRate(c.network().DownloadPerSec)
		},
		func() string {
			if l := p.s.Latest(); l == nil || l.Network == nil {
				return "↑ —"
			}
			return "↑ " + FormatRate(c.network().UploadPerSec)
		},
	)

	diskGauge := miniGaugeTile(cx, miniGaugeSpec{
		Title: "磁盘",
		Tint:  pal.ChartDiskRead,
		Frac:  func() float64 { return DiskUsedPercent(c.diskUsage()) / 100 },
		Value: func() string {
			if l := p.s.Latest(); l == nil || l.Disk == nil {
				return "—"
			}
			return fmt.Sprintf("%.0f%%", math.Round(DiskUsedPercent(c.diskUsage())))
		},
		Sub: func() string {
			l := p.s.Latest()
			if l == nil || l.Disk == nil {
				return "正在采集…"
			}
			if l.DiskIO != nil {
				return "读 " + FormatRate(l.DiskIO.ReadPerSec) + " · 写 " + FormatRate(l.DiskIO.WritePerSec)
			}
			return FormatBytes(float64(l.Disk.Free)) + " 可用"
		},
	})

	headChildren := []core.Node{
		core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
			Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 4, Background: pal.PressureNormal}},
				core.Text{
					Content: "实时性能指示器",
					Style: core.Style{
						FontFamily: kit.FontFace(kit.Semibold),
						FontWeight: kit.FaceWeight(kit.Semibold),
						FontSize:   kit.FontBody,
						Color:      pal.Text,
					},
				},
			},
		},
	}
	if runtime.GOOS == "darwin" {
		headChildren = append(headChildren, core.View{
			Role:   core.RoleLink,
			Label:  "配置菜单栏指示器",
			TestID: "indicator-settings-link",
			OnPress: func(core.PressEvent) {
				if n := nav.Use(cx); n != nil {
					n.GoSettings(nav.SettingsHealth)
				}
			},
			Style: core.Style{
				FontFamily:   kit.FontSans,
				FontSize:     kit.FontSmall,
				Color:        pal.Warning,
				Cursor:       core.CursorPointer,
				Hover:        &core.Style{Color: pal.TextLinkHover, TextDecoration: core.TextDecorationUnderline},
				FocusVisible: kit.FocusRingOf(pal, 2, 2),
			},
			Children: []core.Node{core.Text{Content: "配置菜单栏指示器"}},
		})
	}

	head := core.View{
		Style: core.Style{
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifySpaceBetween,
			Gap:            12,
		},
		Children: headChildren,
	}

	tiles := core.View{
		Style: core.Style{
			Display:             core.DisplayGrid,
			GridTemplateColumns: "repeat(auto-fit, minmax(195px, 1fr))",
			Gap:                 10,
		},
		Children: []core.Node{cpuGauge, memGauge, netTile, diskGauge},
	}

	return core.View{
		Role:   core.RoleRegion,
		Label:  "实时性能指示器",
		TestID: "performance-strip",
		Children: []core.Node{
			kit.Card{
				Padding:  core.Symmetric(14, 18),
				Gap:      12,
				Children: []core.Node{head, tiles},
			},
		},
	}
}

type miniGaugeSpec struct {
	Title string
	Tint  core.Color
	Frac  func() float64
	Value func() string
	Sub   func() string
}

func miniGaugeTile(cx *core.Scope, sp miniGaugeSpec) core.Node {
	pal := kit.PaletteOf(cx)
	const dialSize core.Points = 44
	dial := core.Canvas{
		Style: core.Style{Width: core.Pt(dialSize), Height: core.Pt(dialSize), FlexShrink: core.NoShrink},
		Draw: func(d *core.Drawing, sz core.Size) {
			cxp, cyp := float32(sz.Width)/2, float32(sz.Height)/2
			r := float32(min(sz.Width, sz.Height))/2 - 4
			const (
				start = float32(0.75 * math.Pi)
				span  = float32(1.5 * math.Pi)
			)
			d.SetLineWidth(4.5).SetLineCap(core.CapRound)
			d.BeginPath().Arc(cxp, cyp, r, start, start+span, false).SetStrokeColor(pal.CoreBarTrack).Stroke()
			f := sp.Frac()
			if math.IsNaN(f) || f < 0 {
				f = 0
			}
			if f > 1 {
				f = 1
			}
			if f > 0.005 {
				d.BeginPath().Arc(cxp, cyp, r, start, start+span*float32(f), false).SetStrokeColor(sp.Tint).Stroke()
			}
		},
	}
	return core.View{
		Style: core.Style{
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			Gap:          10,
			Padding:      core.Symmetric(10, 12),
			CornerRadius: 10,
			Background:   pal.SurfaceCardMuted,
			BorderWidth:  1,
			BorderColor:  pal.BorderSubtle,
			MinWidth:     core.Pt(0),
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width:          core.Pt(dialSize),
					Height:         core.Pt(dialSize),
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
					FlexShrink:     core.NoShrink,
				},
				Children: []core.Node{
					dial,
					kit.Tabular(core.Text{
						ContentFunc: sp.Value,
						Style: core.Style{
							Position:   core.Absolute,
							FontFamily: kit.FontFace(kit.Bold),
							FontWeight: kit.FaceWeight(kit.Bold),
							FontSize:   11,
							Color:      pal.Text,
						},
					}),
				},
			},
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 2},
				Children: []core.Node{
					core.Text{
						Content: sp.Title,
						Style: core.Style{
							FontFamily: kit.FontFace(kit.Semibold),
							FontWeight: kit.FaceWeight(kit.Semibold),
							FontSize:   12,
							Color:      pal.Text,
						},
					},
					kit.Tabular(core.Text{
						ContentFunc:   sp.Sub,
						MaxLines:      1,
						EllipsizeMode: core.EllipsizeTail,
						Style: core.Style{
							FontFamily: kit.FontSans,
							FontSize:   11,
							Color:      pal.TextMuted,
						},
					}),
				},
			},
		},
	}
}

func miniRateTile(cx *core.Scope, title string, downTint, upTint core.Color, down, up func() string) core.Node {
	pal := kit.PaletteOf(cx)
	return core.View{
		Style: core.Style{
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			Gap:          10,
			Padding:      core.Symmetric(10, 12),
			CornerRadius: 10,
			Background:   pal.SurfaceCardMuted,
			BorderWidth:  1,
			BorderColor:  pal.BorderSubtle,
			MinWidth:     core.Pt(0),
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width:          core.Pt(44),
					Height:         core.Pt(44),
					CornerRadius:   22,
					Background:     withAlpha(downTint, 0.14),
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
					FlexShrink:     core.NoShrink,
				},
				Children: []core.Node{
					kit.Glyph{Name: "network", Size: 18, Color: downTint, StrokeWidth: 1.8},
				},
			},
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 2},
				Children: []core.Node{
					core.Text{
						Content: title,
						Style: core.Style{
							FontFamily: kit.FontFace(kit.Semibold),
							FontWeight: kit.FaceWeight(kit.Semibold),
							FontSize:   12,
							Color:      pal.Text,
						},
					},
					core.View{
						Style: core.Style{Direction: core.Row, Gap: 8},
						Children: []core.Node{
							kit.Tabular(core.Text{ContentFunc: down, Style: core.Style{FontFamily: kit.FontSans, FontSize: 11, Color: downTint}}),
							kit.Tabular(core.Text{ContentFunc: up, Style: core.Style{FontFamily: kit.FontSans, FontSize: 11, Color: upTint}}),
						},
					},
				},
			},
		},
	}
}

// memoryBreakdownRow shows App / Wired / Compressed / Cached buckets when available on the platform.
func memoryBreakdownRow(pal kit.Palette, mem func() sysinfo.MemoryStats) core.Node {
	has := func() bool {
		m := mem()
		return m.App > 0 || m.Wired > 0 || m.Compressed > 0
	}
	return core.Show{
		When: has,
		Then: func(*core.Scope) core.Node {
			return legend(pal,
				legendItem{pal.ChartMemory, func() string { return "App " + FormatBytes(float64(mem().App)) }},
				legendItem{pal.ChartCPU, func() string { return "联动 " + FormatBytes(float64(mem().Wired)) }},
				legendItem{pal.ChartNetDown, func() string { return "压缩 " + FormatBytes(float64(mem().Compressed)) }},
				legendItem{pal.TextMuted, func() string { return "缓存 " + FormatBytes(float64(mem().Cached)) }},
			)
		},
	}
}
