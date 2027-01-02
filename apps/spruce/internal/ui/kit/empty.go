package kit

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// EmptyState fills a page or a list that has nothing to show, e.g. 没有找到可以清理的内容: a 56-point tile (when Glyph is set), the title, the description and an action below. The tile pops in and the rest rises after it. The full form is for a page that is itself empty and names the next step with one Action where there is one; Compact is for a card or a panel inside a page, whose hint must not be as large as the page's title. A search that leaves nothing shows NoMatches instead.
type EmptyState struct {
	Compact            bool
	Title, Description string
	Tone               Tone
	Glyph              string
	Action             core.Node
	TestID             string
}

// Render implements core.Node.
func (e EmptyState) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	tile := IconTile{Tone: e.Tone, Size: 56, GlyphSize: 26, Glyph: e.Glyph, Radius: 16}
	title, body := Text(e.Title, FontTitle, Bold, p.Text), FontSubheading
	if e.Compact {
		tile.Size, tile.GlyphSize, tile.Radius = 40, 20, 12
		title, body = Text(e.Title, FontCardTitle, Semibold, p.TextSecondary), FontBody
	}
	var children []core.Node
	if e.Glyph != "" {
		children = append(children, core.View{Style: core.Style{Animated: Enter(cx, EnterPop, 0)}, Children: []core.Node{tile}})
	}
	var text []core.Node
	title.Style.TextAlign = core.TextAlignCenter
	text = append(text, title)
	if e.Description != "" {
		text = append(text, core.Text{Content: e.Description, Style: core.Style{MaxWidth: core.Pt(440), TextAlign: core.TextAlignCenter,
			LineHeightMultiple: 1.5, FontFamily: FontSans(), FontSize: body, Color: p.TextOverlaySub}})
	}
	if e.Action != nil {
		text = append(text, e.Action)
	}
	children = append(children, core.View{Style: core.Style{AlignItems: core.AlignCenter, Gap: 12, MaxWidth: core.Pct(100), Animated: Enter(cx, EnterRise, 80*time.Millisecond)},
		Children: text})
	return core.View{TestID: e.TestID, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		Gap: 12, Padding: core.Symmetric(24, 0)}, Children: children}
}

// ErrorLine is a line in the warning color that is there only while Text returns something, announced to screen readers as it appears; it fades in.
type ErrorLine struct {
	Text   func() string
	TestID string
}

// Render implements core.Node.
func (e ErrorLine) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	return core.Show{When: func() bool { return e.Text != nil && e.Text() != "" }, Then: func(cx *core.Scope) core.Node {
		// A live region speaks when its text changes, not as it mounts with it.
		cx.Announce(core.Untracked(cx, e.Text))
		return Appear{Entrance: EnterFade, Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
			core.Text{ContentFunc: e.Text, LiveRegion: core.LiveRegionPolite, TestID: e.TestID, Role: core.RoleAlert,
				Style: core.Style{FontFamily: FontSans(), FontSize: FontBody, LineHeightMultiple: 1.5, Color: p.Warning}}}}
	}}
}

// Notice is a line of information under a list or a figure, in the secondary color, or the warning color when Tone is above LevelNormal.
type Notice struct {
	Text   func() string
	Tone   Level
	TestID string
}

// Render implements core.Node.
func (n Notice) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	c := p.TextSecondary
	if n.Tone > LevelNormal {
		c = p.Warning
	}
	return core.Show{When: func() bool { return n.Text != nil && n.Text() != "" }, Then: func(*core.Scope) core.Node {
		return core.Text{ContentFunc: n.Text, TestID: n.TestID, Style: core.Style{FontFamily: FontSans(), FontSize: FontBody, LineHeightMultiple: 1.5, Color: c}}
	}}
}
