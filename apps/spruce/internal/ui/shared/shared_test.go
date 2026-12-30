package shared

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit/kittest"
	"spruce/apps/spruce/internal/ui/shared/locales"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

func TestAlertTitle(t *testing.T) {
	a := health.Alert{Name: "Xcode", CPUPercent: 47.6, Duration: 12*time.Minute + 40*time.Second}
	if got := AlertTitle("zh-Hans", a); got != "Xcode 已经持续占用 48% CPU 有 12 分钟" {
		t.Errorf("AlertTitle = %q", got)
	}
	a.Duration = 20 * time.Second
	if got := AlertTitle("zh-Hans", a); got != "Xcode 已经持续占用 48% CPU 有 1 分钟" {
		t.Errorf("short alert = %q", got)
	}
}

func TestAlertSub(t *testing.T) {
	mac := monitorFor("zh-Hans", "darwin")
	if got := AlertSub("zh-Hans", 0, mac); got != "如果不是你正在用它，可以在活动监视器里看看。高占用提醒不会自动结束进程。" {
		t.Errorf("mac = %q", got)
	}
	win := monitorFor("zh-Hans", "windows")
	if got := AlertSub("zh-Hans", 2, win); got != "另有 2 个进程也在高占用。占用按单个处理器核心计算，任务管理器按全部核心显示，数值会更低。如果不是你正在用它，可以在任务管理器里看看。高占用提醒不会自动结束进程。" {
		t.Errorf("windows = %q", got)
	}
}

func TestNeedsFullDiskAccess(t *testing.T) {
	for st, want := range map[maintenance.PermissionState]bool{
		maintenance.PermissionDenied: true, maintenance.PermissionUnknown: true,
		maintenance.PermissionGranted: false, maintenance.PermissionNotRequired: false, "": false,
	} {
		if got := NeedsFullDiskAccess(st); got != want {
			t.Errorf("NeedsFullDiskAccess(%q) = %v", st, got)
		}
	}
}

func TestLastCleanText(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.Local)
	run := history.Run{EndedAt: now.Add(-72 * time.Hour), Summary: &history.Totals{Freed: 1_200_000_000, Trashed: 3_000_000}}
	want := "上次清理：3天前，释放 " + format.Bytes(1_200_000_000) + "，移到" + format.In("zh-Hans").Trash() + " " + format.Bytes(3_000_000)
	if got := LastCleanText("zh-Hans", run, now); got != want {
		t.Errorf("LastCleanText = %q, want %q", got, want)
	}
	if got := LastCleanText("zh-Hans", history.Run{StartedAt: now.Add(-time.Minute * 5)}, now); got != "上次清理：5分钟前" {
		t.Errorf("without summary = %q", got)
	}
}

func TestAlertInEnglish(t *testing.T) {
	a := health.Alert{Name: "Xcode", CPUPercent: 47.6, Duration: 12 * time.Minute}
	if got := AlertTitle("en", a); got != "Xcode has used 48% CPU for 12 minutes" {
		t.Errorf("title = %q", got)
	}
	a.Duration = time.Minute
	if got := AlertTitle("en", a); got != "Xcode has used 48% CPU for 1 minute" {
		t.Errorf("title after a minute = %q", got)
	}
	const tail = "If you aren't using it, take a look in Activity Monitor. High CPU alerts never end a process on their own."
	for others, want := range map[int]string{0: tail, 1: "1 other process is using a lot of CPU as well. " + tail, 3: "3 other processes are using a lot of CPU as well. " + tail} {
		if got := AlertSub("en", others, monitorFor("en", "darwin")); got != want {
			t.Errorf("%d others = %q, want %q", others, got, want)
		}
	}
	want := "1 other process is using a lot of CPU as well. Usage is measured against a single processor core. Task Manager measures against all cores and shows lower figures. If you aren't using it, take a look in Task Manager. High CPU alerts never end a process on their own."
	if got := AlertSub("en", 1, monitorFor("en", "windows")); got != want {
		t.Errorf("windows = %q, want %q", got, want)
	}
}

func TestLastCleanTextInEnglish(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.Local)
	run := history.Run{EndedAt: now.Add(-72 * time.Hour), Summary: &history.Totals{Freed: 1_200_000_000, Trashed: 3_000_000}}
	want := "Last cleanup: 3 days ago, " + format.Bytes(1_200_000_000) + " freed, " + format.Bytes(3_000_000) + " moved to the " + format.In("en").Trash()
	if got := LastCleanText("en", run, now); got != want {
		t.Errorf("LastCleanText = %q, want %q", got, want)
	}
}

// What clearing the history loses is said in full, with the number of records when the caller knows it.
func TestClearHistoryInEnglish(t *testing.T) {
	const rest = " Only the records are deleted: cleanups and maintenance already done aren't undone or changed. Items moved to the Trash earlier can no longer be put back from here, and the recorded space changes and the result of the last check are deleted as well."
	msgs := locales.In("en")
	for got, want := range map[string]string{
		msgs.ClearHistoryCount(1, "Trash"):    "This deletes 1 history record and can't be undone." + rest,
		msgs.ClearHistoryCount(1234, "Trash"): "This deletes all 1,234 history records and can't be undone." + rest,
		msgs.ClearHistoryAll("Trash"):         "This deletes all history records and can't be undone." + rest,
	} {
		if got != want {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}
}

func TestClearHistoryDialogInEnglish(t *testing.T) {
	for locale, texts := range map[string][]string{"en": {"Clear history?", "Cancel", "Clear"}, "zh-Hans": {"清空操作历史？", "取消", "清空"}, "en-XA": nil} {
		fakes := storefake.New(t.TempDir())
		a := testlang.Start(t, func(cx *core.Scope) core.Node {
			storefake.Provide(cx, fakes.Deps())
			return ClearHistoryDialog{Open: func() bool { return true }, Count: func() int { return 3 }}
		}, nsgotest.Locale(locale), nsgotest.Size(960, 680))
		a.WaitFor("id:clear-dialog", 5*time.Second)
		for _, text := range texts {
			if !a.Exists("text:" + text) {
				t.Errorf("%s: the dialog does not say %q", locale, text)
			}
		}
		a.Advance(time.Second)
		kittest.Fits(t, a, "id:clear-dialog", 960)
	}
}
