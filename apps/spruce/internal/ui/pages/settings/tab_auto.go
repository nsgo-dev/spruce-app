package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/rules"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// autoTab is 设置 → 自动清理: on macOS what the rules do, a switch per rule with what it would take now or what it did last, and the weekly summary; on Windows only why there are none.
func autoTab(cx *core.Scope, stores *store.Stores, notify *notifyPermission, windows bool) []core.Node {
	p := kit.PaletteOf(cx)
	if windows {
		return []core.Node{kit.Card{Variant: kit.CardMuted, TestID: "auto-unsupported", Padding: core.Symmetric(16, 18), Children: []core.Node{
			core.Text{ContentFunc: text(locales.AutoUnsupported).in(cx),
				Style: lineStyle(p.TextSecondary)},
		}}}
	}
	st := stores.Settings
	intro := core.Text{ContentFunc: func() string { return locales.AutoIntro(cx, format.For(cx).Trash()) },
		Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5, Color: p.TextMuted, Padding: core.Edges{Left: 4, Right: 4}}}
	var ruleRows []core.Node
	for _, spec := range rules.Catalog() {
		field := RuleField(spec.ID)
		testID := "rule-" + string(spec.ID)
		ruleRows = append(ruleRows, switchSetting{Field: field, TestID: testID,
			Label:       func(cx *core.Scope) string { return engmsg.For(cx, spec.Title) },
			Description: func(cx *core.Scope) string { return RuleDescription(locales.For(cx), format.For(cx), spec.ID) },
			OnTurnOn:    notify.askOnce,
			Below: []core.Node{statusLine(func() string {
				ov := stores.Overview.State()
				return RuleStatusText(locales.For(cx), format.For(cx), field.Get(st.Value()), RuleStatusOf(ov, spec.ID), ov.Result != nil, cx.WallTime())
			}, testID+"-status")}})
	}
	return []core.Node{
		intro,
		group(locales.AutoRulesSection, "section-auto-rules", ruleRows...),
		group(locales.NotificationsSection, "section-auto-notify",
			switchSetting{Field: FieldWeeklySummary, Label: locales.WeeklySummaryLabel, Description: locales.WeeklySummaryDescription, TestID: "auto-summary-notify",
				OnTurnOn: notify.ask,
				Below:    []core.Node{notify.line(func() bool { return st.Value().Automation.WeeklySummary })}},
		),
	}
}
