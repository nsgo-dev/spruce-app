//go:build darwin || windows

// Package health is the 健康监测 page: the CPU alert (as on 维护), the alert settings, live overview cards with two-minute sparklines, and the processes using the most CPU and memory. Sampling runs while the page is shown and stops when it goes.
package health

import (
	"runtime"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
	"spruce/apps/spruce/internal/ui/shared"
	"spruce/apps/spruce/internal/ui/store"
)

// Page is the 健康监测 page.
func Page(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	return translated(func(cx *core.Scope) core.Node { return healthPage(cx, s) })
}

func healthPage(cx *core.Scope, s *State) core.Node {
	stores := store.Use(cx)
	c := newCards(cx, s)
	return kit.Page{TestID: "health-page", ScrollKey: nav.Health, Header: kit.PageHeader{Route: nav.Health}, Children: []core.Node{
		shared.AlertBanner{},
		watchErrorBanner(s), dashboardGrid(cx, s, c), alertSettings{settings: stores.Settings},
		processSection{s: s, alerts: stores.Alerts},
	}}
}

// alertSettings states the current high-CPU alert settings, which 设置 changes, and links there.
type alertSettings struct {
	settings *store.Settings
}

// Render implements core.Node.
func (a alertSettings) Render(cx *core.Scope) core.Node {
	pal, m := kit.PaletteOf(cx), locales.For(cx)
	text := func() string {
		if !a.settings.Loaded() {
			return m.AlertReading()
		}
		h := a.settings.Value().Health
		if !h.Enabled {
			return m.AlertOff()
		}
		return m.AlertOn(h.CPUThreshold, h.SustainMinutes)
	}
	link := func() string {
		if a.settings.Loaded() && !a.settings.Value().Health.Enabled {
			return m.AlertTurnOn()
		}
		return m.AlertAdjust()
	}
	statement := kit.TextFunc(text, kit.FontBody, kit.Regular, pal.TextSecondary)
	statement.Style.FlexShrink, statement.Style.MinWidth = core.Shrink(1), core.Pt(0)
	return core.View{Role: core.RoleRegion, Label: m.AlertLabel(), TestID: "alert-settings",
		Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween,
			RowGap: 8, ColumnGap: 16, Padding: core.Symmetric(12, 20), CornerRadius: kit.RadiusCard, Background: pal.SurfaceCardMuted,
			BorderWidth: 1, BorderColor: pal.BorderCard},
		Children: []core.Node{
			statement,
			core.View{Role: core.RoleLink, LabelFunc: link, TestID: "alert-settings-link", OnPress: func(core.PressEvent) { nav.Use(cx).GoSettings(nav.SettingsHealth) },
				Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: pal.Warning, Cursor: core.CursorPointer,
					Hover:        &core.Style{Color: pal.TextLinkHover, TextDecoration: core.TextDecorationUnderline},
					FocusVisible: kit.FocusRingOf(pal, 2, 2)},
				Children: []core.Node{core.Text{ContentFunc: link}}},
		}}
}

// processSection is the page's process lists under their heading, with the button that opens the system's monitor and the note on what the figures count.
type processSection struct {
	s      *State
	alerts *store.Alerts
}

// Render implements core.Node.
func (p processSection) Render(cx *core.Scope) core.Node {
	pal, m := kit.PaletteOf(cx), locales.For(cx)
	open, openError := m.OpenMonitorMac(), m.OpenMonitorMacError()
	if runtime.GOOS == "windows" {
		open, openError = m.OpenMonitorWindows(), m.OpenMonitorWindowsError()
	}
	openFailed := core.NewSignal(cx, false)
	head := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 12},
		Children: []core.Node{
			core.Text{Content: m.Processes(), Role: core.RoleHeader, Style: core.Style{FontFamily: kit.FontSans(), FontWeight: kit.Semibold,
				FontSize: kit.FontCardTitle, Color: pal.Text}},
			kit.Button{Text: open, Variant: kit.ButtonGhost, TestID: "open-monitor", OnPress: func() {
				openFailed.Set(false)
				p.alerts.OpenSystemMonitor(func(err error) { openFailed.Set(err != nil) })
			}},
		}}
	grid := core.View{Style: core.Style{Display: core.DisplayGrid, GridTemplateColumns: "repeat(auto-fit, minmax(300px, 1fr))", Gap: 14},
		Children: []core.Node{
			processTable{Title: m.TopCPU(), Sorted: byCPU, TestID: "top-cpu", Latest: p.s.Latest},
			processTable{Title: m.TopMemory(), Sorted: byMemory, TestID: "top-memory", Latest: p.s.Latest},
		}}
	return core.View{Role: core.RoleRegion, Label: m.Processes(), Style: core.Style{Gap: 12}, Children: []core.Node{
		head,
		kit.ErrorLine{TestID: "open-monitor-error", Text: func() string {
			if openFailed.Get() {
				return openError
			}
			return ""
		}},
		grid,
		core.Text{Content: ProcessFootnote(m, runtime.GOOS), Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontSmall, LineHeightMultiple: 1.6,
			Color: pal.TextMuted}},
	}}
}

func cpuAlert() core.Node                  { return shared.AlertBanner{} }
func energyAlert(cx *core.Scope) core.Node { return alertSettings{settings: store.Use(cx).Settings} }
