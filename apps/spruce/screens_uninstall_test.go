package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/ui/pages/uninstall"
	"spruce/apps/spruce/internal/ui/pages/uninstall/uninstallfake"
	"spruce/apps/spruce/internal/ui/shell"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

// screenIcon is a 128-pixel app icon: a rounded square of c with a white disc, as a data: URL, so the screenshots show how sharp a measured icon draws.
func screenIcon(t *testing.T, c color.RGBA) string {
	t.Helper()
	const size = 128
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			dx, dy := math.Max(math.Abs(float64(x)-63.5)-36, 0), math.Max(math.Abs(float64(y)-63.5)-36, 0)
			if math.Hypot(dx, dy) > 28 {
				continue
			}
			px := c
			if math.Hypot(float64(x)-63.5, float64(y)-63.5) < 26 {
				px = color.RGBA{255, 255, 255, 255}
			}
			img.SetRGBA(x, y, px)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// TestScreensUninstall shows the 应用卸载 page with its list, searched, an app picked with its leftovers, a running app before and after it was asked to quit, the confirmation, the removal, the done card of an uninstall that left a file, with 撤销, and the toast that ends a whole one, for comparison with the design.
func TestScreensUninstall(t *testing.T) {
	now := time.Now()
	apps := []app.UninstallApp{
		{ID: "blender", Name: "Blender", Version: "4.2.1", BundleID: "org.blenderfoundation.blender", Path: "/Applications/Blender.app"},
		{ID: "code", Name: "Visual Studio Code", Version: "1.95.3", BundleID: "com.microsoft.VSCode", Path: "/Applications/Visual Studio Code.app", Running: true},
		{ID: "keynote", Name: "Keynote", Version: "14.2", BundleID: "com.apple.iWork.Keynote", Path: "/Applications/Keynote.app", AppStore: true},
		{ID: "note", Name: "便签助手", Version: "2.0.4", BundleID: "com.example.notes", Path: "/Applications/便签助手.app"},
		{ID: "music", Name: "音乐播放器", Version: "3.1", BundleID: "com.example.music", Path: "/Applications/音乐播放器.app"},
		{ID: "dict", Name: "词典", BundleID: "com.example.dict", Path: "/Applications/词典.app"},
		{ID: "arc", Name: "Arc", Version: "1.68.0", BundleID: "company.thebrowser.Browser", Path: "/Applications/Arc.app"},
		{ID: "figma", Name: "Figma", Version: "124.6.5", BundleID: "com.figma.Desktop", Path: "/Applications/Figma.app"},
		{ID: "zoom", Name: "zoom.us", Version: "6.2.5", BundleID: "us.zoom.xos", Path: "/Applications/zoom.us.app"},
	}
	icons := map[string]color.RGBA{"blender": {0xf5, 0x79, 0x2a, 255}, "code": {0x1f, 0x8a, 0xd2, 255}, "keynote": {0x2b, 0x7c, 0xf6, 255},
		"music": {0xe9, 0x3d, 0x5c, 255}, "arc": {0xd9, 0x4a, 0x8c, 255}, "figma": {0x1e, 0x1e, 0x1e, 255}, "zoom": {0x2d, 0x8c, 0xff, 255}}
	sizes := map[string]int64{"blender": 1_210_000_000, "code": 612_400_000, "keynote": 744_900_000, "note": 52_600_000, "music": 680_900_000,
		"dict": 28_100_000, "arc": 431_300_000, "figma": 389_000_000, "zoom": 221_300_000}
	var details []app.UninstallAppDetails
	for i, a := range apps {
		d := app.UninstallAppDetails{ID: a.ID, Size: uninstallfake.Size(sizes[a.ID]), Usage: app.UninstallUsed, LastUsed: now.Add(-time.Duration(i*9+2) * 24 * time.Hour)}
		if c, ok := icons[a.ID]; ok {
			d.Icon = screenIcon(t, c)
		}
		if a.ID == "dict" {
			d.Usage, d.LastUsed = app.UninstallNeverUsed, time.Time{}
		}
		details = append(details, d)
	}
	plan := app.UninstallPlan{AppID: "blender",
		Bundle: &app.UninstallLeftover{ID: "blender", Path: "/Applications/Blender.app", Kind: app.UninstallKindApp, Size: 1_210_000_000, Dir: true, Selected: true},
		Leftovers: []app.UninstallLeftover{
			{ID: "support", Path: "/Users/me/Library/Application Support/Blender", Kind: app.UninstallKindSupport, Size: 84_200_000, Dir: true, Selected: true},
			{ID: "caches", Path: "/Users/me/Library/Caches/org.blenderfoundation.blender", Kind: app.UninstallKindCaches, Size: 12_600_000, Dir: true, Selected: true},
			{ID: "prefs", Path: "/Users/me/Library/Preferences/org.blenderfoundation.blender.plist", Kind: app.UninstallKindPreferences, Size: 4_000, Selected: true},
			{ID: "state", Path: "/Users/me/Library/Saved Application State/org.blenderfoundation.blender.savedState", Kind: app.UninstallKindSavedState, Size: 81_000, Dir: true, Selected: true},
		}}
	release := make(chan struct{})
	removals := 0
	svc := &uninstallfake.Service{List: apps, Details: details,
		OnLeftovers: func(_ context.Context, id string) (app.UninstallPlan, error) {
			if id == "code" {
				p := plan
				p.AppID, p.Running, p.Bundle, p.Leftovers = "code", true, &app.UninstallLeftover{ID: "code", Kind: app.UninstallKindApp, Size: 612_400_000}, plan.Leftovers[:2]
				return p, nil
			}
			return plan, nil
		},
		OnQuit: func(context.Context, string) (app.UninstallQuit, error) { return app.UninstallQuitOpen, nil },
		OnRemove: func(ctx context.Context, req app.UninstallRequest, progress func(cleanup.Progress)) (app.UninstallOutcome, error) {
			progress(cleanup.Progress{Phase: cleanup.PhaseCleaning, Path: "/Users/me/Library/Application Support/Blender", Done: 2, Total: 5, Bytes: 1_294_200_000})
			select {
			case <-release:
			case <-ctx.Done():
			}
			// The first try leaves a file another app holds, the second takes the rest.
			if removals++; removals == 1 {
				return app.UninstallOutcome{App: "Blender", BundleRemoved: true, RunID: "screens-run-1", Undoable: true, Result: uninstallfake.Result(cleanup.CleanResult{Trashed: 1_306_804_000, Removed: 4,
					Failed: []cleanup.Failure{{Path: "/Users/me/Library/Saved Application State/org.blenderfoundation.blender.savedState", Reason: msg.Raw("文件正在使用，已跳过")}},
					Categories: []cleanup.CategoryOutcome{
						{CategoryID: "app", Removed: 1, Trashed: 1_210_000_000},
						{CategoryID: "support", Removed: 3, Trashed: 96_804_000},
					}})}, nil
			}
			return app.UninstallOutcome{App: "Blender", BundleRemoved: true, RunID: "screens-run-2", Undoable: true, Result: uninstallfake.Result(cleanup.CleanResult{Trashed: 81_000, Removed: 1,
				Categories: []cleanup.CategoryOutcome{
					{CategoryID: "support", Removed: 1, Trashed: 81_000},
				}})}, nil
		}}
	fakes := storefake.New(t.TempDir())
	a := screensApp(t, fakes, shell.Deps{Uninstall: uninstall.Deps{Uninstall: svc, Files: &uninstallfake.Files{}, Home: "/Users/me", Platform: uninstall.PlatformMac}}, "uninstall")
	a.WaitFor("id:app-list", 10*time.Second)
	// The rows take the order of the sizes once the measure ends.
	a.WaitUntil(10*time.Second, func() bool {
		if a.Exists("id:app-list >> text:1.2 GB") && a.Find("id:app-list >> role:option Blender").Parent.Frame.Origin.Y < rowsTop(a)+1 {
			return true
		}
		a.Advance(40 * time.Millisecond)
		return false
	})
	a.Screenshot("uninstall-idle")

	a.Type("id:search", "com.")
	a.WaitForGone("id:app-list >> role:option Blender", 10*time.Second)
	a.Screenshot("uninstall-search")
	a.Clear("id:search")
	a.WaitFor("id:app-list >> role:option Blender", 10*time.Second)

	a.Press("id:app-list >> role:option Visual Studio Code")
	a.WaitFor("id:running", 10*time.Second)
	a.Screenshot("uninstall-running-app")
	a.Press("id:quit-app")
	a.WaitFor("id:show-app", 10*time.Second)
	a.Screenshot("uninstall-still-open")

	a.Press("id:app-list >> role:option Blender")
	a.WaitFor("id:leftovers", 10*time.Second)
	a.Screenshot("uninstall-detail")

	a.Press("id:uninstall")
	a.WaitFor("id:confirm", 10*time.Second)
	a.Screenshot("uninstall-confirm")

	a.Press("id:confirm-ok")
	a.WaitUntil(10*time.Second, func() bool {
		if a.Exists("id:removing >> text:已处理 2/5 · 已移走 1.3 GB") {
			return true
		}
		a.Advance(40 * time.Millisecond)
		return false
	})
	a.Screenshot("uninstall-removing")

	// An uninstall that left a file ends in the done card, with 撤销.
	close(release)
	a.WaitFor("id:done-undo", 10*time.Second)
	// The card fades in.
	a.Advance(time.Second)
	a.Settle()
	a.Screenshot("uninstall-done")

	// Closed, the list lands on Blender again; a whole uninstall ends in the toast, with 撤销, and the selection lands on the row now where Blender was.
	a.Press("id:done-close")
	a.WaitForGone("id:done", 10*time.Second)
	a.WaitUntil(10*time.Second, func() bool { return a.Enabled("id:uninstall") })
	svc.SetList(apps[1:], nil)
	a.Press("id:uninstall")
	a.Press("id:confirm-ok")
	a.WaitForGone("id:removing", 10*time.Second)
	a.WaitFor("id:toast-undo", 10*time.Second)
	a.WaitForGone("id:app-list >> role:option Blender", 10*time.Second)
	a.Screenshot("uninstall-toast")
}

// rowsTop is where the list's first row starts.
func rowsTop(a *nsgotest.App) core.Points {
	top := core.Points(math.MaxFloat32)
	for _, v := range a.Query("id:app-list >> role:option") {
		top = min(top, v.Parent.Frame.Origin.Y)
	}
	return top
}

// smallestApp opens page in the smallest window the app allows, 960 by 680, in lang: en-XA is English with accents and a third longer.
func smallestApp(t *testing.T, lang string, fakes *storefake.Services, d shell.Deps, page string) *nsgotest.App {
	t.Helper()
	d.Stores = fakes.Deps()
	a := testlang.StartApp(t, shell.App(d), nsgotest.Size(960, 680), wallNow, nsgotest.Locale(lang))
	a.WaitFor("id:sidebar", 10*time.Second)
	a.Press("id:nav-" + page)
	return a
}

// wantTextsInside checks that no text sticks out of the views around it, up to the scroll view it scrolls in.
func wantTextsInside(t *testing.T, a *nsgotest.App, when string) {
	t.Helper()
	a.Advance(time.Second)
	a.Settle()
	var walk func(n *nsgotest.LayoutNode, around []*nsgotest.LayoutNode)
	walk = func(n *nsgotest.LayoutNode, around []*nsgotest.LayoutNode) {
		if n.Hidden {
			return
		}
		if n.View.Kind == nsgotest.KindText && n.View.Text != "" {
			left, top := n.Frame.Origin.X, n.Frame.Origin.Y
			right, bottom := left+n.Frame.Size.Width, top+n.Frame.Size.Height
			for _, v := range around {
				o, size := v.Frame.Origin, v.Frame.Size
				if left < o.X-1 || top < o.Y-1 || right > o.X+size.Width+1 || bottom > o.Y+size.Height+1 {
					t.Errorf("%s: %q at %v sticks out of %s %q at %v", when, n.View.Text, n.Frame, v.View.Kind, v.View.Props.TestID, v.Frame)
					break
				}
			}
		}
		if n.View.Kind == nsgotest.KindScroll {
			for _, c := range n.Children {
				walk(c, nil)
			}
			return
		}
		for _, c := range n.Children {
			walk(c, append(around[:len(around):len(around)], n))
		}
	}
	walk(a.LayoutTree(), nil)
}

// TestUninstallFitsLongerWords checks the 应用卸载 page and its dialogs in English, and in words a third longer, in the smallest window.
func TestUninstallFitsLongerWords(t *testing.T) {
	const wait = 10 * time.Second
	const name = "Visual Studio Code"
	apps := []app.UninstallApp{
		{ID: "code", Name: name, Version: "1.95.3", Path: "/Applications/Visual Studio Code.app", AppStore: true, InstallDate: time.Now().AddDate(-1, -1, 0)},
		{ID: "arc", Name: "Arc", Version: "1.68.0", Path: "/Applications/Arc.app", Running: true},
	}
	leftovers := []app.UninstallLeftover{
		uninstallfake.Leftover("com.microsoft.VSCode", app.UninstallKindSupport, 84_200_000, true),
		uninstallfake.Leftover("com.microsoft.VSCode.shared", app.UninstallKindGroupContainers, 12_600_000, true),
	}
	for _, lang := range []string{"en", "en-XA"} {
		for _, platform := range []uninstall.Platform{uninstall.PlatformMac, uninstall.PlatformWindows} {
			for _, removed := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s platform %d removed %v", lang, platform, removed), func(t *testing.T) {
					release := make(chan struct{})
					quit := app.UninstallQuitOpen
					svc := &uninstallfake.Service{List: apps,
						OnQuit:  func(context.Context, string) (app.UninstallQuit, error) { return quit, nil },
						Details: []app.UninstallAppDetails{{ID: "code", Size: uninstallfake.Size(612_400_000), Usage: app.UninstallUsed, LastUsed: time.Now().AddDate(-1, 0, 0)}},
						OnLeftovers: func(_ context.Context, id string) (app.UninstallPlan, error) {
							return app.UninstallPlan{AppID: id, Running: id == "arc", Denied: 2, SharedWith: "/Users/me/Applications/Visual Studio Code.app",
								Bundle: &app.UninstallLeftover{ID: id, Kind: app.UninstallKindApp, Size: 612_400_000, Selected: true}, Leftovers: leftovers}, nil
						},
						OnRunUninstaller: func(context.Context, string, func(app.UninstallerStatus)) (app.UninstallerOutcome, error) {
							<-release
							return app.UninstallerOutcome{Removed: removed, Waited: true}, nil
						},
						OnRemove: func(context.Context, app.UninstallRequest, func(cleanup.Progress)) (app.UninstallOutcome, error) {
							<-release
							out := app.UninstallOutcome{App: name, BundleRemoved: removed, Result: uninstallfake.Result(cleanup.CleanResult{Trashed: 5_000_000, Removed: 1, Skipped: 2,
								Failed: []cleanup.Failure{{Path: "/Users/me/Library/Caches/com.microsoft.VSCode", Reason: msg.Raw("in use")}}})}
							if !removed {
								out.BundleFailure = msg.Raw("Needs an administrator.")
							}
							return out, nil
						}}
					a := smallestApp(t, lang, storefake.New(t.TempDir()), shell.Deps{Uninstall: uninstall.Deps{Uninstall: svc, Files: &uninstallfake.Files{}, Platform: platform}}, "uninstall")
					a.WaitFor("id:app-list", wait)
					going, end := "id:removing", "id:done"
					if platform == uninstall.PlatformMac {
						a.Press("id:app-list >> role:option Arc")
						a.WaitFor("id:running", wait)
						wantTextsInside(t, a, "a running app")
						a.Press("id:quit-app")
						a.WaitFor("id:show-app", wait)
						wantTextsInside(t, a, "an app that stays open")
						quit = app.UninstallQuitBackground
						a.Press("id:app-list >> role:option " + name)
						a.Press("id:app-list >> role:option Arc")
						a.WaitFor("id:quit-app", wait)
						a.Press("id:quit-app")
						a.WaitFor("id:show-processes", wait)
						wantTextsInside(t, a, "an app that left a background program")
					} else if going, end = "id:waiting", "id:not-removed"; removed {
						end = "id:leftovers-dialog"
					}
					a.Press("id:app-list >> role:option " + name)
					a.WaitUntil(wait, func() bool { return a.Enabled("id:uninstall") })
					wantTextsInside(t, a, "an app picked")
					a.Press("id:uninstall")
					a.WaitFor("id:confirm", wait)
					wantTextsInside(t, a, "the confirmation")
					a.Press("id:confirm-ok")
					a.WaitFor(going, wait)
					wantTextsInside(t, a, "the uninstall")
					close(release)
					a.WaitFor(end, wait)
					wantTextsInside(t, a, "the end")
				})
			}
		}
	}
}
