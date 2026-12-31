// Package store holds the app-wide state the pages share, as signals in the app's own scope, which lives until the app quits: the settings, the history's generation, the CPU alerts, the Full Disk Access state, the Trash's and the disks' generations, 概览's state, the toast, and whether an overlay blocks the shell. The shell makes it once (New) and provides it with Key; pages read it with Use. Every method runs on the engine goroutine; the work behind it goes to goroutines (package async).
package store

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/async"
)

// SettingsService is what Settings reads and writes through: *app.Settings.
type SettingsService interface {
	Get() settings.AppSettings
	Update(next settings.AppSettings) (settings.AppSettings, error)
	Reset() (settings.AppSettings, error)
	Limits() app.SettingsLimits
	About() (app.AppAbout, error)
	Problem() settings.LoadProblem
}

// SettingsFeed announces every change of the stored settings, from any source: *settings.Store.
type SettingsFeed interface {
	Subscribe() (<-chan settings.AppSettings, func())
}

// HistoryService is the history: *app.History.
type HistoryService interface {
	List(limit int) ([]history.Run, error)
	Clear() error
	Subscribe() (<-chan history.Run, func(), bool)
	// Restorable returns the IDs of the runs among runs that 放回原处 can put back at now.
	Restorable(runs []history.Run, now time.Time) map[string]bool
	// RestorableItems returns what 放回原处 still offers of one run at now, largest first.
	RestorableItems(runID string, now time.Time) []app.RestorableItem
}

// AlertService is the CPU monitor: *app.Health.
type AlertService interface {
	Alerts() []health.Alert
	Subscribe() (<-chan []health.Alert, func())
	OpenSystemMonitor(ctx context.Context) error
}

// PermissionService checks Full Disk Access: app.Permissions.
type PermissionService interface {
	FullDiskAccess() (maintenance.PermissionState, error)
}

// LocationService lists the disks and folders of 空间透视's start screen: *app.Space.
type LocationService interface {
	Locations(ctx context.Context) app.SpaceLocations
}

// Deps are the services the stores read.
type Deps struct {
	Settings     SettingsService
	SettingsFeed SettingsFeed
	History      HistoryService
	Alerts       AlertService
	Permissions  PermissionService
	// Guide guides the user to Full Disk Access: GuideFullDiskAccess.
	Guide     GuideFunc
	Locations LocationService
	// Overview is 概览's controller; nil until it is wired (see Overview).
	Overview OverviewService
	// OpenTrash shows the Recycle Bin; nil where Spruce puts items back itself (macOS).
	OpenTrash func(ctx context.Context) error
}

// Stores are the app-wide stores.
type Stores struct {
	Settings   *Settings
	History    *History
	Alerts     *Alerts
	Permission *Permission
	Trash      *Trash
	Locations  *Locations
	Overview   *Overview
	Toasts     *Toasts
	Block      *Block
	Undo       *Undo
}

// Key provides the stores to the pages.
var Key = core.NewKey[*Stores]("spruce.stores", nil)

// Use returns the stores the shell provides.
func Use(cx *core.Scope) *Stores { return Key.Use(cx) }

// New makes the stores in cx, the app's own scope, and starts following the settings, the history and the alerts until ctx ends (the app quits).
func New(cx *core.Scope, ctx context.Context, d Deps) *Stores {
	s := &Stores{
		Settings:   newSettings(cx, ctx, d.Settings, d.SettingsFeed),
		History:    newHistory(cx, ctx, d.History),
		Alerts:     newAlerts(cx, ctx, d.Alerts),
		Permission: newPermission(cx, ctx, d.Permissions, d.Guide),
		Trash:      &Trash{cx: cx, ctx: ctx, gen: core.NewSignal(cx, 0), open: d.OpenTrash},
		Locations:  newLocations(cx, ctx, d.Locations),
		Overview:   newOverview(cx, ctx, d.Overview),
		Toasts:     newToasts(cx),
		Block:      &Block{holders: core.NewSignal(cx, 0)},
	}
	s.Undo = &Undo{stores: s, running: core.NewSignal(cx, false)}
	return s
}

// History counts the runs the history records, so the pages that show it load it again.
type History struct {
	cx  *core.Scope
	ctx context.Context
	svc HistoryService
	gen *core.Signal[int]
}

func newHistory(cx *core.Scope, ctx context.Context, svc HistoryService) *History {
	h := &History{cx: cx, ctx: ctx, svc: svc, gen: core.NewSignal(cx, 0)}
	if runs, unsubscribe, ok := svc.Subscribe(); ok {
		async.Subscribe(cx, ctx, runs, unsubscribe, func(history.Run) { h.Bump() })
	}
	return h
}

// Generation changes on every recorded run and on Clear; reading it subscribes.
func (h *History) Generation() int { return h.gen.Get() }

// Bump counts a change made outside the history's own announcements.
func (h *History) Bump() { h.gen.Update(func(g int) int { return g + 1 }) }

// Clear deletes every run, then counts a generation and calls done with the error to show.
func (h *History) Clear(done func(error)) {
	async.Do(h.cx, h.ctx, func(context.Context) (struct{}, error) { return struct{}{}, h.svc.Clear() },
		func(_ struct{}, err error) {
			h.Bump()
			if done != nil {
				done(err)
			}
		})
}

// Load lists up to limit runs on a goroutine and calls done in cx, the caller's scope, with ctx the caller's.
func (h *History) Load(cx *core.Scope, ctx context.Context, limit int, done func([]history.Run, error)) {
	async.Do(cx, ctx, func(context.Context) ([]history.Run, error) { return h.svc.List(limit) }, done)
}

// Restorable finds, on a goroutine, which of runs 放回原处 can put back now (it reads the undo ledger) and calls done with their IDs in cx, the caller's scope, with ctx the caller's.
func (h *History) Restorable(cx *core.Scope, ctx context.Context, runs []history.Run, done func(map[string]bool)) {
	async.Do(cx, ctx, func(context.Context) (map[string]bool, error) { return h.svc.Restorable(runs, time.Now()), nil },
		func(ids map[string]bool, _ error) { done(ids) })
}

// RestorableItems reads, on a goroutine, what 放回原处 still offers of the run runID and calls done in cx, the caller's scope, with ctx the caller's.
func (h *History) RestorableItems(cx *core.Scope, ctx context.Context, runID string, done func([]app.RestorableItem)) {
	async.Do(cx, ctx, func(context.Context) ([]app.RestorableItem, error) {
		return h.svc.RestorableItems(runID, time.Now()), nil
	},
		func(items []app.RestorableItem, _ error) { done(items) })
}

// Alerts holds the current CPU alerts, most CPU first, without the processes the user chose to ignore for this session.
type Alerts struct {
	cx   *core.Scope
	ctx  context.Context
	svc  AlertService
	list *core.Signal[[]health.Alert]
	// ignored are the names of the processes Ignore hid.
	ignored *core.Signal[map[string]bool]
}

func newAlerts(cx *core.Scope, ctx context.Context, svc AlertService) *Alerts {
	a := &Alerts{cx: cx, ctx: ctx, svc: svc, list: core.NewSignalFunc[[]health.Alert](cx, nil, nil),
		ignored: core.NewSignalFunc[map[string]bool](cx, nil, nil)}
	// The subscription starts first, and a broadcast always wins over the first answer, which may be older.
	broadcast := false
	ch, unsubscribe := svc.Subscribe()
	async.Subscribe(cx, ctx, ch, unsubscribe, func(list []health.Alert) {
		broadcast = true
		a.list.Set(slices.Clone(list))
	})
	async.Do(cx, ctx, func(context.Context) ([]health.Alert, error) { return svc.Alerts(), nil }, func(list []health.Alert, _ error) {
		if !broadcast {
			a.list.Set(list)
		}
	})
	return a
}

// List returns the current alerts but those of the ignored processes; reading it subscribes.
func (a *Alerts) List() []health.Alert {
	list, ignored := a.list.Get(), a.ignored.Get()
	if len(ignored) == 0 {
		return list
	}
	return slices.DeleteFunc(slices.Clone(list), func(x health.Alert) bool { return ignored[x.Name] })
}

// Ignore hides the alerts of the process named name until the app quits, also after it restarts under another PID.
func (a *Alerts) Ignore(name string) {
	a.ignored.Update(func(m map[string]bool) map[string]bool {
		next := maps.Clone(m)
		if next == nil {
			next = map[string]bool{}
		}
		next[name] = true
		return next
	})
}

// OpenSystemMonitor opens Activity Monitor or Task Manager and calls done with the error, if any.
func (a *Alerts) OpenSystemMonitor(done func(error)) {
	async.Do(a.cx, a.ctx, func(ctx context.Context) (struct{}, error) { return struct{}{}, a.svc.OpenSystemMonitor(ctx) },
		func(_ struct{}, err error) {
			if done != nil {
				done(err)
			}
		})
}

// Trash counts the changes to the Trash: every clean, uninstall and move to the Trash bumps it, so what shows the Trash's size measures again.
type Trash struct {
	cx   *core.Scope
	ctx  context.Context
	gen  *core.Signal[int]
	open func(ctx context.Context) error
}

// CanOpen reports whether Open shows the Recycle Bin, which is where Windows restores items.
func (t *Trash) CanOpen() bool { return t.open != nil }

// Open shows the Recycle Bin and calls done with the error, if any.
func (t *Trash) Open(done func(error)) {
	async.Do(t.cx, t.ctx, func(ctx context.Context) (struct{}, error) { return struct{}{}, t.open(ctx) }, func(_ struct{}, err error) { done(err) })
}

// Generation changes on every Bump; reading it subscribes.
func (t *Trash) Generation() int { return t.gen.Get() }

// Bump counts a change.
func (t *Trash) Bump() { t.gen.Update(func(g int) int { return g + 1 }) }

// Locations holds the disks and folders of 空间透视's start screen, read once on first use and again after Bump (智能扫描's 完成 changes the free space).
type Locations struct {
	cx      *core.Scope
	ctx     context.Context
	svc     LocationService
	value   *core.Signal[*app.SpaceLocations]
	loading bool
	seq     int
}

func newLocations(cx *core.Scope, ctx context.Context, svc LocationService) *Locations {
	return &Locations{cx: cx, ctx: ctx, svc: svc, value: core.NewSignalFunc[*app.SpaceLocations](cx, nil, nil)}
}

// Get returns the locations and whether they have been read; the first call starts reading them. Reading it subscribes.
func (l *Locations) Get() (app.SpaceLocations, bool) {
	v := l.value.Get()
	if v == nil {
		l.load()
		return app.SpaceLocations{}, false
	}
	return *v, true
}

func (l *Locations) load() {
	if l.loading {
		return
	}
	l.loading = true
	l.seq++
	seq := l.seq
	async.Do(l.cx, l.ctx, func(ctx context.Context) (app.SpaceLocations, error) { return l.svc.Locations(ctx), nil },
		func(v app.SpaceLocations, _ error) {
			if seq != l.seq {
				return
			}
			l.loading = false
			l.value.Set(&v)
		})
}

// Bump reads the locations again, keeping the old ones until the new arrive.
func (l *Locations) Bump() {
	l.loading = false
	l.load()
}

// Block counts the open overlays; the shell disables the sidebar while any is open. It implements kit.Blocker.
type Block struct {
	holders *core.Signal[int]
}

// Hold blocks the shell until cx is disposed.
func (b *Block) Hold(cx *core.Scope) {
	b.holders.Update(func(n int) int { return n + 1 })
	cx.Cleanup(func() { b.holders.Update(func(n int) int { return n - 1 }) })
}

// Blocked reports whether an overlay is open; reading it subscribes.
func (b *Block) Blocked() bool { return b.holders.Get() > 0 }
