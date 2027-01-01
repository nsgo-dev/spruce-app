// Package testlang starts the headless tests' apps in Simplified Chinese, which their expectations are written in, whatever the machine's language.
package testlang

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Start is nsgotest.Start in Simplified Chinese; opts may set another locale.
func Start(t testing.TB, root func(cx *core.Scope) core.Node, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	return nsgotest.Start(t, root, append([]nsgotest.Option{nsgotest.Locale("zh-Hans")}, opts...)...)
}

// StartApp is nsgotest.StartApp in Simplified Chinese; opts may set another locale.
func StartApp(t testing.TB, app func(app *core.Scope), opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	return nsgotest.StartApp(t, app, append([]nsgotest.Option{nsgotest.Locale("zh-Hans")}, opts...)...)
}

// UpdateWindow waits for the window in which NSGo's updater says what a check found.
func UpdateWindow(t testing.TB, a *nsgotest.App) *nsgotest.Surface {
	t.Helper()
	const window = "id:updater.window"
	a.WaitUntil(5*time.Second, func() bool {
		return slices.ContainsFunc(a.Surfaces(), func(s *nsgotest.Surface) bool { return s.Exists(window) })
	})
	return a.Surface(window)
}
