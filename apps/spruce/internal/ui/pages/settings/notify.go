package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/pages/settings/locales"
	"spruce/apps/spruce/internal/ui/shared"
)

// notifyPermission is whether Spruce may send notifications, as the page last heard: read without asking as the page opens, and asked for only as the user turns on something that notifies.
type notifyPermission struct {
	cx     *core.Scope
	answer func(cx *core.Scope, ask bool, done func(core.NotificationPermission))
	state  *core.Signal[core.NotificationPermission]
}

// line says that the system lets no notification of Spruce through, with the way to its settings, while on reports that something would send one.
func (n *notifyPermission) line(on func() bool) core.Node {
	return inLanguage(func(cx *core.Scope) core.Node {
		return shared.NotifyBlocked{Text: locales.NotifyDenied(cx), When: func() bool { return on() && n.denied() }, Banner: true, TestID: "notify-denied"}
	})
}

// newNotifyPermission reads the permission through answer (the scope's own when nil) without asking.
func newNotifyPermission(cx *core.Scope, answer func(cx *core.Scope, ask bool, done func(core.NotificationPermission))) *notifyPermission {
	if answer == nil {
		answer = func(cx *core.Scope, ask bool, done func(core.NotificationPermission)) {
			if ask {
				cx.RequestNotificationPermission(done)
			} else {
				cx.NotificationPermission(done)
			}
		}
	}
	n := &notifyPermission{cx: cx, answer: answer, state: core.NewSignal(cx, core.NotificationsNotAsked)}
	n.read()
	return n
}

// read reads the permission again without asking.
func (n *notifyPermission) read() { n.answer(n.cx, false, n.state.Set) }

// ask asks the user to let Spruce send notifications; the system prompts only the first time.
func (n *notifyPermission) ask() { n.answer(n.cx, true, n.state.Set) }

// askOnce asks only when the user was never asked: turning on a rule wants the weekly summary to be able to show, but does not need it.
func (n *notifyPermission) askOnce() {
	if n.state.GetUntracked() == core.NotificationsNotAsked {
		n.ask()
	}
}

// denied reports whether the user turned notifications off for Spruce; reading it subscribes.
func (n *notifyPermission) denied() bool { return n.state.Get() == core.NotificationsDenied }
