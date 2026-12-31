//go:build darwin || windows

// Package health is the 健康监测 page and the pages about the hardware, the processes and the connections, which share its sampling.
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

func cpuAlert() core.Node { return shared.AlertBanner{} }

// alertNote states what the high CPU alert is set to and links to 设置, which changes it.
func alertNote(cx *core.Scope) core.Node {
	pal, m, settings := kit.PaletteOf(cx), locales.For(cx), store.Use(cx).Settings
	text := func() string {
		if !settings.Loaded() {
			return m.AlertReading()
		}
		h := settings.Value().Health
		if !h.Enabled {
			return m.AlertOff()
		}
		return m.AlertOn(h.CPUThreshold, h.SustainMinutes)
	}
	link := func() string {
		if settings.Loaded() && !settings.Value().Health.Enabled {
			return m.AlertTurnOn()
		}
		return m.AlertAdjust()
	}
	statement := kit.TextFunc(text, kit.FontBody, kit.Regular, pal.TextSecondary)
	statement.Style.FlexShrink, statement.Style.MinWidth = core.Shrink(1), core.Pt(0)
	return core.View{Role: core.RoleRegion, Label: m.AlertLabel(), TestID: "alert-settings",
		Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, RowGap: 4, ColumnGap: 10, Padding: core.Symmetric(0, 2)},
		Children: []core.Node{
			statement,
			kit.Link{Start: true, Text: link, TestID: "alert-settings-link", OnPress: func() { nav.Use(cx).GoSettings(nav.SettingsHealth) }},
		}}
}

// systemMonitor are the button that opens the system's own monitor and the line that says it could not.
func systemMonitor(cx *core.Scope) (open, problem core.Node) {
	m, alerts := locales.For(cx), store.Use(cx).Alerts
	label, failure := m.OpenMonitorMac(), m.OpenMonitorMacError()
	if runtime.GOOS == "windows" {
		label, failure = m.OpenMonitorWindows(), m.OpenMonitorWindowsError()
	}
	failed := core.NewSignal(cx, false)
	open = kit.Button{Text: label, Variant: kit.ButtonLink, TestID: "open-monitor", OnPress: func() {
		failed.Set(false)
		alerts.OpenSystemMonitor(func(err error) { failed.Set(err != nil) })
	}}
	return open, kit.ErrorLine{TestID: "open-monitor-error", Text: func() string {
		if failed.Get() {
			return failure
		}
		return ""
	}}
}
