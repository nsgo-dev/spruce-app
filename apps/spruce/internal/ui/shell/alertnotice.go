package shell

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/ui/shell/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// AlertNoticeText is the title and body of the notification about a process that has kept the CPU busy, in lang, a BCP 47 tag.
func AlertNoticeText(lang string, a health.Alert) (title, body string) {
	msgs := locales.In(lang)
	return msgs.NoticeCPUTitle(a.Name), msgs.NoticeCPU(int(math.Round(a.CPUPercent)), max(1, int(a.Duration/time.Minute)))
}

// alertNotices notifies of each process that begins to alert while the window is out of sight (away), once per name while Spruce runs: the window shows the others itself, and one the user ignored is not in the list. It never asks for the permission.
func alertNotices(cx *core.Scope, alerts *store.Alerts, away func() bool) {
	// alerting are the names in the latest list; told those a notification was posted for.
	var alerting map[string]bool
	told := map[string]bool{}
	cx.Effect(func() {
		list := alerts.List()
		now := make(map[string]bool, len(list))
		for _, a := range list {
			now[a.Name] = true
		}
		before := alerting
		alerting = now
		if !core.Untracked(cx, away) {
			return
		}
		for _, a := range list {
			if before[a.Name] || told[a.Name] {
				continue
			}
			told[a.Name] = true
			cx.NotificationPermission(func(p core.NotificationPermission) {
				if p != core.NotificationsGranted {
					delete(told, a.Name)
					return
				}
				title, body := AlertNoticeText(language(cx), a)
				_ = cx.ShowNotification(core.Notification{ID: noticeHighCPU + a.Name, Title: title, Body: body}, nil)
			})
		}
	})
}
