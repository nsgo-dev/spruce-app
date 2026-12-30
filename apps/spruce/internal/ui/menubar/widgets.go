package menubar

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
)

// Colour describes a series' role, not the device. Keep the same order in
// stacked charts and their legends, and reserve warning colours for alerts.
type indicatorColors struct {
	primary, secondary, compressed core.Color
}

func colorsFor(p kit.Palette) indicatorColors {
	primary, secondary := kit.ActivityColors(p)
	compressed := core.RGB(0x92c5fa)
	if p.Dark {
		compressed = core.RGB(0xb6dafe)
	}
	return indicatorColors{primary: primary, secondary: secondary, compressed: compressed}
}

func section(cx *core.Scope, children ...core.Node) core.Node {
	p := kit.PaletteOf(cx)
	return core.View{Style: core.Style{Gap: 6, Padding: core.Edges{Top: 10}, Borders: core.Edges{Top: 1}, BorderColor: p.BorderSubtle}, Children: children}
}

func kvRow(cx *core.Scope, label string, value func() string) core.View {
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
				Content: label, MaxLines: 1,
				Style: core.Style{FontFamily: kit.FontSans(), MinWidth: core.Pt(0), FlexShrink: core.Shrink(1), FontSize: 12, Color: pal.TextSecondary},
			},
			kit.Tabular(core.Text{
				ContentFunc: value, MaxLines: 1,
				Style: core.Style{FontFamily: kit.FontSans(), FontWeight: kit.Medium, FontSize: 12, Color: pal.Text, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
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
				FontSize:   13,
				Color:      pal.TextSecondary,
			},
		},
	}
	if right != nil {
		children = append(children, kit.Tabular(core.Text{
			ContentFunc: right, MaxLines: 1,
			Style: core.Style{FontFamily: kit.FontSans(), MinWidth: core.Pt(0), FlexShrink: core.Shrink(1), FontSize: 12, Color: pal.TextMuted},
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

func formatCPUProcess(p sysinfo.ProcessUsage) string {
	if p.CPUPercent == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", *p.CPUPercent)
}
