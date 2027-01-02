package shell

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/i18n"

	spruceapp "spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/rules"
	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/store"
	"spruce/apps/spruce/internal/ui/updates"
)

// trayIcon keeps the Spruce icon in the menu bar or, on Windows, in the notification area mounted according to Tray.App settings: its tooltip follows the free space and says when a check runs, its icon and title follow Tray.App.Style and low-space state, and its menu (TrayMenu) is made each time it opens; its 立即检查 tells how the check ended while the window is hidden (trayCheck). On Windows a click opens the window, the menu is the secondary click's, and there is no title. shown holds the icon while there is one; without the icons (tests) or a platform that has none there is none.
func trayIcon(app *core.Scope, d Deps, stores *store.Stores, w *windows, windows bool, shown *core.Signal[*desktop.Tray], dashboard *desktop.Window) {
	if len(d.TrayIcon) == 0 {
		return
	}
	check := trayCheck(app, stores.Overview, w.away)
	menu := func() []desktop.MenuItem {
		st := core.Untracked(app, stores.Overview.State)
		s := TrayState{Disk: st.Disk, Checking: st.Phase == spruceapp.OverviewChecking, HasResult: st.Result != nil,
			Cleaning: w.active(),
			RulesOn:  len(rules.Enabled(core.Untracked(app, stores.Settings.Value).Automation)),
			Open:     func() { w.show("") },
			Overview: func() { w.show(nav.Overview) },
			Check:    check,
			Auto:     w.automation,
			Quit:     w.quit,
			Update:   func() { offerUpdate(app, w) },
		}
		if !core.Untracked(app, func() bool { return updates.Busy(app) }) {
			s.NewVersion = core.Untracked(app, func() string { return updates.Available(app) })
		}
		if st.Result != nil {
			s.Headline = st.Result.Headline
		}
		return TrayMenu(language(app), s)
	}

	var (
		tray    *desktop.Tray
		layout  enginesettings.TraySettings
		tip     string
		iconKey string
		title   string
	)
	low := core.NewSignal(app, false)

	sync := func(lang string, cfg enginesettings.TrayItemSettings, st spruceapp.OverviewState) {
		if !cfg.Enabled {
			if tray != nil {
				tray.Remove()
				tray = nil
				shown.Set(nil)
			}
			return
		}
		wantTip := trayTooltip(lang, st.Disk, st.Phase == spruceapp.OverviewChecking)
		if windows {
			low.Set(st.Disk != nil && st.Disk.Low)
			switch {
			case tray == nil:
				tray = desktop.NewTray(app, desktop.TrayOptions{View: trayGlyph(d, low.Get), Tooltip: wantTip, OnClick: func() { w.show("") }, Menu: menu})
				shown.Set(tray)
			case wantTip != tip:
				tray.SetTooltip(wantTip)
			}
			tip = wantTip
			return
		}
		wantIconKey, wantIcon, wantTitle := trayAppPresentation(lang, cfg.Style, st.Disk, d.TrayIcon, d.TrayAlertIcon)
		if tray == nil {
			tray = desktop.NewTray(app, desktop.TrayOptions{
				Icon:     wantIcon,
				Template: true,
				Title:    wantTitle,
				Tooltip:  wantTip,
				Menu:     menu, Panel: dashboard,
			})
			if tray == nil {
				return
			}
			shown.Set(tray)
			tip, iconKey, title = wantTip, wantIconKey, wantTitle
			return
		}
		// Each call makes a new NSImage, so only a change is sent.
		if wantTip != tip {
			tip = wantTip
			tray.SetTooltip(wantTip)
		}
		if wantIconKey != iconKey {
			iconKey = wantIconKey
			tray.SetIcon(wantIcon, true)
		}
		if wantTitle != title {
			title = wantTitle
			tray.SetTitle(wantTitle)
		}
	}

	app.Effect(func() {
		if !stores.Settings.Loaded() {
			return
		}
		cfg := stores.Settings.Value().Tray
		st, lang := stores.Overview.State(), i18n.Language(app)
		app.Untrack(func() {
			if !windows && layout != cfg && tray != nil {
				if dashboard != nil && dashboard.Visible() {
					dashboard.Hide()
				}
				tray.Remove()
				tray = nil
				shown.Set(nil)
			}
			layout = cfg
			sync(lang, cfg.App, st)
		})
	})

	app.Cleanup(func() {
		if tray != nil {
			tray.Remove()
			tray = nil
		}
	})
}

// trayGlyph draws the icon in the notification area: the template PNG, which is black, in the color that shows on the taskbar, whose appearance cx.Dark reports inside a tray's view.
func trayGlyph(d Deps, low func() bool) func(cx *core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		return core.Image{ElementsHidden: true, ResizeMode: core.Contain,
			SourceFunc: func() core.ImageSource {
				if low() && len(d.TrayAlertIcon) > 0 {
					return core.ImageSource{Data: d.TrayAlertIcon}
				}
				return core.ImageSource{Data: d.TrayIcon}
			},
			StyleFunc: func() core.Style {
				tint := core.RGB(0x000000)
				if cx.Dark() {
					tint = core.RGB(0xffffff)
				}
				return core.Style{Width: core.Pct(100), Height: core.Pct(100), TintColor: tint}
			}}
	}
}
