package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/pages/settings/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// alertsGroup is 设置 → 通用 → 提醒: the low-space notification and its threshold.
func alertsGroup(st *store.Settings, notify *notifyPermission) core.Node {
	return group(locales.AlertsSection, "section-alerts",
		switchSetting{Field: FieldLowDiskAlert, Label: locales.LowDiskLabel, Description: locales.LowDiskDescription, TestID: "low-disk-alert",
			OnTurnOn: notify.ask,
			Below:    []core.Node{notify.line(func() bool { return st.Value().General.LowDiskAlert })}},
		numberSetting{Field: FieldLowDiskGB, Label: locales.AlertThreshold, Range: st.Limits().LowDiskGB, Unit: sizeUnit("GB"), TestID: "low-disk-threshold",
			Disabled: func() bool { return !st.Value().General.LowDiskAlert }},
	)
}
