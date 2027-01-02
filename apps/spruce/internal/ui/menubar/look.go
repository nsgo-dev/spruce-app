package menubar

import (
	"cmp"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
)

// tone is a colour of a chart in the menu bar: its line, or what is solid, and the area under the line, which is fainter so that a full chart keeps its shape.
type tone struct{ line, fill core.Color }

// hue is the colours of the parts of an indicator in the menu bar.
type hue struct{ main, second, third tone }

// look is the colours of the panels, which are dark whatever the system shows: instruments that glow on a near-black sheet. Each part of a reading has its own colour, the same in the chart, the ring and the dot of its row, so a strained reading takes an amber that no part has.
type look struct {
	sheet, hair, over core.Color
	// chosen is the ground of the selected tab.
	chosen              core.Color
	title, label, value core.Color
	main, second, third core.Color
	warning             core.Color
	// rest is what is left of a ring or a chart.
	rest  core.Color
	focus *core.Style
}

// lookOf is the look for p, the dark palette or the one with more contrast.
func lookOf(p kit.Palette) look {
	white := core.RGB(0xffffff)
	l := look{
		sheet: core.RGB(0x170e22), hair: withAlpha(white, .07), over: withAlpha(white, .07), rest: core.RGB(0x4a4452),
		title: core.RGB(0x1ee3fd), label: core.RGB(0xcdc8d4), value: white,
		main: core.RGB(0x1ee3fd), second: core.RGB(0xff3b3b), third: core.RGB(0x7a55f2), warning: core.RGB(0xffb340), focus: kit.FocusRingOf(p, 2, -2),
	}
	if p.HighContrast {
		l.sheet, l.hair, l.rest, l.label = core.RGB(0x000000), withAlpha(white, .5), core.RGB(0x8f8799), white
		l.third = core.RGB(0xa58cff)
	}
	l.chosen = withAlpha(l.title, .16)
	return l
}

const (
	// sheetMargin is between the edge of the panel and its texts and charts.
	sheetMargin core.Points = 18
	rowHeight   core.Points = 19
	// besideGap is between the rings of a line that two sections share.
	besideGap core.Points = 28
	// dialSize is the ring of a row, coreSize that of a processor core.
	dialSize core.Points = 15
	coreSize core.Points = 17
)

func horizontal(gap core.Points, nodes ...core.Node) core.View {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: gap}, Children: nodes}
}
func spacer() core.View { return core.View{Style: core.Style{FlexGrow: 1}} }

func hairline(l look) core.Node {
	return core.View{Style: core.Style{Height: core.Pt(1), Background: l.hair, FlexShrink: core.NoShrink}}
}

// label is a text that gives way to what stands beside it.
func label(s string, tint core.Color) core.Text {
	t := kit.Text(s, 12, kit.Regular, tint)
	t.MaxLines, t.Style.MinWidth, t.Style.FlexShrink = 1, core.Pt(0), core.Shrink(1)
	return t
}

// figure is a reading with its unit smaller than its number.
func figure(read func() string, tint core.Color) core.Text {
	return sized(read, 12, 10, kit.Medium, tint)
}

// sized is a text of size whose unit has the size small.
func sized(read func() string, size, small core.Points, weight core.FontWeight, tint core.Color) core.Text {
	t := kit.Tabular(kit.Text("", size, weight, tint))
	t.SpansFunc = func() []core.Span {
		number, unit := splitUnit(read())
		if unit == "" {
			return []core.Span{{Content: number}}
		}
		return []core.Span{{Content: number}, {Content: unit, Style: core.Style{FontSize: small}}}
	}
	t.MaxLines, t.Style.FlexShrink = 1, core.NoShrink
	return t
}

// splitUnit parts the unit at the end of a reading, such as "%" or " GB", from a single number before it.
func splitUnit(s string) (number, unit string) {
	end := 0
	for end < len(s) && (s[end] >= '0' && s[end] <= '9' || s[end] == '.' || s[end] == ',') {
		end++
	}
	if end == 0 || strings.HasPrefix(s[end:], "°") || strings.ContainsAny(s[end:], "0123456789") {
		return s, ""
	}
	return s[:end], s[end:]
}

// dot stands for the colour of a part in a chart or a ring.
func dot(tint core.Color) core.Node {
	return core.View{Style: core.Style{Width: core.Pt(9), Height: core.Pt(9), CornerRadius: 4.5, Background: tint, FlexShrink: core.NoShrink}}
}

// row is a reading: its name at the left, after the colour that stands for it in the chart if there is one, and its figure at the right.
func row(l look, key core.Color, name string, read func() string) core.View {
	v := horizontal(5, label(name, l.label), spacer(), figure(read, l.value))
	if key != 0 {
		v.Children = append([]core.Node{dot(key)}, v.Children...)
	}
	v.Style.Height = core.Pt(rowHeight)
	return v
}

// pair is two readings beside each other in one row.
func pair(first, second core.View) core.View {
	for _, v := range []*core.View{&first, &second} {
		v.Style.FlexGrow, v.Style.FlexBasis, v.Style.MinWidth = 1, core.Pt(0), core.Pt(0)
	}
	return horizontal(14, first, second)
}

// share is a part of a ring, from 0 to 1, in its colour.
type share struct {
	part float64
	tint core.Color
}

// drawRing draws the shares one after the other, clockwise from the top, and what they leave in the colour of the rest.
func drawRing(d *core.Drawing, x, y, size, line float32, shares []share, rest core.Color) {
	r := (size - line) / 2
	x, y = x+size/2, y+size/2
	const top, turn = -math.Pi / 2, 2 * math.Pi
	d.SetLineWidth(line).SetLineCap(core.CapButt)
	d.BeginPath().Arc(x, y, r, 0, turn, false).SetStrokeColor(rest).Stroke()
	at := 0.
	for _, s := range shares {
		to := min(1, at+clamp01(s.part))
		if to > at {
			d.BeginPath().Arc(x, y, r, float32(top+turn*at), float32(top+turn*to), false).SetStrokeColor(s.tint).Stroke()
		}
		at = to
	}
}

// ring shows the shares around what is in its middle.
func ring(l look, size, line core.Points, shares func() []share, middle ...core.Node) core.View {
	box := core.Style{Width: core.Pt(size), Height: core.Pt(size), FlexShrink: core.NoShrink, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}
	return core.View{Style: box, Children: append([]core.Node{
		core.Canvas{ElementsHidden: true, Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Width: core.Pt(size), Height: core.Pt(size)}, Draw: func(d *core.Drawing, _ core.Size) {
			drawRing(d, 0, 0, float32(size), float32(line), shares(), l.rest)
		}},
	}, middle...)}
}

// dial is a ring that tells its name and its reading, which goes over the name when it is the larger of both.
func dial(l look, size, line core.Points, name string, read func() string, large bool, shares func() []share) core.View {
	caption := kit.Text(strings.ToUpper(name), 9, kit.Medium, l.value)
	caption.MaxLines, caption.Style.MaxWidth = 1, core.Pt(size-2*line-10)
	value := sized(read, 15, 10, kit.Medium, l.value)
	nodes := []core.Node{caption, value}
	if large {
		value = sized(read, 21, 13, kit.Regular, l.value)
		value.Style.LineHeightMultiple = 1.2
		value.StyleFunc = func() core.Style {
			// A word in place of a figure is smaller, in a line as high.
			if !strings.ContainsAny(read(), "0123456789") {
				return core.Style{FontSize: 13, LineHeightMultiple: 1.2 * 21 / 13}
			}
			return core.Style{FontSize: 21, LineHeightMultiple: 1.2}
		}
		nodes = []core.Node{value, caption}
	}
	return ring(l, size, line, shares, core.View{Style: core.Style{AlignItems: core.AlignCenter}, Children: nodes})
}

// dials stand beside each other with the same room around each.
func dials(nodes ...core.Node) core.View {
	v := horizontal(0, nodes...)
	v.Style.JustifyContent, v.Style.Padding = core.JustifySpaceEvenly, core.Symmetric(4, 0)
	return v
}

// dialRow is a reading with its ring behind its figure.
func dialRow(l look, name string, read func() string, shares func() []share) core.View {
	v := row(l, 0, name, read)
	v.Style.Gap = 6
	v.Children = append(v.Children, ring(l, dialSize, 2.5, shares))
	return v
}

// section is a group of a panel under its title.
type section struct {
	title string
	// reading stands at the end of the title.
	reading core.Node
	// beside is set for a section without a title of its own that shares its line with this one.
	beside *section
	// left and right are the margins where they are not the panel's.
	left, right core.Points
	// titled is the title of a section whose name comes with a later sample.
	titled func() string
	id     string
	// shown is whether the machine has what the section is about, always when nil.
	shown func() bool
	// bleed is set where the rows bring the margin of the panel themselves.
	bleed bool
	// over opens more about the section beside the panel while the pointer is on it, and press goes to the window.
	over  func(*core.Scope) core.Node
	press func()
	spoke func() string
	body  []core.Node
}

func (s section) render(cx *core.Scope, l look, fly *flyout) core.Node {
	if s.beside != nil {
		first, second := s, *s.beside
		first.beside = nil
		first.right, second.left = besideGap/2, besideGap/2
		v := horizontal(0, first.render(cx, l, fly), second.render(cx, l, fly))
		v.Style.JustifyContent = core.JustifyCenter
		return v
	}
	left, right := cmp.Or(s.left, sheetMargin), cmp.Or(s.right, sheetMargin)
	if s.bleed {
		left, right = 0, 0
	}
	if s.titled == nil && s.title != "" {
		s.titled = func() string { return s.title }
	}
	body := core.View{TestID: s.id, Style: core.Style{Padding: core.Edges{Top: 6, Bottom: 6, Left: left, Right: right}}, Children: s.body}
	if s.titled != nil {
		body.Children = append([]core.Node{title(l, s.titled, s.reading, s.bleed)}, s.body...)
	}
	if s.over != nil && fly != nil {
		ref := &core.Ref{}
		body.Ref = ref
		body.StyleFunc = func() core.Style {
			if fly.at.Get() == s.id {
				return core.Style{Background: l.over}
			}
			return core.Style{}
		}
		body.OnMouseEnter = func(core.MouseEvent) { fly.open(s.id, ref, s.over) }
		body.OnMouseLeave = func(core.MouseEvent) { fly.leave() }
	}
	if s.press != nil {
		body.Role, body.LabelFunc = core.RoleButton, s.spoke
		body.OnPress = func(core.PressEvent) { s.press() }
		body.Style.Cursor, body.Style.FocusVisible = core.CursorPointer, l.focus
		body.Style.Hover = &core.Style{Background: l.over}
	}
	build := func(*core.Scope) core.Node { return body }
	if s.shown == nil {
		return build(cx)
	}
	return core.Show{When: s.shown, Then: build}
}

func title(l look, name func() string, reading core.Node, bleed bool) core.Node {
	t := kit.TextFunc(func() string { return strings.ToUpper(name()) }, 12, kit.Medium, l.title)
	t.Role, t.MaxLines = core.RoleHeader, 1
	t.Style.MinWidth, t.Style.FlexShrink = core.Pt(0), core.Shrink(1)
	v := horizontal(6, t, spacer(), reading)
	v.Style.Height = core.Pt(rowHeight)
	if bleed {
		v.Style.Padding = core.Symmetric(0, sheetMargin)
	}
	return v
}

// sheet stacks the sections, which scroll on a display too low for all of them.
func sheet(cx *core.Scope, l look, fly *flyout, sections []section) core.Node {
	nodes := make([]core.Node, len(sections))
	for i, s := range sections {
		nodes[i] = s.render(cx, l, fly)
	}
	return core.Scroll{TestID: "sheet", Style: core.Style{FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}, Children: []core.Node{core.View{Style: core.Style{Padding: core.Symmetric(4, 0), FlexShrink: core.NoShrink}, Children: nodes}}}
}

// hidden keeps what only repeats a reading from the screen reader.
func hidden() bool { return true }
