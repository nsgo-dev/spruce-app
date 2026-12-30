package overview

import (
	"strings"
	"testing"
	"time"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/advice"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/growth"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/ui/pages/overview/locales"
)

// en is the language of the expectations in this file.
const en = "en"

// said is a text and what it has to be.
type said struct{ name, got, want string }

func check(t *testing.T, all []said) {
	t.Helper()
	for _, s := range all {
		if s.got != s.want {
			t.Errorf("%s\n got %q\nwant %q", s.name, s.got, s.want)
		}
	}
}

// Every confirmation says how many items of what size, that they are deleted at once or go to the Recycle Bin, and the command it runs, for one item and for several.
func TestConfirmationsInEnglish(t *testing.T) {
	skipOnWindows(t)
	r := advice.Recommendation{Title: msg.Raw("Xcode build cache"), Effect: msg.Raw("The next build takes longer")}
	one, some := DeleteConfirm(en, r, 1, 17_200_000_000), DeleteConfirm(en, r, 1234, 2e9)
	bare := DeleteConfirm(en, advice.Recommendation{Title: msg.Raw("Logs")}, 2, 1e9)
	c := CommandConfirm(en, "brew cleanup -s --prune=all", "Removes the downloaded packages", 2e9)
	bin, bins := RecycleConfirm(en, advice.Recommendation{Title: msg.Raw("Old installers")}, 1, 1e9), RecycleConfirm(en, advice.Recommendation{Title: msg.Raw("Old installers")}, 3, 2_100_000_000)
	check(t, []said{
		{"delete title", one.Title, "Delete “Xcode build cache”?"},
		{"delete one", one.Message, "17.2 GB (1 item) will be deleted immediately, without going to the Trash. This can't be undone. The next build takes longer."},
		{"delete several", some.Message, "2 GB (1,234 items) will be deleted immediately, without going to the Trash. This can't be undone. The next build takes longer."},
		{"delete without an effect", bare.Message, "1 GB (2 items) will be deleted immediately, without going to the Trash. This can't be undone."},
		{"delete button", one.ConfirmLabel, "Delete"},
		{"command title", c.Title, "Run brew cleanup?"},
		{"command", c.Message + c.Command + c.After, "This will run brew cleanup -s --prune=all. Removes the downloaded packages (about 2 GB). This can't be undone. If you stop it, the command that is running finishes first."},
		{"command itself", c.Command, "brew cleanup -s --prune=all"},
		{"command button", c.ConfirmLabel, "Run"},
		{"recycle title", bin.Title, "Move “Old installers” to the Recycle Bin?"},
		{"recycle one", bin.Message, "1 GB (1 item) will be moved to the Recycle Bin. You can restore it from the Recycle Bin if needed."},
		{"recycle several", bins.Message, "2.1 GB (3 items) will be moved to the Recycle Bin. You can restore them from the Recycle Bin if needed."},
		{"recycle button", bin.ConfirmLabel, "Move to Recycle Bin"},
	})
	if !one.Danger || !c.Danger || bin.Danger {
		t.Errorf("danger: delete %v, command %v, recycle %v", one.Danger, c.Danger, bin.Danger)
	}
}

// The command stands whole between the two texts around it in every language, the pseudo one that marks every argument included.
func TestCommandStaysWhole(t *testing.T) {
	const command = "npm cache clean --force"
	for _, lang := range []string{zh, en, "en-XA"} {
		c := CommandConfirm(lang, command, "x", 1e9)
		if c.Command != command || c.Message == "" || c.After == "" || strings.Contains(c.Message+c.After, commandMark) || strings.Contains(c.Message+c.After, command) {
			t.Errorf("%s: %+v", lang, c)
		}
	}
}

func TestEmptyTrashInEnglish(t *testing.T) {
	m := locales.In(en)
	check(t, []said{
		{"title", m.EmptyTrashTitle("Trash"), "Empty the Trash?"},
		{"unknown", m.EmptyTrashAll("Recycle Bin"), "Everything in the Recycle Bin will be permanently deleted and can't be recovered."},
		{"one", m.EmptyTrash(1, "Trash", "2 GB"), "1 item in the Trash (2 GB) will be permanently deleted and can't be recovered."},
		{"several", m.EmptyTrash(42, "Trash", "2 GB"), "42 items in the Trash (2 GB) will be permanently deleted and can't be recovered."},
		{"one to put back", m.EmptyTrashRestorable(42, "Trash", "2 GB", 1), "42 items in the Trash (2 GB) will be permanently deleted and can't be recovered. Spruce moved 1 of them to the Trash; once it is emptied, that item can't be put back."},
		{"several to put back", m.EmptyTrashRestorable(42, "Trash", "2 GB", 3), "42 items in the Trash (2 GB) will be permanently deleted and can't be recovered. Spruce moved 3 of them to the Trash; once it is emptied, those items can't be put back."},
	})
}

func TestCleanToastInEnglish(t *testing.T) {
	skipOnWindows(t)
	inUse, failed := cleanup.Failure{ItemID: "u", InUse: true}, cleanup.Failure{ItemID: "f"}
	toast := func(a advice.Action, canUndo bool, out app.OverviewOutcome) string {
		return CleanToast(en, a, out, canUndo).Text
	}
	check(t, []said{
		{"trash", toast(advice.ActionTrash, true, app.OverviewOutcome{Result: cleanup.CleanResult{Trashed: 3_100_000_000}}), "Moved 3.1 GB to the Trash"},
		{"trash, one that stays", toast(advice.ActionTrash, true, app.OverviewOutcome{NotUndoable: 1, Result: cleanup.CleanResult{Trashed: 1e9}}), "Moved 1 GB to the Trash, including 1 item that can't be undone"},
		{"trash, several that stay", toast(advice.ActionTrash, true, app.OverviewOutcome{NotUndoable: 2, Result: cleanup.CleanResult{Trashed: 1e9}}), "Moved 1 GB to the Trash, including 2 items that can't be undone"},
		{"one failed, one in use", toast(advice.ActionTrash, true, app.OverviewOutcome{Result: cleanup.CleanResult{Trashed: 1e9, Failed: []cleanup.Failure{failed, inUse}}}),
			"Moved 1 GB to the Trash. Couldn't process 1 item. Skipped 1 item that is in use"},
		{"several failed, several in use", toast(advice.ActionDelete, true, app.OverviewOutcome{Result: cleanup.CleanResult{Freed: 1e9, Failed: []cleanup.Failure{failed, inUse, failed, inUse}}}),
			"Freed 1 GB. Couldn't process 2 items. Skipped 2 items that are in use"},
		{"recycle bin", toast(advice.ActionTrash, false, app.OverviewOutcome{Result: cleanup.CleanResult{Trashed: 1e9}}), "Moved 1 GB to the Recycle Bin. You can restore it from there if needed"},
		{"mixed", toast(advice.ActionMixed, true, app.OverviewOutcome{Result: cleanup.CleanResult{Freed: 1e9, Trashed: 400e6}}), "Freed 1 GB and moved 400 MB to the Trash"},
		{"mixed, one that stays", toast(advice.ActionMixed, true, app.OverviewOutcome{NotUndoable: 1, Result: cleanup.CleanResult{Freed: 1e9, Trashed: 400e6}}),
			"Freed 1 GB and moved 400 MB to the Trash, including 1 item that can't be undone"},
		{"not recorded", toast(advice.ActionDelete, true, app.OverviewOutcome{NotRecorded: true, Result: cleanup.CleanResult{Freed: 1e9}}), "Freed 1 GB. This action wasn't written to the history."},
	})
}

func TestTextsInEnglish(t *testing.T) {
	skipOnWindows(t)
	at := now.Add(-3 * time.Hour)
	since := func(d time.Duration) growth.Growth { return growth.Growth{After: 6e9, Since: now.Add(-d)} }
	atLeast := since(3 * time.Hour)
	atLeast.AtLeast = true
	recs := []advice.Recommendation{{Action: advice.ActionTrash, Bytes: 3_100_000_000}, {Action: advice.ActionDelete, Bytes: 17e9}}
	m := locales.In(en)
	check(t, []said{
		{"scanning", RowStatusText(en, SourceRow{Status: "scanning", Bytes: 2e9}), "Checking… Found 2 GB so far"},
		{"found one", RowStatusText(en, SourceRow{Status: "done", Items: 1, Bytes: 2e6}), "Done. Found 1 item, 2 MB"},
		{"found several", RowStatusText(en, SourceRow{Status: "done", Items: 4, Bytes: 2e6}), "Done. Found 4 items, 2 MB"},
		{"nothing found", RowStatusText(en, SourceRow{Status: "done"}), "Done. Nothing to clean up"},
		{"one suggestion", ConclusionSub(en, recs[1:], time.Time{}), "1 suggestion"},
		{"several suggestions", ConclusionSub(en, recs, time.Time{}), "2 suggestions. 3.1 GB of this goes to the Trash first"},
		{"checked", CheckedAtText(en, at, false, true, cleanup.Progress{Done: 47, Total: 100}, now), "Last checked: 3 hours ago · Updating… 47%"},
		{"checked long ago", CheckedAtText(en, at, true, false, cleanup.Progress{}, now), "Last checked: 3 hours ago. The results may have changed"},
		{"button", ActionLabel(en, advice.ActionTrash, true, 1e9), "Move to Trash · 1 GB"},
		{"delete badge", BadgeFor(en, advice.ActionDelete, true).Text, "Can't be undone"},
		{"mixed badge", BadgeFor(en, advice.ActionMixed, true).Text, "Partly can't be undone"},
		{"trash badge", BadgeFor(en, advice.ActionTrash, true).Text, "Can be undone"},
		{"recycle badge", BadgeFor(en, advice.ActionTrash, false).Text, "Moves to Recycle Bin"},
		{"progress", CleanProgressText(en, advice.ActionTrash, cleanup.Progress{Total: 1, Bytes: 5e8}, 1e9), "Moved 500 MB of 1 GB to the Trash"},
		{"one unchecked", ReviewText(en, Review{Count: 1, Bytes: 3e9}),
			"1 more item isn't selected by default (3 GB), such as caches of running apps, recently downloaded installers and projects with uncommitted changes. You may still need it"},
		{"several unchecked", ReviewText(en, Review{Count: 2, Bytes: 3e9}),
			"2 more items aren't selected by default (3 GB), such as caches of running apps, recently downloaded installers and projects with uncommitted changes. You may still need them"},
		{"browse one", BrowseNote(en, Browse{Items: 1, RecItems: 1, RecBytes: 200}), "1 item, 1 suggested for cleanup (200 B)"},
		{"browse several", BrowseNote(en, Browse{Items: 12, RecItems: 3, RecBytes: 200}), "12 items, 3 suggested for cleanup (200 B)"},
		{"browse failed", BrowseNote(en, Browse{Failed: true}), "The check couldn't finish"},
		{"skipped", SkippedText(en, []string{"Downloads", "Desktop", "Documents"}),
			"The background check didn't read Downloads, Desktop, and Documents. These locations can only be checked while you are using Spruce."},
		{"disk", DiskText(en, app.DiskState{Volume: "Macintosh HD", Free: 120e9, Total: 1000e9}), "Macintosh HD · 88% used · 120 GB available of 1 TB"},
		{"an hour", GrowthSentence(en, since(10*time.Minute), now), "Grew by 6 GB in the last hour"},
		{"hours", GrowthSentence(en, since(3*time.Hour), now), "Grew by 6 GB in the last 3 hours"},
		{"at least", GrowthSentence(en, atLeast, now), "Grew by at least 6 GB in the last 3 hours"},
		{"a weekday", GrowthSentence(en, since(4*24*time.Hour), now), "Grew by 6 GB since Tuesday"},
		{"a date", GrowthSentence(en, since(20*24*time.Hour), now), "Grew by 6 GB since Oct 25"},
		{"one unreadable", m.Denied(1), "1 location can't be read because Spruce doesn't have permission. The results may be incomplete"},
		{"several unreadable", m.Denied(4), "4 locations can't be read because Spruce doesn't have permission. The results may be incomplete"},
		{"one added", m.Added(1), "1 item added since the check, not selected"},
		{"one left", m.FailedItems(1), "Couldn't process 1 item"},
		{"several left", m.FailedItems(3), "Couldn't process 3 items"},
		{"maintenance never", MaintenanceValue(en, nil, now), "Maintenance hasn't been run yet"},
	})
}

// A rule moves things to the Trash and leaves some alone; its description says both, with the days it waits.
func TestRulesInEnglish(t *testing.T) {
	for id, parts := range map[string][]string{
		"app-caches":           {"Every week", "to the Trash", "30 days", "running apps are left alone"},
		"installers":           {"Every day", "to the Trash", "7 days", "already installed", "system images", "are left alone", "mount state can't be confirmed"},
		"build-output":         {"Every week", "to the Trash", "90 days", "left alone if they have uncommitted changes", "version control"},
		"incomplete-downloads": {"Every day", "to the Trash", "7 days"},
	} {
		rule, ok := RuleOf(en, id)
		if !ok || rule.Label == "" {
			t.Errorf("no copy for %s", id)
		}
		for _, part := range parts {
			if !strings.Contains(rule.Description, part) {
				t.Errorf("%s does not say %q: %s", id, part, rule.Description)
			}
		}
	}
}

// Chinese counts have no grouping, as before there were catalogs.
func TestChineseCountsAreUngrouped(t *testing.T) {
	skipOnWindows(t)
	m := locales.In(zh)
	for _, got := range []string{DeleteConfirm(zh, advice.Recommendation{}, 1234, 1e9).Message, m.EmptyTrash(1234, "废纸篓", "1 GB"), m.Items(1234), ReviewText(zh, Review{Count: 1234}),
		CleanProgressText(zh, advice.ActionDelete, cleanup.Progress{Done: 1234, Total: 5678}, 1e9)} {
		if !strings.Contains(got, "1234") {
			t.Errorf("grouped: %q", got)
		}
	}
	if got := locales.In(en).Items(1234); got != "1,234 items" {
		t.Errorf("English is not grouped: %q", got)
	}
}
