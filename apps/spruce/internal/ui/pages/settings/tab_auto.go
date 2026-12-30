package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/rules"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/store"
)

// autoTab is 设置 → 自动清理: on macOS what the rules do, a switch per rule with what it would take now or what it did last, and the weekly summary; on Windows only why there are none.
func autoTab(cx *core.Scope, stores *store.Stores, notify *notifyPermission, windows bool) []core.Node {
	p := kit.PaletteOf(cx)
	if windows {
		return []core.Node{kit.Card{Variant: kit.CardMuted, TestID: "auto-unsupported", Padding: core.Symmetric(16, 18), Children: []core.Node{
			core.Text{Content: "Windows 版暂不提供自动清理。Windows 在回收站放不下某个项目时会询问是否直接删除，无人值守时无法保证只移到回收站。",
				Style: lineStyle(p.TextSecondary)},
		}}}
	}
	st := stores.Settings
	trash := format.TrashName()
	intro := core.Text{Content: "自动清理只会把文件移到" + trash + "，不会运行命令，也不会直接删除。每次运行都会记在操作历史里，在清空" + trash +
		"之前可以放回原处。只在接通电源、电脑不忙时运行。你放回原处的项目不会再被自动清理。",
		Style: core.Style{FontFamily: kit.FontSans, FontSize: kit.FontBody, LineHeightMultiple: 1.5, Color: p.TextMuted, Padding: core.Edges{Left: 4, Right: 4}}}
	var ruleRows []core.Node
	for _, spec := range rules.Catalog() {
		field := RuleField(spec.ID)
		testID := "rule-" + string(spec.ID)
		ruleRows = append(ruleRows, switchSetting{Field: field, Label: spec.Title, Description: RuleDescription(spec.ID), TestID: testID,
			OnTurnOn: notify.askOnce,
			Below: []core.Node{statusLine(func() string {
				ov := stores.Overview.State()
				return RuleStatusText(field.Get(st.Value()), RuleStatusOf(ov, spec.ID), ov.Result != nil, cx.WallTime())
			}, testID+"-status")}})
	}
	return []core.Node{
		intro,
		group("规则", "section-auto-rules", ruleRows...),
		group("通知", "section-auto-notify",
			switchSetting{Field: FieldWeeklySummary, Label: "每周汇总", Description: "每周一告诉你自动清理了多少。", TestID: "auto-summary-notify",
				OnTurnOn: notify.ask,
				Below:    []core.Node{notify.line(func() bool { return st.Value().Automation.WeeklySummary })}},
		),
	}
}
