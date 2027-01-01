// Package storefake is store.Deps for tests: services that answer from fields, and Provide, which mounts the stores in a test's root the way the shell does. Only tests import it.
package storefake

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/store"
)

// Services are fakes of every service the stores read. Change their fields before Provide, or through their methods while a test runs.
type Services struct {
	mu sync.Mutex

	Settings settings.AppSettings
	Runs     []history.Run
	// Problem is why Settings are the defaults; saving clears it.
	Problem settings.LoadProblem
	// Alerts is the first answer; Alert sends later lists.
	Alerts []health.Alert
	// Permission is what FullDiskAccess answers, Guided what it answers once the guide has ended; GuideErr, when set, makes the guide answer that System Settings is unavailable and leaves Permission as it was.
	Permission maintenance.PermissionState
	Guided     maintenance.PermissionState
	// NeedsRestart makes the guide answer that the permission is given though Guided says this process is still refused.
	NeedsRestart bool
	GuideErr     error
	// GuideRelease, when set, keeps the guide waiting until it receives; CheckRelease holds every FullDiskAccess check the same way.
	GuideRelease chan struct{}
	CheckRelease chan struct{}
	// MonitorErr is what OpenSystemMonitor returns; Monitors counts its calls.
	MonitorErr error
	Monitors   int
	// Guides counts the guide's calls.
	Guides    int
	Locations app.SpaceLocations
	// ClearErr is what clearing the history fails with, clearing nothing; ClearRelease, when set, holds each clear until it receives.
	ClearErr     error
	ClearRelease chan struct{}
	// Restorable are the IDs of the runs 放回原处 can put back; Restorable answers those still among the runs it is given.
	Restorable map[string]bool
	// RestorableItems is what 放回原处 can still put back of each run, by its ID.
	RestorableItems map[string][]app.RestorableItem
	// OpenTrash opens the Recycle Bin, as on Windows; nil where Spruce puts items back itself.
	OpenTrash func(context.Context) error
	// Overview, when set, is 概览's controller; nil leaves it unwired, as in the app before it is.
	Overview *Overview

	settingsCh chan settings.AppSettings
	alertsCh   chan []health.Alert
	runsCh     chan history.Run
}

// New returns fakes holding the default settings for home, no runs, no alerts and Full Disk Access granted.
func New(home string) *Services {
	return &Services{Settings: settings.Defaults(home), Permission: maintenance.PermissionGranted, Guided: maintenance.PermissionGranted,
		settingsCh: make(chan settings.AppSettings, 1), alertsCh: make(chan []health.Alert, 1), runsCh: make(chan history.Run, 16)}
}

// Deps returns the fakes as store.Deps.
func (s *Services) Deps() store.Deps {
	d := store.Deps{Settings: settingsSvc{s}, SettingsFeed: settingsSvc{s}, History: historySvc{s}, Alerts: alertSvc{s},
		Permissions: permissionSvc{s}, Guide: s.guide, Locations: locationSvc{s}, OpenTrash: s.OpenTrash}
	if s.Overview != nil {
		d.Overview = s.Overview
	}
	return d
}

// Alert broadcasts list as the monitor's current alerts.
func (s *Services) Alert(list []health.Alert) {
	select {
	case <-s.alertsCh:
	default:
	}
	s.alertsCh <- list
}

// Record announces run as if a page recorded it.
func (s *Services) Record(run history.Run) {
	s.mu.Lock()
	s.Runs = append([]history.Run{run}, s.Runs...)
	s.mu.Unlock()
	s.runsCh <- run
}

// SetPermission changes what FullDiskAccess answers from now on.
func (s *Services) SetPermission(st maintenance.PermissionState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Permission = st
}

// Counts returns how often the system monitor was opened and the guide started.
func (s *Services) Counts() (monitors, guides int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Monitors, s.Guides
}

// Provide makes the stores in cx and provides them, and their Blocker, as the shell does.
func Provide(cx *core.Scope, d store.Deps) *store.Stores {
	st := store.New(cx, cx.Context(), d)
	store.Key.Provide(cx, st)
	kit.BlockerKey.Provide(cx, st.Block)
	return st
}

type settingsSvc struct{ s *Services }

func (f settingsSvc) Get() settings.AppSettings {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	return f.s.Settings
}

func (f settingsSvc) Update(next settings.AppSettings) (settings.AppSettings, error) {
	f.s.mu.Lock()
	f.s.Settings, f.s.Problem = next, settings.LoadProblem{}
	f.s.mu.Unlock()
	return next, nil
}

func (f settingsSvc) Reset() (settings.AppSettings, error) { return f.Get(), nil }

func (f settingsSvc) Limits() app.SettingsLimits {
	return app.SettingsLimits{
		CPUThreshold:          app.SettingRange{Min: settings.MinCPUThreshold, Max: settings.MaxCPUThreshold},
		SustainMinutes:        app.SettingRange{Min: settings.MinSustainMinutes, Max: settings.MaxSustainMinutes},
		DevArtifactMinAgeDays: app.SettingRange{Min: settings.MinDevArtifactMinAge, Max: settings.MaxDevArtifactMinAge},
		LargeFileMinMB:        app.SettingRange{Min: settings.MinLargeFileMB, Max: settings.MaxLargeFileMB},
		RetentionDays:         app.SettingRange{Min: settings.MinRetentionDays, Max: settings.MaxRetentionDays},
		LowDiskGB:             app.SettingRange{Min: settings.MinLowDiskGB, Max: settings.MaxLowDiskGB},
		MaxPaths:              settings.MaxPaths,
	}
}

func (f settingsSvc) About() (app.AppAbout, error) { return app.AppAbout{Version: "0.1.0"}, nil }

func (f settingsSvc) Problem() settings.LoadProblem {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	return f.s.Problem
}

func (f settingsSvc) Subscribe() (<-chan settings.AppSettings, func()) {
	f.s.settingsCh <- f.Get()
	return f.s.settingsCh, func() {}
}

type historySvc struct{ s *Services }

func (f historySvc) List(limit int) ([]history.Run, error) {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	runs := f.s.Runs
	if len(runs) > limit {
		runs = runs[:limit]
	}
	return append([]history.Run(nil), runs...), nil
}

func (f historySvc) Clear() error {
	f.s.mu.Lock()
	release := f.s.ClearRelease
	f.s.mu.Unlock()
	if release != nil {
		<-release
	}
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	if f.s.ClearErr != nil {
		return f.s.ClearErr
	}
	f.s.Runs = nil
	return nil
}

func (f historySvc) Subscribe() (<-chan history.Run, func(), bool) {
	return f.s.runsCh, func() {}, true
}

func (f historySvc) Restorable(runs []history.Run, _ time.Time) map[string]bool {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	out := map[string]bool{}
	for _, r := range runs {
		if f.s.Restorable[r.ID] {
			out[r.ID] = true
		}
	}
	return out
}

func (f historySvc) RestorableItems(runID string, _ time.Time) []app.RestorableItem {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	return slices.Clone(f.s.RestorableItems[runID])
}

// SetRestorable changes which runs 放回原处 can put back from now on.
func (s *Services) SetRestorable(ids ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Restorable = map[string]bool{}
	for _, id := range ids {
		s.Restorable[id] = true
	}
}

type alertSvc struct{ s *Services }

func (f alertSvc) Alerts() []health.Alert {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	return f.s.Alerts
}

func (f alertSvc) Subscribe() (<-chan []health.Alert, func()) { return f.s.alertsCh, func() {} }

func (f alertSvc) OpenSystemMonitor(context.Context) error {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	f.s.Monitors++
	return f.s.MonitorErr
}

type permissionSvc struct{ s *Services }

func (f permissionSvc) FullDiskAccess() (maintenance.PermissionState, error) {
	f.s.mu.Lock()
	release := f.s.CheckRelease
	f.s.mu.Unlock()
	if release != nil {
		<-release
	}
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	return f.s.Permission, nil
}

// guide is the store.GuideFunc: it never opens System Settings.
func (s *Services) guide(cx *core.Scope, done func(core.PermissionStatus)) {
	s.mu.Lock()
	s.Guides++
	release := s.GuideRelease
	s.mu.Unlock()
	go func() {
		if release != nil {
			<-release
		}
		s.mu.Lock()
		status := core.PermissionUnavailable
		if s.GuideErr == nil {
			s.Permission = s.Guided
			status = core.PermissionDenied
			if s.Guided == maintenance.PermissionGranted || s.NeedsRestart {
				status = core.PermissionGranted
			}
		}
		s.mu.Unlock()
		cx.Post(func() { done(status) })
	}()
}

type locationSvc struct{ s *Services }

// SetLocations changes what Locations answers from now on.
func (s *Services) SetLocations(l app.SpaceLocations) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Locations = l
}

func (f locationSvc) Locations(context.Context) app.SpaceLocations {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	return f.s.Locations
}
