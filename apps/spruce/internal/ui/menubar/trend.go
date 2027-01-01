package menubar

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/menubar/locales"
	"spruce/apps/spruce/internal/ui/pages/health"
)

var panelKinds = []Kind{KindDashboard, KindCPU, KindMemory, KindGPU, KindDisk, KindNetwork, KindTemperature, KindBattery}

// metricInfo is what a metric is called, in full and as the three letters over its reading in the menu bar.
type metricInfo struct{ name, mark string }

func indicatorInfo(cx *core.Scope, k Kind) metricInfo {
	return map[Kind]metricInfo{
		KindDashboard:   {name: locales.For(cx).DashboardTitle()},
		KindCPU:         {"CPU", "CPU"},
		KindMemory:      {locales.For(cx).Memory(), "MEM"},
		KindGPU:         {"GPU", "GPU"},
		KindDisk:        {locales.For(cx).Disk(), "SSD"},
		KindNetwork:     {locales.For(cx).Network(), "NET"},
		KindTemperature: {name: locales.For(cx).Hottest()},
		KindBattery:     {name: locales.For(cx).Battery()},
	}[k]
}

// A negative value is an absent counter. Keep it distinct from an idle machine.
func scalar(k Kind, v *sysinfo.Vitals) float64 {
	if v == nil {
		return -1
	}
	switch k {
	case KindCPU:
		if v.CPU != nil {
			return v.CPU.Percent
		}
	case KindMemory:
		if v.Memory != nil {
			return v.Memory.Percent
		}
	case KindGPU:
		if v.GPU != nil {
			return v.GPU.UtilizationPercent
		}
	case KindBattery:
		if v.Battery != nil && v.Battery.Present {
			return v.Battery.Percent
		}
	case KindTemperature:
		if temp, ok := v.Hottest(); ok {
			return temp
		}
	case KindNetwork:
		if v.Network != nil {
			return v.Network.DownloadPerSec + v.Network.UploadPerSec
		}
	case KindDisk:
		if v.DiskIO != nil {
			return v.DiskIO.ReadPerSec + v.DiskIO.WritePerSec
		}
	}
	return -1
}

func reading(k Kind, n float64) string {
	if n < 0 {
		return "—"
	}
	switch k {
	case KindTemperature:
		return fmt.Sprintf("%.0f°C", n)
	case KindNetwork, KindDisk:
		return formatRate(n)
	default:
		return fmt.Sprintf("%.0f%%", n)
	}
}
func metricValue(k Kind, v *sysinfo.Vitals) string { return reading(k, scalar(k, v)) }

// The parts of an indicator, in points. The menu bar is 22 points high.
const (
	markWidth   = 14
	frameHeight = 16
	// lowHeight is a chart or a gauge under a caption.
	lowHeight = 11
	// meterHeight is the lowest of them, a single level or the cores.
	meterHeight = 9
	chartWidth  = 30
	arrowWidth  = 6
	partGap     = 3
)

// barLook is the colours of an indicator: the one ink of the menu bar in a few strengths, like every other item there. The menu bar chooses its own foreground, whatever the window's appearance is.
type barLook struct {
	ink, soft, faint, rim, alert core.Color
	hue
}

func barLookOf(p kit.Palette) barLook {
	ink := core.RGB(0x151518)
	if p.Dark {
		ink = core.RGB(0xffffff)
	}
	area := func(a float32) tone { return tone{withAlpha(ink, a), withAlpha(ink, a)} }
	return barLook{ink: ink, soft: withAlpha(ink, .72), faint: withAlpha(ink, .35), rim: withAlpha(ink, .35), alert: p.Danger, hue: hue{main: area(.85), deep: area(.45), pale: area(.25)}}
}

// captioned is a reading, a chart or a gauge under its name, which takes no width of its own.
func captioned(name string, b barLook, what core.Node) core.Node {
	caption := core.Text{Content: name, MaxLines: 1, Style: core.Style{FontFamily: kit.FontSans(), FontSize: 7.5, FontWeight: kit.Semibold, LetterSpacing: .3, Color: b.soft, WhiteSpace: core.WhiteSpaceNoWrap, LineHeightMultiple: 1}}
	return core.View{Style: core.Style{AlignItems: core.AlignCenter, FlexShrink: core.NoShrink, Gap: .5}, Children: []core.Node{caption, what}}
}

// frame is a small instrument with a rim, and draw fills its inside.
func frame(b barLook, width, height core.Points, draw func(d *core.Drawing, x, y, w, h float32)) core.Node {
	return core.Canvas{ElementsHidden: true, Style: core.Style{Width: core.Pt(width), Height: core.Pt(height), FlexShrink: core.NoShrink}, Draw: func(d *core.Drawing, size core.Size) {
		w, h := float32(size.Width), float32(size.Height)
		d.Save().BeginPath().RoundRect(1, 1, w-2, h-2, 1).Clip()
		draw(d, 1.5, 1.5, w-3, h-3)
		d.Restore()
		d.SetLineWidth(1).SetStrokeColor(b.rim).BeginPath().RoundRect(.5, .5, w-1, h-1, 2).Stroke()
	}}
}

// gauge is a frame filled to level: from the bottom when it stands, from the left when it lies under a caption.
func gauge(b barLook, width, height core.Points, level func() float64) core.Node {
	return frame(b, width, height, func(d *core.Drawing, x, y, w, h float32) {
		n := float32(clamp01(level()))
		if n <= 0 {
			return
		}
		d.SetFillColor(b.main.line)
		if width > height {
			d.FillRect(x, y, max(1, w*n), h)
			return
		}
		fill := max(1, h*n)
		d.FillRect(x, y+h-fill, w, fill)
	})
}

// batteryMark is a battery on end, filled to its charge.
func batteryMark(st *state, b barLook) core.Node {
	return core.Canvas{ElementsHidden: true, Style: core.Style{Width: core.Pt(9), Height: core.Pt(17), FlexShrink: core.NoShrink}, Draw: func(d *core.Drawing, _ core.Size) {
		d.BeginPath().RoundRectCorners(2.5, 0, 4, 1.6, .8, .8, 0, 0).SetFillColor(b.ink).Fill()
		d.SetLineWidth(1).SetStrokeColor(b.ink).BeginPath().RoundRect(.5, 2, 8, 14.5, 1.6).Stroke()
		v := st.latest()
		if v == nil || !hasBattery(v) {
			return
		}
		tint := b.ink
		if health.BatteryLevel(*v.Battery) != health.LevelNormal {
			tint = b.alert
		}
		fill := max(1, 11.5*float32(clamp01(v.Battery.Percent/100)))
		d.SetFillColor(tint).FillRect(2, 15-fill, 5, fill)
	}}
}

// arrows show which way data moves now: up for what goes out, down for what comes in.
func arrows(st *state, k Kind, b barLook) core.Node {
	return core.Canvas{ElementsHidden: true, Style: core.Style{Width: core.Pt(arrowWidth), Height: core.Pt(18), FlexShrink: core.NoShrink}, Draw: func(d *core.Drawing, _ core.Size) {
		tint := func(first bool, active core.Color) core.Color {
			if flowRate(k, st.latest(), first) >= 1000 {
				return active
			}
			return b.faint
		}
		d.BeginPath().MoveTo(0, 7).LineTo(3, 2).LineTo(6, 7).ClosePath().SetFillColor(tint(false, b.ink)).Fill()
		d.BeginPath().MoveTo(0, 11).LineTo(3, 16).LineTo(6, 11).ClosePath().SetFillColor(tint(true, b.ink)).Fill()
	}}
}

type statusLayout struct{ font, space core.Points }

// captionedKind is whether the name of k stands over its reading. The others are known by a mark beside it.
func captionedKind(k Kind) bool { return k == KindCPU || k == KindMemory || k == KindGPU }

// reserve is the room for the longest reading of k.
func (l statusLayout) reserve(k Kind) core.Points {
	switch {
	case k == KindNetwork || k == KindDisk:
		return 39 + l.font*4
	case captionedKind(k):
		return 33 + l.font*3
	case k == KindTemperature:
		return 32 + l.font*3
	}
	return 36 + l.font*3
}

// width is fixed for a style, so that the neighbours never move as a reading changes.
func (l statusLayout) width(k Kind, style string) core.Points {
	w := core.Points(0)
	add := func(part core.Points) {
		if w > 0 {
			w += partGap
		}
		w += part
	}
	switch k {
	case KindBattery:
		add(9)
	case KindTemperature:
		add(markWidth)
	}
	switch style {
	case settings.TrayStyleIcon:
		switch k {
		case KindBattery:
		case KindNetwork:
			add(arrowWidth)
		case KindTemperature:
			add(8)
		default:
			add(26)
		}
	case settings.TrayStyleChart:
		add(chartWidth)
	default:
		if style == settings.TrayStyleTrend {
			add(chartWidth)
		}
		if k == KindDisk {
			add(markWidth)
		}
		if k == KindNetwork || k == KindDisk {
			add(arrowWidth)
		}
		add(l.reserve(k))
	}
	if style == settings.TrayStyleIcon || style == settings.TrayStyleChart || k == KindNetwork || k == KindDisk {
		// A single reading leaves some of its room empty, a drawing and the rates fill theirs.
		w += 4
	}
	return w + l.space
}

func (l statusLayout) indicator(cx *core.Scope, k Kind, st *state, style string) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		b := barLookOf(kit.PaletteOf(cx))
		name := indicatorInfo(cx, k).mark
		text := func(read func() string, size core.Points, weight core.FontWeight) core.Text {
			return core.Text{ContentFunc: read, MaxLines: 1, Style: core.Style{FontSize: size, FontWeight: weight, FontVariant: core.FontTabularNums, Color: b.ink, WhiteSpace: core.WhiteSpaceNoWrap, LineHeightMultiple: 1}}
		}
		flow := k == KindNetwork || k == KindDisk
		// The readings are centred in the width of the item, so what is left of it lies evenly at both sides.
		value := func() core.Node {
			if flow {
				line := func(first bool) core.Node {
					t := text(func() string { return flowValue(k, st.latest(), first) }, 9+l.font*.5, kit.Medium)
					return core.View{Style: core.Style{Height: core.Pt(10), AlignItems: core.AlignEnd, JustifyContent: core.JustifyCenter}, Children: []core.Node{t}}
				}
				return core.View{Style: core.Style{Width: core.Pt(l.reserve(k)), FlexShrink: core.NoShrink}, Children: []core.Node{line(false), line(true)}}
			}
			read := func() string {
				s := []rune(statusReading(k, st.latest()))
				if l.space < 0 && len(s) > 3 {
					// There is no room for the unit after three digits, and the name or the glyph tells it.
					s = s[:3]
				}
				return string(s)
			}
			if captionedKind(k) {
				return captioned(name, b, text(read, 11+l.font, kit.Semibold))
			}
			return text(read, 13+l.font, kit.Medium)
		}
		chart := func(height core.Points) core.Node {
			if flow {
				return core.Canvas{ElementsHidden: true, Style: core.Style{Width: core.Pt(chartWidth), Height: core.Pt(height), FlexShrink: core.NoShrink}, Draw: func(d *core.Drawing, size core.Size) {
					list := st.samples.Get()
					drawFlows(d, list[max(0, len(list)-chartWidth):], k, plot{width: float32(size.Width), span: chartWidth, base: float32(size.Height) / 2, height: float32(size.Height) / 2}, 1, b.faint, b.hue)
				}}
			}
			return frame(b, chartWidth, height, func(d *core.Drawing, x, y, w, h float32) {
				list := st.samples.Get()
				bands := []band{{metricValues(list, k, chartWidth), b.main}}
				if k == KindCPU {
					bands = cpuBands(list[max(0, len(list)-chartWidth):], b.hue)
				}
				plot{left: x, width: w, span: chartWidth, base: y + h, height: h}.stack(d, bands, .75)
			})
		}
		var nodes []core.Node
		switch k {
		case KindBattery:
			nodes = append(nodes, batteryMark(st, b))
		case KindTemperature:
			nodes = append(nodes, kit.Glyph{Name: "thermometer", Size: markWidth, Color: b.ink})
		}
		switch style {
		case settings.TrayStyleIcon:
			switch k {
			case KindBattery:
			case KindCPU:
				nodes = append(nodes, captioned(name, b, frame(b, 26, meterHeight, func(d *core.Drawing, x, y, w, h float32) {
					if v := st.latest(); v != nil && v.CPU != nil {
						coreBars(d, v.CPU.PerCore, x, y, w, h, b.main)
					}
				})))
			case KindNetwork:
				nodes = append(nodes, arrows(st, k, b))
			case KindTemperature:
				nodes = append(nodes, gauge(b, 8, frameHeight, func() float64 { return scalar(k, st.latest()) / 100 }))
			default:
				nodes = append(nodes, captioned(name, b, gauge(b, 26, meterHeight, func() float64 {
					v := st.latest()
					if k == KindDisk {
						if v == nil || v.Disk == nil {
							return 0
						}
						return health.DiskUsedPercent(*v.Disk) / 100
					}
					return scalar(k, v) / 100
				})))
			}
		case settings.TrayStyleChart:
			if name == "" {
				nodes = append(nodes, chart(frameHeight))
			} else {
				nodes = append(nodes, captioned(name, b, chart(lowHeight)))
			}
		default:
			if style == settings.TrayStyleTrend {
				nodes = append(nodes, chart(frameHeight))
			}
			if k == KindDisk {
				nodes = append(nodes, kit.Glyph{Name: "disk", Size: markWidth, Color: b.ink})
			}
			if flow {
				nodes = append(nodes, arrows(st, k, b))
			}
			nodes = append(nodes, value())
		}
		return core.View{TestID: "status-" + string(k), Style: core.Style{Width: core.Pt(l.width(k, style)), JustifyContent: core.JustifyCenter, Height: core.Pt(22), Direction: core.Row, AlignItems: core.AlignCenter, Gap: partGap}, Children: nodes}
	})
}

func statusReading(k Kind, v *sysinfo.Vitals) string {
	n := scalar(k, v)
	if k == KindTemperature && n >= 0 {
		return fmt.Sprintf("%.0f°", n)
	}
	return reading(k, n)
}

// flowValue is a rate as the menu bar shows it, short but with its unit.
func flowValue(k Kind, v *sysinfo.Vitals, first bool) string {
	value := flowRate(k, v, first)
	if value < 0 {
		return "—"
	}
	rate := compactRate(value)
	if value < 1000 && rate[len(rate)-1] == 'B' {
		return rate + "/s"
	}
	return rate + "B/s"
}

func flowRate(k Kind, v *sysinfo.Vitals, first bool) float64 {
	if v != nil {
		if k == KindNetwork && v.Network != nil {
			if first {
				return v.Network.DownloadPerSec
			}
			return v.Network.UploadPerSec
		}
		if k == KindDisk && v.DiskIO != nil {
			if first {
				return v.DiskIO.ReadPerSec
			}
			return v.DiskIO.WritePerSec
		}
	}
	return -1
}
