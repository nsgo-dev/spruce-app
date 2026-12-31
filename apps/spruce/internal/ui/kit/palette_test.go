package kit_test

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/testlang"
)

func TestPaletteFollowsAppearance(t *testing.T) {
	var scope *core.Scope
	app := testlang.Start(t, func(cx *core.Scope) core.Node {
		scope = cx
		return core.Dynamic(func(cx *core.Scope) core.Node {
			p := kit.PaletteOf(cx)
			return core.View{TestID: "swatch", Style: core.Style{Background: p.BgDeep, BorderWidth: 1, BorderColor: p.BorderCard}}
		})
	})

	app.Post(func() { scope.SetAppearance(core.AppearanceDark) })
	app.Settle()
	if got := app.Find("id:swatch").Style.Background; got != kit.DarkPalette.BgDeep {
		t.Errorf("dark background = %#x, want %#x", got, kit.DarkPalette.BgDeep)
	}

	app.Post(func() { scope.SetAppearance(core.AppearanceLight) })
	app.Settle()
	if got := app.Find("id:swatch").Style.Background; got != kit.LightPalette.BgDeep {
		t.Errorf("light background = %#x, want %#x", got, kit.LightPalette.BgDeep)
	}
	if got := app.Find("id:swatch").Style.BorderColor; got != kit.LightPalette.BorderCard {
		t.Errorf("light border = %#x, want %#x", got, kit.LightPalette.BorderCard)
	}
}

func TestPaletteFollowsContrast(t *testing.T) {
	for _, tt := range []struct {
		dark, contrast bool
		want           kit.Palette
	}{{true, false, kit.DarkPalette}, {false, false, kit.LightPalette}, {true, true, kit.HighContrastDarkPalette}, {false, true, kit.HighContrastLightPalette}} {
		var got kit.Palette
		app := testlang.Start(t, func(cx *core.Scope) core.Node {
			return core.Dynamic(func(cx *core.Scope) core.Node { got = kit.PaletteOf(cx); return core.Group{} })
		})
		app.SetEnvironment(core.Environment{Dark: tt.dark, IncreaseContrast: tt.contrast})
		app.Settle()
		if got != tt.want {
			t.Errorf("dark %v, contrast %v: wrong palette (dark %v, contrast %v)", tt.dark, tt.contrast, got.Dark, got.HighContrast)
		}
	}
}

// contrast is the WCAG contrast ratio of two opaque colors.
func contrast(a, b core.Color) float64 {
	lum := func(c core.Color) float64 {
		sum := 0.0
		for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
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
	x, y := lum(a), lum(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// over is what c looks like on the opaque color under.
func over(c, under core.Color) core.Color {
	alpha := float64(c&0xff) / 255
	out := core.Color(0xff)
	for shift := 8; shift <= 24; shift += 8 {
		out |= core.Color(math.Round(float64(c>>shift&0xff)*alpha+float64(under>>shift&0xff)*(1-alpha))) << shift
	}
	return out
}

// The palettes shown without the system asking for more contrast keep the usual limits: 4.5:1 for small text, 3:1 for the edges that tell a control's state.
func TestDefaultContrastRatios(t *testing.T) {
	for name, p := range map[string]kit.Palette{"dark": kit.DarkPalette, "light": kit.LightPalette} {
		surfaces := map[string]core.Color{"page": p.BgDeep, "card": p.SurfaceCard, "sidebar": p.SurfaceSidebar}
		check := func(what, on string, a, b core.Color, least float64) {
			t.Helper()
			if got := contrast(a, b); got < least {
				t.Errorf("%s: %s on %s is %.2f:1, want %.1f:1", name, what, on, got, least)
			}
		}
		for on, bg := range surfaces {
			for what, c := range map[string]core.Color{"section": p.TextSection, "muted": p.TextMuted, "secondary": p.TextSecondary, "accent": p.Accent} {
				check(what, on, c, bg, 4.5)
			}
			check("placeholder", "a field on the "+on, over(p.InputPlaceholder, over(p.InputBackground, bg)), over(p.InputBackground, bg), 4.5)
		}
		for _, on := range []string{"page", "card"} {
			bg := surfaces[on]
			for what, c := range map[string]core.Color{"checkbox": p.CheckboxOff, "field": p.InputBorder, "switch off": p.SwitchOff, "switch on": p.SwitchOn, "checkbox on": p.CheckboxOn} {
				check(what, on, over(c, bg), bg, 3)
			}
			if on == "card" {
				check("warning", "a warning box", p.Warning, over(p.SurfaceWarning, bg), 4.5)
				check("warning", "a running app's badge", p.Warning, over(p.BadgeRunning, bg), 4.5)
			}
			check("switch thumb", "an off switch on the "+on, p.SwitchThumb, over(p.SwitchOff, bg), 3)
			track := over(p.SegmentTrack, bg)
			check("segment", "its track on the "+on, p.TextSecondary, track, 4.5)
			check("chosen segment", "its fill", p.SegmentText, p.SegmentSelected, 4.5)
		}
	}
}

func TestHighContrastRatios(t *testing.T) {
	for name, p := range map[string]kit.Palette{"dark": kit.HighContrastDarkPalette, "light": kit.HighContrastLightPalette} {
		surfaces := map[string]core.Color{"page": p.BgDeep, "sidebar": p.SurfaceSidebar, "card": p.SurfaceCard, "card muted": p.SurfaceCardMuted, "banner": p.SurfaceBanner, "warning box": p.SurfaceWarning,
			"dialog": p.SurfaceDialog, "list": p.SurfaceList, "ghost button": p.SurfaceButtonGhost, "row hover": p.SurfaceRowHover, "card hover": p.CardHover,
			"badge": p.BadgeBg, "running badge": p.BadgeRunning, "toast": p.ToastBase, "input": p.InputBackground, "group cell": p.CellGroup}
		selected := map[string]core.Color{"nav": p.SurfaceNavActive, "row": p.RowSelected}
		text := map[string]core.Color{"text": p.Text, "nav": p.TextNav, "nav footer": p.TextNavFooter, "overlay": p.TextOverlaySub, "secondary": p.TextSecondary, "muted": p.TextMuted,
			"section": p.TextSection, "placeholder": p.InputPlaceholder, "warning": p.Warning, "danger": p.Danger, "link hover": p.TextLinkHover, "accent": p.Accent, "hero from": p.HeroGradientFrom, "hero to": p.HeroGradientTo}
		check := func(kind, fg, bg string, a, b core.Color, least float64) {
			t.Helper()
			if a&0xff != 0xff || b&0xff != 0xff {
				t.Errorf("%s: %s %s on %s is not opaque", name, kind, fg, bg)
			}
			if got := contrast(a, b); got < least {
				t.Errorf("%s: %s %s on %s is %.2f:1, want %.1f:1", name, kind, fg, bg, got, least)
			}
		}
		for s, bg := range surfaces {
			for n, c := range text {
				check("text", n, s, c, bg, 7)
			}
		}
		for s, bg := range selected {
			check("text", "text", s, p.Text, bg, 7)
			check("text", "secondary", s, p.TextSecondary, bg, 7)
			check("selection", s, "card", bg, p.SurfaceCard, 1.6)
		}
		for s, bg := range map[string]core.Color{"page": p.BgDeep, "card": p.SurfaceCard, "input": p.InputBackground} {
			for n, c := range map[string]core.Color{"subtle": p.BorderSubtle, "card": p.BorderCard, "dialog": p.BorderDialog, "input": p.InputBorder, "checkbox": p.CheckboxOff, "cell": p.CellEdge, "banner": p.BorderBanner, "warning box": p.BorderWarning,
				"switch off": p.SwitchOff, "switch on": p.SwitchOn, "checkbox on": p.CheckboxOn, "progress": p.ProgressFill, "slider": p.SliderFill,
				"cpu": p.ChartCPU, "memory": p.ChartMemory, "gpu": p.ChartGPU, "net up": p.ChartNetUp, "net down": p.ChartNetDown, "disk read": p.ChartDiskRead, "disk write": p.ChartDiskWrite} {
				check("outline", n, s, c, bg, 3)
			}
		}
		check("switch", "thumb", "on", p.SwitchThumb, p.SwitchOn, 3)
		check("switch", "thumb", "off", p.SwitchThumb, p.SwitchOff, 3)
		check("checkbox", "mark", "on", p.CheckboxMark, p.CheckboxOn, 4.5)
		check("text", "danger button", "its fill", p.ButtonDangerText, p.DangerFill, 7)
		check("text", "light button", "its fill", p.ButtonLightText, p.ButtonLightBackground, 7)
		check("text", "tooltip", "its fill", p.TextTooltip, p.SurfaceTooltip, 7)
	}
}
