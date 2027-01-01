package menubar

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
)

// TelemetrySeries is one band of a chart, a value from 0 to 1 per sample. NaN marks a sample without that counter, which is not a reading of zero.
type TelemetrySeries struct {
	Values []float64
	Color  core.Color
}

// areaChart draws the last Span samples as curves, the first band at the bottom and the others stacked on it. It ends at its edges, so a card can hold it without a margin.
type areaChart struct {
	Series func() []TelemetrySeries
	// Tint is the colour of the dashes that stand for the time before the first sample.
	Tint          core.Color
	TestID        string
	Width, Height core.Points
	// Span is how many samples fit, maxHistory when 0.
	Span int
	// Line is how thick the curve is, 1.5 points when 0.
	Line float32
}

type curvePoint struct{ x, y float32 }

func (c areaChart) Render(*core.Scope) core.Node {
	span, line := c.Span, c.Line
	if span == 0 {
		span = maxHistory
	}
	if line == 0 {
		line = 1.5
	}
	style := core.Style{Height: core.Pt(c.Height), FlexShrink: core.NoShrink}
	if c.Width > 0 {
		style.Width = core.Pt(c.Width)
	}
	return core.Canvas{TestID: c.TestID, ElementsHidden: true, Style: style, Draw: func(d *core.Drawing, size core.Size) {
		width, height := float32(size.Width), float32(size.Height)
		bands := c.Series()
		count := 0
		for _, band := range bands {
			count = max(count, len(band.Values))
		}
		shown := min(count, span)
		x := func(i int) float32 { return width * float32(span-shown+i) / float32(span-1) }
		d.SetLineJoin(core.JoinRound).SetLineCap(core.CapRound)
		if shown < span {
			end := width
			if shown > 0 {
				end = x(0)
			}
			d.SetLineWidth(1).SetLineDash(1, 4)
			d.BeginPath().MoveTo(0, height-1).LineTo(end, height-1).SetStrokeColor(withAlpha(c.Tint, .45)).Stroke()
			d.SetLineDash()
		}
		sums := make([]float64, shown)
		lower := make([]curvePoint, shown)
		for i := range lower {
			lower[i] = curvePoint{x(i), height}
		}
		for _, band := range bands {
			upper := make([]curvePoint, shown)
			present := make([]bool, shown)
			for i := range shown {
				if at := len(band.Values) - shown + i; at >= 0 && !math.IsNaN(band.Values[at]) {
					sums[i] += clamp01(band.Values[at])
					present[i] = true
				}
				// Half the line stays inside at either end of the scale.
				upper[i] = curvePoint{x(i), line/2 + (height-line)*float32(1-clamp01(sums[i]))}
			}
			for start := 0; start < shown; start++ {
				if !present[start] {
					continue
				}
				end := start
				for end+1 < shown && present[end+1] {
					end++
				}
				if end > start {
					c.band(d, upper[start:end+1], lower[start:end+1], band.Color, height, line)
				}
				start = end
			}
			lower = upper
		}
	}}
}

func (c areaChart) band(d *core.Drawing, upper, lower []curvePoint, tint core.Color, height, line float32) {
	top := height
	for _, p := range upper {
		top = min(top, p.y)
	}
	d.BeginPath().MoveTo(upper[0].x, upper[0].y)
	curve(d, upper)
	d.LineTo(lower[len(lower)-1].x, lower[len(lower)-1].y)
	back := make([]curvePoint, len(lower))
	for i, p := range lower {
		back[len(lower)-1-i] = p
	}
	curve(d, back)
	d.ClosePath().SetFillGradient(core.CanvasLinear(0, top, 0, height, core.GradientStop{Color: withAlpha(tint, .34)}, core.GradientStop{Offset: 1, Color: withAlpha(tint, .08)})).Fill()
	d.BeginPath().MoveTo(upper[0].x, upper[0].y)
	curve(d, upper)
	d.SetLineWidth(line).SetStrokeColor(tint).Stroke()
}

// curve continues the path through points[1:]. Its slopes are limited as in a monotone cubic, so a curve never passes a reading that the samples did not reach.
func curve(d *core.Drawing, points []curvePoint) {
	n := len(points)
	if n < 2 {
		return
	}
	slope := func(i int) float32 { return (points[i+1].y - points[i].y) / (points[i+1].x - points[i].x) }
	tangent := func(i int) float32 {
		switch i {
		case 0:
			return slope(0)
		case n - 1:
			return slope(n - 2)
		}
		a, b := slope(i-1), slope(i)
		if a*b <= 0 {
			return 0
		}
		return 2 * a * b / (a + b)
	}
	for i := range n - 1 {
		p, q := points[i], points[i+1]
		third := (q.x - p.x) / 3
		d.CubicTo(p.x+third, p.y+third*tangent(i), q.x-third, q.y-third*tangent(i+1), q.x, q.y)
	}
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

// metricSeries is the history of k on its own scale: a percentage, or a rate beside the highest one shown.
func metricSeries(list []sysinfo.Vitals, k Kind, tint core.Color, span int) []TelemetrySeries {
	list = list[max(0, len(list)-span):]
	top := 100.
	if k == KindNetwork || k == KindDisk {
		top = minRateScale
		for i := range list {
			top = max(top, scalar(k, &list[i]))
		}
	}
	values := make([]float64, len(list))
	for i := range list {
		values[i] = math.NaN()
		if n := scalar(k, &list[i]); n >= 0 {
			values[i] = n / top
		}
	}
	return []TelemetrySeries{{Values: values, Color: tint}}
}
