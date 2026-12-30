package menubar

import (
	"context"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/engine/execx"
	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/menubar/locales"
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
	OpenHealth   func()
	OpenKind     func(Kind)
	OpenSettings func()
	Quit         func()
}

// state holds the live sysinfo history shared by every mounted indicator tray and popover.
type state struct {
	runner  execx.Runner
	samples *core.Signal[[]sysinfo.Vitals]
	info    *core.Signal[*sysinfo.SystemInfo]
	ring    []sysinfo.Vitals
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

// Kind identifies one independent menu bar performance indicator.
type Kind string

const (
	KindCPU         Kind = "cpu"
	KindMemory      Kind = "memory"
	KindNetwork     Kind = "network"
	KindTemperature Kind = "temperature"
	KindDisk        Kind = "disk"
)

type slot struct {
	kind    Kind
	style   string
	tray    *desktop.Tray
	panel   *desktop.Window
	iconKey string
	title   string
	tooltip string
}

func (s *slot) update(msgs locales.Messages, samples []sysinfo.Vitals) {
	if s == nil || s.tray == nil {
		return
	}
	if tip := indicatorTooltip(msgs, s.kind); tip != s.tooltip {
		s.tooltip = tip
		s.tray.SetTooltip(tip)
	}
	p := renderTrayPresentation(msgs, s.kind, s.style, samples)
	if p.iconKey != s.iconKey {
		s.iconKey = p.iconKey
		s.tray.SetIcon(p.icon, !p.colored)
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

// Mount attaches the macOS menu bar performance indicators to app's scope. Sampling starts only while at least one indicator is enabled in Settings and stops when all are turned off.
func Mount(app *core.Scope, cfg Config) {
	if cfg.Sysinfo == nil || cfg.Settings == nil {
		return
	}
	st := newState(app)
	st.runner = cfg.Runner
	slots := make(map[Kind]*slot, 5)

	var watchCancel context.CancelFunc
	infoLoaded := false

	startWatch := func() {
		if watchCancel != nil {
			return
		}
		ctx, cancel := context.WithCancel(app.Context())
		watchCancel = cancel
		if !infoLoaded {
			infoLoaded = true
			async.Do(app, ctx, func(ctx context.Context) (sysinfo.SystemInfo, error) {
				return cfg.Sysinfo.Info(ctx), nil
			}, func(info sysinfo.SystemInfo, _ error) {
				st.info.Set(&info)
			})
		}
		batch := async.NewBatch(app, 100*time.Millisecond, func(vs []sysinfo.Vitals) {
			ring := st.ring
			for _, v := range vs {
				ring = appendVitals(ring, v)
			}
			st.ring = ring
			st.samples.Set(ring)
		})
		go func() {
			defer batch.Flush()
			cfg.Sysinfo.Watch(ctx, func(v sysinfo.Vitals) error {
				batch.Send(v)
				return ctx.Err()
			})
		}()
	}

	stopWatch := func() {
		if watchCancel != nil {
			watchCancel()
			watchCancel = nil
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
		case KindTemperature:
			s.Tray.Temperature.Enabled = false
		case KindDisk:
			s.Tray.Disk.Enabled = false
		}
		cfg.Settings.Save(s, nil)
	}

	syncSlot := func(kind Kind, item enginesettings.TrayItemSettings) {
		cur := slots[kind]
		if item.Enabled && cur == nil {
			slots[kind] = createSlot(app, kind, item.Style, st, cfg, func() { disable(kind) })
		} else if !item.Enabled && cur != nil {
			cur.close()
			delete(slots, kind)
		} else if item.Enabled && cur != nil && cur.style != item.Style {
			cur.style = item.Style
			cur.update(messages(app), core.Untracked(app, st.samples.Get))
		}
	}

	// Keep tray slots mounted according to user settings.
	app.Effect(func() {
		if !cfg.Settings.Loaded() {
			return
		}
		tray := cfg.Settings.Value().Tray
		app.Untrack(func() {
			if tray.AnyIndicator() {
				startWatch()
			} else {
				stopWatch()
			}
			syncSlot(KindTemperature, tray.Temperature)
			syncSlot(KindDisk, tray.Disk)
			syncSlot(KindNetwork, tray.Network)
			syncSlot(KindMemory, tray.Memory)
			syncSlot(KindCPU, tray.CPU)
		})
	})

	// Update native template icons, status titles and tooltips whenever a new sample arrives or the language changes.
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
}

func createSlot(app *core.Scope, kind Kind, style string, st *state, cfg Config, onHide func()) *slot {
	var panel *desktop.Window
	openHealth := func() {
		if panel != nil {
			panel.Hide()
		}
		if cfg.OpenKind != nil {
			cfg.OpenKind(kind)
			return
		}
		if cfg.OpenHealth != nil {
			cfg.OpenHealth()
		}
	}
	openSettings := func() {
		if panel != nil {
			panel.Hide()
		}
		if cfg.OpenSettings != nil {
			cfg.OpenSettings()
		}
	}

	var content func(cx *core.Scope) core.Node
	switch kind {
	case KindCPU:
		content = func(cx *core.Scope) core.Node { return cpuPanel(cx, st, openHealth, openSettings) }
	case KindMemory:
		content = func(cx *core.Scope) core.Node { return memoryPanel(cx, st, openHealth, openSettings) }
	case KindNetwork:
		content = func(cx *core.Scope) core.Node { return networkPanel(cx, st, openHealth, openSettings) }
	case KindTemperature:
		content = func(cx *core.Scope) core.Node { return temperaturePanel(cx, st, openHealth, openSettings) }
	case KindDisk:
		content = func(cx *core.Scope) core.Node { return diskPanel(cx, st, openHealth, openSettings) }
	default:
		return nil
	}

	panel = desktop.OpenPanel(app, desktop.PanelOptions{
		Width:      panelWidth,
		Height:     panelMaxHeight,
		FitContent: true,
		HideOnBlur: true,
		Material:   core.WindowMaterialPopover,
	}, followAppearance(content))

	initialSamples := core.Untracked(app, st.samples.Get)
	initPres := renderTrayPresentation(messages(app), kind, style, initialSamples)

	tooltip := indicatorTooltip(messages(app), kind)
	tray := desktop.NewTray(app, desktop.TrayOptions{
		Icon:     initPres.icon,
		Template: !initPres.colored,
		Title:    initPres.title,
		Tooltip:  tooltip,
		Panel:    panel,
		Menu: func() []desktop.MenuItem {
			return indicatorMenu(messages(app), openHealth, onHide, openSettings, cfg.Quit)
		},
	})
	if tray == nil {
		if panel != nil {
			panel.Close()
		}
		return nil
	}
	return &slot{
		kind:    kind,
		style:   style,
		tray:    tray,
		panel:   panel,
		iconKey: initPres.iconKey,
		title:   initPres.title,
		tooltip: tooltip,
	}
}

// messages are the texts in the language the app shows now, without following it.
func messages(cx *core.Scope) locales.Messages {
	return locales.In(core.Untracked(cx, func() string { return i18n.Language(cx) }))
}

// indicatorTooltip names the indicator under the pointer.
func indicatorTooltip(msgs locales.Messages, kind Kind) string {
	names := map[Kind]func() string{KindCPU: msgs.Cpu, KindMemory: msgs.Memory, KindNetwork: msgs.Network, KindTemperature: msgs.Temperature, KindDisk: msgs.Disk}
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
