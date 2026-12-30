package shell

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/i18n"

	spruceapp "spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/shell/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// dockPages are the pages the app's icon offers.
var dockPages = []nav.Route{nav.Space, nav.Uninstall, nav.History}

// dockMenu is the menu of the app's icon in lang, a BCP 47 tag: 立即检查 (check), disabled while busy, and dockPages (open). Nothing in it cleans anything.
func dockMenu(lang string, busy bool, check func(), open func(nav.Route)) []desktop.MenuItem {
	items := []desktop.MenuItem{{Label: locales.In(lang).CheckNow(), Disabled: busy, OnSelect: check}}
	for _, r := range dockPages {
		items = append(items, desktop.MenuItem{Label: r.TitleIn(lang), OnSelect: func() { open(r) }})
	}
	return items
}

// mountDockMenu keeps the menu of the Dock icon (macOS) and the Jump List (windows) current, also as the language changes, since Windows runs a task by its label. Windows keeps the list while Spruce is not running and leaves disabled items out of it, so 立即检查 stays in it there and does nothing during a check or a clean.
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
					stores.Toasts.ShowLater(store.ErrorToast(err))
				}
			})
		}
	}
	app.Effect(func() {
		desktop.SetDockMenu(app, dockMenu(i18n.Language(app), busy.Get() && !windows, check, w.show))
	})
}
