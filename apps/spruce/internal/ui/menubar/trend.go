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

// metricInfo is what a metric is called, in full and as the three letters that stand on end in the menu bar.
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
	markWidth   = 6
	frameHeight = 16
	chartWidth  = 30
	arrowWidth  = 6
	partGap     = 3
)

// barLook is the colours of an indicator. The menu bar chooses its own foreground, whatever the window's appearance is.
type barLook struct {
	ink, faint, rim core.Color
	look
}

func barLookOf(p kit.Palette) barLook {
	b := barLook{ink: core.RGB(0x151518), look: lookOf(p)}
	b.rim, b.blue, b.red = withAlpha(b.ink, .28), core.RGB(0x2f86f6), core.RGB(0xe8413a)
	b.blueFill, b.redFill = b.blue, b.red
	if p.Dark {
		b.ink = core.RGB(0xffffff)
		b.rim, b.blue, b.red = withAlpha(b.ink, .42), core.RGB(0x4b9dff), core.RGB(0xff5a50)
		b.blueFill, b.redFill = b.blue, b.red
	}
	b.faint, b.grey = withAlpha(b.ink, .38), withAlpha(b.ink, .38)
	return b
}

// standing is a name of three letters under each other, which takes the least room beside a reading.
func standing(name string, ink core.Color) core.Node {
	letters := make([]core.Node, 0, len(name))
	for _, r := range name {
		letters = append(letters, core.View{Style: core.Style{Height: core.Pt(6), JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter}, Children: []core.Node{
			core.Text{Content: string(r), MaxLines: 1, Style: core.Style{FontFamily: kit.FontSans(), FontSize: 6.5, FontWeight: kit.Bold, Color: ink, LineHeightMultiple: 1}},
		}})
	}
	return core.View{AccessibilityElementsHidden: hidden, Style: core.Style{Width: core.Pt(markWidth), FlexShrink: core.NoShrink}, Children: letters}
}

// frame is a small instrument with a rim, and draw fills its inside.
func frame(b barLook, width core.Points, draw func(d *core.Drawing, x, y, w, h float32)) core.Node {
	return core.Canvas{ElementsHidden: true, Style: core.Style{Width: core.Pt(width), Height: core.Pt(frameHeight), FlexShrink: core.NoShrink}, Draw: func(d *core.Drawing, size core.Size) {
		w, h := float32(size.Width), float32(size.Height)
		d.Save().BeginPath().RoundRect(1, 1, w-2, h-2, 1).Clip()
		draw(d, 1.5, 1.5, w-3, h-3)
		d.Restore()
		d.SetLineWidth(1).SetStrokeColor(b.rim).BeginPath().RoundRect(.5, .5, w-1, h-1, 2).Stroke()
	}}
}

// gauge is a frame filled from the bottom.
func gauge(b barLook, level func() float64, tint func() core.Color) core.Node {
	return frame(b, 8, func(d *core.Drawing, x, y, w, h float32) {
		if n := level(); n > 0 {
			fill := max(1, h*float32(clamp01(n)))
			d.SetFillColor(tint()).FillRect(x, y+h-fill, w, fill)
		}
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
			tint = b.red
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
		d.BeginPath().MoveTo(0, 7).LineTo(3, 2).LineTo(6, 7).ClosePath().SetFillColor(tint(false, b.red)).Fill()
		d.BeginPath().MoveTo(0, 11).LineTo(3, 16).LineTo(6, 11).ClosePath().SetFillColor(tint(true, b.blue)).Fill()
	}}
}

type statusLayout struct{ font, space core.Points }

// reserve is the room for the longest reading of k.
func (l statusLayout) reserve(k Kind) core.Points {
	if k == KindNetwork || k == KindDisk {
		return 44 + l.font*4
	}
	return 37 + l.font*3
}

// width is fixed for a style, so that the neighbours never move as a reading changes.
func (l statusLayout) width(k Kind, style string) core.Points {
	flow := k == KindNetwork || k == KindDisk
	lead := core.Points(markWidth)
	switch k {
	case KindBattery:
		lead = 9
	case KindTemperature:
		lead = 14
	}
	w := lead + l.space + 4
	switch style {
	case settings.TrayStyleIcon:
		switch k {
		case KindBattery:
		case KindCPU:
			w += partGap + 26
		case KindNetwork:
			w += partGap + arrowWidth
		default:
			w += partGap + 8
		}
	case settings.TrayStyleChart:
		w += partGap + chartWidth
	case settings.TrayStyleTrend:
		w += partGap*2 + chartWidth + l.reserve(k)
	default:
		w += partGap + l.reserve(k)
		if flow {
			w += partGap + arrowWidth
		}
	}
	return max(w, lead)
}

func (l statusLayout) indicator(cx *core.Scope, k Kind, st *state, style string) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		b := barLookOf(kit.PaletteOf(cx))
		text := func(read func() string, size core.Points) core.Text {
			return core.Text{ContentFunc: read, MaxLines: 1, Style: core.Style{FontSize: size, FontWeight: kit.Medium, FontVariant: core.FontTabularNums, Color: b.ink, WhiteSpace: core.WhiteSpaceNoWrap, LineHeightMultiple: 1}}
		}
		flow := k == KindNetwork || k == KindDisk
		value := func() core.Node {
			if flow {
				line := func(first bool) core.Node {
					t := text(func() string { return flowValue(k, st.latest(), first) }, 9+l.font*.5)
					return core.View{Style: core.Style{Height: core.Pt(10), AlignItems: core.AlignEnd, JustifyContent: core.JustifyCenter}, Children: []core.Node{t}}
				}
				return core.View{Style: core.Style{Width: core.Pt(l.reserve(k)), FlexShrink: core.NoShrink}, Children: []core.Node{line(false), line(true)}}
			}
			t := text(func() string { return statusReading(k, st.latest()) }, 13+l.font)
			return core.View{Style: core.Style{Width: core.Pt(l.reserve(k)), FlexShrink: core.NoShrink, AlignItems: core.AlignStart}, Children: []core.Node{t}}
		}
		chart := func() core.Node {
			if flow {
				return core.Canvas{ElementsHidden: true, Style: core.Style{Width: core.Pt(chartWidth), Height: core.Pt(18), FlexShrink: core.NoShrink}, Draw: func(d *core.Drawing, size core.Size) {
					list := st.samples.Get()
					drawFlows(d, list[max(0, len(list)-chartWidth):], k, plot{width: float32(size.Width), span: chartWidth, base: float32(size.Height) / 2, height: float32(size.Height) / 2}, 1, b.look)
				}}
			}
			return frame(b, chartWidth, func(d *core.Drawing, x, y, w, h float32) {
				list := st.samples.Get()
				bands := []band{{metricValues(list, k, chartWidth), b.blue, b.blue}}
				if k == KindCPU {
					bands = cpuBands(list[max(0, len(list)-chartWidth):], b.look)
				}
				plot{left: x, width: w, span: chartWidth, base: y + h, height: h}.stack(d, bands, .75)
			})
		}
		lead := standing(indicatorInfo(cx, k).mark, b.ink)
		switch k {
		case KindBattery:
			lead = batteryMark(st, b)
		case KindTemperature:
			lead = kit.Glyph{Name: "thermometer", Size: 14, Color: b.ink}
		}
		nodes := []core.Node{lead}
		switch style {
		case settings.TrayStyleIcon:
			switch k {
			case KindBattery:
			case KindCPU:
				nodes = append(nodes, frame(b, 26, func(d *core.Drawing, x, y, w, h float32) {
					if v := st.latest(); v != nil && v.CPU != nil {
						coreBars(d, v.CPU.PerCore, x, y, w, h, b.blue, b.blue)
					}
				}))
			case KindNetwork:
				nodes = append(nodes, arrows(st, k, b))
			case KindDisk:
				nodes = append(nodes, gauge(b, func() float64 {
					if v := st.latest(); v != nil && v.Disk != nil {
						return health.DiskUsedPercent(*v.Disk) / 100
					}
					return 0
				}, func() core.Color { return b.blue }))
			default:
				nodes = append(nodes, gauge(b, func() float64 { return scalar(k, st.latest()) / 100 }, func() core.Color { return b.blue }))
			}
		case settings.TrayStyleChart:
			nodes = append(nodes, chart())
		case settings.TrayStyleTrend:
			nodes = append(nodes, chart(), value())
		default:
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
