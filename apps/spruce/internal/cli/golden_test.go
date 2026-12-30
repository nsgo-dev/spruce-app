package cli

import (
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/taskresult"
	"spruce/apps/spruce/internal/engine/undo"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden files of the --json output")

// goldenScan is fixture with a browser's caches, a tool cache deleted for good and fixed scan times.
func goldenScan() cleanup.ScanResult {
	chrome, second := item("Library/Caches/Google/Chrome/Default/Cache", 700, 3, true), item("Library/Caches/Google/Chrome/Profile 1/Cache", 90, 3, true)
	chrome.Note, second.Note = msg.Raw("Google Chrome · Default"), msg.Raw("Google Chrome · Profile 1")
	chrome.Label, second.Label = "Google Chrome", "Google Chrome"
	yarn := item("Library/Caches/Yarn/v6", 310, 4, true)
	yarn.Newest = now.Add(-50 * time.Hour)
	res := cleanup.NewResult(append(fixture().Categories,
		cleanup.Category{ID: "system-junk:browser-caches", Title: msg.Raw("浏览器缓存"), Description: msg.Raw("浏览器保存的网页、脚本和图形缓存，不包括 Cookie、历史记录和登录信息"), Icon: "browser", Kind: cleanup.KindCache, Deletion: cleanup.DeletePermanent, Source: "system-junk", Items: []cleanup.Item{chrome, second}},
		cleanup.Category{ID: "dev-junk:tool-yarn", Title: msg.Raw("Yarn 缓存"), Description: msg.Raw("Yarn 下载的包，安装依赖时会重新下载"), Effect: msg.Raw("安装依赖时会重新下载"), Icon: "node", Kind: cleanup.KindDevCache, Deletion: cleanup.DeletePermanent, Source: "dev-junk", Items: []cleanup.Item{yarn}},
	), now)
	res.ScannedAt, res.Duration, res.Sources = now, 1500*time.Millisecond, fixture().Sources
	return res
}

// goldenRuns are runs of every shape the history holds: a clean with a failure, an uninstall, a move of 空间透视, maintenance results with and without a reason, and a restore.
func goldenRuns() []history.Run {
	rs := runs()
	rs[0].Details = []string{"命令行", "系统垃圾：已清理 3 项，1 项未能处理", tilde("Library/Caches/com.new") + "：文件正在使用，已跳过"}
	rs[0].Lines = []history.Line{{Text: rs[0].Details[0]}, {Text: rs[0].Details[1]}, {Text: rs[0].Details[2], Path: path("Library/Caches/com.new")}}
	rs[2].Results = []taskresult.Result{
		{TaskID: "databases", Outcome: taskresult.Skipped, Reason: taskresult.ReasonFullDiskAccess, Message: "需要为 Spruce 开启「完全磁盘访问权限」，开启后再运行一次", Duration: time.Second},
		{TaskID: "spotlight", Outcome: taskresult.Unchanged, Reason: taskresult.ReasonAlreadyDone, Message: "Spotlight 索引正常，无需修复", Duration: time.Second},
		{TaskID: "dns", Outcome: taskresult.Skipped, Reason: taskresult.ReasonSkipped, Message: "无法确认 VPN 是否已连接，为避免断线已跳过", Detail: "scutil"},
		{TaskID: "icons", Outcome: taskresult.Applied, Partial: true, Message: "已清除图标缓存，但未能重启图标服务和程序坞；注销并重新登录后生效"},
	}
	rs[3].Details = []string{tilde("Downloads/back.dmg") + "：原位置已有同名项目"}
	return append(rs, history.Run{ID: "20261111T090000Z-0005", Kind: history.KindSpace, StartedAt: now.Add(-97 * time.Hour), EndedAt: now.Add(-97 * time.Hour), Summary: &history.Totals{Trashed: 40 * mb, Items: 1, Failed: 1},
		Details: []string{"已移到废纸篓：" + tilde("Movies/a.mov"), tilde("Movies/b.mov") + "：已经不存在了"},
		Lines:   []history.Line{{Text: "已移到废纸篓：" + tilde("Movies/a.mov"), Path: path("Movies/a.mov"), Moved: true}, {Text: tilde("Movies/b.mov") + "：已经不存在了", Path: path("Movies/b.mov")}}})
}

// TestJSONIsUnchanged holds the --json output of every command that prints a scan or the history byte for byte: scripts read it, and what Spruce adds to its own records (what a deletion does, an item's name, a line's path, why a task did nothing) stays out of it.
func TestJSONIsUnchanged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the golden files hold macOS paths and wording")
	}
	const run = "20261115T090000Z-0001"
	for name, args := range map[string][]string{
		"scan":            {"scan", "--json"},
		"recommendations": {"recommendations", "--json"},
		"plan":            {"clean", "--dry-run", "--json"},
		"plan-named":      {"clean", "tool-pnpm", "tool-yarn", "--category", "dev-junk:artifact-node_modules", "--json"},
		"clean":           {"clean", "--yes", "--json"},
		"projects":        {"projects", "--json"},
		"history":         {"history", "--json"},
		"restore":         {"restore", run, "--json"},
		"restored":        {"restore", run, "--yes", "--json"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness()
			h.eng.scan, h.eng.runs = goldenScan(), goldenRuns()
			h.eng.restorable = map[string]bool{run: true}
			h.eng.entries = map[string]undo.Entry{run: entry()}
			h.eng.cleanRun = app.CleanRun{RunID: run, Undo: &history.UndoInfo{Items: 1, Bytes: 150 * mb}, Result: cleanup.CleanResult{Freed: 500 * mb, Trashed: 150 * mb, Removed: 3, StartedAt: now, Duration: time.Second,
				Failed:     []cleanup.Failure{{ItemID: "x", CategoryID: "system-junk:app-caches", Path: path("Library/Caches/com.new"), Reason: msg.Raw("文件正在使用，已跳过"), InUse: true}},
				Categories: []cleanup.CategoryOutcome{{CategoryID: "system-junk:app-caches", Title: msg.Raw("应用缓存"), Source: "system-junk", Removed: 1, Freed: 300 * mb, Failed: 1}}}}
			h.eng.restoreOut = app.RestoreOutcome{RunID: "20261115T100000Z-0009", Restored: 1, Failed: 1, Bytes: 200 * mb, Reasons: []msg.Msg{msg.Raw(tilde("Downloads/x.crdownload") + "：原位置已有同名项目")}}
			_, out, errOut := h.run(t, args...)
			decode(t, out)
			h.d.Language = "en"
			if _, english, _ := h.run(t, args...); english != out {
				t.Errorf("%q writes another output in English:\n%s", args, english)
			}
			file := filepath.Join("testdata", name+".json")
			if *updateGolden {
				if err := os.WriteFile(file, []byte(out), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if out != string(want) {
				t.Errorf("%q no longer writes %s (stderr %q); it writes:\n%s", args, file, errOut, out)
			}
		})
	}
}
