package updates_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/updater"

	"spruce/apps/spruce/internal/ui/links"
	"spruce/apps/spruce/internal/ui/testlang"
	"spruce/apps/spruce/internal/ui/updates"
)

const wait = 5 * time.Second

var selfManaged = core.UpdaterState{Managed: core.UpdaterSelf, ReadsManifest: true}

func newer(bool) core.UpdateCheck {
	return core.UpdateCheck{App: "Spruce", Current: "0.4.0", Version: "0.5.0", URL: links.Release("0.5.0"), Download: "https://example.com/spruce-0.5.0.dmg", Size: 1000,
		Releases: []core.UpdateRelease{{Version: "0.5.0", Page: links.Release("0.5.0"), Notes: []core.UpdateNotes{{Text: "- Faster"}}}}}
}

func upToDate(bool) core.UpdateCheck { return core.UpdateCheck{App: "Spruce", Current: "0.4.0"} }

// app is a page with a button per press function, which goes while shown is false; the app outlives it.
type app struct {
	*nsgotest.App
	status   updater.State
	busy     bool
	checking bool
}

func start(t *testing.T, state core.UpdaterState, press map[string]func(cx *core.Scope, shown *core.Signal[bool])) *app {
	t.Helper()
	a := &app{}
	a.App = testlang.Start(t, func(cx *core.Scope) core.Node {
		updates.Provide(cx)
		cx.Effect(func() { a.status = updater.Status(cx) })
		cx.Effect(func() { a.busy, a.checking = updates.Busy(cx), updates.Checking(cx) })
		shown := core.NewSignal(cx, true)
		return core.Show{When: shown.Get, Then: func(cx *core.Scope) core.Node {
			var buttons []core.Node
			for label, fn := range press {
				buttons = append(buttons, core.Text{Content: label, OnPress: func(core.PressEvent) { fn(cx, shown) }})
			}
			return core.View{Children: buttons}
		}}
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.UpdaterState(state))
	a.Update = upToDate
	return a
}

func check(cx *core.Scope, _ *core.Signal[bool]) { updates.Check(cx) }

// answers is how many update windows there are, in which NSGo says what a check found.
func (a *app) answers() (n int) {
	for _, s := range a.Surfaces() {
		if s.Exists("id:updater.window") {
			n++
		}
	}
	return n
}

type presses = map[string]func(cx *core.Scope, shown *core.Signal[bool])

// A copy that cannot find its updates itself opens the download page, and says so when the browser does not open.
func TestCheckOpensTheDownloadPageWithoutAnUpdater(t *testing.T) {
	for name, managed := range map[string]core.UpdaterManaged{"development": core.UpdaterDevelopment, "no key": core.UpdaterChannel, "none": core.UpdaterUnavailable} {
		t.Run(name, func(t *testing.T) {
			a := start(t, core.UpdaterState{Managed: managed}, presses{"check": check})
			a.Press("text:check")
			if len(a.OpenedURLs) != 1 || a.OpenedURLs[0] != links.LatestRelease || len(a.UpdateChecks) != 0 || len(a.Alerts()) != 0 {
				t.Fatalf("opened %q, checks %v, alerts %+v", a.OpenedURLs, a.UpdateChecks, a.Alerts())
			}
			a.OpenURL = func(string) bool { return false }
			a.Press("text:check")
			if got := a.Alerts(); len(got) != 1 || got[0].Title != "无法打开浏览器" {
				t.Fatalf("alerts %+v", got)
			}
		})
	}
}

// A check the user asks for runs with automatic checks off, in a copy that installs its updates and in one that opens their page, and NSGo says what it found.
func TestCheckWithAutomaticChecksOff(t *testing.T) {
	for name, state := range map[string]core.UpdaterState{"self": selfManaged, "page": {Managed: core.UpdaterPage, ReadsManifest: true}} {
		t.Run(name, func(t *testing.T) {
			a := start(t, state, presses{"check": check})
			if len(a.UpdateChecks) != 0 || a.status.AutomaticChecks {
				t.Fatalf("checks %v, automatic %v before the user asked", a.UpdateChecks, a.status.AutomaticChecks)
			}
			a.Press("text:check")
			if len(a.UpdateChecks) != 1 || a.UpdateChecks[0] || a.answers() != 1 || len(a.OpenedURLs) != 0 {
				t.Fatalf("checks %v, %d windows, opened %q", a.UpdateChecks, a.answers(), a.OpenedURLs)
			}
			if a.status.AutomaticChecks || a.busy {
				t.Errorf("after the check: automatic %v, busy %v", a.status.AutomaticChecks, a.busy)
			}
		})
	}
}

// Two clicks before the first check answers bring one check and one window, and the next click after it checks again.
func TestSecondClickWaitsForTheFirstCheck(t *testing.T) {
	a := start(t, selfManaged, presses{"check": check, "twice": func(cx *core.Scope, _ *core.Signal[bool]) { updates.Check(cx); updates.Check(cx) }})
	a.Press("text:twice")
	if len(a.UpdateChecks) != 1 || a.answers() != 1 {
		t.Fatalf("checks %v, %d windows", a.UpdateChecks, a.answers())
	}
	testlang.UpdateWindow(t, a.App).Press("id:updater.button.ok")
	a.Advance(time.Second)
	a.Press("text:check")
	if len(a.UpdateChecks) != 2 || a.checking {
		t.Fatalf("checks %v, checking %v", a.UpdateChecks, a.checking)
	}
}

// A check is under way until its answer, however long that takes, and one asked for meanwhile waits for it.
func TestCheckLastsUntilItsAnswer(t *testing.T) {
	for name, answer := range map[string]core.UpdateCheck{"newest": upToDate(false), "failed": {Err: errors.New("offline")}, "shown by the platform": {Shown: true}} {
		t.Run(name, func(t *testing.T) {
			a := start(t, selfManaged, presses{"check": check})
			a.HoldUpdates = true
			a.Press("text:check")
			a.Advance(time.Minute)
			a.Press("text:check")
			if len(a.UpdateChecks) != 1 || !a.checking || !a.busy {
				t.Fatalf("checks %v, checking %v, busy %v before the answer", a.UpdateChecks, a.checking, a.busy)
			}
			a.AnswerUpdate(answer)
			if a.checking || a.busy {
				t.Fatalf("checking %v, busy %v after the answer", a.checking, a.busy)
			}
		})
	}
}

// A check that runs by itself does not keep the user from asking, who hears what is found.
func TestCheckDuringABackgroundCheck(t *testing.T) {
	a := start(t, selfManaged, presses{"check": check, "quiet": func(cx *core.Scope, _ *core.Signal[bool]) { updater.CheckInBackground(cx) }})
	a.HoldUpdates = true
	a.Press("text:quiet")
	if !a.status.Checking || a.checking || a.busy {
		t.Fatalf("NSGo checks %v, checking %v, busy %v", a.status.Checking, a.checking, a.busy)
	}
	a.Press("text:check")
	if !a.checking || !a.busy {
		t.Fatalf("checking %v, busy %v once the user asked", a.checking, a.busy)
	}
	for range a.UpdateChecks {
		a.AnswerUpdate(upToDate(false))
	}
	if a.checking || a.busy || a.answers() != 1 {
		t.Fatalf("checking %v, busy %v, %d windows after the answers", a.checking, a.busy, a.answers())
	}
}

// Leaving the page while the check runs still brings the new version, with its notes.
func TestResultShowsAfterThePageWent(t *testing.T) {
	a := start(t, selfManaged, presses{"leave": func(cx *core.Scope, shown *core.Signal[bool]) { updates.Check(cx); shown.Set(false) }})
	a.Update = newer
	a.Press("text:leave")
	if a.Exists("text:leave") {
		t.Fatal("the page is still there")
	}
	if a.answers() != 1 || a.status.Available.Version != "0.5.0" {
		t.Fatalf("%d windows, available %q", a.answers(), a.status.Available.Version)
	}
	offer := testlang.UpdateWindow(t, a.App)
	offer.WaitFor("id:updater.button.install", wait)
	offer.WaitFor("text:更新说明", wait)
}

// While an update downloads Check does nothing.
func TestCheckDuringADownload(t *testing.T) {
	a := start(t, selfManaged, presses{"check": check})
	a.Update = newer
	finish := make(chan error)
	a.DownloadUpdate = func(_ context.Context, _ core.UpdateCheck, progress func(loaded, total int64)) error {
		progress(420, 1000)
		return <-finish
	}
	a.Press("text:check")
	testlang.UpdateWindow(t, a.App).Press("id:updater.button.install")
	a.WaitUntil(wait, func() bool { return a.status.Loaded == 420 })
	a.Press("text:check")
	if !a.busy || a.checking || len(a.UpdateChecks) != 1 {
		t.Fatalf("busy %v, checking %v, checks %v", a.busy, a.checking, a.UpdateChecks)
	}
	finish <- context.Canceled
	a.WaitUntil(wait, func() bool { return !a.busy })
}

// A reset leaves what a new installation has: checking by itself, and downloading nothing by itself.
func TestResetRestoresBothSwitches(t *testing.T) {
	a := start(t, selfManaged, presses{
		"change": func(cx *core.Scope, _ *core.Signal[bool]) {
			updater.SetAutomaticChecks(cx, false)
			updater.SetAutomaticDownloads(cx, true)
		},
		"reset": func(cx *core.Scope, _ *core.Signal[bool]) { updates.Reset(cx) },
	})
	a.Press("text:change")
	if a.status.AutomaticChecks || !a.status.AutomaticDownloads {
		t.Fatalf("status %+v", a.status)
	}
	a.Press("text:reset")
	if !a.status.AutomaticChecks || a.status.AutomaticDownloads {
		t.Fatalf("status %+v after the reset", a.status)
	}
}

func TestReleasePage(t *testing.T) {
	if got := updates.ReleasePage("0.5.0"); got != links.Release("0.5.0") {
		t.Errorf("0.5.0: %q", got)
	}
	if got := updates.ReleasePage(""); got != links.LatestRelease {
		t.Errorf("no version: %q", got)
	}
}
