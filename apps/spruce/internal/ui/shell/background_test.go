package shell

import (
	"errors"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/ui/store"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
	"spruce/apps/spruce/internal/ui/updates"
)

var onMacDesktop = nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})

func ids(a *nsgotest.App) []string {
	out := make([]string, len(a.Notifications))
	for i, n := range a.Notifications {
		out[i] = n.ID
	}
	return out
}

func TestHighCPUNotices(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	hot := func(names ...string) (list []health.Alert) {
		for _, n := range names {
			list = append(list, health.Alert{Name: n, CPUPercent: 47.6, Duration: 12 * time.Minute})
		}
		return list
	}
	var stores *store.Stores
	away := false
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		stores = storefake.Provide(cx, fakes.Deps())
		alertNotices(cx, stores.Alerts, func() bool { return away })
		return core.Text{Content: "Spruce"}
	})
	alert := func(names ...string) {
		t.Helper()
		fakes.Alert(hot(names...))
		a.WaitUntil(progressWait, func() bool {
			list := stores.Alerts.List()
			return len(list) == len(names) && (len(list) == 0 || list[len(list)-1].Name == names[len(names)-1])
		})
	}
	expect := func(when string, want int) {
		t.Helper()
		a.Settle()
		if len(a.Notifications) != want {
			t.Fatalf("%s: notifications %v, want %d", when, ids(a), want)
		}
	}

	// Without the permission nothing shows and nobody is asked; the process may still be told of later.
	away = true
	alert("Xcode")
	expect("not allowed", 0)
	if a.NotificationPermission != core.NotificationsNotAsked {
		t.Fatal("background work asked for the permission")
	}
	alert()

	a.NotificationPermission = core.NotificationsGranted
	alert("Xcode")
	expect("away", 1)
	if n := a.Notifications[0]; n.ID != "high-cpu:Xcode" || n.Title != "Xcode 占用 CPU 过高" || n.Body != "已经持续占用 48% CPU 有 12 分钟，点按查看。" {
		t.Errorf("notification %+v", n)
	}
	alert()
	alert("Xcode")
	expect("the same process again", 1)

	// The window shows what begins while it is in sight, also after it goes.
	away = false
	alert("Xcode", "node")
	away = true
	alert("node")
	expect("in sight", 1)

	a.Post(func() { stores.Alerts.Ignore("ffmpeg") })
	fakes.Alert(hot("node", "ffmpeg"))
	a.Advance(time.Second)
	expect("ignored", 1)
}

func TestUpdateNoticesWithoutTheWindow(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.Local)
	start := func(st core.UpdaterState, away bool, answer core.UpdateCheck) *nsgotest.App {
		a := testlang.Start(t, func(cx *core.Scope) core.Node {
			updates.Provide(cx)
			updateNotices(cx, func() bool { return true }, func() bool { return away })
			return core.Text{Content: "Spruce"}
		}, onMacDesktop, nsgotest.UpdaterState(st), func(a *nsgotest.App) { a.Clock.SetWallTime(now) })
		a.NotificationPermission = core.NotificationsGranted
		a.Update = func(bool) core.UpdateCheck { return answer }
		return a
	}
	old := core.UpdaterState{Managed: core.UpdaterSelf, ReadsManifest: true, AutomaticChecks: true, LastCheck: now.Add(-48 * time.Hour)}
	newer := core.UpdateCheck{App: "Spruce", Current: "0.4.0", Version: "0.5.0", Managed: core.UpdaterSelf, Releases: []core.UpdateRelease{{Version: "0.5.0"}}}

	a := start(old, true, newer)
	if len(a.UpdateChecks) != 0 {
		t.Fatal("checked before an hour passed")
	}
	a.Advance(updateLook)
	a.WaitUntil(progressWait, func() bool { return len(a.Notifications) == 1 })
	if n := a.Notifications[0]; n.ID != "update" || n.Title != "Spruce 0.5.0 可以更新了" {
		t.Errorf("notification %+v", n)
	}
	if len(a.UpdateChecks) != 1 || !a.UpdateChecks[0] || len(a.Alerts()) != 0 {
		t.Errorf("checks %v, alerts %v: want one in the background and no alert", a.UpdateChecks, a.Alerts())
	}

	off, recent := old, old
	off.AutomaticChecks = false
	recent.LastCheck = now.Add(-2 * time.Hour)
	for name, c := range map[string]struct {
		st   core.UpdaterState
		away bool
	}{"turned off": {off, true}, "checked lately": {recent, true}, "window in sight": {old, false}, "development build": {core.UpdaterState{AutomaticChecks: true, Managed: core.UpdaterDevelopment}, true}} {
		a := start(c.st, c.away, newer)
		a.Advance(updateLook)
		if len(a.UpdateChecks) != 0 {
			t.Errorf("%s: checked", name)
		}
	}

	a = start(old, true, core.UpdateCheck{Err: errors.New("offline")})
	a.Advance(updateLook)
	a.WaitUntil(progressWait, func() bool { return len(a.UpdateChecks) == 1 })
	if len(a.Notifications) != 0 || len(a.Alerts()) != 0 {
		t.Errorf("a failed check said something: %v %v", ids(a), a.Alerts())
	}
	// It is tried again an hour later, and one that was answered a day later.
	a.Update = func(bool) core.UpdateCheck {
		return core.UpdateCheck{App: "Spruce", Current: "0.4.0", Managed: core.UpdaterSelf}
	}
	a.Advance(updateLook)
	a.WaitUntil(progressWait, func() bool { return len(a.UpdateChecks) == 2 })
	a.Advance(updateLook)
	if len(a.UpdateChecks) != 2 {
		t.Errorf("%d checks, want none within a day of an answer", len(a.UpdateChecks))
	}
}

// A version the user chose to skip in the update window is not notified of.
func TestNoNoticeOfASkippedVersion(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.Local)
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		updates.Provide(cx)
		updateNotices(cx, func() bool { return true }, func() bool { return true })
		return core.Text{Content: "check", OnPress: func(core.PressEvent) { updates.Check(cx) }}
	}, onMacDesktop, nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterSelf, ReadsManifest: true, AutomaticChecks: true}), func(a *nsgotest.App) { a.Clock.SetWallTime(now) })
	a.NotificationPermission = core.NotificationsGranted
	a.Update = func(bool) core.UpdateCheck {
		return core.UpdateCheck{App: "Spruce", Current: "0.4.0", Version: "0.5.0", Download: "https://example.com/spruce-0.5.0.dmg", Size: 1000, Releases: []core.UpdateRelease{{Version: "0.5.0"}}}
	}
	a.Press("text:check")
	testlang.UpdateWindow(t, a).Press("id:updater.button.skip")
	checks := len(a.UpdateChecks)
	for range int(updateAge/updateLook) + 1 {
		a.Advance(updateLook)
	}
	a.WaitUntil(progressWait, func() bool { return len(a.UpdateChecks) > checks })
	a.Settle()
	if len(a.Notifications) != 0 {
		t.Errorf("notified of a skipped version: %v", ids(a))
	}
}
