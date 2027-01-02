package space_test

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/space"
	"spruce/apps/spruce/internal/ui/pages/space/spacefake"
)

const largeList = `role:group "大文件"`

// allCommands are the commands about what is chosen.
var allCommands = []nav.Command{nav.CommandOpen, nav.CommandReveal, nav.CommandPreview, nav.CommandAsk, nav.CommandTrash, nav.CommandUp, nav.CommandCopy, nav.CommandSelectAll}

// wantCommands checks that exactly the commands want can run.
func (p *page) wantCommands(t *testing.T, when string, want ...nav.Command) {
	t.Helper()
	p.Settle()
	var can []nav.Command
	for _, c := range allCommands {
		if p.nav.Commands().Can(c) {
			can = append(can, c)
		}
	}
	if !slices.Equal(can, want) {
		t.Errorf("%s: commands %v can run, want %v", when, can, want)
	}
}

// desktopOf is the environment of a desktop with or without a preview for files.
func desktopOf(os core.OS, preview bool) nsgotest.Option {
	return nsgotest.Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop, CanQuickLook: preview})
}

// fileURL is the URL a drop gives, and a copy leaves, for path.
func fileURL(path string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// copied is what the clipboard holds once paths are copied. NSGo takes only absolute paths, which the fixtures' Mac paths are not on Windows, so nothing is copied there.
func copied(paths ...string) []string {
	var urls []string
	for _, path := range paths {
		if filepath.IsAbs(path) {
			urls = append(urls, fileURL(path))
		}
	}
	return urls
}

// hold blocks the page as an open dialog does, until release.
func (p *page) hold() (release func()) {
	var dialog *core.Scope
	p.Post(func() {
		dialog = p.root.Child()
		p.stores.Block.Hold(dialog)
	})
	p.Settle()
	return func() {
		p.Post(func() { dialog.Dispose() })
		p.Settle()
	}
}

func (p *page) isChosen(list, name string) bool {
	return p.Find(list + ` >> role:option "` + name + `"`).Props.Selected
}

// TestCommandsFollowWhatIsChosen: each command can run only on what its button or menu item could, an entry that cannot be moved can still be shown and copied, and an open dialog holds them all.
func TestCommandsFollowWhatIsChosen(t *testing.T) {
	svc := spacefake.New(time.Now())
	p := start(t, svc, newFakes(t), desktopOf(core.OSMacOS, true))
	p.WaitFor(homeList, wait)
	p.wantCommands(t, "nothing chosen")
	p.Press(homeList + ` >> role:option "Projects"`)
	p.wantCommands(t, "a folder", nav.CommandOpen, nav.CommandReveal, nav.CommandTrash, nav.CommandCopy)
	p.Press(homeList + ` >> role:option "big.iso"`)
	p.wantCommands(t, "a file", nav.CommandReveal, nav.CommandPreview, nav.CommandTrash, nav.CommandCopy)
	p.Press(homeList + ` >> role:option "Movies"`)
	p.wantCommands(t, "a locked folder", nav.CommandOpen, nav.CommandReveal, nav.CommandCopy)

	release := p.hold()
	p.wantCommands(t, "under a dialog")
	p.Post(func() { p.nav.Commands().Reveal() })
	p.Post(func() { p.nav.Commands().Open() })
	p.Settle()
	if got := p.files.Reveals(); len(got) != 0 || !p.Exists(homeList) {
		t.Errorf("a command ran under a dialog: revealed %v", got)
	}
	release()

	p.Post(func() { p.nav.Commands().Reveal() })
	p.WaitUntil(wait, func() bool { return slices.Equal(p.files.Reveals(), []string{spacefake.Movies.Path}) })
	p.Press(homeList + ` >> role:option "Projects"`)
	p.Post(func() { p.nav.Commands().Open() })
	p.WaitFor(`role:group "Projects 的内容"`, wait)
	p.wantCommands(t, "in a folder", nav.CommandUp)
	p.Post(func() { p.nav.Commands().Up() })
	p.WaitFor(homeList, wait)
	// 移到废纸篓 asks first here, as the row's button does.
	p.Post(func() { p.nav.Commands().Trash() })
	p.WaitFor("id:trash-confirm", wait)
	if len(svc.Trashes()) != 0 {
		t.Errorf("moved %v without asking", svc.Trashes())
	}
}

// TestLargeFileCommands: 全选 chooses the large files that can be moved, in the search's result only, and leaves the locked ones out, as Cmd+A does; 拷贝 takes every row chosen.
func TestLargeFileCommands(t *testing.T) {
	svc := spacefake.New(time.Now())
	locked := spacefake.Entry(8, app.SpaceFile, "system.img", 5e9)
	locked.Locked = msg.Raw("系统文件不能移走")
	svc.Large = []app.SpaceEntry{locked, spacefake.ISO, spacefake.Data}
	p := start(t, svc, newFakes(t), desktopOf(core.OSMacOS, true))
	p.WaitFor(homeList, wait)
	p.Press("id:tab-large")
	p.WaitFor(largeList, wait)
	p.wantCommands(t, "nothing chosen", nav.CommandSelectAll)

	p.Post(func() { p.nav.Commands().SelectAll() })
	p.WaitFor(`id:page-footer >> text:"2 项"`, wait)
	if p.isChosen(largeList, "system.img") {
		t.Error("全选 chose a file that cannot be moved")
	}
	p.wantCommands(t, "two chosen", nav.CommandPreview, nav.CommandTrash, nav.CommandCopy, nav.CommandSelectAll)
	p.Post(func() { p.nav.Commands().Copy() })
	p.Settle()
	if want := copied(spacefake.ISO.Path, spacefake.Data.Path); !slices.Equal(p.ClipboardFiles, want) {
		t.Errorf("copied %v, want %v", p.ClipboardFiles, want)
	}

	// A locked file pressed alone is chosen, to be shown or copied; the list's own Cmd+A then leaves it out.
	p.Press(largeList + ` >> role:option "system.img"`)
	p.wantCommands(t, "a locked file", nav.CommandReveal, nav.CommandPreview, nav.CommandCopy, nav.CommandSelectAll)
	p.Key("mod+a")
	p.WaitFor(`id:page-footer >> text:"2 项"`, wait)
	if p.isChosen(largeList, "system.img") {
		t.Error("Cmd+A chose a file that cannot be moved")
	}

	p.Type("id:space-large-search", "data")
	p.WaitUntil(wait, func() bool { return len(p.Query(largeList+" >> role:option")) == 1 })
	p.Post(func() { p.nav.Commands().SelectAll() })
	p.Post(func() { p.nav.Commands().Copy() })
	p.Settle()
	if want := copied(spacefake.Data.Path); !slices.Equal(p.ClipboardFiles, want) {
		t.Errorf("copied %v from the search's result, want %v", p.ClipboardFiles, want)
	}
}

// TestSearchingTheLists: 查找 goes to the field of the list that shows, the list and its count follow the name typed, a row the search hides is no longer chosen, and Escape brings every row back.
func TestSearchingTheLists(t *testing.T) {
	svc := spacefake.New(time.Now())
	p := start(t, svc, newFakes(t), desktopOf(core.OSMacOS, false))
	p.WaitFor(homeList, wait)
	p.Post(func() { p.nav.Commands().Find() })
	p.WaitUntil(wait, func() bool { return p.Find("id:space-list-search").Focused })
	p.Press(homeList + ` >> role:option "Projects"`)
	p.Type("id:space-list-search", "BIG")
	p.WaitUntil(wait, func() bool { return len(p.Query(homeList+" >> role:option")) == 1 })
	if got := p.Find("id:space-list-shown").Text; got != "显示 1 / 3 项" {
		t.Errorf("count %q", got)
	}
	if len(p.cellLabels()) == 0 {
		t.Error("the map lost its cells to the list's search")
	}
	p.wantCommands(t, "the chosen row hidden")
	p.Key("Escape")
	p.WaitUntil(wait, func() bool { return len(p.Query(homeList+" >> role:option")) == 5 })
	if p.isChosen(homeList, "Projects") || p.Exists("id:space-list-shown") {
		t.Errorf("after Escape: the hidden row chosen %v, a count %v", p.isChosen(homeList, "Projects"), p.Exists("id:space-list-shown"))
	}
	// A folder above the ones listed is in every path, so it finds nothing.
	p.Type("id:space-list-search", filepath.Base(spacefake.Home))
	if got := p.WaitFor("id:space-list-no-matches", wait).Text; got != "没有匹配的项目" {
		t.Errorf("no matches: %q", got)
	}
	// The search belongs to the folder: the next one shows whole.
	p.Clear("id:space-list-search")
	p.Type("id:space-list-search", "proj")
	p.WaitUntil(wait, func() bool { return len(p.Query(homeList+" >> role:option")) == 1 })
	p.Press(homeList + ` >> role:button "Projects"`)
	p.WaitFor(`role:group "Projects 的内容"`, wait)
	if got := p.Find("id:space-list-search").Text; got != "" {
		t.Errorf("the search %q followed into the next folder", got)
	}

	p.Press("id:tab-large")
	p.WaitFor(largeList, wait)
	p.Post(func() { p.nav.Commands().Find() })
	p.WaitUntil(wait, func() bool { return p.Find("id:space-large-search").Focused })
	p.Press(`role:checkbox "选择 big.iso"`)
	p.Press(`role:checkbox "选择 data.bin"`)
	p.WaitFor(`id:page-footer >> text:"2 项"`, wait)
	// Only data.bin lies in Projects.
	p.Type("id:space-large-search", "projects")
	p.WaitFor(`id:page-footer >> text:"1 项"`, wait)
	if got := p.Find("id:space-large-shown").Text; got != "显示 1 / 2 项" {
		t.Errorf("large count %q", got)
	}
	p.Key("Escape")
	p.WaitUntil(wait, func() bool { return len(p.Query(largeList+" >> role:option")) == 2 })
	if p.isChosen(largeList, "big.iso") || !p.isChosen(largeList, "data.bin") {
		t.Error("the file the search hid is chosen again, or the one it kept is not")
	}
}

// TestCellPressedClearsASearchThatHidesItsRow: the map shows the whole folder, so a cell can name a row the search hides.
func TestCellPressedClearsASearchThatHidesItsRow(t *testing.T) {
	p := start(t, spacefake.New(time.Now()), newFakes(t))
	p.WaitFor(homeList, wait)
	p.WaitFor(`id:treemap >> text:"big.iso"`, wait)
	p.Type("id:space-list-search", "proj")
	p.WaitUntil(wait, func() bool { return len(p.Query(homeList+" >> role:option")) == 1 })
	p.Press(`id:treemap >> text:"big.iso"`)
	p.WaitUntil(wait, func() bool { return len(p.Query(homeList+" >> role:option")) == 5 })
	if !p.isChosen(homeList, "big.iso") {
		t.Error("the cell's row is not chosen")
	}
}

// TestDeleteKeyOnWindows: Delete asks to move what is chosen on Windows, as Ctrl+Backspace does, but not while a search field has the keyboard nor under a dialog; elsewhere it does nothing.
func TestDeleteKeyOnWindows(t *testing.T) {
	for _, tc := range []struct {
		os   core.OS
		asks bool
	}{{core.OSWindows, true}, {core.OSMacOS, false}} {
		p := start(t, spacefake.New(time.Now()), newFakes(t), desktopOf(tc.os, false))
		p.WaitFor(homeList, wait)
		p.Press(homeList + ` >> role:option "Projects"`)
		p.Focus("id:space-list-search")
		for _, key := range []string{"delete", "mod+backspace"} {
			p.Key(key)
			p.Settle()
			if p.Exists("id:trash-confirm") {
				t.Fatalf("%v: %s in the search field asks to move the row", tc.os, key)
			}
		}
		// Choosing a row takes the keyboard from the field.
		p.Press(homeList + ` >> role:option "big.iso"`)
		release := p.hold()
		p.Key("delete")
		p.Settle()
		if p.Exists("id:trash-confirm") {
			t.Fatalf("%v: Delete asks to move the row under a dialog", tc.os)
		}
		release()
		p.Key("delete")
		p.Settle()
		if got := p.Exists("id:trash-confirm"); got != tc.asks {
			t.Errorf("%v: Delete asks to move the row: %v", tc.os, got)
		}
	}
}

// TestPreview: 快速查看 is there for a file, where the system has a preview, and shows it; a file gone since the scan says so.
func TestPreview(t *testing.T) {
	const item = "快速查看"
	svc := spacefake.New(time.Now())
	file := spacefake.ISO
	file.Path = filepath.Join(t.TempDir(), "big.iso")
	if err := os.WriteFile(file.Path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	home := svc.Listings[0]
	home.Children = []app.SpaceEntry{spacefake.Projects, file}
	svc.SetListing(0, home)
	menu := func(p *page, name string, size int64) []string {
		p.RightClick(homeList + ` >> role:option "` + name + `" >> text:"` + spacefake.Size(size) + `"`)
		return p.menuLabels()
	}

	p := start(t, svc, newFakes(t), desktopOf(core.OSMacOS, false))
	p.WaitFor(homeList, wait)
	if got := menu(p, "big.iso", 3e9); slices.Contains(got, item) {
		t.Errorf("menu %q without a preview on the system", got)
	}
	p.ClosePopup()

	var trace strings.Builder
	p = start(t, svc, newFakes(t), desktopOf(core.OSMacOS, true), nsgotest.Trace(&trace))
	p.WaitFor(homeList, wait)
	if got := menu(p, "Projects", 6e9); slices.Contains(got, item) {
		t.Errorf("a folder's menu %q", got)
	}
	p.ClosePopup()
	if got := menu(p, "big.iso", 3e9); len(got) == 0 || got[0] != item {
		t.Fatalf("a file's menu %q", got)
	}
	if strings.Contains(trace.String(), "quick-look") {
		t.Fatal("a preview before one was asked for")
	}
	p.ChoosePopup(item)
	p.Settle()
	if !strings.Contains(trace.String(), "quick-look") || p.Exists("id:space-notice-error") {
		t.Errorf("no preview was shown; notice %v", p.Exists("id:space-notice-error"))
	}
	if err := os.Remove(file.Path); err != nil {
		t.Fatal(err)
	}
	p.Press(homeList + ` >> role:option "big.iso"`)
	p.Post(func() { p.nav.Commands().Preview() })
	if got := p.WaitFor("id:space-notice-error", wait).Text; got != "无法快速查看「big.iso」" {
		t.Errorf("notice %q", got)
	}
}

// TestDroppedFolderIsScanned: one folder dropped on the start screen or the results is scanned as a picked one is; a file, several items, a drop during a scan and one under a dialog start none.
func TestDroppedFolderIsScanned(t *testing.T) {
	dir := t.TempDir()
	music, file := filepath.Join(dir, "Music"), filepath.Join(dir, "a.txt")
	if err := os.Mkdir(music, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, view string
		svc        *spacefake.Service
	}{
		{"start", "id:space-start", &spacefake.Service{Listings: spacefake.Listings()}},
		{"results", "id:space-results", spacefake.New(time.Now())},
	} {
		p := start(t, tc.svc, newFakes(t))
		p.WaitFor(tc.view, wait)
		for _, bad := range []struct {
			uris []string
			says string
		}{
			{[]string{fileURL(file)}, "只能分析文件夹"},
			{[]string{fileURL(music), fileURL(dir)}, "一次只能分析一个文件夹"},
		} {
			p.DropFiles(tc.view, bad.uris...)
			p.WaitUntil(wait, func() bool { x := p.stores.Toasts.Current(); return x != nil && x.Text == bad.says })
			if p.Exists("id:space-error") {
				t.Errorf("%s: %v left an error on the page", tc.name, bad.uris)
			}
		}
		release := p.hold()
		p.DropFiles(tc.view, fileURL(music))
		p.Settle()
		if got := tc.svc.Scans(); len(got) != 0 {
			t.Fatalf("%s: scans %v", tc.name, got)
		}
		release()

		p.DropFiles(tc.view, fileURL(music))
		p.WaitFor("text:正在分析「Music」…", wait)
		p.WaitUntil(wait, func() bool { return slices.Equal(tc.svc.Scans(), []string{music}) })
	}
}

// TestDropDuringARescan: the results stay while their location is scanned again, and folders dropped on them then are left alone, with no word about how many there were.
func TestDropDuringARescan(t *testing.T) {
	svc := spacefake.New(time.Now())
	p := start(t, svc, newFakes(t))
	p.WaitFor(homeList, wait)
	p.Press("id:rescan")
	p.WaitFor("id:space-stop", wait)
	p.WaitUntil(wait, func() bool { return len(svc.Scans()) == 1 })
	p.DropFiles("id:space-results", fileURL(t.TempDir()))
	p.DropFiles("id:space-results", fileURL(t.TempDir()), fileURL(t.TempDir()))
	p.Settle()
	if got := svc.Scans(); len(got) != 1 || p.stores.Toasts.Current() != nil || len(svc.Trashes()) != 0 {
		t.Errorf("scans %v, message %v, trashes %v", got, p.stores.Toasts.Current(), svc.Trashes())
	}
}

func TestMatching(t *testing.T) {
	entries := []app.SpaceEntry{spacefake.Projects, spacefake.ISO, spacefake.Data, spacefake.Other}
	for _, tc := range []struct {
		query string
		want  []app.SpaceEntry
	}{
		{" ", entries},
		{"BIG", []app.SpaceEntry{spacefake.ISO}},
		{"projects", []app.SpaceEntry{spacefake.Projects, spacefake.Data}},
		{filepath.Base(spacefake.Home), nil},
		{spacefake.Data.Path, []app.SpaceEntry{spacefake.Data}},
	} {
		if got := space.Matching(entries, tc.query, spacefake.Home); !slices.EqualFunc(got, tc.want, func(a, b app.SpaceEntry) bool { return a.ID == b.ID }) {
			t.Errorf("Matching(%q) = %v", tc.query, got)
		}
	}
}
