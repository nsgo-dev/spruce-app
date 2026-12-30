package kit

import "github.com/nsgo-dev/nsgo/core"

// RankingPlaceholder keeps the same row rhythm while the sampler collects
// a baseline. Only the status line is exposed to assistive technology.
func RankingPlaceholder(p Palette, count int, height core.Points, status func() string) core.Node {
	line := func(width core.Points) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(width), Height: core.Pt(6), CornerRadius: 3, Background: p.CoreBarTrack}}
	}
	widths := [...]core.Points{86, 118, 73, 102}
	rows := []core.Node{core.View{Style: core.Style{Height: core.Pt(height), JustifyContent: core.JustifyCenter}, Children: []core.Node{TextFunc(status, 12, Regular, p.TextMuted)}}}
	for i := 1; i < count; i++ {
		rows = append(rows, core.View{Style: core.Style{Height: core.Pt(height), Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Padding: core.Symmetric(0, 4)}, Children: []core.Node{line(widths[i%len(widths)]), line(42)}})
	}
	return core.View{Children: rows}
}
