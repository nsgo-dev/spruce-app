package kit

import "github.com/nsgo-dev/nsgo/core"

// RankingPlaceholder holds the place of a list of processes until its first reading: an icon, a name and a figure per row. The status is for assistive technology, as the grey rows already say that something is on its way.
func RankingPlaceholder(p Palette, count int, height core.Points, status func() string) core.Node {
	block := func(width, height, radius core.Points) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(width), Height: core.Pt(height), CornerRadius: radius, Background: p.SurfaceBanner}}
	}
	widths := [...]core.Points{102, 74, 118, 86, 64}
	rows := make([]core.Node, count)
	for i := range rows {
		rows[i] = core.View{Style: core.Style{Height: core.Pt(height), Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			block(16, 16, 4), block(widths[i%len(widths)], 7, 3), core.View{Style: core.Style{FlexGrow: 1}}, block(42, 7, 3),
		}}
	}
	return core.View{Role: core.RoleStatus, LabelFunc: status, Children: rows}
}
