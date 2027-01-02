package main

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/advice"
	"spruce/apps/spruce/internal/engine/askai"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/growth"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/pages/space"
	"spruce/apps/spruce/internal/ui/pages/space/spacefake"
	"spruce/apps/spruce/internal/ui/shell"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

// TestScreensSpace shows the 空间透视 page before a scan, scanning a disk and a folder, with the results of a home folder of 302 cells, the list searched, a row and its cell marked, scanning them again in place, on the 大文件 tab with files chosen and searched, and asking before a move to the Trash, for comparison with the design.
func TestScreensSpace(t *testing.T) {
	const wait = 10 * time.Second
	svc := spacefake.Crowded(time.Now().Add(-3 * time.Minute))
	crowded := *svc.Kept
	svc.Kept = nil
	release, again := make(chan struct{}), make(chan struct{})
	svc.OnScan = func(ctx context.Context, path string, progress func(app.SpaceProgress)) (app.SpaceSummary, error) {
		progress(app.SpaceProgress{Files: 182_406, Dirs: 21_380, Bytes: 61.7e9, Path: spacefake.Home + "/Library/Developer/CoreSimulator/Devices"})
		hold := release
		if svc.Current() != nil {
			hold = again
		}
		select {
		case <-hold:
		case <-ctx.Done():
			return app.SpaceSummary{}, ctx.Err()
		}
		return crowded, nil
	}
	fakes := storefake.New(t.TempDir())
	fakes.Locations = app.SpaceLocations{
		Volumes: []app.SpaceVolume{{Path: "/", Name: "Macintosh HD", Total: 494.4e9, Free: 44.8e9, Startup: true}},
		Targets: []app.SpaceTarget{
			{ID: "home", Name: "个人文件夹", Path: spacefake.Home},
			{ID: "downloads", Name: "下载", Path: spacefake.Home + "/Downloads"},
			{ID: "applications", Name: "应用程序", Path: "/Applications"},
		},
	}
	a := screensApp(t, fakes, shell.Deps{Space: space.Deps{Space: svc, Files: &spacefake.Files{}}}, "space")
	a.WaitFor("id:volume-/", wait)
	a.Screenshot("space-idle")

	// A disk's scan fills its ring against the disk's used space; Escape stops it.
	a.Press("id:volume-/")
	a.WaitUntil(wait, func() bool {
		if a.Exists("text:已扫描 182,406 个文件 · " + format.Bytes(61.7e9)) {
			return true
		}
		a.Advance(20 * time.Millisecond)
		return false
	})
	a.Screenshot("space-scanning-disk")
	a.Key("Escape")
	// The stopped scan ends once the service returns; a location pressed before that, or while the start screen fades in, starts nothing.
	a.WaitUntil(wait, func() bool {
		if !a.Exists("id:space-scanning") {
			return true
		}
		a.Advance(20 * time.Millisecond)
		return false
	})
	a.WaitFor("id:target-home", wait)
	a.Advance(time.Second)
	a.Settle()

	a.Press("id:target-home")
	a.WaitUntil(wait, func() bool {
		if a.Exists("text:已扫描 182,406 个文件 · " + format.Bytes(61.7e9)) {
			return true
		}
		a.Advance(20 * time.Millisecond)
		return false
	})
	a.Screenshot("space-scanning")

	close(release)
	a.WaitFor("id:treemap", wait)
	a.WaitUntil(wait, func() bool { return len(a.Query("id:treemap >> role:button")) > 20 })
	a.Settle()
	a.Screenshot("space-results")

	a.Type("id:space-list-search", "folder-02")
	a.WaitUntil(wait, func() bool {
		return a.Exists("id:space-list-shown") && a.Find("id:space-list-shown").Text == "显示 8 / 300 项"
	})
	a.Screenshot("space-search")
	a.Clear("id:space-list-search")
	a.WaitForGone("id:space-list-shown", wait)

	// A row under the pointer rings its cell.
	a.Hover(`id:space-list >> role:option "Projects"`)
	a.Settle()
	a.Screenshot("space-picked")
	a.HoverOut()

	// 重新扫描 keeps the results, with the scan's progress in the header.
	a.Press("id:rescan")
	a.WaitUntil(wait, func() bool {
		if strings.Contains(a.Find("id:space-scan-line").Text, "正在重新扫描 · "+format.Bytes(61.7e9)) {
			return true
		}
		a.Advance(20 * time.Millisecond)
		return false
	})
	a.Screenshot("space-rescanning")
	close(again)
	a.WaitFor("id:rescan", wait)

	a.Press("id:tab-large")
	a.WaitFor(`role:group "大文件"`, wait)
	a.Screenshot("space-large")
	a.Press(`role:checkbox "选择 big.iso"`)
	a.Press(`role:checkbox "选择 data.bin"`)
	a.WaitFor("id:trash-chosen", wait)
	a.Screenshot("space-large-chosen")
	a.Type("id:space-large-search", "data")
	a.WaitFor(`id:page-footer >> text:"1 项"`, wait)
	a.Screenshot("space-large-search")
	a.Press("id:tab-map")
	a.WaitFor("id:treemap", wait)

	a.Press(`id:space-list >> role:button "将 archive-004.zip 移到` + format.In("zh-Hans").Trash() + `"`)
	a.WaitFor("id:trash-confirm", wait)
	a.Screenshot("space-confirm")
	a.Press("id:confirm-cancel")
	a.WaitForGone("id:trash-confirm", wait)
}

// TestScreensSpaceAsk shows 这是什么？ on the 大文件 tab: what is sent, the wait, an answer and a failure, and in words a third longer in the smallest window.
func TestScreensSpaceAsk(t *testing.T) {
	const wait = 10 * time.Second
	docker := spacefake.ISO
	docker.Path, docker.Name, docker.Size = spacefake.Home+"/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw", "Docker.raw", 62e9
	docker.ModTime = time.Now().Add(-3 * 24 * time.Hour)
	release := make(chan error)
	asker := &spacefake.Asker{Installed: []askai.Tool{{ID: "claude", Name: "Claude"}, {ID: "codex", Name: "Codex"}, {ID: "agy", Name: "Antigravity"}},
		OnAsk: func(string, askai.Question) (askai.Answer, error) {
			return askai.Answer{Owner: "Docker Desktop", What: "Docker 的虚拟磁盘，存放所有镜像、容器、数据卷和构建缓存。", Consequence: "镜像可以重新下载，容器和数据卷里的数据会永久丢失。", Verdict: askai.VerdictLost}, <-release
		}}
	open := func(a *nsgotest.App) {
		a.WaitFor("id:tab-large", wait)
		a.Press("id:tab-large")
		a.WaitFor(`id:space-large >> text:"Docker.raw"`, wait)
		// The list does not wait for the tools, which are looked up beside it.
		a.WaitFor("id:space-large >> id:ask-entry >> nth=0", wait)
		a.Settle()
	}
	service := func(large ...app.SpaceEntry) *spacefake.Service {
		svc := spacefake.Crowded(time.Now().Add(-3 * time.Minute))
		svc.Large = large
		return svc
	}
	fakes := storefake.New(t.TempDir())
	a := screensApp(t, fakes, shell.Deps{Space: space.Deps{Space: service(docker, spacefake.ISO, spacefake.Data), Files: &spacefake.Files{}, Ask: asker}}, "space")
	a.WaitFor("id:ask-entry >> nth=0", wait)
	a.Settle()
	a.Screenshot("space-ask-map")
	open(a)
	a.Screenshot("space-ask-row")
	a.Press(`role:button "Docker.raw 是什么？"`)
	a.WaitFor("id:ask-dialog", wait)
	a.Advance(time.Second)
	a.Settle()
	a.Screenshot("space-ask")
	a.Press("id:ask-send")
	a.WaitUntil(wait, func() bool { return a.Find("id:ask-send").Props.Busy })
	a.Screenshot("space-ask-busy")
	release <- nil
	a.WaitFor("id:ask-answer", wait)
	a.Advance(time.Second)
	a.Settle()
	a.Screenshot("space-ask-answer")
	a.Press("id:ask-tool-codex")
	a.WaitFor("id:ask-send", wait)
	a.Press("id:ask-send")
	release <- askai.ErrNoAnswer
	a.WaitFor("text:/Codex 没有给出回答/", wait)
	a.Screenshot("space-ask-failed")

	deps := shell.Deps{Stores: storefake.New(t.TempDir()).Deps(), Space: space.Deps{Space: service(docker), Files: &spacefake.Files{}, Ask: asker}}
	dark := testlang.StartApp(t, shell.App(deps), nsgotest.Size(1280, 820), wallNow, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: true}))
	dark.WaitFor("id:nav-space", wait)
	dark.Press("id:nav-space")
	open(dark)
	dark.Press("id:ask-entry")
	dark.WaitFor("id:ask-send", wait)
	dark.Press("id:ask-send")
	release <- nil
	dark.WaitFor("id:ask-answer", wait)
	dark.Advance(time.Second)
	dark.Settle()
	dark.Screenshot("space-ask-dark")

	for _, lang := range []string{"en", "en-XA"} {
		b := smallestApp(t, lang, storefake.New(t.TempDir()), shell.Deps{Space: space.Deps{Space: service(docker), Files: &spacefake.Files{}, Ask: asker}}, "space")
		b.WaitFor("id:space-list", wait)
		wantTextsInside(t, b, lang+" the folders")
		b.Screenshot("space-ask-map-" + lang)
		open(b)
		wantTextsInside(t, b, lang+" the large files")
		b.Press("id:ask-entry")
		b.WaitFor("id:ask-send", wait)
		wantTextsInside(t, b, lang+" the question")
		b.Press("id:ask-send")
		release <- nil
		b.WaitFor("id:ask-answer", wait)
		wantTextsInside(t, b, lang+" the answer")
		b.Screenshot("space-ask-" + lang)
	}
}

// TestScreensSpaceDenied shows the results of a scan that could not read some folders, without Full Disk Access.
func TestScreensSpaceDenied(t *testing.T) {
	svc := spacefake.New(time.Now().Add(-2 * time.Hour))
	svc.Kept.Denied, svc.Kept.DeniedPaths = 12, []string{spacefake.Home + "/Library/Mail", spacefake.Home + "/Library/Safari"}
	fakes := storefake.New(t.TempDir())
	fakes.Permission = maintenance.PermissionDenied
	a := screensApp(t, fakes, shell.Deps{Space: space.Deps{Space: svc, Files: &spacefake.Files{}}}, "space")
	a.WaitFor("id:denied-banner", 10*time.Second)
	a.WaitFor("id:grant-full-disk-access", 10*time.Second)
	a.Screenshot("space-denied")
}

// spaceGrowthFakes are store fakes for the 最近变化 screens: the startup disk and the quick folders, and 概览's controller on macOS, whose 应用缓存 card covers the first location that grew.
func spaceGrowthFakes(t *testing.T, list []growth.Growth, err error) *storefake.Services {
	fakes := storefake.New(t.TempDir())
	fakes.Locations = app.SpaceLocations{
		Volumes: []app.SpaceVolume{{Path: "/", Name: "Macintosh HD", Total: 494.4e9, Free: 44.8e9, Startup: true}},
		Targets: []app.SpaceTarget{
			{ID: "home", Name: "个人文件夹", Path: spacefake.Home},
			{ID: "downloads", Name: "下载", Path: spacefake.Home + "/Downloads"},
			{ID: "applications", Name: "应用程序", Path: "/Applications"},
		},
	}
	safari := spacefake.Home + "/Library/Caches/com.apple.Safari"
	res := cleanup.ScanResult{Categories: []cleanup.Category{{ID: "system-junk:app-caches", Items: []cleanup.Item{{ID: "safari", Path: safari, Size: 7e9, Selected: true}}, Size: 7e9}}, Items: 1, Size: 7e9}
	fakes.Overview = storefake.NewOverview(app.OverviewState{Phase: app.OverviewIdle, CanUndo: true, Result: &app.OverviewResult{Scan: res,
		Recommendations: []advice.Recommendation{{ID: "app-caches", Title: msg.Raw("应用缓存"), Items: []advice.ItemRef{{CategoryID: "system-junk:app-caches", ItemID: "safari"}}}}}})
	fakes.Overview.GrowthList, fakes.Overview.GrowthErr = list, err
	fakes.Overview.OnUndo = func(context.Context, string) (app.RestoreOutcome, error) {
		return app.RestoreOutcome{RunID: "restore-1", Restored: 1, Bytes: 3e9}, nil
	}
	return fakes
}

// TestScreensSpaceGrowth shows 最近变化 over 7 days on the start screen, then a scan's results right after a move to the Trash with the toast offering 撤销, and after 撤销 put it back and the page scanned again.
func TestScreensSpaceGrowth(t *testing.T) {
	const wait = 10 * time.Second
	now := time.Now()
	home := spacefake.Home
	list := []growth.Growth{
		{Path: home + "/Library/Caches/com.apple.Safari", Icon: "cache", Before: 1.2e9, After: 7.4e9, Since: now.Add(-5 * 24 * time.Hour)},
		{Path: home + "/Library/Developer/Xcode/DerivedData", Label: msg.Raw("Xcode 编译缓存"), Icon: "xcode", Before: 9.8e9, After: 14.1e9, Since: now.Add(-5 * 24 * time.Hour)},
		{Path: home + "/Downloads", Label: msg.Raw("下载"), Icon: "installer", Before: 6.3e9, After: 9.1e9, Since: now.Add(-5 * 24 * time.Hour)},
		{Path: home + "/code/web-app", Icon: "build", Before: 20 << 20, After: 1.6e9, Since: now.Add(-5 * 24 * time.Hour), AtLeast: true},
		{Path: home + "/Movies", Label: msg.Raw("影片"), Icon: "video", Before: 8.2e9, After: 9.4e9, Since: now.Add(-5 * 24 * time.Hour)},
	}
	fakes := spaceGrowthFakes(t, list, nil)
	svc := spacefake.New(now.Add(-time.Minute))
	listing := svc.Listings[0]
	svc.Kept = nil
	// Every scan has an id of its own, as the service gives it.
	scans := 0
	svc.OnScan = func(context.Context, string, func(app.SpaceProgress)) (app.SpaceSummary, error) {
		scans++
		sum := spacefake.Summary(time.Now())
		sum.ScanID = "scan-" + strconv.Itoa(scans)
		return sum, nil
	}
	a := screensApp(t, fakes, shell.Deps{Space: space.Deps{Space: svc, Files: &spacefake.Files{}}}, "space")
	a.WaitFor("id:growth-row-4", wait)
	a.Screenshot("space-growth-7d")

	// The disks and folders load apart from 最近变化.
	a.WaitFor("id:target-home", wait)
	a.Press("id:target-home")
	a.WaitFor(`role:group "个人文件夹 的内容"`, wait)
	// The move takes big.iso out of the listing and the scan's size, as the service does.
	root := spacefake.Root
	root.Size = 7e9
	without := listing
	without.Entry = root
	without.Ancestors = []app.SpaceEntry{root}
	without.Children = slices.DeleteFunc(slices.Clone(listing.Children), func(e app.SpaceEntry) bool { return e.ID == spacefake.ISO.ID })
	svc.SetListing(0, without)
	svc.TrashResult = app.SpaceTrashResult{Trashed: 3e9, Items: 1, Failed: []app.SpaceFailure{}, Root: root, RunID: "run-1", Undoable: true}
	a.Press(`id:space-list >> role:button "将 big.iso 移到` + format.In("zh-Hans").Trash() + `"`)
	a.WaitFor("id:toast-undo", wait)
	a.WaitForGone(`id:space-list >> text:big.iso`, wait)
	a.Screenshot("space-trash-toast")

	svc.SetListing(0, listing)
	a.Press("id:toast-undo")
	a.WaitUntil(wait, func() bool {
		return a.Exists("id:toast-text") && a.Find("id:toast-text").Text == "已放回原处 1 项"
	})
	a.WaitFor(`id:space-list >> text:big.iso`, wait)
	a.Screenshot("space-undo-done")
}

// TestScreensSpaceGrowthEmpty shows 最近变化 before two snapshots exist.
func TestScreensSpaceGrowthEmpty(t *testing.T) {
	fakes := spaceGrowthFakes(t, nil, growth.ErrNoHistory)
	a := screensApp(t, fakes, shell.Deps{Space: space.Deps{Space: &spacefake.Service{Listings: spacefake.Listings()}, Files: &spacefake.Files{}}}, "space")
	a.WaitFor("id:growth-empty", 10*time.Second)
	a.Screenshot("space-growth-empty")
}

// TestSpaceFitsLongerWords checks the 空间透视 page in English, and in words a third longer, in the smallest window.
func TestSpaceFitsLongerWords(t *testing.T) {
	const wait = 10 * time.Second
	for _, lang := range []string{"en", "en-XA"} {
		t.Run(lang, func(t *testing.T) {
			now := time.Now()
			fakes := spaceGrowthFakes(t, []growth.Growth{
				{Path: spacefake.Home + "/Library/Caches/com.apple.Safari", Icon: "cache", Before: 1.2e9, After: 7.4e9, Since: now.Add(-5 * 24 * time.Hour)},
				{Path: spacefake.Home + "/code/web-app", Icon: "build", Before: 20 << 20, After: 1.6e9, Since: now.Add(-5 * 24 * time.Hour), AtLeast: true},
			}, nil)
			fakes.Permission = maintenance.PermissionDenied
			svc := spacefake.New(now)
			result := *svc.Kept
			result.Denied, result.DeniedPaths = 12, []string{spacefake.Home + "/Library/Mail"}
			svc.Kept = nil
			// A file that changed just now asks before it moves.
			svc.Large[0].ModTime = now
			release := make(chan struct{})
			svc.OnScan = func(_ context.Context, _ string, progress func(app.SpaceProgress)) (app.SpaceSummary, error) {
				progress(app.SpaceProgress{Files: 182_406, Dirs: 21_380, Bytes: 61.7e9, Path: spacefake.Home + "/Library/Developer/CoreSimulator/Devices"})
				<-release
				return result, nil
			}
			a := smallestApp(t, lang, fakes, shell.Deps{Space: space.Deps{Space: svc, Files: &spacefake.Files{}}}, "space")
			a.WaitFor("id:growth-row-1", wait)
			a.WaitFor("id:target-home", wait)
			wantTextsInside(t, a, "the start")
			a.Press("id:target-home")
			a.WaitFor("id:space-stop", wait)
			wantTextsInside(t, a, "the scan")
			close(release)
			a.WaitFor("id:grant-full-disk-access", wait)
			a.WaitFor("id:treemap", wait)
			wantTextsInside(t, a, "the results")
			a.Type("id:space-list-search", "o")
			a.WaitFor("id:space-list-shown", wait)
			wantTextsInside(t, a, "a search")
			a.Clear("id:space-list-search")
			a.Press("id:tab-large")
			a.WaitFor("role:checkbox /big.iso/", wait)
			wantTextsInside(t, a, "the large files")
			a.Press("role:checkbox /big.iso/")
			a.WaitFor("id:trash-chosen", wait)
			wantTextsInside(t, a, "a large file chosen")
			a.Press("id:trash-chosen")
			a.WaitFor("id:trash-confirm", wait)
			wantTextsInside(t, a, "the confirmation")
		})
	}
}
