package kit

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// meterFill is the gradient of a meter at a level: amber, then orange, then red (--meter-fill, --meter-fill-warning, --meter-fill-critical).
func meterFill(l Level) core.Gradient {
	switch l {
	case LevelWarning:
		return Linear(90, Stops(core.RGB(0xffd27a), core.RGB(0xffb25c))...)
	case LevelCritical:
		return GradientDanger()
	}
	return GradientAccent()
}

// Meter is a capacity, usage or progress bar: Value from 0 to 1 fills it in the color of its Level, its width moving smoothly. While Active says so a band of light sweeps across it, so work that goes on shows as moving even while its fraction stands still (one long item, a command). Height is its thickness (8 when 0). Part, when set, is the share of the whole at the end of Value that is drawn lighter, such as what a cleanup would free of the used space, and Says words the bar for assistive technology, which cannot see it.
type Meter struct {
	Value  func() float64
	Part   func() float64
	Says   func() string
	Level  func() Level
	Active func() bool
	Height core.Points
	Label  string
	TestID string
}

// Render implements core.Node.
func (m Meter) Render(cx *core.Scope) core.Node {
	h := m.Height
	if h == 0 {
		h = 8
	}
	value := func() float64 {
		if m.Value == nil {
			return 0
		}
		v := m.Value()
		if math.IsNaN(v) {
			return 0
		}
		return min(max(v, 0), 1)
	}
	fill := core.View{StyleFunc: func() core.Style {
		l := LevelNormal
		if m.Level != nil {
			l = m.Level()
		}
		return core.Style{Width: core.Pct(float32(value() * 100)), Height: core.Pct(100), CornerRadius: h / 2,
			Gradients:  []core.Gradient{meterFill(l)},
			Transition: core.Transition{Duration: 250 * time.Millisecond, Easing: core.Ease, Properties: core.TransitionLayout | core.TransitionBackground}}
	}}
	children := []core.Node{fill}
	if m.Part != nil {
		// A veil in the card's own color over the end of the fill, which keeps its one gradient and its width.
		children = append(children, core.View{StyleFunc: func() core.Style {
			v := value()
			part := min(max(m.Part(), 0), v)
			return core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Left: core.Pct(float32((v - part) * 100)), Width: core.Pct(float32(part * 100)),
				Background: core.RGBA(0xffffff, 0.55)}
		}})
	}
	var onLayout func(core.Bounds)
	if m.Active != nil {
		width := core.NewSignal(cx, core.Points(0))
		onLayout = func(b core.Bounds) { width.Set(b.Size.Width) }
		children = append(children, sweepBand(cx, width.Get, m.Active, 0xffd23f, 0.7))
	}
	return core.View{Role: core.RoleProgressBar, Label: m.Label, TestID: m.TestID, OnLayout: onLayout,
		Busy: m.Active,
		AccessibilityValue: func() core.AccessibilityValue {
			v := core.AccessibilityValue{Min: 0, Max: 100, Now: float32(math.Round(value() * 100))}
			if m.Says != nil {
				v.Text = m.Says()
			}
			return v
		},
		Style:    core.Style{Height: core.Pt(h), CornerRadius: h / 2, Background: PaletteOf(cx).MeterTrack, Overflow: core.Hidden, Direction: core.Row},
		Children: children}
}
