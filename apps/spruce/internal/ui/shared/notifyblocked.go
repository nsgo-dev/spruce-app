package shared

import (
	"runtime"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/shared/locales"
)

// NotifyBlocked says, while When reports true, that the system does not let Spruce send notifications (Text), with the way to the system's settings for them. As a Banner it is a card over what it is about, with a button.
type NotifyBlocked struct {
	Text   string
	When   func() bool
	Banner bool
	TestID string
}

// Render implements core.Node.
func (b NotifyBlocked) Render(cx *core.Scope) core.Node {
	return core.Show{When: b.When, Then: func(cx *core.Scope) core.Node {
		p := kit.PaletteOf(cx)
		failed := core.NewSignal(cx, false)
		text := core.Text{Content: b.Text, TestID: b.TestID, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontSmall, LineHeightMultiple: 1.5, Color: p.Warning}}
		open := kit.Button{TextFunc: func() string { return locales.For(cx).NotificationSettings() }, Variant: kit.ButtonLink, TestID: b.TestID + "-settings", OnPress: func() {
			failed.Set(false)
			cx.OpenPermissionSettings(core.PermissionNotifications, func(opened bool) {
				failed.Set(!opened)
			})
		}}
		failure := kit.ErrorLine{Text: settingsFailed(cx, failed.Get)}
		if b.Banner {
			text.Style.FontSize, open.Variant = kit.FontBody, kit.ButtonGhost
			return kit.Card{Padding: core.Symmetric(12, 18), Gap: 6, Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
					kit.Glyph{Name: "alert", Size: 17, Color: p.Warning},
					core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{text}},
					open,
				}},
				failure,
			}}
		}
		return core.View{Style: core.Style{Gap: 6, AlignItems: core.AlignStart}, Children: []core.Node{text, open, failure}}
	}}
}

// settingsFailed is the text that the system's settings did not open, "" unless failed.
func settingsFailed(cx *core.Scope, failed func() bool) func() string {
	return func() string {
		switch {
		case !failed():
			return ""
		case runtime.GOOS == "windows":
			return locales.For(cx).SettingsFailedWindows()
		}
		return locales.For(cx).SettingsFailedMac()
	}
}

// OnReturn runs fn each time Spruce becomes active again: what the user changes in the system's settings is not announced.
func OnReturn(cx *core.Scope, fn func()) {
	active := true
	cx.Effect(func() {
		now := cx.Env().Lifecycle() == core.LifecycleActive
		if now && !active {
			cx.Untrack(fn)
		}
		active = now
	})
}
