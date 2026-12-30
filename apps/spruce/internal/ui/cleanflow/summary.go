package cleanflow

import (
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/ui/cleanflow/locales"
	"spruce/apps/spruce/internal/ui/format"
)

// Confirmation is the question asked before a clean.
type Confirmation struct {
	Message string
	// Danger is set when anything is deleted for good.
	Danger bool
}

// CleanConfirmation is the question asked before a clean in lang, a BCP 47 tag: how much goes, and whether it can be undone.
func CleanConfirmation(lang string, categories []cleanup.Category, sel Selection) Confirmation {
	t := SelectedTotals(categories, sel)
	permanent := 0
	for _, c := range categories {
		if c.Deletion != cleanup.DeletePermanent {
			continue
		}
		ids := sel[c.ID]
		for _, it := range c.Items {
			if _, ok := ids[it.ID]; ok {
				permanent++
			}
		}
	}
	m, bin, size := locales.In(lang), format.In(lang).Trash(), format.Bytes(t.Bytes)
	c := Confirmation{Danger: permanent > 0}
	switch permanent {
	case 0:
		c.Message = m.ConfirmTrash(t.Count, size, bin)
	case t.Count:
		c.Message = m.ConfirmPermanent(t.Count, size)
	default:
		c.Message = m.ConfirmMixed(t.Count, size, permanent, bin)
	}
	return c
}
