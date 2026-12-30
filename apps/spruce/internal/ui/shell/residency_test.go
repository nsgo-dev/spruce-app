package shell_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/shell"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

// residency is a start of the shell on goos with change made to the default settings.
func residency(t *testing.T, goos string, atLogin bool, change func(*enginesettings.AppSettings)) (*nsgotest.App, *storefake.Services) {
	t.Helper()
	fakes := storefake.New(t.TempDir())
	fakes.Overview = storefake.NewOverview(app.OverviewState{Phase: app.OverviewIdle, Disk: &app.DiskState{Total: 500 << 30, Free: 120 << 30}})
	change(&fakes.Settings)
	d := shell.Deps{Stores: fakes.Deps(), GOOS: goos, TrayIcon: []byte("icon"), TrayAlertIcon: []byte("alert"),
		LaunchedAtLogin: func() (bool, bool) { return atLogin, true }}
	desktop := onMac
	if goos == "windows" {
		desktop = onWindows
	}
	a := testlang.StartApp(t, shell.App(d), nsgotest.Size(1280, 820), desktop)
	a.Advance(2 * time.Second)
	return a, fakes
}

func icon(on bool) func(*enginesettings.AppSettings) {
	return func(s *enginesettings.AppSettings) { s.Tray.App.Enabled = on }
}

func inNotificationArea(s *enginesettings.AppSettings) {
	s.General.KeepInNotificationArea, s.Tray.App.Enabled = true, true
}

func TestLoginStart(t *testing.T) {
	for _, c := range []struct {
		name, goos string
		change     func(*enginesettings.AppSettings)
		opens      bool
	}{
		{"macOS, in the menu bar", "darwin", icon(true), false},
		{"macOS, in the Dock only", "darwin", icon(false), false},
		{"macOS, closing quits", "darwin", func(s *enginesettings.AppSettings) { s.General.KeepInTray = false }, true},
		// A stored KeepInTray means nothing on Windows.
		{"Windows by default", "windows", icon(true), true},
		{"Windows, in the notification area", "windows", inNotificationArea, false},
		{"Windows, without the icon", "windows", func(s *enginesettings.AppSettings) { inNotificationArea(s); s.Tray.App.Enabled = false }, true},
	} {
		if a, _ := residency(t, c.goos, true, c.change); a.Exists("id:sidebar") != c.opens {
			t.Errorf("%s: window open is %v, want %v", c.name, !c.opens, c.opens)
		}
	}
}

func TestWindowsTrayIcon(t *testing.T) {
	a, _ := residency(t, "windows", true, inNotificationArea)
	a.WaitUntil(wait, func() bool { return len(a.Trays()) == 1 && a.Tray("index:0").Tooltip != "Spruce" })
	tray := a.Tray("index:0")
	if !tray.HasView || tray.Title != "" || tray.Tooltip != "Spruce · 可用 "+format.Bytes(120<<30) {
		t.Errorf("icon %+v", tray)
	}
	// A click opens the window, without the menu.
	a.ClickTray("index:0", core.MouseButtonLeft)
	a.WaitFor("id:sidebar", wait)
	a.ClickTray("index:0", core.MouseButtonRight)
	a.ChoosePopup("退出 Spruce")
	a.WaitUntil(wait, func() bool { return a.Quits == 1 })
}

func TestWindowsClosesUnlessTheIconIsThere(t *testing.T) {
	a, _ := residency(t, "windows", false, icon(true))
	a.WaitFor("id:sidebar", wait)
	if !a.CloseWindow() || a.Quits != 1 {
		t.Errorf("closing by default: %d quits, want 1", a.Quits)
	}

	a, _ = residency(t, "windows", false, inNotificationArea)
	a.WaitFor("id:sidebar", wait)
	a.WaitUntil(wait, func() bool { return len(a.Trays()) == 1 })
	if a.CloseWindow() || a.Quits != 0 {
		t.Fatalf("closing with the icon: the window went, %d quits", a.Quits)
	}

	a, _ = residency(t, "windows", false, inNotificationArea)
	a.WaitFor("id:sidebar", wait)
	a.WaitUntil(wait, func() bool { return len(a.Trays()) == 1 })
	// The shell could not add the icon: nothing would bring the window back.
	a.SetTrayVisible("index:0", false)
	if !a.CloseWindow() || a.Quits != 1 {
		t.Errorf("closing without a visible icon: %d quits, want 1", a.Quits)
	}
}
