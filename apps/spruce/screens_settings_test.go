package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/ui/links"
	"spruce/apps/spruce/internal/ui/pages/settings"
	"spruce/apps/spruce/internal/ui/pages/settings/settingsfake"
	"spruce/apps/spruce/internal/ui/shell"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

// TestScreensSettings shows each tab of the 设置 page (自动清理 with its rules off and two of them on), the line over the alerts when notifications are refused, 登录时启动 waiting for approval in Login Items, a number out of range on 清理, the CPU thresholds off with their alert, the looks of an indicator, the question before fewer days of history delete records and the reset dialog, for comparison with the design.
func TestScreensSettings(t *testing.T) {
	const wait = 10 * time.Second
	fakes := storefake.New(t.TempDir())
	fakes.Permission = maintenance.PermissionDenied
	// 概览's controller has a result: the rules say what they would take now, and one has run.
	fakes.Overview = storefake.NewOverview(app.OverviewState{Phase: app.OverviewIdle, Result: &app.OverviewResult{CheckedAt: time.Now()},
		Rules: []app.RuleStatus{
			{ID: "app-caches", Matching: 46, MatchingBytes: 3_400_000_000, LastRun: time.Now().Add(-26 * time.Hour), LastTrashed: 2_100_000_000},
			{ID: "installers", Matching: 3, MatchingBytes: 2_100_000_000},
			{ID: "build-output", Matching: 7, MatchingBytes: 11_800_000_000},
			{ID: "incomplete-downloads"},
		}})
	// Two records are older than 30 days, which a shorter 保留天数 would delete.
	fakes.Runs = []history.Run{
		{ID: "r1", Kind: history.KindSmartScan, StartedAt: time.Now().Add(-3 * 24 * time.Hour)},
		{ID: "r2", Kind: history.KindSmartScan, StartedAt: time.Now().Add(-45 * 24 * time.Hour)},
		{ID: "r4", Kind: history.KindAuto, Rule: "app-caches", StartedAt: time.Now().Add(-26 * time.Hour)},
		{ID: "r3", Kind: history.KindMaintenance, StartedAt: time.Now().Add(-90 * 24 * time.Hour)},
	}
	svc := settingsfake.New("/Users/me/Library/Application Support/Spruce")
	// The page asks a fake for the notification permission: on the target the system's own prompt would show for the test's bundle. Asked, the user refuses.
	permission := core.NotificationsNotAsked
	notify := func(_ *core.Scope, ask bool, done func(core.NotificationPermission)) {
		if ask {
			permission = core.NotificationsDenied
		}
		done(permission)
	}
	d := shell.Deps{Settings: settings.Deps{Files: &settingsfake.Files{}, GOOS: "darwin", NotificationPermission: notify}, Stores: svc.Use(fakes.Deps())}
	a := testlang.StartApp(t, shell.App(d), nsgotest.Size(1280, 820), wallNow)
	a.WaitFor("id:sidebar", wait)
	a.Press("id:nav-settings")
	a.WaitFor("id:section-permissions >> text:未授权", wait)
	a.Screenshot("settings-general")

	// macOS registered Spruce to open at login but waits for the user to allow it.
	svc.SetUpdateErr(app.ErrLoginNeedsApproval)
	a.Press("role:switch 登录时启动 Spruce")
	a.WaitFor("id:open-login-items", wait)
	a.Screenshot("settings-login-approval")
	svc.SetUpdateErr(nil)

	a.Press("id:language-list")
	a.WaitFor("id:language-ko", wait)
	a.Advance(time.Second)
	a.Screenshot("settings-language")
	a.Key("Escape")
	a.WaitForGone("id:language-ko", wait)

	a.Press("id:tab-tray")
	a.WaitFor("id:section-tray-app", wait)
	a.Screenshot("settings-tray")
	a.Press("id:tray-cpu-list")
	a.WaitFor("id:tray-cpu-style-lights", wait)
	a.Advance(time.Second)
	a.Screenshot("settings-tray-looks")
	a.Key("Escape")
	a.WaitForGone("id:tray-cpu-style-lights", wait)

	a.Press("id:tab-auto")
	a.WaitFor("id:rule-app-caches-status", wait)
	a.Screenshot("settings-auto-off")
	a.Press("role:switch 旧的应用缓存")
	a.Press("role:switch 闲置项目的构建产物")
	a.WaitFor("text:还没有运行过，下次后台检查时运行", wait)
	a.Screenshot("settings-auto-on")

	// The page scrolls inside the window rather than growing it.
	if v := a.Find("id:settings-page"); v.Frame.Size.Height > 820 {
		t.Fatalf("the page is %v points tall in an 820-point window", v.Frame.Size.Height)
	}

	a.Press("id:tab-cleanup")
	a.WaitFor("id:exclusions-list", wait)
	a.Screenshot("settings-cleanup")
	a.Scroll("id:settings-page", 600)
	a.Clear("id:large-file-min-field")
	a.Type("id:large-file-min-field", "5")
	a.WaitFor("id:large-file-min-error", wait)
	a.Screenshot("settings-cleanup-invalid")

	a.Press("id:tab-alerts")
	a.WaitFor("id:section-health", wait)
	a.Screenshot("settings-alerts")
	// 空间不足时提醒我 asks for notifications as it is turned on; refused, the switch stays on and a line over all the alerts says how to allow them.
	a.Press("role:switch 空间不足时提醒我")
	a.WaitFor("id:notify-denied", wait)
	a.Press("role:switch 高 CPU 占用时提醒我")
	a.WaitUntil(wait, func() bool { return !a.Enabled("role:adjustable 持续时间") })
	a.Advance(time.Second)
	a.Screenshot("settings-notify-denied")
	a.Press("role:switch 高 CPU 占用时提醒我")
	a.WaitUntil(wait, func() bool { return a.Enabled("role:adjustable 持续时间") })

	a.Press("id:tab-general")
	a.WaitFor("id:section-history", wait)
	a.Clear("id:retention-days-field")
	a.Type("id:retention-days-field", "30")
	a.Submit("id:retention-days-field")
	a.WaitFor("id:retention-dialog", wait)
	a.Screenshot("settings-retention-confirm")
	a.Press("id:retention-dialog >> id:confirm-cancel")
	a.WaitForGone("id:retention-dialog", wait)

	a.Press("id:tab-about")
	a.WaitFor("id:show-notices", wait)
	a.Screenshot("settings-about")

	a.Press("id:tab-general")
	a.WaitFor("id:reset", wait)
	a.Press("id:reset")
	a.WaitFor("id:reset-dialog", wait)
	a.Screenshot("settings-reset")
	a.Press("id:confirm-cancel")
	a.WaitForGone("id:reset-dialog", wait)

	// At the window's smallest size the rows keep their controls on the right and wrap their descriptions.
	a.Resize(960, 680)
	a.Press("id:tab-general")
	a.WaitFor("id:section-general", wait)
	a.Screenshot("settings-general-narrow")
	a.Press("id:tab-alerts")
	a.WaitFor("id:section-health", wait)
	a.Screenshot("settings-alerts-narrow")
	a.Press("id:tab-cleanup")
	a.WaitFor("id:exclusions-list", wait)
	a.Screenshot("settings-cleanup-narrow")
	top := windowTop(a.Find("id:tab-cleanup"))
	a.Scroll("id:settings-page", 500)
	a.Settle()
	if a.Find("id:settings-page").Offset.Y == 0 || windowTop(a.Find("id:tab-cleanup")) != top {
		t.Fatal("cleanup tabs must stay pinned above the scrolling settings")
	}
	a.Press("id:tab-tray")
	a.WaitFor("id:section-tray-app", wait)
	a.Settle()
	if off := a.Find("id:settings-page").Offset.Y; off != 0 {
		t.Fatalf("tray settings opened %v points down", off)
	}
	battery := a.Find("id:tray-battery-switch")
	if bottom := windowTop(battery) + battery.Frame.Size.Height; bottom > 680 {
		t.Fatalf("last indicator ends at %v in a 680-point window", bottom)
	}
	a.Screenshot("settings-tray-narrow")
	for _, key := range []string{"network", "gpu", "temperature", "disk", "battery"} {
		a.Press("id:tray-" + key + "-switch")
		a.Settle()
	}
	a.Press("id:tray-size-large")
	a.Press("id:tray-wide")
	a.Settle()
	a.Screenshot("settings-tray-all")

	// The same in the dark.
	a.Press("id:tab-general")
	a.WaitFor("id:appearance-dark", wait)
	a.Press("id:appearance-dark")
	for _, tab := range []string{"general", "tray", "auto", "alerts"} {
		a.Press("id:tab-" + tab)
		a.WaitFor("id:settings-tab-"+tab, wait)
		if tab == "tray" {
			a.Press("id:tray-cpu-list")
			a.WaitFor("id:tray-cpu-style-lights", wait)
		}
		a.Advance(time.Second)
		a.Screenshot("settings-dark-" + tab)
		if tab == "tray" {
			a.Key("Escape")
			a.WaitForGone("id:tray-cpu-style-lights", wait)
		}
	}
}

// TestScreensAbout shows 关于 laid out for macOS and for Windows: in a copy without an updater, with the update switches off in both appearances, a new version found with the checks on, the licences' full texts, and headless, as the platform's own updater answers on a target, an update while it downloads, ready, and after its install failed.
func TestScreensAbout(t *testing.T) {
	const wait = 10 * time.Second
	core.SetBundledThirdPartyNotices("Third-party notices\n\nNSGo\n----\n\nApache License\nVersion 2.0, January 2004\nhttp://www.apache.org/licenses/\n\nTERMS AND CONDITIONS FOR USE, REPRODUCTION, AND DISTRIBUTION\n\n1. Definitions.\n\n\"License\" shall mean the terms and conditions for use, reproduction,\nand distribution as defined by Sections 1 through 9 of this document.\n")
	defer core.SetBundledThirdPartyNotices("")
	found := []core.UpdateRelease{{Version: "0.5.0", Page: links.Release("0.5.0")}}
	for goos, system := range map[string]core.OS{"darwin": core.OSMacOS, "windows": core.OSWindows} {
		t.Run(goos, func(t *testing.T) {
			// about opens 关于 in appearance.
			about := func(t *testing.T, state core.UpdaterState, appearance string) (a *nsgotest.App, shot func(name string)) {
				svc := settingsfake.New("/Users/me/Library/Application Support/Spruce")
				d := shell.Deps{Stores: svc.Use(storefake.New(t.TempDir()).Deps()), Settings: settings.Deps{Files: &settingsfake.Files{}, GOOS: goos,
					LogsDir: "/Users/me/Library/Application Support/Spruce/logs", Diagnostics: noDiagnostics{}}}
				a = testlang.StartApp(t, shell.App(d), nsgotest.Size(1280, 820), wallNow, nsgotest.UpdaterState(state),
					nsgotest.Environment(core.Environment{OS: system, Idiom: core.IdiomDesktop}))
				a.WaitFor("id:sidebar", wait)
				a.Press("id:nav-settings")
				a.WaitFor("id:appearance-"+appearance, wait)
				a.Press("id:appearance-" + appearance)
				a.Press("id:tab-about")
				a.WaitFor("id:section-updates", wait)
				return a, func(name string) {
					a.Advance(time.Second)
					a.Screenshot("about-" + goos + "-" + name)
				}
			}

			t.Run("no updater", func(t *testing.T) {
				_, shot := about(t, core.UpdaterState{Managed: core.UpdaterDevelopment}, "dark")
				shot("no-updater")
			})
			for _, appearance := range []string{"light", "dark"} {
				t.Run(appearance, func(t *testing.T) {
					a, shot := about(t, core.UpdaterState{Managed: core.UpdaterSelf, ReadsManifest: true, Releases: found}, appearance)
					shot("updates-" + appearance)
					a.Find("id:update-offer >> text:更新到 0.5.0…")
					a.Press("role:switch 自动检查更新")
					a.Find("text:发现新版本 0.5.0")
					shot("automatic-" + appearance)
					a.Scroll("id:settings-page", 2000)
					a.Press("id:show-notices")
					a.WaitFor("id:notices-text", wait)
					shot("licences-" + appearance)
				})
				t.Run("downloading-"+appearance, func(t *testing.T) {
					if nsgotest.Target() != "" {
						t.Skip("the platform's updater answers on a target")
					}
					a, shot := about(t, core.UpdaterState{Managed: core.UpdaterSelf, ReadsManifest: true, Phase: core.UpdateDownloading, Loaded: 5_810_000, Total: 13_830_869}, appearance)
					a.WaitFor("id:update-progress >> text:42%", wait)
					shot("download-" + appearance)
				})
			}
			t.Run("install", func(t *testing.T) {
				if nsgotest.Target() != "" {
					t.Skip("the platform's updater answers on a target")
				}
				a, shot := about(t, core.UpdaterState{Managed: core.UpdaterSelf, ReadsManifest: true}, "dark")
				a.Update = func(bool) core.UpdateCheck {
					return core.UpdateCheck{App: "Spruce", Current: "0.1.0", Version: "0.5.0", URL: found[0].Page, Download: "https://example.com/spruce.dmg", Size: 1000, Releases: found}
				}
				finish := make(chan error)
				a.DownloadUpdate = func(_ context.Context, _ core.UpdateCheck, progress func(loaded, total int64)) error {
					progress(420, 1000)
					return <-finish
				}
				a.InstallPackage = func(string) error { return errors.New("not writable") }
				a.Press("id:check-updates")
				testlang.UpdateWindow(t, a).Press("id:updater.button.install")
				a.WaitFor("text:正在下载 42%", wait)
				a.WaitFor("id:update-progress >> text:42%", wait)
				shot("downloading")
				finish <- nil
				a.WaitFor("id:install-update", wait)
				failed := testlang.UpdateWindow(t, a)
				failed.WaitFor("id:updater.button.open", wait)
				failed.Press("id:updater.button.later")
				shot("ready")
				a.Press("id:install-update")
				a.WaitFor("id:open-release-page", wait)
				shot("install-failed")
			})
		})
	}
}

// noDiagnostics shows the row of 诊断信息 and exports an empty file.
type noDiagnostics struct{}

func (noDiagnostics) Bundle(context.Context, []app.DiagnosticsCrash, string) ([]byte, error) {
	return nil, nil
}

// TestScreensDiagnostics shows what an export of 诊断信息 holds before it is saved.
func TestScreensDiagnostics(t *testing.T) {
	const wait = 10 * time.Second
	svc := settingsfake.New("/Users/me/Library/Application Support/Spruce")
	d := shell.Deps{Stores: svc.Use(storefake.New(t.TempDir()).Deps()), Settings: settings.Deps{Files: &settingsfake.Files{}, GOOS: "darwin", Diagnostics: noDiagnostics{}}}
	a := testlang.StartApp(t, shell.App(d), nsgotest.Size(1280, 820), wallNow)
	a.WaitFor("id:sidebar", wait)
	a.Press("id:nav-settings")
	a.Press("id:tab-about")
	a.WaitFor("id:export-diagnostics", wait)
	a.Press("id:export-diagnostics")
	a.WaitFor("id:diagnostics-dialog", wait)
	a.Advance(time.Second)
	a.Screenshot("about-diagnostics-confirm")
}

// TestScreensWindowsSettings shows the settings that differ on Windows: closing the window quits unless Spruce stays in the notification area.
func TestScreensWindowsSettings(t *testing.T) {
	const wait = 10 * time.Second
	svc := settingsfake.New(`C:\Users\me\AppData\Local\Spruce`)
	d := shell.Deps{GOOS: "windows", Stores: svc.Use(storefake.New(t.TempDir()).Deps()), Settings: settings.Deps{Files: &settingsfake.Files{}, GOOS: "windows"}}
	a := testlang.StartApp(t, shell.App(d), nsgotest.Size(1280, 820), wallNow, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}))
	a.WaitFor("id:sidebar", wait)
	a.Press("id:nav-settings")
	a.WaitFor("text:关闭窗口后继续在通知区域运行", wait)
	a.Screenshot("settings-windows-general")
	a.Press("id:tab-tray")
	a.WaitFor("id:section-tray-app", wait)
	a.Screenshot("settings-windows-tray")
}

// TestScreensSettingsInEnglish chooses English under 语言 in the running app: the page and every tab show it at once, and at the window's smallest size too.
func TestScreensSettingsInEnglish(t *testing.T) {
	const wait = 10 * time.Second
	svc := settingsfake.New("/Users/me/Library/Application Support/Spruce")
	fakes := storefake.New(t.TempDir())
	fakes.Permission = maintenance.PermissionDenied
	d := shell.Deps{Stores: svc.Use(fakes.Deps()), Settings: settings.Deps{Files: &settingsfake.Files{}, GOOS: "darwin", Diagnostics: noDiagnostics{}}}
	a := testlang.StartApp(t, shell.App(d), nsgotest.Size(1280, 820), wallNow)
	a.WaitFor("id:sidebar", wait)
	a.Press("id:nav-settings")
	a.WaitFor("id:language >> text:语言", wait)
	a.Press("id:language-list")
	a.WaitFor("id:language-en", wait)
	a.Press("id:language-en")
	a.WaitFor("id:language >> text:Language", wait)
	a.Find("role:tab General")
	a.Find("role:switch \"Open Spruce at login\"")
	// The page shows the choice before it is stored.
	a.WaitUntil(wait, func() bool { return svc.Get().General.Language == "en" })
	a.Resize(960, 680)
	for _, tab := range []struct{ id, shows string }{
		{"general", "Check regularly in the background"}, {"tray", "Indicators"}, {"auto", "Old app caches"}, {"cleanup", "Excluded folders"},
		{"alerts", "Alert me about high CPU use"}, {"about", "Check for updates…"},
	} {
		a.Press("id:tab-" + tab.id)
		a.WaitFor("id:settings-tab-"+tab.id+" >> text:"+tab.shows, wait)
		if tab.id == "tray" {
			a.Find("role:switch Show CPU indicator")
		}
		a.Advance(time.Second)
		a.Screenshot("settings-en-" + tab.id)
	}
	a.Press("id:tab-general")
	a.Press("id:language-list")
	a.WaitFor("id:language-zh-Hans", wait)
	a.Press("id:language-zh-Hans")
	a.WaitFor("role:switch 登录时启动 Spruce", wait)
}
