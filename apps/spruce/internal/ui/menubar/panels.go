package menubar

import (
	"cmp"
	"slices"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/menubar/locales"
	"spruce/apps/spruce/internal/ui/pages/health"
	healthmsg "spruce/apps/spruce/internal/ui/pages/health/locales"
)

func heatTitle(v *sysinfo.Vitals) string { return metricValue(KindTemperature, v) }

// trafficLeaders are the apps that move the most data. The network's counters are read only while the panel shows.
func trafficLeaders(cx *core.Scope, st *state, l look, network bool, inspect func(sysinfo.ProcessUsage)) core.Node {
	window := cx.CurrentWindow()
	return core.Show{When: func() bool { return window != nil && window.Visible() && (!network || st.runner != nil) }, Then: func(cx *core.Scope) core.Node {
		var traffic func() (map[int32]sysinfo.NetworkIO, string)
		if network {
			traffic = health.TrafficRates(cx, st.runner)
		}
		return leaderList(cx, st, l, func(cx *core.Scope) ([]leader, string, bool) {
			v := st.withProcesses()
			if v == nil || v.Skipped&sysinfo.WithProcesses != 0 {
				return nil, locales.For(cx).ProcessesPending(), true
			}
			if v.Processes == nil {
				return nil, locales.For(cx).ProcessError(), false
			}
			rate := func(p sysinfo.ProcessUsage) float64 {
				if p.Disk == nil {
					return 0
				}
				return p.Disk.ReadPerSec + p.Disk.WritePerSec
			}
			if network {
				rates, status := traffic()
				if status != "" {
					return nil, status, status == healthmsg.For(cx).Measuring()
				}
				rate = func(p sysinfo.ProcessUsage) float64 { r := rates[p.PID]; return r.DownloadPerSec + r.UploadPerSec }
			} else if v.MeasuringRates {
				return nil, locales.For(cx).Measuring(), true
			}
			list := busiestApps(v.Processes.All, rate)
			if len(list) == 0 {
				return nil, locales.For(cx).RatesNone(), false
			}
			return list, "", false
		}, inspect)
	}}
}

// busiestApps adds up the processes of the same name and stands each app for its busiest process. An app that moves less than a byte per second is left out.
func busiestApps(all []sysinfo.ProcessUsage, rate func(sysinfo.ProcessUsage) float64) []leader {
	apps, most := map[string]*leader{}, map[string]float64{}
	for _, p := range all {
		n := rate(p)
		if n <= 0 {
			continue
		}
		app := apps[p.Name]
		if app == nil {
			app = &leader{}
			apps[p.Name] = app
		}
		app.usage += n
		if n > most[p.Name] {
			app.proc, most[p.Name] = p, n
		}
	}
	var list []leader
	for _, app := range apps {
		if app.usage >= 1 {
			app.value = formatRate(app.usage)
			list = append(list, *app)
		}
	}
	slices.SortFunc(list, func(a, b leader) int {
		return cmp.Or(cmp.Compare(b.usage, a.usage), cmp.Compare(a.proc.Name, b.proc.Name))
	})
	return list
}

const (
	panelWidth     core.Points = 280
	flyoutWidth    core.Points = 284
	panelMaxHeight core.Points = 840
)

// monitorPanel is what drops down from the menu bar: every metric in short, or one of them in full. It opens with k, and the tabs lead to the others, which may have no icon of their own.
func monitorPanel(cx *core.Scope, st *state, k Kind, cfg Config, owner *desktop.Window) core.Node {
	cx.SetSubtreeAppearance(core.AppearanceDark)
	leave := func(to func()) {
		owner.Hide()
		if to != nil {
			to()
		}
	}
	open := func(k Kind) {
		if cfg.OpenKind != nil {
			leave(func() { cfg.OpenKind(k) })
		} else {
			leave(cfg.OpenHealth)
		}
	}
	var inspect func(sysinfo.ProcessUsage)
	if cfg.OpenProcess != nil {
		inspect = func(p sysinfo.ProcessUsage) { leave(func() { cfg.OpenProcess(p) }) }
	}
	l, active := lookOf(kit.PaletteOf(cx)), core.NewSignal(cx, k)
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		k := active.Get()
		cx.Cleanup(st.request(k))
		b := newBoard(cx, st, inspect)
		sections := b.detail
		if k == KindDashboard {
			sections = func(Kind) []section { return b.overview(open, cfg.Summary) }
		}
		return core.View{Style: core.Style{FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}, Children: []core.Node{sheet(cx, l, newFlyout(cx, owner), sections(k)), hairline(l), panelActions(cx, l, k, open, func() { leave(cfg.OpenSettings) })}}
	})
	return core.View{TestID: "monitor-panel", StyleFunc: func() core.Style {
		s := core.Style{Width: core.Pt(panelWidth), Background: l.sheet, FontFamily: kit.FontSans()}
		// A low display leaves less than the panel's largest height between the menu bar and the Dock.
		if room := cx.Env().Display().VisibleFrame.Size.Height; room > 0 {
			s.MaxHeight = core.Pt(min(panelMaxHeight, room))
		}
		return s
	}, Children: []core.Node{metricTabs(cx, l, active), hairline(l), body}}
}

// metricTabs lead from one metric to the others.
func metricTabs(cx *core.Scope, l look, active *core.Signal[Kind]) core.Node {
	p := kit.PaletteOf(cx)
	tabs := make([]core.Node, len(panelKinds))
	for i, k := range panelKinds {
		info := indicatorInfo(cx, k)
		selected := func() bool { return active.Get() == k }
		tabs[i] = base.Tab{Label: info.name, TestID: "tab-" + string(k), Tooltip: kit.TooltipOf(p, info.name), Selected: selected, OnPress: func(core.PressEvent) { active.Set(k) }, StyleFunc: func() core.Style {
			s := core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), Height: core.Pt(24), CornerRadius: 5, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Cursor: core.CursorPointer, FocusVisible: l.focus, Color: l.label}
			if selected() {
				s.Background, s.Color = l.chosen, l.title
			} else {
				s.Hover = &core.Style{Background: l.over}
			}
			return s
		}, Children: []core.Node{kit.Glyph{Name: info.glyph, Size: 16, Color: core.CurrentColor}}}
	}
	return base.Tabs{Label: locales.For(cx).Metrics(), Style: core.Style{Direction: core.Row, FlexShrink: core.NoShrink, Gap: 2, Padding: core.Symmetric(4, sheetMargin-6)}, Children: tabs}
}

// panelActions are the ways from the panel to the window.
func panelActions(cx *core.Scope, l look, k Kind, open func(Kind), settings func()) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	action := func(id, name string, press func(), mark core.Node) core.View {
		return core.View{Role: core.RoleButton, Label: name, TestID: id, OnPress: func(core.PressEvent) { press() },
			Style:    core.Style{Height: core.Pt(24), Padding: core.Symmetric(0, 6), CornerRadius: 5, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Cursor: core.CursorPointer, FocusVisible: l.focus, Hover: &core.Style{Background: l.over}},
			Children: []core.Node{mark}}
	}
	icon := func(id, name string, press func(), glyph string) core.Node {
		v := action(id, name, press, kit.Glyph{Name: glyph, Size: 15, Color: l.label})
		v.Tooltip = kit.TooltipOf(p, name)
		return v
	}
	list, listName, listGlyph := KindProcesses, m.AllProcesses(), "processes"
	if k == KindNetwork {
		list, listName, listGlyph = KindConnections, m.ConnectionsLink(), "task/network"
	}
	bar := horizontal(2,
		action("panel-open", m.OpenApp(), func() { open(k) }, kit.Text(m.OpenApp(), 12, kit.Medium, l.value)), spacer(),
		icon("panel-list", listName, func() { open(list) }, listGlyph),
		icon("panel-settings", m.TrayTitle(), settings, "page/settings"))
	// The texts and the glyphs line up with what is over them, and the hover reaches beyond.
	bar.Style.Padding, bar.Style.FlexShrink = core.Symmetric(4, sheetMargin-6), core.NoShrink
	return bar
}

// strained is whether the processor has been nearly full for ten seconds rather than for one busy moment.
func strained(samples []sysinfo.Vitals) bool {
	const busy, moment = 90, 5
	if len(samples) < moment {
		return false
	}
	for _, v := range samples[len(samples)-moment:] {
		if scalar(KindCPU, &v) < busy {
			return false
		}
	}
	return true
}
