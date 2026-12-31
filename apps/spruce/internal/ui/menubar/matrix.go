// Package menubar renders the shared macOS monitoring panel and its status items.
package menubar

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// Each column is one actual sample. The upper edge uses the same cut as the
// status gauge. Keep the mean height proportional to the reading.
type TelemetrySeries struct {
	Values []float64
	Color  core.Color
}

type activityChart struct {
	Series func() []TelemetrySeries
	Tint   core.Color
	TestID string
	Height core.Points
}

func (c activityChart) Render(cx *core.Scope) core.Node {
	return core.Canvas{TestID: c.TestID, Style: core.Style{Height: core.Pt(c.Height), FlexShrink: core.NoShrink}, Draw: func(d *core.Drawing, size core.Size) {
		series := c.Series()
		width, height := float32(size.Width), float32(size.Height)
		step := width / maxHistory
		bar := step - min(2, step*.28)
		d.SetLineWidth(1)
		for _, y := range []float32{.5, height/2 + .5, height - .5} {
			d.BeginPath().MoveTo(0, y).LineTo(width, y).SetStrokeColor(withAlpha(c.Tint, .12)).Stroke()
		}
		for i := range maxHistory {
			x := step*float32(i) + (step-bar)/2
			topLayer := -1
			for j, band := range series {
				idx := len(band.Values) - maxHistory + i
				if idx >= 0 && band.Values[idx] > 0 {
					topLayer = j
				}
			}
			if topLayer < 0 && !recorded(series, i) {
				// A stub marks a moment before the first sample, which is not a reading of zero.
				d.BeginPath().RoundRect(x, height-3, bar, 2, 1).SetFillColor(withAlpha(c.Tint, .22)).Fill()
				continue
			}
			y := height
			sum := 0.
			for j, band := range series {
				idx := len(band.Values) - maxHistory + i
				if idx < 0 || band.Values[idx] <= 0 {
					continue
				}
				sum += band.Values[idx]
				top := height * (1 - float32(clamp01(sum)))
				cut := float32(0)
				if j == topLayer {
					cut = min(bar*.23, top, (y-top)*.5)
				}
				d.BeginPath().MoveTo(x, y).LineTo(x, top+cut).LineTo(x+bar, top-cut).LineTo(x+bar, y).ClosePath().SetFillColor(band.Color).Fill()
				y = top
			}
		}
	}}
}

func recorded(series []TelemetrySeries, column int) bool {
	for _, band := range series {
		if len(band.Values)-maxHistory+column >= 0 {
			return true
		}
	}
	return false
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func withAlpha(c core.Color, a float32) core.Color {
	return (c &^ 0xff) | core.Color(uint8(a*255+0.5))
}
