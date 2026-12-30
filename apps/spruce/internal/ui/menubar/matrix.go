// Package menubar implements the macOS menu bar performance indicators (CPU, Memory, Network, Disk, Temperature) and their Spruce glass-cockpit popover panels.
package menubar

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
)

// TelemetrySeries is one stacked layer of a CapsuleChart: Values holds fractions in [0, 1] (oldest first), Color is its fill.
type TelemetrySeries struct {
	Values []float64
	Color  core.Color
}

// CapsuleChart is Spruce's original telemetry trend chart: sleek vertical rounded capsules with stacked layers, soft track pillars, and a gentle fade on older samples on the left.
type CapsuleChart struct {
	Series func() []TelemetrySeries
	Height core.Points
	TestID string
}

const (
	defaultCapsuleHeight = 56
	capsuleWidth         = 4.5
	capsuleGap           = 2.5
	capsuleFadeCols      = 6
)

// Render implements core.Node.
func (c CapsuleChart) Render(cx *core.Scope) core.Node {
	height := c.Height
	if height <= 0 {
		height = defaultCapsuleHeight
	}
	pal := kit.PaletteOf(cx)
	track := core.RGBA(0x2e1740, 0.065)
	if pal.Dark {
		track = core.RGBA(0xffffff, 0.075)
	}
	if pal.HighContrast {
		track = pal.MeterTrack
	}
	return core.Canvas{
		TestID: c.TestID,
		Style:  core.Style{Height: core.Pt(height), MinWidth: core.Pt(0), FlexShrink: core.NoShrink},
		Draw: func(d *core.Drawing, size core.Size) {
			w, h := float64(size.Width), float64(size.Height)
			if w <= 0 || h <= 0 {
				return
			}
			step := capsuleWidth + capsuleGap
			cols := int(math.Floor((w + capsuleGap) / step))
			if cols < 4 {
				return
			}
			series := c.Series()
			sampleCount := 0
			for _, s := range series {
				if len(s.Values) > sampleCount {
					sampleCount = len(s.Values)
				}
			}

			totalW := float64(cols)*capsuleWidth + float64(cols-1)*capsuleGap
			offsetX := (w - totalW) / 2
			r := float32(capsuleWidth / 2)

			for col := range cols {
				fade := float32(1)
				if col < capsuleFadeCols {
					fade = 0.22 + 0.78*float32(col)/float32(capsuleFadeCols)
				}
				x := float32(offsetX + float64(col)*step)
				// Subtle full-height track capsule
				fillRoundRect(d, x, 0, float32(capsuleWidth), float32(h), r, scaleAlpha(track, fade))

				sampleIdx := sampleCount - (cols - col)
				if sampleIdx < 0 {
					continue
				}

				// Draw stacked segments from bottom upward.
				usedY := float32(h)
				var cumFrac float64
				for _, s := range series {
					var v float64
					if sampleIdx < len(s.Values) {
						v = clamp01(s.Values[sampleIdx])
					}
					if v <= 0.004 {
						continue
					}
					prevCum := cumFrac
					cumFrac = clamp01(cumFrac + v)
					segH := float32((cumFrac - prevCum) * h)
					if segH < 2.2 {
						segH = 2.2
					}
					topY := max(float32(0), usedY-segH)
					actualH := usedY - topY
					if actualH > 0.5 {
						fillRoundRect(d, x, topY, float32(capsuleWidth), actualH, min(r, actualH/2), scaleAlpha(s.Color, fade))
						usedY = topY
					}
				}
			}
		},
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

func scaleAlpha(c core.Color, factor float32) core.Color {
	a := float32(c&0xff) * factor
	if a < 0 {
		a = 0
	}
	if a > 255 {
		a = 255
	}
	return (c &^ 0xff) | core.Color(uint8(a+0.5))
}

func withAlpha(c core.Color, a float32) core.Color {
	return (c &^ 0xff) | core.Color(uint8(a*255+0.5))
}
