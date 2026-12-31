package shell

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/updater"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/shell/locales"
	"spruce/apps/spruce/internal/ui/updates"
)

// updateProgress is how far an update has come, in the sidebar so it shows on every page: the check that led to it can be asked for from the menu on any of them. It is there while one downloads or installs, and leads to 设置 → 关于.
func updateProgress(s Sidebar) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		p := kit.PaletteOf(cx)
		what := func() string {
			if updater.Status(cx).Phase == updater.PhaseInstalling {
				return locales.For(cx).UpdateInstalling()
			}
			return locales.For(cx).UpdateDownloading()
		}
		percent := func() string {
			if n, known := updates.Percent(cx); known {
				return strconv.Itoa(n) + "%"
			}
			return ""
		}
		return core.Show{When: func() bool { return updates.Updating(cx) }, Then: func(cx *core.Scope) core.Node {
			caption := kit.TextFunc(what, kit.FontSmall, kit.Medium, p.TextSecondary)
			caption.MaxLines = 1
			caption.Style.FlexGrow, caption.Style.FlexShrink, caption.Style.MinWidth = 1, core.Shrink(1), core.Pt(0)
			return core.View{TestID: "update-progress", Role: core.RoleLink, Disabled: s.Block.Blocked,
				LabelFunc: func() string {
					if n := percent(); n != "" {
						return what() + " " + n
					}
					return what()
				},
				OnPress: func(core.PressEvent) { s.Nav.GoSettings(nav.SettingsAbout) },
				StyleFunc: func() core.Style {
					return kit.Pressable(core.Style{FlexShrink: core.NoShrink, Gap: 7, Padding: core.Symmetric(9, 10), CornerRadius: kit.RadiusNavItem, Cursor: core.CursorPointer,
						Hover: kit.HoverEntryOf(p), FocusVisible: kit.FocusRingOf(p, 2, 2), Disabled: &core.Style{Cursor: core.CursorDefault}}, .98)
				},
				Children: []core.Node{
					core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
						caption, kit.Tabular(kit.TextFunc(percent, kit.FontSmall, kit.Semibold, p.Text))}},
					core.Dynamic(func(cx *core.Scope) core.Node {
						return updates.Meter(cx, locales.For(cx).UpdateDownloading(), "update-progress-meter")
					}),
				}}
		}}
	})
}
