package main

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
	enginehist "spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/taskresult"
	"spruce/apps/spruce/internal/ui/pages/history"
	"spruce/apps/spruce/internal/ui/pages/history/historyfake"
	"spruce/apps/spruce/internal/ui/pages/maintenance/maintenancefake"
	"spruce/apps/spruce/internal/ui/shell"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

// today is a local time today, days back.
func today(days, h, m, s int) time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day()-days, h, m, s, 0, time.Local)
}

// screenRun is a run of kind starting at start and lasting seconds.
func screenRun(id string, kind enginehist.Kind, start time.Time, seconds int) enginehist.Run {
	return enginehist.Run{ID: id, Kind: kind, StartedAt: start, EndedAt: start.Add(time.Duration(seconds) * time.Second)}
}

// maintenanceRuns are the reference screenshot's three maintenance runs of today.
func maintenanceRuns() []enginehist.Run {
	ok := func(id, msg string) taskresult.Result {
		return taskresult.Result{TaskID: id, Outcome: taskresult.Applied, Message: msg}
	}
	a := screenRun("m3", enginehist.KindMaintenance, today(0, 9, 50, 12), 31)
	a.Results = []taskresult.Result{ok("dns", "已刷新 DNS 缓存"), ok("quicklook", "已刷新 QuickLook"),
		{TaskID: "launchservices", Outcome: taskresult.Unchanged, Message: "没有需要清理的登记"},
		{TaskID: "databases", Outcome: taskresult.Skipped, Message: "Safari 仍在运行，已跳过"}}
	b := screenRun("m2", enginehist.KindMaintenance, today(0, 2, 20, 0), 4)
	b.Results = []taskresult.Result{ok("dns", "已刷新 DNS 缓存")}
	c := screenRun("m1", enginehist.KindMaintenance, today(0, 1, 38, 0), 4)
	c.Results = []taskresult.Result{ok("dns", "已刷新 DNS 缓存")}
	return []enginehist.Run{a, b, c}
}

// mixedRuns add clean-ups of other kinds and days to the maintenance runs.
func mixedRuns() []enginehist.Run {
	runs := maintenanceRuns()
	junk := screenRun("j1", enginehist.KindSystemJunk, today(0, 8, 12, 0), 6)
	junk.Summary = &enginehist.Totals{Freed: 1_234_000_000, Items: 34, Failed: 2}
	junk.Details = []string{"系统缓存：已清理 30 项", "系统日志：已清理 4 项", "无法删除 ~/Library/Caches/com.example.app：文件正在使用，已跳过"}
	dev := screenRun("d1", enginehist.KindDevJunk, today(1, 21, 5, 0), 12)
	dev.Summary = &enginehist.Totals{Freed: 3_480_000_000, Items: 1260}
	dev.Details = []string{"Xcode DerivedData：已清理 1200 项", "npm 缓存：已清理 60 项"}
	app := screenRun("u1", enginehist.KindUninstall, today(1, 17, 30, 0), 3)
	app.Summary = &enginehist.Totals{Freed: 120_000_000, Trashed: 2_100_000_000, Items: 3}
	app.Lines = []enginehist.Line{{Msg: msg.New("app.appMoved", msg.Args{"app": "Xcode"}), Text: "已将「Xcode」移到废纸篓"},
		{Msg: msg.New("app.appFilesMoved", msg.Args{"app": "Xcode", "count": 2}), Text: "「Xcode」的相关文件：已移到废纸篓 2 项"}}
	return []enginehist.Run{runs[0], junk, runs[1], runs[2], dev, app}
}

// TestScreensHistory shows the 操作历史 page as the reference does: three maintenance runs of today.
func TestScreensHistory(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Runs = maintenanceRuns()
	a := screensApp(t, fakes, shell.Deps{History: history.Deps{Catalog: historyfake.Catalog(maintenancefake.MacCatalog())}}, "history")
	a.WaitFor("id:run-m1", 10*time.Second)
	a.WaitUntil(10*time.Second, func() bool { return a.Find("id:history-count").Text == "3 条记录，保留最近 180 天" })
	a.Screenshot("history-idle")
}

// TestScreensHistoryFilled shows runs of several kinds over two days with two rows open, a filter, a search, the clear dialog and the empty page after it.
func TestScreensHistoryFilled(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Runs = mixedRuns()
	a := screensApp(t, fakes, shell.Deps{History: history.Deps{Catalog: historyfake.Catalog(maintenancefake.MacCatalog())}}, "history")
	a.WaitFor("id:chip-all", 10*time.Second)
	a.Press("id:run-m3-head")
	a.Press("id:run-j1-head")
	a.WaitFor("id:run-j1 >> id:run-details", 10*time.Second)
	a.Screenshot("history-filled")

	a.Press("id:chip-devJunk")
	a.WaitForGone("id:run-m3", 10*time.Second)
	a.Screenshot("history-filtered")
	a.Press("id:chip-all")
	a.WaitFor("id:run-m3", 10*time.Second)

	a.Type("id:history-search", "xcode")
	a.WaitUntil(10*time.Second, func() bool {
		return a.Exists("id:history-shown") && a.Find("id:history-shown").Text == "显示 2 / 6 条"
	})
	a.Screenshot("history-search")
	a.Key("Escape")
	a.WaitUntil(10*time.Second, func() bool { return a.Find("id:history-search").Text == "" })
	a.WaitFor("id:run-m3", 10*time.Second)

	a.Press("id:clear-history")
	a.WaitFor("id:clear-dialog", 10*time.Second)
	a.Screenshot("history-clear")
	a.Press("id:confirm-ok")
	a.WaitFor("id:history-empty", 10*time.Second)
	a.WaitForGone("id:clear-dialog", 10*time.Second)
	a.Screenshot("history-empty")
}

// undoRuns are today's clean-ups that moved items to the Trash, an automatic rule's run among them, with one earlier 放回原处.
func undoRuns() []enginehist.Run {
	inst := screenRun("t1", enginehist.KindInstallers, today(0, 10, 4, 0), 3)
	inst.Summary = &enginehist.Totals{Trashed: 2_140_000_000, Items: 3}
	inst.Undo = &enginehist.UndoInfo{Items: 3, Bytes: 2_140_000_000}
	inst.Details = []string{"安装包：已移到废纸篓 3 项"}
	smart := screenRun("s1", enginehist.KindSmartScan, today(0, 9, 31, 0), 14)
	smart.Summary = &enginehist.Totals{Freed: 17_200_000_000, Trashed: 3_100_000_000, Items: 41}
	smart.Undo = &enginehist.UndoInfo{Items: 6, Bytes: 3_100_000_000}
	smart.Details = []string{"Xcode 编译缓存：已清理 1 项，释放 17.2 GB", "安装包：已移到废纸篓 6 项", "这次清理里直接删除的 35 项无法放回"}
	auto := screenRun("a1", enginehist.KindAuto, today(0, 3, 12, 0), 21)
	auto.Rule = "app-caches"
	auto.Summary = &enginehist.Totals{Trashed: 4_200_000_000, Items: 12}
	auto.Undo = &enginehist.UndoInfo{Items: 12, Bytes: 4_200_000_000}
	auto.Details = []string{"旧的应用缓存：12 项（4.2 GB）"}
	space := screenRun("p1", enginehist.KindSpace, today(1, 18, 40, 0), 1)
	space.Summary = &enginehist.Totals{Trashed: 820_000_000, Items: 1}
	space.Undo = &enginehist.UndoInfo{Items: 1, Bytes: 820_000_000}
	space.Details = []string{"已移到废纸篓：~/Movies/old-export.mov"}
	back := screenRun("r0", enginehist.KindRestore, today(1, 18, 45, 0), 1)
	back.RestoreOf = "p1"
	back.Summary = &enginehist.Totals{Items: 1, Trashed: 820_000_000}
	return []enginehist.Run{inst, smart, auto, back, space}
}

// TestScreensHistoryRestore shows 放回原处 on recent moves to the Trash, the row and toast after putting one back, the 自动清理 filter and a 放回原处 record that left items in the Trash.
func TestScreensHistoryRestore(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Runs = undoRuns()
	fakes.SetRestorable("t1", "s1", "a1")
	item := func(path string, size int64) app.RestorableItem { return app.RestorableItem{Path: path, Size: size} }
	fakes.RestorableItems = map[string][]app.RestorableItem{"t1": {item("/Users/me/Downloads/Xcode_26.xip", 1_400_000_000),
		item("/Users/me/Downloads/Figma.dmg", 520_000_000), item("/Users/me/Documents/Installers/2026/Autumn/Affinity-Designer-2-installer.dmg", 220_000_000)}}
	ov := storefake.NewOverview(app.OverviewState{Phase: app.OverviewIdle})
	ov.OnUndo = func(_ context.Context, runID string) (app.RestoreOutcome, error) {
		r := screenRun("r1", enginehist.KindRestore, time.Now(), 1)
		r.RestoreOf = runID
		r.Summary = &enginehist.Totals{Items: 2, Trashed: 1_400_000_000, Failed: 1}
		r.Details = []string{"~/Downloads/Figma.dmg：原位置已有同名项目"}
		// The restore tried every item, so the run is no longer offered, though one stayed in the Trash.
		fakes.SetRestorable("s1", "a1")
		fakes.Record(r)
		return app.RestoreOutcome{RunID: "r1", Restored: 2, Failed: 1, Bytes: 1_400_000_000}, nil
	}
	fakes.Overview = ov
	a := screensApp(t, fakes, shell.Deps{History: history.Deps{Catalog: historyfake.Catalog(maintenancefake.MacCatalog()), Home: "/Users/me"}}, "history")
	a.WaitFor("id:run-t1-restore", 10*time.Second)
	a.WaitFor("id:run-p1-restored", 10*time.Second)
	a.Screenshot("history-restore")
	a.Press("id:run-t1-head")
	a.WaitFor("id:run-items", 10*time.Second)
	a.Advance(time.Second)
	a.Screenshot("history-items")
	a.Press("id:run-t1-head")
	a.WaitForGone("id:run-items", 10*time.Second)

	a.Press("id:run-t1-restore")
	a.WaitFor("id:run-t1-restored", 10*time.Second)
	a.WaitFor("id:toast", 10*time.Second)
	a.WaitFor("id:run-r1", 10*time.Second)
	a.WaitForGone("id:run-t1-restore", 10*time.Second)
	a.Screenshot("history-restored")

	// 查看 in the toast, pressed while 操作历史 is open, expands the restore's record.
	a.Press("id:toast-details")
	a.WaitFor("id:run-r1 >> id:run-details", 10*time.Second)
	a.Find("id:run-r1 >> text:~/Downloads/Figma.dmg：原位置已有同名项目")

	a.Press("id:chip-auto")
	a.WaitForGone("id:run-t1", 10*time.Second)
	a.Press("id:run-a1-head")
	a.WaitFor("id:run-a1 >> id:run-details", 10*time.Second)
	a.Screenshot("history-auto")

	a.Press("id:chip-restore")
	a.WaitFor("id:run-r1", 10*time.Second)
	// 查看 asked for it, so it opens again with the filter.
	a.WaitFor("id:run-r1 >> id:run-details", 10*time.Second)
	a.Screenshot("history-restore-kind")
}

// TestScreensHistorySmall shows runs of every kind in the smallest window, in English and dark: the kinds are a list to open there, and a run of one app, task or file is named after it.
func TestScreensHistorySmall(t *testing.T) {
	const wait = 10 * time.Second
	fakes := storefake.New(t.TempDir())
	runs := append(undoRuns(), mixedRuns()...)
	task := screenRun("m9", enginehist.KindMaintenance, today(0, 11, 2, 0), 2)
	task.Results = []taskresult.Result{{TaskID: "dns", Outcome: taskresult.Failed, Message: "The DNS service did not answer"}}
	fakes.Runs = append([]enginehist.Run{task}, runs...)
	fakes.SetRestorable("t1", "s1", "a1")
	catalog := historyfake.Catalog(maintenancefake.MacCatalog())
	catalog[slices.IndexFunc(catalog, func(v app.TaskView) bool { return v.ID == "dns" })].Title = msg.New("maintenance.dnsTitle", nil)
	a := testlang.StartApp(t, shell.App(shell.Deps{History: history.Deps{Catalog: catalog, Home: "/Users/me"}, Stores: fakes.Deps()}), nsgotest.Locale("en"), nsgotest.Size(960, 680),
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: true}))
	a.WaitFor("id:sidebar", wait)
	a.Press("id:nav-history")
	a.WaitFor("id:history-kinds", wait)
	a.Advance(time.Second)
	a.Screenshot("history-small")
	a.Press("id:history-kinds")
	a.WaitFor("id:chip-auto", wait)
	a.Advance(time.Second)
	a.Screenshot("history-small-kinds")
	a.Press("id:chip-auto")
	a.WaitForGone("id:run-t1", wait)
	a.Advance(time.Second)
	a.Screenshot("history-small-auto")
}
