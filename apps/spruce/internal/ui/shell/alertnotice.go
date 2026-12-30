package shell

import (
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/ui/store"
)

// AlertNoticeText is the title and body of the notification about a process that has kept the CPU busy.
func AlertNoticeText(a health.Alert) (title, body string) {
	return a.Name + " 占用 CPU 过高", fmt.Sprintf("已经持续占用 %d%% CPU 有 %d 分钟，点按查看。", int(math.Round(a.CPUPercent)), max(1, int64(a.Duration/time.Minute)))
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
			title, body := AlertNoticeText(a)
			cx.NotificationPermission(func(p core.NotificationPermission) {
				if p != core.NotificationsGranted {
					delete(told, a.Name)
					return
				}
				_ = cx.ShowNotification(core.Notification{ID: noticeHighCPU + a.Name, Title: title, Body: body}, nil)
			})
		}
	})
}
