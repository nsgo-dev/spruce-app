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

// Preview uses the mounted indicators' sample stream, including the same
// missing-data placeholders. It never creates a new monitoring subscription.
func Preview(cx *core.Scope, tray func() settings.TraySettings) core.Node {
	data := previewKey.Use(cx)
	if data == nil {
		data = &previewState{live: newState(cx)}
	}
	p := kit.PaletteOf(cx)
	picture := func(icon []byte) core.Node {
		return core.Image{Source: core.ImageSource{Data: icon}, ElementsHidden: true, Style: core.Style{Width: core.Pt(18), Height: core.Pt(18)}}
	}
	text := func(title string) core.Node {
		return kit.Tabular(kit.Text(strings.TrimSpace(title), 13, kit.Medium, p.Text))
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		t := tray()
		layout := layoutFor(t)
		nodes := []core.Node{}
		if t.App.Enabled {
			if data.main != nil {
				icon, title := data.main(t.App.Style)
				if len(icon) > 0 {
					nodes = append(nodes, picture(icon))
				}
				if title != "" {
					nodes = append(nodes, text(title))
				}
			} else {
				nodes = append(nodes, kit.Logo(18))
			}
		}
		for _, id := range t.IndicatorOrder() {
			k := Kind(id)
			item := indicator(t, k)
			if !item.Enabled {
				continue
			}
			if nativeStatus(item.Style) {
				nodes = append(nodes, layout.indicator(cx, k, data.live, item.Style == settings.TrayStyleTrend))
			} else {
				nodes = append(nodes, core.Dynamic(func(*core.Scope) core.Node {
					v := renderTrayPresentation(locales.For(cx), k, item.Style, data.live.samples.Get())
					if v.title != "" {
						return text(v.title)
					}
					if p.Dark && !v.colored {
						return core.View{Style: core.Style{Background: p.Text, CornerRadius: 5, Padding: core.All(1)}, Children: []core.Node{picture(v.icon)}}
					}
					return picture(v.icon)
				}))
			}
		}
		if len(nodes) == 0 {
			nodes = append(nodes, kit.Text(locales.For(cx).TrayHidden(), 13, kit.Regular, p.TextMuted))
		}
		return core.View{TestID: "tray-preview", Label: locales.For(cx).PreviewTitle(), Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter, Gap: 9, MinHeight: core.Pt(44), Padding: core.Symmetric(8, 10), Background: p.SurfaceBanner, Wrap: core.Wrap}, Children: nodes}
	})
}
