package kit

import "github.com/nsgo-dev/nsgo/core"

// Stat is a figure in a page's action bar.
type Stat struct {
	Label, Value string
}

// ActionButton retains the focus target and the reason a clean is unavailable.
type ActionButton struct {
	Label    string
	OnPress  func()
	Disabled func() bool
	Ref      *core.Ref
	TestID   string
	Why      string
	Tooltip  core.Node
}

// ActionBar keeps the selection summary and primary action visible together.
type ActionBar struct {
	Start, End func() Stat
	Button     ActionButton
}

func (a ActionBar) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	b := a.Button
	return core.View{TestID: "action-bar",
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 18, MinWidth: core.Pt(0), FlexShrink: core.NoShrink,
			Padding: core.Symmetric(10, 16), Background: p.SurfaceCard, BorderColor: p.BorderCard, BorderWidth: 1, CornerRadius: RadiusCard},
		Children: []core.Node{
			statView(p, "action-start", a.Start),
			core.View{Style: core.Style{Width: core.Pt(1), Height: core.Pt(28), Background: p.BorderSubtle}},
			statView(p, "action-end", a.End),
			core.View{Style: core.Style{FlexGrow: 1}},
			Button{Text: b.Label, OnPress: b.OnPress, Disabled: b.Disabled, Ref: b.Ref, TestID: b.TestID, Label: b.Why, Tooltip: b.Why, Variant: ButtonAccent, Large: true}.render(p, b.Tooltip),
		}}
}

func statView(p Palette, id string, stat func() Stat) core.Node {
	if stat == nil {
		return nil
	}
	label := TextFunc(func() string { return stat().Label }, FontSmall, Regular, p.TextMuted)
	label.MaxLines, label.EllipsizeMode = 1, core.EllipsizeMiddle
	value := Tabular(TextFunc(func() string { return stat().Value }, FontCardTitle, Semibold, p.Text))
	return core.View{TestID: id, Style: core.Style{Gap: 2, MinWidth: core.Pt(0), MaxWidth: core.Pct(34), FlexShrink: core.Shrink(1)}, Children: []core.Node{label, value}}
}
