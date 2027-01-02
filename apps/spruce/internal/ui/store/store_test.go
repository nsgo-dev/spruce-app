package store

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/testlang"
)

type host struct {
	root  *core.Scope
	mu    sync.Mutex
	posts []func()
	// posters are the goroutines that posted, by goid.
	posters map[int64]bool
}

// goid is the current goroutine's ID, from its stack trace's first line ("goroutine 42 [running]:").
func goid() int64 {
	var buf [64]byte
	line := strings.TrimPrefix(string(buf[:runtime.Stack(buf[:], false)]), "goroutine ")
	id, err := strconv.ParseInt(line[:strings.IndexByte(line, ' ')], 10, 64)
	if err != nil {
		panic(err)
	}
	return id
}

// answer remembers the goroutine a fake service answered a request on, so a test can wait until that goroutine has posted the answer to the stores instead of guessing how long it takes.
type answer struct{ id atomic.Int64 }

// mark records the calling goroutine.
func (a *answer) mark() {
	if a != nil {
		a.id.Store(goid())
	}
}

// delivered waits until the goroutine a marked has posted, then runs every post.
func (h *host) delivered(t *testing.T, a *answer) {
	t.Helper()
	h.until(t, func() bool {
		id := a.id.Load()
		h.mu.Lock()
		defer h.mu.Unlock()
		return id != 0 && h.posters[id]
	})
	h.drain()
}

func newHost(t *testing.T) *host {
	h := &host{}
	h.root = core.NewRoot(core.RootOptions{
		Post: func(fn func()) {
			id := goid()
			h.mu.Lock()
			h.posts = append(h.posts, fn)
			if h.posters == nil {
				h.posters = map[int64]bool{}
			}
			h.posters[id] = true
			h.mu.Unlock()
		},
		Clock:  core.NewManualClock(time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)),
		Report: func(err error) { t.Errorf("graph failed: %v", err) },
	})
	t.Cleanup(h.root.Dispose)
	return h
}

func (h *host) drain() {
	for {
		h.mu.Lock()
		posts := h.posts
		h.posts = nil
		h.mu.Unlock()
		if len(posts) == 0 {
			return
		}
		for _, fn := range posts {
			fn()
		}
	}
}

func (h *host) until(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached")
		}
		h.drain()
		time.Sleep(time.Millisecond)
	}
}

// fakeSettings answers Update after release receives, clamping CPUThreshold to at least 10.
type fakeSettings struct {
	mu      sync.Mutex
	cur     settings.AppSettings
	release chan struct{}
	fail    bool
}

func (f *fakeSettings) Get() settings.AppSettings {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cur
}

func (f *fakeSettings) Update(next settings.AppSettings) (settings.AppSettings, error) {
	if f.release != nil {
		<-f.release
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return f.cur, errors.New("无法保存设置，详情已记录到日志")
	}
	next.Health.CPUThreshold = max(next.Health.CPUThreshold, 10)
	f.cur = next
	return f.cur, nil
}

func (f *fakeSettings) Reset() (settings.AppSettings, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cur = settings.AppSettings{Health: settings.HealthSettings{CPUThreshold: 40}}
	return f.cur, nil
}

func (f *fakeSettings) Limits() app.SettingsLimits    { return app.SettingsLimits{MaxPaths: 200} }
func (f *fakeSettings) Problem() settings.LoadProblem { return settings.LoadProblem{} }
func (f *fakeSettings) About() (app.AppAbout, error)  { return app.AppAbout{Version: "0.1.0"}, nil }

type fakeFeed struct{ ch chan settings.AppSettings }

func (f fakeFeed) Subscribe() (<-chan settings.AppSettings, func()) { return f.ch, func() {} }

type fakeHistory struct{ runs chan history.Run }

func (f fakeHistory) List(int) ([]history.Run, error) { return []history.Run{{ID: "a"}}, nil }
func (f fakeHistory) Clear() error                    { return nil }
func (f fakeHistory) Subscribe() (<-chan history.Run, func(), bool) {
	return f.runs, func() {}, true
}
func (f fakeHistory) Restorable([]history.Run, time.Time) map[string]bool    { return nil }
func (f fakeHistory) RestorableItems(string, time.Time) []app.RestorableItem { return nil }

type fakeAlerts struct {
	initial []health.Alert
	ch      chan []health.Alert
	block   chan struct{}
	// answered, when set, records the goroutine Alerts answered on.
	answered *answer
}

func (f fakeAlerts) Alerts() []health.Alert {
	<-f.block
	f.answered.mark()
	return f.initial
}
func (f fakeAlerts) Subscribe() (<-chan []health.Alert, func()) { return f.ch, func() {} }
func (f fakeAlerts) OpenSystemMonitor(context.Context) error    { return nil }

type fakePermissions struct{ state maintenance.PermissionState }

func (f fakePermissions) FullDiskAccess() (maintenance.PermissionState, error) { return f.state, nil }

type fakeLocations struct{}

func (fakeLocations) Locations(context.Context) app.SpaceLocations {
	return app.SpaceLocations{Targets: []app.SpaceTarget{{ID: "home"}}}
}

func newStores(t *testing.T, h *host, s SettingsService, alerts fakeAlerts, feed fakeFeed, runs chan history.Run) *Stores {
	return New(h.root, t.Context(), Deps{Settings: s, SettingsFeed: feed, History: fakeHistory{runs}, Alerts: alerts,
		Permissions: fakePermissions{maintenance.PermissionDenied}, Locations: fakeLocations{}})
}

func TestSettingsSaveKeepsOnlyTheLatestAnswer(t *testing.T) {
	h := newHost(t)
	fs := &fakeSettings{release: make(chan struct{})}
	feed := fakeFeed{make(chan settings.AppSettings, 1)}
	feed.ch <- settings.AppSettings{}
	block := make(chan struct{})
	close(block)
	st := newStores(t, h, fs, fakeAlerts{ch: make(chan []health.Alert), block: block}, feed, make(chan history.Run))
	h.until(t, st.Settings.Loaded)

	first, second := st.Settings.Value(), st.Settings.Value()
	first.Health.CPUThreshold, second.Health.CPUThreshold = 5, 70
	var answers []int
	st.Settings.Save(first, func(v settings.AppSettings, err error) { answers = append(answers, v.Health.CPUThreshold) })
	st.Settings.Save(second, func(v settings.AppSettings, err error) { answers = append(answers, v.Health.CPUThreshold) })
	if got := st.Settings.Value().Health.CPUThreshold; got != 70 {
		t.Fatalf("optimistic value %d", got)
	}
	// The second Save goes out once the first has answered, so the service stores them in the order they were made.
	fs.release <- struct{}{}
	h.until(t, func() bool { return len(answers) == 1 })
	if got := st.Settings.Value().Health.CPUThreshold; got != 70 {
		t.Fatalf("the first answer replaced the latest Save: %d", got)
	}
	fs.release <- struct{}{}
	h.until(t, func() bool { return len(answers) == 2 })
	if !slices.Equal(answers, []int{10, 70}) || fs.Get().Health.CPUThreshold != 70 || st.Settings.Value().Health.CPUThreshold != 70 {
		t.Errorf("answers %v, stored %d, value %d", answers, fs.Get().Health.CPUThreshold, st.Settings.Value().Health.CPUThreshold)
	}

	gen := st.Settings.Generation()
	done := false
	st.Settings.Reset(func(error) { done = true })
	h.until(t, func() bool { return done })
	if st.Settings.Generation() != gen+1 || st.Settings.Value().Health.CPUThreshold != 40 {
		t.Errorf("after reset: gen %d, value %+v", st.Settings.Generation(), st.Settings.Value().Health)
	}
}

// TestSettingsChangeKeepsTheRest: a choice made in passing stores it alone, over what the service holds then and not over what the store last showed.
func TestSettingsChangeKeepsTheRest(t *testing.T) {
	h := newHost(t)
	fs := &fakeSettings{}
	feed := fakeFeed{make(chan settings.AppSettings, 1)}
	feed.ch <- settings.AppSettings{}
	block := make(chan struct{})
	close(block)
	st := newStores(t, h, fs, fakeAlerts{ch: make(chan []health.Alert), block: block}, feed, make(chan history.Run))
	h.until(t, st.Settings.Loaded)
	fs.mu.Lock()
	fs.cur.Health.CPUThreshold = 70
	fs.mu.Unlock()
	st.Settings.Change(func(s *settings.AppSettings) { s.General.AskTool = "codex" })
	h.until(t, func() bool { return st.Settings.Value().General.AskTool == "codex" })
	if got := fs.Get(); got.General.AskTool != "codex" || got.Health.CPUThreshold != 70 || st.Settings.Value().Health.CPUThreshold != 70 {
		t.Errorf("stored %+v %+v", got.General, got.Health)
	}
}

// orderedSettings answers each Update when its value's channel is closed, so a test decides when each answers; a value in fail fails. got records the values in the order they reached it.
type orderedSettings struct {
	fakeSettings
	gates map[int]chan struct{}
	fail  map[int]bool
	got   []int
}

func (f *orderedSettings) Update(next settings.AppSettings) (settings.AppSettings, error) {
	f.mu.Lock()
	f.got = append(f.got, next.Health.CPUThreshold)
	f.mu.Unlock()
	<-f.gates[next.Health.CPUThreshold]
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail[next.Health.CPUThreshold] {
		return f.cur, errors.New("无法保存设置，详情已记录到日志")
	}
	f.cur = next
	return f.cur, nil
}

func (f *orderedSettings) reached() []int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.got)
}

// TestSettingsNewerSaveWaitsForTheOlder: two switches flipped in a row save twice; the newer save reaches the service only once the older one, which fails here, has answered, so the older can never be stored over the newer, and the value stays the newer one throughout.
func TestSettingsNewerSaveWaitsForTheOlder(t *testing.T) {
	h := newHost(t)
	fs := &orderedSettings{gates: map[int]chan struct{}{50: make(chan struct{}), 70: make(chan struct{})}, fail: map[int]bool{50: true}}
	fs.cur.Health.CPUThreshold = 40
	feed := fakeFeed{make(chan settings.AppSettings, 1)}
	feed.ch <- fs.cur
	block := make(chan struct{})
	close(block)
	st := newStores(t, h, fs, fakeAlerts{ch: make(chan []health.Alert), block: block}, feed, make(chan history.Run))
	h.until(t, st.Settings.Loaded)
	older, newer := st.Settings.Value(), st.Settings.Value()
	older.Health.CPUThreshold, newer.Health.CPUThreshold = 50, 70
	var olderErr error
	olderDone, newerDone := false, false
	st.Settings.Save(older, func(_ settings.AppSettings, err error) { olderErr, olderDone = err, true })
	st.Settings.Save(newer, func(settings.AppSettings, error) { newerDone = true })
	h.until(t, func() bool { return len(fs.reached()) > 0 })
	if got := fs.reached(); !slices.Equal(got, []int{50}) {
		t.Fatalf("while the older save waits the service got %v", got)
	}
	close(fs.gates[50])
	h.until(t, func() bool { return olderDone })
	if got := st.Settings.Value().Health.CPUThreshold; olderErr == nil || got != 70 {
		t.Errorf("after the older, failed answer: value %d, err %v", got, olderErr)
	}
	close(fs.gates[70])
	h.until(t, func() bool { return newerDone })
	if got := fs.reached(); !slices.Equal(got, []int{50, 70}) {
		t.Errorf("the service got %v", got)
	}
	if got := st.Settings.Value().Health.CPUThreshold; got != 70 || fs.Get().Health.CPUThreshold != 70 {
		t.Errorf("after the newer answer: value %d, stored %d", got, fs.Get().Health.CPUThreshold)
	}
}

// heldSettings answers a Get with what it read before hold receives.
type heldSettings struct {
	fakeSettings
	hold chan struct{}
	read atomic.Int32
}

func (f *heldSettings) Get() settings.AppSettings {
	v := f.fakeSettings.Get()
	f.read.Add(1)
	if f.hold != nil {
		<-f.hold
	}
	return v
}

// TestSettingsReadBeforeASaveNeverUndoesIt: what the feed's announcement of an older change reads, before the user's choice is stored, is not shown over it, whether it arrives before the save has answered or after, and the settings are read once more then.
func TestSettingsReadBeforeASaveNeverUndoesIt(t *testing.T) {
	for _, late := range []bool{false, true} {
		t.Run(fmt.Sprintf("late=%t", late), func(t *testing.T) {
			h := newHost(t)
			fs := &heldSettings{fakeSettings: fakeSettings{release: make(chan struct{})}}
			fs.cur.Health.CPUThreshold = 40
			feed := fakeFeed{make(chan settings.AppSettings, 1)}
			feed.ch <- fs.cur
			block := make(chan struct{})
			close(block)
			st := newStores(t, h, fs, fakeAlerts{ch: make(chan []health.Alert), block: block}, feed, make(chan history.Run))
			h.until(t, st.Settings.Loaded)
			var shown []int
			h.root.Effect(func() { shown = append(shown, st.Settings.Value().Health.CPUThreshold) })
			h.drain()
			shown = nil

			next := st.Settings.Value()
			next.Health.CPUThreshold = 70
			saved := false
			save := func() { st.Settings.Save(next, func(settings.AppSettings, error) { saved = true }) }
			if late {
				fs.hold = make(chan struct{})
				feed.ch <- fs.cur
				h.until(t, func() bool { return fs.read.Load() == 2 })
				save()
			} else {
				save()
				feed.ch <- fs.cur
				h.until(t, func() bool { return len(feed.ch) == 0 })
				for range 50 {
					h.drain()
					time.Sleep(time.Millisecond)
				}
			}
			reads := fs.read.Load()
			fs.release <- struct{}{}
			h.until(t, func() bool { return saved })
			if late {
				close(fs.hold)
			}
			for range 50 {
				h.drain()
				time.Sleep(time.Millisecond)
			}
			if slices.ContainsFunc(shown, func(n int) bool { return n != 70 }) || len(shown) == 0 {
				t.Errorf("the page showed %v after choosing 70", shown)
			}
			h.until(t, func() bool { return fs.read.Load() > reads })
		})
	}
}

func TestSettingsSaveErrorShowsWhatIsStored(t *testing.T) {
	h := newHost(t)
	fs := &fakeSettings{cur: settings.AppSettings{Health: settings.HealthSettings{CPUThreshold: 40}}, fail: true}
	feed := fakeFeed{make(chan settings.AppSettings, 1)}
	block := make(chan struct{})
	close(block)
	st := newStores(t, h, fs, fakeAlerts{ch: make(chan []health.Alert), block: block}, feed, make(chan history.Run))
	next := settings.AppSettings{Health: settings.HealthSettings{CPUThreshold: 90}}
	var gotErr error
	called := false
	st.Settings.Save(next, func(_ settings.AppSettings, err error) { gotErr, called = err, true })
	h.until(t, func() bool { return called })
	if gotErr == nil || st.Settings.Value().Health.CPUThreshold != 40 {
		t.Errorf("err %v, value %d", gotErr, st.Settings.Value().Health.CPUThreshold)
	}
}

func TestAlertsBroadcastWinsOverTheFirstAnswer(t *testing.T) {
	h := newHost(t)
	block := make(chan struct{})
	ch := make(chan []health.Alert, 1)
	alerts := fakeAlerts{initial: []health.Alert{{Name: "old"}}, ch: ch, block: block, answered: &answer{}}
	st := newStores(t, h, &fakeSettings{}, alerts, fakeFeed{make(chan settings.AppSettings)}, make(chan history.Run))
	ch <- []health.Alert{{Name: "new"}}
	h.until(t, func() bool { return len(st.Alerts.List()) == 1 })
	// The older first answer arrives after the broadcast, and has been delivered before the check.
	close(block)
	h.delivered(t, alerts.answered)
	if got := st.Alerts.List(); len(got) != 1 || got[0].Name != "new" {
		t.Errorf("alerts %+v", got)
	}
}

// Ignore hides a process's alerts for the rest of the session, also those the monitor broadcasts after it, and the others still show.
func TestAlertsIgnoreHidesAProcessForTheSession(t *testing.T) {
	h := newHost(t)
	block := make(chan struct{})
	close(block)
	ch := make(chan []health.Alert, 1)
	st := newStores(t, h, &fakeSettings{}, fakeAlerts{ch: ch, block: block}, fakeFeed{make(chan settings.AppSettings)}, make(chan history.Run))
	ch <- []health.Alert{{PID: 1, Name: "Xcode"}, {PID: 2, Name: "node"}}
	h.until(t, func() bool { return len(st.Alerts.List()) == 2 })
	st.Alerts.Ignore("Xcode")
	if got := st.Alerts.List(); len(got) != 1 || got[0].Name != "node" {
		t.Fatalf("after Ignore: %+v", got)
	}
	// Xcode starts again under another PID; it stays hidden.
	ch <- []health.Alert{{PID: 3, Name: "Xcode"}}
	h.until(t, func() bool { return len(st.Alerts.List()) == 0 })
	ch <- []health.Alert{{PID: 3, Name: "Xcode"}, {PID: 4, Name: "Docker"}}
	h.until(t, func() bool { return len(st.Alerts.List()) == 1 })
	if got := st.Alerts.List(); got[0].Name != "Docker" {
		t.Errorf("after the next broadcast: %+v", got)
	}
}

func TestHistoryGenerationFollowsTheRuns(t *testing.T) {
	h := newHost(t)
	runs := make(chan history.Run, 2)
	block := make(chan struct{})
	close(block)
	st := newStores(t, h, &fakeSettings{}, fakeAlerts{ch: make(chan []health.Alert), block: block}, fakeFeed{make(chan settings.AppSettings)}, runs)
	runs <- history.Run{ID: "1"}
	runs <- history.Run{ID: "2"}
	h.until(t, func() bool { return st.History.Generation() == 2 })
	done := false
	st.History.Clear(func(error) { done = true })
	h.until(t, func() bool { return done })
	if st.History.Generation() != 3 {
		t.Errorf("generation %d", st.History.Generation())
	}
}

func TestPermissionLocationsAndBlock(t *testing.T) {
	h := newHost(t)
	block := make(chan struct{})
	close(block)
	st := newStores(t, h, &fakeSettings{}, fakeAlerts{ch: make(chan []health.Alert), block: block}, fakeFeed{make(chan settings.AppSettings)}, make(chan history.Run))
	// The first check has not answered yet: nothing is known.
	if st.Permission.Checked() || st.Permission.FullDiskAccess() != maintenance.PermissionUnknown {
		t.Errorf("before the first answer: checked %v, %q", st.Permission.Checked(), st.Permission.FullDiskAccess())
	}
	h.until(t, func() bool { return st.Permission.FullDiskAccess() == maintenance.PermissionDenied })
	if !st.Permission.Checked() {
		t.Error("not checked after the answer")
	}

	if _, ok := st.Locations.Get(); ok {
		t.Error("locations before they were read")
	}
	h.until(t, func() bool { _, ok := st.Locations.Get(); return ok })

	child := h.root.Child()
	st.Block.Hold(child)
	st.Block.Hold(child)
	if !st.Block.Blocked() {
		t.Error("not blocked")
	}
	child.Dispose()
	if st.Block.Blocked() {
		t.Error("still blocked after its scope went")
	}
}

// systemPermissions answers FullDiskAccess with what the system says now, which a test changes with set.
type systemPermissions struct {
	mu    sync.Mutex
	state maintenance.PermissionState
}

func (f *systemPermissions) set(st maintenance.PermissionState) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state = st
}

func (f *systemPermissions) FullDiskAccess() (maintenance.PermissionState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state, nil
}

// fakeGuide is a GuideFunc that waits until the test calls end.
type fakeGuide struct {
	calls int
	end   func(core.PermissionStatus)
}

func (g *fakeGuide) guide(_ *core.Scope, done func(core.PermissionStatus)) {
	g.calls++
	g.end = done
}

// permissionDeps are the Deps of a test of the permission alone.
func permissionDeps(perms PermissionService, guide GuideFunc) Deps {
	block := make(chan struct{})
	close(block)
	return Deps{Settings: &fakeSettings{}, SettingsFeed: fakeFeed{make(chan settings.AppSettings)}, History: fakeHistory{make(chan history.Run)},
		Alerts: fakeAlerts{ch: make(chan []health.Alert), block: block}, Permissions: perms, Guide: guide, Locations: fakeLocations{}}
}

// As the guide ends the state is read again, and that answer counts, whatever the guide itself says; only a guide with no settings page to open is an error.
func TestPermissionGuideAnswersWithTheStateReadAsItEnds(t *testing.T) {
	for _, tt := range []struct {
		name    string
		status  core.PermissionStatus
		state   maintenance.PermissionState
		restart bool
		wantErr bool
	}{
		{"granted", core.PermissionGranted, maintenance.PermissionGranted, false, false},
		{"closed without granting", core.PermissionDenied, maintenance.PermissionDenied, false, false},
		{"given, but this process is still refused", core.PermissionGranted, maintenance.PermissionDenied, true, false},
		{"unavailable", core.PermissionUnavailable, maintenance.PermissionDenied, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newHost(t)
			perms, guide := &systemPermissions{state: maintenance.PermissionDenied}, &fakeGuide{}
			st := New(h.root, t.Context(), permissionDeps(perms, guide.guide)).Permission
			h.until(t, st.Checked)
			var guided maintenance.PermissionState
			var guideErr error
			st.Guide(func(s maintenance.PermissionState, err error) { guided, guideErr = s, err })
			if !st.Guiding() || guide.calls != 1 {
				t.Fatalf("guiding %v after %d calls", st.Guiding(), guide.calls)
			}
			perms.set(tt.state)
			guide.end(tt.status)
			if !st.Guiding() || guided != "" {
				t.Errorf("before the state was read again: guiding %v, answered %q", st.Guiding(), guided)
			}
			h.until(t, func() bool { return guided != "" })
			if guided != tt.state || (guideErr != nil) != tt.wantErr {
				t.Errorf("guide answered %q, %v; want %q, error %v", guided, guideErr, tt.state, tt.wantErr)
			}
			if got := st.FullDiskAccess(); got != tt.state || st.Guiding() {
				t.Errorf("after the guide: %q, guiding %v", got, st.Guiding())
			}
			if st.NeedsRestart() != tt.restart {
				t.Errorf("needs a restart: %v, want %v", st.NeedsRestart(), tt.restart)
			}
			// A later read that finds the permission leaves nothing to restart for.
			perms.set(maintenance.PermissionGranted)
			st.Recheck()
			h.until(t, func() bool { return st.FullDiskAccess() == maintenance.PermissionGranted })
			if st.NeedsRestart() {
				t.Error("asks for a restart with the permission at hand")
			}
		})
	}
}

// A second call while the guide waits starts no other guide and is not answered; one after its end guides again.
func TestPermissionGuidesOnceAtATime(t *testing.T) {
	h := newHost(t)
	guide := &fakeGuide{}
	st := New(h.root, t.Context(), permissionDeps(&systemPermissions{state: maintenance.PermissionDenied}, guide.guide)).Permission
	first, second := 0, 0
	st.Guide(func(maintenance.PermissionState, error) { first++ })
	st.Guide(func(maintenance.PermissionState, error) { second++ })
	if guide.calls != 1 {
		t.Fatalf("%d guides started, want 1", guide.calls)
	}
	guide.end(core.PermissionDenied)
	h.until(t, func() bool { return !st.Guiding() })
	if first != 1 || second != 0 {
		t.Errorf("answered the first call %d times and the second %d, want 1 and 0", first, second)
	}
	st.Guide(nil)
	if guide.calls != 2 {
		t.Errorf("%d guides started, want 2", guide.calls)
	}
	guide.end(core.PermissionDenied)
	h.until(t, func() bool { return !st.Guiding() })
}

// The app's own guide is NSGo's for Full Disk Access, and it goes on after the page whose button started it has gone.
func TestPermissionGuideOutlivesThePage(t *testing.T) {
	perms := &systemPermissions{state: maintenance.PermissionDenied}
	var st *Permission
	var page *core.Scope
	var shown *core.Signal[bool]
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		st = New(cx, cx.Context(), permissionDeps(perms, GuideFullDiskAccess)).Permission
		shown = core.NewSignal(cx, true)
		return core.Show{When: shown.Get, Then: func(cx *core.Scope) core.Node {
			page = cx
			return core.View{}
		}}
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	var guided maintenance.PermissionState
	page.Run(func() { st.Guide(func(s maintenance.PermissionState, _ error) { guided = s }) })
	a.Settle()
	if a.Guide != core.PermissionFullDiskAccess {
		t.Fatalf("guide %q, want Full Disk Access", a.Guide)
	}
	shown.Set(false)
	a.Settle()
	if a.Guide != core.PermissionFullDiskAccess {
		t.Fatal("the guide ended with its page")
	}
	perms.set(maintenance.PermissionGranted)
	a.GrantPermission(core.PermissionFullDiskAccess)
	a.WaitUntil(5*time.Second, func() bool { return guided != "" })
	if guided != maintenance.PermissionGranted || st.Guiding() {
		t.Errorf("guide answered %q, guiding %v", guided, st.Guiding())
	}
}

// heldPermissions holds its first check, which read Denied, until release receives, marking answered; later ones answer Granted at once.
type heldPermissions struct {
	calls    *atomic.Int32
	started  chan struct{}
	release  chan struct{}
	answered *answer
}

func (f heldPermissions) FullDiskAccess() (maintenance.PermissionState, error) {
	if f.calls.Add(1) > 1 {
		return maintenance.PermissionGranted, nil
	}
	close(f.started)
	<-f.release
	f.answered.mark()
	return maintenance.PermissionDenied, nil
}

// A check that started before the guide's end and answers after it read the state the guide has since changed: it does not undo the guide's answer.
func TestPermissionKeepsTheNewerAnswer(t *testing.T) {
	h := newHost(t)
	perms := heldPermissions{calls: &atomic.Int32{}, started: make(chan struct{}), release: make(chan struct{}), answered: &answer{}}
	guide := &fakeGuide{}
	st := New(h.root, t.Context(), permissionDeps(perms, guide.guide))
	<-perms.started
	var guided maintenance.PermissionState
	st.Permission.Guide(func(s maintenance.PermissionState, err error) { guided = s })
	guide.end(core.PermissionGranted)
	h.until(t, func() bool { return guided != "" })
	if got := st.Permission.FullDiskAccess(); got != maintenance.PermissionGranted {
		t.Fatalf("after the guide: %q", got)
	}
	close(perms.release)
	h.delivered(t, perms.answered)
	if got := st.Permission.FullDiskAccess(); got != maintenance.PermissionGranted {
		t.Errorf("the older check's answer replaced the guide's: %q", got)
	}
	if !st.Permission.Checked() {
		t.Error("not checked")
	}
}

// rereadSettings answers its first Update as app.Settings does once it could read the user's settings again.
type rereadSettings struct {
	fakeSettings
	hold    chan struct{}
	updates int
}

func (f *rereadSettings) Update(next settings.AppSettings) (settings.AppSettings, error) {
	<-f.hold
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.updates++; f.updates == 1 {
		f.cur.Cleanup.Exclusions = []string{"/keep"}
		return f.cur, app.ErrSettingsReloaded
	}
	f.cur = next
	return f.cur, nil
}

// The Saves that wait while the service reads the user's settings again were made from the defaults: storing them would lose the exclusions just read.
func TestSettingsSavesMadeBeforeAReloadAreNotStored(t *testing.T) {
	h := newHost(t)
	fs := &rereadSettings{hold: make(chan struct{})}
	fs.cur.Health.CPUThreshold = 40
	feed := fakeFeed{make(chan settings.AppSettings, 1)}
	feed.ch <- fs.cur
	block := make(chan struct{})
	close(block)
	st := newStores(t, h, fs, fakeAlerts{ch: make(chan []health.Alert), block: block}, feed, make(chan history.Run))
	h.until(t, st.Settings.Loaded)
	var errs []error
	save := func(threshold int) {
		next := st.Settings.Value()
		next.Health.CPUThreshold = threshold
		st.Settings.Save(next, func(_ settings.AppSettings, err error) { errs = append(errs, err) })
	}
	for _, v := range []int{50, 60, 70} {
		save(v)
	}
	close(fs.hold)
	h.until(t, func() bool { return len(errs) == 3 })
	for i, err := range errs {
		if !errors.Is(err, app.ErrSettingsReloaded) {
			t.Errorf("save %d: %v", i, err)
		}
	}
	if got := st.Settings.Value(); fs.updates != 1 || !slices.Equal(got.Cleanup.Exclusions, []string{"/keep"}) || got.Health.CPUThreshold != 40 {
		t.Fatalf("%d updates, value %+v", fs.updates, got)
	}
	save(80)
	h.until(t, func() bool { return len(errs) == 4 })
	if got := fs.Get(); errs[3] != nil || got.Health.CPUThreshold != 80 || !slices.Equal(got.Cleanup.Exclusions, []string{"/keep"}) {
		t.Errorf("the next save: %v, stored %+v", errs[3], got)
	}
}
