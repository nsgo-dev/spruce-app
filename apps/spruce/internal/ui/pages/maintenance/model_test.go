package maintenance

import (
	"reflect"
	"strings"
	"testing"

	"spruce/apps/spruce/internal/app"
	enginemaint "spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/taskresult"
	"spruce/apps/spruce/internal/engmsg"
)

// zh is the language the expectations are in.
const zh = "zh-Hans"

func r(id string, o taskresult.Outcome, msg string) taskresult.Result {
	return taskresult.Result{TaskID: id, Outcome: o, Message: msg}
}

func TestFormatEstimate(t *testing.T) {
	for s, want := range map[int]string{0: "0 分钟", 59: "不到 1 分钟", 60: "约 1 分钟", 89: "约 1 分钟", 90: "约 2 分钟"} {
		if got := FormatEstimate(zh, s); got != want {
			t.Errorf("FormatEstimate(%d) = %q, want %q", s, got, want)
		}
	}
}

func TestTaskLines(t *testing.T) {
	catalog := []app.TaskView{{ID: "dns", Title: msg.Raw("刷新 DNS 缓存")}, {ID: "icons", Title: msg.Raw("重建图标缓存")}, {ID: "databases", Title: msg.Raw("优化应用数据库")}}
	partial := r("icons", taskresult.Applied, "注销后生效")
	partial.Partial = true
	lines := TaskLines("zh-Hans", []taskresult.Result{
		r("dns", taskresult.Applied, "已刷新 DNS 缓存"),
		partial,
		r("databases", taskresult.Skipped, "Safari 仍在运行，已跳过"),
		r("gone", taskresult.Unavailable, "这台电脑上没有这项"),
	}, catalog)
	var got []string
	for _, l := range lines {
		got = append(got, strings.Join([]string{l.Title, l.Status, l.Message}, "|")+map[bool]string{true: "|!", false: ""}[l.Attention])
	}
	want := []string{
		"重建图标缓存|部分完成|注销后生效|!",
		"优化应用数据库|已跳过|Safari 仍在运行|!",
		"gone|不可用|这台电脑上没有这项|!",
		"刷新 DNS 缓存|已完成|已刷新 DNS 缓存",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TaskLines = %q", got)
	}
}

// TestEveryStatus: each sentence the tasks end with is shown whole beside its status, the same whether the result carries a Reason or is a record from before they did.
func TestEveryStatus(t *testing.T) {
	for _, c := range []struct {
		outcome taskresult.Outcome
		reason  taskresult.Reason
		msg     string
		status  string
	}{
		{taskresult.Unchanged, taskresult.ReasonAlreadyDone, "应用数据库已经很紧凑，无需优化", "无需处理"},
		{taskresult.Unchanged, taskresult.ReasonAlreadyDone, "没有找到需要优化的应用数据库", "无需处理"},
		{taskresult.Unchanged, taskresult.ReasonAlreadyDone, "Spotlight 索引正常，无需修复", "无需处理"},
		{taskresult.Unchanged, taskresult.ReasonAlreadyDone, "没有发现失效的「打开方式」记录", "无需处理"},
		{taskresult.Unchanged, taskresult.ReasonAlreadyDone, "没有需要清除的缩略图缓存", "无需处理"},
		{taskresult.Unchanged, taskresult.ReasonAlreadyDone, "Windows 搜索服务运行正常", "无需处理"},
		{taskresult.Unchanged, taskresult.ReasonAlreadyDone, "Windows 搜索服务正在启动", "无需处理"},
		{taskresult.Skipped, taskresult.ReasonSkipped, "VPN 已连接，为避免断线已跳过；断开 VPN 后再运行一次", "已跳过"},
		{taskresult.Skipped, taskresult.ReasonSkipped, "无法确认 VPN 是否已连接，为避免断线已跳过", "已跳过"},
		{taskresult.Skipped, taskresult.ReasonSkipped, "Safari 仍在运行，已跳过；退出后再运行一次", "已跳过"},
		{taskresult.Skipped, taskresult.ReasonSkipped, "Safari 的数据库正被占用，已跳过；稍后再运行一次", "已跳过"},
		{taskresult.Skipped, taskresult.ReasonSkipped, "磁盘空间不足，未优化 Safari 的数据库", "已跳过"},
		{taskresult.Skipped, taskresult.ReasonSkipped, "Spotlight 索引状态正在变化，未做改动；稍后再运行一次", "已跳过"},
		{taskresult.Skipped, taskresult.ReasonSkipped, "Windows 搜索服务正在停止，请稍后再运行一次", "已跳过"},
		{taskresult.Skipped, taskresult.ReasonSkipped, "维护已中断，未执行", "已跳过"},
		{taskresult.Skipped, taskresult.ReasonSkipped, "已取消管理员授权，未执行", "已跳过"},
		{taskresult.Skipped, taskresult.ReasonUncertain, engmsg.Stored(enginemaint.StoppedUncertain), "已跳过"},
		{taskresult.Applied, "", "已刷新 DNS 缓存", "已完成"},
		{taskresult.Failed, "", "刷新失败", "失败"},
	} {
		if !c.reason.Valid() {
			t.Errorf("reason %q is not valid", c.reason)
		}
		for _, reason := range []taskresult.Reason{c.reason, ""} {
			res := r("dns", c.outcome, c.msg)
			res.Reason = reason
			if l := TaskLines("zh-Hans", []taskresult.Result{res}, nil)[0]; l.Status != c.status || l.Message != c.msg {
				t.Errorf("reason %q: %q | %q, want %q | %q", reason, l.Status, l.Message, c.status, c.msg)
			}
		}
	}
	// Only a record without a Reason has an ending taken off: one with it is shown as the task wrote it.
	res := r("dns", taskresult.Skipped, "Safari 仍在运行，已跳过")
	res.Reason = taskresult.ReasonSkipped
	if l := TaskLines("zh-Hans", []taskresult.Result{res}, nil)[0]; l.Message != res.Message {
		t.Errorf("message with a reason %q", l.Message)
	}
}

func TestStatusLabels(t *testing.T) {
	for o, want := range map[taskresult.Outcome]string{taskresult.Unchanged: "无需处理", taskresult.Failed: "失败", "odd": "odd"} {
		if got := StatusLabel(zh, taskresult.Result{Outcome: o}); got != want {
			t.Errorf("StatusLabel(%s) = %q", o, got)
		}
	}
}

func TestUnfinished(t *testing.T) {
	partial := r("b", taskresult.Applied, "另有 2 个未能清除")
	partial.Partial = true
	uncertain := r("g", taskresult.Skipped, engmsg.Stored(enginemaint.StoppedUncertain))
	uncertain.Reason = taskresult.ReasonUncertain
	got := Unfinished([]taskresult.Result{r("a", taskresult.Applied, "好"), partial, r("c", taskresult.Unchanged, ""), r("d", taskresult.Skipped, "取消"),
		r("e", taskresult.Unavailable, "没有"), r("f", taskresult.Failed, "坏"), uncertain})
	if !reflect.DeepEqual(got, []string{"b", "d", "f"}) {
		t.Errorf("Unfinished = %q", got)
	}
}

func TestFullDiskAccessBlocked(t *testing.T) {
	fda := r("databases", taskresult.Skipped, "")
	fda.Reason = taskresult.ReasonFullDiskAccess
	if !FullDiskAccessBlocked([]taskresult.Result{fda}) {
		t.Error("a skip for the permission does not count")
	}
	for _, other := range []taskresult.Result{
		r("databases", taskresult.Skipped, "Safari 仍在运行，已跳过"), r("databases", taskresult.Unavailable, ""),
		r("databases", taskresult.Failed, ""), r("dns", taskresult.Skipped, ""),
	} {
		if FullDiskAccessBlocked([]taskresult.Result{other}) {
			t.Errorf("%+v counts as blocked by the permission", other)
		}
	}
}

func TestDoneTitle(t *testing.T) {
	s := app.RunSummary{Results: []taskresult.Result{r("a", taskresult.Applied, "好"), r("b", taskresult.Skipped, "取消")}, Applied: 1, Skipped: 1}
	if DoneTitle(zh, s) != "维护完成" || OKCount(s) != 1 {
		t.Errorf("title %q, ok %d", DoneTitle(zh, s), OKCount(s))
	}
	s.Interrupted = true
	if DoneTitle(zh, s) != "维护已中断" {
		t.Errorf("interrupted: %q", DoneTitle(zh, s))
	}
	if DoneTitle(zh, app.RunSummary{Skipped: 1}) != "维护未完成" {
		t.Error("nothing done")
	}
}

func TestProgress(t *testing.T) {
	tasks := []app.TaskView{{ID: "dns", Title: msg.Raw("刷新 DNS 缓存"), NeedsAdmin: true}, {ID: "icons", Title: msg.Raw("重建图标缓存"), NeedsAdmin: true}, {ID: "ql", Title: msg.Raw("刷新 QuickLook 预览")}}
	p := RunProgress{Total: 3}
	if LiveText(zh, tasks, p) != "正在维护系统…，共 3 项任务" || RunStatusText(zh, tasks, p) != "正在准备…" || !AwaitingAdmin(tasks, p) {
		t.Errorf("before: %q %q", LiveText(zh, tasks, p), RunStatusText(zh, tasks, p))
	}
	p = ApplyProgress(p, app.ProgressEvent{Kind: app.ProgressStarted, TaskID: "dns", Done: 0, Total: 3})
	if RunStatusText(zh, tasks, p) != "刷新 DNS 缓存 · 已完成 0/3" || LiveText(zh, tasks, p) != RunStatusText(zh, tasks, p) {
		t.Errorf("started: %q", RunStatusText(zh, tasks, p))
	}
	before := p
	p = ApplyProgress(p, app.ProgressEvent{Kind: app.ProgressFinished, TaskID: "dns", Done: 1, Total: 3})
	p = ApplyProgress(p, app.ProgressEvent{Kind: app.ProgressFinished, TaskID: "icons", Done: 2, Total: 3})
	if AwaitingAdmin(tasks, p) || len(before.Finished) != 0 {
		t.Errorf("admin tasks finished but still awaiting, or the old progress changed: %+v %+v", p, before)
	}
	if RunSub(zh, tasks, p) != "共 3 项任务，不会动你的文档和照片" {
		t.Errorf("sub %q", RunSub(zh, tasks, p))
	}
}
