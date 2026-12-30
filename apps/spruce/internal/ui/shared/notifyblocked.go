package shared

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
)

// NotifyBlocked says, while When reports true, that the system does not let Spruce send notifications (Text), with the way to the system's settings for them.
type NotifyBlocked struct {
	Text   string
	When   func() bool
	TestID string
}

// Render implements core.Node.
func (b NotifyBlocked) Render(cx *core.Scope) core.Node {
	return core.Show{When: b.When, Then: func(cx *core.Scope) core.Node {
		p := kit.PaletteOf(cx)
		failed := core.NewSignal(cx, "")
		return core.View{Style: core.Style{Gap: 6, AlignItems: core.AlignStart}, Children: []core.Node{
			core.Text{Content: b.Text, TestID: b.TestID, Style: core.Style{FontFamily: kit.FontSans, FontSize: kit.FontSmall, LineHeightMultiple: 1.5, Color: p.Warning}},
			kit.Button{Text: "打开通知设置", Variant: kit.ButtonLink, TestID: b.TestID + "-settings", OnPress: func() {
				failed.Set("")
				cx.OpenPermissionSettings(core.PermissionNotifications, func(opened bool) {
					if !opened {
						failed.Set("无法打开系统设置")
					}
				})
			}},
			kit.ErrorLine{Text: failed.Get},
		}}
	}}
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
