package settings

import (
	"github.com/nsgo-dev/nsgo/core"
	"slices"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/menubar"
	"strings"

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
		{Value: enginesettings.TrayStyleTrend, Label: locales.TrayTrend, TestID: prefix + "-trend"},
		{Value: enginesettings.TrayStyleIcon, Label: locales.TrayIconOnly, TestID: prefix + "-icon"},
		{Value: enginesettings.TrayStyleText, Label: locales.TrayValueOnly, TestID: prefix + "-text"},
		{Value: enginesettings.TrayStyleChart, Label: locales.TrayChart, TestID: prefix + "-chart"},
		{Value: enginesettings.TrayStyleLights, Label: locales.TrayLights, TestID: prefix + "-lights"},
	}
}

func trayTab(cx *core.Scope, st *store.Settings, windows bool) []core.Node {
	if windows {
		return []core.Node{group(nil, "section-tray-app",
			switchSetting{Field: FieldTrayApp, Label: locales.TrayAppLabel, Description: locales.TrayAppDescriptionNotificationArea, TestID: "tray-app",
				Below: []core.Node{noteWhile(locales.TrayNoIconQuits, func() bool { s := st.Value(); return s.General.KeepInNotificationArea && !s.HasTrayIcon("windows") }, "tray-app-note")}},
		)}
	}
	return []core.Node{inLanguage(func(cx *core.Scope) core.Node { return trayLayout(cx, st) })}
}
func trayLayout(cx *core.Scope, st *store.Settings) core.Node {
	p := kit.PaletteOf(cx)
	m := locales.For(cx)
	option := func(f Field[string]) *setting[string] {
		return newSetting(cx, st, f, 0, equalString, locales.AdjustedTo)
	}
	order := option(Field[string]{Get: func(a enginesettings.AppSettings) string { return a.Tray.Order }, Put: func(a enginesettings.AppSettings, v string) enginesettings.AppSettings { a.Tray.Order = v; return a }})
	size := option(Field[string]{Get: func(a enginesettings.AppSettings) string { return a.Tray.Size }, Put: func(a enginesettings.AppSettings, v string) enginesettings.AppSettings { a.Tray.Size = v; return a }})
	spacing := option(Field[string]{Get: func(a enginesettings.AppSettings) string { return a.Tray.Spacing }, Put: func(a enginesettings.AppSettings, v string) enginesettings.AppSettings { a.Tray.Spacing = v; return a }})
	errorLine := kit.ErrorLine{Text: func() string { return size.errorText() + spacing.errorText() + order.errorText() }, TestID: "tray-layout-error"}
	layout := core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 12, Padding: core.Symmetric(4, 18)}, Children: []core.Node{
		kit.Text(m.TraySize(), 14, kit.Medium, p.Text),
		kit.Tabs[string]{Label: m.TraySize(), Compact: true, Value: size.value, OnChange: size.change, Options: []kit.Option[string]{
			{Label: m.TraySmall(), Value: "small", TestID: "tray-size-small"}, {Label: m.TrayStandard(), TestID: "tray-size-default"}, {Label: m.TrayLarge(), Value: "large", TestID: "tray-size-large"}}},
		core.View{Style: core.Style{FlexGrow: 1}},
		kit.Text(m.TraySpacing(), 14, kit.Medium, p.Text),
		kit.Tabs[string]{Label: m.TraySpacing(), Compact: true, Value: spacing.value, OnChange: spacing.change, Options: []kit.Option[string]{
			{Label: m.TrayCompact(), Value: "compact", TestID: "tray-compact"}, {Label: m.TrayStandard(), TestID: "tray-regular"}, {Label: m.TrayWide(), Value: "wide", TestID: "tray-wide"}}},
	}}
	preview := menubar.Preview(cx, func() enginesettings.TraySettings { return st.Value().Tray })
	app := choiceSetting{KeepChoices: true, Glyph: "display", Label: locales.TrayMain, SwitchLabel: locales.TrayAppLabel, Enable: FieldTrayApp, Field: FieldTrayAppStyle, Options: trayAppOptions(), TestID: "tray-app"}
	head := group(nil, "section-tray-app", preview, app, layout, noteWhile(locales.TrayNoIconDock, func() bool { s := st.Value(); return s.KeepsRunning("darwin") && !s.HasTrayIcon("darwin") }, "tray-app-note"))
	items := map[string]choiceSetting{}
	for _, item := range []struct {
		key           string
		label, toggle text
		glyph         string
		enable        Field[bool]
		style         Field[string]
	}{
		{"cpu", verbatim("CPU"), locales.TrayCPULabel, "cpu", FieldTrayCPU, FieldTrayCPUStyle},
		{"memory", locales.TrayMemorySection, locales.TrayMemoryLabel, "memory", FieldTrayMemory, FieldTrayMemoryStyle},
		{"gpu", verbatim("GPU"), locales.TrayGPULabel, "gpu", FieldTrayGPU, FieldTrayGPUStyle},
		{"network", locales.TrayNetworkSection, locales.TrayNetworkLabel, "network", FieldTrayNetwork, FieldTrayNetworkStyle},
		{"disk", locales.TrayDiskSection, locales.TrayDiskLabel, "disk", FieldTrayDisk, FieldTrayDiskStyle},
		{"temperature", locales.TrayHottest, locales.TrayTemperatureLabel, "thermometer", FieldTrayTemperature, FieldTrayTemperatureStyle},
		{"battery", locales.TrayBattery, locales.TrayBatteryLabel, "battery", FieldTrayBattery, FieldTrayBatteryStyle},
	} {
		id := "tray-" + item.key
		items[item.key] = choiceSetting{Glyph: item.glyph, Label: item.label, TestID: id, Enable: item.enable, SwitchLabel: item.toggle, Field: item.style, Options: trayIndicatorOptions(id + "-style")}
	}
	indicators := core.Dynamic(func(*core.Scope) core.Node {
		keys := enginesettings.TraySettings{Order: order.value()}.IndicatorOrder()
		var rows []core.Node
		for i, key := range keys {
			item := items[key]
			move := func(offset int, glyph, name string) core.Node {
				j := i + offset
				return kit.IconButton{Glyph: "chevron-" + glyph, Label: name, TestID: item.TestID + "-" + glyph, Disabled: func() bool { return j < 0 || j >= len(keys) }, OnPress: func() {
					next := slices.Clone(keys)
					next[i], next[j] = next[j], next[i]
					order.change(strings.Join(next, " "))
				}}
			}
			item.BeforeSwitch = core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{move(-1, "up", m.TrayMoveLeft(item.Label(cx))), move(1, "down", m.TrayMoveRight(item.Label(cx)))}}
			rows = append(rows, item)
		}
		return group(locales.TrayIndicators, "section-tray-indicators", rows...)
	})
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{head, errorLine, indicators}}
}
