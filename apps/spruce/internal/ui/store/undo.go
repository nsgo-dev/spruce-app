package store

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
)

// Undo is 撤销 of the toast shown: its button and 编辑 > 撤销 both go through it, so a run is put back once whichever of the two is used, and says so the same way.
type Undo struct {
	stores  *Stores
	running *core.Signal[bool]
}

// Offered reports whether there is something Start would put back: the toast shown has 撤销 and none runs; reading it subscribes.
func (u *Undo) Offered() bool { return u.run() != "" && !u.running.Get() }

// Running reports whether a Start runs; reading it subscribes.
func (u *Undo) Running() bool { return u.running.Get() }

func (u *Undo) run() string {
	if t := u.stores.Toasts.Current(); t != nil {
		return t.UndoRun
	}
	return ""
}

// Start puts back what the toast's run moved, then says how it went and has the disks and the Trash read again; nothing when it is not Offered. It ends in the app's scope, so leaving the page or closing the window does not lose the answer.
func (u *Undo) Start() {
	s := u.stores
	t := s.Toasts.current.GetUntracked()
	if t == nil || t.UndoRun == "" || u.running.GetUntracked() {
		return
	}
	u.running.Set(true)
	s.Overview.Undo(s.Overview.cx, t.UndoRun, nil, func(out app.RestoreOutcome, err error) {
		u.running.Set(false)
		s.Trash.Bump()
		s.Locations.Bump()
		s.Toasts.Show(UndoneToast(out, err))
	})
}
