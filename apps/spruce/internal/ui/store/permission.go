package store

import (
	"context"
	"errors"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/ui/async"
)

// GuideFunc guides the user to Full Disk Access from cx, the scope that owns the guide, and calls done once as the guide ends, with core.PermissionUnavailable when there is no settings page to open.
type GuideFunc func(cx *core.Scope, done func(core.PermissionStatus))

// GuideFullDiskAccess is the app's GuideFunc: NSGo opens System Settings at Full Disk Access and shows a panel there with Spruce to add to the list, until the permission is given or the user closes the panel or System Settings.
func GuideFullDiskAccess(cx *core.Scope, done func(core.PermissionStatus)) {
	desktop.GuidePermission(cx, core.PermissionFullDiskAccess, desktop.GuideOptions{}, done)
}

// errGuideUnavailable is what Guide answers when System Settings could not be opened at Full Disk Access.
var errGuideUnavailable = errors.New("store: the Full Disk Access settings are unavailable")

// Permission holds whether the app has Full Disk Access, shared by 维护, 智能扫描, 空间透视 and 设置. It changes outside the app (System Settings), so every page that shows it calls Recheck as it opens.
type Permission struct {
	cx      *core.Scope
	ctx     context.Context
	svc     PermissionService
	guide   GuideFunc
	state   *core.Signal[maintenance.PermissionState]
	checked *core.Signal[bool]
	guiding *core.Signal[bool]
	restart *core.Signal[bool]
	// seq numbers the reads of the state as they start; applied is the read whose answer the state holds, so an answer from a read numbered before it is dropped.
	seq, applied int
}

func newPermission(cx *core.Scope, ctx context.Context, svc PermissionService, guide GuideFunc) *Permission {
	p := &Permission{cx: cx, ctx: ctx, svc: svc, guide: guide, state: core.NewSignal(cx, maintenance.PermissionUnknown), checked: core.NewSignal(cx, false),
		guiding: core.NewSignal(cx, false), restart: core.NewSignal(cx, false)}
	p.Recheck()
	return p
}

// FullDiskAccess returns the last known state, PermissionUnknown until the first read answers (Checked); reading it subscribes.
func (p *Permission) FullDiskAccess() maintenance.PermissionState { return p.state.Get() }

// Checked reports whether a read of the state has answered yet; until then the pages say 正在检查… and offer no guide. Reading it subscribes.
func (p *Permission) Checked() bool { return p.checked.Get() }

// Guiding reports whether the guide waits in System Settings, or has ended and the state is being read again.
func (p *Permission) Guiding() bool { return p.guiding.Get() }

// NeedsRestart reports whether the user has given the permission but macOS holds this process to its earlier refusal, so only a restart brings it. Reading it subscribes.
func (p *Permission) NeedsRestart() bool { return p.restart.Get() }

// Recheck reads the state again.
func (p *Permission) Recheck() {
	seq := p.next()
	async.Do(p.cx, p.ctx, func(context.Context) (maintenance.PermissionState, error) { return p.svc.FullDiskAccess() },
		func(st maintenance.PermissionState, err error) {
			if err == nil {
				p.apply(seq, st)
			}
			p.checked.Set(true)
		})
}

// next numbers a read of the state.
func (p *Permission) next() int {
	p.seq++
	return p.seq
}

// apply sets the state read by seq unless a read numbered later has answered already.
func (p *Permission) apply(seq int, st maintenance.PermissionState) {
	if seq < p.applied {
		return
	}
	p.applied = seq
	p.state.Set(st)
	if st == maintenance.PermissionGranted {
		p.restart.Set(false)
	}
}

// Guide guides the user to Full Disk Access; as the guide ends it reads the state again, and done receives that state, with the error that kept System Settings from opening, if any. A second call while one waits does nothing.
func (p *Permission) Guide(done func(maintenance.PermissionState, error)) {
	if p.guiding.GetUntracked() {
		return
	}
	p.guiding.Set(true)
	// The guide ends as its owner goes, so the app's scope owns it, not that of the page whose button started it.
	p.cx.Run(func() {
		p.guide(p.cx, func(status core.PermissionStatus) {
			var failed error
			if status == core.PermissionUnavailable {
				failed = errGuideUnavailable
			}
			p.guided(status == core.PermissionGranted, failed, done)
		})
	})
}

// guided reads the state as the guide ends, which makes it newer than any check that started before, and answers done. The service's answer counts, not the guide's: the engine and the read gate go by the same check. A guide that says given while this process is still refused means the permission waits for a restart.
func (p *Permission) guided(given bool, failed error, done func(maintenance.PermissionState, error)) {
	seq := p.next()
	async.Do(p.cx, p.ctx, func(context.Context) (maintenance.PermissionState, error) { return p.svc.FullDiskAccess() },
		func(st maintenance.PermissionState, err error) {
			if err == nil {
				p.apply(seq, st)
				p.restart.Set(given && st == maintenance.PermissionDenied)
			}
			p.guiding.Set(false)
			p.checked.Set(true)
			if done != nil {
				done(p.state.GetUntracked(), failed)
			}
		})
}
