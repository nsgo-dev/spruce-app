package settings

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/store"
)

func healthTab(st *store.Settings, notify *notifyPermission) []core.Node {
	limits := st.Limits()
	off := func() bool { return !st.Value().Health.Enabled }
	return []core.Node{
		group("高 CPU 提醒", "section-health",
			switchSetting{Field: FieldHealthEnabled, Label: "启用高 CPU 提醒", Description: "有进程长时间占用大量 CPU 时提醒你。只提醒，不会结束进程。",
				TestID: "health-enabled", OnTurnOn: notify.ask,
				Below: []core.Node{notify.line(func() bool { return st.Value().Health.Enabled })}},
			sliderSetting{Field: FieldCPUThreshold, Label: "提醒阈值", Description: "按单个处理器核心计算：100% 表示占满一个核心，200% 表示占满两个核心。",
				Range: limits.CPUThreshold, Step: 5, Format: func(v int) string { return strconv.Itoa(v) + "%" }, Disabled: off, TestID: "cpu-threshold"},
			sliderSetting{Field: FieldSustainMinutes, Label: "持续时间", Description: "进程连续超过阈值这么久才提醒。",
				Range: limits.SustainMinutes, Step: 1, Format: func(v int) string { return strconv.Itoa(v) + " 分钟" }, Disabled: off, TestID: "sustain-minutes"},
		),
	}
}
