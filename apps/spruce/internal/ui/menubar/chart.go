package menubar

import (
	"math"
	"time"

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

// canvas is a chart height points high on the sheet.
func canvas(id string, height core.Points, draw func(d *core.Drawing, width, height float32)) core.View {
	return core.View{Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{
		core.Canvas{TestID: id, ElementsHidden: true, Style: core.Style{Height: core.Pt(height)}, Draw: func(d *core.Drawing, size core.Size) { draw(d, float32(size.Width), float32(size.Height)) }},
	}}
}

// part is one of the values that the bars of a history are made of, from the base on.
type part struct {
	// values has one for each sample.
	values []float64
	tint   core.Color
	// peak shows the highest value of the time a bar stands for in place of the mean.
	peak bool
}

// perBar parts the time the history covers into n spans and is the value of each, the latest last; NaN where nothing was read. The spans stand still while time goes on, so a bar moves along but keeps its height.
func perBar(samples []sysinfo.Vitals, p part, n int) []float64 {
	out := make([]float64, n)
	counts := make([]int, n)
	for i := range out {
		out[i] = math.NaN()
	}
	if len(samples) == 0 {
		return out
	}
	span := (historySpan / time.Duration(n)).Milliseconds()
	at := func(v sysinfo.Vitals) int64 { return v.At.UnixMilli() / span }
	newest := at(samples[len(samples)-1])
	last := -1
	for k, v := range samples {
		i := n - 1 - int(newest-at(v))
		if i < 0 || i >= n {
			continue
		}
		// A reading holds until the next one where the samples are further apart than the bars.
		for j := last + 1; last >= 0 && j < i; j++ {
			out[j] = out[last]
		}
		last = i
		switch value := p.values[k]; {
		case math.IsNaN(value):
		case counts[i] == 0:
			out[i], counts[i] = value, 1
		case p.peak:
			out[i] = max(out[i], value)
		default:
			counts[i]++
			out[i] += (value - out[i]) / float64(counts[i])
		}
	}
	return out
}

// bars draws the parts on each other as bars, the newest at the right edge, pitch points from one to the next. They stand on base, or hang from it when height is negative.
func bars(d *core.Drawing, samples []sysinfo.Vitals, parts []part, width, base, height, pitch float32) {
	n := int((width + 1) / pitch)
	feet := make([]float32, n)
	for at, p := range parts {
		for i, value := range perBar(samples, p, n) {
			if math.IsNaN(value) {
				continue
			}
			h := height * float32(clamp01(value))
			// An idle sample differs from a missing one.
			if at == 0 && h < 1 && h > -1 {
				h = 1
				if height < 0 {
					h = -1
				}
			}
			y := base - feet[i]
			d.SetFillColor(p.tint).FillRect(width-pitch*float32(n-i)+1, min(y, y-h), pitch-1, max(h, -h))
			feet[i] += h
		}
	}
}

// history is a chart of the samples kept, in bars.
func history(st *state, id string, height core.Points, parts func(samples []sysinfo.Vitals) []part) core.View {
	return canvas(id, height, func(d *core.Drawing, w, h float32) {
		samples := st.samples.Get()
		bars(d, samples, parts(samples), w, h, h, 4)
	})
}

// flowChart shows what goes out over the axis and what comes in under it, each on a scale that ends at its own peak, which stands under it.
func flowChart(l look, st *state, k Kind, id, up, down, peak string) core.Node {
	foot := func(name string, first bool) core.View {
		v := horizontal(4, label(peak+" "+name, l.label), spacer(), sized(func() string { return compactRate(flowPeak(st.samples.Get(), k, first)) }, 11, 11, kit.Regular, l.label))
		v.Style.Height = core.Pt(16)
		return v
	}
	return core.View{Children: []core.Node{
		canvas(id, 64, func(d *core.Drawing, w, h float32) {
			samples := st.samples.Get()
			d.SetFillColor(l.rest).FillRect(0, h/2-.5, w, 1)
			bars(d, samples, []part{{flowValues(samples, k, false), l.second, true}}, w, h/2-1.5, h/2-2, 4)
			bars(d, samples, []part{{flowValues(samples, k, true), l.main, true}}, w, h/2+1.5, 2-h/2, 4)
		}),
		gap(3), pair(foot(up, false), foot(down, true)),
	}}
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
func loadChart(l look, st *state) core.Node {
	return canvas("load-chart", 44, func(d *core.Drawing, w, h float32) {
		samples := st.samples.Get()
		top := max(1, loadPeak(samples))
		one, five, fifteen := make([]float64, len(samples)), make([]float64, len(samples)), make([]float64, len(samples))
		for i, v := range samples {
			one[i], five[i], fifteen[i] = math.NaN(), math.NaN(), math.NaN()
			if v.CPU != nil && v.CPU.Load != nil {
				one[i], five[i], fifteen[i] = v.CPU.Load.One/top, v.CPU.Load.Five/top, v.CPU.Load.Fifteen/top
			}
		}
		p := plot{width: w, span: maxHistory, base: h, height: h}
		for _, b := range []part{{values: fifteen, tint: l.third}, {values: five, tint: l.second}, {values: one, tint: l.main}} {
			p.stack(d, []band{{values: b.values, tone: tone{line: b.tint}}}, 1.5)
		}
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
		d.SetFillColor(t.line).FillRect(left, y+height-level, bar, level)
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
