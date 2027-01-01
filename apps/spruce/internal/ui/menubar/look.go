package menubar

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
)

// look is the colours of the panels: one quiet sheet, with the readings on black instruments that look the same on a light and a dark sheet.
type look struct {
	sheet, hair, over    core.Color
	title, label, value  core.Color
	screen, screenText   core.Color
	warning, danger      core.Color
	focus                *core.Style
	blue, blueFill       core.Color
	red, redFill         core.Color
	violet, violetFill   core.Color
	grey, load, longLoad core.Color
}

func lookOf(p kit.Palette) look {
	l := look{
		sheet: core.RGBA(0xfafafa, .9), hair: core.RGBA(0x000000, .12), over: core.RGBA(0x000000, .15),
		title: core.RGB(0x1474d4), label: core.RGB(0x686868), value: core.RGB(0x2b2b2b),
		screen: core.RGB(0x151515), screenText: core.RGB(0xa6a6a6),
		warning: p.Warning, danger: p.Danger, focus: kit.FocusRingOf(p, 2, -2),
		blue: core.RGB(0x5bbcf7), blueFill: core.RGB(0x265f86),
		red: core.RGB(0xf0493d), redFill: core.RGB(0x86201b),
		violet: core.RGB(0x9a6ae0), violetFill: core.RGB(0x4b2f78),
		grey: core.RGB(0x979797), load: core.RGB(0xa3241d), longLoad: core.RGB(0xc2c2c2),
	}
	if p.Dark {
		l.sheet, l.hair, l.over = core.RGBA(0x262626, .88), core.RGBA(0xffffff, .14), core.RGBA(0xffffff, .13)
		l.title, l.label, l.value = core.RGB(0x4da3ff), core.RGB(0xa6a6a6), core.RGB(0xe6e6e6)
		l.screen = core.RGB(0x0f0f0f)
	}
	if p.HighContrast {
		l.sheet, l.hair, l.over = p.SurfaceSidebar, p.BorderCard, p.CardHover
		l.title, l.label, l.value = p.Accent, p.TextSecondary, p.Text
		l.screen, l.screenText = core.RGB(0x000000), core.RGB(0xffffff)
	}
	return l
}

const (
	// sheetMargin is between the edge of the panel and its texts and charts.
	sheetMargin core.Points = 12
	rowHeight   core.Points = 16
	screenRound core.Points = 3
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
	t := kit.Tabular(kit.TextFunc(read, 12, kit.Regular, tint))
	t.MaxLines, t.Style.FlexShrink = 1, core.NoShrink
	return t
}

func swatch(tint core.Color) core.Node {
	return core.View{Style: core.Style{Width: core.Pt(9), Height: core.Pt(9), CornerRadius: 2, Background: tint, FlexShrink: core.NoShrink}}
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
func level(l look, width core.Points, shares func() []share) core.Node {
	style := core.Style{Height: core.Pt(11), CornerRadius: screenRound, Background: l.screen, Overflow: core.Hidden, FlexShrink: core.NoShrink}
	if width > 0 {
		style.Width = core.Pt(width)
	}
	return core.View{AccessibilityElementsHidden: hidden, Style: style, Children: []core.Node{core.Canvas{Style: core.Style{Height: core.Pt(11)}, Draw: func(d *core.Drawing, size core.Size) {
		x := float32(0)
		for _, s := range shares() {
			w := float32(size.Width) * float32(clamp01(s.part))
			d.SetFillColor(s.tint).FillRect(x, 0, w, float32(size.Height))
			x += w
		}
	}}}}
}

// levelRow is a reading with its level between its name and its figure.
func levelRow(l look, name string, read func() string, shares func() []share) core.View {
	value := figure(read, l.value)
	value.Style.Width, value.Style.TextAlign = core.Pt(36), core.TextAlignEnd
	v := horizontal(6, label(name, l.label), spacer(), level(l, 118, shares), value)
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
		top = 7
	}
	body := core.View{TestID: s.id, Style: core.Style{Padding: core.Edges{Top: top, Bottom: 7, Left: margin, Right: margin}}, Children: s.body}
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
	t := kit.TextFunc(func() string { return strings.ToUpper(name()) }, 10.5, kit.Medium, l.title)
	t.Role, t.MaxLines = core.RoleHeader, 1
	t.Style.LetterSpacing, t.Style.TextAlign = .4, core.TextAlignCenter
	t.Style.Padding = core.Edges{Top: 7, Bottom: 2, Left: sheetMargin, Right: sheetMargin}
	return t
}

// sheet stacks the sections. The first needs no line over it.
func sheet(cx *core.Scope, l look, fly *flyout, sections []section) core.Node {
	nodes := make([]core.Node, len(sections))
	for i, s := range sections {
		nodes[i] = s.render(cx, l, fly)
	}
	// The line over the first section lies outside what the sheet shows.
	return core.View{Style: core.Style{Overflow: core.Hidden}, Children: []core.Node{core.View{Style: core.Style{Margin: core.Edges{Top: -1}}, Children: nodes}}}
}

// hidden keeps what only repeats a reading from the screen reader.
func hidden() bool { return true }
