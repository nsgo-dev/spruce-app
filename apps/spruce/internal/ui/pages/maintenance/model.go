package maintenance

import (
	"slices"
	"strings"
	"time"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/engine/taskresult"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/pages/maintenance/locales"
)

// fullDiskAccessTasks are the tasks that read other apps' data under ~/Library and so need Full Disk Access on macOS. The Windows catalog has none of these IDs.
var fullDiskAccessTasks = map[string]bool{"databases": true}

// NeedsFullDiskAccess reports whether the task with ID id needs Full Disk Access.
func NeedsFullDiskAccess(id string) bool { return fullDiskAccessTasks[id] }

// OKCount counts the tasks that need nothing more (IsIssue): they applied their change, or found nothing to change.
func OKCount(results []taskresult.Result) int {
	n := 0
	for _, r := range results {
		if !IsIssue(r) {
			n++
		}
	}
	return n
}

// Last is how a task ended the last time it ran.
type Last struct {
	Result taskresult.Result
	At     time.Time
}

// LastResults finds how each task ended last among runs, newest first.
func LastResults(runs []history.Run) map[string]Last {
	last := map[string]Last{}
	for _, run := range runs {
		for _, r := range run.Results {
			if _, ok := last[r.TaskID]; !ok {
				last[r.TaskID] = Last{Result: r, At: run.EndedAt}
			}
		}
	}
	return last
}

// IsIssue reports whether a result needs the user's attention: it did not complete, or it completed only in part and its message says what is left.
func IsIssue(r taskresult.Result) bool {
	switch r.Outcome {
	case taskresult.Unchanged:
		return false
	case taskresult.Applied:
		return r.Partial
	}
	return true
}

// Unfinished returns the IDs of the tasks a run did not finish and that running again may finish: those needing attention, but for a task this computer does not have and for an admin task stopped while it may still be running as root.
func Unfinished(results []taskresult.Result) []string {
	var ids []string
	for _, r := range results {
		if IsIssue(r) && r.Outcome != taskresult.Unavailable && !maintenance.MayStillRun(r) {
			ids = append(ids, r.TaskID)
		}
	}
	return ids
}

// TaskLine is one task of a run, as the done card and 操作历史 list it.
type TaskLine struct {
	TaskID string
	Title  string
	// Status is how the task ended (StatusLabel): 已完成, 部分完成, 无需处理, 已跳过, 不可用 or 失败.
	Status string
	// Message is the task's own sentence, without a closing 「，{Status}」 that repeats the status (taskMessage).
	Message string
	// Attention is set when the task needs the user's attention (IsIssue).
	Attention bool
}

// StatusLabel names how a maintenance task ended.
func StatusLabel(lang string, r taskresult.Result) string {
	m := locales.In(lang)
	switch r.Outcome {
	case taskresult.Applied:
		if r.Partial {
			return m.StatusPartial()
		}
		return m.StatusDone()
	case taskresult.Unchanged:
		return m.StatusUnchanged()
	case taskresult.Skipped:
		return m.StatusSkipped()
	case taskresult.Unavailable:
		return m.StatusUnavailable()
	case taskresult.Failed:
		return m.StatusFailed()
	}
	return string(r.Outcome)
}

// TaskLines lists a run's tasks in lang with those needing attention first, each part in catalog order. A task that is not in this build's catalog shows its ID.
func TaskLines(lang string, results []taskresult.Result, catalog []app.TaskView) []TaskLine {
	titles := make(map[string]string, len(catalog))
	order := make(map[string]int, len(catalog))
	for i, t := range catalog {
		titles[t.ID] = engmsg.Render(lang, t.Title)
		order[t.ID] = i
	}
	rank := func(r taskresult.Result) int {
		pos, ok := order[r.TaskID]
		if !ok {
			pos = len(catalog)
		}
		if IsIssue(r) {
			return pos
		}
		return len(catalog) + 1 + pos
	}
	sorted := slices.Clone(results)
	slices.SortStableFunc(sorted, func(a, b taskresult.Result) int { return rank(a) - rank(b) })
	lines := make([]TaskLine, len(sorted))
	for i, r := range sorted {
		title, ok := titles[r.TaskID]
		if !ok {
			title = r.TaskID
		}
		lines[i] = TaskLine{TaskID: r.TaskID, Title: title, Status: StatusLabel(lang, r), Message: taskMessage(lang, r), Attention: IsIssue(r)}
	}
	return lines
}

// taskMessage is the sentence shown beside the status. A result with a Reason never repeats its status, so it is shown as it is; only one without, as records of older builds are, loses an ending that is the status itself: 「Safari 仍在运行，已跳过」 under 已跳过 says it twice. Those records are in Simplified Chinese whatever the language shown.
func taskMessage(lang string, r taskresult.Result) string {
	text := engmsg.Result(lang, r)
	if r.Reason != "" {
		return text
	}
	return strings.TrimSuffix(text, "，"+StatusLabel("zh-Hans", r))
}

// DoneTitle is the done card's heading. It says 维护完成 only when no task needs attention.
func DoneTitle(lang string, s app.RunSummary) string {
	m, done := locales.In(lang), OKCount(s.Results)
	switch {
	case s.Interrupted:
		return m.DoneInterrupted()
	case done == 0:
		return m.DoneNothing()
	case done < len(s.Results):
		return m.DoneSome(done, len(s.Results)-done)
	}
	return m.DoneTitle()
}

// FullDiskAccessBlocked reports whether a run left a task undone because Full Disk Access was missing, so the done card offers 去授权. A skip for another reason, such as Safari still running, does not count.
func FullDiskAccessBlocked(results []taskresult.Result) bool {
	return slices.ContainsFunc(results, func(r taskresult.Result) bool { return r.Reason == taskresult.ReasonFullDiskAccess })
}

// RunProgress is how far a run got.
type RunProgress struct {
	// Current is the task that started last, "" before the first.
	Current string
	// Finished holds the IDs of the tasks that finished.
	Finished    map[string]bool
	Done, Total int
}

// ApplyProgress returns p after ev.
func ApplyProgress(p RunProgress, ev app.ProgressEvent) RunProgress {
	if ev.Kind == app.ProgressStarted {
		p.Current, p.Done, p.Total = ev.TaskID, ev.Done, ev.Total
		return p
	}
	finished := make(map[string]bool, len(p.Finished)+1)
	for id := range p.Finished {
		finished[id] = true
	}
	finished[ev.TaskID] = true
	p.Finished, p.Done, p.Total = finished, ev.Done, ev.Total
	return p
}

// total is the run's task count: the progress's, or the selection's before the first event.
func total(tasks []app.TaskView, p RunProgress) int {
	if p.Total > 0 {
		return p.Total
	}
	return len(tasks)
}

// CurrentTask names the task a run is at, or says 正在准备… before the first one starts.
func CurrentTask(lang string, tasks []app.TaskView, p RunProgress) string {
	for _, t := range tasks {
		if t.ID == p.Current {
			return engmsg.Render(lang, t.Title)
		}
	}
	return locales.In(lang).Preparing()
}

// LiveText is what the page's status line announces while a run goes on, e.g. "刷新 DNS 缓存 · 已完成 1/5".
func LiveText(lang string, tasks []app.TaskView, p RunProgress) string {
	if p.Current == "" {
		return locales.In(lang).RunningLive(total(tasks, p))
	}
	return locales.In(lang).RunningTask(CurrentTask(lang, tasks, p), p.Done, total(tasks, p))
}

// AwaitingAdmin reports whether an admin task has yet to finish: admin tasks run first, together behind one system prompt, so until they finish the user may have a prompt to answer.
func AwaitingAdmin(tasks []app.TaskView, p RunProgress) bool {
	return slices.ContainsFunc(tasks, func(t app.TaskView) bool { return t.NeedsAdmin && !p.Finished[t.ID] })
}
