package health

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
)

func Page(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	return kit.Page{Header: kit.PageHeader{Route: nav.Health}, ScrollKey: nav.Health, TestID: "health-page", Children: []core.Node{
		watchErrorBanner(s), dashboardGrid(cx, s, newCards(cx, s)),
		processTable{Title: "CPU 占用最高", Sorted: byCPU, TestID: "top-cpu", Latest: s.Latest},
		processTable{Title: "内存占用最高", Sorted: byMemory, TestID: "top-memory", Latest: s.Latest},
	}}
}
func cpuAlert() core.Node               { return core.Group{} }
func energyAlert(*core.Scope) core.Node { return core.Group{} }
