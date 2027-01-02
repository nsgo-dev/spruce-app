package health

import (
	"fmt"
	"math"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
)

// hardwareHeader is a hardware page's title with the ranges its charts can show, where hasRanges says so (nil for always).
func hardwareHeader(cx *core.Scope, route nav.Route, s *State, model func() string, hasRanges func() bool) core.Node {
	p := kit.PaletteOf(cx)
	title := kit.Text(route.Title(cx), kit.FontTitle, kit.Bold, p.Text)
	title.Role = core.RoleHeader
	row := line(kit.TitleLine(title))
	if model != nil {
		description := kit.TextFunc(model, kit.FontBody, kit.Regular, p.TextSecondary)
		description.MaxLines = 1
		description.EllipsizeMode = core.EllipsizeTail
		row.Children = append(row.Children, flexible(description))
	} else {
		row.Children = append(row.Children, flexible(core.Group{}))
	}
	if s != nil {
		m := locales.For(cx)
		ranges := kit.Segmented[int]{Label: m.RangeTitle(), Value: s.span.Get, OnChange: func(n int) { s.cursor.Set(-1); s.span.Set(n) }}
		for _, minutes := range []int{1, 10} {
			ranges.Options = append(ranges.Options, kit.Option[int]{Value: 60 * minutes, Label: m.DurationMinutes(minutes), TestID: fmt.Sprintf("range-%d", 60*minutes)})
		}
		ranges.Options = append(ranges.Options, kit.Option[int]{Value: 3600, Label: m.DurationHours(1), TestID: "range-3600"})
		if hasRanges == nil {
			row.Children = append(row.Children, ranges)
		} else {
			row.Children = append(row.Children, core.Show{When: hasRanges, Then: func(*core.Scope) core.Node { return ranges }})
		}
		time := kit.Tabular(kit.TextFunc(func() string {
			if s.Failed.Get() {
				return locales.For(cx).WatchPaused()
			}
			if v := s.Latest(); v != nil && !v.At.IsZero() {
				return v.At.Local().Format("15:04:05")
			}
			return locales.For(cx).LoadingShort()
		}, 12, kit.Medium, p.TextSecondary))
		row.Children = append(row.Children, core.View{Tooltip: kit.TooltipOf(p, locales.For(cx).LastSample()), Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5}, Children: []core.Node{core.View{Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff}, Children: []core.Node{pauseButton(m, s)}}, kit.Glyph{Name: "page/health", Size: 15, Color: p.TextMuted}, time}})
	}
	row.Style.Padding = core.Edges{Top: kit.HeaderTop, Right: desktop.TitleBar(cx).Right}
	row.Style.Gap = 16
	return row
}

type plotUnit uint8

const (
	percentPlot plotUnit = iota
	ratePlot
	temperaturePlot
	powerPlot
)

type historyPlot struct {
	state *State
	id    string
	chart func() Chart
	unit  plotUnit
	// hour always shows the last hour, for what changes too slowly for the shorter ranges, and keeps the pointer to itself, as its place means another time here than on the other charts.
	hour bool
}

// seconds is how far back the chart reaches.
func (g historyPlot) seconds() int {
	if g.hour {
		return pointsSpan
	}
	return g.state.span.Get()
}

// visible excludes older peaks when zooming in without changing the history.
func (c Chart) visible(seconds int) Chart {
	if len(c.X) == 0 {
		return c
	}
	start := c.X[len(c.X)-1] - float64(seconds)
	i := 0
	for c.X[i] < start {
		i++
	}
	if i == 0 {
		return c
	}
	out := Chart{X: c.X[i:], Y: make([][]float64, len(c.Y))}
	for col := range c.Y {
		out.Y[col] = c.Y[col][i:]
	}
	return out
}

// nearest never snaps across a sleep gap or before the first measurement.
func (c Chart) nearest(fraction float64, seconds int) int {
	if fraction < 0 || len(c.X) == 0 {
		return -1
	}
	target := c.X[len(c.X)-1] - (1-fraction)*float64(seconds)
	best, distance := -1, MaxSampleGap.Seconds()/2
	for i, x := range c.X {
		if d := math.Abs(x - target); d <= distance {
			best, distance = i, d
		}
	}
	return best
}

func (g historyPlot) format(n float64) string {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return "—"
	}
	switch g.unit {
	case powerPlot:
		return fmt.Sprintf("%.0f W", n)
	case temperaturePlot:
		return FormatHeat(n)
	case ratePlot:
		return FormatRate(n)
	default:
		return FormatPercent(n)
	}
}

func (g historyPlot) scale() float64 {
	chart := g.chart().visible(g.seconds())
	switch g.unit {
	case ratePlot:
		return chart.Top(0, minRateTop)
	case powerPlot:
		return math.Ceil(chart.Top(0, 10)/10) * 10
	case temperaturePlot:
		return max(100, math.Ceil(chart.Top(0, 0)/20)*20)
	default:
		return 100
	}
}

func (g historyPlot) Render(cx *core.Scope) core.Node {
	p := kit.PaletteOf(cx)
	blue, slate := kit.ActivityColors(p)
	span, cursor := g.seconds, g.state.cursor
	if g.hour {
		cursor = core.NewSignal(cx, -1.0)
	}
	var width core.Points
	hover := func(e core.MouseEvent) {
		if width > 8 {
			cursor.Set(max(0, min(1, float64((e.Position.X-4)/(width-8)))))
		}
	}
	axis := core.View{Style: core.Style{Height: core.Pt(124), JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignEnd}}
	for _, ratio := range []float64{1, .5, 0} {
		axis.Children = append(axis.Children, kit.Tabular(kit.TextFunc(func() string {
			if ratio == 0 {
				return "0"
			}
			return g.format(g.scale() * ratio)
		}, 11, kit.Regular, p.TextMuted)))
	}
	plot := core.Canvas{TestID: g.id, Style: core.Style{Height: core.Pt(124), FlexGrow: 1, MinWidth: core.Pt(0)}, Draw: func(d *core.Drawing, size core.Size) {
		w, h := float32(size.Width)-8, float32(size.Height)-14
		if w <= 0 || h <= 0 {
			return
		}
		d.SetLineWidth(1)
		for i := range 5 {
			y := 7.5 + float32(i)*h/4
			d.BeginPath().MoveTo(4, y).LineTo(w+4, y).SetStrokeColor(withAlpha(p.TextMuted, .14)).Stroke()
		}
		c := g.chart().visible(span())
		if len(c.X) == 0 {
			return
		}
		right := c.X[len(c.X)-1]
		top := g.scale()
		x := func(v Point) float32 { return 4 + w*float32(1-(right-v.X)/float64(span())) }
		y := func(v Point) float32 { return 7 + h*(1-float32(max(0, min(1, v.Y/top)))) }
		d.SetLineJoin(core.JoinRound).SetLineCap(core.CapRound)
		colors := []core.Color{blue, slate}
		for i := range c.Y {
			color := colors[i]
			for _, run := range c.Segments(i) {
				// A resumed sampler may still hold points older than the visible window.
				for len(run) > 0 && x(run[0]) < 4 {
					run = run[1:]
				}
				if len(run) == 0 {
					continue
				}
				first, last := run[0], run[len(run)-1]
				if len(run) > 1 {
					if i == 0 {
						d.BeginPath().MoveTo(x(first), 7+h)
						for _, v := range run {
							d.LineTo(x(v), y(v))
						}
						d.LineTo(x(last), 7+h).ClosePath().SetFillColor(withAlpha(color, .10)).Fill()
					}
					d.SetLineWidth(2).BeginPath().MoveTo(x(first), y(first))
					for _, v := range run[1:] {
						d.LineTo(x(v), y(v))
					}
					d.SetStrokeColor(color).Stroke()
				}
				if last.X == right || len(run) == 1 {
					d.BeginPath().Arc(x(last), y(last), 3, 0, 2*math.Pi, false).SetFillColor(color).Fill()
				}
			}
		}
		if index := c.nearest(cursor.Get(), span()); index >= 0 {
			px := x(Point{X: c.X[index]})
			d.SetLineWidth(1).BeginPath().MoveTo(px, 7).LineTo(px, 7+h).SetStrokeColor(p.TextMuted).Stroke()
			for i, series := range c.Y {
				v := series[index]
				if !math.IsNaN(v) && !math.IsInf(v, 0) {
					py := y(Point{Y: v})
					d.BeginPath().Arc(px, py, 4, 0, 2*math.Pi, false).SetFillColor(colors[i]).Fill()
				}
			}
		}
	}}
	surface := core.View{TestID: g.id + "-surface", OnLayout: func(b core.Bounds) { width = b.Size.Width }, OnMouseMove: hover, OnMouseEnter: hover, OnMouseLeave: func(core.MouseEvent) { cursor.Set(-1) }, Style: core.Style{Height: core.Pt(124)}, Children: []core.Node{plot}}
	label := func(f func() string) core.Text { return kit.Tabular(kit.TextFunc(f, 11, kit.Regular, p.TextMuted)) }
	ago := func(seconds int) string {
		if seconds%60 == 0 {
			return locales.For(cx).MinutesBack(seconds / 60)
		}
		return locales.For(cx).SecondsBack(seconds)
	}
	bottom := line(label(func() string {
		if cursor.Get() >= 0 {
			return ""
		}
		return ago(span())
	}),
		label(func() string {
			if cursor.Get() < 0 {
				// Half of an odd number of minutes is no round time to read.
				if n := span(); n > 120 && n%120 != 0 {
					return ""
				}
				return ago(span() / 2)
			}
			c := g.chart().visible(span())
			i := c.nearest(cursor.Get(), span())
			if i < 0 {
				return locales.For(cx).NoSample()
			}
			parts := []string{time.UnixMilli(int64(math.Round(c.X[i] * 1000))).Local().Format("15:04:05")}
			for j, col := range c.Y {
				prefix := ""
				if len(c.Y) == 2 {
					if g.id == "network-page-chart" {
						prefix = []string{"↓ ", "↑ "}[j]
					} else {
						prefix = []string{locales.For(cx).ReadShort(), locales.For(cx).WriteShort()}[j]
					}
				}
				parts = append(parts, prefix+g.format(col[i]))
			}
			return strings.Join(parts, "    ")
		}), label(func() string {
			if cursor.Get() >= 0 {
				return ""
			}
			return locales.For(cx).NowShort()
		}))
	bottom.Style.JustifyContent = core.JustifySpaceBetween
	row := line(axis, core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), Gap: 4}, Children: []core.Node{surface, bottom}})
	row.Style.AlignItems = core.AlignStart
	return row
}

// The primary value and legend occupy a stable column as the plot scales.
func chartCard(cx *core.Scope, plot, lead core.Node, below ...core.Node) core.Node {
	p := kit.PaletteOf(cx)
	row := line(core.View{Style: core.Style{Width: core.Pt(184), Gap: 4}, Children: []core.Node{lead}}, flexible(plot))
	row.Style.Gap = 20
	nodes := []core.Node{row}
	if len(below) > 0 {
		nodes = append(nodes, core.View{Style: core.Style{Gap: 13, Padding: core.Edges{Top: 15}, Borders: core.Edges{Top: 1}, BorderColor: p.BorderSubtle}, Children: below})
	}
	return kit.Card{Padding: core.Symmetric(18, 20), Gap: 17, Children: nodes}
}

func mainReading(p kit.Palette, label string, level func() kit.Level, value, caption func() string) core.Node {
	return reading(p, leadLabel(p, label), level, value, caption)
}

// leadLabel names a chart's figure.
func leadLabel(p kit.Palette, label string) core.Node {
	return kit.Text(label, 13, kit.Medium, p.TextSecondary)
}

// reading is a chart's figure under head, which says what it is, in the color of its level (nil for a figure without one).
func reading(p kit.Palette, head core.Node, level func() kit.Level, value, caption func() string) core.Node {
	figure := kit.Tabular(kit.TextFunc(value, 38, kit.Bold, p.Text))
	if level != nil {
		figure.StyleFunc = func() core.Style { return core.Style{Color: levelColor(p, level(), p.Text)} }
	}
	return core.View{Style: core.Style{Gap: 5}, Children: []core.Node{
		head,
		figure,
		kit.TextFunc(caption, 13, kit.Regular, p.TextSecondary),
	}}
}

func pairedRates(p kit.Palette, first, second string, values func() (string, string)) core.Node {
	primary, secondary := kit.ActivityColors(p)
	stat := func(name string, tint core.Color, first bool) core.Node {
		head := line(core.View{Style: core.Style{Width: core.Pt(12), Height: core.Pt(4), Background: tint, CornerRadius: 2}}, kit.Text(name, 12, kit.Medium, p.TextSecondary))
		head.Style.Gap = 6
		return core.View{Style: core.Style{Gap: 3}, Children: []core.Node{head, kit.Tabular(kit.TextFunc(func() string {
			a, b := values()
			if first {
				return a
			}
			return b
		}, 23, kit.Semibold, p.Text))}}
	}
	return core.View{Style: core.Style{Gap: 16}, Children: []core.Node{stat(first, primary, true), stat(second, secondary, false)}}
}

// fact is a figure under its name, with the color it has in a chart, 0 for none.
type fact struct {
	name, value string
	color       core.Color
}

func facts(p kit.Palette, items ...fact) core.View { return factRow(p, items, nil) }

// factRows are rows of facts whose columns line up: a shorter row leaves its last ones empty.
func factRows(p kit.Palette, rows ...[]fact) core.Node {
	var widths []float32
	for _, row := range rows {
		for i, v := range row {
			if i == len(widths) {
				widths = append(widths, 1)
			}
			widths[i] = max(widths[i], v.grow())
		}
	}
	out := core.View{Style: core.Style{Gap: 14}}
	for _, row := range rows {
		if len(row) > 0 {
			out.Children = append(out.Children, factRow(p, row, widths))
		}
	}
	return out
}

// grow is the fact's share of its row, more for a long value.
func (f fact) grow() float32 {
	if utf8.RuneCountInString(f.value) > 15 {
		return 1.6
	}
	return 1
}

func factRow(p kit.Palette, items []fact, widths []float32) core.View {
	row := line()
	row.Style.Gap, row.Style.AlignItems = 14, core.AlignStretch
	column := func(i int, grow float32) core.View {
		item := core.View{Style: core.Style{FlexGrow: grow, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), Gap: 4}}
		if i > 0 {
			item.Style.Padding = core.Edges{Left: 16}
		}
		return item
	}
	for i, v := range items {
		grow := v.grow()
		if i < len(widths) {
			grow = widths[i]
		}
		item := column(i, grow)
		label := kit.Text(v.name, 12, kit.Regular, p.TextSecondary)
		var name core.Node = label
		if v.color != 0 {
			label.MaxLines, label.EllipsizeMode = 1, core.EllipsizeTail
			label.Style.FlexShrink, label.Style.MinWidth = core.Shrink(1), core.Pt(0)
			name = core.HStack(core.Style{AlignItems: core.AlignCenter, Gap: 6}, swatch(v.color), label)
		}
		item.Children = []core.Node{name, kit.Tabular(kit.Text(v.value, 16, kit.Semibold, p.Text))}
		if i > 0 {
			item.Style.Borders = core.Edges{Left: 1}
			item.Style.BorderColor = p.BorderSubtle
		}
		row.Children = append(row.Children, item)
	}
	for i := len(items); i < len(widths); i++ {
		row.Children = append(row.Children, column(i, widths[i]))
	}
	return row
}
