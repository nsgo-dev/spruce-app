package cleanflow

import (
	"strings"

	"spruce/apps/spruce/internal/engine/advice"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/ui/cleanflow/locales"
	"spruce/apps/spruce/internal/ui/format"
)

// CategoryAction is what cleaning c does to its items.
func CategoryAction(c cleanup.Category) advice.Action {
	switch {
	case c.Command != "":
		return advice.ActionCommand
	case c.Deletion == cleanup.DeleteTrash:
		return advice.ActionTrash
	}
	return advice.ActionDelete
}

// ActionLabel is the button for the action of its selection, on 概览's cards and in the drill-down views' bars; it ends with an ellipsis exactly when the action asks first, which a move to the Trash does only where it cannot be undone (canUndo). partial adds the selection's size.
func ActionLabel(lang string, a advice.Action, canUndo, partial bool, bytes int64) string {
	m := locales.In(lang)
	var s string
	switch a {
	case advice.ActionDelete:
		s = m.ActDelete()
	case advice.ActionCommand:
		s = m.ActCommand()
	case advice.ActionMixed:
		s = m.ActMixed()
	default:
		s = m.ActTrash(format.In(lang).Trash())
		if !canUndo {
			s += "…"
		}
	}
	if partial {
		return m.ActPartial(s, format.Bytes(bytes))
	}
	return s
}

// Badge is the badge of an action.
type Badge struct {
	Text, Glyph string
	Warning     bool
}

// BadgeFor says whether the action can be undone, on 概览's cards and the drill-down views' categories; canUndo is whether moves to the Trash can be (macOS).
func BadgeFor(lang string, a advice.Action, canUndo bool) Badge {
	m := locales.In(lang)
	switch a {
	case advice.ActionDelete:
		// Not every deletion comes back (logs, crash reports, temporary files); what every one shares is that it cannot be undone.
		return Badge{Text: m.BadgeDelete(), Glyph: "alert"}
	case advice.ActionCommand:
		return Badge{Text: m.BadgeCommand(), Glyph: "alert", Warning: true}
	case advice.ActionMixed:
		return Badge{Text: m.BadgeMixed(), Glyph: "alert"}
	}
	if canUndo {
		return Badge{Text: m.BadgeUndo(), Glyph: "check"}
	}
	return Badge{Text: m.BadgeRecycle(), Glyph: "trash"}
}

// BarNotes are the lines beside a drill-down view's figures in lang: how the checked size splits when it goes more than one way, and how much of it the check left for the user to decide when what it recommends is checked too.
func BarNotes(lang string, categories []cleanup.Category, sel Selection) []string {
	m, plan := locales.In(lang), CleanPlan(categories, sel)
	var ways []string
	for _, g := range []struct {
		lines []PlanLine
		say   func(size string) string
	}{
		{plan.Permanent, m.BarPermanent}, {plan.Commands, m.BarCommands},
		{plan.Trash, func(size string) string { return m.BarTrash(size, format.In(lang).Trash()) }},
	} {
		var bytes int64
		for _, l := range g.lines {
			bytes += l.Bytes
		}
		if len(g.lines) > 0 {
			ways = append(ways, g.say(format.Bytes(bytes)))
		}
	}
	var out []string
	if len(ways) > 1 {
		out = []string{strings.Join(ways, " · ")}
	}
	all, extra := SelectedTotals(categories, sel), SelectedTotals(categories, without(sel, DefaultSelection(categories)))
	if extra.Bytes > 0 && extra.Count < all.Count {
		out = append(out, m.BarExtra(format.Bytes(extra.Bytes)))
	}
	return out
}
