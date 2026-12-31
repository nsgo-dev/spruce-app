package settings

import (
	"errors"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
	"spruce/apps/spruce/internal/ui/store"
	applocales "spruce/apps/spruce/locales"
)

var appearanceOptions = []option{
	{Value: enginesettings.AppearanceSystem, Label: locales.FollowSystem, TestID: "appearance-system"},
	{Value: enginesettings.AppearanceLight, Label: locales.AppearanceLight, TestID: "appearance-light"},
	{Value: enginesettings.AppearanceDark, Label: locales.AppearanceDark, TestID: "appearance-dark"},
}

// languageOptions are the languages this build ships, each under its own name, after the system's.
func languageOptions() []option {
	names := map[string]string{enginesettings.LanguageEnglish: "English", enginesettings.LanguageSimplifiedChinese: "简体中文",
		enginesettings.LanguageTraditionalChinese: "繁體中文", enginesettings.LanguageJapanese: "日本語", enginesettings.LanguageKorean: "한국어"}
	options := []option{{Value: enginesettings.LanguageSystem, Label: locales.FollowSystem, TestID: "language-system"}}
	for _, lang := range applocales.Catalog.Languages() {
		options = append(options, option{Value: lang, Label: verbatim(names[lang]), TestID: "language-" + lang})
	}
	return options
}

// languageWidth is the language field's width, for the longest name.
const languageWidth core.Points = 180

// generalTab is 设置 → 通用: how Spruce looks, when it runs, what it may read, how long it remembers and the way back to the defaults.
func generalTab(cx *core.Scope, stores *store.Stores, windows bool, clearRef, resetRef *core.Ref, onClear, onReset func()) []core.Node {
	st := stores.Settings
	running := []core.Node{
		switchSetting{Field: FieldLaunchAtLogin, Label: locales.LaunchLabel, TestID: "launch-at-login", Fix: loginApproval,
			Description: func(cx *core.Scope) string {
				switch s := st.Value(); {
				case windows && s.KeepsRunning("windows"):
					return locales.LaunchQuietNotificationArea(cx)
				case !windows && s.KeepsRunning("darwin"):
					return locales.LaunchQuietMenuBar(cx)
				}
				return locales.LaunchOpens(cx)
			}},
	}
	if windows {
		running = append(running, switchSetting{Field: FieldKeepInNotificationArea, Label: locales.KeepInNotificationAreaLabel, TestID: "close-to-tray",
			Description: locales.KeepInNotificationAreaDescription})
	} else {
		running = append(running, switchSetting{Field: FieldKeepInTray, Label: locales.KeepInMenuBarLabel, TestID: "close-to-tray",
			Description: locales.KeepInMenuBarDescription})
	}
	background := func(cx *core.Scope) string {
		if windows && !st.Value().KeepsRunning("windows") {
			return locales.BackgroundDescriptionWhileOpen(cx)
		}
		return locales.BackgroundDescription(cx)
	}
	return []core.Node{
		group(nil, "section-general",
			choiceSetting{Field: FieldAppearance, Label: locales.AppearanceLabel, Options: appearanceOptions, TestID: "appearance"},
			choiceSetting{Field: FieldLanguage, Label: locales.LanguageLabel, Options: languageOptions(), ListWidth: languageWidth, TestID: "language"},
		),
		group(nil, "section-background", append(running, switchSetting{Field: FieldBackgroundEnabled, Label: locales.BackgroundLabel, Description: background, TestID: "background-check"})...),
		permissionsGroup(stores.Permission, windows),
		historyGroup(cx, st, clearRef, onClear),
		resetGroup(resetRef, onReset),
	}
}

// loginItemsURL opens System Settings on 通用 → 登录项.
const loginItemsURL = "x-apple.systempreferences:com.apple.LoginItems-Settings.extension"

// loginApproval is 打开登录项 beside 登录时启动, there while macOS waits for the user to allow Spruce in Login Items.
func loginApproval(failure func() error) core.Node {
	return core.Show{When: func() bool { return errors.Is(failure(), app.ErrLoginNeedsApproval) }, Then: func(cx *core.Scope) core.Node {
		return kit.Button{TextFunc: text(locales.OpenLoginItems).in(cx), Variant: kit.ButtonGhost, TestID: "open-login-items", OnPress: func() { cx.OpenURL(loginItemsURL, nil) }}
	}}
}
