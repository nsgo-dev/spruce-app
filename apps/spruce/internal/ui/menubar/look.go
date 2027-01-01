package menubar

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
)

// tone is a colour of a chart: its line, or what is solid, and the area under the line, which is fainter so that a full chart keeps its shape.
type tone struct{ line, fill core.Color }

// hue is the colours of the parts of a reading, the same for every metric, and the pane behind them with its rim. The parts are steps of one blue that fade towards the sheet. Nothing but a strained reading takes another colour.
type hue struct {
	main, second, third tone
	pane, track, rim    core.Color
}

// look is the colours of the panels: those of the charts in the menu bar on a plain sheet.
type look struct {
	sheet, hair, over core.Color
	// chosen is the ground of the selected tab.
	chosen              core.Color
	title, label, value core.Color
	warning, danger     core.Color
	rest                core.Color
	focus               *core.Style
	hue                 hue
}

func lookOf(p kit.Palette) look {
	part := func(c uint32) tone { return tone{core.RGB(c), withAlpha(core.RGB(c), .42)} }
	ink := core.RGB(0x1d1d1f)
	l := look{
		sheet: core.RGB(0xfbfbfc), hair: withAlpha(ink, .1), over: withAlpha(ink, .06), rest: withAlpha(ink, .22),
		title: core.RGB(0x0a66e0), label: withAlpha(ink, .64), value: ink,
		warning: p.Warning, danger: p.Danger, focus: kit.FocusRingOf(p, 2, -2),
		hue: hue{main: part(0x2784f9), second: part(0x57a0fa), third: part(0x85b6f4), pane: withAlpha(ink, .05), track: withAlpha(ink, .09), rim: withAlpha(ink, .14)},
	}
	if p.Dark {
		ink = core.RGB(0xffffff)
		l.sheet, l.hair, l.over, l.rest = core.RGB(0x26272b), withAlpha(ink, .12), withAlpha(ink, .08), withAlpha(ink, .35)
		l.title, l.label, l.value = core.RGB(0x5aa9ff), withAlpha(ink, .66), ink
		l.hue = hue{main: part(0x4a9dff), second: part(0x3a7bcb), third: part(0x2f5f9c), pane: core.RGBA(0x000000, .3), track: core.RGBA(0x000000, .45), rim: withAlpha(ink, .16)}
	}
	if p.HighContrast {
		l.sheet, l.hair, l.over, l.rest = p.SurfaceSidebar, p.BorderCard, p.CardHover, p.BorderCard
		l.title, l.label, l.value = p.Text, p.Text, p.Text
		l.hue.track, l.hue.rim = p.MeterTrack, p.BorderCard
	}
	l.chosen = withAlpha(l.title, .14)
	return l
}

const (
	// sheetMargin is between the edge of the panel and its texts and charts.
	sheetMargin core.Points = 14
	rowHeight   core.Points = 18
	screenRound core.Points = 4
	levelHeight core.Points = 9
	levelRound  core.Points = 3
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

func figure(read func() string, tint core.Color) core.Text {
	t := kit.Tabular(kit.TextFunc(read, 12, kit.Medium, tint))
	t.MaxLines, t.Style.FlexShrink = 1, core.NoShrink
	return t
}

func swatch(tint core.Color) core.Node {
	return core.View{Style: core.Style{Width: core.Pt(9), Height: core.Pt(9), CornerRadius: 2.5, Background: tint, FlexShrink: core.NoShrink}}
}

// row is a reading: its name at the left, after the colour that stands for it in the chart if there is one, and its figure at the right.
func row(l look, key core.Color, name string, read func() string) core.View {
	v := horizontal(5, label(name, l.label), spacer(), figure(read, l.value))
	if key != 0 {
		v.Children = append([]core.Node{swatch(key)}, v.Children...)
	}
	v.Style.Height = core.Pt(rowHeight)
	return v
}

// share is a part of a level, from 0 to 1, in its colour.
type share struct {
	part float64
	tint core.Color
}

// level is a bar filled from the left by the shares, one after the other. It takes the room there is when width is 0.
func level(h hue, width core.Points, shares func() []share) core.Node {
	style := core.Style{Height: core.Pt(levelHeight), CornerRadius: levelRound, Background: h.track, Overflow: core.Hidden, FlexShrink: core.NoShrink}
	if width > 0 {
		style.Width = core.Pt(width)
	}
	return core.View{AccessibilityElementsHidden: hidden, Style: style, Children: []core.Node{core.Canvas{Style: core.Style{Height: core.Pt(levelHeight)}, Draw: func(d *core.Drawing, size core.Size) {
		x := float32(0)
		for _, s := range shares() {
			w := float32(size.Width) * float32(clamp01(s.part))
			d.SetFillColor(s.tint).FillRect(x, 0, w, float32(size.Height))
			x += w
		}
	}}}}
}

// levelRow is a reading with its level between its name and its figure.
func levelRow(l look, h hue, name string, read func() string, shares func() []share) core.View {
	value := figure(read, l.value)
	value.Style.Width, value.Style.TextAlign = core.Pt(36), core.TextAlignEnd
	v := horizontal(6, label(name, l.label), spacer(), level(h, 116, shares), value)
	v.Style.Height = core.Pt(rowHeight)
	return v
}

// section is a group of a panel under its title, apart from the one before by a thin line.
type section struct {
	title string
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
	margin := sheetMargin
	if s.bleed {
		margin = 0
	}
	top := core.Points(3)
	if s.titled == nil && s.title != "" {
		s.titled = func() string { return s.title }
	}
	if s.titled == nil {
		top = 6
	}
	body := core.View{TestID: s.id, Style: core.Style{Padding: core.Edges{Top: top, Bottom: 8, Left: margin, Right: margin}}, Children: s.body}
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
	build := func(*core.Scope) core.Node {
		nodes := []core.Node{hairline(l)}
		if s.titled != nil {
			nodes = append(nodes, title(l, s.titled))
		}
		return core.View{Children: append(nodes, body)}
	}
	if s.shown == nil {
		return build(cx)
	}
	return core.Show{When: s.shown, Then: build}
}

func title(l look, name func() string) core.Node {
	t := kit.TextFunc(func() string { return strings.ToUpper(name()) }, 11, kit.Semibold, l.title)
	t.Role, t.MaxLines = core.RoleHeader, 1
	t.Style.LetterSpacing, t.Style.TextAlign = .4, core.TextAlignCenter
	t.Style.Padding = core.Edges{Top: 8, Bottom: 3, Left: sheetMargin, Right: sheetMargin}
	return t
}

// sheet stacks the sections, which scroll on a display too low for all of them. The first needs no line over it.
func sheet(cx *core.Scope, l look, fly *flyout, sections []section) core.Node {
	nodes := make([]core.Node, len(sections))
	for i, s := range sections {
		nodes[i] = s.render(cx, l, fly)
	}
	// The line over the first section lies outside what the sheet shows.
	return core.Scroll{TestID: "sheet", Style: core.Style{FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}, Children: []core.Node{core.View{Style: core.Style{Margin: core.Edges{Top: -1}, FlexShrink: core.NoShrink}, Children: nodes}}}
}

// hidden keeps what only repeats a reading from the screen reader.
func hidden() bool { return true }
