package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
)

// resetGroup is the row of 恢复默认设置, whose button (resetRef) asks first through onReset.
func resetGroup(resetRef *core.Ref, onReset func()) core.Node {
	return group(nil, "section-reset",
		row{Label: locales.ResetLabel, Description: locales.ResetDescription, TestID: "reset-row",
			Control: []core.Node{inLanguage(func(cx *core.Scope) core.Node {
				return kit.Button{Text: locales.ResetButton(cx), Label: locales.ResetButtonLabel(cx), Variant: kit.ButtonGhost, Ref: resetRef, TestID: "reset", OnPress: onReset}
			})}},
	)
}
