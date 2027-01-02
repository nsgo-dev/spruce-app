package menubar

import (
	"context"
	"slices"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/i18n"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/menubar/locales"

	"spruce/apps/spruce/internal/engine/execx"
	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/pages/health"
	"spruce/apps/spruce/internal/ui/store"
)

// SysinfoService is the subset of app.Sysinfo the menu bar indicators read.
type SysinfoService interface {
	Info(ctx context.Context) sysinfo.SystemInfo
	Watch(ctx context.Context, send func(sysinfo.Vitals) error)
}

// Config wires the menu bar performance indicators into the app shell.
type Config struct {
	Runner       execx.Runner
	Sysinfo      SysinfoService
	Settings     *store.Settings
	Summary      func() string
	MainPreview  func(string) ([]byte, string)
	OpenHealth   func()
	OpenKind     func(Kind)
	Icon         func(context.Context, string) string
	OpenProcess  func(sysinfo.ProcessUsage)
	OpenSettings func()
	Quit         func()
}

// state holds the live sysinfo history shared by every mounted indicator tray and popover.
type state struct {
	icon      func(context.Context, string) string
	runner    execx.Runner
	samples   *core.Signal[[]sysinfo.Vitals]
	info      *core.Signal[*sysinfo.SystemInfo]
	ring      []sysinfo.Vitals
	panels    atomic.Int32
	gpuPanels atomic.Int32
	prime     func()
	// gpu and heat are whether the indicators for them show.
	gpu, heat atomic.Bool
}

func newState(cx *core.Scope) *state {
	return &state{
		samples: core.NewSignalFunc[[]sysinfo.Vitals](cx, nil, nil),
		info:    core.NewSignalFunc[*sysinfo.SystemInfo](cx, nil, nil),
	}
}

func (s *state) latest() *sysinfo.Vitals {
	list := s.samples.Get()
	if len(list) == 0 {
		return nil
	}
	return &list[len(list)-1]
}

// withProcesses is the sample the lists of processes come from: the latest, unless that was taken without them for the indicators alone.
func (s *state) withProcesses() *sysinfo.Vitals { return health.LatestProcesses(s.samples.Get()) }

// Kind identifies one independent menu bar performance indicator.
type Kind string

const (
	KindDashboard   Kind = "dashboard"
	KindOverview    Kind = "overview"
	KindProcesses   Kind = "processes"
	KindConnections Kind = "connections"
	KindBattery     Kind = "battery"
	KindGPU         Kind = "gpu"
	KindCPU         Kind = "cpu"
	KindMemory      Kind = "memory"
	KindNetwork     Kind = "network"
	KindTemperature Kind = "temperature"
	KindDisk        Kind = "disk"
)

type slot struct {
	tooltip string
	kind    Kind
	style   string
	tray    *desktop.Tray
	panel   *desktop.Window
	iconKey string
	title   string
}

func (s *slot) update(msgs locales.Messages, samples []sysinfo.Vitals) {
	if s == nil || s.tray == nil {
		return
	}
	if tip := indicatorTooltip(msgs, s.kind); tip != s.tooltip {
		s.tray.SetTooltip(tip)
		s.tooltip = tip
	}
	if nativeStatus(s.style) {
		return
	}
	p := renderTrayPresentation(msgs, s.kind, s.style, samples)
	if p.iconKey != s.iconKey {
		s.iconKey = p.iconKey
		s.tray.SetIcon(p.icon, false)
	}
	if p.title != s.title {
		s.title = p.title
		s.tray.SetTitle(p.title)
	}
}

func (s *slot) close() {
	if s == nil {
		return
	}
	if s.tray != nil {
		s.tray.Remove()
		s.tray = nil
	}
	if s.panel != nil {
		s.panel.Close()
		s.panel = nil
	}
}

// Mount shares one sampler among the independent indicators and the main icon's popover.
func Mount(app *core.Scope, cfg Config) *desktop.Window {
	if cfg.Sysinfo == nil || cfg.Settings == nil {
		return nil
	}
	st := newState(app)
	previewKey.Provide(app, &previewState{st, cfg.MainPreview})
	st.runner, st.icon = cfg.Runner, cfg.Icon
	if svc, ok := cfg.Sysinfo.(interface{ PrimeProcesses() }); ok {
		st.prime = svc.PrimeProcesses
	}
	slots := make(map[Kind]*slot)
	dashboard := openPanel(app, KindDashboard, st, cfg)

	var watchCancel context.CancelFunc

	startWatch := func() {
		if watchCancel != nil {
			return
		}
		ctx, cancel := context.WithCancel(app.Context())
		watchCancel = cancel
		if st.info.GetUntracked() == nil {
			async.Do(app, ctx, func(ctx context.Context) (sysinfo.SystemInfo, error) {
				return cfg.Sysinfo.Info(ctx), nil
			}, func(info sysinfo.SystemInfo, _ error) {
				st.info.Set(&info)
			})
		}
		batch := async.NewBatch(app, 100*time.Millisecond, func(vs []sysinfo.Vitals) {
			if ctx.Err() != nil {
				return
			}
			ring := st.ring
			for _, v := range vs {
				ring = appendVitals(ring, v)
			}
			st.ring = ring
			st.samples.Set(ring)
		})
		go func() {
			defer batch.Flush()
			send := func(v sysinfo.Vitals) error {
				batch.Send(v)
				return ctx.Err()
			}
			if svc, ok := cfg.Sysinfo.(sysinfo.MetricsWatcher); ok {
				svc.WatchMetrics(ctx, st.detail, send)
			} else {
				cfg.Sysinfo.Watch(ctx, send)
			}
		}()
	}

	stopWatch := func() {
		if watchCancel != nil {
			watchCancel()
			watchCancel = nil
			st.ring = nil
			st.samples.Set(nil)
		}
	}

	disable := func(kind Kind) {
		s := core.Untracked(app, cfg.Settings.Value)
		switch kind {
		case KindCPU:
			s.Tray.CPU.Enabled = false
		case KindMemory:
			s.Tray.Memory.Enabled = false
		case KindNetwork:
			s.Tray.Network.Enabled = false
		case KindGPU:
			s.Tray.GPU.Enabled = false
		case KindBattery:
			s.Tray.Battery.Enabled = false
		case KindTemperature:
			s.Tray.Temperature.Enabled = false
		case KindDisk:
			s.Tray.Disk.Enabled = false
		}
		cfg.Settings.Save(s, nil)
	}

	var mounted enginesettings.TraySettings
	refresh := func(tray enginesettings.TraySettings) {
		if mounted == tray {
			return
		}
		// macOS inserts new status items at the left edge. Recreate in reverse
		// order only when indicator settings change, never on a sample update.
		mounted = tray
		for k, slot := range slots {
			slot.close()
			delete(slots, k)
		}
		for _, key := range slices.Backward(tray.IndicatorOrder()) {
			kind := Kind(key)
			item := indicator(tray, kind)
			if item.Enabled {
				slots[kind] = createSlot(app, kind, item.Style, layoutFor(tray), st, cfg, func() { disable(kind) })
			}
		}
	}
	// Keep tray slots mounted according to user settings.
	app.Effect(func() {
		if !cfg.Settings.Loaded() {
			return
		}
		tray := cfg.Settings.Value().Tray
		st.gpu.Store(tray.GPU.Enabled)
		st.heat.Store(tray.Temperature.Enabled)
		visible := dashboard.Visible()
		app.Untrack(func() {
			if tray.AnyIndicator() || (visible && tray.App.Enabled) {
				startWatch()
			} else {
				stopWatch()
			}
			refresh(tray)
		})
	})

	// Update native template icons & status titles whenever a new sample arrives.
	app.Effect(func() {
		samples, msgs := st.samples.Get(), locales.For(app)
		app.Untrack(func() {
			for _, s := range slots {
				s.update(msgs, samples)
			}
		})
	})

	app.Cleanup(func() {
		stopWatch()
		for k, s := range slots {
			s.close()
			delete(slots, k)
		}
	})
	return dashboard
}

func (s *state) detail() sysinfo.Detail {
	level := sysinfo.Indicators
	if s.panels.Load() > 0 {
		level |= sysinfo.WithProcesses
	}
	if s.gpu.Load() {
		level |= sysinfo.WithGPU
	}
	if s.heat.Load() || s.gpuPanels.Load() > 0 {
		level |= sysinfo.WithGPU | sysinfo.WithSensors
	}
	return level
}

// request holds the counters that a panel about k needs, until what it returns is called. Several panels can show at once.
func (s *state) request(k Kind) func() {
	gpu := k == KindDashboard || k == KindGPU || k == KindCPU || k == KindTemperature
	procs := k == KindCPU || k == KindMemory || k == KindNetwork || k == KindDisk
	first := gpu && s.gpuPanels.Add(1) == 1
	if procs && s.panels.Add(1) == 1 {
		first = true
	}
	if first && s.prime != nil {
		s.prime()
	}
	return func() {
		if procs {
			s.panels.Add(-1)
		}
		if gpu {
			s.gpuPanels.Add(-1)
		}
	}
}

func openPanel(app *core.Scope, initial Kind, st *state, cfg Config) *desktop.Window {
	return desktop.OpenPanel(app, desktop.PanelOptions{Width: panelWidth, Height: panelMaxHeight, FitContent: true, HideOnBlur: true, Material: core.WindowMaterialPopover}, func(cx *core.Scope) core.Node {
		window := cx.CurrentWindow()
		return core.Show{When: window.Visible, Then: func(cx *core.Scope) core.Node {
			return followAppearance(func(cx *core.Scope) core.Node { return monitorPanel(cx, st, initial, cfg, window) })(cx)
		}}
	})
}

// nativeStatus is whether the app draws the indicator as a view, in the colour that the menu bar gives its text.
func nativeStatus(style string) bool {
	return style != enginesettings.TrayStyleText && style != enginesettings.TrayStyleLights
}

func createSlot(app *core.Scope, kind Kind, style string, layout statusLayout, st *state, cfg Config, onHide func()) *slot {
	panel := openPanel(app, kind, st, cfg)
	openHealth := func() {
		panel.Hide()
		if cfg.OpenKind != nil {
			cfg.OpenKind(kind)
		} else if cfg.OpenHealth != nil {
			cfg.OpenHealth()
		}
	}
	openSettings := func() {
		panel.Hide()
		if cfg.OpenSettings != nil {
			cfg.OpenSettings()
		}
	}
	opts := desktop.TrayOptions{Tooltip: indicatorTooltip(messages(app), kind), Panel: panel, Menu: func() []desktop.MenuItem {
		return indicatorMenu(messages(app), openHealth, onHide, openSettings, cfg.Quit)
	}}
	var initPres trayPresentation
	if nativeStatus(style) {
		opts.Width = layout.width(kind, style)
		opts.View = func(cx *core.Scope) core.Node { return layout.indicator(cx, kind, st, style) }
	} else {
		initPres = renderTrayPresentation(messages(app), kind, style, core.Untracked(app, st.samples.Get))
		opts.Icon, opts.Title = initPres.icon, initPres.title
	}
	tray := desktop.NewTray(app, opts)
	if tray == nil {
		if panel != nil {
			panel.Close()
		}
		return nil
	}
	return &slot{
		kind: kind, tooltip: opts.Tooltip,
		style:   style,
		tray:    tray,
		panel:   panel,
		iconKey: initPres.iconKey,
		title:   initPres.title,
	}
}

// messages are the texts in the language the app shows now, without following it.
func messages(cx *core.Scope) locales.Messages {
	return locales.In(core.Untracked(cx, func() string { return i18n.Language(cx) }))
}

// indicatorTooltip names the indicator under the pointer.
func indicatorTooltip(msgs locales.Messages, kind Kind) string {
	names := map[Kind]func() string{KindCPU: msgs.Cpu, KindMemory: msgs.Memory, KindNetwork: msgs.Network, KindTemperature: msgs.Temperature, KindDisk: msgs.Disk, KindGPU: func() string { return "GPU" }, KindBattery: msgs.Battery}
	return msgs.Tooltip(names[kind]())
}

func indicatorMenu(msgs locales.Messages, openHealth, hideThis, openSettings, quit func()) []desktop.MenuItem {
	sep := desktop.MenuItem{Separator: true}
	return []desktop.MenuItem{
		{Label: msgs.MenuOpenHealth(), OnSelect: openHealth},
		{Label: msgs.MenuHide(), OnSelect: hideThis},
		sep,
		{Label: msgs.MenuSettings(), OnSelect: openSettings},
		sep,
		{Label: msgs.MenuQuit(), OnSelect: quit},
	}
}

// followAppearance builds content again as the system's appearance or contrast or the app's language changes: a panel stays open, hidden, for as long as its indicator is on, and copies the palette's colours and the texts as it is built. What content reads meanwhile stays untracked, as in a panel's own view.
func followAppearance(content func(*core.Scope) core.Node) func(*core.Scope) core.Node {
	return func(*core.Scope) core.Node {
		return core.Dynamic(func(cx *core.Scope) core.Node {
			_, _ = cx.Dark(), cx.Env().IncreaseContrast()
			kit.UseLanguage(cx)
			return core.Func(content)
		})
	}
}
