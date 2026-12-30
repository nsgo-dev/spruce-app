package health

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
)

// translated shows what page returns, made again when the language or the clock the app shows changes, so page may write its texts as it builds. What has to outlive the change, the page's State and what the user chose, is made outside it.
func translated(page func(cx *core.Scope) core.Node) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		i18n.WithHourCycle(cx, i18n.Language(cx))
		return core.Func(page)
	})
}
