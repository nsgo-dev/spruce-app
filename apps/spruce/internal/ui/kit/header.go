package kit

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/ui/nav"
)

// PageHeader is the top of every page, as the 维护 design draws it: the title and the subtitle, from the page's nav.Meta, and the actions on the right.
//
// The subtitle says a live fact or a safety promise, otherwise nothing: a page without one has no line for it. From left to right the actions are the links to other pages and the secondary actions (Actions), then the button that reads the page again (Reread), always at the right edge. It reaches the top of the window and drags it; the actions stay clear of the Windows caption buttons. A drill-down view (a route with a Parent) has a button back beside the title, which calls Navigator.Back; it needs the shell's Navigator (nav.Key) and is left out without one. The title stands at the same height on every page, with or without a subtitle, actions or the button.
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

// HeaderTop is from the top of the window to the line a page's title stands on.
const HeaderTop core.Points = 16

// TitleLine is the line of a page's title: as tall as a button, so the title stays in place whether actions stand beside it or not.
func TitleLine(children ...core.Node) core.View {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, MinHeight: core.Pt(38), MinWidth: core.Pt(0)}, Children: children}
}

// Render implements core.Node.
func (h PageHeader) Render(cx *core.Scope) core.Node {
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
	line := TitleLine(core.Text{ContentFunc: func() string { return h.Route.Title(cx) }, Role: core.RoleHeader, Style: textStyle(FontTitle, Bold, p.Text)})
	if parent, navigator := h.Route.Meta().Parent, nav.Use(cx); parent != "" && navigator != nil {
		// The glyph, not the button around it, stands on the page's left edge.
		line.Children = slices.Insert(line.Children, 0, core.Node(core.View{Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff}, Style: core.Style{Margin: core.Edges{Left: -9}},
			Children: []core.Node{IconButton{Glyph: "chevron-left", LabelFunc: func() string { return parent.BackTo(cx) }, TestID: "back", OnPress: navigator.Back}}}))
	}
	title := core.View{Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{line, under}}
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
				Gap: 12, Padding: core.Edges{Top: HeaderTop, Right: desktop.TitleBar(cx).Right}}
		},
		Children: children,
	}
}
