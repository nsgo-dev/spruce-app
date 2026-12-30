package shell

import (
	"context"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/updater"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/ui/pages/uninstall"
	"spruce/apps/spruce/internal/ui/store"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

const progressWait = 5 * time.Second

func startProgress(t *testing.T, opts ...nsgotest.Option) (*nsgotest.App, *storefake.Overview, *store.Stores, *core.Scope) {
	t.Helper()
	fakes := storefake.New(t.TempDir())
	ov := storefake.NewOverview(app.OverviewState{Phase: app.OverviewIdle})
	fakes.Overview = ov
	var stores *store.Stores
	var scope *core.Scope
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		scope, stores = cx, storefake.Provide(cx, fakes.Deps())
		uninstall.Provide(cx, uninstall.Deps{})
		taskProgress(cx, stores.Overview)
		return core.Text{Content: "Spruce"}
	}, opts...)
	return a, ov, stores, scope
}

func shows(a *nsgotest.App, want core.TaskProgress) func() bool {
	return func() bool { return a.TaskProgress == want }
}

var (
	noProgress    = core.TaskProgress{}
	indeterminate = core.TaskProgress{State: core.TaskProgressIndeterminate}
)

func TestTaskProgressFollowsOnlyTheUsersCheck(t *testing.T) {
	a, ov, stores, _ := startProgress(t)
	ov.Set(app.OverviewState{Phase: app.OverviewChecking})
	a.WaitUntil(progressWait, func() bool { return stores.Overview.State().Phase == app.OverviewChecking })
	if a.TaskProgress != noProgress {
		t.Errorf("a scheduled check shows %+v", a.TaskProgress)
	}
	ov.Set(app.OverviewState{Phase: app.OverviewChecking, Foreground: true})
	a.WaitUntil(progressWait, shows(a, indeterminate))
	ov.Set(app.OverviewState{Phase: app.OverviewIdle, Error: msg.Raw("无法读取磁盘")})
	a.WaitUntil(progressWait, shows(a, noProgress))
	// The automatic rules clean without the store.
	ov.Set(app.OverviewState{Phase: app.OverviewCleaning})
	a.WaitUntil(progressWait, func() bool { return stores.Overview.State().Phase == app.OverviewCleaning })
	if a.TaskProgress != noProgress {
		t.Errorf("the automatic rules show %+v", a.TaskProgress)
	}
}

func TestTaskProgressFollowsAClean(t *testing.T) {
	a, ov, stores, scope := startProgress(t)
	step, end := make(chan cleanup.Progress), make(chan struct{})
	ov.OnClean = func(ctx context.Context, _ cleanup.CleanRequest, _ app.CleanOrigin, progress func(cleanup.Progress)) (app.OverviewOutcome, error) {
		for {
			select {
			case p := <-step:
				progress(p)
			case <-end:
				return app.OverviewOutcome{}, nil
			case <-ctx.Done():
				return app.OverviewOutcome{}, ctx.Err()
			}
		}
	}
	clean := func() {
		a.Post(func() { stores.Overview.Clean(scope, cleanup.CleanRequest{}, app.CleanOrigin{}, nil, nil, nil) })
	}
	clean()
	a.WaitUntil(progressWait, shows(a, indeterminate))
	step <- cleanup.Progress{Done: 1, Total: 4}
	a.WaitUntil(progressWait, shows(a, core.TaskProgress{State: core.TaskProgressNormal, Value: 0.25}))
	end <- struct{}{}
	a.WaitUntil(progressWait, shows(a, noProgress))

	clean()
	a.WaitUntil(progressWait, shows(a, indeterminate))
	a.Post(stores.Overview.StopClean)
	a.WaitUntil(progressWait, shows(a, noProgress))
}

func TestTaskProgressLeavesAnUpdateAlone(t *testing.T) {
	a, ov, stores, _ := startProgress(t, nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterSelf, Phase: updater.PhaseDownloading}))
	ov.Set(app.OverviewState{Phase: app.OverviewChecking, Foreground: true})
	a.WaitUntil(progressWait, func() bool { return stores.Overview.State().Phase == app.OverviewChecking })
	if a.TaskProgress != noProgress {
		t.Errorf("a check shows %+v over the update's download", a.TaskProgress)
	}
}
