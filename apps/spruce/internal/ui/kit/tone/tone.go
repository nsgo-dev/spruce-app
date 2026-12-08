// Package tone holds the tile gradients of the design (--gradient-<tone> and --glow-<tone> in src/styles/tokens.css). It is apart from kit so that nav, which kit reads, can name a page's tone; kit re-exports it as kit.Tone.
package tone

import "github.com/nsgo-dev/nsgo/core"

// Tone is one of the tile gradients.
type Tone uint8

// The tones, in tokens.css's order.
const (
	Violet Tone = iota
	Green
	Orange
	Pink
	Blue
	Cyan
	Amber
	Red
	Slate
	Graphite
)

// stops are each tone's two colors, top left to bottom right, and its glow.
// Luminance is balanced so white duotone glyphs maintain clear contrast on both light and dark surfaces.
var stops = [...]struct{ from, to, glow core.Color }{
	Violet:   {core.RGB(0xb37eff), core.RGB(0x6d35f5), core.RGBA(0x6d35f5, 0.38)},
	Green:    {core.RGB(0x38d996), core.RGB(0x0f9d63), core.RGBA(0x0f9d63, 0.38)},
	Orange:   {core.RGB(0xffa447), core.RGB(0xf25c19), core.RGBA(0xf25c19, 0.38)},
	Pink:     {core.RGB(0xff78ba), core.RGB(0xd93280), core.RGBA(0xd93280, 0.38)},
	Blue:     {core.RGB(0x5ab4ff), core.RGB(0x2563eb), core.RGBA(0x2563eb, 0.38)},
	Cyan:     {core.RGB(0x38d9d9), core.RGB(0x0c94b8), core.RGBA(0x0c94b8, 0.38)},
	Amber:    {core.RGB(0xffcf40), core.RGB(0xe58e09), core.RGBA(0xe58e09, 0.38)},
	Red:      {core.RGB(0xff7a70), core.RGB(0xe5354c), core.RGBA(0xe5354c, 0.38)},
	Slate:    {core.RGB(0x94a6c8), core.RGB(0x4e6088), core.RGBA(0x4e6088, 0.35)},
	Graphite: {core.RGB(0xb0a7c6), core.RGB(0x625a7e), core.RGBA(0x625a7e, 0.35)},
}

// Colors returns the tone's two gradient colors.
func (t Tone) Colors() (from, to core.Color) {
	s := stops[t]
	return s.from, s.to
}

// Gradient returns the tone's 135° gradient, mixed in sRGB as CSS does.
func (t Tone) Gradient() core.Gradient {
	s := stops[t]
	return core.Gradient{Kind: core.GradientLinear, Angle: 135, Space: core.ColorSpaceSRGB,
		Stops: []core.ColorStop{{Color: s.from}, {Color: s.to}}}
}

// Glow returns the color of the glow under a page header's tile of the tone.
func (t Tone) Glow() core.Color { return stops[t].glow }

// Named returns the tone CSS calls name ("violet", ...), Graphite for any other.
func Named(name string) Tone {
	for t, n := range names {
		if n == name {
			return Tone(t)
		}
	}
	return Graphite
}

var names = [...]string{"violet", "green", "orange", "pink", "blue", "cyan", "amber", "red", "slate", "graphite"}

// String returns the tone's CSS name.
func (t Tone) String() string { return names[t] }
