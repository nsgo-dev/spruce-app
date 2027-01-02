package shell

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/engine/rules"
	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit/kittest"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/history"
	"spruce/apps/spruce/internal/ui/pages/history/historyfake"
	"spruce/apps/spruce/internal/ui/pages/maintenance/maintenancefake"
	"spruce/apps/spruce/internal/ui/store/storefake"
)

func TestTrayMenuInEnglish(t *testing.T) {
	disk := &app.DiskState{Volume: "Macintosh HD", Free: 120 * gb, Total: 500 * gb}
	low := &app.DiskState{Volume: "Macintosh HD", Free: 8 * gb, Total: 500 * gb, Low: true}
	available := format.Bytes(120*gb) + " available (" + format.Bytes(500*gb) + " total) (off)"
	for _, c := range []struct {
		name string
		s    TrayState
		want []string
	}{
		{"ready", TrayState{Disk: disk, HasResult: true, Headline: 18 * gb, RulesOn: 1},
			[]string{available, "Estimated savings of " + format.Bytes(18*gb) + "…", sep, "Open Spruce", "Check now", sep, "Automatic cleanup: 1 rule on", sep, "Quit Spruce"}},
		{"cleaning", TrayState{Disk: low, Checking: true, Cleaning: true, RulesOn: 4, NewVersion: "0.5.0"},
			[]string{"Low disk space: only " + format.Bytes(8*gb) + " left (off)", "Checking… (off)", "Update to 0.5.0…", sep, "Open Spruce", "Check now (off)", sep,
				"Automatic cleanup: 4 rules on", sep, "Quit Spruce (the cleanup in progress stops after the current item)"}},
		{"nothing to clean", TrayState{HasResult: true},
			[]string{"Nothing to clean (off)", sep, "Open Spruce", "Check now", sep, "Automatic cleanup: off", sep, "Quit Spruce"}},
	} {
		if got := shown(TrayMenu("en", c.s)); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
	for want, got := range map[string]string{
		"Spruce · " + format.Bytes(120*gb) + " available":               trayTooltip("en", disk, false),
		"Spruce · Low disk space, only " + format.Bytes(8*gb) + " left": trayTooltip("en", low, false),
		"Spruce · Checking…":                                            trayTooltip("en", low, true),
	} {
		if got != want {
			t.Errorf("tooltip %q, want %q", got, want)
		}
	}
	if _, _, title := trayAppPresentation("en", enginesettings.TrayAppSpace, disk, nil, nil); title != format.Bytes(120*gb)+" free" {
		t.Errorf("title %q", title)
	}
}

func TestNoticesInEnglish(t *testing.T) {
	const undo = " Click to view. You can put items back if you need them."
	trash := format.In("en").Trash()
	summary := func(totals ...rules.RuleTotal) app.Notice {
		return app.Notice{Kind: app.NoticeAutoSummary, Trashed: 6 * gb, Rules: totals}
	}
	build, caches, downloads := rules.RuleTotal{Rule: rules.BuildOutput, Bytes: 4 * gb}, rules.RuleTotal{Rule: rules.AppCaches, Bytes: gb}, rules.RuleTotal{Rule: rules.IncompleteDownloads, Bytes: gb}
	cleared := "Automatic cleanup cleared " + format.Bytes(6*gb) + " this week"
	for _, c := range []struct {
		n           app.Notice
		title, body string
	}{
		{app.Notice{Kind: app.NoticeLowDisk, Volume: "Macintosh HD", Free: 8 * gb, Recommended: 18 * gb}, "Disk space is running low",
			"Macintosh HD has only " + format.Bytes(8*gb) + " left. You could free up " + format.Bytes(18*gb) + ". Click to view."},
		{app.Notice{Kind: app.NoticeLowDisk, Volume: "Macintosh HD", Free: 8 * gb}, "Disk space is running low",
			"Macintosh HD has only " + format.Bytes(8*gb) + " left. Click to see what is taking up the space."},
		{summary(build), cleared, "Moved to the " + trash + ": Build output of idle projects (" + format.Bytes(4*gb) + ")." + undo},
		{summary(build, caches), cleared, "Moved to the " + trash + ": Build output of idle projects (" + format.Bytes(4*gb) + "), Old app caches (" + format.Bytes(gb) + ")." + undo},
		{summary(build, caches, downloads), cleared, "Moved to the " + trash + ": Build output of idle projects (" + format.Bytes(4*gb) + "), Old app caches (" + format.Bytes(gb) + ") and more." + undo},
	} {
		if title, body := NoticeText("en", c.n); title != c.title || body != c.body {
			t.Errorf("got  %q / %q\nwant %q / %q", title, body, c.title, c.body)
		}
	}
	if title, body := CheckNoticeText("en", "", 18*gb); title != "Check finished" || body != "You could free up "+format.Bytes(18*gb)+". Click to view." {
		t.Errorf("check %q / %q", title, body)
	}
	for d, want := range map[time.Duration]string{time.Minute: "1 minute", 12 * time.Minute: "12 minutes"} {
		title, body := AlertNoticeText("en", health.Alert{Name: "Xcode", CPUPercent: 148, Duration: d})
		if title != "Xcode is using a lot of CPU" || body != "It has used 148% CPU for "+want+". Click to view." {
			t.Errorf("alert %q / %q", title, body)
		}
	}
}

// The weekly summary names every rule there is, in both languages.
func TestApplicationMenuInEnglish(t *testing.T) {
	root := core.NewRoot(core.RootOptions{Post: func(fn func()) { fn() }, Report: func(err error) { t.Errorf("graph failed: %v", err) }})
	t.Cleanup(root.Dispose)
	n := nav.NewNavigator(root, nav.Overview)
	menu := applicationMenu("en", menuState{nav: n, show: n.Go, away: inSight, mac: true})
	// What a role labels is NSGo's to say.
	own := func(items []desktop.MenuItem) []string {
		var out []string
		for _, it := range items {
			if it.Label != "" {
				out = append(out, it.Label)
			}
		}
		return out
	}
	if got, want := own(menu), []string{"Spruce", "Edit", "Actions", "View", "Go", "Window", "Help"}; !slices.Equal(got, want) {
		t.Errorf("menus %q, want %q", got, want)
	}
	for title, want := range map[string][]string{
		"Spruce":  {"Check for updates…", "Settings…", "Quit Spruce"},
		"Actions": {"Open", "Show in Finder", "Quick Look", "What is this?", "Enclosing folder", "Move to Trash", "Quit process…"},
		"View":    {"Check again", "Find"},
		"Help":    {"Spruce help", "Release notes", "Report a problem"},
	} {
		if got := own(item(t, menu, title).Items); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", title, got, want)
		}
	}
	item(t, menu, "Go", "Space Lens").OnSelect()
	if n.Current() != nav.Space {
		t.Errorf("Go > Space Lens shows %q", n.Current())
	}
	if got, want := own(dockMenu("en", false, nil, nil)), []string{"Check now", "Space Lens", "Uninstall apps", "History"}; !slices.Equal(got, want) {
		t.Errorf("Dock menu %q, want %q", got, want)
	}
}

// The notices of a start say in English what they say in Chinese, and hold a longer language.
func TestStartupNoticesInEnglish(t *testing.T) {
	for _, c := range []struct {
		id      string
		problem enginesettings.LoadProblemKind
		crashes int
		texts   []string
	}{
		{"settings-corrupt", enginesettings.LoadCorrupt, 0, []string{"Settings were reset to defaults",
			"The settings file was damaged, and the original was saved separately. The list of excluded folders is now empty. Add the folders again before you clean.", "OK", "View excluded folders"}},
		{"settings-unreadable", enginesettings.LoadUnreadable, 0, []string{"Settings couldn't be read",
			"The default settings are in use for now, and your excluded folders aren't in effect. Check the permissions of the data folder.", "OK", "Open data folder"}},
		{"crashed", "", 1, []string{"Spruce quit unexpectedly last time",
			"You can view the report or tell us what happened. Nothing is sent automatically.", "Ignore", "View report", "Report a problem"}},
	} {
		for _, locale := range []string{"en", "en-XA"} {
			fakes := storefake.New(t.TempDir())
			if c.problem != "" {
				fakes.Problem = enginesettings.LoadProblem{Kind: c.problem, Copy: "/copy"}
			}
			crashes := make([]crashReport, c.crashes)
			for i := range crashes {
				crashes[i] = fakeCrash{text: "panic", gone: new(int)}
			}
			d := Deps{Stores: fakes.Deps(), Start: nav.History, History: history.Deps{Catalog: historyfake.Catalog(maintenancefake.MacCatalog())},
				crashes: func() ([]crashReport, error) { return crashes, nil }}
			a := nsgotest.Start(t, core.AppRoot(App(d)), nsgotest.Locale(locale), nsgotest.Size(960, 680))
			a.WaitFor("id:"+c.id, noticeWait)
			a.Advance(time.Second)
			kittest.Fits(t, a, "id:"+c.id, 960)
			if locale != "en" {
				continue
			}
			for _, text := range c.texts {
				if !a.Exists("id:" + c.id + " >> text:" + text) {
					t.Errorf("%s does not say %q", c.id, text)
				}
			}
		}
	}
}
