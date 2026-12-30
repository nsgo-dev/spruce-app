package main

import (
	"context"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/taskresult"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/maintenance"
	"spruce/apps/spruce/internal/ui/pages/maintenance/maintenancefake"
	"spruce/apps/spruce/internal/ui/shell"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

// screensApp starts the shell on fakes and goes to page: through the sidebar for its pages, and by opening on it for a drill-down view, which has no entry there.
// wallNow sets the wall time the pages read (core.Scope.WallTime) to the real time, which the fakes' states are made relative to; the test clock itself stays manual.
func wallNow(a *nsgotest.App) { a.Clock.SetWallTime(time.Now()) }

func screensApp(t *testing.T, fakes *storefake.Services, d shell.Deps, page string) *nsgotest.App {
	t.Helper()
	d.Stores = fakes.Deps()
	r := nav.Route(page)
	if !r.InSidebar() {
		d.Start = r
	}
	a := testlang.StartApp(t, shell.App(d), nsgotest.Size(1280, 820), wallNow)
	a.WaitFor("id:sidebar", 10*time.Second)
	if r.InSidebar() {
		a.Press("id:nav-" + page)
	}
	return a
}

// TestScreensMaintenance shows the 维护 page idle, with the CPU alert, running and done, then a second run stopping and stopped with the tasks it left, for comparison with the design.
func TestScreensMaintenance(t *testing.T) {
	release, stopped := make(chan struct{}), make(chan struct{})
	runs := 0
	svc := &maintenancefake.Service{Tasks: maintenancefake.MacCatalog(),
		OnRun: func(ctx context.Context, ids []string, progress func(app.ProgressEvent)) (app.RunSummary, error) {
			runs++
			progress(app.ProgressEvent{Kind: app.ProgressStarted, TaskID: "dns", Done: 0, Total: len(ids)})
			if runs > 1 {
				<-ctx.Done()
				<-stopped
				sum := maintenancefake.Summary(
					maintenancefake.Result("dns", taskresult.Skipped, "已停止，无法确认是否执行"),
					maintenancefake.Result("quicklook", taskresult.Skipped, "维护已中断，未执行"),
					maintenancefake.Result("icons", taskresult.Skipped, "维护已中断，未执行"),
					maintenancefake.Result("launchservices", taskresult.Skipped, "维护已中断，未执行"),
				)
				sum.Interrupted = true
				return sum, nil
			}
			select {
			case <-release:
			case <-ctx.Done():
			}
			return maintenancefake.Summary(
				maintenancefake.Result("dns", taskresult.Applied, "已刷新 DNS 缓存"),
				maintenancefake.Result("quicklook", taskresult.Applied, "已刷新 QuickLook"),
				maintenancefake.Result("icons", taskresult.Applied, "已重建图标缓存"),
				maintenancefake.Result("launchservices", taskresult.Unchanged, "没有需要清理的登记"),
			), nil
		}}
	fakes := storefake.New(t.TempDir())
	a := screensApp(t, fakes, shell.Deps{Maintenance: maintenance.Deps{Maintenance: svc}}, "maintenance")
	a.WaitUntil(10*time.Second, func() bool { return len(a.Query("role:switch")) == 6 })
	a.Screenshot("maintenance-idle")

	fakes.Alert([]health.Alert{{PID: 4242, Name: "Xcode", CPUPercent: 48.3, Duration: 12 * time.Minute, Threshold: 40}})
	a.WaitFor("id:alert-banner", 10*time.Second)
	a.Screenshot("maintenance-alert")
	fakes.Alert(nil)
	a.WaitForGone("id:alert-banner", 10*time.Second)

	a.Press("id:run")
	a.WaitFor("id:run-overlay >> text:刷新 DNS 缓存 · 已完成 0/4", 10*time.Second)
	a.Screenshot("maintenance-running")

	close(release)
	a.WaitFor("id:done", 10*time.Second)
	a.Screenshot("maintenance-done")
	a.Press("id:done-close")
	a.WaitForGone("id:done", 10*time.Second)

	a.Press("id:run")
	a.WaitFor("id:run-overlay >> text:刷新 DNS 缓存 · 已完成 0/4", 10*time.Second)
	a.Press("id:run-overlay >> id:overlay-cancel")
	a.WaitFor("id:run-overlay >> text:正在停止…", 10*time.Second)
	a.Screenshot("maintenance-stopping")
	close(stopped)
	a.WaitFor("id:done >> id:rerun", 10*time.Second)
	a.Screenshot("maintenance-stopped")
	a.Press("id:done-close")
	a.WaitForGone("id:done", 10*time.Second)
}

// TestMaintenanceFitsLongTexts shows 维护 and the card at the end of a run in the smallest window with texts longer than any language's (en-XA): the messages keep room to be read beside long titles.
func TestMaintenanceFitsLongTexts(t *testing.T) {
	const wait = 10 * time.Second
	svc := &maintenancefake.Service{Tasks: maintenancefake.MacCatalog(),
		OnRun: func(context.Context, []string, func(app.ProgressEvent)) (app.RunSummary, error) {
			sum := maintenancefake.Summary(
				maintenancefake.Result("dns", taskresult.Unavailable, "This version of macOS doesn't have the tool this task runs"),
				maintenancefake.Result("icons", taskresult.Skipped, "Maintenance was interrupted, so this task wasn't run"),
			)
			sum.Interrupted = true
			return sum, nil
		}}
	for i := range svc.Tasks {
		svc.Tasks[i].Title = msg.Raw("Rebuild the records of what opens each kind of file")
	}
	fakes := storefake.New(t.TempDir())
	a := testlang.StartApp(t, shell.App(shell.Deps{Maintenance: maintenance.Deps{Maintenance: svc}, Stores: fakes.Deps()}), nsgotest.Locale("en-XA"), nsgotest.Size(960, 680), wallNow)
	a.WaitFor("id:sidebar", wait)
	a.Press("id:nav-maintenance")
	a.WaitUntil(wait, func() bool { return len(a.Query("role:switch")) == len(svc.Tasks) })
	fits(t, a, "id:task-grid")
	a.Press("id:run")
	a.WaitFor("id:done", wait)
	// A text squeezed to nothing is not found at all.
	a.Find("id:task-dns-message")
	a.Find("id:task-icons-message")
	fits(t, a, "id:done")
}
