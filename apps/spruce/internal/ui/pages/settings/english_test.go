package settings

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/updater"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/engine/rules"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
)

// en and enFormat are the page in English.
var en, enFormat = locales.In("en"), format.In("en")

// What is deleted, what is moved and what is left alone reads in English as it does in Chinese: the same scope, the same count, and no way back where there is none.
func TestSafetyTextsInEnglish(t *testing.T) {
	trash := enFormat.Trash()
	for _, c := range []struct{ got, want string }{
		{RetentionText(en, enFormat, 30, 1), "Only the last 30 days will be kept. 1 older history record will be deleted immediately and can't be recovered. Items in it that were moved to the " + trash + " can no longer be put back from the history either."},
		{RetentionText(en, enFormat, 30, 2), "Only the last 30 days will be kept. 2 older history records will be deleted immediately and can't be recovered. Items in them that were moved to the " + trash + " can no longer be put back from the history either."},
		{RetentionText(en, enFormat, 1, -1), "Only the last 1 day will be kept. Older history records will be deleted immediately and can't be recovered. Items in them that were moved to the " + trash + " can no longer be put back from the history either."},
		{en.ClearHistoryDescription(), "Deletes all history records, which can't be recovered."},
		{en.RetentionDescription(), "Older history records are deleted automatically."},
		{en.ResetDescription(), "All settings will go back to their initial values, excluded folders and search locations will be cleared or restored to their defaults, and “Open Spruce at login” and the automatic cleanup rules will be turned off. The history isn't affected."},
		{en.AutoOnlyTrash(trash), "Only moves files to the " + trash + ". It never runs commands and never deletes anything permanently"},
		{en.AutoPutBack(trash), "Every run is recorded in the history. Items can be put back until the " + trash + " is emptied, and what you put back isn't cleaned automatically again"},
		{RuleDescription(en, enFormat, rules.AppCaches), "Every week, moves app caches that haven't changed for 30 days to the " + trash + ". Caches of running apps are left alone."},
		{RuleDescription(en, enFormat, rules.Installers), "Every day, moves installers and disk images (.dmg, .pkg) in Downloads that are more than 7 days old and whose app is already installed to the " + trash + ". Archives, system images and files in other folders are left alone, as are those that are mounted or for which Spruce can't tell whether they are mounted."},
		{RuleDescription(en, enFormat, rules.BuildOutput), "Every week, moves build output such as node_modules and target in projects that haven't changed for 90 days to the " + trash + ". Projects with uncommitted changes, with a Git status that can't be determined, or with files under version control in the build output folder are left alone. Projects that aren't Git repositories are judged by the time of their last change."},
		{RuleDescription(en, enFormat, rules.IncompleteDownloads), "Every day, moves unfinished downloads that haven't changed for more than 7 days to the " + trash + "."},
		{en.ExclusionsDescription(), "No cleaning feature deletes anything in these locations."},
		{en.CpuAlertDescription(), "Alerts you when a process uses a lot of CPU for a long time. It only alerts you and doesn't end the process."},
	} {
		if c.got != c.want {
			t.Errorf("%q, want %q", c.got, c.want)
		}
	}
}

func TestTextsInEnglish(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.Local)
	trash := enFormat.Trash()
	status := func(on bool, st *app.RuleStatus, hasResult bool) string {
		line, _ := RuleStatusText(en, enFormat, on, st, hasResult, now)
		return line
	}
	matching := func(n int) string {
		return status(false, &app.RuleStatus{Matching: n, MatchingBytes: 3 << 30}, true)
	}
	found := updater.Release{Version: "0.5.0"}
	update := func(st updater.State, checking bool) string {
		return UpdateStatusText(en, enFormat, st, checking, now)
	}
	for _, c := range []struct{ got, want string }{
		{matching(1), "Matching now: 1 item, " + format.Bytes(3<<30)},
		{matching(0), "Nothing matches now"},
		{matching(12), "Matching now: 12 items, " + format.Bytes(3<<30)},
		{status(true, &app.RuleStatus{LastRun: now.Add(-2 * time.Hour), LastTrashed: 1 << 30}, false), "Last run: 2 hours ago, moved " + format.Bytes(1<<30) + " to the " + trash},
		{status(true, nil, true), "Hasn't run yet. Runs at the next background check"},
		{status(false, nil, true), "Matching items show after a check"},
		{RangeText(en, app.SettingRange{Min: 7, Max: 3650}), "Enter a whole number from 7 to 3650"},
		{en.DaysValue(1), "1 day"},
		{en.DaysValue(30), "30 days"},
		{en.FolderMaximum(1), "1 folder at most"},
		{en.FolderMaximum(3), "3 folders at most"},
		{folderProblem{Kind: folderListFull, Left: 1}.text(en), "The list is full. 1 folder wasn't added"},
		{folderProblem{Kind: folderListFull, Left: 2}.text(en), "The list is full. 2 folders weren't added"},
		{AdjustedSwitch(en, true), "Adjusted to on"},
		{AdjustedSwitch(en, false), "Adjusted to off"},
		{Version(en, "0.1.0"), "Version 0.1.0"},
		{Version(en, ""), "Development version"},
		{PermissionText(en, maintenance.PermissionDenied), "Not granted"},
		{update(updater.State{}, false), "Not checked yet"},
		{update(updater.State{LastCheck: now.Add(-3 * time.Hour)}, false), "Last checked: 3 hours ago"},
		{update(updater.State{Available: found}, false), "Version 0.5.0 is available"},
		{update(updater.State{Available: found}, true), "Checking…"},
		{update(updater.State{Available: found, Phase: updater.PhaseDownloading, Loaded: 420, Total: 1000}, false), "Downloading 42%"},
		{update(updater.State{Available: found, Phase: updater.PhaseInstalling}, false), "Installing"},
		{update(updater.State{Available: found, Phase: updater.PhaseReady}, false), "The update is ready"},
	} {
		if c.got != c.want {
			t.Errorf("%q, want %q", c.got, c.want)
		}
	}
	for _, spec := range rules.Catalog() {
		if engmsg.Render("en", spec.Title) == engmsg.Render("zh-Hans", spec.Title) {
			t.Errorf("rule %s has no English name", spec.ID)
		}
	}
}
