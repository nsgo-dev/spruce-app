package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/shared"
)

// notifyDeniedText is the text under a setting that sends notifications while the system does not let Spruce send them.
const notifyDeniedText = "通知没有开启，可以在系统设置里允许 Spruce 发送通知"

// notifyPermission is whether Spruce may send notifications, as the page last heard: read without asking as the page opens, and asked for only as the user turns on something that notifies.
type notifyPermission struct {
	cx     *core.Scope
	answer func(cx *core.Scope, ask bool, done func(core.NotificationPermission))
	state  *core.Signal[core.NotificationPermission]
}

// line is notifyDeniedText with 打开通知设置 under a setting that sends notifications, while on reports it on and the system lets none through.
func (n *notifyPermission) line(on func() bool) core.Node {
	return shared.NotifyBlocked{Text: notifyDeniedText, When: func() bool { return on() && n.denied() }, TestID: "notify-denied"}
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
