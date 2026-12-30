package updates_test

import (
	"context"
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

// unanswered leaves a check under way for as long as a test looks at it: NSGo records no last check for an answer the platform shows itself.
func unanswered(bool) core.UpdateCheck { return core.UpdateCheck{Shown: true} }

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
			if len(a.UpdateChecks) != 1 || a.UpdateChecks[0] || len(a.Alerts()) != 1 || len(a.OpenedURLs) != 0 {
				t.Fatalf("checks %v, alerts %+v, opened %q", a.UpdateChecks, a.Alerts(), a.OpenedURLs)
			}
			if a.status.AutomaticChecks || a.busy {
				t.Errorf("after the check: automatic %v, busy %v", a.status.AutomaticChecks, a.busy)
			}
		})
	}
}

// Two clicks before the first check answers bring one check and one alert, and the next click after it checks again.
func TestSecondClickWaitsForTheFirstCheck(t *testing.T) {
	a := start(t, selfManaged, presses{"check": check, "twice": func(cx *core.Scope, _ *core.Signal[bool]) { updates.Check(cx); updates.Check(cx) }})
	a.Press("text:twice")
	if len(a.UpdateChecks) != 1 || len(a.Alerts()) != 1 {
		t.Fatalf("checks %v, alerts %+v", a.UpdateChecks, a.Alerts())
	}
	a.Answer(0)
	a.Advance(time.Second)
	a.Press("text:check")
	if len(a.UpdateChecks) != 2 || a.checking {
		t.Fatalf("checks %v, checking %v", a.UpdateChecks, a.checking)
	}
}

// A check whose answer never shows holds later ones only as long as NSGo lets a check run.
func TestCheckEndsWithNSGosLimit(t *testing.T) {
	a := start(t, selfManaged, presses{"check": check})
	a.Update = unanswered
	a.Press("text:check")
	a.Press("text:check")
	if len(a.UpdateChecks) != 1 || !a.checking || !a.busy {
		t.Fatalf("checks %v, checking %v, busy %v", a.UpdateChecks, a.checking, a.busy)
	}
	a.Advance(29 * time.Second)
	if !a.checking {
		t.Fatal("the check ended before NSGo's limit")
	}
	a.Advance(time.Second)
	if a.checking || a.busy {
		t.Fatalf("checking %v, busy %v after the limit", a.checking, a.busy)
	}
	a.Update = upToDate
	a.Press("text:check")
	if len(a.UpdateChecks) != 2 || len(a.Alerts()) != 1 {
		t.Fatalf("checks %v, alerts %+v", a.UpdateChecks, a.Alerts())
	}
}

// The timer of a check that was answered does not end a later one.
func TestAnsweredCheckLeavesNoTimer(t *testing.T) {
	a := start(t, selfManaged, presses{"check": check})
	a.Press("text:check")
	a.Answer(0)
	a.Advance(20 * time.Second)
	a.Update = unanswered
	a.Press("text:check")
	a.Advance(15 * time.Second)
	if !a.checking {
		t.Fatal("the first check's timer ended the second check")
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
	got := a.Alerts()
	if len(got) != 1 || len(got[0].Actions) != 2 || a.status.Available.Version != "0.5.0" {
		t.Fatalf("alerts %+v, available %q", got, a.status.Available.Version)
	}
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
	a.Answer(0)
	a.WaitUntil(wait, func() bool { return a.status.Loaded == 420 })
	a.Press("text:check")
	if !a.busy || a.checking || len(a.UpdateChecks) != 1 {
		t.Fatalf("busy %v, checking %v, checks %v", a.busy, a.checking, a.UpdateChecks)
	}
	finish <- context.Canceled
	a.WaitUntil(wait, func() bool { return !a.busy })
}

func TestResetTurnsBothSwitchesOff(t *testing.T) {
	a := start(t, selfManaged, presses{
		"on": func(cx *core.Scope, _ *core.Signal[bool]) {
			updater.SetAutomaticChecks(cx, true)
			updater.SetAutomaticDownloads(cx, true)
		},
		"reset": func(cx *core.Scope, _ *core.Signal[bool]) { updates.Reset(cx) },
	})
	a.Press("text:on")
	if !a.status.AutomaticChecks || !a.status.AutomaticDownloads {
		t.Fatalf("status %+v", a.status)
	}
	a.Press("text:reset")
	if a.status.AutomaticChecks || a.status.AutomaticDownloads {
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
