package maintenance

import (
	"testing"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/taskresult"
	"spruce/apps/spruce/internal/ui/pages/maintenance/locales"
)

func TestTextsInEnglish(t *testing.T) {
	const en = "en"
	tasks := []app.TaskView{{ID: "dns", Title: msg.Raw("Flush the DNS cache"), NeedsAdmin: true}, {ID: "icons", Title: msg.Raw("Rebuild the icon cache")}}
	m := locales.In(en)
	partial := r("icons", taskresult.Applied, "Takes effect after you log out")
	partial.Partial = true
	lines := TaskLines(en, []taskresult.Result{r("dns", taskresult.Skipped, "Maintenance was interrupted"), partial}, tasks)
	begun := ApplyProgress(RunProgress{Total: 2}, app.ProgressEvent{Kind: app.ProgressStarted, TaskID: "dns", Done: 0, Total: 2})
	for _, c := range []struct{ got, want string }{
		{m.Tasks(1), "1 task"},
		{m.Tasks(4), "4 tasks"},
		{LiveText(en, tasks, RunProgress{Total: 2}), "Maintaining the system… 2 tasks in total"},
		{CurrentTask(en, tasks, RunProgress{Total: 2}), "Preparing…"},
		{CurrentTask(en, tasks, begun), "Flush the DNS cache"},
		{LiveText(en, tasks, begun), "Flush the DNS cache · 0 of 2 done"},
		{DoneTitle(en, app.RunSummary{Results: []taskresult.Result{r("dns", taskresult.Applied, "")}}), "Maintenance complete"},
		{DoneTitle(en, app.RunSummary{Results: []taskresult.Result{r("dns", taskresult.Applied, "")}, Interrupted: true}), "Maintenance interrupted"},
		{DoneTitle(en, app.RunSummary{Results: []taskresult.Result{r("dns", taskresult.Skipped, "")}}), "Maintenance not completed"},
		{DoneTitle(en, app.RunSummary{Results: []taskresult.Result{r("dns", taskresult.Unchanged, ""), r("icons", taskresult.Failed, "")}}), "1 completed, 1 not completed"},
		{m.Interrupted(), "Maintenance was stopped partway. The tasks that didn't run make no changes to the system"},
		{m.AdminNote(), "Some tasks need administrator rights. Confirm in the authorization window the system shows"},
		{m.AccessNeeded(), "Full Disk Access is needed to optimize the Safari and Mail databases"},
		{StatusLabel(en, taskresult.Result{Outcome: taskresult.Unchanged}), "Nothing to do"},
		{StatusLabel(en, taskresult.Result{Outcome: taskresult.Unavailable}), "Unavailable"},
		{StatusLabel(en, taskresult.Result{Outcome: taskresult.Failed}), "Failed"},
		{lines[0].Title + "|" + lines[0].Status + "|" + lines[0].Message, "Flush the DNS cache|Skipped|Maintenance was interrupted"},
		{lines[1].Title + "|" + lines[1].Status + "|" + lines[1].Message, "Rebuild the icon cache|Partly done|Takes effect after you log out"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}
