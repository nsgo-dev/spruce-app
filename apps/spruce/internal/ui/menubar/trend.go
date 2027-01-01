package menubar

import (
	"fmt"
	"spruce/apps/spruce/internal/ui/menubar/locales"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
)

var panelKinds = []Kind{KindDashboard, KindCPU, KindMemory, KindGPU, KindDisk, KindNetwork, KindTemperature, KindBattery}

// metricInfo is how a metric is shown everywhere in the app.
type metricInfo struct {
	name, glyph string
	tone        kit.Tone
}

func indicatorInfo(cx *core.Scope, k Kind) metricInfo {
	return map[Kind]metricInfo{
		KindDashboard:   {locales.For(cx).DashboardTitle(), "dashboard", kit.ToneBlue},
		KindCPU:         {"CPU", "cpu", kit.ToneBlue},
		KindMemory:      {locales.For(cx).Memory(), "memory", kit.ToneViolet},
		KindGPU:         {"GPU", "gpu", kit.ToneBlue},
		KindDisk:        {locales.For(cx).Disk(), "disk", kit.ToneCyan},
		KindNetwork:     {locales.For(cx).Network(), "network", kit.ToneBlue},
		KindTemperature: {locales.For(cx).Hottest(), "thermometer", kit.TonePink},
		KindBattery:     {locales.For(cx).Battery(), "battery", kit.ToneGreen},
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

// statusWidth leaves room for the largest reading at the tightest spacing.
func statusWidth(k Kind, style string) core.Points {
	flow := k == KindNetwork || k == KindDisk
	switch style {
	case settings.TrayStyleIcon:
		if k == KindBattery {
			return 27
		}
		return 29
	case settings.TrayStyleChart:
		return 52
	case settings.TrayStyleTrend:
		if flow {
			return 88
		}
		return 66
	}
	switch {
	case flow, k == KindTemperature:
		return 53
	case k == KindBattery:
		return 65
	}
	return 60
}

var statusNames = map[Kind]string{KindCPU: "CPU", KindMemory: "MEM", KindGPU: "GPU", KindBattery: "BAT", KindTemperature: "TEMP"}

// batteryMark is the app's battery filled to its level, as the number beside it says.
func batteryMark(st *state, ink core.Color) core.Node {
	return core.Canvas{ElementsHidden: true, Style: core.Style{Width: core.Pt(20), Height: core.Pt(16)}, Draw: func(d *core.Drawing, _ core.Size) {
		d.SetLineWidth(1.2)
		d.BeginPath().RoundRect(.6, 3.6, 16, 8.8, 2.8).SetStrokeColor(withAlpha(ink, .55)).Stroke()
		d.BeginPath().RoundRectCorners(17.8, 6.2, 1.5, 3.6, 0, 1.5, 1.5, 0).SetFillColor(withAlpha(ink, .55)).Fill()
		if n := scalar(KindBattery, st.latest()); n > 0 {
			d.BeginPath().RoundRect(2.4, 5.4, max(2, 12.4*float32(clamp01(n/100))), 5.2, 1.4).SetFillColor(ink).Fill()
		}
	}}
}

// levelMark is how full a metric is, beside its icon.
func levelMark(st *state, k Kind, ink core.Color) core.Node {
	return core.Canvas{ElementsHidden: true, Style: core.Style{Width: core.Pt(4), Height: core.Pt(14)}, Draw: func(d *core.Drawing, _ core.Size) {
		d.BeginPath().RoundRect(0, 0, 4, 14, 2).SetFillColor(withAlpha(ink, .28)).Fill()
		values := metricSeries(st.samples.Get(), k, ink, 12)[0].Values
		if len(values) == 0 {
			return
		}
		level := 14 * float32(clamp01(values[len(values)-1]))
		d.Save().BeginPath().RoundRect(0, 0, 4, 14, 2).Clip()
		d.SetFillColor(ink).FillRect(0, 14-level, 4, level).Restore()
	}}
}

type statusLayout struct{ font, space core.Points }

// width is fixed for a style, so that the neighbours never move as a reading changes.
func (l statusLayout) width(k Kind, style string) core.Points {
	w := statusWidth(k, style) + l.space
	if style == settings.TrayStyleIcon || style == settings.TrayStyleChart {
		return w
	}
	if k != KindNetwork && k != KindDisk {
		w += l.font * 3
	}
	return w
}

func (l statusLayout) indicator(cx *core.Scope, k Kind, st *state, style string) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		// The menu bar chooses its own foreground, whatever the window's appearance is.
		ink := core.RGB(0x151518)
		if kit.PaletteOf(cx).Dark {
			ink = core.RGB(0xffffff)
		}
		faint := withAlpha(ink, .62)
		text := func(value func() string, size core.Points, weight core.FontWeight, tint core.Color) core.Text {
			return core.Text{ContentFunc: value, MaxLines: 1, Style: core.Style{FontSize: size, FontWeight: weight, FontVariant: core.FontTabularNums, Color: tint, WhiteSpace: core.WhiteSpaceNoWrap, LineHeightMultiple: 1}}
		}
		number := func() string { return statusReading(k, st.latest()) }
		chart := areaChart{Width: 26, Height: 16, Span: 12, Line: 1.3, Tint: ink, Series: func() []TelemetrySeries { return metricSeries(st.samples.Get(), k, ink, 12) }}
		flows := func() core.Node {
			var stack []core.Node
			for _, first := range []bool{true, false} {
				value := text(func() string { return flowValue(k, st.latest(), first) }, 10+min(0, l.font), kit.Semibold, ink)
				line := horizontal(3, text(func() string { return flowSign(k, first) }, 9, kit.Semibold, faint), spacer(), value)
				line.Style.Width = core.Pt(49 + min(0, l.font)*2)
				stack = append(stack, line)
			}
			return core.View{Style: core.Style{FlexShrink: core.NoShrink}, Children: stack}
		}
		var mark core.Node = kit.Glyph{Name: indicatorInfo(cx, k).glyph, Size: 15, Color: ink}
		if k == KindBattery {
			mark = batteryMark(st, ink)
		}
		flow := k == KindNetwork || k == KindDisk
		var nodes []core.Node
		switch {
		case style == settings.TrayStyleIcon && k == KindBattery:
			nodes = []core.Node{mark}
		case style == settings.TrayStyleIcon:
			nodes = []core.Node{mark, levelMark(st, k, ink)}
		case style == settings.TrayStyleChart:
			nodes = []core.Node{kit.Glyph{Name: indicatorInfo(cx, k).glyph, Size: 15, Color: ink}, chart}
		case style == settings.TrayStyleTrend && flow:
			nodes = []core.Node{chart, flows()}
		case style == settings.TrayStyleTrend:
			nodes = []core.Node{chart, core.View{Children: []core.Node{text(func() string { return statusNames[k] }, 8, kit.Semibold, faint), text(number, 11+min(1, l.font), kit.Semibold, ink)}}}
		case flow:
			nodes = []core.Node{flows()}
		default:
			value := text(number, 13+l.font, kit.Medium, ink)
			// Two digits keep their place as they change.
			value.Style.MinWidth = core.Pt(26 + l.font*2)
			nodes = []core.Node{mark, value}
		}
		return core.View{TestID: "status-" + string(k), Style: core.Style{Width: core.Pt(l.width(k, style)), JustifyContent: core.JustifyCenter, Height: core.Pt(22), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 3}, Children: nodes}
	})
}

func statusReading(k Kind, v *sysinfo.Vitals) string {
	n := scalar(k, v)
	if k == KindTemperature && n >= 0 {
		return fmt.Sprintf("%.0f°", n)
	}
	return reading(k, n)
}

func flowSign(k Kind, first bool) string {
	switch {
	case k == KindDisk && first:
		return "R"
	case k == KindDisk:
		return "W"
	case first:
		return "↓"
	}
	return "↑"
}

func flowValue(k Kind, v *sysinfo.Vitals, first bool) string {
	value := flowRate(k, v, first)
	if value < 0 {
		return "—"
	}
	return compactRate(value) + "/s"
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
