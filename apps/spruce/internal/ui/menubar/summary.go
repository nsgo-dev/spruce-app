package menubar

import (
	"github.com/nsgo-dev/nsgo/core"
	"spruce/apps/spruce/internal/ui/menubar/locales"

	"spruce/apps/spruce/internal/ui/kit"
)

func summaryPanel(cx *core.Scope, st *state, selectKind func(Kind), summary func() string, open func(Kind)) core.Node {
	p := kit.PaletteOf(cx)
	button := func(k Kind, row core.View) core.View {
		row.Role, row.Label, row.TestID = core.RoleButton, indicatorInfo(cx, k).name, "summary-"+string(k)
		row.OnPress = func(core.PressEvent) { selectKind(k) }
		row.Style.Cursor = core.CursorPointer
		row.Style.Hover = kit.HoverEntryOf(p)
		row.Style.FocusVisible = kit.FocusRingOf(p, 2, 1)
		return row
	}
	highlight := func(k Kind) core.Node {
		info := indicatorInfo(cx, k)
		tint := colorsFor(p).primary
		heading := horizontal(5, kit.Glyph{Name: info.glyph, Size: 16, Color: p.TextSecondary}, kit.Text(info.name, 13, kit.Semibold, p.TextSecondary), spacer(), kit.Glyph{Name: "chevron-right", Size: 12, Color: p.TextMuted})
		chart := activityChart{Height: 32, Tint: tint, Series: func() []TelemetrySeries {
			list := st.samples.Get()
			values := make([]float64, len(list))
			for i := range list {
				values[i] = clamp01(scalar(k, &list[i]) / 100)
			}
			return []TelemetrySeries{{Color: tint, Values: values}}
		}}
		return button(k, core.View{Style: core.Style{FlexBasis: core.Pt(0), FlexGrow: 1, MinWidth: core.Pt(0), Padding: core.Symmetric(9, 10), Gap: 5, CornerRadius: 10}, Children: []core.Node{heading, headline(p, k, st), chart}})
	}
	highlights := horizontal(2, highlight(KindCPU), core.View{Style: core.Style{Width: core.Pt(1), Height: core.Pt(90), Background: p.BorderSubtle}}, highlight(KindMemory))
	highlights.Style.Background = p.SurfaceBanner
	highlights.Style.CornerRadius = 12
	metrics := func(k Kind) core.Node {
		info := indicatorInfo(cx, k)
		tint := colorsFor(p).secondary
		value := kit.Tabular(kit.TextFunc(func() string { return metricValue(k, st.latest()) }, 13, kit.Medium, p.Text))
		var body core.Node = horizontal(0, historyLine(st, k, tint, 92, 22, maxHistory), spacer(), value)
		if k == KindNetwork || k == KindDisk {
			flow := func(first bool) core.Node {
				label := locales.For(cx).Upload()
				if first {
					label = locales.For(cx).Download()
				}
				if k == KindDisk {
					label = locales.For(cx).DiskWrite()
					if first {
						label = locales.For(cx).DiskRead()
					}
				}
				number := kit.Tabular(kit.TextFunc(func() string {
					return reading(k, flowRate(k, st.latest(), first))
				}, 13, kit.Medium, p.Text))
				return core.View{Style: core.Style{Gap: 2, AlignItems: core.AlignEnd, FlexGrow: 1, FlexBasis: core.Pt(0)}, Children: []core.Node{kit.Text(label, 11, kit.Regular, p.TextMuted), number}}
			}
			body = horizontal(6, flow(true), flow(false))
		}
		label := kit.Text(info.name, 13, kit.Medium, p.Text)
		label.Style.Width, label.Style.FlexShrink = core.Pt(44), core.NoShrink
		row := horizontal(9, kit.Glyph{Name: info.glyph, Size: 17, Color: p.TextSecondary}, label, core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)}, Children: []core.Node{body}}, kit.Glyph{Name: "chevron-right", Size: 12, Color: p.TextMuted})
		row.Style.MinHeight = core.Pt(40)
		if k == KindNetwork || k == KindDisk {
			row.Style.MinHeight = core.Pt(50)
		}
		row.Style.Padding = core.Symmetric(0, 9)
		row.Style.CornerRadius = 8
		return button(k, row)
	}
	battery := core.Show{When: func() bool { v := st.latest(); return v != nil && v.Battery != nil && v.Battery.Present }, Then: func(*core.Scope) core.Node { return metrics(KindBattery) }}
	rows := []core.Node{highlights, core.View{Children: []core.Node{
		metrics(KindGPU), metrics(KindTemperature), battery,
		core.View{Style: core.Style{Height: core.Pt(1), Margin: core.Symmetric(2, 9), Background: p.BorderSubtle}},
		metrics(KindDisk), metrics(KindNetwork),
	}}}
	if summary != nil {
		caption := kit.TextFunc(summary, 12, kit.Medium, p.TextSecondary)
		caption.MaxLines = 1
		caption.Style.FlexShrink = core.Shrink(1)
		rows = append(rows, horizontal(6, kit.Glyph{Name: "page/overview", Size: 16, Color: p.TextSecondary}, caption, spacer(), kit.Button{Text: locales.For(cx).CleanupLink(), TestID: "panel-cleanup", Variant: kit.ButtonLink, OnPress: func() { open(KindOverview) }}))
	}
	return core.View{Style: core.Style{Gap: 10}, Children: rows}
}
