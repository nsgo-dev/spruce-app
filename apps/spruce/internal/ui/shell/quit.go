package shell

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/updater"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/shell/locales"
)

// quitStage is where a request to quit stands.
type quitStage uint8

const (
	// quitNone: nobody asked, or the last request is answered.
	quitNone quitStage = iota
	// quitAsking: the window asks whether to stop the run.
	quitAsking
	// quitStopping: the user chose 停止并退出, and the run is finishing its current item.
	quitStopping
	// quitElsewhere: an update waits for a clean of the command line, which its setup would end half way.
	quitElsewhere
)

// quitPoll is how often a request held back looks whether what holds it has ended: neither schedule.Activity nor the lock of another process tells anyone.
const quitPoll = 500 * time.Millisecond

// quitStopLimit is how long 停止并退出 waits for the current item: one that never returns, as a move on a stalled network volume, must not leave Spruce impossible to quit. main.go then gives the run its last grace, and the undo journal settles a move cut off at the next start.
const quitStopLimit = 30 * time.Second

// quitGate answers every request to quit, wherever it came from: the menus, the Dock, the taskbar, closing the window when that ends the app, and the restart into an update. NSGo refuses further requests until the one held back is answered, so each goes through finish, which answers once.
type quitGate struct {
	app   *core.Scope
	stage *core.Signal[quitStage]
	// busy reports whether a run of this process is active; stop ends it after its current item and refuses new ones.
	busy func() bool
	stop func()
	// elsewhere reports whether another process cleans; nil where an update leaves it alone (Deps.CleanElsewhere).
	elsewhere func() bool
	// phase is what an update is doing now; installed is set once one began to install, whose setup then runs as Spruce ends, now or at a later quit.
	phase     updater.Phase
	installed bool
	// show brings the main window forward, for the question.
	show func()

	// stopUntil ends the wait for the current item of a run told to stop.
	stopUntil time.Time
	answer    func(quit bool)
	stopLook  func() bool
}

// mountQuit has w's requests to quit, and all others, go through one handler: it holds a user's request back while a run is active, or while an update would end a clean of the command line, and asks in the window. The system's, as at logout, never waits.
func mountQuit(app *core.Scope, d Deps, w *windows) {
	q := &quitGate{app: app, stage: core.NewSignal(app, quitNone), busy: w.active, elsewhere: d.CleanElsewhere, show: func() { w.show("") },
		stop: func() {
			if d.Activity != nil {
				d.Activity.Shutdown()
			}
		}}
	w.gate, w.request = q, func() { desktop.RequestQuit(app) }
	app.Effect(func() {
		q.phase = updater.Status(app).Phase
		q.installed = q.installed || q.phase == updater.PhaseInstalling
	})
	desktop.OnQuitRequest(app, q.requested)
}

// holds is what keeps Spruce from quitting now, quitNone when nothing does. An update downloaded on its own (PhaseReady) installs only after the quit is approved, so it counts as well.
func (q *quitGate) holds() quitStage {
	switch {
	case q.busy():
		return quitAsking
	case q.elsewhere != nil && (q.installed || q.phase == updater.PhaseReady) && q.elsewhere():
		return quitElsewhere
	}
	return quitNone
}

// requested handles a request to quit.
func (q *quitGate) requested(r *desktop.QuitRequest) {
	if r.Forced() {
		return
	}
	stage := q.holds()
	if stage == quitNone {
		return
	}
	q.answer = r.Defer()
	q.stage.Set(stage)
	q.show()
	q.wait()
}

// wait looks again after quitPoll whether the request can go ahead: the user asked to quit, so once nothing holds it there is nothing left to ask.
func (q *quitGate) wait() {
	q.app.Run(func() {
		q.stopLook = q.app.AfterFunc(quitPoll, func() {
			stage := q.holds()
			// Spruce cannot clean again once it stopped its runs, so nothing but the run holds it then.
			stopping := q.stage.GetUntracked() == quitStopping
			if stage == quitNone || stopping && (stage != quitAsking || !q.app.Now().Before(q.stopUntil)) {
				q.finish(true)
				return
			}
			if !stopping {
				q.stage.Set(stage)
			}
			q.wait()
		})
	})
}

// finish answers the request held back and closes its question.
func (q *quitGate) finish(quit bool) {
	answer := q.answer
	if answer == nil {
		return
	}
	q.answer = nil
	q.stopLook()
	q.stage.Set(quitNone)
	answer(quit)
}

// stopRun is 停止并退出.
func (q *quitGate) stopRun() {
	if q.stage.GetUntracked() == quitAsking {
		q.stage.Set(quitStopping)
		q.stopUntil = q.app.Now().Add(quitStopLimit)
		q.stop()
	}
}

// keep is 继续清理, 稍后再说, Escape and hiding the window: Spruce goes on. A run already told to stop cannot be kept, so its request stands.
func (q *quitGate) keep() {
	if q.stage.GetUntracked() != quitStopping {
		q.finish(false)
	}
}

// pending reports whether a request is held back now.
func (q *quitGate) pending() bool { return q.stage.GetUntracked() != quitNone }

// dialogs are the gate's questions over the pages, in the language of msgs: the one during a run, where 继续清理 has the focus, which then says the run is stopping; and the one while an update waits for the command line.
func (q *quitGate) dialogs(msgs locales.Messages) core.Node {
	return core.Group{
		kit.ConfirmDialog{Title: msgs.QuitTitle(), Lines: []string{msgs.QuitText()}, ConfirmLabel: msgs.QuitStop(), CancelLabel: msgs.QuitKeep(), Danger: true,
			Open: func() bool { s := q.stage.Get(); return s == quitAsking || s == quitStopping },
			Busy: func() bool { return q.stage.Get() == quitStopping }, BusyLine: msgs.QuitStopping(),
			OnConfirm: q.stopRun, OnCancel: q.keep, TestID: "quit-confirm"},
		kit.Dialog{Title: msgs.QuitTitle(), Open: func() bool { return q.stage.Get() == quitElsewhere }, OnClose: q.keep, TestID: "quit-elsewhere",
			Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
				return core.Text{Content: msgs.QuitElsewhere(),
					Style: core.Style{MaxWidth: core.Pt(380), FontSize: kit.FontSubheading, LineHeightMultiple: 1.6, Color: kit.PaletteOf(cx).TextNavFooter}}
			})},
			Actions: []kit.DialogAction{{Text: msgs.QuitLater(), Variant: kit.ButtonLight, Initial: true, OnPress: q.keep, TestID: "quit-later"}}},
	}
}
