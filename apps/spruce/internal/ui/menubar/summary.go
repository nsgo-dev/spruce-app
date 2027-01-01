package menubar

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/menubar/locales"
)

// summaryPanel is every metric at a glance, each on a card that opens its own tab.
func summaryPanel(cx *core.Scope, st *state, selectKind func(Kind), summary func() string, open func(Kind)) core.Node {
	p := kit.PaletteOf(cx)
	tint := colorsFor(p).primary
	tile := func(k Kind, children ...core.Node) core.View {
		info := indicatorInfo(cx, k)
		name := kit.Text(info.name, 12, kit.Medium, p.TextSecondary)
		name.MaxLines, name.Style.MinWidth, name.Style.FlexShrink = 1, core.Pt(0), core.Shrink(1)
		head := inset(horizontal(5, kit.Glyph{Name: info.glyph, Size: 15, Color: kit.TileColor(p, info.tone)}, name))
		v := card(p, append([]core.Node{head}, children...)...)
		v.Role, v.TestID = core.RoleButton, "summary-"+string(k)
		v.LabelFunc = func() string { return info.name + " " + metricValue(k, st.latest()) }
		v.OnPress = func(core.PressEvent) { selectKind(k) }
		v.Style.Padding, v.Style.Gap = core.Edges{Top: 9}, 3
		v.Style.FlexGrow, v.Style.FlexBasis, v.Style.MinWidth = 1, core.Pt(0), core.Pt(0)
		return pressable(p, v)
	}
	highlight := func(k Kind) core.Node {
		return tile(k, inset(headline(p, k, st, 26)), areaChart{Height: 38, Tint: p.TextMuted, Series: func() []TelemetrySeries { return metricSeries(st.samples.Get(), k, tint, maxHistory) }})
	}
	gauge := func(k Kind) core.Node {
		level := core.View{Style: core.Style{Height: core.Pt(4), CornerRadius: 2, Background: p.MeterTrack, Overflow: core.Hidden}, Children: []core.Node{
			core.View{StyleFunc: func() core.Style {
				return core.Style{Width: core.Pct(float32(100 * clamp01(scalar(k, st.latest())/100))), Height: core.Pt(4), CornerRadius: 2, Background: tint}
			}},
		}}
		v := tile(k, inset(headline(p, k, st, 18)), inset(level))
		v.Style.Padding.Bottom, v.Style.Gap = 12, 5
		return v
	}
	flows := func(k Kind, first, second string) core.Node {
		flow := func(label string, first bool) core.Node {
			value := kit.Tabular(kit.TextFunc(func() string { return reading(k, flowRate(k, st.latest(), first)) }, 13, kit.Semibold, p.Text))
			value.MaxLines = 1
			return horizontal(4, kit.Text(label, 12, kit.Regular, p.TextMuted), spacer(), value)
		}
		return tile(k, inset(core.View{Style: core.Style{Gap: 3, Padding: core.Edges{Top: 3}}, Children: []core.Node{flow(first, true), flow(second, false)}}),
			areaChart{Height: 28, Tint: p.TextMuted, Series: func() []TelemetrySeries { return seriesFor(k, st.samples.Get(), p) }})
	}
	row := func(nodes ...core.Node) core.View {
		v := horizontal(panelGap, nodes...)
		v.Style.AlignItems = core.AlignStretch
		return v
	}
	battery := core.Show{When: func() bool { v := st.latest(); return v != nil && v.Battery != nil && v.Battery.Present }, Then: func(*core.Scope) core.Node { return gauge(KindBattery) }}
	rows := []core.Node{
		row(highlight(KindCPU), highlight(KindMemory)),
		row(gauge(KindGPU), gauge(KindTemperature), battery),
		row(flows(KindNetwork, "↓", "↑"), flows(KindDisk, locales.For(cx).DiskRead(), locales.For(cx).DiskWrite())),
	}
	if summary != nil {
		caption := kit.TextFunc(summary, 13, kit.Medium, p.Text)
		caption.MaxLines, caption.Style.MinWidth, caption.Style.FlexShrink = 1, core.Pt(0), core.Shrink(1)
		cleanup := card(p, horizontal(6, kit.Glyph{Name: "page/overview", Size: 16, Color: p.Accent}, caption, spacer(), kit.Glyph{Name: "chevron-right", Size: 13, Color: p.TextMuted}))
		cleanup.Role, cleanup.TestID = core.RoleButton, "panel-cleanup"
		cleanup.LabelFunc = func() string { return summary() + " " + locales.For(cx).CleanupLink() }
		cleanup.Tooltip = kit.TooltipOf(p, locales.For(cx).CleanupLink())
		cleanup.OnPress = func(core.PressEvent) { open(KindOverview) }
		rows = append(rows, pressable(p, cleanup))
	}
	return core.View{Style: core.Style{Gap: panelGap}, Children: rows}
}
