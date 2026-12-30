package shell_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/updater"

	"spruce/apps/spruce/internal/engine/schedule"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/history"
	"spruce/apps/spruce/internal/ui/pages/history/historyfake"
	"spruce/apps/spruce/internal/ui/pages/maintenance/maintenancefake"
	"spruce/apps/spruce/internal/ui/shell"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

// quitApp is the shell on a desktop with the gate its cleans go through.
type quitApp struct {
	*nsgotest.App
	activity *schedule.Activity
	// scope is the app's own.
	scope *core.Scope
	// elsewhere is what Deps.CleanElsewhere answers.
	elsewhere atomic.Bool
}

// startQuit starts the shell as opts say, closing its window ending the app.
func startQuit(t *testing.T, opts ...nsgotest.Option) *quitApp {
	t.Helper()
	fakes := storefake.New(t.TempDir())
	fakes.Settings.General.KeepInTray = false
	q := &quitApp{activity: schedule.NewActivity(nil)}
	d := shell.Deps{Stores: fakes.Deps(), Start: nav.History, Activity: q.activity, CleanElsewhere: q.elsewhere.Load,
		History: history.Deps{Catalog: historyfake.Catalog(maintenancefake.MacCatalog())}}
	q.App = testlang.StartApp(t, func(app *core.Scope) {
		q.scope = app
		shell.App(d)(app)
	}, append([]nsgotest.Option{nsgotest.Size(1280, 820)}, opts...)...)
	q.WaitFor("id:sidebar", wait)
	return q
}

// clean starts a run and returns what ends it, with the context the run ends by.
func (q *quitApp) clean(t *testing.T) (ctx context.Context, end func()) {
	t.Helper()
	ctx, end, err := q.activity.BeginClean(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(end)
	return ctx, end
}

// quits fails the test unless the app was let quit n times, r of them to start again.
func (q *quitApp) quits(t *testing.T, when string, n, r int) {
	t.Helper()
	if q.Quits != n || q.Restarts != r {
		t.Fatalf("%s: %d quits, %d restarts; want %d and %d", when, q.Quits, q.Restarts, n, r)
	}
}

// stopped fails the test unless run is told to stop: schedule.Activity passes a shutdown on to its runs on a goroutine of its own.
func stopped(t *testing.T, run context.Context) {
	t.Helper()
	select {
	case <-run.Done():
	case <-time.After(wait):
		t.Fatal("the run goes on")
	}
}

func TestQuitWithNothingRunning(t *testing.T) {
	for _, forced := range []bool{false, true} {
		q := startQuit(t, onMac)
		q.RequestQuit(forced)
		q.quits(t, "idle", 1, 0)
		if q.Exists("id:quit-confirm") {
			t.Error("asked with nothing running")
		}
	}
}

// Logout ends Spruce at once, whether or not it is asking.
func TestForcedQuitNeverAsks(t *testing.T) {
	q := startQuit(t, onMac)
	q.clean(t)
	q.RequestQuit(true)
	q.quits(t, "logout during a clean", 1, 0)
	if q.Exists("id:quit-confirm") {
		t.Error("logout asked")
	}

	q = startQuit(t, onMac)
	q.clean(t)
	q.RequestQuit(false)
	q.WaitFor("id:quit-confirm", wait)
	q.RequestQuit(true)
	q.quits(t, "logout under the question", 1, 0)
}

// The Dock's 退出, which goes past the menu, asks as 退出 Spruce does; 继续清理 and Escape keep Spruce, and a later request asks again.
func TestKeepingTheCleanKeepsSpruce(t *testing.T) {
	q := startQuit(t, onMac)
	run, _ := q.clean(t)
	for _, keep := range []func(){func() { q.Press("id:confirm-cancel") }, func() { q.Key("escape") }} {
		q.RequestQuit(false)
		q.WaitFor("id:quit-confirm", wait)
		keep()
		q.WaitForGone("id:quit-confirm", wait)
		q.Advance(2 * time.Second)
		q.quits(t, "kept", 0, 0)
	}
	if run.Err() != nil {
		t.Error("the run was stopped")
	}
}

// 停止并退出 stops the run and quits only once it has ended: a restart into an update would otherwise have the setup end it half way.
func TestStoppingWaitsForTheRun(t *testing.T) {
	q := startQuit(t, onMac)
	run, end := q.clean(t)
	q.RequestQuit(false)
	q.WaitFor("id:quit-confirm", wait)
	q.Press("id:confirm-ok")
	stopped(t, run)
	q.WaitFor("id:quit-confirm >> text:正在停止，当前项目完成后退出…", wait)
	if q.Exists("id:confirm-ok") || q.Exists("id:confirm-cancel") {
		t.Error("the question still has its buttons")
	}
	q.Key("escape")
	q.Advance(20 * time.Second)
	q.quits(t, "while the run ends", 0, 0)
	if !q.Exists("id:quit-confirm") {
		t.Error("Escape closed it")
	}
	end()
	q.Advance(time.Second)
	q.quits(t, "after the run", 1, 0)
}

// A run that ends before the question is answered leaves nothing to ask about: Spruce quits, as asked.
func TestRunEndingUnderTheQuestionQuits(t *testing.T) {
	q := startQuit(t, onMac)
	_, end := q.clean(t)
	q.RequestQuit(false)
	q.WaitFor("id:quit-confirm", wait)
	q.Advance(2 * time.Second)
	q.quits(t, "during the clean", 0, 0)
	end()
	q.Advance(time.Second)
	q.WaitForGone("id:quit-confirm", wait)
	q.quits(t, "after the clean", 1, 0)
}

// A second request while the first waits brings no second question, and one answer settles both.
func TestTwoRequestsAskOnce(t *testing.T) {
	q := startQuit(t, onMac)
	q.clean(t)
	q.RequestQuit(false)
	q.WaitFor("id:quit-confirm", wait)
	q.RequestQuit(false)
	q.ChooseMenu("Spruce", "退出 Spruce")
	if n := len(q.Query("id:quit-confirm")); n != 1 {
		t.Errorf("%d questions", n)
	}
	q.Press("id:confirm-cancel")
	q.WaitForGone("id:quit-confirm", wait)
	q.Advance(2 * time.Second)
	q.quits(t, "kept", 0, 0)
	if q.Exists("id:quit-confirm") {
		t.Error("asked again")
	}
}

// Closing the window when that ends the app asks once too, and the answer closes the window or keeps it.
func TestClosingTheWindowDuringARunAsksOnce(t *testing.T) {
	q := startQuit(t, onWindows)
	_, end := q.clean(t)
	if q.CloseWindow() {
		t.Fatal("the window closed without asking")
	}
	q.WaitFor("id:quit-confirm", wait)
	if q.CloseWindow() {
		t.Fatal("a second close went past the question")
	}
	q.Press("id:confirm-cancel")
	q.WaitForGone("id:quit-confirm", wait)
	q.Advance(2 * time.Second)
	if q.Exists("id:quit-confirm") {
		t.Fatal("asked twice")
	}
	q.Find("id:sidebar")

	q.CloseWindow()
	q.WaitFor("id:quit-confirm", wait)
	q.Press("id:confirm-ok")
	end()
	q.Advance(time.Second)
	if q.Exists("id:sidebar") {
		t.Error("the window stays after 停止并退出")
	}

	if q = startQuit(t, onWindows); !q.CloseWindow() {
		t.Error("the window stays with nothing running")
	}
}

func TestRestartWaitsForTheRun(t *testing.T) {
	q := startQuit(t, onWindows)
	_, end := q.clean(t)
	q.scope.Post(func() { desktop.RequestRestart(q.scope) })
	q.WaitFor("id:quit-confirm", wait)
	q.Press("id:confirm-ok")
	q.Advance(20 * time.Second)
	q.quits(t, "while the run ends", 0, 0)
	end()
	q.Advance(time.Second)
	q.quits(t, "after the run", 1, 1)
}

// downloaded has the app find and download version 0.5.0 and waits until it is ready to install.
func (q *quitApp) downloaded(t *testing.T) {
	t.Helper()
	q.Update = func(bool) core.UpdateCheck {
		return core.UpdateCheck{App: "Spruce", Current: "0.4.0", Version: "0.5.0", URL: "https://example.com/0.5.0", Download: "https://example.com/spruce-0.5.0-windows-x64-setup.exe", Size: 1000}
	}
	var ready atomic.Bool
	q.scope.Post(func() {
		updater.Find(q.scope, false, func(u updater.Update) {
			updater.Download(q.scope, u, func(err error) {
				if err != nil {
					t.Error(err)
				}
				ready.Store(true)
			})
		})
	})
	q.WaitUntil(wait, ready.Load)
}

// The setup of an update ends a clean of the command line, so the restart into it waits; 稍后再说 keeps Spruce, and the setup, which then runs at the next quit, waits again.
func TestUpdateWaitsForTheCommandLine(t *testing.T) {
	q := startQuit(t, onWindows, nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterSelf}))
	q.elsewhere.Store(true)
	q.downloaded(t)
	q.scope.Post(func() { updater.Install(q.scope, nil) })
	q.WaitFor("id:quit-elsewhere >> text:命令行里的清理还在进行，完成后会自动更新。", wait)
	q.Advance(time.Minute)
	q.quits(t, "while the command line cleans", 0, 0)
	q.Press("id:quit-later")
	q.WaitForGone("id:quit-elsewhere", wait)
	q.elsewhere.Store(false)
	q.Advance(time.Minute)
	q.quits(t, "after 稍后再说", 0, 0)

	q.elsewhere.Store(true)
	q.RequestQuit(false)
	q.WaitFor("id:quit-elsewhere", wait)
	q.elsewhere.Store(false)
	q.Advance(time.Second)
	q.quits(t, "once the lock is free", 1, 0)
}

// An update downloaded on its own installs after the quit is approved, so a quit waits for the command line before that.
func TestUpdateInstalledOnQuitWaitsForTheCommandLine(t *testing.T) {
	q := startQuit(t, onWindows, nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterSelf}))
	q.elsewhere.Store(true)
	q.downloaded(t)
	q.scope.Post(func() { updater.InstallOnQuit(q.scope) })
	q.RequestQuit(false)
	q.WaitFor("id:quit-elsewhere", wait)
	if len(q.Installs) != 0 {
		t.Fatalf("installed %v under a clean of the command line", q.Installs)
	}
	q.elsewhere.Store(false)
	q.Advance(time.Second)
	q.WaitUntil(wait, func() bool { return q.Quits == 1 })
	if len(q.Installs) != 1 {
		t.Errorf("installs %v", q.Installs)
	}
}

// Without an update nothing ends the command line, so a quit leaves it alone.
func TestQuitWithoutAnUpdateIgnoresTheCommandLine(t *testing.T) {
	q := startQuit(t, onWindows)
	q.elsewhere.Store(true)
	q.RequestQuit(false)
	q.quits(t, "without an update", 1, 0)
}

// A run whose current item never returns, as a move on a stalled network volume, must not keep Spruce from quitting for good.
func TestStoppingARunThatHangsQuitsAnyway(t *testing.T) {
	q := startQuit(t, onMac)
	run, _ := q.clean(t)
	q.RequestQuit(false)
	q.WaitFor("id:quit-confirm", wait)
	q.Press("id:confirm-ok")
	stopped(t, run)
	q.Advance(29 * time.Second)
	q.quits(t, "before the limit", 0, 0)
	q.Advance(2 * time.Second)
	q.quits(t, "past the limit", 1, 0)
}
