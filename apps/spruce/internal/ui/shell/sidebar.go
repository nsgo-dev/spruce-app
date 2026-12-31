package shell

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health"
	"spruce/apps/spruce/internal/ui/store"
)

// Sidebar is the app's sidebar: one entry per page in its group, the current one lit, the footer's two as bare glyphs. While an overlay or a dialog is open it fades to blockedOpacity, its entries disabled, and goes out of reach of assistive technology, so it does not look live while it takes no clicks.
type Sidebar struct {
	Nav   *nav.Navigator
	Block *store.Block
}

func (s Sidebar) Render(cx *core.Scope) core.Node {
	health.WatchSidebar(cx)
	return kit.Navigation{Nav: s.Nav, Blocked: s.Block.Blocked, Notice: updateProgress(s)}
}
