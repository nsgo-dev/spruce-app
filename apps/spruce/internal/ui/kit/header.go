package kit

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/ui/nav"
)

// PageHeader is the top of every page, as the 维护 design draws it: the title and the subtitle, from the page's nav.Meta, and the actions on the right.
//
// The subtitle says a live fact or a safety promise, otherwise nothing: a page without one has no line for it. From left to right the actions are the links to other pages and the secondary actions (Actions), then the button that reads the page again (Reread), always at the right edge. It reaches the top of the window and drags it; the actions stay clear of the Windows caption buttons. A drill-down view (a route with a Parent) has a link back above the title, 「‹ 概览」, which calls Navigator.Back; it needs the shell's Navigator (nav.Key) and is left out without one.
type PageHeader struct {
	Route nav.Route
	// Subtitle replaces the route's own, for a page that says what it shows now; the line is gone while it is "".
	Subtitle func() string
	// SubtitleNode takes the subtitle's place when it is more than a text, such as a check's progress with its spinner. It uses FontBody and TextSecondary.
	SubtitleNode core.Node
	Actions      []core.Node
	// Reread is a Reread, or what stands in for it while the page is being read, such as a button that stops it.
	Reread core.Node
}

// Render implements core.Node.
func (h PageHeader) Render(cx *core.Scope) core.Node {
	m := h.Route.Meta()
	row := h.row(cx, m)
	navigator := nav.Use(cx)
	if m.Parent == "" || navigator == nil {
		return row
	}
	back := core.View{Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff}, Style: core.Style{AlignSelf: core.AlignStart, Margin: core.Edges{Left: -4}},
		Children: []core.Node{Button{Variant: ButtonLink, Quiet: true, TextFunc: func() string { return "‹ " + m.Parent.Title(cx) }, TestID: "back", OnPress: navigator.Back}}}
	row.StyleFunc = func() core.Style {
		return core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween,
			Gap: 12, Padding: core.Edges{Right: desktop.TitleBar(cx).Right}}
	}
	return core.View{Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn}, Style: core.Style{Padding: core.Edges{Top: 4}},
		Children: []core.Node{back, row}}
}

// row is the title and the subtitle, and the actions.
func (h PageHeader) row(cx *core.Scope, m nav.Meta) core.View {
	p := PaletteOf(cx)
	under := h.SubtitleNode
	if under == nil {
		subtitle := h.Subtitle
		if subtitle == nil {
			subtitle = func() string { return h.Route.Subtitle(cx) }
		}
		under = core.Show{When: func() bool { return subtitle() != "" }, Then: func(*core.Scope) core.Node {
			return TextFunc(subtitle, FontBody, Regular, p.TextSecondary)
		}}
	}
	title := core.View{Style: core.Style{Gap: 3, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
		core.Text{ContentFunc: func() string { return h.Route.Title(cx) }, Role: core.RoleHeader, Style: textStyle(FontTitle, Bold, p.Text)},
		under,
	}}
	children := []core.Node{title}
	actions := h.Actions
	if h.Reread != nil {
		actions = append(slices.Clip(actions), h.Reread)
	}
	if len(actions) > 0 {
		children = append(children, core.View{Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff},
			Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 10, MaxWidth: core.Pct(100)}, Children: actions})
	}
	return core.View{
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		StyleFunc: func() core.Style {
			return core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween,
				Gap: 12, Padding: core.Edges{Top: 20, Right: desktop.TitleBar(cx).Right}}
		},
		Children: children,
	}
}
