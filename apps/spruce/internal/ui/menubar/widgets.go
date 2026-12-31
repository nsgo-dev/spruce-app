package menubar

import (
	"github.com/nsgo-dev/nsgo/core"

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

func headingText(p kit.Palette, title string) core.Text {
	text := kit.Text(title, 13, kit.Semibold, p.TextSecondary)
	text.MaxLines = 1
	return text
}

func swatch(tint core.Color) core.Node {
	return core.View{Style: core.Style{Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 2, Background: tint, FlexShrink: core.NoShrink}}
}

// sectionHeading renders a compact section title with a note at the right.
func sectionHeading(cx *core.Scope, title string, right func() string) core.Node {
	p := kit.PaletteOf(cx)
	note := kit.Tabular(kit.TextFunc(right, 12, kit.Regular, p.TextMuted))
	note.MaxLines, note.Style.MinWidth, note.Style.FlexShrink = 1, core.Pt(0), core.Shrink(1)
	return horizontal(8, headingText(p, title), spacer(), note)
}

// fact is one reading of a detail panel.
type fact struct {
	label, value string
	// key is the colour of the reading in the chart above, 0 for none.
	key core.Color
	// alert replaces the colour of the value, 0 for the usual one.
	alert core.Color
	// wide says that the value needs the row for itself.
	wide bool
}

// halfLabel is how wide a label may be to leave its value enough room in half a row.
const halfLabel = 86

// narrow goes by the label alone, so rows never regroup as their figures change.
func (f fact) narrow() bool {
	width := 0.
	if f.key != 0 {
		width += 13
	}
	for _, r := range f.label {
		if r < 0x1100 {
			width += 6.6
		} else {
			width += 12
		}
	}
	return !f.wide && width <= halfLabel
}

// factRows puts two short readings on a row and gives every other one a row of its own.
func factRows(cx *core.Scope, facts []fact) core.Node {
	p := kit.PaletteOf(cx)
	cell := func(f fact) core.Node {
		row := kvRow(cx, f.label, func() string { return f.value })
		if f.alert != 0 {
			value := row.Children[1].(core.Text)
			value.Style.Color = f.alert
			row.Children[1] = value
		}
		row.Style.FlexGrow, row.Style.FlexBasis, row.Style.MinWidth = 1, core.Pt(0), core.Pt(0)
		if f.key == 0 {
			return row
		}
		keyed := horizontal(6, swatch(f.key), row)
		keyed.Style.FlexGrow, keyed.Style.FlexBasis, keyed.Style.MinWidth = 1, core.Pt(0), core.Pt(0)
		return keyed
	}
	var rows []core.Node
	for i := 0; i < len(facts); i++ {
		if i+1 < len(facts) && facts[i].narrow() && facts[i+1].narrow() {
			line := core.View{Style: core.Style{Width: core.Pt(1), Height: core.Pt(11), Background: p.BorderSubtle, FlexShrink: core.NoShrink}}
			rows = append(rows, horizontal(10, cell(facts[i]), line, cell(facts[i+1])))
			i++
			continue
		}
		rows = append(rows, horizontal(0, cell(facts[i])))
	}
	return core.View{Style: core.Style{Gap: 6}, Children: rows}
}
