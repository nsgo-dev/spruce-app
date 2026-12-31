package uninstall

import (
	"slices"
	"testing"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/ui/pages/uninstall/locales"
)

func TestEnglishPlurals(t *testing.T) {
	m := locales.In("en")
	for _, tc := range []struct{ got, want string }{
		{m.AppCount(1), "1 app"},
		{m.AppCount(3), "3 apps"},
		{m.AppsFound(1, 1), "Found 1 of 1 app"},
		{m.AppsFound(2, 1200), "Found 2 of 1,200 apps"},
		{m.LeftoverTotals(2, 1300, "25 MB"), "2 of 1,300 · 25 MB"},
		{m.TakesApp("Trash"), "The app only · to the Trash"},
		{m.TakesAppAndFiles(1, "Trash"), "The app and 1 related file · to the Trash"},
		{m.TakesAppAndFiles(3, "Trash"), "The app and 3 related files · to the Trash"},
		{m.MoreFailed(1), "1 more item couldn't be processed"},
		{m.MoreFailed(2), "2 more items couldn't be processed"},
		{m.Skipped(1), "1 item no longer existed after the search and was skipped"},
		{m.Skipped(2), "2 items no longer existed after the search and were skipped"},
		{m.FilesFailed(1), "Related files: 1 item couldn't be processed"},
		{m.FilesFailed(2), "Related files: 2 items couldn't be processed"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

// TestEnglishConfirmations checks that the questions name everything that moves, where to, and that it can be put back.
func TestEnglishConfirmations(t *testing.T) {
	for _, tc := range []struct {
		files   int
		windows bool
		want    string
	}{
		{0, false, "“Foo” (1.5 MB in total) will be moved to the Trash. You can put it back at any time."},
		{1, false, "“Foo” and 1 selected related file (1.5 MB in total) will be moved to the Trash. You can put them back at any time."},
		{2, false, "“Foo” and 2 selected related files (1.5 MB in total) will be moved to the Trash. You can put them back at any time."},
		{0, true, "“Foo” (1.4 MB in total) will be moved to the Recycle Bin. You can put it back at any time."},
	} {
		if got := ConfirmMessage("en", "Foo", tc.files, 1_500_000, tc.windows); got != tc.want {
			t.Errorf("%d files, windows %v: %q", tc.files, tc.windows, got)
		}
	}
}

func TestEnglishSummaries(t *testing.T) {
	check := func(name string, s DoneSummary, title, big string, lines ...string) {
		t.Helper()
		if s.Title != title || s.Big != big || !slices.Equal(s.Lines, lines) {
			t.Errorf("%s: %q %q %q", name, s.Title, s.Big, s.Lines)
		}
	}
	check("left a file", RemoveSummary("en", app.UninstallOutcome{App: "Foo", BundleRemoved: true, Result: result(cleanup.CleanResult{
		Trashed: 5_000_000, Removed: 3, Skipped: 1,
		Categories: []cleanup.CategoryOutcome{
			{CategoryID: "app", Title: msg.Raw("app"), Removed: 1, Trashed: 4_000_000},
			{CategoryID: "caches", Title: msg.Raw("caches"), Removed: 1, Trashed: 1_000_000, Failed: 1},
		},
		Failed: []cleanup.Failure{{ItemID: "f", CategoryID: "caches", Path: "/x/Caches/com.foo", Reason: msg.Raw("in use")}},
	})}, false), "Uninstalled “Foo”", "5 MB",
		"“Foo” was moved to the Trash",
		"Related files: 1 item moved to the Trash",
		"Related files: 1 item couldn't be processed",
		"com.foo: in use",
		"1 item no longer existed after the search and was skipped",
		"Items moved to the Trash free up space only once the Trash is emptied")
	check("stayed", RemoveSummary("en", app.UninstallOutcome{App: "Foo", BundleFailure: msg.Raw("Needs an administrator."), Result: result(cleanup.CleanResult{})}, false),
		"Couldn't uninstall “Foo”", "Not uninstalled", "Needs an administrator.", "Its related files weren't changed either.")
	if s := RemoveSummary("en", app.UninstallOutcome{App: "Foo", BundleRemoved: true, Result: result(cleanup.CleanResult{Interrupted: true})}, false); s.Title != "Uninstall interrupted" ||
		!slices.Contains(s.Lines, "The uninstall was stopped partway. The remaining items weren't changed") {
		t.Errorf("stopped: %+v", s)
	}
	// Windows: the program's own uninstaller removed it, and what it left stays or moves to the Recycle Bin.
	for n, line := range map[int]string{
		0: "No files left by it were found",
		1: "The 1 related file it left wasn't changed",
		3: "The 3 related files it left weren't changed",
	} {
		if got := UninstalledSummary("en", "Foo", n).Lines; !slices.Equal(got, []string{"The uninstaller removed “Foo”", line}) {
			t.Errorf("%d left: %q", n, got)
		}
	}
}

func TestEnglishToastAndProgress(t *testing.T) {
	out := app.UninstallOutcome{App: "Foo", BundleRemoved: true, RunID: "run", Undoable: true, Result: result(cleanup.CleanResult{Trashed: 5_000_000, Removed: 2})}
	if toast, ok := RemoveToast("en", out, false); !ok || toast.Text != "Uninstalled “Foo”. 5 MB moved to the Trash" {
		t.Errorf("toast %+v", toast)
	}
	out.NotRecorded = true
	if toast, ok := RemoveToast("en", out, true); !ok || toast.Text != "Uninstalled “Foo”. 4.8 MB moved to the Recycle Bin. This action wasn't written to the history." {
		t.Errorf("toast %+v", toast)
	}
	if got := ProgressLine("en", cleanup.Progress{Done: 1, Total: 2, Bytes: 100_000_000}, false); got != "1/2 processed · 100 MB moved" {
		t.Errorf("line %q", got)
	}
}

func TestEnglishUsage(t *testing.T) {
	apps, details := testApps(), testDetails()
	used := details["a"]
	used.LastUsed = now
	for _, tc := range []struct{ got, want string }{
		{UsageText("en", apps[0], details["a"], false, now), "Used 2 days ago"},
		{UsageText("en", apps[0], used, false, now), "Used just now"},
		{UsageText("en", apps[1], details["b"], false, now), "Never used"},
		{SizeText("en", AppDetails{}, true, false), "Calculating…"},
		{SizeText("en", AppDetails{}, false, false), "Size unknown"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

// TestEnglishNameOrder checks the collator's order: letters without regard to case or accents, numbers by value, Chinese names last. Chinese keeps the order TestNameOrderFollowsTheChineseCollator holds, Chinese names first.
func TestEnglishNameOrder(t *testing.T) {
	var apps []app.UninstallApp
	for _, n := range []string{"zoom.us", "app10", "微信", "Éclair", "AIME Settings", "app9", "Edge", "Finder Pal"} {
		apps = append(apps, app.UninstallApp{ID: n, Name: n})
	}
	if got, want := ids(VisibleApps("en", apps, nil, "", SortName, false)), "AIME Settings,app9,app10,Éclair,Edge,Finder Pal,zoom.us,微信"; got != want {
		t.Errorf("order %s", got)
	}
}
