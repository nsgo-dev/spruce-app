package shell

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/history"
	"spruce/apps/spruce/internal/ui/pages/history/historyfake"
	"spruce/apps/spruce/internal/ui/pages/maintenance/maintenancefake"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

const noticeWait = 5 * time.Second

type fakeCrash struct {
	text string
	err  error
	gone *int
}

func (c fakeCrash) Open() (io.ReadCloser, error) {
	if c.err != nil {
		return nil, c.err
	}
	return io.NopCloser(strings.NewReader(c.text)), nil
}

func (c fakeCrash) Acknowledge() error { *c.gone++; return nil }

func startNotices(t *testing.T, fakes *storefake.Services, crashes ...crashReport) *nsgotest.App {
	t.Helper()
	d := Deps{Stores: fakes.Deps(), Start: nav.History, History: history.Deps{Catalog: historyfake.Catalog(maintenancefake.MacCatalog())},
		crashes: func() ([]crashReport, error) { return crashes, nil }}
	a := testlang.Start(t, core.AppRoot(App(d)), nsgotest.Size(1280, 820))
	a.WaitFor("id:sidebar", noticeWait)
	return a
}

func TestNoStartupNotices(t *testing.T) {
	a := startNotices(t, storefake.New(t.TempDir()))
	for _, id := range []string{"settings-corrupt", "settings-unreadable", "crashed", "crash-report"} {
		if a.Exists("id:" + id) {
			t.Errorf("%s shows after a normal start", id)
		}
	}
}

func TestCorruptSettingsNotice(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Problem = enginesettings.LoadProblem{Kind: enginesettings.LoadCorrupt, Copy: "/copy"}
	gone := 0
	a := startNotices(t, fakes, fakeCrash{gone: &gone})
	a.WaitFor("id:settings-corrupt", noticeWait)
	if a.Exists("id:crashed") {
		t.Error("both notices show at once")
	}
	a.Press("id:settings-corrupt-exclusions")
	// Its page is under the next notice, and what is in use was stored, so the next start says nothing.
	a.WaitFor("id:crashed", noticeWait)
	a.WaitFor("id:settings-page", noticeWait)
	a.WaitUntil(noticeWait, func() bool { return fakes.Deps().Settings.Problem() == enginesettings.LoadProblem{} })
}

func TestUnreadableSettingsNoticeStoresNothing(t *testing.T) {
	fakes := storefake.New(t.TempDir())
	fakes.Problem = enginesettings.LoadProblem{Kind: enginesettings.LoadUnreadable}
	a := startNotices(t, fakes)
	a.WaitFor("id:settings-unreadable", noticeWait)
	a.Press("id:settings-unreadable-ok")
	a.WaitForGone("id:settings-unreadable", noticeWait)
	if fakes.Deps().Settings.Problem().Kind != enginesettings.LoadUnreadable {
		t.Error("the notice stored settings over a file nobody could read")
	}
}

func TestCrashNotice(t *testing.T) {
	gone := 0
	reports := []crashReport{fakeCrash{text: "old", gone: &gone}, fakeCrash{text: "panic: /Users/mia/x", gone: &gone}}
	a := startNotices(t, storefake.New(t.TempDir()), reports...)
	a.WaitFor("id:crashed", noticeWait)
	a.Press("id:crashed-view")
	if got := a.WaitFor("id:crash-report-text", noticeWait).Text; got != "panic: /Users/mia/x" {
		t.Errorf("report %q, want the newest", got)
	}
	a.Press("id:crash-report-back")
	a.WaitFor("id:crashed", noticeWait)
	if gone != 0 {
		t.Fatal("reading a report removed it")
	}
	a.Press("id:crashed-report")
	a.WaitForGone("id:crashed", noticeWait)
	if gone != 0 {
		t.Errorf("%d reports removed, though the user may still export them in 设置 → 关于", gone)
	}
	opened := a.OpenedURLs
	if len(opened) != 1 || !strings.Contains(opened[0], "/issues/new?") || slices.ContainsFunc(opened, func(u string) bool { return strings.Contains(u, "mia") || strings.Contains(u, "panic") }) {
		t.Errorf("opened %q: the address must carry nothing of the report", opened)
	}
}

func TestIgnoredCrashesAreRemoved(t *testing.T) {
	gone := 0
	a := startNotices(t, storefake.New(t.TempDir()), fakeCrash{err: errors.New("gone"), gone: &gone})
	a.WaitFor("id:crashed", noticeWait)
	a.Press("id:crashed-view")
	if got := a.WaitFor("id:crash-report-text", noticeWait).Text; got != "无法读取报告" {
		t.Errorf("report that cannot be read shows %q", got)
	}
	a.Press("id:crash-report-back")
	a.WaitFor("id:crashed-ignore", noticeWait)
	a.Press("id:crashed-ignore")
	a.WaitForGone("id:crashed", noticeWait)
	if gone != 1 {
		t.Errorf("%d reports removed", gone)
	}
}
