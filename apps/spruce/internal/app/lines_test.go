package app

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/uninstall"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
)

// checkLines checks that run was recorded with exactly want as its Lines and with the same text in its Details.
func checkLines(t *testing.T, run history.Run, want []history.Line) {
	t.Helper()
	got := slices.Clone(run.Lines)
	for i, l := range got {
		if engmsg.Stored(l.Msg) != l.Text {
			t.Errorf("line %d of %s says %+v beside %q", i, run.Kind, l.Msg, l.Text)
		}
		got[i].Msg = msg.Msg{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines of %s\n got %+v\nwant %+v", run.Kind, got, want)
	}
	if !slices.Equal(run.Details, history.Texts(want)) {
		t.Errorf("details of %s\n got %q\nwant %q", run.Kind, run.Details, history.Texts(want))
	}
}

// failuresIn returns n failures in dir and the lines the history shows for the first maxDetailFailures of them.
func failuresIn(home, dir string, n int) ([]cleanup.Failure, []history.Line) {
	var failed []cleanup.Failure
	var lines []history.Line
	for i := range n {
		// The path of one holds the separator of the sentence, which cannot be told apart once it is only text.
		name := fmt.Sprintf("x：%d", i)
		failed = append(failed, cleanup.Failure{Path: filepath.Join(home, dir, name), Reason: msg.Raw("没有权限删除")})
		if i < maxDetailFailures {
			lines = append(lines, history.Line{Text: filepath.Join("~", dir, name) + "：没有权限删除", Path: filepath.Join(home, dir, name)})
		}
	}
	return failed, lines
}

// TestLinesNameTheirPaths: every line a clean, a removal and a move from 磁盘空间 record carries the whole path it names, and only that line does.
func TestLinesNameTheirPaths(t *testing.T) {
	started := time.Date(2026, 11, 14, 2, 0, 0, 0, time.UTC)
	bin := binName()

	t.Run("clean", func(t *testing.T) {
		c, store, home := newTestCleanup(t)
		failed, lines := failuresIn(home, "Caches", maxDetailFailures+2)
		failed = append([]cleanup.Failure{{CategoryID: "dmg", Reason: msg.Raw("「磁盘映像」没有清理：检查结果可能已经变化，请重新检查后再清理")}}, failed...)
		RegisterCleaner(c, CleanerSystemJunk, &fakeScanner{clean: cleanup.CleanResult{
			Freed: 100, Removed: 2, Failed: failed, Partial: true, Interrupted: true, StartedAt: started,
			Categories: []cleanup.CategoryOutcome{{CategoryID: "caches", Title: msg.Raw("系统缓存"), Removed: 2, Freed: 100}},
		}})
		if _, err := c.Clean(t.Context(), CleanerSystemJunk, cleanup.CleanRequest{CategoryIDs: []string{"caches"}}, nil); err != nil {
			t.Fatal(err)
		}
		want := []history.Line{{Text: "系统缓存：已清理 2 项"}, {Text: "「磁盘映像」没有清理：检查结果可能已经变化，请重新检查后再清理"}}
		want = append(want, lines[:maxDetailFailures-1]...)
		want = append(want, history.Line{Text: "另有 3 项未能处理"}, history.Line{Text: "清理在中途停止，其余项目没有改动"})
		checkLines(t, store.appended[0], want)
	})

	t.Run("uninstall", func(t *testing.T) {
		eng := &fakeUninstallEngine{}
		u, store, home := newTestUninstall(t, eng)
		failed, lines := failuresIn(home, "Caches", maxDetailFailures+2)
		eng.result = uninstall.Result{App: "Foo", BundleRemoved: true, Clean: cleanup.CleanResult{
			Trashed: 300, Removed: 3, Failed: failed, Interrupted: true, StartedAt: started,
			Categories: []cleanup.CategoryOutcome{{CategoryID: "app", Removed: 1}, {CategoryID: "caches", Removed: 2, Failed: len(failed)}},
		}}
		if _, err := u.Remove(t.Context(), UninstallRequest{AppID: "a"}, nil); err != nil {
			t.Fatal(err)
		}
		want := []history.Line{{Text: "已将「Foo」移到" + bin}, {Text: "「Foo」的相关文件：已移到" + bin + " 2 项"}, {Text: "「Foo」的相关文件：22 项未能处理"}}
		want = append(append(want, lines...), history.Line{Text: "另有 2 项未能处理"}, history.Line{Text: "卸载在中途停止，其余项目没有改动"})
		checkLines(t, store.appended[0], want)

		eng.runner = uninstall.UninstallerResult{App: "Foo", Removed: true, Waited: true}
		if _, err := u.RunUninstaller(t.Context(), "a", nil); err != nil {
			t.Fatal(err)
		}
		checkLines(t, store.appended[1], []history.Line{{Text: "已运行「Foo」的卸载程序，它已从已安装的程序中移除"}})
	})

	t.Run("space", func(t *testing.T) {
		f := newSpaceFixture(t)
		failed, lines := failuresIn(f.home, "Movies", maxDetailFailures+2)
		res := SpaceTrashResult{Items: maxDetailFailures + 1}
		for _, fl := range failed {
			res.Failed = append(res.Failed, SpaceFailure{Path: fl.Path, Reason: fl.Reason})
		}
		var moved []string
		var want []history.Line
		for i := range res.Items {
			name := fmt.Sprintf("%d.mov", i)
			moved = append(moved, filepath.Join(f.home, "Movies", name))
			if i < maxDetailFailures {
				want = append(want, history.Line{Text: "已移到" + bin + "：" + filepath.Join("~", "Movies", name), Path: moved[i], Moved: true})
			}
		}
		if !f.svc.record("r1", started, res, moved, nil) {
			t.Fatal("not recorded")
		}
		want = append(append(want, history.Line{Text: "另有 1 项已移到" + bin}), lines...)
		checkLines(t, f.store.appended[0], append(want, history.Line{Text: "另有 2 项未能处理"}))
	})
}

// TestLinesInEnglish: what a clean and an uninstall record can be read in English later, beside the text in Simplified Chinese.
func TestLinesInEnglish(t *testing.T) {
	trash := format.In("en").Trash()
	english := func(run history.Run) []string {
		var out []string
		for _, l := range run.Lines {
			out = append(out, engmsg.Line("en", l))
		}
		return out
	}

	c, store, home := newTestCleanup(t)
	RegisterCleaner(c, CleanerSystemJunk, &fakeScanner{clean: cleanup.CleanResult{
		Freed: 100, Removed: 2, Partial: true, Interrupted: true, Failed: []cleanup.Failure{{Path: filepath.Join(home, "x"), Reason: msg.New("app.moveDenied", nil)}},
		Categories: []cleanup.CategoryOutcome{{CategoryID: "caches", Title: msg.Raw("Caches"), Removed: 2, Freed: 100}},
	}})
	if _, err := c.Clean(t.Context(), CleanerSystemJunk, cleanup.CleanRequest{CategoryIDs: []string{"caches"}}, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := english(store.appended[0]), []string{"Caches: cleaned 2 items", filepath.Join("~", "x") + ": No permission to move this item", "Cleaning stopped partway; the remaining items weren't changed"}; !slices.Equal(got, want) {
		t.Errorf("clean\n got %q\nwant %q", got, want)
	}

	eng := &fakeUninstallEngine{result: uninstall.Result{App: "Foo", BundleRemoved: true, Clean: cleanup.CleanResult{Trashed: 300, Removed: 2,
		Categories: []cleanup.CategoryOutcome{{CategoryID: "app", Removed: 1}, {CategoryID: "caches", Removed: 1}}}}}
	u, store, _ := newTestUninstall(t, eng)
	if _, err := u.Remove(t.Context(), UninstallRequest{AppID: "a"}, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := english(store.appended[0]), []string{"Moved “Foo” to the " + trash, "Files related to “Foo”: moved 1 item to the " + trash}; !slices.Equal(got, want) {
		t.Errorf("uninstall\n got %q\nwant %q", got, want)
	}
}

// binName is what the history calls the Trash.
func binName() string { return format.In("zh-Hans").Trash() }
