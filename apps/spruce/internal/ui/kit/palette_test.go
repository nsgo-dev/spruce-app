package kit_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/ui/kit"
)

func TestPaletteFollowsAppearance(t *testing.T) {
	var scope *core.Scope
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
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
