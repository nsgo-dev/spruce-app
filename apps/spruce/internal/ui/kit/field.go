package kit

import "github.com/nsgo-dev/nsgo/core"

// Field is a text field: with Suffix, the 设置 page's 96-point number field with its unit after it; otherwise the 34-point round search field (with Glyph before its text) that takes the width it gets. Invalid draws its border in the warning color and tells assistive technology; Disabled keeps the user from editing it.
type Field struct {
	Value       func() string
	OnChange    func(string)
	OnBlur      func()
	OnSubmit    func(string)
	Placeholder string
	Suffix      func() string
	Label       string
	Invalid     func() bool
	Disabled    func() bool
	Glyph       string
	Ref         *core.Ref
	TestID      string
	// end is at the end of the search field.
	end core.Node
}

// Render implements core.Node.
func (f Field) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	if f.Suffix != nil {
		input := core.Input{Value: f.Value, OnChange: f.OnChange, OnBlur: f.OnBlur, OnSubmit: f.OnSubmit, Placeholder: f.Placeholder,
			Label: f.Label, Invalid: f.Invalid, Disabled: f.Disabled, Ref: f.Ref, TestID: f.TestID, KeyboardType: core.KeyboardNumber,
			StyleFunc: func() core.Style {
				border := p.BorderCard
				if is(f.Invalid) {
					border = p.Warning
				}
				return core.Style{Width: core.Pt(96), MinHeight: core.Pt(34), Padding: core.Symmetric(0, 12), BorderWidth: 1, BorderColor: border,
					CornerRadius: 10, Background: p.SurfaceList, Color: p.Text, FontFamily: FontSans(), FontSize: FontSubheading,
					FontVariant: core.FontTabularNums, TextAlign: core.TextAlignEnd, PlaceholderColor: p.InputPlaceholder,
					FocusVisible: FocusRingOf(p, 2, 1)}
			}}
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8},
			Children: []core.Node{input, core.Text{ContentFunc: f.Suffix, Style: core.Style{MinWidth: core.Pt(24), FontFamily: FontSans(),
				FontSize: FontBody, Color: p.TextSecondary}}}}
	}
	input := core.Input{Value: f.Value, OnChange: f.OnChange, OnBlur: f.OnBlur, OnSubmit: f.OnSubmit, Placeholder: f.Placeholder,
		Label: f.Label, Invalid: f.Invalid, Disabled: f.Disabled, Ref: f.Ref, TestID: f.TestID,
		Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Height: core.Pt(34), Color: p.Text, FontFamily: FontSans(), FontSize: FontBody,
			PlaceholderColor: p.InputPlaceholder}}
	children := []core.Node{input}
	if f.Glyph != "" {
		children = append([]core.Node{Glyph{Name: f.Glyph, Size: 14, Color: p.InputPlaceholder}}, children...)
	}
	right := core.Points(14)
	if f.end != nil {
		children, right = append(children, f.end), 6
	}
	// The ring is the border and a point around it: a press shows it too, as the caret alone is easy to miss, so it must not be the loudest shape of the page.
	ring := FocusRingOf(p, 1, 0)
	ring.BorderColor = p.Accent
	return core.View{
		StyleFunc: func() core.Style {
			border := p.InputBorder
			if f.Glyph != "" && !p.HighContrast {
				// Its glyph and placeholder already tell a search from its surroundings; the edge of a field without them has to.
				border = p.BorderCard
			}
			if is(f.Invalid) {
				border = p.Warning
			}
			return core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(140),
				MinWidth: core.Pt(0), Height: core.Pt(34), Padding: core.Edges{Left: 14, Right: right}, CornerRadius: 17, BorderWidth: 1, BorderColor: border,
				Background: p.InputBackground, FocusWithin: ring}
		},
		Children: children}
}
