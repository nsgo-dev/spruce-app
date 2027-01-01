package menubar

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
)

// band is one layer of a chart, a value from 0 to 1 per sample. NaN marks a sample without that counter, which is not a reading of zero.
type band struct {
	values []float64
	tone
}

// plot places the samples: the newest ends at the right edge, and there is room for span of them.
type plot struct {
	left, width float32
	span        int
	// base is where zero is, and height how far from there a value of 1 reaches: up, or down when it is negative.
	base, height float32
}

func (p plot) x(i, count int) float32 {
	return p.left + p.width*float32(p.span-count+i)/float32(max(1, p.span-1))
}

// stack draws the bands on each other, the first one at the base.
func (p plot) stack(d *core.Drawing, bands []band, line float32) {
	count := 0
	for _, b := range bands {
		count = max(count, len(b.values))
	}
	count = min(count, p.span)
	sums := make([]float64, count)
	d.SetLineJoin(core.JoinRound).SetLineWidth(line)
	sign := float32(1)
	if p.height < 0 {
		sign = -1
	}
	y := func(v float64) float32 {
		// Half the line stays inside at either end of the scale.
		return p.base - sign*(line/2+(sign*p.height-line)*float32(clamp01(v)))
	}
	for _, b := range bands {
		lower := append([]float64(nil), sums...)
		present := make([]bool, count)
		for i := range count {
			if at := len(b.values) - count + i; at >= 0 && !math.IsNaN(b.values[at]) {
				sums[i] += clamp01(b.values[at])
				present[i] = true
			}
		}
		for start := 0; start < count; start++ {
			if !present[start] {
				continue
			}
			end := start
			for end+1 < count && present[end+1] {
				end++
			}
			if b.fill != 0 {
				d.BeginPath().MoveTo(p.x(start, count), y(sums[start]))
				for i := start + 1; i <= end; i++ {
					d.LineTo(p.x(i, count), y(sums[i]))
				}
				for i := end; i >= start; i-- {
					foot := y(lower[i])
					if lower[i] == 0 {
						foot = p.base
					}
					d.LineTo(p.x(i, count), foot)
				}
				d.ClosePath().SetFillColor(b.fill).Fill()
			}
			if end > start {
				d.BeginPath().MoveTo(p.x(start, count), y(sums[start]))
				for i := start + 1; i <= end; i++ {
					d.LineTo(p.x(i, count), y(sums[i]))
				}
				d.SetStrokeColor(b.line).Stroke()
			}
			start = end
		}
	}
}

// screen is the pane of a chart, height points high over the texts of foot.
func screen(h hue, id string, height core.Points, foot []core.Node, draw func(d *core.Drawing, width, height float32)) core.View {
	v := core.View{Style: core.Style{Background: h.pane, CornerRadius: screenRound, BorderWidth: 1, BorderColor: h.rim, Overflow: core.Hidden, FlexShrink: core.NoShrink}, Children: []core.Node{
		core.Canvas{TestID: id, ElementsHidden: true, Style: core.Style{Height: core.Pt(height)}, Draw: func(d *core.Drawing, size core.Size) { draw(d, float32(size.Width), float32(size.Height)) }},
	}}
	if len(foot) > 0 {
		line := horizontal(5, foot...)
		line.Style.Height, line.Style.Padding = core.Pt(19), core.Edges{Left: 5, Right: 5, Bottom: 2}
		v.Children = append(v.Children, line)
	}
	return v
}

func history(h hue, id string, height core.Points, bands func() []band) core.View {
	return screen(h, id, height, nil, func(d *core.Drawing, width, height float32) {
		plot{width: width, span: maxHistory, base: height, height: height}.stack(d, bands(), 1)
	})
}

// flowChart shows what goes out over the axis and what comes in under it, each beside its own peak.
func flowChart(l look, st *state, k Kind, id, up, down, peak string) core.Node {
	c := l.hue
	foot := func(key core.Color, name string, first bool) core.Node {
		read := func() string { return compactRate(flowPeak(st.samples.Get(), k, first)) }
		top := figure(read, l.label)
		top.Style.FontWeight = kit.Regular
		v := horizontal(4, swatch(key), label(peak+" "+name, l.label), spacer(), top)
		v.Style.FlexGrow, v.Style.FlexBasis, v.Style.MinWidth = 1, core.Pt(0), core.Pt(0)
		return v
	}
	return screen(c, id, 77, []core.Node{foot(c.second.line, up, false), core.View{Style: core.Style{Width: core.Pt(4)}}, foot(c.main.line, down, true)}, func(d *core.Drawing, w, h float32) {
		drawFlows(d, st.samples.Get(), k, plot{width: w, span: maxHistory, base: h / 2, height: h/2 - 2}, 1, l.rest, c)
	})
}

func drawFlows(d *core.Drawing, samples []sysinfo.Vitals, k Kind, p plot, line float32, axis core.Color, h hue) {
	d.SetFillColor(axis).FillRect(p.left, p.base-.5, p.width, 1)
	out, in := p, p
	out.base, out.height = p.base-1.5, p.height-1.5
	in.base, in.height = p.base+1.5, 1.5-p.height
	out.stack(d, []band{{values: flowValues(samples, k, false), tone: h.second}}, line)
	in.stack(d, []band{{values: flowValues(samples, k, true), tone: h.main}}, line)
}

// flowValues are the rates of one direction beside the highest of them, which is at least a few kilobytes so that an idle line stays flat.
func flowValues(samples []sysinfo.Vitals, k Kind, first bool) []float64 {
	top := max(minRateScale, flowPeak(samples, k, first))
	values := make([]float64, len(samples))
	for i := range samples {
		values[i] = math.NaN()
		if n := flowRate(k, &samples[i], first); n >= 0 {
			values[i] = n / top
		}
	}
	return values
}

func flowPeak(samples []sysinfo.Vitals, k Kind, first bool) float64 {
	top := 0.
	for i := range samples {
		top = max(top, flowRate(k, &samples[i], first))
	}
	return top
}

// loadChart shows the three averages on one scale that ends at the highest.
func loadChart(l look, st *state, peak func(string) string) core.Node {
	caption := kit.Tabular(kit.TextFunc(func() string { return peak(fmt.Sprintf("%.1f", loadPeak(st.samples.Get()))) }, 12, kit.Regular, l.label))
	caption.MaxLines = 1
	c := l.hue
	return screen(c, "load-chart", 58, []core.Node{spacer(), caption, spacer()}, func(d *core.Drawing, w, h float32) {
		samples := st.samples.Get()
		top := max(1, loadPeak(samples))
		one, five, fifteen := make([]float64, len(samples)), make([]float64, len(samples)), make([]float64, len(samples))
		for i, v := range samples {
			one[i], five[i], fifteen[i] = math.NaN(), math.NaN(), math.NaN()
			if v.CPU != nil && v.CPU.Load != nil {
				one[i], five[i], fifteen[i] = v.CPU.Load.One/top, v.CPU.Load.Five/top, v.CPU.Load.Fifteen/top
			}
		}
		p := plot{width: w, span: maxHistory, base: h, height: h - 2}
		// The lines over the area need a lighter one to be seen on.
		p.stack(d, []band{{values: one, tone: tone{c.main.line, withAlpha(c.main.line, .3)}}}, 1)
		p.stack(d, []band{{values: five, tone: tone{line: c.third.line}}}, 1.5)
		p.stack(d, []band{{values: fifteen, tone: tone{line: l.rest}}}, 1.5)
	})
}

func loadPeak(samples []sysinfo.Vitals) float64 {
	top := 0.
	for _, v := range samples {
		if v.CPU != nil && v.CPU.Load != nil {
			top = max(top, v.CPU.Load.One, v.CPU.Load.Five, v.CPU.Load.Fifteen)
		}
	}
	return top
}

// coreBars draws the load of every logical core as it is now, in the system's order.
func coreBars(d *core.Drawing, perCore []float64, x, y, width, height float32, t tone) {
	n := float32(len(perCore))
	if n == 0 {
		return
	}
	gap := float32(1)
	if width/n < 3 {
		gap = .5
	}
	bar := (width - gap*(n-1)) / n
	for i, pct := range perCore {
		level := max(1, height*float32(clamp01(pct/100)))
		left := x + (bar+gap)*float32(i)
		d.SetFillColor(t.fill).FillRect(left, y+height-level, bar, level)
		d.SetFillColor(t.line).FillRect(left, y+height-level, bar, 1)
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

// metricValues is the history of k on its own scale: a percentage, or a rate beside the highest one shown.
func metricValues(list []sysinfo.Vitals, k Kind, span int) []float64 {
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
	return values
}
