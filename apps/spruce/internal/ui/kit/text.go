package kit

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// lineBox is the height of a line of text of size, as a multiple of it. Without one a line is as tall as the fonts its characters need, so a Chinese, Japanese or Korean text is taller than a Latin one of the same size and the two do not line up beside each other. The box is a whole number of points at the size as drawn, which keeps what follows on the pixel grid.
func lineBox(size core.Points) float32 {
	multiple := 1.35
	if size >= FontTitle {
		multiple = 1.25
	}
	return float32(math.Round(float64(size)*multiple) / float64(size))
}

// textStyle is the style of a text in the app's font.
func textStyle(size core.Points, weight core.FontWeight, color core.Color) core.Style {
	return core.Style{FontFamily: FontSans(), FontSize: size, FontWeight: weight, Color: color, LineHeightMultiple: lineBox(size)}
}

// Text returns s in the app's font at size, weight and color.
func Text(s string, size core.Points, weight core.FontWeight, color core.Color) core.Text {
	return core.Text{Content: s, Style: textStyle(size, weight, color)}
}

// TextFunc returns a text showing what fn returns, as it changes.
func TextFunc(fn func() string, size core.Points, weight core.FontWeight, color core.Color) core.Text {
	return core.Text{ContentFunc: fn, Style: textStyle(size, weight, color)}
}

// Tabular returns t with tabular figures, for numbers that change in place.
func Tabular(t core.Text) core.Text {
	t.Style.FontVariant |= core.FontTabularNums
	return t
}

// SectionTitle is the small spaced heading over a group of cards or rows (.space-section-title, .smart-section-title, a detail card's section).
func SectionTitle(s string) core.Text {
	return core.Text{Content: s, Role: core.RoleHeader, Style: core.Style{FontFamily: FontSans(), FontSize: FontSection,
		FontWeight: Semibold, LetterSpacingEm: LetterSpacingSection, Color: ColorTextSection}}
}

// Weights, for Text.
const (
	Regular  = core.FontWeightNormal
	Medium   = core.FontWeightMedium
	Semibold = core.FontWeightSemibold
	Bold     = core.FontWeightBold
)
