package settings

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/pages/settings/locales"
	"spruce/apps/spruce/internal/ui/store"
)

func healthTab(st *store.Settings, notify *notifyPermission) []core.Node {
	limits := st.Limits()
	off := func() bool { return !st.Value().Health.Enabled }
	return []core.Node{
		group(locales.CpuAlertSection, "section-health",
			switchSetting{Field: FieldHealthEnabled, Label: locales.CpuAlertLabel, Description: locales.CpuAlertDescription,
				TestID: "health-enabled", OnTurnOn: notify.ask,
				Below: []core.Node{notify.line(func() bool { return st.Value().Health.Enabled })}},
			sliderSetting{Field: FieldCPUThreshold, Label: locales.AlertThreshold, Description: locales.CpuThresholdDescription,
				Range: limits.CPUThreshold, Step: 5, Format: func(_ *core.Scope, v int) string { return strconv.Itoa(v) + "%" }, Disabled: off, TestID: "cpu-threshold"},
			sliderSetting{Field: FieldSustainMinutes, Label: locales.SustainLabel, Description: locales.SustainDescription,
				Range: limits.SustainMinutes, Step: 1, Format: locales.Minutes, Disabled: off, TestID: "sustain-minutes"},
		),
	}
}
