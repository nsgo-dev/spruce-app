package shell_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/schedule"
	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/kit/kittest"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/history"
	"spruce/apps/spruce/internal/ui/pages/history/historyfake"
	"spruce/apps/spruce/internal/ui/pages/maintenance/maintenancefake"
	"spruce/apps/spruce/internal/ui/shell"
	"spruce/apps/spruce/internal/ui/store"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

// The language the user chose applies at once, over the system's, and one this build does not ship leaves the system's.
func TestTheChosenLanguageApplies(t *testing.T) {
	for stored, want := range map[string]string{enginesettings.LanguageSystem: "zh-Hans", enginesettings.LanguageEnglish: "en", enginesettings.LanguageKorean: "ko"} {
		fakes := storefake.New(t.TempDir())
		fakes.Settings.General.Language = stored
		var scope *core.Scope
		a := testlang.StartApp(t, func(app *core.Scope) {
			scope = app
			shell.App(shell.Deps{Stores: fakes.Deps(), Start: nav.Settings})(app)
		}, onMac, nsgotest.Size(1280, 820))
		a.WaitFor("id:sidebar", wait)
		language := func() string { return core.Untracked(scope, func() string { return i18n.Language(scope) }) }
		if got := language(); got != want {
			t.Errorf("stored %q shows %q, want %q", stored, got, want)
		}
		a.WaitFor("id:language-list", wait)
		a.Press("id:language-list")
		a.WaitFor("id:language-en", wait)
		a.Press("id:language-en")
		a.WaitUntil(wait, func() bool { return language() == "en" })
	}
}

// The menus, the sidebar, the page shown, the toast and the window's questions follow a language chosen while Spruce runs.
func TestChangingTheLanguageWhileRunning(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	activity := schedule.NewActivity(nil)
	stores, shown := &showing{}, []string(nil)
	a := testlang.StartApp(t, func(app *core.Scope) {
		shell.App(shell.Deps{Stores: fakes.Deps(), Start: nav.Settings, Activity: activity, History: history.Deps{Catalog: historyfake.Catalog(maintenancefake.MacCatalog())},
			ShowsLanguage: func(lang string) { shown = append(shown, lang) }})(app)
		stores.Stores, stores.app = store.Use(app), app
	}, onMac, nsgotest.Size(1280, 820))
	header := func(title string) {
		t.Helper()
		a.WaitFor("id:page-header >> text:"+title, wait)
	}
	header("设置")
	a.WaitFor("id:nav-space >> text:空间透视", wait)
	stores.show(store.UndoneToast(app.RestoreOutcome{Restored: 3}, nil))
	a.WaitFor("id:toast-text", wait)
	if got := a.Find("id:toast-text").Text; got != "已放回原处 3 项" {
		t.Errorf("the toast says %q", got)
	}

	a.WaitFor("id:language-list", wait)
	a.Press("id:language-list")
	a.WaitFor("id:language-en", wait)
	a.Press("id:language-en")
	header("Settings")
	a.WaitFor("id:nav-space >> text:Space Lens", wait)
	if a.Exists("id:sidebar >> text:空间透视") {
		t.Error("the sidebar still has a Chinese name")
	}
	if got := a.Find("id:toast-text").Text; got != "Put back 3 items" {
		t.Errorf("the toast says %q after the change", got)
	}
	if !slices.Equal(shown, []string{"zh-Hans", "en"}) {
		t.Errorf("the app said it shows %q", shown)
	}
	a.ChooseMenu("Go", "History")
	header("History")
	a.ChooseMenu("Go", "Settings")
	header("Settings")
	a.ChooseDockMenu("History")
	header("History")

	_, end, err := activity.BeginClean(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer end()
	a.ChooseMenu("Spruce", "Quit Spruce")
	a.WaitFor("id:quit-confirm", wait)
	for _, text := range []string{"Cleaning in progress", "If you quit now, cleaning stops once the current item is finished.", "Keep cleaning", "Stop and quit"} {
		if !a.Exists("id:quit-confirm >> text:" + text) {
			t.Errorf("the question does not say %q", text)
		}
	}
	a.Press("id:confirm-cancel")
	a.WaitForGone("id:quit-confirm", wait)

	// And back.
	a.ChooseMenu("Spruce", "Settings…")
	a.WaitFor("id:language-list", wait)
	a.Press("id:language-list")
	a.WaitFor("id:language-zh-Hans", wait)
	a.Press("id:language-zh-Hans")
	header("设置")
	a.ChooseMenu("前往", "操作历史")
	header("操作历史")
}

// The sidebar, the header of a page, the toast and the quit question hold a language longer than any Spruce ships, in the smallest window.
func TestTheShellFitsLongTexts(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Settings.General.KeepInTray = false
	activity := schedule.NewActivity(nil)
	stores := &showing{}
	a := testlang.StartApp(t, func(app *core.Scope) {
		shell.App(shell.Deps{Stores: fakes.Deps(), Start: nav.History, Activity: activity, History: history.Deps{Catalog: historyfake.Catalog(maintenancefake.MacCatalog())}})(app)
		stores.Stores, stores.app = store.Use(app), app
	}, onMac, nsgotest.Locale("en-XA"), nsgotest.Size(960, 680))
	a.WaitFor("id:sidebar", wait)
	kittest.Fits(t, a, "id:sidebar", kit.SidebarWidth)
	for _, r := range []nav.Route{nav.History, nav.Settings} {
		stores.app.Post(func() { nav.Use(stores.app).Go(r) })
		a.WaitUntil(wait, func() bool { return a.FindMounted("id:nav-"+string(r)).Props.Selected && a.Exists("id:page-header") })
		a.Advance(time.Second)
		kittest.Fits(t, a, "id:page-header", 960)
	}
	toast := store.UndoneToast(app.RestoreOutcome{RunID: "r", Restored: 1234, Failed: 12, NotRecorded: true}, nil)
	toast.UndoRun, toast.Duration = "r", time.Hour
	stores.show(toast)
	a.WaitFor("id:toast", wait)
	a.Advance(time.Second)
	kittest.Fits(t, a, "id:toast", 960)

	_, end, err := activity.BeginClean(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer end()
	a.CloseWindow()
	a.WaitFor("id:quit-confirm", wait)
	a.Advance(time.Second)
	kittest.Fits(t, a, "id:quit-confirm", 960)
}
