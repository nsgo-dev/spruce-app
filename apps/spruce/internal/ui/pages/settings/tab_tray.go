package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/store"
)

func trayAppOptions() []kit.Option[string] {
	return []kit.Option[string]{
		{Value: enginesettings.TrayAppIcon, Label: "仅图标", TestID: "tray-app-style-icon"},
		{Value: enginesettings.TrayAppIconSpace, Label: "图标和空间", TestID: "tray-app-style-icon-space"},
		{Value: enginesettings.TrayAppSpace, Label: "仅空间", TestID: "tray-app-style-space"},
	}
}

func trayIndicatorOptions(prefix string) []kit.Option[string] {
	return []kit.Option[string]{
		{Value: enginesettings.TrayStyleIconText, Label: "图标和数值", TestID: prefix + "-icon-text"},
		{Value: enginesettings.TrayStyleIcon, Label: "仅图标", TestID: prefix + "-icon"},
		{Value: enginesettings.TrayStyleText, Label: "仅数值", TestID: prefix + "-text"},
		{Value: enginesettings.TrayStyleChart, Label: "走势图", TestID: prefix + "-chart"},
		{Value: enginesettings.TrayStyleLights, Label: "彩色点阵", TestID: prefix + "-lights"},
	}
}

func trayTab(st *store.Settings, windows bool) []core.Node {
	if windows {
		return []core.Node{group("", "section-tray-app",
			switchSetting{Field: FieldTrayApp, Label: "显示 Spruce 图标", Description: "在通知区域显示 Spruce 图标，可查看可用空间、立即检查和快速打开窗口。", TestID: "tray-app",
				Below: []core.Node{noteWhile("没有通知区域图标时，关闭窗口就会退出 Spruce。", func() bool { s := st.Value(); return s.General.KeepInNotificationArea && !s.HasTrayIcon("windows") }, "tray-app-note")}},
		)}
	}
	return []core.Node{
		group("Spruce 图标", "section-tray-app",
			switchSetting{Field: FieldTrayApp, Label: "显示 Spruce 图标", Description: "在菜单栏显示 Spruce 主图标，可查看可用空间、立即检查和快速打开窗口。", TestID: "tray-app",
				Below: []core.Node{noteWhile("没有菜单栏图标时，Spruce 会留在程序坞里。", func() bool { s := st.Value(); return s.KeepsRunning("darwin") && !s.HasTrayIcon("darwin") }, "tray-app-note")}},
			choiceSetting{Field: FieldTrayAppStyle, Label: "外观", Options: trayAppOptions(),
				Disabled: func() bool { return !st.Value().Tray.App.Enabled }, TestID: "tray-app-style"},
		),
		group("CPU", "section-tray-cpu",
			switchSetting{Field: FieldTrayCPU, Label: "显示 CPU 指示器", Description: "在菜单栏显示实时 CPU 使用率，点击查看核心与进程。", TestID: "tray-cpu"},
			choiceSetting{Field: FieldTrayCPUStyle, Label: "外观", Options: trayIndicatorOptions("tray-cpu-style"),
				Disabled: func() bool { return !st.Value().Tray.CPU.Enabled }, TestID: "tray-cpu-style"},
		),
		group("内存", "section-tray-memory",
			switchSetting{Field: FieldTrayMemory, Label: "显示内存指示器", Description: "在菜单栏显示内存占用，点击查看内存构成与进程。", TestID: "tray-memory"},
			choiceSetting{Field: FieldTrayMemoryStyle, Label: "外观", Options: trayIndicatorOptions("tray-memory-style"),
				Disabled: func() bool { return !st.Value().Tray.Memory.Enabled }, TestID: "tray-memory-style"},
		),
		group("网络", "section-tray-network",
			switchSetting{Field: FieldTrayNetwork, Label: "显示网络指示器", Description: "在菜单栏显示实时上传与下载速率。", TestID: "tray-network"},
			choiceSetting{Field: FieldTrayNetworkStyle, Label: "外观", Options: trayIndicatorOptions("tray-network-style"),
				Disabled: func() bool { return !st.Value().Tray.Network.Enabled }, TestID: "tray-network-style"},
		),
		group("温度", "section-tray-temperature",
			switchSetting{Field: FieldTrayTemperature, Label: "显示温度指示器", Description: "在菜单栏显示最高传感器温度和最近一分钟的变化。", TestID: "tray-temperature"},
			choiceSetting{Field: FieldTrayTemperatureStyle, Label: "外观", Options: trayIndicatorOptions("tray-temperature-style"),
				Disabled: func() bool { return !st.Value().Tray.Temperature.Enabled }, TestID: "tray-temperature-style"},
		),
		group("磁盘", "section-tray-disk",
			switchSetting{Field: FieldTrayDisk, Label: "显示磁盘指示器", Description: "在菜单栏显示磁盘读写速率与可用空间。", TestID: "tray-disk"},
			choiceSetting{Field: FieldTrayDiskStyle, Label: "外观", Options: trayIndicatorOptions("tray-disk-style"),
				Disabled: func() bool { return !st.Value().Tray.Disk.Enabled }, TestID: "tray-disk-style"},
		),
	}
}
