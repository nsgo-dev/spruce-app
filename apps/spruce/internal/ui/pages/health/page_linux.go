package health

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

func Page(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	return translated(func(cx *core.Scope) core.Node { return healthPage(cx, s) })
}

func healthPage(cx *core.Scope, s *State) core.Node {
	m := locales.For(cx)
	return kit.Page{Header: kit.PageHeader{Route: nav.Health}, ScrollKey: nav.Health, TestID: "health-page", Children: []core.Node{
		watchErrorBanner(s), dashboardGrid(cx, s, newCards(cx, s)),
		processTable{Title: m.TopCPU(), Sorted: byCPU, TestID: "top-cpu", Latest: s.Latest},
		processTable{Title: m.TopMemory(), Sorted: byMemory, TestID: "top-memory", Latest: s.Latest},
	}}
}
func cpuAlert() core.Node               { return core.Group{} }
func energyAlert(*core.Scope) core.Node { return core.Group{} }
