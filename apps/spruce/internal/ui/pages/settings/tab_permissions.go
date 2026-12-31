package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// permissionsGroup shows Full Disk Access on macOS, with the guide the 维护 page uses; it reads the state again as it shows, and says 正在检查… until the store first answers. Windows has no such permission, so it shows nothing there.
func permissionsGroup(perm *store.Permission, windows bool) core.Node {
	perm.Recheck()
	return core.Show{When: func() bool {
		return !windows && perm.FullDiskAccess() != maintenance.PermissionNotRequired
	},
		Then: func(cx *core.Scope) core.Node {
			failed := core.NewSignal(cx, false)
			granted := func() bool { return perm.FullDiskAccess() == maintenance.PermissionGranted }
			state := core.Text{ContentFunc: func() string {
				if !perm.Checked() {
					return locales.Checking(cx)
				}
				return PermissionText(locales.For(cx), perm.FullDiskAccess())
			}, TestID: "permission-state",
				StyleFunc: func() core.Style {
					p := kit.PaletteOf(cx)
					c := p.Warning
					if granted() {
						c = p.TextSecondary
					}
					return core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: c}
				}}
			guide := core.Show{When: func() bool { return perm.Checked() && !granted() }, Then: func(*core.Scope) core.Node {
				return kit.Button{Variant: kit.ButtonGhost, TestID: "grant-full-disk-access", Disabled: perm.Guiding,
					TextFunc: func() string {
						if perm.Guiding() {
							return locales.GrantWaiting(cx)
						}
						return locales.GrantAccess(cx)
					},
					OnPress: func() {
						failed.Set(false)
						perm.Guide(func(_ maintenance.PermissionState, err error) { failed.Set(err != nil) })
					}}
			}}
			return namedGroup(locales.PermissionsSection, "section-permissions",
				row{Label: locales.FullDiskAccess, TestID: "full-disk-access",
					Description: func(cx *core.Scope) string { return locales.FullDiskAccessDescription(cx, format.For(cx).Trash()) },
					Error: func() string {
						if failed.Get() {
							return locales.SystemSettingsNotOpened(cx)
						}
						return ""
					},
					Control: []core.Node{state, guide}})
		}}
}
