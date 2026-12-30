package maintenance_test

import (
	"context"
	"testing"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/taskresult"
	"spruce/apps/spruce/internal/ui/pages/maintenance/maintenancefake"
)

// The page in English, idle, running, stopping and done.
func TestPageInEnglish(t *testing.T) {
	stopped := make(chan struct{})
	svc := &maintenancefake.Service{Tasks: maintenancefake.MacCatalog(),
		OnRun: func(ctx context.Context, ids []string, progress func(app.ProgressEvent)) (app.RunSummary, error) {
			progress(app.ProgressEvent{Kind: app.ProgressStarted, TaskID: "dns", Done: 0, Total: len(ids)})
			<-ctx.Done()
			<-stopped
			sum := maintenancefake.Summary(maintenancefake.Result("dns", taskresult.Applied, "Flushed the DNS cache"), maintenancefake.Result("icons", taskresult.Skipped, "Not run"))
			sum.Interrupted = true
			return sum, nil
		}}
	p := startIn(t, "en", svc, newFakes(t))
	p.Find("text:4 tasks")
	p.Find("text:About 1 min")
	p.Press("id:run")
	p.waitTicking("id:run-overlay >> text:刷新 DNS 缓存 · 0 of 4 done")
	p.Find("id:run-overlay >> text:Maintaining the system…")
	p.Find("id:run-overlay >> text:4 tasks. Your documents and photos aren't touched")
	p.Find("id:run-overlay >> text:Some tasks need administrator rights. Confirm in the authorization window the system shows")
	p.Press("id:run-overlay >> id:overlay-cancel")
	p.WaitFor("id:run-overlay >> text:Stopping…", wait)
	close(stopped)
	p.WaitFor("id:done", wait)
	p.Find("id:done >> text:Maintenance interrupted")
	p.Find("id:done >> text:1 task")
	p.Find("id:done >> text:Maintenance was stopped partway. The tasks that didn't run make no changes to the system")
	p.Find("id:done >> text:Run unfinished tasks again")
	if got := p.doneTasks(); len(got) != 2 || got[0] != "重建图标缓存|Skipped|Not run" || got[1] != "刷新 DNS 缓存|Done|Flushed the DNS cache" {
		t.Errorf("tasks %q", got)
	}
}

// Another language while the page shows changes its texts and keeps what the user chose.
func TestLanguageChange(t *testing.T) {
	p := start(t, &maintenancefake.Service{Tasks: maintenancefake.MacCatalog()}, newFakes(t))
	p.Press("role:switch 刷新 DNS 缓存")
	p.Find("text:3 项")
	p.Post(func() { p.cx.SetLocale("en") })
	p.WaitFor("text:3 tasks", wait)
	p.Find("text:Estimated time")
	if p.checked("刷新 DNS 缓存") {
		t.Error("the change of language turned a task back on")
	}
	p.Press("role:switch 刷新 DNS 缓存")
	p.Find("text:4 tasks")
	p.Post(func() { p.cx.SetLocale("zh-Hans") })
	p.WaitFor("text:4 项", wait)
}
