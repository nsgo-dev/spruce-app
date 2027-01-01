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

// cardPadding is the margin of a card's texts.
const cardPadding core.Points = 12

// card is one group of a panel. It lets the panel's material through, except where the user asked for more contrast.
func card(p kit.Palette, children ...core.Node) core.View {
	style := core.Style{Gap: 7, Padding: core.Symmetric(10, cardPadding), CornerRadius: 10, Overflow: core.Hidden, Background: core.RGBA(0xffffff, 0.72)}
	if p.Dark {
		style.Background = core.RGBA(0xffffff, 0.075)
	}
	if p.HighContrast {
		style.Background, style.BorderWidth, style.BorderColor = p.SurfaceCard, 1, p.BorderCard
	}
	return core.View{Style: style, Children: children}
}

// inset gives a child of a card without its own padding the margin of the card's texts.
func inset(child core.Node) core.Node {
	return core.View{Style: core.Style{Padding: core.Symmetric(0, cardPadding)}, Children: []core.Node{child}}
}

// pressable gives a card that acts the looks of a button.
func pressable(p kit.Palette, v core.View) core.View {
	hover := core.RGBA(0xffffff, 0.95)
	if p.Dark {
		hover = core.RGBA(0xffffff, 0.13)
	}
	if p.HighContrast {
		hover = p.CardHover
	}
	v.Style.Cursor = core.CursorPointer
	v.Style.Hover = &core.Style{Background: hover}
	v.Style.FocusVisible = kit.FocusRingOf(p, 2, 1)
	v.Style = kit.Pressable(v.Style, 0.98)
	return v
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
	text := kit.Text(title, 12, kit.Semibold, p.TextSecondary)
	text.MaxLines = 1
	return text
}

func swatch(tint core.Color) core.Node {
	return core.View{Style: core.Style{Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 3.5, Background: tint, FlexShrink: core.NoShrink}}
}

// sectionHeading renders a compact section title with a note at the right.
func sectionHeading(cx *core.Scope, title string, right func() string) core.Node {
	p := kit.PaletteOf(cx)
	note := kit.Tabular(kit.TextFunc(right, 11, kit.Regular, p.TextMuted))
	note.MaxLines, note.Style.MinWidth, note.Style.FlexShrink = 1, core.Pt(0), core.Shrink(1)
	return horizontal(8, headingText(p, title), spacer(), note)
}

// fact is one reading of a detail panel.
type fact struct {
	label, value string
	// key is the colour of the reading in the chart, 0 for none.
	key core.Color
	// alert replaces the colour of the value, 0 for the usual one.
	alert core.Color
	// wide says that the value needs the row for itself.
	wide bool
}

// halfLabel is how wide a label may be to leave its value enough room in half a row.
const halfLabel = 82

// figures puts readings side by side, each under its name and the colour that stands for it in the chart.
func figures(cx *core.Scope, facts []fact) core.Node {
	p := kit.PaletteOf(cx)
	row := horizontal(8)
	for _, f := range facts {
		name := kit.Text(f.label, 11, kit.Regular, p.TextMuted)
		name.MaxLines, name.Style.MinWidth, name.Style.FlexShrink = 1, core.Pt(0), core.Shrink(1)
		head := horizontal(5, name)
		if f.key != 0 {
			head = horizontal(5, swatch(f.key), name)
		}
		value := kit.Tabular(kit.Text(f.value, 13, kit.Semibold, p.Text))
		value.MaxLines = 1
		row.Children = append(row.Children, core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), Gap: 1}, Children: []core.Node{head, value}})
	}
	return row
}

// narrow goes by the label alone, so rows never regroup as their figures change.
func (f fact) narrow() bool {
	width := 0.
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
	cell := func(f fact) core.Node {
		row := kvRow(cx, f.label, func() string { return f.value })
		if f.alert != 0 {
			value := row.Children[1].(core.Text)
			value.Style.Color = f.alert
			row.Children[1] = value
		}
		row.Style.FlexGrow, row.Style.FlexBasis, row.Style.MinWidth = 1, core.Pt(0), core.Pt(0)
		return row
	}
	var rows []core.Node
	for i := 0; i < len(facts); i++ {
		if i+1 < len(facts) && facts[i].narrow() && facts[i+1].narrow() {
			rows = append(rows, horizontal(18, cell(facts[i]), cell(facts[i+1])))
			i++
			continue
		}
		rows = append(rows, horizontal(0, cell(facts[i])))
	}
	return core.View{Style: core.Style{Gap: 7}, Children: rows}
}
