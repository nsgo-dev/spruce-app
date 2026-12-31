package settings

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	enginehist "spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/rules"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// autoTab is 设置 → 自动清理: on macOS what every rule keeps to, then a switch per rule with what it would take now or what it did last; on Windows only why there are none.
func autoTab(cx *core.Scope, ctx context.Context, stores *store.Stores, notify *notifyPermission, windows bool) []core.Node {
	p := kit.PaletteOf(cx)
	if windows {
		return []core.Node{kit.Card{Variant: kit.CardMuted, TestID: "auto-unsupported", Padding: core.Symmetric(16, 18), Children: []core.Node{
			core.Text{ContentFunc: text(locales.AutoUnsupported).in(cx),
				Style: lineStyle(p.TextSecondary)},
		}}}
	}
	st, n := stores.Settings, nav.Use(cx)
	// lastRuns are the last records of the rules in 操作历史, which may have been cleared since.
	lastRuns := core.NewSignalFunc[map[string]string](cx, nil, nil)
	cx.Effect(func() {
		stores.History.Generation()
		cx.Untrack(func() {
			stores.History.Load(cx, ctx, enginehist.MaxRuns, func(runs []enginehist.Run, err error) {
				if err == nil {
					lastRuns.Set(LastRuleRuns(runs))
				}
			})
		})
	})
	promise := func(glyph string, line text) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignStart, Gap: 10}, Children: []core.Node{
			core.View{Style: core.Style{Padding: core.Edges{Top: 1}}, Children: []core.Node{kit.Glyph{Name: glyph, Size: 16, Color: p.TextSecondary}}},
			core.Text{ContentFunc: line.in(cx), Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.4, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Color: p.TextSecondary}},
		}}
	}
	rows := []core.Node{core.View{TestID: "auto-intro", Style: core.Style{Gap: 8, Padding: core.Symmetric(14, 18)}, Children: []core.Node{
		promise("trash", func(cx *core.Scope) string { return locales.AutoOnlyTrash(cx, format.For(cx).Trash()) }),
		promise("undo", func(cx *core.Scope) string { return locales.AutoPutBack(cx, format.For(cx).Trash()) }),
		promise("plug", locales.AutoWhenIdle),
	}}}
	for _, spec := range rules.Catalog() {
		field := RuleField(spec.ID)
		id := string(spec.ID)
		title := func(cx *core.Scope) string { return engmsg.For(cx, spec.Title) }
		status := func() (string, string) {
			ov := stores.Overview.State()
			return RuleStatusText(locales.For(cx), format.For(cx), field.Get(st.Value()), RuleStatusOf(ov, spec.ID), ov.Result != nil, cx.WallTime())
		}
		ran := func() bool {
			s := RuleStatusOf(stores.Overview.State(), spec.ID)
			return n != nil && field.Get(st.Value()) && s != nil && !s.LastRun.IsZero() && lastRuns.Get()[id] != ""
		}
		line := core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.4, Color: p.Text}
		rows = append(rows, switchSetting{Field: field, TestID: "rule-" + id, Label: title, OnTurnOn: notify.askOnce,
			Below: []core.Node{
				core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 4}, Children: []core.Node{
					core.Text{TestID: "rule-" + id + "-status", Style: line, SpansFunc: func() []core.Span { return withStrong(status()) }},
					core.Show{When: ran, Then: func(cx *core.Scope) core.Node {
						return core.View{Role: core.RoleLink, LabelFunc: func() string { return locales.RuleShowRunLabel(cx, title(cx)) }, TestID: "rule-" + id + "-run",
							Style: core.Style{Padding: core.Symmetric(0, 4), Color: p.Accent, Cursor: core.CursorPointer,
								Hover: &core.Style{Color: p.TextLinkHover, TextDecoration: core.TextDecorationUnderline}, FocusVisible: kit.FocusRingOf(p, 2, 2)},
							OnPress:  func(core.PressEvent) { n.GoHistory(enginehist.KindAuto, lastRuns.GetUntracked()[id]) },
							Children: []core.Node{kit.TextFunc(text(locales.RuleShowRun).in(cx), kit.FontBody, kit.Medium, core.CurrentColor)}}
					}},
				}},
				core.Text{ContentFunc: func() string { return RuleDescription(locales.For(cx), format.For(cx), spec.ID) }, Style: lineStyle(p.TextMuted)},
			}})
	}
	return []core.Node{namedGroup(locales.AutoRulesSection, "section-auto-rules", rows...)}
}

// withStrong is line with strong, a part of it, in semibold.
func withStrong(line, strong string) []core.Span {
	before, after, ok := strings.Cut(line, strong)
	if strong == "" || !ok {
		return []core.Span{{Content: line}}
	}
	return []core.Span{{Content: before}, {Content: strong, Style: core.Style{FontWeight: kit.Semibold, FontVariant: core.FontTabularNums}}, {Content: after}}
}
