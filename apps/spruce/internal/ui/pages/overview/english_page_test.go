package overview_test

import (
	"context"
	"strings"
	"testing"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/store/storefake"
)

// The page in English: the conclusion, a card, its confirmation and toast, and emptying the Trash.
func TestPageInEnglish(t *testing.T) {
	p := startIn(t, "en", newFakes(t), storefake.NewOverview(ready()))
	p.waitText("id:conclusion-label", "Estimated savings")
	for _, text := range []string{"Last checked: 5 minutes ago", "Macintosh HD · 88% used · 120 GB available of 1 TB", "Cleanup suggestions", "The Trash holds 2 GB, which is only freed once you empty it", "Browse by category", "Other checks", "CPU usage"} {
		p.WaitFor("text:"+text, wait)
	}
	p.waitText("id:rec-app-caches-act", "Delete…")
	p.waitText("id:rec-app-caches-badge", "Can't be undone")
	p.waitText("id:rec-installers-act", "Move to Trash")
	p.Press("id:rec-app-caches-act")
	p.WaitFor("id:rec-confirm", wait)
	if got := textOf(p.Find("id:rec-confirm")); !strings.Contains(got, "2 GB (2 items) will be deleted immediately, without going to the Trash. This can't be undone.") {
		t.Errorf("delete confirmation %q", got)
	}
	p.Press("id:confirm-cancel")
	p.WaitForGone("id:rec-confirm", wait)
	p.Press("id:rec-tool-npm-act")
	p.waitText("id:rec-confirm-message", "This will run npm cache clean --force. 清空 npm 下载的包 (about 1.3 GB). This can't be undone. If you stop it, the command that is running finishes first.")
	p.Press("id:confirm-cancel")
	p.WaitForGone("id:rec-confirm", wait)

	p.ov.TrashInfoValue = app.TrashInfo{Items: 42, Bytes: 2_100_000_000, Restorable: 3}
	p.Press("id:empty-trash")
	p.WaitFor("id:empty-trash-confirm >> text:42 items in the Trash (2.1 GB) will be permanently deleted and can't be recovered. Spruce moved 3 of them to the Trash; once it is emptied, those items can't be put back.", wait)
	p.Press("id:confirm-cancel")
	p.WaitForGone("id:empty-trash-confirm", wait)
}

// A clean that ends after the page is gone still says what it did in the app's language.
func TestToastAfterLeavingInEnglish(t *testing.T) {
	p := startIn(t, "en", newFakes(t), storefake.NewOverview(ready()))
	p.ov.CleanRelease = make(chan struct{})
	p.ov.OnClean = func(context.Context, cleanup.CleanRequest, app.CleanOrigin, func(cleanup.Progress)) (app.OverviewOutcome, error) {
		return app.OverviewOutcome{RunID: "r1", Undoable: true, NotUndoable: 1, Result: cleanup.CleanResult{Trashed: 600 * mb, Removed: 2}}, nil
	}
	p.Press("id:rec-installers-act")
	p.WaitUntil(wait, func() bool { return len(p.cleans()) == 1 })
	p.Post(func() { p.nav.Go(nav.Space) })
	p.WaitUntil(wait, func() bool { return !p.Exists("id:rec-installers") })
	close(p.ov.CleanRelease)
	p.ticking(func() bool { return p.toast() != nil })
	if got := p.toast().Text; got != "Moved 600 MB to the Trash, including 1 item that can't be undone" {
		t.Errorf("toast %q", got)
	}
}

// Another language while the page shows changes every text of it, and what the user opened stays open.
func TestLanguageChange(t *testing.T) {
	p := open(t, ready())
	p.Press("id:rec-app-caches-head")
	p.WaitFor("id:rec-app-caches-items", wait)
	p.waitText("id:rec-app-caches-act", "删除…")
	p.Post(func() { p.cx.SetLocale("en") })
	p.waitText("id:rec-app-caches-act", "Delete…")
	p.WaitFor("id:rec-app-caches-items", wait)
	p.Find("text:2 of 2 items selected · 2 GB")
	p.waitText("id:conclusion-label", "Estimated savings")
	p.Find("text:Other checks")
	for _, text := range []string{"清理建议", "按类别查看", "全选", "其他检查"} {
		if p.Exists("text:" + text) {
			t.Errorf("%q stays after the change to English", text)
		}
	}
	p.Post(func() { p.cx.SetLocale("zh-Hans") })
	p.waitText("id:rec-app-caches-act", "删除…")
	p.waitText("id:conclusion-label", "预计可释放")

	// The first check, too.
	p.set(app.OverviewState{Phase: app.OverviewChecking, Progress: &cleanup.Progress{Phase: cleanup.PhaseScanning}})
	p.WaitFor("id:check-progress", wait)
	p.Post(func() { p.cx.SetLocale("en") })
	p.waitText("id:conclusion-label", "Found so far")
	p.waitText("id:row-status-system-junk", "Waiting to start…")
}
