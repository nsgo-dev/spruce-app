package maintenance_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/engine/history"
	enginemaint "spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/engine/taskresult"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/maintenance"
	"spruce/apps/spruce/internal/ui/pages/maintenance/maintenancefake"
	"spruce/apps/spruce/internal/ui/store"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

const wait = 5 * time.Second

type page struct {
	*nsgotest.App
	cx     *core.Scope
	svc    *maintenancefake.Service
	fakes  *storefake.Services
	stores *store.Stores
	shown  *core.Signal[bool]
	nav    *nav.Navigator
}

func start(t *testing.T, svc *maintenancefake.Service, fakes *storefake.Services) *page {
	t.Helper()
	return startIn(t, "zh-Hans", svc, fakes)
}

// startIn is start in lang.
func startIn(t *testing.T, lang string, svc *maintenancefake.Service, fakes *storefake.Services) *page {
	t.Helper()
	p := &page{svc: svc, fakes: fakes}
	p.App = testlang.Start(t, func(cx *core.Scope) core.Node {
		p.cx = cx
		p.nav = nav.NewNavigator(cx, nav.Maintenance)
		nav.Key.Provide(cx, p.nav)
		p.stores = storefake.Provide(cx, fakes.Deps())
		maintenance.DepsKey.Provide(cx, maintenance.Deps{Maintenance: svc})
		// The page sits behind a switch (shown), so a test can leave it and open it again.
		p.shown = core.NewSignal(cx, true)
		return core.Show{When: p.shown.Get, Then: maintenance.Page}
	}, nsgotest.Size(1052, 820), nsgotest.Locale(lang), func(a *nsgotest.App) { a.Clock.SetWallTime(time.Now()) })
	p.WaitUntil(wait, func() bool { return len(p.Query("role:checkbox")) > 0 })
	return p
}

// startKept mounts the page as the shell does, with Provide, so what it keeps outlives a showing.
func startKept(t *testing.T, svc *maintenancefake.Service, fakes *storefake.Services) *page {
	t.Helper()
	p := &page{svc: svc, fakes: fakes}
	p.App = testlang.Start(t, func(cx *core.Scope) core.Node {
		p.stores = storefake.Provide(cx, fakes.Deps())
		maintenance.Provide(cx, maintenance.Deps{Maintenance: svc})
		p.shown = core.NewSignal(cx, true)
		return core.Show{When: p.shown.Get, Then: maintenance.Page}
	}, nsgotest.Size(1052, 820))
	p.WaitUntil(wait, func() bool { return len(p.Query("role:checkbox")) > 0 })
	return p
}

// waitTicking settles until selector matches one view, moving the manual clock so throttled progress (async.Batch) comes through.
func (p *page) waitTicking(selector string) {
	p.WaitUntil(wait, func() bool {
		if len(p.Query(selector)) == 1 {
			return true
		}
		p.Advance(20 * time.Millisecond)
		return false
	})
}

func newFakes(t *testing.T) *storefake.Services { return storefake.New(t.TempDir()) }

func (p *page) checked(name string) bool { return p.Find("role:checkbox " + name).Props.Checked }

func (p *page) selected() string { return p.Find("text:/^\\d+ 项$/").Text }

// doneTasks are the done card's tasks in order, each as title|status|message, where the status is what its mark says and, for one that needs attention, the word beside the title.
func (p *page) doneTasks() []string {
	var rows []string
	for _, row := range p.Find("id:done-tasks").Children {
		mark := row.Children[0]
		id := strings.TrimSuffix(mark.Props.TestID, "-mark")
		rows = append(rows, p.Find("id:"+id).Text+"|"+mark.Props.Label+"|"+p.Find("id:"+id+"-message").Text)
	}
	return rows
}

func TestIdle(t *testing.T) {
	p := start(t, &maintenancefake.Service{Tasks: maintenancefake.MacCatalog()}, newFakes(t))
	p.WaitUntil(wait, func() bool { return len(p.Query("role:checkbox")) == 6 })
	for name, on := range map[string]bool{"刷新 DNS 缓存": true, "校验 Spotlight 索引": false, "优化应用数据库": false} {
		if p.checked(name) != on {
			t.Errorf("%s checked = %v", name, !on)
		}
	}
	// The prerequisite stands under what the task does, and stands out only while the task is chosen.
	p.Find("text:整理 Safari、邮件和信息的数据库，让它们更快")
	if got := p.Find("id:hint-databases").Text; got != "需要先退出 Safari、邮件和信息" {
		t.Errorf("hint %q", got)
	}
	idle := p.Find("id:hint-databases").TextStyle.Color
	p.Press("role:checkbox 优化应用数据库")
	if p.Find("id:hint-databases").TextStyle.Color == idle {
		t.Error("the prerequisite of a chosen task is drawn like the others")
	}
	p.Press("role:checkbox 优化应用数据库")
	// The tasks that may ask for the administrator password say so before the run.
	if got := p.Find("id:admin-dns").Props.Label; got != "需要时会请求管理员权限" || p.Exists("id:admin-quicklook") {
		t.Errorf("lock %q", got)
	}
	p.Find("text:维护")
	p.Find("text:给系统做一次轻量保养，不会动你的文档和照片")
	if got := p.selected(); got != "4 项" {
		t.Errorf("selected %q", got)
	}
	// Nothing ran yet, so no row says anything of an earlier run.
	if p.Exists("id:last-dns") {
		t.Error("a result without a run")
	}
	p.Press("id:task-dns >> text:刷新 DNS 缓存")
	if p.checked("刷新 DNS 缓存") {
		t.Error("a press on the row did not change the choice")
	}
}

// Each row says how its task ended the last time it ran, whichever run that was in, and why when it needs attention.
func TestRowsSayHowTheTaskEndedLast(t *testing.T) {
	now := time.Now()
	run := func(id string, ago time.Duration, results ...taskresult.Result) history.Run {
		return history.Run{ID: id, Kind: history.KindMaintenance, StartedAt: now.Add(-ago), EndedAt: now.Add(-ago), Results: results}
	}
	// Noon, as a number of hours reaches another day when the test runs soon after midnight.
	noon := time.Date(now.Year(), now.Month(), now.Day()-2, 12, 0, 0, 0, now.Location())
	fakes := newFakes(t)
	fakes.Runs = []history.Run{
		run("new", 3*time.Hour, maintenancefake.Result("dns", taskresult.Applied, "已刷新 DNS 缓存"), maintenancefake.Result("databases", taskresult.Skipped, "Safari 仍在运行，已跳过")),
		run("old", now.Sub(noon), maintenancefake.Result("dns", taskresult.Failed, "刷新 DNS 缓存失败"), maintenancefake.Result("icons", taskresult.Unchanged, "")),
	}
	p := start(t, &maintenancefake.Service{Tasks: maintenancefake.MacCatalog()}, fakes)
	p.WaitFor("id:last-dns", wait)
	for id, want := range map[string]string{"dns": "上次运行：已完成，3小时前", "databases": "上次运行：已跳过，3小时前", "icons": "上次运行：无需处理，前天"} {
		if got := strings.ReplaceAll(p.Find("id:last-"+id).Props.Label, " ", ""); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
	if got := p.Find("id:last-why-databases").Text; got != "Safari 仍在运行" {
		t.Errorf("why %q", got)
	}
	if p.Exists("id:last-why-dns") || p.Exists("id:last-spotlight") {
		t.Error("a task that ended well, or never ran, says more than that")
	}
	// A run recorded while the page is open shows at once.
	fakes.Record(run("newest", time.Minute, maintenancefake.Result("spotlight", taskresult.Applied, "")))
	p.WaitFor("id:last-spotlight", wait)
}

// The choices survive leaving the page and coming back.
func TestChoicesOutliveTheVisit(t *testing.T) {
	p := startKept(t, &maintenancefake.Service{Tasks: maintenancefake.MacCatalog()}, newFakes(t))
	p.WaitUntil(wait, func() bool { return len(p.Query("role:checkbox")) == 6 })
	p.Press("role:checkbox 刷新 DNS 缓存")
	p.Press("role:checkbox 校验 Spotlight 索引")
	p.Post(func() { p.shown.Set(false) })
	p.WaitForGone("role:checkbox", wait)
	p.Post(func() { p.shown.Set(true) })
	p.WaitUntil(wait, func() bool { return len(p.Query("role:checkbox")) == 6 })
	if p.checked("刷新 DNS 缓存") || !p.checked("校验 Spotlight 索引") {
		t.Errorf("DNS %v, Spotlight %v after coming back", p.checked("刷新 DNS 缓存"), p.checked("校验 Spotlight 索引"))
	}
}

func TestSwitchesCountAndDisableRun(t *testing.T) {
	svc := &maintenancefake.Service{Tasks: maintenancefake.MacCatalog()}
	p := start(t, svc, newFakes(t))
	p.Press("role:checkbox 校验 Spotlight 索引")
	if got := p.selected(); got != "5 项" {
		t.Fatalf("selected %q", got)
	}
	p.Press("role:checkbox 修复「打开方式」")
	p.Press("role:checkbox 刷新 DNS 缓存")
	if got := p.selected(); got != "3 项" {
		t.Fatalf("selected %q", got)
	}
	for _, name := range []string{"校验 Spotlight 索引", "刷新 QuickLook 预览", "重建图标缓存"} {
		p.Press("role:checkbox " + name)
	}
	if got := p.selected(); got != "0 项" {
		t.Fatalf("selected %q", got)
	}
	if p.Enabled("id:run") {
		t.Error("运行 is enabled with nothing selected")
	}
	if len(svc.Runs()) != 0 {
		t.Error("a run started")
	}
}

func TestRunShowsProgressThenTheSummary(t *testing.T) {
	events := make(chan app.ProgressEvent)
	finish := make(chan app.RunSummary)
	svc := &maintenancefake.Service{Tasks: maintenancefake.MacCatalog(),
		OnRun: func(ctx context.Context, ids []string, progress func(app.ProgressEvent)) (app.RunSummary, error) {
			for {
				select {
				case ev := <-events:
					progress(ev)
				case s := <-finish:
					return s, nil
				}
			}
		}}
	p := start(t, svc, newFakes(t))
	p.Press("role:checkbox 优化应用数据库")
	p.Press("id:run")
	p.WaitFor("id:run-overlay", wait)
	// The run starts on its own goroutine, after the overlay shows.
	p.WaitUntil(wait, func() bool { return len(svc.Runs()) == 1 })
	if got := svc.Runs(); strings.Join(got[0], ",") != "dns,quicklook,icons,launchservices,databases" {
		t.Fatalf("runs %v", got)
	}
	if !p.stores.Block.Blocked() {
		t.Error("the shell is not blocked while the run goes on")
	}
	p.Find("id:run-overlay >> text:0/5")
	p.Find("id:run-overlay >> text:正在准备…")
	p.Find("text:部分任务需要管理员权限，请在系统弹出的授权窗口中确认")
	p.Find("text:正在维护系统…，共 5 项任务")

	events <- app.ProgressEvent{Kind: app.ProgressStarted, TaskID: "dns", Done: 0, Total: 5}
	p.WaitUntil(wait, func() bool {
		return p.Exists("id:run-overlay >> text:刷新 DNS 缓存") && p.Exists("text:刷新 DNS 缓存 · 已完成 0/5")
	})
	for _, ev := range []app.ProgressEvent{
		{Kind: app.ProgressFinished, TaskID: "dns", Done: 1, Total: 5},
		{Kind: app.ProgressStarted, TaskID: "icons", Done: 1, Total: 5},
		{Kind: app.ProgressFinished, TaskID: "icons", Done: 2, Total: 5},
		{Kind: app.ProgressStarted, TaskID: "quicklook", Done: 2, Total: 5},
	} {
		events <- ev
	}
	p.waitTicking("id:run-overlay >> text:2/5")
	p.Find("id:run-overlay >> text:刷新 QuickLook 预览")
	// Every admin task finished, so the prompt note is gone.
	p.WaitForGone("text:/管理员权限/", wait)

	finish <- maintenancefake.Summary(
		maintenancefake.Result("dns", taskresult.Applied, "已刷新 DNS 缓存"),
		maintenancefake.Result("quicklook", taskresult.Applied, "已刷新 QuickLook"),
		maintenancefake.Result("icons", taskresult.Applied, "已重建图标缓存"),
		maintenancefake.Result("launchservices", taskresult.Unchanged, "没有需要清理的登记"),
		maintenancefake.Result("databases", taskresult.Skipped, "Safari 仍在运行，已跳过"),
	)
	p.WaitFor("id:done", wait)
	// The title counts what was left undone instead of calling the run complete.
	p.Find("id:done >> role:header 完成 4 项，1 项未完成")
	want := []string{
		"优化应用数据库|已跳过|Safari 仍在运行",
		"刷新 DNS 缓存|已完成|已刷新 DNS 缓存",
		"刷新 QuickLook 预览|已完成|已刷新 QuickLook",
		"重建图标缓存|已完成|已重建图标缓存",
		"修复「打开方式」|无需处理|没有需要清理的登记",
	}
	if got := p.doneTasks(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("tasks %q", got)
	}
	if p.Exists("id:done-lines") {
		t.Error("an empty line block under the big number")
	}
	// Full Disk Access is granted, so the skip was not about the permission.
	if p.Exists("role:button 去授权") {
		t.Error("去授权 offered although the permission is granted")
	}
	if p.Exists("id:run-overlay") || !p.stores.Block.Blocked() {
		t.Error("the run overlay is still up, or the shell is not blocked under the done card")
	}
	p.Press("id:done-close")
	p.WaitForGone("id:done", wait)
	if got := p.selected(); got != "5 项" {
		t.Errorf("selection after the run %q", got)
	}
	if p.stores.Block.Blocked() {
		t.Error("the shell is still blocked")
	}
}

// 停止 ends the run: the overlay says 正在停止… until the run returns, then the done card says it was stopped.
func TestStopEndsTheRun(t *testing.T) {
	stopped := make(chan struct{})
	first := true
	svc := &maintenancefake.Service{Tasks: maintenancefake.MacCatalog(),
		OnRun: func(ctx context.Context, ids []string, progress func(app.ProgressEvent)) (app.RunSummary, error) {
			if !first {
				return maintenancefake.Summary(maintenancefake.Result("quicklook", taskresult.Applied, "已刷新 QuickLook")), nil
			}
			first = false
			progress(app.ProgressEvent{Kind: app.ProgressStarted, TaskID: "dns", Done: 0, Total: len(ids)})
			<-ctx.Done()
			<-stopped
			dns := maintenancefake.Result("dns", taskresult.Skipped, engmsg.Stored(enginemaint.StoppedUncertain))
			dns.Reason = taskresult.ReasonUncertain
			sum := maintenancefake.Summary(
				dns,
				maintenancefake.Result("quicklook", taskresult.Skipped, "维护已中断，未执行"),
			)
			sum.Interrupted = true
			return sum, nil
		}}
	p := start(t, svc, newFakes(t))
	p.Press("id:run")
	p.WaitFor("id:run-overlay", wait)
	p.waitTicking("id:run-overlay >> text:刷新 DNS 缓存")
	p.Find("text:部分任务需要管理员权限，请在系统弹出的授权窗口中确认")
	p.Press("id:run-overlay >> id:overlay-cancel")
	p.WaitFor("id:run-overlay >> text:正在停止…", wait)
	if p.Exists("text:/管理员权限/") {
		t.Error("the prompt note stays while stopping")
	}
	close(stopped)
	p.WaitFor("id:done", wait)
	p.Find("id:done >> role:header 维护已中断")

	// The admin batch may still be running as root, so running again leaves its task out.
	p.Press("id:rerun")
	p.WaitUntil(wait, func() bool { return len(svc.Runs()) == 2 })
	if got := strings.Join(svc.Runs()[1], ","); got != "quicklook" {
		t.Errorf("ran again %q", got)
	}
}

// runWith starts a run that answers summary at once and waits for its done card titled title.
func runWith(t *testing.T, title string, summary app.RunSummary, err error) *page {
	t.Helper()
	svc := &maintenancefake.Service{Tasks: maintenancefake.MacCatalog(),
		OnRun: func(context.Context, []string, func(app.ProgressEvent)) (app.RunSummary, error) { return summary, err }}
	p := start(t, svc, newFakes(t))
	p.Press("id:run")
	p.WaitFor("id:done", wait)
	p.Find("text:" + title)
	return p
}

func TestCompletedMessagesAreListed(t *testing.T) {
	p := runWith(t, "维护完成", maintenancefake.Summary(
		maintenancefake.Result("dns", taskresult.Applied, "已刷新 DNS 缓存"),
		maintenancefake.Result("quicklook", taskresult.Applied, "已刷新 QuickLook"),
		maintenancefake.Result("icons", taskresult.Applied, "已重建图标缓存并刷新程序坞；如果访达里仍有旧图标，注销并重新登录即可"),
		maintenancefake.Result("launchservices", taskresult.Unchanged, "没有需要清理的登记"),
	), nil)
	if !slices.Contains(p.doneTasks(), "重建图标缓存|已完成|已重建图标缓存并刷新程序坞；如果访达里仍有旧图标，注销并重新登录即可") {
		t.Errorf("tasks %q", p.doneTasks())
	}
	p.Find("id:done >> text:4 项")
	if p.Exists("id:rerun") {
		t.Error("重新运行未完成的项目 offered after a run that finished everything")
	}
	if p.Exists("text:/无需重启/") {
		t.Error("the card claims 无需重启 on its own")
	}
}

func TestPartlyAppliedComesFirst(t *testing.T) {
	partial := maintenancefake.Result("icons", taskresult.Applied, "已清除图标缓存，但未能重启图标服务和程序坞；注销并重新登录后生效")
	partial.Partial = true
	p := runWith(t, "完成 1 项，1 项未完成", maintenancefake.Summary(maintenancefake.Result("dns", taskresult.Applied, "已刷新 DNS 缓存"), partial), nil)
	want := "重建图标缓存|部分完成|已清除图标缓存，但未能重启图标服务和程序坞；注销并重新登录后生效\n刷新 DNS 缓存|已完成|已刷新 DNS 缓存"
	if got := strings.Join(p.doneTasks(), "\n"); got != want {
		t.Errorf("tasks %q", got)
	}
	// What needs attention stands out from what completed.
	if p.Find("id:done-icons-status").Text != "部分完成" || p.Exists("id:done-dns-status") {
		t.Error("部分完成 does not stand out from 已完成")
	}
}

func TestDeclinedAdminPromptIsOneLine(t *testing.T) {
	const cancelled = "已取消管理员授权，未执行"
	p := runWith(t, "完成 1 项，3 项未完成", maintenancefake.Summary(
		maintenancefake.Result("dns", taskresult.Skipped, cancelled),
		maintenancefake.Result("quicklook", taskresult.Applied, "已刷新 QuickLook"),
		maintenancefake.Result("icons", taskresult.Skipped, cancelled),
		maintenancefake.Result("launchservices", taskresult.Failed, "lsregister 运行失败"),
	), nil)
	want := "刷新 DNS 缓存|已跳过|已取消管理员授权，未执行\n重建图标缓存|已跳过|已取消管理员授权，未执行\n修复「打开方式」|失败|lsregister 运行失败\n刷新 QuickLook 预览|已完成|已刷新 QuickLook"
	if got := strings.Join(p.doneTasks(), "\n"); got != want {
		t.Errorf("tasks %q", got)
	}
}

// 重新运行未完成的项目 runs only the tasks left unfinished, not 不可用 ones and not what the cards choose, and leaves the cards as they were.
func TestRerunTheUnfinishedTasks(t *testing.T) {
	first := true
	svc := &maintenancefake.Service{Tasks: maintenancefake.MacCatalog(),
		OnRun: func(_ context.Context, ids []string, _ func(app.ProgressEvent)) (app.RunSummary, error) {
			if !first {
				var results []taskresult.Result
				for _, id := range ids {
					results = append(results, maintenancefake.Result(id, taskresult.Applied, "好"))
				}
				return maintenancefake.Summary(results...), nil
			}
			first = false
			return maintenancefake.Summary(
				maintenancefake.Result("dns", taskresult.Skipped, "已取消管理员授权，未执行"),
				maintenancefake.Result("quicklook", taskresult.Applied, "已刷新 QuickLook"),
				maintenancefake.Result("icons", taskresult.Failed, "失败了"),
				maintenancefake.Result("launchservices", taskresult.Unavailable, "这台电脑上没有"),
			), nil
		}}
	p := start(t, svc, newFakes(t))
	p.Press("id:run")
	p.WaitFor("id:done", wait)
	p.Press("id:rerun")
	p.WaitUntil(wait, func() bool { return len(svc.Runs()) == 2 })
	if got := strings.Join(svc.Runs()[1], ","); got != "dns,icons" {
		t.Errorf("ran again %q", got)
	}
	p.WaitFor("id:done >> role:header 维护完成", wait)
	p.Press("id:done-close")
	p.WaitForGone("id:done", wait)
	if got := p.selected(); got != "4 项" {
		t.Errorf("selection after running again %q", got)
	}
}

func TestRunThatCouldNotStart(t *testing.T) {
	p := runWith(t, "维护没有运行", app.RunSummary{}, errors.New("已有维护正在进行，请等它结束后再试"))
	p.Find("text:已有维护正在进行，请等它结束后再试")
}

func TestFullDiskAccessOnTheDatabaseCard(t *testing.T) {
	fakes := newFakes(t)
	fakes.Permission = enginemaint.PermissionDenied
	fakes.GuideRelease = make(chan struct{})
	p := start(t, &maintenancefake.Service{Tasks: maintenancefake.MacCatalog()}, fakes)
	// Not asked while the card is off.
	if p.Exists("role:button 去授权") {
		t.Fatal("去授权 offered while the database card is off")
	}
	p.Press("role:checkbox 优化应用数据库")
	p.WaitFor("role:button 去授权", wait)
	p.Press("role:button 去授权")
	p.WaitFor("role:button 等待授权…", wait)
	if p.Enabled("role:button 等待授权…") {
		t.Error("the button stays enabled while the guide waits")
	}
	fakes.GuideRelease <- struct{}{}
	p.WaitForGone("text:/完全磁盘访问权限/", wait)
	if _, guides := fakes.Counts(); guides != 1 {
		t.Errorf("guides %d", guides)
	}
}

// Nothing is asked for before the first check answers, and the state is read again each time the page opens, since it changes in System Settings.
func TestFullDiskAccessIsCheckedAsThePageOpens(t *testing.T) {
	fakes := newFakes(t)
	fakes.Permission = enginemaint.PermissionDenied
	release := make(chan struct{})
	fakes.CheckRelease = release
	p := start(t, &maintenancefake.Service{Tasks: maintenancefake.MacCatalog()}, fakes)
	p.Press("role:checkbox 优化应用数据库")
	p.Settle()
	if p.Exists("role:button 去授权") {
		t.Fatal("去授权 offered before the first check answered")
	}
	close(release)
	p.WaitFor("role:button 去授权", wait)

	// Granted in System Settings while the app runs: the prompt is gone once the page opens again.
	fakes.SetPermission(enginemaint.PermissionGranted)
	p.Post(func() { p.shown.Set(false) })
	p.WaitForGone("role:checkbox", wait)
	p.Post(func() { p.shown.Set(true) })
	p.WaitFor("role:checkbox 优化应用数据库", wait)
	p.Press("role:checkbox 优化应用数据库")
	p.WaitForGone("role:button 去授权", wait)
}

// onlyDatabases turns 优化应用数据库 on and every other switch off.
func onlyDatabases(p *page) {
	for _, name := range []string{"刷新 DNS 缓存", "刷新 QuickLook 预览", "重建图标缓存", "修复「打开方式」", "优化应用数据库"} {
		p.Press("role:checkbox " + name)
	}
}

func TestDoneCardOffersTheGuideWhenTheTaskWasSkippedForThePermission(t *testing.T) {
	fakes := newFakes(t)
	fakes.Permission = enginemaint.PermissionDenied
	skipped := maintenancefake.Result("databases", taskresult.Skipped, "需要为 Spruce 开启「完全磁盘访问权限」，开启后再运行一次")
	skipped.Reason = taskresult.ReasonFullDiskAccess
	svc := &maintenancefake.Service{Tasks: maintenancefake.MacCatalog(),
		OnRun: func(context.Context, []string, func(app.ProgressEvent)) (app.RunSummary, error) {
			return maintenancefake.Summary(skipped), nil
		}}
	p := start(t, svc, fakes)
	onlyDatabases(p)
	p.Press("id:run")
	p.WaitFor("id:done", wait)
	p.Find("text:维护未完成")
	p.WaitFor("id:done >> role:button 去授权", wait)
	p.Press("id:done >> role:button 去授权")
	// Granted on this card, after the run: now running again helps.
	p.WaitFor("text:已获得完全磁盘访问权限，再运行一次即可优化数据库", wait)
}

func TestDoneCardDoesNotBlameThePermissionForAnotherSkip(t *testing.T) {
	fakes := newFakes(t)
	fakes.Permission = enginemaint.PermissionDenied
	svc := &maintenancefake.Service{Tasks: maintenancefake.MacCatalog(),
		OnRun: func(context.Context, []string, func(app.ProgressEvent)) (app.RunSummary, error) {
			return maintenancefake.Summary(maintenancefake.Result("databases", taskresult.Skipped, "Safari 仍在运行，已跳过；退出后再运行一次")), nil
		}}
	p := start(t, svc, fakes)
	onlyDatabases(p)
	p.WaitFor("role:button 去授权", wait)
	p.Press("role:button 去授权")
	p.WaitForGone("role:button /授权/", wait)
	p.Press("id:run")
	p.WaitFor("id:done", wait)
	p.Find("text:维护未完成")
	if got := strings.Join(p.doneTasks(), "\n"); got != "优化应用数据库|已跳过|Safari 仍在运行，已跳过；退出后再运行一次" {
		t.Errorf("tasks %q", got)
	}
	if p.Exists("text:/完全磁盘访问权限/") || p.Exists("role:button 去授权") {
		t.Error("the card blames the permission")
	}
}

var xcode = health.Alert{PID: 4242, Name: "Xcode", CPUPercent: 48.3, Since: time.Date(2026, 11, 14, 0, 52, 0, 0, time.UTC), Duration: 12*time.Minute + 20*time.Second, Threshold: 40}

func TestAlertBannerFollowsTheMonitor(t *testing.T) {
	fakes := newFakes(t)
	p := start(t, &maintenancefake.Service{Tasks: maintenancefake.MacCatalog()}, fakes)
	if p.Exists("id:alert-banner") {
		t.Fatal("banner without an alert")
	}
	fakes.Alert([]health.Alert{xcode})
	p.WaitFor("text:Xcode 已经持续占用 48% CPU 有 12 分钟", wait)
	p.Find("text:/高占用提醒不会自动结束进程。/")
	p.Press("id:alert-open-monitor")
	p.WaitUntil(wait, func() bool { return p.nav.Current() == nav.Processes })
	if r := p.nav.TakeProcess(); r == nil || r.Process.PID != 4242 || r.Process.Name != "Xcode" {
		t.Errorf("进程 opens with %+v", r)
	}
	fakes.Alert(nil)
	p.WaitForGone("id:alert-banner", wait)
}

func TestAlertBannerShowsAnAlertActiveAtOpen(t *testing.T) {
	fakes := newFakes(t)
	other := xcode
	other.PID, other.Name, other.CPUPercent = 7, "node", 41
	fakes.Alerts = []health.Alert{xcode, other}
	p := start(t, &maintenancefake.Service{Tasks: maintenancefake.MacCatalog()}, fakes)
	p.WaitFor("text:Xcode 已经持续占用 48% CPU 有 12 分钟", wait)
	p.Find("text:/另有 1 个进程也在高占用。/")
}

func TestWindowsCatalogHasNoFullDiskAccessUI(t *testing.T) {
	fakes := newFakes(t)
	fakes.Permission = enginemaint.PermissionNotRequired
	p := start(t, &maintenancefake.Service{Tasks: maintenancefake.WindowsCatalog()}, fakes)
	p.WaitUntil(wait, func() bool { return len(p.Query("role:checkbox")) == 5 })
	if p.Exists("role:button 去授权") || p.Exists("text:/完全磁盘访问权限/") {
		t.Error("Full Disk Access UI on Windows")
	}
}
