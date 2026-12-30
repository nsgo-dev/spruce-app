package space_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/space/spacefake"
)

// The disks, the folders and the scanned location keep the names the fixture gives them.

func TestStartInEnglish(t *testing.T) {
	now := time.Now()
	p := start(t, &spacefake.Service{Listings: spacefake.Listings()}, growthFakes(t, now), nsgotest.Locale("en"))
	p.WaitFor("id:growth-row-0", wait)
	disk := p.WaitFor("id:volume-/", wait)
	if want := "Macintosh HD, " + spacefake.Size(120e9) + " free of " + spacefake.Size(500e9) + ", 76% used"; disk.Props.Label != want {
		t.Errorf("disk label %q", disk.Props.Label)
	}
	p.Find("id:choose-folder >> text:Choose another folder…")
	p.Find(`id:space-growth >> role:header "Recent changes"`)
	p.Find("id:growth-7d >> text:7 days")
	p.Find("id:space-growth >> text:Recorded once a day and kept for 90 days.")
	if got := p.Find("id:growth-row-0-text").Text; got != "Up "+spacefake.Size(6e9)+" from "+now.Add(-3*24*time.Hour).Weekday().String() {
		t.Errorf("row 0 %q", got)
	}
	if got := p.Find("id:growth-row-1-text").Text; got != "Up at least "+spacefake.Size(2e9)+" from 6 hours ago" {
		t.Errorf("row 1 %q", got)
	}
}

func TestResultsInEnglish(t *testing.T) {
	const list = `role:group "Contents of 个人文件夹"`
	words := format.In("en")
	svc := spacefake.New(time.Now())
	svc.Kept.Denied, svc.Kept.DeniedPaths = 1, []string{spacefake.Home + "/Library/Mail"}
	fakes := undoable(t)
	fakes.Permission = maintenance.PermissionDenied
	p := start(t, svc, fakes, nsgotest.Locale("en"))
	p.WaitFor(list, wait)
	p.Find(list + " >> text:4 other items")
	p.Find(list + " >> text:30 small files")
	p.Find(list + " >> text:60% · 4,000 files")
	p.Find(list + ` >> role:button "Show big.iso in ` + words.FileManager() + `"`)
	if got := p.cellLabels(); !slices.Contains(got, "Open Projects, "+spacefake.Size(6e9)) {
		t.Errorf("cells %q", got)
	}
	if l, v := p.actionStat(false); l != "Last scan" || v != "just now" {
		t.Errorf("end stat %q %q", l, v)
	}
	p.Find("text:1 folder couldn't be read for lack of permission")
	p.WaitFor("text:Turn on Full Disk Access and scan again to count these folders", wait)

	// Projects sits right under the scanned location, so moving it asks first.
	p.Press(list + ` >> role:button "Move Projects to ` + words.Trash() + `"`)
	p.WaitFor("id:trash-confirm", wait)
	p.Find("id:trash-confirm >> text:“Projects” (" + spacefake.Size(6e9) + ") will be moved to the " + words.Trash() + ". You can undo the move afterwards.")
	p.Key("Escape")
	p.WaitForGone("id:trash-confirm", wait)

	p.Press("id:tab-large")
	p.WaitFor(`role:group "Large files"`, wait)
	p.Find("id:space-large-settings >> text:" + nav.Settings.TitleIn("en"))
	p.Find("id:space-large-note >> text:Files of " + spacefake.Size(500e6) + " or more in “个人文件夹”, 200 at most. You can change the size in")
}

// TestLanguageChangesWhileThePageShows checks that the page's words follow a change of language and that the folder open stays open.
func TestLanguageChangesWhileThePageShows(t *testing.T) {
	p := start(t, spacefake.New(time.Now()), newFakes(t))
	p.WaitFor(homeList, wait)
	p.Press(homeList + ` >> role:button "Projects"`)
	p.WaitFor(`role:group "Projects 的内容"`, wait)

	p.Post(func() { p.root.SetLocale("en") })
	p.WaitFor(`role:group "Contents of Projects"`, wait)
	p.Find("id:rescan >> text:Scan again")
	if l, _ := p.actionStat(false); l != "Last scan" {
		t.Errorf("stat %q", l)
	}
	if n := len(p.svc.Scans()); n != 0 {
		t.Errorf("%d scans after the change", n)
	}

	p.Post(func() { p.root.SetLocale("zh-Hans") })
	p.WaitFor(`role:group "Projects 的内容"`, wait)
}

// TestCutGroupNameShowsWholeUnderThePointer checks the name of a folded group, which has no path for the row's tooltip, in the width the smallest window leaves the page.
func TestCutGroupNameShowsWholeUnderThePointer(t *testing.T) {
	p := start(t, spacefake.New(time.Now()), newFakes(t), nsgotest.Locale("en"), nsgotest.Size(732, 680), desktopOf(core.OSMacOS, false))
	p.WaitFor("id:space-list >> text:30 small files", wait)
	// The row learns its width from its first layout, as the folder fades in.
	p.Advance(time.Second)
	p.Settle()
	before := len(p.Query("text:30 small files"))
	p.Hover("id:space-list >> text:30 small files")
	p.WaitUntil(wait, func() bool {
		p.Advance(40 * time.Millisecond)
		return len(p.Query("text:30 small files")) == before+1
	})
}
