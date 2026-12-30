// Package updates is how Spruce looks for a newer version, for 设置 → 关于, the menus and the notices: NSGo's updater where this copy updates itself, the download page in the browser anywhere else.
package updates

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/updater"

	"spruce/apps/spruce/internal/ui/links"
	"spruce/apps/spruce/internal/ui/shared/locales"
)

// checkLimit is how long NSGo gives one check before it answers with an error (its internal/platform/updates bounds every platform's at 30 seconds), so no check is under way after it.
const checkLimit = 30 * time.Second

// checks follows the check and the installation a user asked for. NSGo's updater.Check says neither when it starts nor when it ends, so a check counts as under way until the time of the last check moves, which every answer does, or checkLimit has passed. NSGo keeps that time in whole seconds, so only checkLimit ends one answered in the same second as the check before it.
type checks struct {
	app      *core.Scope
	checking *core.Signal[bool]
	// installFailed is set once the last Install failed, until the next Install or Check.
	installFailed *core.Signal[bool]
	// before is the time of the last check as this one started.
	before time.Time
	// stop stops the timer of checkLimit.
	stop func() bool
}

var key = core.NewKey[*checks]("spruce.updates", nil)

// Provide makes what Check, Checking and Busy keep in app, the app's own scope: a check outlives the page or the menu it was asked from, and a second one waits for it wherever it is asked.
func Provide(app *core.Scope) {
	c := &checks{app: app, checking: core.NewSignal(app, false), installFailed: core.NewSignal(app, false)}
	key.Provide(app, c)
	app.Effect(func() {
		if last := updater.Status(app).LastCheck; c.checking.GetUntracked() && !last.Equal(c.before) {
			c.stop()
			c.checking.Set(false)
		}
	})
}

// Supported reports whether this copy finds its updates itself: a released build that carries the update key. Those of any other copy are found on the download page.
func Supported(cx *core.Scope) bool {
	m := updater.CapabilityOf(cx).Managed
	return m == updater.ManagedSelf || m == updater.ManagedPage
}

// Checking reports whether a check the user asked for is under way; reading it subscribes.
func Checking(cx *core.Scope) bool { return key.Use(cx).checking.Get() }

// Busy reports whether Check would do nothing now, as an update is being looked for, downloaded or installed; reading it subscribes.
func Busy(cx *core.Scope) bool {
	phase := updater.Status(cx).Phase
	return Checking(cx) || phase == updater.PhaseDownloading || phase == updater.PhaseInstalling
}

// Check looks for a newer version now, whether or not automatic checks are on, and NSGo's alerts say what it found. A copy that cannot (see Supported) opens the download page instead. While Busy it does nothing, so a second click never brings a second alert.
func Check(cx *core.Scope) {
	c := key.Use(cx)
	c.installFailed.Set(false)
	// Under the app's scope: NSGo drops the offer of a new version once the scope that asked is gone, as a page's is when the user leaves it.
	c.app.Run(func() {
		if !Supported(c.app) {
			c.app.OpenURL(links.LatestRelease, func(opened bool) {
				if !opened {
					msgs := locales.In(core.Untracked(c.app, func() string { return i18n.Language(c.app) }))
					c.app.ShowAlert(core.AlertConfig{Title: msgs.BrowserFailed(), Message: links.LatestRelease,
						Actions: []core.AlertAction{{Label: msgs.AlertOK(), Role: core.AlertDefault}}, Cancelable: true}, func(int) {})
				}
			})
			return
		}
		if Busy(c.app) {
			return
		}
		c.before = updater.Status(c.app).LastCheck
		c.checking.Set(true)
		c.stop = c.app.AfterFunc(checkLimit, func() { c.checking.Set(false) })
		updater.Check(c.app)
	})
}

// Install restarts Spruce with the update that is ready. The page it was asked from may be gone by the time it fails, so InstallFailed keeps that.
func Install(cx *core.Scope) {
	c := key.Use(cx)
	c.installFailed.Set(false)
	c.app.Run(func() { updater.Install(c.app, func(err error) { c.installFailed.Set(err != nil) }) })
}

// InstallFailed reports whether the last Install failed; reading it subscribes.
func InstallFailed(cx *core.Scope) bool { return key.Use(cx).installFailed.Get() }

// ReleasePage is where the user can get version themselves, the newest release for "".
func ReleasePage(version string) string {
	if version == "" {
		return links.LatestRelease
	}
	return links.Release(version)
}

// Reset turns off the automatic checks and downloads, as a new installation has them (updates.automatic: false in nsgo.yaml). NSGo keeps both choices itself, outside settings.json.
func Reset(cx *core.Scope) {
	updater.SetAutomaticChecks(cx, false)
	updater.SetAutomaticDownloads(cx, false)
}
