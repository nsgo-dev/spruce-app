package table

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
)

// looks are the table's colors in one appearance.
type looks struct {
	text, secondary, muted, highlight core.Color
	line, hover                       core.Color
	badge, badgeBorder                core.Color
	// selected fills the selected row, and quietSelected is what secondary and muted texts are written in on it.
	selected, quietSelected core.Color
	focus                   *core.Style
	tooltip                 core.Style
}

// looksOf is the only place the table chooses colors in.
func looksOf(p kit.Palette) looks {
	l := looks{text: p.Text, secondary: p.TextSecondary, muted: p.TextMuted, highlight: p.Warning,
		line: p.BorderSubtle, hover: p.SurfaceRowHover, badge: p.BorderSubtle,
		selected: p.SurfaceNavActive, quietSelected: p.TextSecondary, focus: kit.FocusRingOf(p, 2, -2),
		tooltip: core.Style{MaxWidth: core.Pt(420), Padding: core.Symmetric(4, 8), CornerRadius: 6, Background: p.SurfaceTooltip, Color: p.TextTooltip, FontFamily: kit.FontSans(), FontSize: kit.FontSmall}}
	if p.HighContrast {
		// The line's color is opaque there, too close to the text on it for a fill: it outlines the badge.
		l.badge, l.badgeBorder = 0, p.BorderSubtle
	}
	return l
}

// ink is the text color of a cell of emphasis e.
func (l looks) ink(e Emphasis, selected bool) core.Color {
	switch {
	case selected && (e == Secondary || e == Muted):
		return l.quietSelected
	case selected:
		return l.text
	case e == Secondary:
		return l.secondary
	case e == Muted:
		return l.muted
	case e == Highlight:
		return l.highlight
	}
	return l.text
}
