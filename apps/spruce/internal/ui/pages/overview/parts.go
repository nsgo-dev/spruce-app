package overview

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/overview/locales"
)

// The parts below are used by this page only, so they stay here rather than in kit.

// gradientFigure is the conclusion's figure: 56-point bold tabular digits filled with the accent gradient.
func gradientFigure(pal kit.Palette, text func() string, testID string) core.Node {
	st := core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontHero, FontWeight: kit.Bold,
		LetterSpacingEm: kit.LetterSpacingStat, FontVariant: core.FontTabularNums, Color: pal.HeroGradientTo, WhiteSpace: core.WhiteSpaceNoWrap}
	top := st
	top.Color = pal.HeroGradientFrom
	mask := kit.Linear(135, kit.Stop(core.RGBA(0xffffff, 1), 0), kit.Stop(core.RGBA(0xffffff, 0), 100))
	return core.View{Children: []core.Node{
		core.Text{ContentFunc: text, TestID: testID, Style: st},
		core.View{AccessibilityElementsHidden: func() bool { return true }, PointerEvents: core.PointerEventsNone,
			Style:    core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Mask: &mask},
			Children: []core.Node{core.Text{ContentFunc: text, Style: top}}},
	}}
}

// to is a fixed link target.
func to(r nav.Route) func() nav.Route { return func() nav.Route { return r } }

// text is the message say names, in the language the page shows.
func (p *page) text(say func(locales.Messages) string) func() string {
	return func() string { return say(p.msgs()) }
}

// cardStyle is the glass card of the browse cards (.smart-source-card).
func cardStyle(pal kit.Palette) core.Style {
	return core.Style{Gap: 6, MinWidth: core.Pt(0), Padding: core.Symmetric(18, 20), CornerRadius: kit.RadiusCard,
		Background: pal.SurfaceCard, BorderWidth: 1, BorderColor: pal.BorderCard}
}

// cardHead is a card's tile and title (.smart-source-head).
func cardHead(pal kit.Palette, tone kit.Tone, glyph string, size, glyphSize core.Points, title string) core.Node {
	text := kit.Text(title, kit.FontCardTitle, kit.Semibold, pal.Text)
	text.Style.FlexShrink = core.Shrink(1)
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Margin: core.Edges{Bottom: 4}},
		Children: []core.Node{
			kit.IconTile{Tone: tone, Size: size, GlyphSize: glyphSize, Glyph: glyph, Radius: kit.RadiusCardIcon},
			text,
		}}
}

// listRow is a row of a card that lists things under each other, with a line over every row but the first.
func listRow(pal kit.Palette, first bool) core.Style {
	st := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14, Padding: core.Symmetric(12, 18), BorderColor: pal.BorderSubtle}
	if !first {
		st.Borders = core.Edges{Top: 1}
	}
	return st
}

// oneLine is a row's name, shortened in the middle when it does not fit.
func oneLine(s string, color core.Color) core.Text {
	t := kit.Text(s, kit.FontBody, kit.Semibold, color)
	t.MaxLines, t.EllipsizeMode = 1, core.EllipsizeMiddle
	return t
}

// cardGrid lays cards out in columns of at least 200 points (.smart-source-grid).
func cardGrid(label, testID string, cards ...core.Node) core.Node {
	return core.View{Role: core.RoleGroup, Label: label, TestID: testID,
		Style:    core.Style{Display: core.DisplayGrid, GridTemplateColumns: "repeat(auto-fit, minmax(200px, 1fr))", Gap: 14},
		Children: cards}
}

// mutedText is a line in the muted color (.smart-source-note); warning switches it to the warning color.
func mutedText(pal kit.Palette, text func() string, warning func() bool, testID string) core.Text {
	return core.Text{ContentFunc: text, TestID: testID, StyleFunc: func() core.Style {
		c := pal.TextMuted
		if warning != nil && warning() {
			c = pal.Warning
		}
		return core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.45, Color: c}
	}}
}

// bodyText is a line of body text in color, wrapping.
func bodyText(text func() string, color core.Color, testID string) core.Text {
	return core.Text{ContentFunc: text, TestID: testID,
		Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5, Color: color}}
}

// row lays children out in a row that wraps, gap points apart.
func row(gap core.Points, children ...core.Node) core.View {
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, ColumnGap: gap, RowGap: 6}, Children: children}
}
