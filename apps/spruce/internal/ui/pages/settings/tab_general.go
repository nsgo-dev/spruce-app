package settings

import (
	"errors"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/store"
)

var appearanceOptions = []kit.Option[string]{
	{Value: enginesettings.AppearanceSystem, Label: "跟随系统", TestID: "appearance-system"},
	{Value: enginesettings.AppearanceLight, Label: "浅色", TestID: "appearance-light"},
	{Value: enginesettings.AppearanceDark, Label: "深色", TestID: "appearance-dark"},
}

func generalTab(stores *store.Stores, notify *notifyPermission, windows bool, resetRef *core.Ref, onReset func()) []core.Node {
	st := stores.Settings
	general := []core.Node{
		choiceSetting{Field: FieldAppearance, Label: "外观", Description: "切换浅色、深色或跟随系统外观。", Options: appearanceOptions, TestID: "appearance"},
		switchSetting{Field: FieldLaunchAtLogin, Label: "登录时启动 Spruce", TestID: "launch-at-login", Fix: loginApproval,
			DescriptionFunc: func() string {
				switch s := st.Value(); {
				case windows && s.KeepsRunning("windows"):
					return "登录系统后在通知区域安静运行，不打开窗口。"
				case !windows && s.KeepsRunning("darwin"):
					return "登录系统后在菜单栏安静运行，不打开窗口。"
				}
				return "登录系统后自动打开 Spruce。"
			}},
	}
	if windows {
		general = append(general, switchSetting{Field: FieldKeepInNotificationArea, Label: "关闭窗口后继续在通知区域运行", TestID: "close-to-tray",
			Description: "Spruce 会在后台定期检查，并在空间不足时提醒你。"})
	} else {
		general = append(general, switchSetting{Field: FieldKeepInTray, Label: "关闭窗口后继续在菜单栏运行", TestID: "close-to-tray",
			Description: "Spruce 会在后台定期检查，并在空间不足时提醒你。关闭后，关闭窗口就会退出 Spruce。"})
	}
	background := func() string {
		text := "每隔几小时检查一次可以释放的空间。只在接通电源、电脑不忙时进行，只读取，不会删除任何东西。"
		if windows && !st.Value().KeepsRunning("windows") {
			return "Spruce 打开时" + text
		}
		return text
	}
	return []core.Node{
		group("", "section-general", general...),
		group("后台检查", "section-background",
			switchSetting{Field: FieldBackgroundEnabled, Label: "在后台定期检查", DescriptionFunc: background, TestID: "background-check"},
		),
		alertsGroup(st, notify),
		permissionsGroup(stores.Permission, windows),
		resetGroup(resetRef, onReset),
	}
}

// loginItemsURL opens System Settings on 通用 → 登录项.
const loginItemsURL = "x-apple.systempreferences:com.apple.LoginItems-Settings.extension"

// loginApproval is 打开登录项 beside 登录时启动, there while macOS waits for the user to allow Spruce in Login Items.
func loginApproval(failure func() error) core.Node {
	return core.Show{When: func() bool { return errors.Is(failure(), app.ErrLoginNeedsApproval) }, Then: func(cx *core.Scope) core.Node {
		return kit.Button{Text: "打开登录项", Variant: kit.ButtonGhost, TestID: "open-login-items", OnPress: func() { cx.OpenURL(loginItemsURL, nil) }}
	}}
}
