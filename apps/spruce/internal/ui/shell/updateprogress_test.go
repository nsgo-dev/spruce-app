package shell_test

import (
	"context"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/shell"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
	"spruce/apps/spruce/internal/ui/updates"
)

// An update accepted on any page shows in the sidebar how far it is, leads to 关于, and goes once it ends.
func TestSidebarShowsAnUpdate(t *testing.T) {
	var n *nav.Navigator
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		updates.Provide(cx)
		n = nav.NewNavigator(cx, nav.Overview)
		return core.View{Style: core.Style{Direction: core.Row, Width: core.Pt(1000), Height: core.Pt(700)}, Children: []core.Node{
			shell.Sidebar{Nav: n, Block: storefake.Provide(cx, storefake.New(t.TempDir()).Deps()).Block},
			core.Text{Content: "check", OnPress: func(core.PressEvent) { updates.Check(cx) }},
		}}
	}, nsgotest.Size(1000, 700), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}),
		nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterSelf, ReadsManifest: true}))
	a.Update = func(bool) core.UpdateCheck {
		return core.UpdateCheck{App: "Spruce", Current: "0.4.0", Version: "0.5.0", Download: "https://example.com/spruce-0.5.0.dmg", Size: 1000}
	}
	step, finish := make(chan int64), make(chan error)
	a.DownloadUpdate = func(_ context.Context, _ core.UpdateCheck, progress func(loaded, total int64)) error {
		for {
			select {
			case loaded := <-step:
				progress(loaded, 1000)
			case err := <-finish:
				return err
			}
		}
	}
	if a.Exists("id:update-progress") {
		t.Error("the sidebar shows an update before there is one")
	}
	a.Press("text:check")
	testlang.UpdateWindow(t, a).Press("id:updater.button.install")
	a.WaitFor("id:update-progress >> text:正在下载更新", wait)
	for _, s := range []struct {
		loaded int64
		want   string
	}{{420, "42%"}, {999, "99%"}} {
		step <- s.loaded
		a.WaitFor("id:update-progress >> text:"+s.want, wait)
	}
	a.Press("id:update-progress")
	if got := n.TakeSettingsTab(); n.Current() != nav.Settings || got != nav.SettingsAbout {
		t.Errorf("it leads to %q, tab %q", n.Current(), got)
	}
	finish <- context.Canceled
	a.WaitForGone("id:update-progress", wait)
}

// A version that was found stays in the sidebar once its window is closed and brings that window back; one the user skips goes.
func TestSidebarOffersAFoundVersion(t *testing.T) {
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		updates.Provide(cx)
		return core.View{Style: core.Style{Direction: core.Row, Width: core.Pt(1000), Height: core.Pt(700)}, Children: []core.Node{
			shell.Sidebar{Nav: nav.NewNavigator(cx, nav.Overview), Block: storefake.Provide(cx, storefake.New(t.TempDir()).Deps()).Block},
			core.Text{Content: "check", OnPress: func(core.PressEvent) { updates.Check(cx) }},
		}}
	}, nsgotest.Size(1000, 700), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}),
		nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterSelf, ReadsManifest: true}))
	a.Update = func(bool) core.UpdateCheck {
		return core.UpdateCheck{App: "Spruce", Current: "0.4.0", Version: "0.5.0", Download: "https://example.com/spruce-0.5.0.dmg", Size: 1000,
			Releases: []core.UpdateRelease{{Version: "0.5.0"}}}
	}
	if a.Exists("id:update-offer") {
		t.Error("the sidebar offers a version nobody found")
	}
	a.Press("text:check")
	testlang.UpdateWindow(t, a).Press("id:updater.button.remind")
	a.WaitFor("id:update-offer >> text:更新到 0.5.0…", wait)
	a.Advance(time.Second)
	a.Press("id:update-offer")
	testlang.UpdateWindow(t, a).Press("id:updater.button.skip")
	a.WaitForGone("id:update-offer", wait)
}
