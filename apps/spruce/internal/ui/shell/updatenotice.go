package shell

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/updater"

	"spruce/apps/spruce/internal/ui/shell/locales"
	"spruce/apps/spruce/internal/ui/updates"
)

// updateLook is how often updateNotices considers a check, and updateAge how old the last one must be.
const (
	updateLook = time.Hour
	updateAge  = 24 * time.Hour
)

// updateNotices looks for a newer version while Spruce runs without its window, which NSGo's own schedule leaves out: it checks only while the app is active. It does so while automatic checks are on, and notifies of each version once, if Spruce may and the user has not skipped it; a failed check says nothing and the next hour tries again.
func updateNotices(cx *core.Scope, keepsRunning, away func() bool) {
	told, failed := "", false
	look := func() {
		st := updater.Status(cx)
		if !keepsRunning() || !away() || !updates.Supported(cx) || updates.Busy(cx) || !st.AutomaticChecks || !failed && cx.WallTime().Sub(st.LastCheck) < updateAge {
			return
		}
		updater.Find(cx, true, func(u updater.Update) {
			// NSGo counts a check that failed as the last one too.
			failed = u.Err != nil
			if failed || u.Version == "" || u.Version == updater.Status(cx).Skipped {
				return
			}
			cx.NotificationPermission(func(p core.NotificationPermission) {
				if p != core.NotificationsGranted || told == u.Version {
					return
				}
				told = u.Version
				msgs := locales.In(language(cx))
				_ = cx.ShowNotification(core.Notification{ID: noticeUpdate, Title: msgs.NoticeUpdateTitle(u.Version), Body: msgs.NoticeUpdate()}, nil)
			})
		})
	}
	var again func()
	again = func() {
		cx.Untrack(look)
		cx.AfterFunc(updateLook, again)
	}
	cx.AfterFunc(updateLook, again)
}

// offerUpdate brings the window forward and offers the newest version in NSGo's update window, with what changed, for the icon's menu and a pressed notification.
func offerUpdate(app *core.Scope, w *windows) {
	w.show("")
	updates.Check(app)
}
