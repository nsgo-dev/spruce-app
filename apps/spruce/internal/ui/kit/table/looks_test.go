package table

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
)

// The selected row's texts are readable on its fill whatever the palettes' accent: 4.5:1, and 7:1 while the system asks for more contrast.
func TestSelectedRowIsReadable(t *testing.T) {
	palettes := map[string]kit.Palette{"dark": kit.DarkPalette, "light": kit.LightPalette, "dark contrast": kit.HighContrastDarkPalette, "light contrast": kit.HighContrastLightPalette}
	for name, p := range palettes {
		l, least := looksOf(p), 4.5
		if p.HighContrast {
			least = 7
		}
		for _, e := range []Emphasis{Normal, Secondary, Muted, Highlight} {
			x, y := luminance(l.ink(e, true)), luminance(l.selected)
			if got := (max(x, y) + 0.05) / (min(x, y) + 0.05); got < least {
				t.Errorf("%s: emphasis %d on the selected row is %.2f:1", name, e, got)
			}
		}
		if l.selected == l.hover {
			t.Errorf("%s: a row under the pointer and the selected one look alike", name)
		}
	}
}

// luminance is the WCAG relative luminance of an opaque color.
func luminance(c core.Color) float64 {
	sum := 0.0
	for i, weight := range [...]float64{0.2126, 0.7152, 0.0722} {
		v := float64(uint32(c)>>(24-8*i)&0xff) / 255
		if v <= 0.04045 {
			v /= 12.92
		} else {
			v = math.Pow((v+0.055)/1.055, 2.4)
		}
		sum += weight * v
	}
	return sum
}
