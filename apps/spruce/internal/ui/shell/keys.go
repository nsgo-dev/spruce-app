package shell

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/store"
)

// windowsKeys binds the keys Windows users know from Explorer and the browsers beside the menu's own, under the same conditions as its items: F5 checks again, Alt+Left goes back from a drill-down view.
func windowsKeys(cx *core.Scope, n *nav.Navigator, block *store.Block) {
	if core.Untracked(cx, cx.Env().OS) != core.OSWindows {
		return
	}
	cx.OnKey("f5", func() {
		if !block.Blocked() && n.CanRefresh() {
			n.Commands().Refresh()
		}
	})
	cx.OnKey("alt+left", func() {
		if !block.Blocked() {
			n.Back()
		}
	})
}
