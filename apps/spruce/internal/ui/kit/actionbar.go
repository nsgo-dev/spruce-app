package kit

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// Stat is a figure in a page's action bar.
type Stat struct {
	Label, Value string
}

// ActionButton retains the focus target and the reason a clean is unavailable.
type ActionButton struct {
	Label string
	// LabelFunc, when set, replaces Label as it changes, for a button named after what it does to the selection.
	LabelFunc func() string
	OnPress   func()
	Disabled  func() bool
	Ref       *core.Ref
	TestID    string
	Why       string
	Tooltip   core.Node
}

// ActionBar keeps the selection summary and primary action visible together. End is optional.
type ActionBar struct {
	Start, End func() Stat
	// Notes, when set, are small lines beside the figures, under each other.
	Notes  func() []string
	Button ActionButton
}

func (a ActionBar) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	b := a.Button
	var end core.Node
	if a.End != nil {
		end = core.Group{core.View{Style: core.Style{Width: core.Pt(1), Height: core.Pt(28), Background: p.BorderSubtle}}, statView(p, "action-end", a.End)}
	}
	return core.View{TestID: "action-bar",
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 18, MinWidth: core.Pt(0), FlexShrink: core.NoShrink,
			Padding: core.Symmetric(10, 16), Background: p.SurfaceCard, BorderColor: p.BorderCard, BorderWidth: 1, CornerRadius: RadiusCard},
		Children: []core.Node{
			statView(p, "action-start", a.Start),
			end,

			notes(p, a.Notes),
			Button{Text: b.Label, TextFunc: b.LabelFunc, OnPress: b.OnPress, Disabled: b.Disabled, Ref: b.Ref, TestID: b.TestID, Label: b.Why, Tooltip: b.Why, Variant: ButtonAccent, Large: true}.render(p, b.Tooltip),
		}}
}

// notes take the room the figures and the button leave, so long ones wrap instead of cutting a figure short.
func notes(p Palette, lines func() []string) core.Node {
	text := func() string {
		if lines == nil {
			return ""
		}
		return strings.Join(lines(), "\n")
	}
	return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}, Children: []core.Node{
		core.Show{When: func() bool { return text() != "" }, Then: func(*core.Scope) core.Node {
			t := Tabular(TextFunc(text, FontSmall, Regular, p.TextMuted))
			t.TestID, t.Style.LineHeightMultiple = "action-notes", 1.45
			return t
		}},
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
