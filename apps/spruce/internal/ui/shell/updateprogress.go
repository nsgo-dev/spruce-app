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

// updateProgress is the update there is, in the sidebar so it shows on every page: the newer version a check found, as its window may have been closed since (updateOffer), then how far it has come while it downloads or installs, which leads to 设置 → 关于.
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
		}, Else: func(*core.Scope) core.Node {
			return core.Show{When: func() bool { return updates.Available(cx) != "" }, Then: func(cx *core.Scope) core.Node { return updateOffer(cx, p, s) }}
		}}
	})
}

// updateOffer is the entry of a newer version that was found, which opens NSGo's update window with what changed.
func updateOffer(cx *core.Scope, p kit.Palette, s Sidebar) core.Node {
	label := func() string { return locales.For(cx).TrayUpdate(updates.Available(cx)) }
	caption := kit.TextFunc(label, kit.FontSmall, kit.Semibold, p.Accent)
	caption.MaxLines = 1
	caption.Style.FlexShrink, caption.Style.MinWidth = core.Shrink(1), core.Pt(0)
	return core.View{TestID: "update-offer", Role: core.RoleButton, Disabled: s.Block.Blocked, LabelFunc: label,
		OnPress: func(core.PressEvent) { updates.Check(cx) },
		StyleFunc: func() core.Style {
			return kit.Pressable(core.Style{Direction: core.Row, AlignItems: core.AlignCenter, FlexShrink: core.NoShrink, Gap: 8, MinHeight: core.Pt(34), Padding: core.Symmetric(0, 10),
				CornerRadius: kit.RadiusNavItem, Cursor: core.CursorPointer, Hover: kit.HoverEntryOf(p), FocusVisible: kit.FocusRingOf(p, 2, 2), Disabled: &core.Style{Cursor: core.CursorDefault}}, .98)
		},
		Children: []core.Node{kit.Glyph{Name: "downloads", Size: 16, StrokeWidth: 1.75, Color: p.Accent}, caption}}
}
