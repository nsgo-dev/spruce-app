package shell

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	spruceapp "spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/store"
)

// dockPages are the pages the app's icon offers.
var dockPages = []nav.Route{nav.Space, nav.Uninstall, nav.History}

// dockMenu is the menu of the app's icon: 立即检查 (check), disabled while busy, and dockPages (open). Nothing in it cleans anything.
func dockMenu(busy bool, check func(), open func(nav.Route)) []desktop.MenuItem {
	items := []desktop.MenuItem{{Label: "立即检查", Disabled: busy, OnSelect: check}}
	for _, r := range dockPages {
		items = append(items, desktop.MenuItem{Label: r.Meta().Title, OnSelect: func() { open(r) }})
	}
	return items
}

// mountDockMenu keeps the menu of the Dock icon (macOS) and the Jump List (windows) current. Windows keeps the list while Spruce is not running and leaves disabled items out of it, so 立即检查 stays in it there and does nothing during a check or a clean.
func mountDockMenu(app *core.Scope, stores *store.Stores, w *windows, windows bool) {
	busy := core.NewMemo(app, func() bool {
		phase := stores.Overview.State().Phase
		return phase == spruceapp.OverviewChecking || phase == spruceapp.OverviewCleaning
	})
	check := func() {
		w.show(nav.Overview)
		if !core.Untracked(app, busy.Get) && !w.active() && !w.held() {
			stores.Overview.CheckNow(func(err error) {
				if err != nil {
					stores.Toasts.ShowLater(store.Toast{Text: err.Error(), Duration: 6 * time.Second})
				}
			})
		}
	}
	app.Effect(func() {
		desktop.SetDockMenu(app, dockMenu(busy.Get() && !windows, check, w.show))
	})
}
