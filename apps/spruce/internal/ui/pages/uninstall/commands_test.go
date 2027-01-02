package uninstall_test

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/uninstall"
)

// wantCommands checks that exactly the commands want can run.
func (p *page) wantCommands(t *testing.T, when string, want ...nav.Command) {
	t.Helper()
	p.Settle()
	var can []nav.Command
	for _, c := range []nav.Command{nav.CommandOpen, nav.CommandReveal, nav.CommandPreview, nav.CommandAsk, nav.CommandTrash, nav.CommandUp, nav.CommandCopy, nav.CommandSelectAll} {
		if p.nav.Commands().Can(c) {
			can = append(can, c)
		}
	}
	if !slices.Equal(can, want) {
		t.Errorf("%s: commands %v can run, want %v", when, can, want)
	}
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

// bundle makes an app's folder in dir and returns its path.
func bundle(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestCommandsFollowThePickedApp: the commands about the picked app run what its buttons do and only when those could, 移到废纸篓 asking first; a dialog holds them all.
func TestCommandsFollowThePickedApp(t *testing.T) {
	p := start(t, macService(), uninstall.PlatformMac)
	p.waitList()
	p.pick("Foo")
	p.WaitFor("id:leftovers", wait)
	p.wantCommands(t, "an app", nav.CommandReveal, nav.CommandTrash, nav.CommandCopy)
	p.Post(func() { p.nav.Commands().Copy() })
	p.Settle()
	if want := copied("/Applications/Foo.app"); !slices.Equal(p.ClipboardFiles, want) {
		t.Errorf("copied %v, want %v", p.ClipboardFiles, want)
	}

	release := p.hold()
	p.wantCommands(t, "under a dialog")
	for _, run := range []func(){p.nav.Commands().Reveal, p.nav.Commands().Trash} {
		p.Post(run)
	}
	p.Key("mod+backspace")
	p.Settle()
	if got := p.files.Paths(); len(got) != 0 || p.Exists("id:confirm") {
		t.Errorf("a command ran under a dialog: revealed %v, asked %v", got, p.Exists("id:confirm"))
	}
	release()

	p.Post(func() { p.nav.Commands().Reveal() })
	p.WaitUntil(wait, func() bool { return slices.Equal(p.files.Paths(), []string{"/Applications/Foo.app"}) })
	p.Post(func() { p.nav.Commands().Trash() })
	p.WaitFor("id:confirm >> text:卸载「Foo」", wait)
	p.wantCommands(t, "while it asks")

	// Nothing is picked once a search finds no app.
	p.Press("id:confirm-cancel")
	p.WaitForGone("id:confirm", wait)
	p.Type("id:search", "zzz")
	p.WaitFor("text:选择一个应用", wait)
	p.wantCommands(t, "nothing picked")
}

// TestDeleteKeyOnWindows: Delete asks to uninstall the picked program on Windows, but not while the search field has the keyboard nor under a dialog; elsewhere it does nothing.
func TestDeleteKeyOnWindows(t *testing.T) {
	for _, tc := range []struct {
		platform uninstall.Platform
		asks     bool
	}{{uninstall.PlatformWindows, true}, {uninstall.PlatformMac, false}} {
		p := start(t, macService(), tc.platform)
		p.waitList()
		p.pick("Bar")
		p.WaitUntil(wait, func() bool { return p.Enabled("id:uninstall") })
		p.Focus("id:search")
		p.Key("delete")
		p.Settle()
		if p.Exists("id:confirm") {
			t.Fatalf("%v: Delete in the search field asks to uninstall", tc.platform)
		}
		// Return leaves the field.
		p.Submit("id:search")
		p.pick("Foo")
		p.WaitUntil(wait, func() bool { return p.Enabled("id:uninstall") })
		release := p.hold()
		p.Key("delete")
		p.Settle()
		if p.Exists("id:confirm") {
			t.Fatalf("%v: Delete asks to uninstall under a dialog", tc.platform)
		}
		release()
		p.Key("delete")
		p.Settle()
		if got := p.Exists("id:confirm"); got != tc.asks {
			t.Errorf("%v: Delete asks to uninstall: %v", tc.platform, got)
		}
	}
}

// TestDroppedAppIsPicked: an app dropped on the page is picked by where its bundle is, also when a search hides it, and nothing is asked or removed; an app not in the list, a file and several items say why not.
func TestDroppedAppIsPicked(t *testing.T) {
	dir := t.TempDir()
	foo, bar, unknown := bundle(t, dir, "Foo.app"), bundle(t, dir, "Bar.app"), bundle(t, dir, "Unknown.app")
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	svc := macService()
	svc.List = []app.UninstallApp{{ID: "foo", Name: "Foo", Path: foo}, {ID: "bar", Name: "Bar", Path: bar}}
	p := start(t, svc, uninstall.PlatformMac)
	p.waitList()
	const body = "id:app-list"
	p.DropFiles(body, fileURL(bar)+"/")
	p.WaitUntil(wait, func() bool { return p.selected() == "Bar" })

	p.Type("id:search", "bar")
	p.WaitUntil(wait, func() bool { return len(p.rows()) == 1 })
	p.DropFiles(body, fileURL(foo))
	p.WaitUntil(wait, func() bool { return p.selected() == "Foo" && len(p.rows()) == 2 })

	for _, bad := range []struct {
		uris []string
		says string
	}{
		{[]string{fileURL(unknown)}, "没有在应用列表里找到它"},
		{[]string{fileURL(file)}, "没有在应用列表里找到它"},
		{[]string{fileURL(foo), fileURL(bar)}, "一次只能拖入一个应用"},
	} {
		p.DropFiles(body, bad.uris...)
		if got := p.WaitFor("id:drop-error", wait).Text; got != bad.says {
			t.Errorf("%v says %q, want %q", bad.uris, got, bad.says)
		}
		if got := p.selected(); got != "Foo" {
			t.Errorf("%v picked %q", bad.uris, got)
		}
	}
	p.pick("Bar")
	p.WaitForGone("id:drop-error", wait)

	release := p.hold()
	p.DropFiles(body, fileURL(foo))
	p.Settle()
	if got := p.selected(); got != "Bar" {
		t.Errorf("a drop under a dialog picked %q", got)
	}
	release()
	if p.Exists("id:confirm") || len(svc.Removes()) != 0 {
		t.Errorf("a drop asked to uninstall: %v, removed %v", p.Exists("id:confirm"), svc.Removes())
	}
}

// TestDroppedAppUnderAnotherName: a path that leads to the bundle by a link picks its app.
func TestDroppedAppUnderAnotherName(t *testing.T) {
	dir := t.TempDir()
	foo, link := bundle(t, dir, "Foo.app"), filepath.Join(dir, "Link.app")
	if err := os.Symlink(foo, link); err != nil {
		t.Skip(err)
	}
	svc := macService()
	svc.List = []app.UninstallApp{{ID: "bar", Name: "Bar"}, {ID: "foo", Name: "Foo", Path: foo}}
	p := start(t, svc, uninstall.PlatformMac)
	p.waitList()
	p.DropFiles("id:app-list", fileURL(link))
	p.WaitUntil(wait, func() bool { return p.selected() == "Foo" })
}

// TestNoDropsOnWindows: a Windows program is no single item, so the page takes none.
func TestNoDropsOnWindows(t *testing.T) {
	takes := func(platform uninstall.Platform) bool {
		p := start(t, macService(), platform)
		p.waitList()
		for v := p.Find("id:app-list"); v != nil; v = v.Parent {
			if v.Events.Has(nsgotest.EventFileDrop) {
				return true
			}
		}
		return false
	}
	if !takes(uninstall.PlatformMac) || takes(uninstall.PlatformWindows) {
		t.Error("the page takes drops on Windows, or none on macOS")
	}
}
