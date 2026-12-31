package health

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
)

// Provide gives the page its Deps in cx, the app's own scope, which outlives every showing of the page: what the page keeps from one visit to the next is made here too.
func Provide(cx *core.Scope, d Deps) {
	DepsKey.Provide(cx, d)
	spanKey.Provide(cx, core.NewSignal(cx, defaultSpan))
	choicesKey.Provide(cx, newChoices(cx))
	connectionChoicesKey.Provide(cx, newConnectionChoices(cx))
	iconsKey.Provide(cx, newProgramIcons(cx))
	trafficKey.Provide(cx, newTrafficFeed(cx, d.Runner))
	kit.HardwareValuesKey.Provide(cx, core.NewSignalFunc[kit.HardwareValues](cx, nil, nil))
}
