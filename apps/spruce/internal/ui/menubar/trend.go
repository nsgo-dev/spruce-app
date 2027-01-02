package menubar

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/menubar/locales"
	"spruce/apps/spruce/internal/ui/pages/health"
)

var panelKinds = []Kind{KindDashboard, KindCPU, KindMemory, KindGPU, KindDisk, KindNetwork, KindTemperature, KindBattery}

// metricInfo is what a metric is called, in full and as the three letters that stand beside its instrument in the menu bar, and the glyph of its tab.
type metricInfo struct{ name, mark, glyph string }

func indicatorInfo(cx *core.Scope, k Kind) metricInfo {
	return map[Kind]metricInfo{
		KindDashboard:   {name: locales.For(cx).DashboardTitle(), glyph: "dashboard"},
		KindCPU:         {"CPU", "CPU", "cpu"},
		KindMemory:      {locales.For(cx).Memory(), "MEM", "memory"},
		KindGPU:         {"GPU", "GPU", "gpu"},
		KindDisk:        {locales.For(cx).Disk(), "SSD", "disk"},
		KindNetwork:     {locales.For(cx).Network(), "NET", "network"},
		KindTemperature: {name: locales.For(cx).Hottest(), glyph: "thermometer"},
		KindBattery:     {name: locales.For(cx).Battery(), glyph: "battery"},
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

// The parts of an indicator, in points. The menu bar is at least 22 points high.
const (
	markWidth   = 6
	glyphWidth  = 14
	markHeight  = 18
	ringWidth   = 16
	chartWidth  = 29
	chartHeight = 16
	arrowWidth  = 6
	partGap     = 4
	letterPitch = 6.5
	// statusSpan is the time of a chart, a minute, so that it follows what happens now.
	statusSpan = time.Minute
)

// barLook is the colours of an indicator: the ink of the menu bar for what is read, and for what is drawn those of the panel that it opens, so that both are one instrument. The menu bar chooses its own foreground, whatever the window's appearance is.
type barLook struct {
	look
	ink core.Color
}

func barLookOf(p kit.Palette) barLook {
	b := barLook{look: lookOf(p), ink: core.RGB(0xffffff)}
	rest := float32(.28)
	if !p.Dark {
		// The same hues, deep enough for a light menu bar.
		b.ink = core.RGB(0x151518)
		b.main, b.second, b.third, b.warning = core.RGB(0x0098bd), core.RGB(0xe0302f), core.RGB(0x6a42e6), core.RGB(0xc97700)
		rest = .2
	}
	if p.HighContrast {
		rest = .6
	}
	b.rest = withAlpha(b.ink, rest)
	return b
}

// letters draws the capitals of the names in a cell of 5 by 5 points. A font made this small is either too narrow or too thin to read.
var letters = map[rune]func(d *core.Drawing){
	'C': func(d *core.Drawing) {
		d.MoveTo(4.5, 1.5).QuadTo(4.2, .5, 3, .5).LineTo(2.2, .5).QuadTo(.5, .5, .5, 2.5).QuadTo(.5, 4.5, 2.2, 4.5).LineTo(3, 4.5).QuadTo(4.2, 4.5, 4.5, 3.5)
	},
	'D': func(d *core.Drawing) {
		d.MoveTo(.5, .5).LineTo(2.5, .5).QuadTo(4.5, .5, 4.5, 2.5).QuadTo(4.5, 4.5, 2.5, 4.5).LineTo(.5, 4.5).ClosePath()
	},
	'E': func(d *core.Drawing) {
		d.MoveTo(4.7, .5).LineTo(.5, .5).LineTo(.5, 4.5).LineTo(4.7, 4.5).MoveTo(.5, 2.5).LineTo(4.3, 2.5)
	},
	'G': func(d *core.Drawing) {
		d.MoveTo(4.5, 1.3).QuadTo(4.1, .5, 3, .5).LineTo(2.2, .5).QuadTo(.5, .5, .5, 2.5).QuadTo(.5, 4.5, 2.2, 4.5).LineTo(2.8, 4.5).QuadTo(4.5, 4.5, 4.5, 2.7).LineTo(2.7, 2.7)
	},
	'M': func(d *core.Drawing) {
		d.MoveTo(.5, 5).LineTo(.5, .6).LineTo(2.5, 3.2).LineTo(4.5, .6).LineTo(4.5, 5)
	},
	'N': func(d *core.Drawing) { d.MoveTo(.5, 5).LineTo(.5, .5).LineTo(4.5, 4.5).LineTo(4.5, 0) },
	'P': func(d *core.Drawing) {
		d.MoveTo(.5, 5).LineTo(.5, .5).LineTo(3.1, .5).QuadTo(4.5, .5, 4.5, 1.8).QuadTo(4.5, 3.1, 3.1, 3.1).LineTo(.5, 3.1)
	},
	'S': func(d *core.Drawing) {
		d.MoveTo(4.4, .5).LineTo(1.7, .5).QuadTo(.5, .5, .5, 1.5).QuadTo(.5, 2.5, 1.7, 2.5).LineTo(3.3, 2.5).QuadTo(4.5, 2.5, 4.5, 3.5).QuadTo(4.5, 4.5, 3.3, 4.5).LineTo(.6, 4.5)
	},
	'T': func(d *core.Drawing) { d.MoveTo(0, .5).LineTo(5, .5).MoveTo(2.5, .5).LineTo(2.5, 5) },
	'U': func(d *core.Drawing) {
		d.MoveTo(.5, 0).LineTo(.5, 2.7).QuadTo(.5, 4.5, 2.5, 4.5).QuadTo(4.5, 4.5, 4.5, 2.7).LineTo(4.5, 0)
	},
}

// upright is a name of three letters under each other, as high as the instruments beside it.
func upright(name string, b barLook) core.Node {
	return core.Canvas{ElementsHidden: true, Style: core.Style{Width: core.Pt(markWidth), Height: core.Pt(markHeight), FlexShrink: core.NoShrink}, Draw: func(d *core.Drawing, _ core.Size) {
		d.SetLineWidth(1).SetStrokeColor(b.ink).SetLineJoin(core.JoinRound)
		for i, r := range name {
			d.Save().Translate(0, float32(i)*letterPitch).BeginPath()
			letters[r](d)
			d.Stroke().Restore()
		}
	}}
}

// strip is a small chart as the panels draw theirs, without a ground of its own.
func strip(draw func(d *core.Drawing, w, h float32)) core.Node {
	return core.Canvas{ElementsHidden: true, Style: core.Style{Width: core.Pt(chartWidth), Height: core.Pt(chartHeight), FlexShrink: core.NoShrink}, Draw: func(d *core.Drawing, size core.Size) {
		draw(d, float32(size.Width), float32(size.Height))
	}}
}

// trail is the last minute of k in bars of the parts that its panel shows, over a dotted line where nothing was read yet.
func trail(st *state, k Kind, b barLook) core.Node {
	const pitch = 3
	return strip(func(d *core.Drawing, w, h float32) {
		samples := st.samples.Get()
		if k == KindNetwork || k == KindDisk {
			d.SetFillColor(b.rest).FillRect(0, h/2-.5, w, 1)
			flowBars(d, b.look, samples, k, w, h, pitch, statusSpan)
			return
		}
		d.SetFillColor(b.rest)
		for x := float32(0); x < w; x += pitch {
			d.FillRect(x, h-1, pitch-1, 1)
		}
		var parts []part
		switch k {
		case KindCPU:
			parts = cpuParts(samples, b.look)
		case KindMemory:
			parts = memoryParts(samples, b.look)
		default:
			parts = []part{{values: metricValues(samples, k, len(samples)), tint: b.main}}
		}
		bars(d, samples, parts, w, h, h, pitch, statusSpan)
	})
}

// shares are the parts of the ring of k.
func (b barLook) shares(k Kind, v *sysinfo.Vitals) []share {
	switch {
	case v == nil:
		return nil
	case k == KindMemory:
		var list []share
		for _, p := range memoryParts([]sysinfo.Vitals{*v}, b.look) {
			list = append(list, share{p.values[0], p.tint})
		}
		return list
	case k == KindDisk && v.Disk != nil:
		return []share{{health.DiskUsedPercent(*v.Disk) / 100, b.main}}
	case k == KindDisk:
		return nil
	}
	return []share{{scalar(k, v) / 100, b.main}}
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
		tint := b.main
		if health.BatteryLevel(*v.Battery) != health.LevelNormal {
			tint = b.warning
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
			return b.rest
		}
		d.BeginPath().MoveTo(0, 7).LineTo(3, 2).LineTo(6, 7).ClosePath().SetFillColor(tint(false, b.second)).Fill()
		d.BeginPath().MoveTo(0, 11).LineTo(3, 16).LineTo(6, 11).ClosePath().SetFillColor(tint(true, b.main)).Fill()
	}}
}

type statusLayout struct{ font, space core.Points }

// reserve is the room for the longest reading of k.
func (l statusLayout) reserve(k Kind) core.Points {
	switch k {
	case KindNetwork, KindDisk:
		return 39 + l.font*4
	case KindTemperature:
		return 32 + l.font*3
	}
	return 36 + l.font*3
}

// width is fixed for a style, so that the neighbours never move as a reading changes.
func (l statusLayout) width(k Kind, style string) core.Points {
	w := core.Points(markWidth)
	switch k {
	case KindBattery:
		w = 9
	case KindTemperature:
		w = glyphWidth
	}
	add := func(part core.Points) { w += partGap + part }
	switch style {
	case settings.TrayStyleIcon:
		switch k {
		case KindBattery:
		case KindNetwork:
			add(arrowWidth)
		case KindCPU:
			add(chartWidth)
		default:
			add(ringWidth)
		}
	case settings.TrayStyleChart:
		add(chartWidth)
	default:
		if style == settings.TrayStyleTrend {
			add(chartWidth)
		}
		if k == KindNetwork || k == KindDisk {
			add(arrowWidth)
		}
		add(l.reserve(k))
	}
	return w + 2 + l.space
}

func (l statusLayout) indicator(cx *core.Scope, k Kind, st *state, style string) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		b := barLookOf(kit.PaletteOf(cx))
		text := func(read func() string, size core.Points, weight core.FontWeight) core.Text {
			return core.Text{ContentFunc: read, MaxLines: 1, Style: core.Style{FontSize: size, FontWeight: weight, FontVariant: core.FontTabularNums, Color: b.ink, WhiteSpace: core.WhiteSpaceNoWrap, LineHeightMultiple: 1}}
		}
		flow := k == KindNetwork || k == KindDisk
		value := func() core.Node {
			box := core.View{Style: core.Style{Width: core.Pt(l.reserve(k)), FlexShrink: core.NoShrink}}
			if flow {
				for _, first := range []bool{false, true} {
					t := text(func() string { return flowValue(k, st.latest(), first) }, 9+l.font*.5, kit.Medium)
					box.Children = append(box.Children, core.View{Style: core.Style{Height: core.Pt(10), AlignItems: core.AlignEnd, JustifyContent: core.JustifyCenter}, Children: []core.Node{t}})
				}
				return box
			}
			// A reading stays beside its name or its chart, and what is left of its room lies behind it.
			box.Style.AlignItems = core.AlignStart
			box.Children = []core.Node{text(func() string {
				s := []rune(statusReading(k, st.latest()))
				if l.space < 0 && len(s) > 3 {
					// There is no room for the unit after three digits, and the name or the glyph tells it.
					s = s[:3]
				}
				return string(s)
			}, 13+l.font, kit.Medium)}
			return box
		}
		var nodes []core.Node
		switch k {
		case KindBattery:
			nodes = append(nodes, batteryMark(st, b))
		case KindTemperature:
			nodes = append(nodes, kit.Glyph{Name: "thermometer", Size: glyphWidth, Color: b.ink})
		default:
			nodes = append(nodes, upright(indicatorInfo(cx, k).mark, b))
		}
		switch style {
		case settings.TrayStyleIcon:
			switch k {
			case KindBattery:
			case KindCPU:
				nodes = append(nodes, strip(func(d *core.Drawing, w, h float32) {
					if v := st.latest(); v != nil && v.CPU != nil {
						coreBars(d, v.CPU.PerCore, 0, 0, w, h, b.main)
					}
				}))
			case KindNetwork:
				nodes = append(nodes, arrows(st, k, b))
			default:
				nodes = append(nodes, ring(b.look, ringWidth, 3, func() []share { return b.shares(k, st.latest()) }))
			}
		case settings.TrayStyleChart:
			nodes = append(nodes, trail(st, k, b))
		default:
			if style == settings.TrayStyleTrend {
				nodes = append(nodes, trail(st, k, b))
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
