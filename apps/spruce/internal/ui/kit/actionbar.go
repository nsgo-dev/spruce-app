package kit

import "github.com/nsgo-dev/nsgo/core"

// Stat is a figure beside the action button, e.g. 已选择 / 4 项; the zero Stat shows nothing.
type Stat struct {
	Label, Value string
}

// ActionButton is the action bar's round button. Tooltip, when set, shows on hover, also while the button is off (why it is).
type ActionButton struct {
	Label    string
	OnPress  func()
	Disabled func() bool
	Ref      *core.Ref
	TestID   string
	Tooltip  core.Node
	// Why, when set, says why the button is disabled: its tooltip (over Tooltip), and its name for assistive technology.
	Why string
}

// ActionBar is the bottom of a page: the round action button between two figures, as on the 维护 page. It sits at the bottom of the page's column (its top margin takes the free space).
type ActionBar struct {
	Start, End func() Stat
	Button     ActionButton
}

// Render implements core.Node.
func (a ActionBar) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	tip := a.Button.Tooltip
	if a.Button.Why != "" {
		tip = TooltipOf(p, a.Button.Why)
	}
	return core.View{
		Style: core.Style{AutoMargin: core.SideTop, Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter,
			JustifyContent: core.JustifyCenter, Gap: 28, Padding: core.Edges{Top: 18}},
		Children: []core.Node{
			statView(p, a.Start, true),
			RunButton{Text: a.Button.Label, OnPress: a.Button.OnPress, Disabled: a.Button.Disabled, Ref: a.Button.Ref, TestID: a.Button.TestID,
				Label: a.Button.Why, Tooltip: tip},
			statView(p, a.End, false),
		},
	}
}

// statWidth is where a figure's text wraps: two of them beside the button fit the main area of the smallest window.
const statWidth core.Points = 210

// statView is one figure, right-aligned left of the button (end) and left-aligned right of it.
func statView(p Palette, stat func() Stat, end bool) core.Node {
	align, text := core.AlignStart, core.TextAlignStart
	if end {
		align, text = core.AlignEnd, core.TextAlignEnd
	}
	get := func() Stat {
		if stat == nil {
			return Stat{}
		}
		return stat()
	}
	return core.View{
		Style: core.Style{Gap: 2, MinWidth: core.Pt(140), MaxWidth: core.Pt(statWidth), AlignItems: align, TextAlign: text},
		Children: []core.Node{
			TextFunc(func() string { return get().Label }, FontSmall, Regular, p.TextMuted),
			core.Text{ContentFunc: func() string { return get().Value }, MaxLines: 2,
				Style: core.Style{FontFamily: FontSans(), FontSize: FontStat, FontWeight: Bold, LetterSpacingEm: LetterSpacingStat, Color: p.Text}},
		},
	}
}
