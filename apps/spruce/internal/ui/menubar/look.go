package menubar

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
)

// tone is a colour of a chart: its line, or what is solid, and the area under the line.
type tone struct{ line, fill core.Color }

// hue is the colour of one metric in three steps that differ in lightness, for the parts of it, and the pane behind them. Nothing but a strained reading takes another colour.
type hue struct {
	main, deep, pale tone
	pane             core.Color
}

// look is the colours of the panels.
type look struct {
	sheet, hair, over   core.Color
	title, label, value core.Color
	warning, danger     core.Color
	rest                core.Color
	focus               *core.Style
	hues                map[Kind]hue
}

func lookOf(p kit.Palette) look {
	l := look{
		sheet: core.RGBA(0xfcfcfd, .92), hair: core.RGBA(0x1a2a44, .09), over: core.RGBA(0x1a2a44, .06),
		title: p.TextSecondary, label: p.TextSecondary, value: p.Text,
		warning: p.Warning, danger: p.Danger, rest: core.RGBA(0x1a2a44, .2), focus: kit.FocusRingOf(p, 2, -2),
	}
	if p.Dark {
		l.sheet, l.hair, l.over, l.rest = core.RGBA(0x23262c, .9), core.RGBA(0xffffff, .09), core.RGBA(0xffffff, .07), core.RGBA(0xffffff, .26)
	}
	if p.HighContrast {
		l.sheet, l.hair, l.over, l.rest = p.SurfaceSidebar, p.BorderCard, p.CardHover, p.BorderCard
	}
	cpu, memory, gpu, disk, network, battery := p.ChartCPU, p.ChartMemory, p.ChartGPU, p.ChartDiskRead, p.ChartNetDown, p.PressureNormal
	if !p.Dark && !p.HighContrast {
		// The window's colours are dark enough for thin lines on white; the areas and bars here take a lighter step of the same hues.
		cpu, memory, gpu, disk, network, battery = core.RGB(0x3b82f6), core.RGB(0x8b5cf6), core.RGB(0xec5a9c), core.RGB(0x14a3c7), core.RGB(0x12ad8b), core.RGB(0x22b573)
	}
	l.hues = map[Kind]hue{
		KindCPU: hueOf(p, cpu), KindMemory: hueOf(p, memory), KindGPU: hueOf(p, gpu), KindDisk: hueOf(p, disk),
		KindNetwork: hueOf(p, network), KindTemperature: hueOf(p, cpu), KindBattery: hueOf(p, battery),
	}
	return l
}

func hueOf(p kit.Palette, main core.Color) hue {
	deep, pale, pane := mix(main, core.RGB(0x000000), .34), mix(main, core.RGB(0xffffff), .5), float32(.09)
	if p.Dark {
		deep, pane = mix(main, core.RGB(0x000000), .3), .11
	}
	h := hue{main: tone{main, withAlpha(main, .32)}, deep: tone{deep, withAlpha(deep, .5)}, pale: tone{pale, withAlpha(pale, .42)}, pane: withAlpha(main, pane)}
	if p.HighContrast {
		h.main.fill, h.deep.fill, h.pale.fill, h.pane = main, deep, pale, p.MeterTrack
	}
	return h
}

// mix is a with a part of b in it.
func mix(a, b core.Color, part float32) core.Color {
	var c core.Color
	for shift := 8; shift < 32; shift += 8 {
		x, y := float32(a>>shift&0xff), float32(b>>shift&0xff)
		c |= core.Color(uint8(x+(y-x)*part+.5)) << shift
	}
	return c | 0xff
}

const (
	// sheetMargin is between the edge of the panel and its texts and charts.
	sheetMargin core.Points = 12
	rowHeight   core.Points = 16
	screenRound core.Points = 4
	levelHeight core.Points = 8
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
func level(h hue, width core.Points, shares func() []share) core.Node {
	style := core.Style{Height: core.Pt(levelHeight), CornerRadius: levelHeight / 2, Background: h.pane, Overflow: core.Hidden, FlexShrink: core.NoShrink}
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
	v := horizontal(6, label(name, l.label), spacer(), level(h, 118, shares), value)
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
