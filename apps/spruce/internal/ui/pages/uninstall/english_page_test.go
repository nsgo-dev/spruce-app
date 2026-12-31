package uninstall_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/ui/pages/uninstall"
	"spruce/apps/spruce/internal/ui/pages/uninstall/uninstallfake"
)

func TestPageInEnglish(t *testing.T) {
	p := start(t, macService(), uninstall.PlatformMac, nsgotest.Locale("en"))
	p.waitList()
	p.Find("text:3 apps · Apps that come with the system aren't listed")
	p.waitTicking("id:app-list >> text:Never used")
	p.Find("id:app-list >> text:Running")
	p.Find("id:sort-unused >> text:Longest unused")
	p.Find("text:Select an app")
	p.Type("id:search", "example.f")
	p.WaitFor("text:Found 1 of 3 apps", wait)
	p.Clear("id:search")
	p.settle(func() bool { return len(p.Query("text:Found 1 of 3 apps")) == 0 })

	p.pick("Foo")
	p.WaitFor("id:leftovers", wait)
	p.Find("text:2 of 3 · 25 MB")
	p.Find("role:checkbox Caches: cache")
	if size, takes := p.action(); size != "125 MB" || takes != "The app and 2 related files · to the Trash" {
		t.Errorf("takes %q, %q", size, takes)
	}
	p.Press("role:checkbox Caches: cache")
	p.Press("id:uninstall")
	p.WaitFor("id:confirm", wait)
	p.Find("id:confirm >> text:Uninstall “Foo”?")
	p.Find("id:confirm >> text:“Foo” and 1 selected related file (120 MB in total) will be moved to the Trash. You can put them back at any time.")
	p.Find("id:confirm-ok >> text:Uninstall")
}

func TestWindowsPageInEnglish(t *testing.T) {
	svc := windowsService()
	svc.OnRunUninstaller = func(context.Context, string, func(app.UninstallerStatus)) (app.UninstallerOutcome, error) {
		return app.UninstallerOutcome{Removed: true, Waited: true}, nil
	}
	svc.Plan = app.UninstallPlan{AppID: "foo", Leftovers: []app.UninstallLeftover{uninstallfake.Leftover("roaming", app.UninstallKindAppData, 3000, true)}}
	p := start(t, svc, uninstall.PlatformWindows, nsgotest.Locale("en"))
	p.waitList()
	p.Find("text:This lists desktop programs installed by an installer. Uninstall Microsoft Store apps in Windows, under Settings > Apps. Uninstalling runs the program's own uninstaller; Spruce only moves the files it leaves behind to the Recycle Bin.")
	p.Find("id:sort-unused >> text:Install date")
	p.pick("Foo")
	p.WaitFor("text:Uninstall method", wait)
	p.Press("id:uninstall")
	p.WaitFor("id:confirm >> role:button Open uninstaller", wait)
	p.Find("id:confirm >> text:The uninstaller that comes with “Foo” will open. Follow its steps to finish uninstalling. When it ends, Spruce looks for the files it left behind, and you decide whether to move them to the Recycle Bin.")
	p.Press("id:confirm-ok")
	p.WaitFor("id:leftovers-dialog", wait)
	p.Find("id:leftovers-dialog >> text:The uninstaller removed “Foo”. Below are the files it left in your user folder. The selected ones will be moved to the Recycle Bin, and you can put them back at any time.")
	p.Find("id:remove-found >> text:Move to Recycle Bin (3 KB)")
	p.Press("id:keep")
	p.WaitFor("id:done", wait)
	if got := p.doneLines(); !slices.Equal(got, []string{"The uninstaller removed “Foo”", "The 1 related file it left wasn't changed"}) {
		t.Errorf("lines %q", got)
	}
}

// TestLanguageChangesWhileThePageShows checks that the page's words and the order of its names follow a change of language, and that what was picked stays picked.
func TestLanguageChangesWhileThePageShows(t *testing.T) {
	svc := macService()
	svc.List = append(svc.List, app.UninstallApp{ID: "wx", Name: "微信", Path: "/Applications/WeChat.app"})
	p := start(t, svc, uninstall.PlatformMac)
	p.waitList()
	p.Press("id:sort-name")
	p.WaitUntil(wait, func() bool { return slices.Equal(p.rows(), []string{"微信", "Bar", "Foo", "Runner"}) })
	p.pick("Foo")
	p.WaitFor("id:leftovers", wait)
	p.Press("role:checkbox 缓存：cache")

	p.Post(func() { p.root.SetLocale("en") })
	p.WaitFor("text:4 apps · Apps that come with the system aren't listed", wait)
	p.WaitUntil(wait, func() bool { return slices.Equal(p.rows(), []string{"Bar", "Foo", "Runner", "微信"}) })
	if got := p.selected(); got != "Foo" {
		t.Errorf("selected %q", got)
	}
	if p.Find("role:checkbox Caches: cache").Props.Checked {
		t.Error("the file unchecked before the change is checked")
	}
	if _, takes := p.action(); takes != "The app and 1 related file · to the Trash" {
		t.Errorf("takes %q", takes)
	}

	p.Post(func() { p.root.SetLocale("zh-Hans") })
	p.WaitFor("text:4 个应用 · 系统自带的应用不会列出", wait)
	p.WaitUntil(wait, func() bool { return slices.Equal(p.rows(), []string{"微信", "Bar", "Foo", "Runner"}) })
}

// TestOnlyACutLineShowsWholeUnderThePointer checks the line under an app's name in the width the smallest window leaves the page.
func TestOnlyACutLineShowsWholeUnderThePointer(t *testing.T) {
	svc := windowsService()
	svc.List[0].Version = "2.1.10457 Professional"
	svc.List = append(svc.List, app.UninstallApp{ID: "bar", Name: "Bar", Version: "1.0"})
	p := start(t, svc, uninstall.PlatformWindows, nsgotest.Locale("en"), nsgotest.Size(732, 680))
	p.waitList()
	const cut = "2.1.10457 Professional · Installed Mar 4, 2025"
	p.Hover("id:app-list >> text:1.0")
	p.Advance(time.Second)
	if n := len(p.Query("text:1.0")); n != 1 {
		t.Errorf("a line that fits shows %d times under the pointer", n)
	}
	p.Hover("id:app-list >> text:" + cut)
	p.settle(func() bool { return len(p.Query("text:"+cut)) == 2 })
}
