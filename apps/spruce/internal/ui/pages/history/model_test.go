package history

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"spruce/apps/spruce/internal/app"
	enginehist "spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/taskresult"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit/tone"
	"spruce/apps/spruce/internal/ui/pages/history/locales"
)

// zh and zhFormat write the language the expectations here are in.
var (
	zh       = locales.In("zh-Hans")
	zhFormat = format.In("zh-Hans")
)

func at(y int, m time.Month, d, h, minute int) time.Time {
	return time.Date(y, m, d, h, minute, 0, 0, time.Local)
}

func run(id string, kind enginehist.Kind, started time.Time) enginehist.Run {
	return enginehist.Run{ID: id, Kind: kind, StartedAt: started, EndedAt: started}
}

func result(id string, o taskresult.Outcome, message string, partial bool) taskresult.Result {
	return taskresult.Result{TaskID: id, Outcome: o, Message: message, Partial: partial}
}

var now = at(2026, time.November, 14, 15, 0)

func TestGroupByDay(t *testing.T) {
	runs := []enginehist.Run{
		run("a", enginehist.KindMaintenance, at(2026, 11, 14, 14, 30)),
		run("b", enginehist.KindSystemJunk, at(2026, 11, 14, 0, 5)),
		run("c", enginehist.KindDevJunk, at(2026, 11, 13, 23, 50)),
		run("d", enginehist.KindInstallers, at(2026, 11, 2, 9, 30)),
		// Stored in UTC, as runs read back from the file are; grouping goes by the local day.
		run("e", enginehist.KindSpace, at(2025, 11, 2, 9, 30).UTC()),
	}
	var got []string
	keys := map[string]bool{}
	for _, g := range GroupByDay(zh, zhFormat, runs, now) {
		ids := ""
		for _, r := range g.Runs {
			ids += r.ID
		}
		got = append(got, g.Label+":"+ids)
		keys[g.Key] = true
	}
	want := []string{"今天:ab", "昨天:c", "11月2日:d", "2025年11月2日:e"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("groups %q, want %q", got, want)
	}
	if len(keys) != 4 {
		t.Errorf("keys %v", keys)
	}
}

func TestDayLabelAcrossAMonth(t *testing.T) {
	first := at(2026, time.December, 1, 1, 0)
	if got := DayLabel(zh, zhFormat, at(2026, time.November, 30, 22, 0), first); got != "昨天" {
		t.Errorf("Nov 30 = %q", got)
	}
	if got := DayLabel(zh, zhFormat, at(2026, time.November, 29, 22, 0), first); got != "11月29日" {
		t.Errorf("Nov 29 = %q", got)
	}
}

func TestRunSummaryMaintenance(t *testing.T) {
	results := []taskresult.Result{
		result("dns", taskresult.Applied, "已刷新 DNS 缓存", false),
		result("icons", taskresult.Applied, "需要重新登录", true),
		result("quicklook", taskresult.Unchanged, "无需处理", false),
		result("databases", taskresult.Skipped, "Safari 仍在运行，已跳过", false),
		result("spotlight", taskresult.Failed, "失败了", false),
	}
	r := run("m", enginehist.KindMaintenance, now)
	r.Results = results
	if got := RunSummary(zh, zhFormat, "zh-Hans", r); got.String() != "完成 2 项 · 3 项未完成" || !got.Attention {
		t.Errorf("all = %q", got)
	}
	r.Results = []taskresult.Result{results[0], results[2]}
	if got := RunSummary(zh, zhFormat, "zh-Hans", r); got != (Summary{Outcome: "完成 2 项"}) {
		t.Errorf("done = %q", got)
	}
	r.Results = results[3:]
	if got := RunSummary(zh, zhFormat, "zh-Hans", r); got != (Summary{Problem: "2 项未完成", Attention: true}) {
		t.Errorf("none done = %q", got)
	}
	// One task alone says how it ended, not a count of one.
	for i, want := range map[int]Summary{0: {Outcome: "已完成"}, 1: {Problem: "部分完成 · 需要重新登录", Attention: true}, 2: {Outcome: "无需处理"},
		3: {Problem: "已跳过 · Safari 仍在运行", Attention: true}} {
		r.Results = results[i : i+1]
		if got := RunSummary(zh, zhFormat, "zh-Hans", r); got != want {
			t.Errorf("task %d alone = %+v, want %+v", i, got, want)
		}
	}
}

func TestRunSummaryCleanUp(t *testing.T) {
	with := func(kind enginehist.Kind, s enginehist.Totals) enginehist.Run {
		r := run("x", kind, now)
		r.Summary = &s
		return r
	}
	trash := format.In("zh-Hans").Trash()
	for _, c := range []struct {
		run       enginehist.Run
		want      string
		attention bool
	}{
		{with(enginehist.KindSystemJunk, enginehist.Totals{Freed: 1_234_000_000, Items: 34, Failed: 2}),
			"释放 " + format.Bytes(1_234_000_000) + "，34 项 · 2 项未能处理", false},
		{with(enginehist.KindUninstall, enginehist.Totals{Trashed: 300_000_000, Items: 3}),
			"移到" + trash + " " + format.Bytes(300_000_000) + "，3 项", false},
		{with(enginehist.KindSmartScan, enginehist.Totals{Freed: 5_000_000, Trashed: 2_000_000, Items: 9}),
			"释放 " + format.Bytes(5_000_000) + "，移到" + trash + " " + format.Bytes(2_000_000) + "，9 项", false},
		{with(enginehist.KindSpace, enginehist.Totals{Failed: 1}), "1 项未能处理", true},
		{run("y", enginehist.KindDevJunk, now), "没有记录结果", false},
	} {
		if got := RunSummary(zh, zhFormat, "zh-Hans", c.run); got.String() != c.want || got.Attention != c.attention {
			t.Errorf("RunSummary = %+v, want %q %v", got, c.want, c.attention)
		}
	}
	// The design's figures, in Finder's units.
	if got := format.BytesIn(1_234_000_000, false); got != "1.2 GB" {
		t.Errorf("1.2 GB = %q", got)
	}
}

func TestTotals(t *testing.T) {
	with := func(id string, kind enginehist.Kind, s enginehist.Totals) enginehist.Run {
		r := run(id, kind, now)
		r.Summary = &s
		return r
	}
	runs := []enginehist.Run{
		run("m", enginehist.KindMaintenance, now),
		with("a", enginehist.KindSystemJunk, enginehist.Totals{Freed: 1_000_000, Items: 1}),
		with("b", enginehist.KindUninstall, enginehist.Totals{Trashed: 9_000_000, Items: 1}),
		with("c", enginehist.KindDevJunk, enginehist.Totals{Freed: 2_000_000, Items: 1}),
	}
	if freed, trashed := Totals(runs); freed != 3_000_000 || trashed != 9_000_000 {
		t.Errorf("Totals = %d, %d", freed, trashed)
	}
	if freed, trashed := Totals(runs[:1]); freed != 0 || trashed != 0 {
		t.Errorf("Totals of maintenance = %d, %d", freed, trashed)
	}
}

func TestKindsIn(t *testing.T) {
	got := KindsIn([]enginehist.Run{
		run("1", enginehist.KindMaintenance, now),
		run("2", enginehist.KindSpace, now),
		run("3", "future", now),
		run("4", enginehist.KindSmartScan, now),
		run("5", enginehist.KindSpace, now),
	})
	want := []enginehist.Kind{enginehist.KindSmartScan, enginehist.KindSpace, enginehist.KindMaintenance, "future"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("KindsIn = %v", got)
	}
}

func TestKindMeta(t *testing.T) {
	for kind, want := range map[enginehist.Kind]string{enginehist.KindDevJunk: "开发者", enginehist.KindMaintenance: "维护", "future": "其他操作"} {
		if got := KindTitle(zh, "zh-Hans", kind); got != want {
			t.Errorf("KindMeta(%s) = %q", kind, got)
		}
	}
	if KindMeta("future").Glyph != "page/history" {
		t.Error("an unknown kind does not show the history glyph")
	}
}

func TestTimes(t *testing.T) {
	start := time.Date(2026, time.November, 14, 9, 5, 7, 0, time.Local)
	r := enginehist.Run{StartedAt: start.UTC(), EndedAt: start.Add(28 * time.Second).UTC()}
	if got := Clock(zhFormat, r.StartedAt); got != "09:05" {
		t.Errorf("clock %q", got)
	}
	if got := RunTimes(zh, zhFormat, r); got != "开始 09:05:07 · 结束 09:05:35 · 用时 28 秒" {
		t.Errorf("times %q", got)
	}
}

func TestCountText(t *testing.T) {
	if got := CountText(zh, 3, 180, true); got != "3 条记录，保留最近 180 天" {
		t.Errorf("known %q", got)
	}
	if got := CountText(zh, 3, 0, false); got != "3 条记录" {
		t.Errorf("unknown %q", got)
	}
}

func TestNewKindsMetaTitlesAndOrder(t *testing.T) {
	for kind, want := range map[enginehist.Kind]struct {
		title string
		tone  tone.Tone
		glyph string
	}{
		enginehist.KindAuto:      {"自动清理", tone.Green, "check"},
		enginehist.KindRestore:   {"放回原处", tone.Slate, "undo"},
		enginehist.KindSmartScan: {"清理建议", tone.Violet, "page/overview"},
	} {
		if got := KindMeta(kind); KindTitle(zh, "zh-Hans", kind) != want.title || got.Tone != want.tone || got.Glyph != want.glyph {
			t.Errorf("%s is titled %q and looks like %+v", kind, KindTitle(zh, "zh-Hans", kind), got)
		}
	}
	got := KindsIn([]enginehist.Run{run("1", enginehist.KindRestore, now), run("2", enginehist.KindSystemJunk, now), run("3", enginehist.KindAuto, now),
		run("4", enginehist.KindSmartScan, now)})
	want := []enginehist.Kind{enginehist.KindSmartScan, enginehist.KindAuto, enginehist.KindSystemJunk, enginehist.KindRestore}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("KindsIn = %v", got)
	}
	auto := run("a", enginehist.KindAuto, now)
	for rule, title := range map[string]string{"app-caches": "旧的应用缓存", "installers": "旧安装包", "build-output": "闲置项目的构建产物",
		"incomplete-downloads": "未完成的下载", "": "自动清理", "future": "自动清理"} {
		auto.Rule = rule
		if got := RunTitle(zh, "zh-Hans", auto, nil, ""); got != title {
			t.Errorf("RunTitle(rule %q) = %q", rule, got)
		}
	}
	if got := RunTitle(zh, "zh-Hans", run("j", enginehist.KindSystemJunk, now), nil, ""); got != "系统垃圾" {
		t.Errorf("RunTitle = %q", got)
	}
}

func TestRestoreSummaryNoteAndToast(t *testing.T) {
	r := run("r", enginehist.KindRestore, now)
	r.Summary = &enginehist.Totals{Items: 3, Trashed: 3_100_000_000}
	if got := RunSummary(zh, zhFormat, "zh-Hans", r); got.String() != "放回 3 项（"+format.Bytes(3_100_000_000)+"）" || got.Attention {
		t.Errorf("summary %q", got)
	}
	r.Summary.Failed = 2
	if got := RunSummary(zh, zhFormat, "zh-Hans", r); got.String() != "放回 3 项（"+format.Bytes(3_100_000_000)+"） · 2 项没能放回" || !got.Attention {
		t.Errorf("summary %q", got)
	}

	moved := run("m", enginehist.KindInstallers, now)
	partial := run("p1", enginehist.KindRestore, now)
	partial.RestoreOf, partial.Summary = "m", &enginehist.Totals{Items: 1, Failed: 2}
	other := run("p2", enginehist.KindRestore, now)
	other.RestoreOf, other.Summary = "elsewhere", &enginehist.Totals{Items: 5}
	if got := RestoredNote(zh, moved, []enginehist.Run{other}); got != "" {
		t.Errorf("note before any restore %q", got)
	}
	if got := RestoredNote(zh, moved, []enginehist.Run{partial, other}); got != "已放回 1 项" {
		t.Errorf("partial note %q", got)
	}
	whole := run("p3", enginehist.KindRestore, now)
	whole.RestoreOf, whole.Summary = "m", &enginehist.Totals{Items: 2}
	if got := RestoredNote(zh, moved, []enginehist.Run{whole, partial}); got != "已放回原处" {
		t.Errorf("whole note %q", got)
	}
	// Items put back one by one are not the whole run until the last of them.
	moved.Undo = &enginehist.UndoInfo{Items: 3}
	if got := RestoredNote(zh, moved, []enginehist.Run{whole}); got != "已放回 2 项" {
		t.Errorf("note after two of three %q", got)
	}
	if got := RestoredNote(zh, moved, []enginehist.Run{whole, partial}); got != "已放回原处" {
		t.Errorf("note after all three %q", got)
	}

	if text, view, d := RestoreToast(zh, app.RestoreOutcome{RunID: "x", Restored: 4}); text != "已放回原处 4 项" || view != "" || d != 6*time.Second {
		t.Errorf("toast %q %q %v", text, view, d)
	}
	if text, view, d := RestoreToast(zh, app.RestoreOutcome{RunID: "x", Restored: 1, Failed: 2}); text != "已放回 1 项，2 项没能放回" || view != "x" || d != 10*time.Second {
		t.Errorf("toast %q %q %v", text, view, d)
	}
	for out, want := range map[int]string{0: "已放回原处 1 项。这次操作没有写入历史。", 2: "已放回 1 项，2 项没能放回。这次操作没有写入历史。"} {
		if text, view, _ := RestoreToast(zh, app.RestoreOutcome{Restored: 1, Failed: out, NotRecorded: true}); text != want || view != "" {
			t.Errorf("not recorded: toast %q %q, want %q", text, view, want)
		}
	}
}

// TestRunTitles: a run about one thing is titled after it, and one about several, or one that does not say, after its kind.
func TestRunTitles(t *testing.T) {
	home := filepath.Join(string(filepath.Separator)+"Users", "me")
	catalog := []app.TaskView{{ID: "dns", Title: msg.Raw("刷新 DNS 缓存")}}
	moved := func(names ...string) enginehist.Run {
		r := run("s", enginehist.KindSpace, now)
		r.Summary = &enginehist.Totals{Items: len(names)}
		for _, n := range names {
			r.Lines = append(r.Lines, enginehist.Line{Path: filepath.Join(home, "Movies", n), Moved: true})
		}
		return r
	}
	uninstall := func(m msg.Msg) enginehist.Run {
		r := run("u", enginehist.KindUninstall, now)
		r.Lines = []enginehist.Line{{Msg: m, Text: "x"}}
		return r
	}
	tasks := func(ids ...string) enginehist.Run {
		r := run("m", enginehist.KindMaintenance, now)
		for _, id := range ids {
			r.Results = append(r.Results, taskresult.Result{TaskID: id, Outcome: taskresult.Applied})
		}
		return r
	}
	old := run("o", enginehist.KindSpace, now)
	old.Summary, old.Details = &enginehist.Totals{Items: 1}, []string{"已移到废纸篓：~/Movies/a.mov"}
	for _, c := range []struct {
		run  enginehist.Run
		want string
	}{
		{uninstall(msg.New("app.appMoved", msg.Args{"app": "Xcode"})), "卸载 Xcode"},
		{uninstall(msg.New("app.uninstallerRemoved", msg.Args{"app": "7-Zip"})), "卸载 7-Zip"},
		{uninstall(msg.Raw("已移到废纸篓")), "应用卸载"},
		{tasks("dns"), "刷新 DNS 缓存"},
		{tasks("dns", "icons"), "维护"},
		{tasks("gone"), "维护"},
		{moved("a.mov"), "a.mov"},
		{moved("a.mov", "b.mov"), "空间透视"},
		{old, "a.mov"},
	} {
		if got := RunTitle(zh, "zh-Hans", c.run, catalog, home); got != c.want {
			t.Errorf("RunTitle = %q, want %q", got, c.want)
		}
	}
}

// TestRunLines: a run shows the paths its Lines were recorded with, whatever their text reads like; one from before Lines existed has them read from its Details.
func TestRunLines(t *testing.T) {
	home := filepath.Join(string(filepath.Separator)+"Users", "me")
	in := func(rel string) string { return filepath.Join(home, filepath.FromSlash(rel)) }
	recorded := []enginehist.Line{
		{Text: "系统缓存：已清理 34 项"},
		{Text: "~/Caches/a：b：没有权限删除", Path: in("Caches/a：b")},
		{Text: "已移到废纸篓：~/Movies/a.mov", Path: in("Movies/a.mov"), Moved: true},
	}
	run := enginehist.Run{ID: "new", Details: enginehist.Texts(recorded), Lines: recorded}
	if got := RunLines(run, home); !reflect.DeepEqual(got, recorded) {
		t.Errorf("recorded lines %+v", got)
	}

	var old enginehist.Run
	line := `{"id":"old","kind":"space","startedAt":"2026-11-14T00:00:00Z","endedAt":"2026-11-14T00:00:00Z","results":null,"details":["已移到废纸篓：~/Movies/a.mov","~/Movies/b.mov：没有权限移动这个项目","另有 3 项未能处理"]}`
	if err := json.Unmarshal([]byte(line), &old); err != nil {
		t.Fatal(err)
	}
	want := []enginehist.Line{
		{Text: "已移到废纸篓：~/Movies/a.mov", Path: in("Movies/a.mov"), Moved: true},
		{Text: "~/Movies/b.mov：没有权限移动这个项目", Path: in("Movies/b.mov")},
		{Text: "另有 3 项未能处理"},
	}
	if got := RunLines(old, home); !reflect.DeepEqual(got, want) {
		t.Errorf("lines of an old run %+v", got)
	}
}

func TestDetailPath(t *testing.T) {
	home := filepath.Join(string(filepath.Separator)+"Users", "me")
	// An absolute path on every platform; a path from the root alone is not one on Windows.
	abs := filepath.Join(t.TempDir(), "Logs", "x.log")
	type want struct {
		path  string
		moved bool
	}
	for line, w := range map[string]want{
		"~/Library/Caches/x：文件正在使用，已跳过": {path: filepath.Join(home, "Library", "Caches", "x")},
		abs + "：没有权限":                   {path: abs},
		"系统缓存：已清理 34 项":                 {},
		"另有 3 项未能处理":                    {},
		"~：奇怪":                          {path: home},
		"~other/x：不是家目录":                {},
		"已移到废纸篓：~/Movies/a.mov":         {path: filepath.Join(home, "Movies", "a.mov"), moved: true},
	} {
		if path, moved := DetailPath(line, home); path != w.path || moved != w.moved {
			t.Errorf("DetailPath(%q) = %q, %v, want %q, %v", line, path, moved, w.path, w.moved)
		}
	}
	if got, _ := DetailPath("~/x：y", ""); got != "" {
		t.Errorf("without a home %q", got)
	}
}
