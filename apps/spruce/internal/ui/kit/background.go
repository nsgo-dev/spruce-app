package kit

import "github.com/nsgo-dev/nsgo/core"

// PageBackground is the window's background (--page-background): a low-contrast gradient behind the charts. Its children lie over it in a row. Only the shell draws it.
type PageBackground struct {
	Children []core.Node
}

// radialGlow is one of the background's radial-gradient(<w>px <h>px at <x> <y>, c, transparent 60%) layers: CSS sizes the ellipse explicitly, which core.Gradient cannot, so it is a box twice the radii, centered on the point, whose closest side is the radii.
func radialGlow(rx, ry core.Points, x, y core.Length, c core.Color) core.Node {
	clear := c &^ 0xff // the same color, transparent: mixes like CSS's premultiplied transparent
	return core.View{PointerEvents: core.PointerEventsNone, Style: core.Style{
		Position: core.Absolute, Left: x, Top: y, Width: core.Pt(2 * rx), Height: core.Pt(2 * ry),
		Margin: core.Edges{Left: -rx, Top: -ry},
		Gradients: []core.Gradient{{Kind: core.GradientRadial, Extent: core.ExtentClosestSide, Space: core.ColorSpaceSRGB,
			Stops: []core.ColorStop{{Color: c, At: core.Pct(0)}, {Color: core.SetColor(clear), At: core.Pct(60)}}}},
	}}
}

// Render implements core.Node.
func (b PageBackground) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	if p.HighContrast {
		return b.frame(p)
	}
	fill := core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)}
	base := fill
	var glowBottom, glowTop core.Node
	if p.Dark {
		base.Gradients = []core.Gradient{Linear(160, Stop(core.RGB(0x182c35), 0), Stop(core.RGB(0x182031), 45), Stop(p.BgDeep, 100))}
		glowBottom = radialGlow(700, 600, core.Pct(10), core.Pct(100), core.RGBA(0x5567ac, 0.14))
		glowTop = radialGlow(900, 600, core.Pct(80), core.Pct(0), core.RGBA(0x22b6a3, 0.11))
	} else {
		base.Gradients = []core.Gradient{Linear(160, Stop(core.RGB(0xf1f7f6), 0), Stop(core.RGB(0xf5f7fa), 48), Stop(core.RGB(0xedf1f7), 100))}
		glowBottom = radialGlow(700, 600, core.Pct(10), core.Pct(100), core.RGBA(0x839de0, 0.08))
		glowTop = radialGlow(900, 600, core.Pct(80), core.Pct(0), core.RGBA(0x6fd1bb, 0.08))
	}
	return b.frame(p, core.View{Style: base, PointerEvents: core.PointerEventsNone}, glowBottom, glowTop)
}

// frame is the background's row of children over the plain page color and layers.
func (b PageBackground) frame(p Palette, layers ...core.Node) core.Node {
	// FlexShrink 1 and MinWidth 0: otherwise the row takes its children's full width, so a page that cannot be narrower than the window (a long file name in 空间透视's list) widens the main area past the window's right edge instead of being clipped by it.
	content := core.View{Style: core.Style{Position: core.Relative, FlexGrow: 1, FlexShrink: core.Shrink(1), Direction: core.Row, MinWidth: core.Pt(0), MinHeight: core.Pt(0)}, Children: b.Children}
	return core.View{
		Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), Direction: core.Row, Background: p.BgDeep, Overflow: core.Hidden,
			FontFamily: FontSans(), Color: p.Text},
		Children: append(layers, content),
	}
}
