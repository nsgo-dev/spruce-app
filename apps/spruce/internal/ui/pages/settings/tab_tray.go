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

// trayIndicatorOptions are the looks of the indicator key, each drawn beside its name as the menu bar would show it now.
func trayIndicatorOptions(key, prefix string) []option {
	options := []option{
		{Value: enginesettings.TrayStyleIconText, Label: locales.TrayIconAndValue, TestID: prefix + "-icon-text"},
		{Value: enginesettings.TrayStyleTrend, Label: locales.TrayTrend, TestID: prefix + "-trend"},
		{Value: enginesettings.TrayStyleIcon, Label: locales.TrayIconOnly, TestID: prefix + "-icon"},
		{Value: enginesettings.TrayStyleText, Label: locales.TrayValueOnly, TestID: prefix + "-text"},
		{Value: enginesettings.TrayStyleChart, Label: locales.TrayChart, TestID: prefix + "-chart"},
		{Value: enginesettings.TrayStyleLights, Label: locales.TrayLights, TestID: prefix + "-lights"},
	}
	for i := range options {
		style := options[i].Value
		options[i].Sample = func(cx *core.Scope) core.Node { return menubar.Sample(cx, key, style) }
	}
	return options
}

// trayStyleWidth is the width of the field that chooses an indicator's look.
const trayStyleWidth core.Points = 170

// trayPreview is the menu bar as the settings make it.
func trayPreview(st *store.Settings) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Margin: core.Edges{Top: 14, Bottom: 8}}, Children: []core.Node{
			kit.Card{Clip: true, Children: []core.Node{menubar.Preview(cx, func() enginesettings.TraySettings { return st.Value().Tray })}}}}
	})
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

// trayLayout is the menu bar's tab: Spruce's own icon with the size and the spacing of everything there, then a row per indicator.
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
		kit.Segmented[string]{Label: m.TraySize(), Value: size.value, OnChange: size.change, Options: []kit.Option[string]{
			{Label: m.TraySmall(), Value: "small", TestID: "tray-size-small"}, {Label: m.TrayStandard(), TestID: "tray-size-default"}, {Label: m.TrayLarge(), Value: "large", TestID: "tray-size-large"}}},
		core.View{Style: core.Style{FlexGrow: 1}},
		kit.Text(m.TraySpacing(), 14, kit.Medium, p.Text),
		kit.Segmented[string]{Label: m.TraySpacing(), Value: spacing.value, OnChange: spacing.change, Options: []kit.Option[string]{
			{Label: m.TrayCompact(), Value: "compact", TestID: "tray-compact"}, {Label: m.TrayStandard(), TestID: "tray-regular"}, {Label: m.TrayWide(), Value: "wide", TestID: "tray-wide"}}},
	}}
	app := choiceSetting{KeepChoices: true, Icon: kit.Logo(18), Label: locales.TrayMain, SwitchLabel: locales.TrayAppLabel, Enable: FieldTrayApp, Field: FieldTrayAppStyle, Options: trayAppOptions(), TestID: "tray-app",
		Below: []core.Node{noteWhile(locales.TrayNoIconDock, func() bool { s := st.Value(); return s.KeepsRunning("darwin") && !s.HasTrayIcon("darwin") }, "tray-app-note")}}
	head := group(nil, "section-tray-app", app, layout)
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
		items[item.key] = choiceSetting{Icon: kit.Glyph{Name: item.glyph, Size: 17, Color: p.TextSecondary}, Label: item.label, TestID: id, Enable: item.enable, SwitchLabel: item.toggle, Field: item.style,
			Options: trayIndicatorOptions(item.key, id+"-style"), ListWidth: trayStyleWidth}
	}
	keys := func() []string { return enginesettings.TraySettings{Order: order.value()}.IndicatorOrder() }
	// neighbour is where the next indicator shown before (step -1) or after (1) key is, -1 without one: one that is off is not in the menu bar, so moving past it alone would change nothing there.
	neighbour := func(key string, step int) int {
		all := keys()
		for i := slices.Index(all, key) + step; i >= 0 && i < len(all); i += step {
			if items[all[i]].Enable.Get(st.Value()) {
				return i
			}
		}
		return -1
	}
	move := func(cx *core.Scope, key string, step int, glyph, name string) core.Node {
		return kit.IconButton{Glyph: "chevron-" + glyph, Label: name, TestID: "tray-" + key + "-" + glyph, Disabled: func() bool { return neighbour(key, step) < 0 }, OnPress: func() {
			cx.Untrack(func() {
				if to := neighbour(key, step); to >= 0 {
					order.change(strings.Join(slices.Insert(Without(keys(), key), to, key), " "))
				}
			})
		}}
	}
	// A row moves with its key, so the arrow pressed keeps the keyboard's focus.
	indicators := keyedGroup(locales.TrayIndicators, "section-tray-indicators", keys, func(cx *core.Scope, key string) core.Node {
		item := items[key]
		item.BeforeSwitch = core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{move(cx, key, -1, "up", m.TrayMoveLeft(item.Label(cx))), move(cx, key, 1, "down", m.TrayMoveRight(item.Label(cx)))}}
		return item
	})
	return core.View{Style: core.Style{Gap: 22}, Children: []core.Node{core.View{Style: core.Style{Gap: 8}, Children: []core.Node{head, errorLine}}, indicators}}
}
