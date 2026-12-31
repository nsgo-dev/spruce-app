package kit

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// Landscape fills the view it is in with mountains behind its right half, away from the text on the left. Each ridge uses the same fixed skyline in both appearances.
func Landscape(p Palette) core.Node { return LandscapeBeside(p, 34) }

// LandscapeBeside is Landscape beside a wider column of text: the haze hides the mountains completely up to clear percent of the width, so what stands there keeps its contrast.
func LandscapeBeside(p Palette, clear float32) core.Node {
	sky, haze := core.RGB(0xd6eaff), core.RGB(0xf2f8ff)
	sun := core.RGB(0xfff8df)
	ridges := [4]core.Color{core.RGB(0xbcd8f7), core.RGB(0x92bfea), core.RGB(0x639cd5), core.RGB(0x306ba9)}
	if p.Dark {
		sky, haze = core.RGB(0x172d50), core.RGB(0x202e40)
		sun = core.RGB(0xd8eaff)
		ridges = [4]core.Color{core.RGB(0x396190), core.RGB(0x294978), core.RGB(0x20375b), core.RGB(0x14243e)}
	}
	bounds := core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)}
	bg := bounds
	bg.Gradients = []core.Gradient{Linear(180, Stop(sky, 0), Stop(haze, 78))}
	fade := bounds
	fade.Gradients = []core.Gradient{Linear(90, Stop(haze, 0), Stop(haze, clear), Stop((haze&^0xff)|0xa8, clear+14), Stop(core.SetColor(haze&^0xff), clear+37))}
	art := core.Canvas{Style: bounds, Draw: func(d *core.Drawing, size core.Size) {
		w, h := float32(size.Width), float32(size.Height)
		if w < 1 || h < 1 {
			return
		}
		x, y := w*.795, h*.31
		disk := func(x, y, r float32, c core.Color) {
			d.BeginPath().Arc(x, y, r, 0, 2*math.Pi, false).SetFillColor(c).Fill()
		}
		disk(x, y, 42, (sun&^0xff)|0x24)
		disk(x, y, 33, (sun&^0xff)|0x36)
		disk(x, y, 25, sun)
		if p.Dark {
			for i := range 27 {
				disk(w*(.44+.55*float32((i*37)%67)/67), h*float32(1+i*i%19)/56, 0.85, core.RGBA(0xffffff, 0.65))
			}
		}
		skyline := [4][]float32{
			{.72, .63, .66, .49, .53, .32, .44, .24, .43, .38, .56, .51, .36, .43, .22, .32, .26},
			{.81, .70, .56, .65, .58, .67, .52, .64, .56, .4, .5, .67, .56, .5, .58, .43, .5},
			{.84, .75, .83, .73, .61, .58, .62, .7, .72, .79, .75, .7, .68, .6, .53, .49, .39},
			{.96, .84, .74, .7, .72, .73, .8, .88, .92, .9, .86, .84, .79, .76, .73, .65, .59},
		}
		for layer, peaks := range skyline {
			color := ridges[layer]
			height := func(i int) float32 {
				j := min(i/12, 15)
				t := float32(i-j*12) / 12
				return h*(peaks[j]+(peaks[j+1]-peaks[j])*t) + float32(math.Sin(float64(i*17+layer))*1.6+math.Sin(float64(i*9+layer)))
			}
			xpos := func(i int) float32 { return w * (.3 + .7*float32(i)/192) }
			d.BeginPath().MoveTo(xpos(0), h)
			for i := 0; i <= 192; i++ {
				d.LineTo(xpos(i), height(i))
			}
			d.LineTo(w, h).ClosePath().SetFillColor(color).Fill()
			if layer < 2 {
				continue
			}
			for i := 2; i <= 192; i++ {
				scale := float32(4 + (i*13+layer*19)%16)
				if layer == 3 {
					scale *= 1.35
					if i > 157 {
						scale *= 1.65
					}
				}
				if layer == 2 {
					scale *= .43
				}
				pine(d, xpos(i), height(i)+3, scale, color)
			}
		}
	}}
	return core.View{PointerEvents: core.PointerEventsNone, Style: bg, Children: []core.Node{art, core.View{Style: fade}}}
}

func pine(d *core.Drawing, x, base, height float32, c core.Color) {
	d.BeginPath().MoveTo(x, base-height)
	for _, side := range []float32{1, -1} {
		for j := range 4 {
			t := float32(j) * .2
			d.LineTo(x+side*height*(.08+t*.15), base-height*(.6-t)).LineTo(x+side*height*(.02+t*.08), base-height*(.64-t))
		}
		d.LineTo(x, base+2).ClosePath().MoveTo(x, base-height)
	}
	d.SetFillColor(c).Fill()
}
