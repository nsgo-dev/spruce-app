package kit

import "github.com/nsgo-dev/nsgo/core"

// PageBackground is the window's background. Its children lie over it in a row. Only the shell draws it.
type PageBackground struct {
	Children []core.Node
}

// Render keeps the chrome separate from the scrollable content.
func (b PageBackground) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), MinHeight: core.Pt(0), Direction: core.Row, Overflow: core.Hidden, Background: p.BgDeep, FontFamily: FontSans(), Color: p.Text}, Children: b.Children}
}
