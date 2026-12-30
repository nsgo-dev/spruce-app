package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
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
					return "正在检查…"
				}
				return PermissionText(perm.FullDiskAccess())
			}, TestID: "permission-state",
				StyleFunc: func() core.Style {
					p := kit.PaletteOf(cx)
					c := p.Warning
					if granted() {
						c = p.TextSecondary
					}
					return core.Style{FontFamily: kit.FontSans, FontSize: kit.FontBody, Color: c}
				}}
			guide := core.Show{When: func() bool { return perm.Checked() && !granted() }, Then: func(*core.Scope) core.Node {
				return kit.Button{Variant: kit.ButtonGhost, TestID: "grant-full-disk-access", Disabled: perm.Guiding,
					TextFunc: func() string {
						if perm.Guiding() {
							return "等待授权…"
						}
						return "去授权"
					},
					OnPress: func() {
						failed.Set(false)
						perm.Guide(func(_ maintenance.PermissionState, err error) { failed.Set(err != nil) })
					}}
			}}
			return group("权限", "section-permissions",
				row{Label: "完全磁盘访问权限", TestID: "full-disk-access",
					Description: "优化 Safari 和邮件的数据库、读取" + format.TrashName() + "和查找部分应用的残留文件时需要这项权限。",
					Error: func() string {
						if failed.Get() {
							return "无法打开系统设置"
						}
						return ""
					},
					Control: []core.Node{state, guide}})
		}}
}
