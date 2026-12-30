package menubar

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/menubar/locales"
)

// indicatorColors holds Spruce's cohesive telemetry palette (amber/violet/emerald/cyan aligned with kit.Palette).
type indicatorColors struct {
	cpuUser    core.Color
	cpuSys     core.Color
	coreCool   core.Color
	coreWarm   core.Color
	coreHot    core.Color
	memApp     core.Color
	memWired   core.Color
	memComp    core.Color
	memCached  core.Color
	memAvail   core.Color
	netDown    core.Color
	netUp      core.Color
	diskRead   core.Color
	diskWrite  core.Color
	gaugeTrack core.Color
	cardBg     core.Color
	cardBorder core.Color
	divider    core.Color
	badgeOKBg  core.Color
	badgeOKFg  core.Color
	badgeWarn  core.Color
	badgeCrit  core.Color
}

func colorsFor(pal kit.Palette) indicatorColors {
	c := indicatorColorsOf(pal)
	if pal.HighContrast {
		c.memAvail, c.gaugeTrack, c.cardBg, c.cardBorder, c.divider = pal.MeterTrack, pal.MeterTrack, pal.SurfaceCard, pal.BorderCard, pal.BorderSubtle
		c.cpuUser, c.coreWarm, c.memWired = pal.ChartCPU, pal.ChartCPU, pal.ChartCPU
		c.netDown, c.netUp, c.diskRead, c.diskWrite = pal.ChartNetDown, pal.ChartNetUp, pal.ChartDiskRead, pal.ChartDiskWrite
		c.badgeOKBg, c.badgeOKFg, c.badgeWarn, c.badgeCrit = pal.BadgeBg, pal.PressureNormal, pal.Warning, pal.Danger
	}
	return c
}

func indicatorColorsOf(pal kit.Palette) indicatorColors {
	if pal.Dark {
		return indicatorColors{
			cpuUser:    pal.Accent,
			cpuSys:     core.RGB(0xf97362),
			coreCool:   core.RGB(0x34d399),
			coreWarm:   pal.Accent,
			coreHot:    core.RGB(0xf87171),
			memApp:     core.RGB(0xa78bfa),
			memWired:   pal.Accent,
			memComp:    core.RGB(0x38bdf8),
			memCached:  core.RGB(0x9ca3af),
			memAvail:   core.RGBA(0xffffff, 0.10),
			netDown:    core.RGB(0x60a5fa),
			netUp:      core.RGB(0x34d399),
			diskRead:   core.RGB(0x22d3ee),
			diskWrite:  core.RGB(0xf472b6),
			gaugeTrack: core.RGBA(0xffffff, 0.11),
			cardBg:     core.RGBA(0xffffff, 0.065),
			cardBorder: core.RGBA(0xffffff, 0.11),
			divider:    core.RGBA(0xffffff, 0.09),
			badgeOKBg:  core.RGBA(0x34d399, 0.16),
			badgeOKFg:  core.RGB(0x34d399),
			badgeWarn:  pal.Warning,
			badgeCrit:  pal.Danger,
		}
	}
	return indicatorColors{
		cpuUser:    core.RGB(0xd97706),
		cpuSys:     core.RGB(0xe11d48),
		coreCool:   core.RGB(0x10b981),
		coreWarm:   core.RGB(0xd97706),
		coreHot:    core.RGB(0xdc2626),
		memApp:     core.RGB(0x7c3aed),
		memWired:   core.RGB(0xd97706),
		memComp:    core.RGB(0x0284c7),
		memCached:  core.RGB(0x6b7280),
		memAvail:   core.RGBA(0x2e1740, 0.08),
		netDown:    core.RGB(0x2563eb),
		netUp:      core.RGB(0x059669),
		diskRead:   core.RGB(0x0891b2),
		diskWrite:  core.RGB(0xdb2777),
		gaugeTrack: core.RGBA(0x2e1740, 0.10),
		cardBg:     core.RGBA(0xffffff, 0.56),
		cardBorder: core.RGBA(0x2e1740, 0.09),
		divider:    core.RGBA(0x2e1740, 0.08),
		badgeOKBg:  core.RGBA(0x059669, 0.12),
		badgeOKFg:  core.RGB(0x047857),
		badgeWarn:  core.RGB(0xb45309),
		badgeCrit:  core.RGB(0xb91c1c),
	}
}

// cockpitCard wraps a popover section in Spruce's signature translucent glass surface.
func cockpitCard(cx *core.Scope, children ...core.Node) core.Node {
	c := colorsFor(kit.PaletteOf(cx))
	return core.View{
		Style: core.Style{
			Padding:      core.Symmetric(12, 13),
			CornerRadius: 12,
			Background:   c.cardBg,
			BorderWidth:  1,
			BorderColor:  c.cardBorder,
			Gap:          10,
		},
		Children: children,
	}
}

// arcGauge renders a 270-degree precision dial with a centered headline value and small caption.
func arcGauge(cx *core.Scope, fraction func() float64, tint core.Color, value, unit func() string) core.Node {
	pal := kit.PaletteOf(cx)
	c := colorsFor(pal)
	const size core.Points = 72
	dial := core.Canvas{
		Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Width: core.Pt(size), Height: core.Pt(size)},
		Draw: func(d *core.Drawing, sz core.Size) {
			cxp, cyp := float32(sz.Width)/2, float32(sz.Height)/2
			r := float32(min(sz.Width, sz.Height))/2 - 5
			const (
				start = float32(0.75 * math.Pi)
				span  = float32(1.5 * math.Pi)
			)
			d.SetLineWidth(6).SetLineCap(core.CapRound)
			d.BeginPath().Arc(cxp, cyp, r, start, start+span, false).SetStrokeColor(c.gaugeTrack).Stroke()
			f := float32(clamp01(fraction()))
			if f > 0.005 {
				d.BeginPath().Arc(cxp, cyp, r, start, start+span*f, false).SetStrokeColor(tint).Stroke()
			}
		},
	}
	center := core.View{
		Style: core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		Children: []core.Node{
			kit.Tabular(core.Text{
				ContentFunc: value,
				Style: core.Style{
					FontFamily:      kit.FontSans(),
					FontWeight:      kit.Bold,
					FontSize:        17,
					LetterSpacingEm: -0.02,
					Color:           pal.Text,
				},
			}),
			// The dial leaves the caption little room, so a longer one is drawn smaller.
			core.Text{
				ContentFunc:          unit,
				MaxLines:             1,
				AdjustsFontSizeToFit: true,
				MinimumFontScale:     0.6,
				Style: core.Style{
					MaxWidth:   core.Pt(size - 16),
					FontFamily: kit.FontSans(),
					FontWeight: kit.Medium,
					FontSize:   9.5,
					Color:      pal.TextMuted,
				},
			},
		},
	}
	return core.View{
		Style: core.Style{
			Width:          core.Pt(size),
			Height:         core.Pt(size),
			FlexShrink:     core.NoShrink,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
		},
		Children: []core.Node{dial, center},
	}
}

// statusPill renders a compact rounded status badge.
func statusPill(text string, bg, fg core.Color) core.Node {
	return core.View{
		Style: core.Style{
			Padding:      core.Symmetric(2, 7),
			CornerRadius: 9,
			Background:   bg,
			FlexShrink:   core.NoShrink,
		},
		Children: []core.Node{
			core.Text{
				Content: text,
				Style: core.Style{
					FontFamily: kit.FontSans(),
					FontWeight: kit.Medium,
					FontSize:   10.5,
					Color:      fg,
				},
			},
		},
	}
}

// coreHeatmap renders a compact grid of rounded chip tiles, each filling from the bottom with temperature-coded color (cool emerald -> warm amber -> hot coral).
func coreHeatmap(cx *core.Scope, perCore func() []float64, effCount func() int) core.Node {
	pal := kit.PaletteOf(cx)
	c := colorsFor(pal)
	return core.Canvas{
		Style: core.Style{Height: core.Pt(30), MinWidth: core.Pt(0), FlexShrink: core.NoShrink},
		Draw: func(d *core.Drawing, size core.Size) {
			cores := perCore()
			n := len(cores)
			if n == 0 || size.Width <= 0 || size.Height <= 0 {
				return
			}
			eff := effCount()
			gap := float32(3.5)
			if n > 12 {
				gap = 2.5
			}
			tileW := (float32(size.Width) - gap*float32(n-1)) / float32(n)
			tileH := float32(size.Height)
			r := min(float32(4.5), tileW/2)

			for i, pct := range cores {
				x := float32(i) * (tileW + gap)
				fillRoundRect(d, x, 0, tileW, tileH, r, c.gaugeTrack)

				frac := float32(clamp01(pct / 100))
				fillH := tileH * frac
				if fillH >= 2 {
					col := c.coreCool
					switch {
					case pct >= 80:
						col = c.coreHot
					case pct >= 45:
						col = c.coreWarm
					}
					fillRoundRect(d, x, tileH-fillH, tileW, fillH, min(r, fillH/2), col)
				}
				// Subtle top notch for efficiency cores on Apple Silicon
				if eff > 0 && i < eff && tileW >= 8 {
					fillRoundRect(d, x+tileW*0.3, 2.5, tileW*0.4, 2, 1, withAlpha(pal.TextMuted, 0.55))
				}
			}
		},
	}
}

// barSegment is one slice of a horizontal segmented bar.
type barSegment struct {
	Fraction float64
	Color    core.Color
}

// segmentBar renders a rounded horizontal bar split into colored segments.
func segmentBar(cx *core.Scope, segments func() []barSegment) core.Node {
	pal := kit.PaletteOf(cx)
	track := colorsFor(pal).memAvail
	return core.Canvas{
		Style: core.Style{Height: core.Pt(8), MinWidth: core.Pt(0), FlexShrink: core.NoShrink},
		Draw: func(d *core.Drawing, size core.Size) {
			w, h := float32(size.Width), float32(size.Height)
			if w <= 0 || h <= 0 {
				return
			}
			r := h / 2
			fillRoundRect(d, 0, 0, w, h, r, track)
			segs := segments()
			const gap float32 = 2
			x := float32(0)
			for _, seg := range segs {
				f := clamp01(seg.Fraction)
				if f <= 0.002 {
					continue
				}
				sw := float32(f) * w
				if x > 0 {
					x += gap
					sw -= gap
				}
				if sw < 2 {
					continue
				}
				if x+sw > w {
					sw = w - x
				}
				fillRoundRect(d, x, 0, sw, h, min(r, sw/2), seg.Color)
				x += sw
			}
		},
	}
}

// chipStat renders a compact label+dot+value cell for 2x2 breakdown grids.
func chipStat(cx *core.Scope, dot core.Color, label string, value func() string) core.Node {
	pal := kit.PaletteOf(cx)
	return core.View{
		Style: core.Style{
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifySpaceBetween,
			Gap:            6,
			FlexGrow:       1,
			MinWidth:       core.Pt(0),
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5, MinWidth: core.Pt(0), FlexShrink: core.Shrink(1)},
				Children: []core.Node{
					core.View{Style: core.Style{Width: core.Pt(6), Height: core.Pt(6), CornerRadius: 3, Background: dot, FlexShrink: core.NoShrink}},
					core.Text{
						Content: label,
						Style:   core.Style{FontFamily: kit.FontSans(), FontSize: 11.5, Color: pal.TextMuted, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
					},
				},
			},
			kit.Tabular(core.Text{
				ContentFunc: value,
				Style: core.Style{
					FontFamily: kit.FontSans(),
					FontWeight: kit.Medium,
					FontSize:   11.5,
					Color:      pal.Text,
					FlexShrink: core.NoShrink,
				},
			}),
		},
	}
}

// kvRow renders a muted-label / right-aligned value pair.
func kvRow(cx *core.Scope, label string, value func() string) core.Node {
	pal := kit.PaletteOf(cx)
	return core.View{
		Style: core.Style{
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifySpaceBetween,
			Gap:            8,
		},
		Children: []core.Node{
			core.Text{
				Content: label,
				Style:   core.Style{FontFamily: kit.FontSans(), FontSize: 11.5, Color: pal.TextMuted, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
			},
			kit.Tabular(core.Text{
				ContentFunc: value,
				Style:       core.Style{FontFamily: kit.FontSans(), FontWeight: kit.Medium, FontSize: 11.5, Color: pal.Text, FlexShrink: core.NoShrink},
			}),
		},
	}
}

// sectionHeading renders a compact section title with optional right-aligned subtitle.
func sectionHeading(cx *core.Scope, title string, right func() string) core.Node {
	pal := kit.PaletteOf(cx)
	children := []core.Node{
		core.Text{
			Content: title,
			Style: core.Style{
				FontFamily: kit.FontSans(),
				FontWeight: kit.Semibold,
				FontSize:   11,
				Color:      pal.TextSecondary,
				FlexShrink: core.Shrink(1),
				MinWidth:   core.Pt(0),
			},
		},
	}
	if right != nil {
		children = append(children, kit.Tabular(core.Text{
			ContentFunc: right,
			Style:       core.Style{FontFamily: kit.FontSans(), FontSize: 11, Color: pal.TextMuted, TextAlign: core.TextAlignEnd, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
		}))
	}
	return core.View{
		Style: core.Style{
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifySpaceBetween,
			Gap:            8,
		},
		Children: children,
	}
}

// processBars renders up to 5 top processes with a soft inline usage bar behind each row so the heaviest consumer jumps out at a glance.
func processBars(cx *core.Scope, items func() []sysinfo.ProcessUsage, tint core.Color, weight func(sysinfo.ProcessUsage) float64, formatVal func(sysinfo.ProcessUsage) string) core.Node {
	pal := kit.PaletteOf(cx)
	return core.Dynamic(func(*core.Scope) core.Node {
		list := items()
		if len(list) == 0 {
			return core.Text{
				ContentFunc: func() string { return locales.For(cx).ProcessesPending() },
				Style:       core.Style{FontFamily: kit.FontSans(), FontSize: 11.5, Color: pal.TextMuted},
			}
		}
		limit := min(len(list), 5)
		topW := 0.0
		for _, p := range list[:limit] {
			if w := weight(p); w > topW {
				topW = w
			}
		}
		rows := make([]core.Node, 0, limit)
		for _, p := range list[:limit] {
			share := 0.0
			if topW > 0 {
				share = clamp01(weight(p) / topW)
			}
			bgBar := core.View{
				Style: core.Style{
					Position:     core.Absolute,
					Left:         core.Pt(0),
					Top:          core.Pt(0),
					Bottom:       core.Pt(0),
					Width:        core.Pct(float32(share * 100)),
					CornerRadius: 6,
					Background:   withAlpha(tint, 0.13),
				},
			}
			rowContent := core.View{
				Style: core.Style{
					Direction:      core.Row,
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifySpaceBetween,
					Gap:            8,
					Padding:        core.Symmetric(4, 7),
				},
				Children: []core.Node{
					core.Text{
						Content:  p.Name,
						MaxLines: 1,
						Style: core.Style{
							FontFamily: kit.FontSans(),
							FontSize:   11.5,
							Color:      pal.Text,
							FlexShrink: core.Shrink(1),
							MinWidth:   core.Pt(0),
						},
					},
					kit.Tabular(core.Text{
						Content: formatVal(p),
						Style: core.Style{
							FontFamily: kit.FontSans(),
							FontWeight: kit.Medium,
							FontSize:   11.5,
							Color:      pal.TextSecondary,
							FlexShrink: core.NoShrink,
						},
					}),
				},
			}
			rows = append(rows, core.View{
				Style:    core.Style{Position: core.Relative, CornerRadius: 6, Overflow: core.Hidden},
				Children: []core.Node{bgBar, rowContent},
			})
		}
		return core.View{Style: core.Style{Gap: 4}, Children: rows}
	})
}

// panelFooter renders Spruce's bottom bar with an amber-tinted primary action and settings button.
func panelFooter(cx *core.Scope, onOpen, onSettings func()) core.Node {
	msgs := locales.For(cx)
	pal := kit.PaletteOf(cx)
	c := colorsFor(pal)
	openBtn := core.View{
		Role:  core.RoleButton,
		Label: msgs.FooterHealth(),
		OnPress: func(core.PressEvent) {
			if onOpen != nil {
				onOpen()
			}
		},
		Style: core.Style{
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			FlexShrink:   core.Shrink(1),
			MinWidth:     core.Pt(0),
			Gap:          6,
			Padding:      core.Symmetric(6, 12),
			CornerRadius: 8,
			Background:   withAlpha(pal.Accent, 0.16),
			BorderWidth:  1,
			BorderColor:  withAlpha(pal.Accent, 0.32),
			Cursor:       core.CursorPointer,
			Hover:        &core.Style{Background: withAlpha(pal.Accent, 0.24)},
		},
		Children: []core.Node{
			kit.Glyph{Name: "page/health", Size: 13, Color: pal.Accent, StrokeWidth: 1.9},
			core.Text{
				Content: msgs.FooterHealth(),
				Style: core.Style{
					FontFamily: kit.FontSans(),
					FontWeight: kit.Semibold,
					FontSize:   11.5,
					Color:      pal.Text,
					FlexShrink: core.Shrink(1),
					MinWidth:   core.Pt(0),
				},
			},
		},
	}
	gearBtn := core.View{
		Role:  core.RoleButton,
		Label: msgs.FooterSettings(),
		OnPress: func(core.PressEvent) {
			if onSettings != nil {
				onSettings()
			}
		},
		Style: core.Style{
			Width:          core.Pt(28),
			Height:         core.Pt(28),
			FlexShrink:     core.NoShrink,
			CornerRadius:   8,
			Background:     c.cardBg,
			BorderWidth:    1,
			BorderColor:    c.cardBorder,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Cursor:         core.CursorPointer,
			Hover:          &core.Style{Background: pal.SurfaceRowHover},
		},
		Children: []core.Node{
			kit.Glyph{Name: "page/settings", Size: 14, Color: pal.TextMuted, StrokeWidth: 1.7},
		},
	}
	return core.View{
		Style: core.Style{
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifySpaceBetween,
			Gap:            8,
		},
		Children: []core.Node{openBtn, gearBtn},
	}
}

func formatCPUProcess(p sysinfo.ProcessUsage) string {
	if p.CPUPercent == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", *p.CPUPercent)
}

// fillRoundRect fills a rounded rectangle with radius r clamped to half the shorter side.
func fillRoundRect(d *core.Drawing, x, y, w, h, r float32, c core.Color) {
	if w <= 0 || h <= 0 {
		return
	}
	r = min(r, w/2, h/2)
	d.BeginPath().
		MoveTo(x+r, y).
		LineTo(x+w-r, y).
		Arc(x+w-r, y+r, r, -math.Pi/2, 0, false).
		LineTo(x+w, y+h-r).
		Arc(x+w-r, y+h-r, r, 0, math.Pi/2, false).
		LineTo(x+r, y+h).
		Arc(x+r, y+h-r, r, math.Pi/2, math.Pi, false).
		LineTo(x, y+r).
		Arc(x+r, y+r, r, math.Pi, 3*math.Pi/2, false).
		ClosePath().
		SetFillColor(c).
		Fill()
}
