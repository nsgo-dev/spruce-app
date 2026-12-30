package menubar

import (
	"fmt"
	"math"
	"spruce/apps/spruce/internal/ui/menubar/locales"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
)

var panelKinds = []Kind{KindDashboard, KindCPU, KindMemory, KindGPU, KindDisk, KindNetwork, KindTemperature, KindBattery}

func indicatorInfo(cx *core.Scope, k Kind) struct{ name, glyph string } {
	return map[Kind]struct {
		name, glyph string
	}{
		KindDashboard:   {locales.For(cx).DashboardTitle(), "dashboard"},
		KindCPU:         {"CPU", "cpu"},
		KindMemory:      {locales.For(cx).Memory(), "memory"},
		KindGPU:         {"GPU", "gpu"},
		KindDisk:        {locales.For(cx).Disk(), "disk"},
		KindNetwork:     {locales.For(cx).Network(), "network"},
		KindTemperature: {locales.For(cx).Hottest(), "thermometer"},
		KindBattery:     {locales.For(cx).Battery(), "battery"},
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

func statusWidth(k Kind, trend bool) core.Points {
	if trend {
		if k == KindNetwork || k == KindDisk {
			return 86
		}
		return 69
	}
	switch k {
	case KindNetwork, KindDisk:
		return 56
	case KindTemperature:
		return 47
	default:
		return 66
	}
}

var statusNames = map[Kind]string{KindCPU: "CPU", KindMemory: "MEM", KindGPU: "GPU", KindBattery: "BAT", KindTemperature: "TEMP"}

// The angled segments echo the cuts in the Spruce mark. The menu bar chooses
// its own foreground independently of the window appearance.
func statusGauge(st *state, k Kind, ink core.Color) core.Node {
	return core.Canvas{Style: core.Style{Width: core.Pt(23), Height: core.Pt(4)}, Draw: func(d *core.Drawing, _ core.Size) {
		level := clamp01(scalar(k, st.latest())/100) * 5
		for i := range 5 {
			x := float32(i) * 4.5
			opacity := .3 + .7*clamp01(level-float64(i))
			d.BeginPath().MoveTo(x, 4).LineTo(x+2, 0).LineTo(x+5, 0).LineTo(x+3, 4).ClosePath().SetFillColor(withAlpha(ink, float32(opacity))).Fill()
		}
	}}
}

func temperatureMark(st *state, ink core.Color) core.Node {
	return core.Canvas{Style: core.Style{Width: core.Pt(11), Height: core.Pt(18)}, Draw: func(d *core.Drawing, _ core.Size) {
		d.SetLineWidth(1.5).SetLineCap(core.CapRound)
		d.BeginPath().MoveTo(3, 10).LineTo(3, 3.5).Arc(5.5, 3.5, 2.5, math.Pi, 2*math.Pi, false).LineTo(8, 10).
			Arc(5.5, 13, 4, -.9, math.Pi+.9, false).ClosePath().SetStrokeColor(ink).Stroke()
		if n := scalar(KindTemperature, st.latest()); n >= 0 {
			d.BeginPath().Arc(5.5, 13, 2, 0, 2*math.Pi, false).SetFillColor(ink).Fill()
			d.BeginPath().MoveTo(5.5, 13).LineTo(5.5, 12-8*float32(clamp01(n/100))).SetStrokeColor(ink).Stroke()
		}
	}}
}

// Reserve enough space for the largest reading so neighbours never move.
func statusIndicator(cx *core.Scope, k Kind, st *state, trend bool) core.Node {
	return statusLayout{}.indicator(cx, k, st, trend)
}

type statusLayout struct{ font, space core.Points }

func (l statusLayout) width(k Kind, trend bool) core.Points {
	w := statusWidth(k, trend) + l.space
	if k != KindNetwork && k != KindDisk {
		w += l.font * 3
	}
	// Leave room for a three-digit temperature beside the thermometer.
	if k == KindTemperature && !trend {
		return max(w, 45)
	}
	return w
}

func (l statusLayout) indicator(cx *core.Scope, k Kind, st *state, trend bool) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		ink := core.RGB(0x151518)
		if kit.PaletteOf(cx).Dark {
			ink = core.RGB(0xffffff)
		}
		text := func(value func() string, size core.Points) core.Text {
			return core.Text{ContentFunc: value, MaxLines: 1, Style: core.Style{MinWidth: core.Pt(size), FontSize: size, FontWeight: kit.Semibold, FontVariant: core.FontTabularNums, Color: ink, WhiteSpace: core.WhiteSpaceNoWrap, LineHeightMultiple: 1}}
		}
		var nodes []core.Node
		if trend {
			nodes = append(nodes, historyLine(st, k, ink, 26, 16, 12))
		}
		if k == KindNetwork || k == KindDisk {
			var stack []core.Node
			for _, first := range []bool{true, false} {
				stack = append(stack, text(func() string { return flowValue(k, st.latest(), first) }, 10+min(0, l.font)))
			}
			nodes = append(nodes, core.View{Children: stack})
		} else {
			label := text(func() string { return statusNames[k] }, 9)
			number := func() string { return statusReading(k, st.latest()) }
			if trend {
				nodes = append(nodes, core.View{Children: []core.Node{label, text(number, 11+min(1, l.font))}})
			} else {
				mark := temperatureMark(st, ink)
				if k != KindTemperature {
					mark = core.View{Style: core.Style{Gap: 1, AlignItems: core.AlignCenter}, Children: []core.Node{label, statusGauge(st, k, ink)}}
				}
				nodes = append(nodes, mark, text(number, 13+l.font))
			}
		}
		return core.View{TestID: "status-" + string(k), Style: core.Style{Width: core.Pt(l.width(k, trend)), JustifyContent: core.JustifyCenter, Height: core.Pt(22), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4 + min(2, l.space/2)}, Children: nodes}
	})
}

func statusReading(k Kind, v *sysinfo.Vitals) string {
	n := scalar(k, v)
	if k == KindTemperature && n >= 0 {
		return fmt.Sprintf("%.0f°", n)
	}
	return reading(k, n)
}

func flowValue(k Kind, v *sysinfo.Vitals, first bool) string {
	prefix := "↗ "
	if first {
		prefix = "↙ "
	}
	if k == KindDisk {
		prefix = "W "
		if first {
			prefix = "R "
		}
	}
	value := flowRate(k, v, first)
	if value < 0 {
		return prefix + "—"
	}
	return prefix + compactRate(value) + "/s"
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

// Reuse the same data and scales in menu bar views and in the overview.
func historyLine(st *state, k Kind, tint core.Color, width, height core.Points, limit int) core.Node {
	style := core.Style{Height: core.Pt(height)}
	if width > 0 {
		style.Width = core.Pt(width)
	}
	return core.Canvas{Style: style, Draw: func(d *core.Drawing, size core.Size) {
		list := st.samples.Get()
		if len(list) > limit {
			list = list[len(list)-limit:]
		}
		top := 100.0
		if k == KindNetwork || k == KindDisk {
			top = minRateScale
			for i := range list {
				top = max(top, scalar(k, &list[i]))
			}
		}
		w, h := float32(size.Width), float32(size.Height)
		d.SetLineWidth(1.45).SetLineJoin(core.JoinRound).SetLineCap(core.CapRound)
		d.BeginPath().MoveTo(0, h-1).LineTo(w, h-1).SetStrokeColor(withAlpha(tint, 0.15)).Stroke()
		x := func(i int) float32 { return 1 + (w-3)*float32(limit-len(list)+i)/float32(limit-1) }
		y := func(i int) float32 { return 1.5 + (h-3)*float32(1-clamp01(scalar(k, &list[i])/top)) }
		for i := 0; i < len(list); {
			if scalar(k, &list[i]) < 0 {
				i++
				continue
			}
			start := i
			i++
			for i < len(list) && scalar(k, &list[i]) >= 0 && list[i].At.Sub(list[i-1].At).Seconds() <= 5 {
				i++
			}
			last := i - 1
			if last > start {
				d.BeginPath().MoveTo(x(start), h)
				for j := start; j <= last; j++ {
					d.LineTo(x(j), y(j))
				}
				d.LineTo(x(last), h).ClosePath().SetFillColor(withAlpha(tint, 0.13)).Fill()
				d.BeginPath().MoveTo(x(start), y(start))
				for j := start + 1; j <= last; j++ {
					d.LineTo(x(j), y(j))
				}
				d.SetStrokeColor(tint).Stroke()
			}
			if i == len(list) {
				d.BeginPath().Arc(x(last), y(last), 1.45, 0, 2*math.Pi, false).SetFillColor(tint).Fill()
			}
		}
	}}
}
