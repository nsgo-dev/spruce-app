package menubar

import (
	"spruce/apps/spruce/internal/ui/menubar/locales"
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/kit"
)

func indicator(t settings.TraySettings, k Kind) settings.TrayItemSettings {
	switch k {
	case KindCPU:
		return t.CPU
	case KindMemory:
		return t.Memory
	case KindNetwork:
		return t.Network
	case KindDisk:
		return t.Disk
	case KindGPU:
		return t.GPU
	case KindTemperature:
		return t.Temperature
	case KindBattery:
		return t.Battery
	}
	return settings.TrayItemSettings{}
}

func layoutFor(t settings.TraySettings) statusLayout {
	var l statusLayout
	switch t.Size {
	case "small":
		l.font = -1
	case "large":
		l.font = 1
	}
	switch t.Spacing {
	case "compact":
		l.space = -4
	case "wide":
		l.space = 6
	}
	return l
}

type previewState struct {
	live *state
	main func(string) ([]byte, string)
}

var previewKey = core.NewKey[*previewState]("spruce.menubar.preview", nil)

// liveData are the mounted indicators' samples, or none where nothing mounted them.
func liveData(cx *core.Scope) *previewState {
	if data := previewKey.Use(cx); data != nil {
		return data
	}
	return &previewState{live: newState(cx)}
}

// picture is an icon of the menu bar at its size there, which an indicator's chart is wider than.
func picture(icon []byte, width core.Points) core.Node {
	return core.Image{Source: core.ImageSource{Data: icon}, ElementsHidden: true, Style: core.Style{Width: core.Pt(width), Height: core.Pt(18)}}
}

func previewText(p kit.Palette, title string) core.Node {
	return kit.Tabular(kit.Text(strings.TrimSpace(title), 13, kit.Medium, p.Text))
}

// indicatorLook is the indicator of k in style as the menu bar draws it, from the samples of live.
func indicatorLook(cx *core.Scope, live *state, layout statusLayout, k Kind, style string) core.Node {
	if nativeStatus(style) {
		return layout.indicator(cx, k, live, style == settings.TrayStyleTrend)
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		p := kit.PaletteOf(cx)
		v := renderTrayPresentation(locales.For(cx), k, style, live.samples.Get())
		if v.title != "" {
			return previewText(p, v.title)
		}
		width := core.Points(iconPx) / 2
		if style == settings.TrayStyleChart {
			width = chartWidthPx / 2
		}
		if p.Dark && !v.colored {
			return core.View{Style: core.Style{Background: p.Text, CornerRadius: 5, Padding: core.All(1)}, Children: []core.Node{picture(v.icon, width)}}
		}
		return picture(v.icon, width)
	})
}

// Sample is the indicator kind in style as the menu bar draws it now, for the list that chooses the style.
func Sample(cx *core.Scope, kind, style string) core.Node {
	return core.View{AccessibilityElementsHidden: func() bool { return true }, Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{indicatorLook(cx, liveData(cx).live, statusLayout{}, Kind(kind), style)}}
}

// Preview uses the mounted indicators' sample stream, including the same
// missing-data placeholders. It never creates a new monitoring subscription.
func Preview(cx *core.Scope, tray func() settings.TraySettings) core.Node {
	data := liveData(cx)
	p := kit.PaletteOf(cx)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		t := tray()
		layout := layoutFor(t)
		nodes := []core.Node{}
		if t.App.Enabled {
			if data.main != nil {
				icon, title := data.main(t.App.Style)
				if len(icon) > 0 {
					nodes = append(nodes, picture(icon, 18))
				}
				if title != "" {
					nodes = append(nodes, previewText(p, title))
				}
			} else {
				nodes = append(nodes, kit.Logo(18))
			}
		}
		for _, id := range t.IndicatorOrder() {
			if item := indicator(t, Kind(id)); item.Enabled {
				nodes = append(nodes, indicatorLook(cx, data.live, layout, Kind(id), item.Style))
			}
		}
		if len(nodes) == 0 {
			nodes = append(nodes, kit.Text(locales.For(cx).TrayHidden(), 13, kit.Regular, p.TextMuted))
		}
		return core.View{TestID: "tray-preview", Label: locales.For(cx).PreviewTitle(), Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter, AlignContent: core.AlignCenter, Gap: 9, MinHeight: core.Pt(44), Padding: core.Symmetric(8, 10), Background: p.SurfaceBanner, Wrap: core.Wrap}, Children: nodes}
	})
}
