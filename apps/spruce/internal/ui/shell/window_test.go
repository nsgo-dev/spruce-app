package shell

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/ui/nav"
)

// fakeHost is windowHost recording what the shell asks of the platform, in order.
type fakeHost struct {
	calls []string
	main  *fakeWindow
	// closing is the handler OnClosing registered on the window open now.
	closing func(cancel func())
}

type fakeWindow struct{ host *fakeHost }

func (w *fakeWindow) Hide()  { w.host.calls = append(w.host.calls, "hide") }
func (w *fakeWindow) Focus() { w.host.calls = append(w.host.calls, "focus") }

func (h *fakeHost) Main() mainWindow {
	if h.main == nil {
		return nil
	}
	return h.main
}

func (h *fakeHost) SetMainView(view func(cx *core.Scope) core.Node) {
	if view == nil {
		panic("SetMainView without a view")
	}
	h.calls = append(h.calls, "open")
	h.main = &fakeWindow{host: h}
}

func (h *fakeHost) SetDockVisible(on bool) {
	if on {
		h.calls = append(h.calls, "dock")
	} else {
		h.calls = append(h.calls, "no-dock")
	}
}

func (h *fakeHost) OnClosing(fn func(cancel func())) {
	h.calls = append(h.calls, "on-closing")
	h.closing = fn
}

// close has the user close the window; it reports whether the close went ahead, which closes the window for good.
func (h *fakeHost) close() bool {
	canceled := false
	h.closing(func() { canceled = true })
	if !canceled {
		h.main, h.closing = nil, nil
	}
	return !canceled
}

func (h *fakeHost) take() []string {
	c := h.calls
	h.calls = nil
	return c
}

func newWindows(t *testing.T, start nav.Route, keep bool) (*windows, *fakeHost) {
	t.Helper()
	root := core.NewRoot(core.RootOptions{Post: func(fn func()) { fn() }, Report: func(err error) { t.Errorf("graph failed: %v", err) }})
	t.Cleanup(root.Dispose)
	h := &fakeHost{}
	w := &windows{host: h, nav: nav.NewNavigator(root, start), keepsRunning: func() bool { return keep }, hasIcon: func() bool { return true },
		view: func(*core.Scope) core.Node { return core.View{} }, request: func() { h.calls = append(h.calls, "request") }}
	w.gate = &quitGate{app: root, stage: core.NewSignal(root, quitNone), busy: w.active, stop: func() { h.calls = append(h.calls, "stop") }, stopLook: func() bool { return true }}
	return w, h
}

func TestShowOpensTheWindowOnceAndFocusesIt(t *testing.T) {
	w, h := newWindows(t, nav.Overview, true)
	w.show("")
	if got, want := h.take(), []string{"dock", "open", "on-closing", "focus"}; !slices.Equal(got, want) {
		t.Fatalf("first show %v, want %v", got, want)
	}
	// A window that is there is only brought to the front, on the page asked for.
	w.show(nav.Space)
	if got, want := h.take(), []string{"dock", "focus"}; !slices.Equal(got, want) {
		t.Errorf("second show %v, want %v", got, want)
	}
	if got := w.nav.Current(); got != nav.Space {
		t.Errorf("page %q, want space", got)
	}
}

func TestClosingHidesAndKeepsThePage(t *testing.T) {
	w, h := newWindows(t, nav.Maintenance, true)
	w.show("")
	h.take()
	if h.close() {
		t.Fatal("the window closed with keepsRunning on")
	}
	if got, want := h.take(), []string{"hide", "no-dock"}; !slices.Equal(got, want) {
		t.Errorf("closing %v, want %v", got, want)
	}
	// The page area would mount the page again on another route, ending 维护's run.
	if got := w.nav.Current(); got != nav.Maintenance {
		t.Errorf("page %q after hiding, want maintenance", got)
	}
	// Opening again shows the same window, without a new one, and counts it as shown again once.
	shown := w.nav.Shown()
	w.show("")
	if got, want := h.take(), []string{"dock", "focus"}; !slices.Equal(got, want) {
		t.Errorf("show after hiding %v, want %v", got, want)
	}
	if got := w.nav.Shown(); got != shown+1 {
		t.Errorf("Shown %d after showing a hidden window, want %d", got, shown+1)
	}
	w.show("")
	if got := w.nav.Shown(); got != shown+1 {
		t.Errorf("Shown %d after showing a window already shown, want %d", got, shown+1)
	}
}

// Without an icon in the menu bar the Dock's is the way back.
func TestClosingWithoutAnIconKeepsTheDock(t *testing.T) {
	w, h := newWindows(t, nav.Maintenance, true)
	w.hasIcon = func() bool { return false }
	w.show("")
	h.take()
	if h.close() {
		t.Fatal("the window closed")
	}
	if got, want := h.take(), []string{"hide"}; !slices.Equal(got, want) {
		t.Errorf("closing %v, want %v", got, want)
	}
}

func TestClosingMonitorPreservesRoute(t *testing.T) {
	for _, route := range []nav.Route{nav.Health, nav.CPU, nav.GPU, nav.Network, nav.Connections, nav.Processes, nav.Energy} {
		w, h := newWindows(t, route, true)
		w.show("")
		h.take()
		h.close()
		if !w.hidden || w.nav.Current() != route {
			t.Fatalf("hiding %s left %s", route, w.nav.Current())
		}
		w.show("")
		if w.hidden || w.nav.Current() != route {
			t.Fatalf("reopening %s left %s", route, w.nav.Current())
		}
	}
}

func TestClosingWithoutKeepsRunningCloses(t *testing.T) {
	w, h := newWindows(t, nav.Health, false)
	w.show("")
	h.take()
	if !h.close() {
		t.Fatal("the window stayed with keepsRunning off")
	}
	if got := h.take(); len(got) != 0 {
		t.Errorf("closing did %v", got)
	}
	if got := w.nav.Current(); got != nav.Health {
		t.Errorf("page %q, want health", got)
	}
	// With the window gone (ShutdownOnExplicit keeps the app up when it is set), showing opens a new one with its own close handler.
	w.show("")
	if got, want := h.take(), []string{"dock", "open", "on-closing", "focus"}; !slices.Equal(got, want) {
		t.Errorf("show after closing %v, want %v", got, want)
	}
}

func TestNotificationPressRoutes(t *testing.T) {
	for _, c := range []struct {
		id      string
		recs    bool
		want    nav.Route
		history bool
	}{
		{"low-disk", true, nav.Overview, false},
		{"low-disk", false, nav.Space, false},
		{"auto-summary:2026-W46", true, nav.History, true},
		{"check-done", false, nav.Overview, false},
		{"high-cpu:Xcode", false, nav.Processes, false},
		{"update", false, nav.Settings, false},
		{"something-else", true, nav.Maintenance, false},
	} {
		w, h := newWindows(t, nav.Maintenance, true)
		w.pressed(c.id, c.recs)
		if got := w.nav.Current(); got != c.want {
			t.Errorf("%s (recs %v): page %q, want %q", c.id, c.recs, got, c.want)
		}
		kind, run := w.nav.TakeHistoryFilter()
		if c.history != (kind == history.KindAuto) || run != "" {
			t.Errorf("%s: history filter %q %q", c.id, kind, run)
		}
		if calls := h.take(); !slices.Contains(calls, "focus") || !slices.Contains(calls, "dock") {
			t.Errorf("%s: the window was not shown: %v", c.id, calls)
		}
	}
}

// The notification names only the process; its alert tells which one it was, as long as it goes on.
func TestABusyProcessOpensByItsAlert(t *testing.T) {
	w, _ := newWindows(t, nav.Maintenance, true)
	w.alerts = func() []health.Alert { return []health.Alert{{PID: 7, Name: "node"}, {PID: 4242, Name: "Xcode"}} }
	w.pressed(noticeHighCPU+"Xcode", false)
	if r := w.nav.TakeProcess(); r == nil || r.Process.PID != 4242 || r.Process.Name != "Xcode" {
		t.Errorf("asked for %+v", r)
	}
	w.pressed(noticeHighCPU+"Safari", false)
	if r := w.nav.TakeProcess(); r == nil || r.Process.PID != 0 || r.Process.Name != "Safari" {
		t.Errorf("asked for %+v after the alert", r)
	}
}

// While an overlay holds the sidebar (a clean, an uninstall, a deletion or a maintenance run, whose work belongs to the page), the menu bar and a notification bring the window forward but do not change the page.
func TestExternalEntriesKeepTheBlockedPage(t *testing.T) {
	w, h := newWindows(t, nav.Uninstall, true)
	held := true
	w.blocked = func() bool { return held }
	w.show("")
	h.take()
	for name, enter := range map[string]func(){
		"low-disk with cards":  func() { w.pressed(noticeLowDisk, true) },
		"low-disk":             func() { w.pressed(noticeLowDisk, false) },
		"weekly summary":       func() { w.pressed(noticeAutoSummary+"2026-W46", true) },
		"打开概览":                 func() { w.show(nav.Overview) },
		"自动清理":                 w.automation,
		"another notification": func() { w.pressed("x", true) },
	} {
		enter()
		if got := w.nav.Current(); got != nav.Uninstall {
			t.Errorf("%s: page %q while blocked", name, got)
		}
		if kind, _ := w.nav.TakeHistoryFilter(); kind != "" {
			t.Errorf("%s: history filter %q while blocked", name, kind)
		}
		if calls := h.take(); !slices.Contains(calls, "focus") {
			t.Errorf("%s: the window was not brought forward: %v", name, calls)
		}
	}
	// Once the overlay is gone they route again.
	held = false
	w.automation()
	if got := w.nav.Current(); got != nav.Settings {
		t.Errorf("unblocked: page %q, want settings", got)
	}
}

// 退出 Spruce only asks to quit, whatever runs: the gate answers. While an earlier request waits it brings the window forward instead, since NSGo refuses a second one.
func TestQuitAsksOnceAndThenShowsTheQuestion(t *testing.T) {
	w, h := newWindows(t, nav.Overview, false)
	w.busy = func() bool { return true }
	w.show("")
	h.take()
	w.quit()
	if got := h.take(); !slices.Equal(got, []string{"request"}) {
		t.Errorf("退出 did %v, want one request", got)
	}
	w.gate.stage.Set(quitAsking)
	w.quit()
	if got, want := h.take(), []string{"dock", "focus"}; !slices.Equal(got, want) {
		t.Errorf("退出 while a request waits did %v, want %v", got, want)
	}
}

// Closing the window for good leaves the question to NSGo, which asks the gate itself: asking here too would ask twice.
func TestClosingForGoodDuringARunLeavesTheQuestionToTheGate(t *testing.T) {
	w, h := newWindows(t, nav.Overview, false)
	w.busy = func() bool { return true }
	w.show("")
	h.take()
	if !h.close() {
		t.Error("the shell kept the window itself")
	}
	if got := h.take(); len(got) != 0 || w.gate.pending() {
		t.Errorf("closing did %v, asking %v", got, w.gate.pending())
	}
}

// Kept in the menu bar, closing only hides the window, so a running clean goes on without a question.
func TestClosingIntoTheMenuBarDuringARunDoesNotAsk(t *testing.T) {
	w, h := newWindows(t, nav.Overview, true)
	w.busy = func() bool { return true }
	w.show("")
	h.take()
	if h.close() {
		t.Fatal("the window closed with keepsRunning on")
	}
	if w.gate.pending() {
		t.Error("hiding the window asked about the clean")
	}
	if got, want := h.take(), []string{"hide", "no-dock"}; !slices.Equal(got, want) {
		t.Errorf("closing %v, want %v", got, want)
	}
}

// A question nobody can see would hold every later quit back, so hiding the window answers it: Spruce goes on. A run already told to stop still ends Spruce.
func TestHidingTheWindowAnswersItsQuestion(t *testing.T) {
	for _, c := range []struct {
		stage   quitStage
		answers []bool
	}{{quitAsking, []bool{false}}, {quitElsewhere, []bool{false}}, {quitStopping, nil}} {
		w, h := newWindows(t, nav.Overview, true)
		w.show("")
		var answers []bool
		w.gate.answer = func(quit bool) { answers = append(answers, quit) }
		w.gate.stage.Set(c.stage)
		h.close()
		if !slices.Equal(answers, c.answers) || w.gate.pending() != (c.answers == nil) {
			t.Errorf("stage %d: answered %v, still waiting %v", c.stage, answers, w.gate.pending())
		}
	}
}
