package store

import (
	"context"
	"errors"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/async"
)

// Settings mirrors the stored settings, with LaunchAtLogin read from the system, and saves through the service.
type Settings struct {
	cx     *core.Scope
	ctx    context.Context
	svc    SettingsService
	value  *core.Signal[settings.AppSettings]
	loaded *core.Signal[bool]
	gen    *core.Signal[int]
	seq    int
	// writing is set while the service stores a Save or a Reset; writes are those asked for since, in order.
	writing bool
	writes  []func()
	// reading is set while the settings are read, and again when they have to be read once more after that or after the writes.
	reading, again bool
	// reloads counts the times the service read the user's settings again (app.ErrSettingsReloaded), and stale is what it read: a Save still waiting from before was made from the defaults and would replace them.
	reloads int
	stale   settings.AppSettings
	limits  app.SettingsLimits
	about   app.AppAbout
}

func newSettings(cx *core.Scope, ctx context.Context, svc SettingsService, feed SettingsFeed) *Settings {
	s := &Settings{cx: cx, ctx: ctx, svc: svc, value: core.NewSignalFunc(cx, settings.AppSettings{}, nil),
		loaded: core.NewSignal(cx, false), gen: core.NewSignal(cx, 0), limits: svc.Limits()}
	s.about, _ = svc.About()
	ch, unsubscribe := feed.Subscribe()
	async.Subscribe(cx, ctx, ch, unsubscribe, func(settings.AppSettings) { s.Reload() })
	return s
}

// Value returns the settings; reading it subscribes.
func (s *Settings) Value() settings.AppSettings { return s.value.Get() }

// Loaded reports whether the settings have been read; until then Value is the zero AppSettings.
func (s *Settings) Loaded() bool { return s.loaded.Get() }

// Limits returns the ranges Save clamps to.
func (s *Settings) Limits() app.SettingsLimits { return s.limits }

// About returns the app's version and data folder.
func (s *Settings) About() app.AppAbout { return s.about }

// Problem says why the stored settings could not be used at this start, zero when they could or something was stored since.
func (s *Settings) Problem() settings.LoadProblem { return s.svc.Problem() }

// Generation counts the resets, so controls drop their drafts.
func (s *Settings) Generation() int { return s.gen.Get() }

// Save shows next at once, stores it on a goroutine once the writes asked for before it have answered, then shows what was stored (clamped), and calls done with it. Only the latest Save's answer replaces Value; done runs for every Save. On an error Value is what the service still holds and err is a sentence to show. A Save asked for before the answer that the user's settings were read again fails with it too, unsent.
func (s *Settings) Save(next settings.AppSettings, done func(saved settings.AppSettings, err error)) {
	s.seq++
	seq := s.seq
	s.value.Set(next)
	reloads := s.reloads
	s.write(func() bool { return reloads != s.reloads }, func() (settings.AppSettings, error) { return s.svc.Update(next) },
		func(saved settings.AppSettings, err error) {
			if errors.Is(err, app.ErrSettingsReloaded) && reloads == s.reloads {
				s.reloads++
				s.stale = saved
			}
			if seq == s.seq {
				s.value.Set(saved)
			}
			if done != nil {
				done(saved, err)
			}
		})
}

// Change stores what edit makes of the settings the service holds when its turn comes, for a choice made in passing on another page: a Save from Value there would put back what it does not show, such as a login item changed in System Settings since. Value follows once it is stored; a choice that cannot be stored is dropped.
func (s *Settings) Change(edit func(*settings.AppSettings)) {
	s.seq++
	seq := s.seq
	s.write(nil, func() (settings.AppSettings, error) {
		next := s.svc.Get()
		edit(&next)
		return s.svc.Update(next)
	}, func(saved settings.AppSettings, err error) {
		if errors.Is(err, app.ErrSettingsReloaded) {
			s.reloads++
			s.stale = saved
		}
		if seq == s.seq {
			s.value.Set(saved)
		}
	})
}

// Reload reads the settings again, as they were stored or changed outside Spruce (the login item, which the user may allow in System Settings). What is read while a Save or a Reset is on its way may be older than the user's choice and would undo it on the page for a moment, so it is not shown: the settings are read again once the writes have answered.
func (s *Settings) Reload() {
	if s.writing || s.reading {
		s.again = true
		return
	}
	s.reading = true
	seq := s.seq
	// Get adds the login item's state, which the system keeps.
	async.Do(s.cx, s.ctx, func(context.Context) (settings.AppSettings, error) { return s.svc.Get(), nil },
		func(v settings.AppSettings, _ error) {
			s.reading = false
			if seq == s.seq {
				s.value.Set(v)
				s.loaded.Set(true)
			} else {
				s.again = true
			}
			s.reloadAgain()
		})
}

// reloadAgain makes the Reload asked for while another one or a write was on its way.
func (s *Settings) reloadAgain() {
	if s.again && !s.writing {
		s.again = false
		s.Reload()
	}
}

// Reset restores every default, then counts a generation and calls done.
func (s *Settings) Reset(done func(error)) {
	s.seq++
	seq := s.seq
	s.write(nil, s.svc.Reset,
		func(saved settings.AppSettings, err error) {
			if seq == s.seq {
				s.value.Set(saved)
			}
			s.gen.Update(func(g int) int { return g + 1 })
			if done != nil {
				done(err)
			}
		})
}

// write runs work, unless stale then says its Save has been overtaken, on a goroutine once the writes asked for before it have answered, then answer on the engine goroutine. Every Save sends the whole settings, so two that overlapped could reach the service in either order, and the older one, stored last, would undo the newer one: two switches flipped in a row would leave the second off on disk and, once the feed reads the settings again, on the page.
func (s *Settings) write(stale func() bool, work func() (settings.AppSettings, error), answer func(settings.AppSettings, error)) {
	run := func() {
		if stale != nil && stale() {
			answer(s.stale, app.ErrSettingsReloaded)
			s.writeNext()
			return
		}
		async.Do(s.cx, s.ctx, func(context.Context) (settings.AppSettings, error) { return work() },
			func(v settings.AppSettings, err error) {
				answer(v, err)
				s.writeNext()
			})
	}
	if s.writing {
		s.writes = append(s.writes, run)
		return
	}
	s.writing = true
	run()
}

// writeNext starts the oldest waiting write, if any.
func (s *Settings) writeNext() {
	if len(s.writes) == 0 {
		s.writing = false
		s.reloadAgain()
		return
	}
	run := s.writes[0]
	s.writes = s.writes[1:]
	run()
}
