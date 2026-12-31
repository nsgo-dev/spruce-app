package settings

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/pages/settings/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// alertsTab is 设置 → 提醒: every notification Spruce sends, each with what it watches for, under a line for all of them while the system lets none through. The weekly summary is about the automatic rules, which Windows does not have.
func alertsTab(st *store.Settings, notify *notifyPermission, windows bool) []core.Node {
	limits := st.Limits()
	cpuOff := func() bool { return !st.Value().Health.Enabled }
	tab := []core.Node{
		notify.line(func() bool {
			s := st.Value()
			return s.General.LowDiskAlert || s.Health.Enabled || !windows && s.Automation.WeeklySummary
		}),
		group(nil, "section-low-disk", alertAt{
			Alert: switchSetting{Field: FieldLowDiskAlert, Label: locales.LowDiskLabel, Description: locales.LowDiskDescription, TestID: "low-disk-alert", OnTurnOn: notify.ask},
			At: numberSetting{Field: FieldLowDiskGB, Label: locales.AlertThreshold, Range: limits.LowDiskGB, Unit: sizeUnit("GB"), TestID: "low-disk-threshold",
				Disabled: func() bool { return !st.Value().General.LowDiskAlert }},
		}),
		group(nil, "section-health",
			switchSetting{Field: FieldHealthEnabled, Label: locales.CpuAlertLabel, Description: locales.CpuAlertDescription, TestID: "health-enabled", OnTurnOn: notify.ask},
			sliderSetting{Field: FieldCPUThreshold, Label: locales.AlertThreshold, Description: locales.CpuThresholdDescription,
				Range: limits.CPUThreshold, Step: 5, Format: func(_ *core.Scope, v int) string { return strconv.Itoa(v) + "%" }, Disabled: cpuOff, TestID: "cpu-threshold"},
			sliderSetting{Field: FieldSustainMinutes, Label: locales.SustainLabel, Description: locales.SustainDescription,
				Range: limits.SustainMinutes, Step: 1, Format: locales.Minutes, Disabled: cpuOff, TestID: "sustain-minutes"},
		),
	}
	if windows {
		return tab
	}
	return append(tab, group(nil, "section-weekly",
		switchSetting{Field: FieldWeeklySummary, Label: locales.WeeklySummaryLabel, Description: locales.WeeklySummaryDescription, TestID: "auto-summary-notify", OnTurnOn: notify.ask}))
}
