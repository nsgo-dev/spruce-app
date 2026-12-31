package cleanflow

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/cleanflow/locales"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
)

// monoFont is the design's --font-mono, for the tools' clean commands.
const monoFont = "Menlo, Consolas, monospace"

// fractionOf is how far a progress event got, and whether its total is known.
func fractionOf(p cleanup.Progress) (float64, bool) {
	if p.Total <= 0 {
		return 0, false
	}
	return float64(p.Done) / float64(p.Total), true
}

// InLanguage shows what render makes, and makes it again when the app's language changes: for the parts of a view whose controls take a text once (a button's label, a title, a tooltip). What must outlive such a change, as a Drill and its running clean, belongs in the scope around it. The parts of a drill-down view's page (CategoryList, DrillBar, DrillStatus, ...) are shown inside one.
func InLanguage(render func(cx *core.Scope) core.Node) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		lang := core.NewMemo(cx, func() string { return i18n.Language(cx) })
		return core.Dynamic(func(*core.Scope) core.Node {
			lang.Get()
			return core.Func(render)
		})
	})
}

// CleaningOverlay covers the main area while a clean runs, as the 维护 run overlay: the ring, Sub (e.g. 共 34 项), what is done and freed so far and the item being removed. OnCancel shows 停止, which ends the clean after the current item.
type CleaningOverlay struct {
	Open func() bool
	// Title is 正在清理… when "".
	Title    string
	Sub      func() string
	Progress func() cleanup.Progress
	OnCancel func()
	TestID   string
}

// Render implements core.Node.
func (o CleaningOverlay) Render(cx *core.Scope) core.Node {
	title := o.Title
	if title == "" {
		title = locales.Cleaning(cx)
	}
	return kit.Overlay{Open: o.Open, Title: title, Sub: o.Sub, OnCancel: o.OnCancel, TestID: o.TestID,
		Ring: kit.ProgressRing{Value: func() (float64, bool) { return fractionOf(o.Progress()) }},
		Lines: func() []string {
			p := o.Progress()
			if p.Total <= 0 {
				return []string{locales.Preparing(cx)}
			}
			lines := []string{locales.Progress(cx, p.Done, p.Total, format.Bytes(p.Bytes))}
			if p.Path != "" {
				lines = append(lines, format.TruncateMiddle(p.Path, 64))
			}
			return lines
		}}
}

// CleanPlanDialog is the question in lang, a BCP 47 tag, asked before a clean (CleanConfirmation), listing what the tools' own commands clean, what is deleted for good and what goes to the Trash, category by category. It is the danger kind, focusing 取消 first, when anything is deleted for good. The caller sets Open, OnConfirm and OnCancel, and asks for it where it shows it, so an open question follows a change of language.
func CleanPlanDialog(lang string, categories []cleanup.Category, sel Selection) kit.ConfirmDialog {
	return PlanDialog(lang, CleanConfirmation(lang, categories, sel), CleanPlan(categories, sel))
}

// planScrollsAfter is how many lines a plan shows before it scrolls inside the question, planHeight tall, so the total over it and the buttons under it stay in the window.
const (
	planScrollsAfter             = 6
	planHeight       core.Points = 264
)

// PlanDialog is CleanPlanDialog for a plan whose lines the caller made.
func PlanDialog(lang string, c Confirmation, plan Plan) kit.ConfirmDialog {
	m := locales.In(lang)
	var groups core.Node = core.Group{
		planGroup(lang, m.PlanCommands(), "plan-commands", plan.Commands),
		planGroup(lang, m.PlanPermanent(), "plan-permanent", plan.Permanent),
		planGroup(lang, m.PlanTrash(format.In(lang).Trash()), "plan-trash", plan.Trash),
	}
	if len(plan.Commands)+len(plan.Permanent)+len(plan.Trash) > planScrollsAfter {
		groups = core.Scroll{TestID: "plan-scroll", Style: core.Style{Height: core.Pt(planHeight)}, Children: []core.Node{groups}}
	}
	message := core.View{Style: core.Style{AlignItems: core.AlignStretch}, Children: []core.Node{
		core.Text{Content: c.Message, TestID: "plan-message"}, groups,
	}}
	return kit.ConfirmDialog{Title: m.ConfirmTitle(), Message: message, ConfirmLabel: m.Clean(), Danger: c.Danger, TestID: "confirm"}
}

// planGroup is one group of the plan: its heading over its lines, a category with its count and size, another with what goes and its size; nothing when lines is empty.
func planGroup(lang, title, testID string, lines []PlanLine) core.Node {
	if len(lines) == 0 {
		return core.Group{}
	}
	return core.Func(func(cx *core.Scope) core.Node {
		p := kit.PaletteOf(cx)
		rows := make([]core.Node, len(lines))
		for i, l := range lines {
			title, figures := l.Name, format.Bytes(l.Bytes)
			if title == "" {
				title, figures = engmsg.Render(lang, l.Title), locales.In(lang).PlanLine(l.Count, figures)
			}
			name := []core.Node{core.Text{Content: title}}
			if l.Detail != "" {
				name = append(name, core.Text{Content: l.Detail, Style: core.Style{FontSize: kit.FontSmall, LineHeightMultiple: 1.4, Color: p.TextMuted}})
			}
			if l.Command != "" {
				name = append(name, core.Text{Content: l.Command, Style: core.Style{FontFamily: monoFont, FontSize: kit.FontSection, Color: p.TextSecondary}})
			}
			rows[i] = core.View{TestID: testID + "-" + strconv.Itoa(i), Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, Gap: 16, Padding: core.Symmetric(3, 0)},
				Children: []core.Node{
					core.View{Style: core.Style{Gap: 2, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: name},
					core.Text{Content: figures,
						Style: core.Style{FlexShrink: core.NoShrink, Color: p.TextSecondary, FontVariant: core.FontTabularNums}},
				}}
		}
		return core.View{Role: core.RoleRegion, Label: title, TestID: testID, Style: core.Style{Gap: 6, Margin: core.Edges{Top: 14}, TextAlign: core.TextAlignLeft},
			Children: []core.Node{
				core.Text{Content: title, Style: core.Style{FontFamily: kit.FontSans(), FontWeight: kit.Semibold, FontSize: kit.FontSection,
					LetterSpacingEm: kit.LetterSpacingSection, Color: p.TextSection}},
				core.View{Style: core.Style{Padding: core.Symmetric(8, 14), CornerRadius: kit.RadiusCardIcon, Background: p.SurfaceList,
					BorderWidth: 1, BorderColor: p.BorderSubtle}, Children: rows},
			}}
	})
}
