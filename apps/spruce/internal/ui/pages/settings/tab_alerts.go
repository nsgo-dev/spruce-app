package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/store"
)

// alertsGroup is 设置 → 通用 → 提醒: the low-space notification and its threshold.
func alertsGroup(st *store.Settings, notify *notifyPermission) core.Node {
	return group("提醒", "section-alerts",
		switchSetting{Field: FieldLowDiskAlert, Label: "空间不足时提醒我", Description: "系统盘可用空间低于下面的值时发一条通知。", TestID: "low-disk-alert",
			OnTurnOn: notify.ask,
			Below:    []core.Node{notify.line(func() bool { return st.Value().General.LowDiskAlert })}},
		numberSetting{Field: FieldLowDiskGB, Label: "提醒阈值", Range: st.Limits().LowDiskGB, Unit: "GB", TestID: "low-disk-threshold",
			Disabled: func() bool { return !st.Value().General.LowDiskAlert }},
	)
}
