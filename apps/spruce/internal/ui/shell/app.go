// Package shell is the app around the pages: the app function nsgo.Run runs (App), which makes the stores, starts the background work, sets the menus (menu.go, dockmenu.go), keeps the window's frame (frame.go), answers requests to quit (quit.go), says what went wrong before this start (startupnotices.go), keeps Spruce in the menu bar or the notification area (trayicon.go, tray.go) with its window hidden rather than closed (window.go); the system notifications (notices.go); and the root view with the sidebar and the page area.
package shell

import (
	"cmp"
	"context"
	"log/slog"
	"runtime"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/i18n"

	spruceapp "spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/health"
	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/menubar"
	"spruce/apps/spruce/internal/ui/nav"
	shellmsg "spruce/apps/spruce/internal/ui/shell/locales"
	"spruce/apps/spruce/internal/ui/store"
	"spruce/apps/spruce/locales"
)

// App returns the app function: it runs once, in the app's own scope, which lives until the app quits. Besides the stores and the background work it keeps the navigator, the icon in the menu bar or the notification area, the notifications and the main window, which it opens at once unless the system started Spruce at login and it goes on running without one (AppSettings.KeepsRunning).
func App(d Deps) func(app *core.Scope) {
	return func(app *core.Scope) {
		log := d.Log
		if log == nil {
			log = slog.New(slog.DiscardHandler)
		}
		ctx, cancel := context.WithCancel(context.Background())
		stores := store.New(app, ctx, d.Stores)
		store.Key.Provide(app, stores)
		kit.BlockerKey.Provide(app, stores.Block)
		kit.ToastShownKey.Provide(app, func() bool { return stores.Toasts.Current() != nil })
		// The navigator lives with the app, not the window: the tray, the notifications and a window opened again all go through it.
		navigator := nav.NewNavigator(app, cmp.Or(d.Start, nav.Start))
		nav.Key.Provide(app, navigator)
		// What the pages keep beyond one showing may read the stores and the navigator.
		providePages(app, d)
		for _, work := range d.Background {
			go work(ctx)
		}

		app.OnQuit(func(context.Context) { cancel() })
		frame := keepFrame(app, d.DataDir, log)

		set := d.SetMainView
		if set == nil {
			set = func(cx *core.Scope, view func(cx *core.Scope) core.Node) { cx.SetMainView(view) }
		}
		host := d.host
		if host == nil {
			host = &desktopHost{app: app, set: set}
		}
		// busy reports a clean, an uninstall, a deletion or a maintenance run of this process.
		busy := func() bool {
			return core.Untracked(app, stores.Overview.State).Phase == spruceapp.OverviewCleaning || d.Activity != nil && d.Activity.Cleaning()
		}
		goos := cmp.Or(d.GOOS, runtime.GOOS)
		tray := core.NewSignal[*desktop.Tray](app, nil)
		// keepsRunning reports whether Spruce goes on without its window; reading it subscribes. On Windows the icon has to be there as well, as nothing else brings the window back.
		keepsRunning := func() bool {
			return stores.Settings.Loaded() && stores.Settings.Value().KeepsRunning(goos) && (goos != "windows" || tray.Get().Visible())
		}
		hasIcon := func() bool { return stores.Settings.Value().HasTrayIcon(goos) }
		notices := newStartupNotices(app, d, stores, navigator, log)
		w := &windows{host: host, nav: navigator, keepsRunning: func() bool { return core.Untracked(app, keepsRunning) }, hasIcon: func() bool { return core.Untracked(app, hasIcon) },
			blocked: func() bool { return core.Untracked(app, stores.Block.Blocked) }, busy: busy, alerts: func() []health.Alert { return core.Untracked(app, stores.Alerts.List) }}
		w.view = func(cx *core.Scope) core.Node { return Root(cx, stores.Block, frame, w.gate, notices) }
		mountQuit(app, d, w)
		mountMenu(app, stores, w)
		mountDockMenu(app, stores, w, goos == "windows")

		// Follow the appearance (system, light or dark) and the language the user chose, applying the stored ones immediately to avoid a flash at launch.
		if d.Stores.Settings != nil {
			general := d.Stores.Settings.Get().General
			app.SetAppearance(toAppearance(general.Appearance))
			app.SetLocale(toLocale(general.Language))
		}
		app.Effect(func() {
			if stores.Settings.Loaded() {
				app.SetAppearance(toAppearance(stores.Settings.Value().General.Appearance))
				app.SetLocale(toLocale(stores.Settings.Value().General.Language))
			}
		})

		if d.ShowsLanguage != nil {
			app.Effect(func() { d.ShowsLanguage(i18n.Language(app)) })
		}

		// Closing the window ends the app unless it goes on running.
		app.Effect(func() {
			mode := desktop.ShutdownOnMainWindowClose
			if keepsRunning() {
				mode = desktop.ShutdownOnExplicit
			}
			desktop.SetShutdownMode(app, mode)
		})
		// An indicator hidden from its own menu may have been the last icon while the window is out of sight: the Dock icon comes back, or nothing would.
		app.Effect(func() {
			if goos == "darwin" && stores.Settings.Loaded() && !hasIcon() && core.Untracked(app, w.away) {
				host.SetDockVisible(true)
			}
		})
		desktop.OnReopen(app, func() { w.show("") })
		app.OnNotificationPress(func(id string) {
			if id == noticeUpdate {
				offerUpdate(app, w)
				return
			}
			st := core.Untracked(app, stores.Overview.State)
			w.pressed(id, st.Result != nil && st.Result.Headline > 0)
		})
		postNotices(app, ctx, stores.Overview)
		taskProgress(app, stores.Overview)
		alertNotices(app, stores.Alerts, w.away)
		updateNotices(app, keepsRunning, w.away)
		var dashboard *desktop.Window
		if goos == "darwin" {
			if len(d.TrayIcon) > 0 && d.Health.Sysinfo != nil {
				dashboard = menubar.Mount(app, menubar.Config{
					Sysinfo: d.Health.Sysinfo, Runner: d.Health.Runner, Icon: d.Health.Icon,
					Settings:   stores.Settings,
					OpenHealth: func() { w.show(nav.Health) },
					OpenProcess: func(p sysinfo.ProcessUsage) {
						w.show("")
						if !w.held() {
							w.nav.GoProcess(p)
						}
					},
					OpenKind: func(k menubar.Kind) {
						switch k {
						case menubar.KindCPU:
							w.show(nav.CPU)
						case menubar.KindMemory:
							w.show(nav.Memory)
						case menubar.KindNetwork:
							w.show(nav.Network)
						case menubar.KindGPU:
							w.show(nav.GPU)
						case menubar.KindProcesses:
							w.show("")
							if !w.held() {
								w.nav.GoApp("", "")
							}
						case menubar.KindConnections:
							w.show("")
							if !w.held() {
								w.nav.GoConnections()
							}
						case menubar.KindOverview:
							w.show(nav.Overview)
						case menubar.KindBattery, menubar.KindTemperature:
							w.show(nav.Energy)
						case menubar.KindDisk:
							w.show(nav.Disk)
						default:
							w.show(nav.Health)
						}
					},
					MainPreview: func(style string) ([]byte, string) {
						_, img, title := trayAppPresentation(language(app), style, stores.Overview.State().Disk, d.TrayIcon, d.TrayAlertIcon)
						return img, title
					},
					Summary: func() string {
						state := stores.Overview.State()
						if state.Phase == spruceapp.OverviewChecking {
							return shellmsg.For(app).TrayChecking()
						}
						if state.Result != nil && state.Result.Headline > 0 {
							return shellmsg.For(app).SummaryFree(format.Bytes(state.Result.Headline))
						}
						return nav.Overview.Title(app)
					},
					OpenSettings: w.traySettings,
					Quit:         w.quit,
				})
			}
		}
		trayIcon(app, d, stores, w, goos == "windows", tray, dashboard)

		if d.Instance != nil {
			go func() {
				err := d.Instance.Serve(ctx, func() { app.Post(func() { w.show("") }) })
				if err != nil {
					log.Warn("single instance: a later copy cannot bring this one to the front", "err", err)
				}
			}()
		}
		openAtLaunch(app, d.LaunchedAtLogin, func() bool {
			return d.Stores.Settings.Get().KeepsRunning(goos)
		}, w)
	}
}

// toLocale is the locale to run in for a stored language: the system's for one this build does not ship.
func toLocale(lang string) string {
	if slices.Contains(locales.Catalog.Languages(), lang) {
		return lang
	}
	return ""
}

// toAppearance maps a stored appearance setting to NSGo's Appearance.
func toAppearance(v string) core.Appearance {
	switch v {
	case enginesettings.AppearanceLight:
		return core.AppearanceLight
	case enginesettings.AppearanceDark:
		return core.AppearanceDark
	default:
		return core.AppearanceSystem
	}
}

// launchWait is how long the app waits to learn whether the system started it at login, asking every launchPoll.
const (
	launchWait = time.Second
	launchPoll = 50 * time.Millisecond
)

// openAtLaunch opens the main window as the app starts, unless the system started it at login (launched) and staysQuiet reports that it goes on running without one: then only its icon shows, which opens the window. While the launch is unknown it waits up to launchWait; still unknown, the window opens, as it always did. A nil launched counts as a launch the user made. staysQuiet reads the stored settings, as main does for nsgo.HideDock: the store's copy arrives later.
func openAtLaunch(app *core.Scope, launched func() (atLogin, known bool), staysQuiet func() bool, w *windows) {
	if launched == nil {
		launched = func() (bool, bool) { return false, true }
	}
	var waited time.Duration
	var try func()
	try = func() {
		atLogin, known := launched()
		switch {
		case known && atLogin && staysQuiet():
		case known || waited >= launchWait:
			w.show("")
		default:
			waited += launchPoll
			app.AfterFunc(launchPoll, try)
		}
	}
	try()
}
