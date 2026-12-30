package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
	"spruce/apps/spruce/internal/ui/store"
)

func trayAppOptions() []option {
	return []option{
		{Value: enginesettings.TrayAppIcon, Label: locales.TrayIconOnly, TestID: "tray-app-style-icon"},
		{Value: enginesettings.TrayAppIconSpace, Label: locales.TrayIconAndSpace, TestID: "tray-app-style-icon-space"},
		{Value: enginesettings.TrayAppSpace, Label: locales.TraySpaceOnly, TestID: "tray-app-style-space"},
	}
}

func trayIndicatorOptions(prefix string) []option {
	return []option{
		{Value: enginesettings.TrayStyleIconText, Label: locales.TrayIconAndValue, TestID: prefix + "-icon-text"},
		{Value: enginesettings.TrayStyleIcon, Label: locales.TrayIconOnly, TestID: prefix + "-icon"},
		{Value: enginesettings.TrayStyleText, Label: locales.TrayValueOnly, TestID: prefix + "-text"},
		{Value: enginesettings.TrayStyleChart, Label: locales.TrayChart, TestID: prefix + "-chart"},
		{Value: enginesettings.TrayStyleLights, Label: locales.TrayLights, TestID: prefix + "-lights"},
	}
}

func trayTab(st *store.Settings, windows bool) []core.Node {
	if windows {
		return []core.Node{group(nil, "section-tray-app",
			switchSetting{Field: FieldTrayApp, Label: locales.TrayAppLabel, Description: locales.TrayAppDescriptionNotificationArea, TestID: "tray-app",
				Below: []core.Node{noteWhile(locales.TrayNoIconQuits, func() bool { s := st.Value(); return s.General.KeepInNotificationArea && !s.HasTrayIcon("windows") }, "tray-app-note")}},
		)}
	}
	return []core.Node{
		group(locales.TrayAppSection, "section-tray-app",
			switchSetting{Field: FieldTrayApp, Label: locales.TrayAppLabel, Description: locales.TrayAppDescriptionMenuBar, TestID: "tray-app",
				Below: []core.Node{noteWhile(locales.TrayNoIconDock, func() bool { s := st.Value(); return s.KeepsRunning("darwin") && !s.HasTrayIcon("darwin") }, "tray-app-note")}},
			choiceSetting{Field: FieldTrayAppStyle, Label: locales.TrayStyleLabel, Options: trayAppOptions(),
				Disabled: func() bool { return !st.Value().Tray.App.Enabled }, TestID: "tray-app-style"},
		),
		group(verbatim("CPU"), "section-tray-cpu",
			switchSetting{Field: FieldTrayCPU, Label: locales.TrayCPULabel, Description: locales.TrayCPUDescription, TestID: "tray-cpu"},
			choiceSetting{Field: FieldTrayCPUStyle, Label: locales.TrayStyleLabel, Options: trayIndicatorOptions("tray-cpu-style"),
				Disabled: func() bool { return !st.Value().Tray.CPU.Enabled }, TestID: "tray-cpu-style"},
		),
		group(locales.TrayMemorySection, "section-tray-memory",
			switchSetting{Field: FieldTrayMemory, Label: locales.TrayMemoryLabel, Description: locales.TrayMemoryDescription, TestID: "tray-memory"},
			choiceSetting{Field: FieldTrayMemoryStyle, Label: locales.TrayStyleLabel, Options: trayIndicatorOptions("tray-memory-style"),
				Disabled: func() bool { return !st.Value().Tray.Memory.Enabled }, TestID: "tray-memory-style"},
		),
		group(locales.TrayNetworkSection, "section-tray-network",
			switchSetting{Field: FieldTrayNetwork, Label: locales.TrayNetworkLabel, Description: locales.TrayNetworkDescription, TestID: "tray-network"},
			choiceSetting{Field: FieldTrayNetworkStyle, Label: locales.TrayStyleLabel, Options: trayIndicatorOptions("tray-network-style"),
				Disabled: func() bool { return !st.Value().Tray.Network.Enabled }, TestID: "tray-network-style"},
		),
		group(locales.TrayTemperatureSection, "section-tray-temperature",
			switchSetting{Field: FieldTrayTemperature, Label: locales.TrayTemperatureLabel, Description: locales.TrayTemperatureDescription, TestID: "tray-temperature"},
			choiceSetting{Field: FieldTrayTemperatureStyle, Label: locales.TrayStyleLabel, Options: trayIndicatorOptions("tray-temperature-style"),
				Disabled: func() bool { return !st.Value().Tray.Temperature.Enabled }, TestID: "tray-temperature-style"},
		),
		group(locales.TrayDiskSection, "section-tray-disk",
			switchSetting{Field: FieldTrayDisk, Label: locales.TrayDiskLabel, Description: locales.TrayDiskDescription, TestID: "tray-disk"},
			choiceSetting{Field: FieldTrayDiskStyle, Label: locales.TrayStyleLabel, Options: trayIndicatorOptions("tray-disk-style"),
				Disabled: func() bool { return !st.Value().Tray.Disk.Enabled }, TestID: "tray-disk-style"},
		),
	}
}
