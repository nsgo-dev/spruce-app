package shell

import (
	"context"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/rules"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/shell/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// language is the language the app shows now, for a text made at once, such as a notification.
func language(cx *core.Scope) string {
	return core.Untracked(cx, func() string { return i18n.Language(cx) })
}

// NoticeText is the title and body of the system notification for n in lang, a BCP 47 tag: low space, with what 概览 can free when it found something, or the weekly summary of the automatic rules, which names the first two.
func NoticeText(lang string, n app.Notice) (title, body string) {
	msgs := locales.In(lang)
	if n.Kind == app.NoticeAutoSummary {
		title, trash := msgs.NoticeSummaryTitle(format.Bytes(n.Trashed)), format.In(lang).Trash()
		rule := func(i int) (name, size string) {
			if i >= len(n.Rules) {
				return "", ""
			}
			return ruleTitle(lang, n.Rules[i].Rule), format.Bytes(n.Rules[i].Bytes)
		}
		first, size := rule(0)
		second, size2 := rule(1)
		switch {
		case len(n.Rules) > 2:
			return title, msgs.NoticeSummaryMore(trash, first, size, second, size2)
		case len(n.Rules) == 2:
			return title, msgs.NoticeSummaryTwo(trash, first, size, second, size2)
		}
		return title, msgs.NoticeSummaryOne(trash, first, size)
	}
	if n.Recommended > 0 {
		return msgs.NoticeLowTitle(), msgs.NoticeLowFound(engmsg.Named(lang, n.VolumeLabel, n.Volume), format.Bytes(n.Free), format.Bytes(n.Recommended))
	}
	return msgs.NoticeLowTitle(), msgs.NoticeLow(engmsg.Named(lang, n.VolumeLabel, n.Volume), format.Bytes(n.Free))
}

// CheckNoticeText is the title and body of the notification at the end of a check the menu bar icon started while the window was out of sight: why it did not finish (failed, "" when it did), else what it found to free (headline), or that there is nothing to clean. It is in lang, a BCP 47 tag, as failed is.
func CheckNoticeText(lang, failed string, headline int64) (title, body string) {
	msgs := locales.In(lang)
	switch {
	case failed != "":
		return msgs.NoticeCheckFailed(), failed
	case headline > 0:
		return msgs.NoticeCheckDone(), msgs.NoticeCheckFound(format.Bytes(headline))
	}
	return msgs.NoticeCheckDone(), msgs.NoticeCheckNothing()
}

// trayCheck returns what the menu bar icon's 立即检查 runs: a foreground check, which, started while the window is out of sight (away), ends with a notification (CheckNoticeText) unless the window came back meanwhile and shows how it went itself; a refused check says why at once. It asks for the permission as the user starts it, the moment the system's prompt makes sense; without it nothing shows.
func trayCheck(cx *core.Scope, o *store.Overview, away func() bool) func() {
	// watching is set from a check started while away until it ends; seen once it ran (the phase went to checking), or its result came (checkedAt moved on).
	var watching, seen bool
	var checkedAt time.Time
	notify := func(failed string, headline int64) {
		title, body := CheckNoticeText(language(cx), failed, headline)
		_ = cx.ShowNotification(core.Notification{ID: noticeCheck, Title: title, Body: body}, nil)
	}
	cx.Effect(func() {
		st := o.State()
		if !watching {
			return
		}
		if st.Phase == app.OverviewChecking || st.Result != nil && !st.Result.CheckedAt.Equal(checkedAt) {
			seen = true
		}
		if st.Phase == app.OverviewChecking || !seen {
			return
		}
		watching = false
		var headline int64
		if st.Result != nil {
			headline = st.Result.Headline
		}
		cx.Untrack(func() {
			if away() {
				notify(engmsg.For(cx, st.Error), headline)
			}
		})
	})
	return func() {
		watching, seen = false, false
		if away() {
			st := core.Untracked(cx, o.State)
			watching, checkedAt = true, time.Time{}
			if st.Result != nil {
				checkedAt = st.Result.CheckedAt
			}
			cx.RequestNotificationPermission(func(core.NotificationPermission) {})
		}
		o.CheckNow(func(err error) {
			if err != nil && watching {
				watching = false
				if away() {
					notify(store.ErrorText(language(cx), err), 0)
				}
			}
		})
	}
}

// ruleTitle is the label in lang of the automatic rule id, as 设置 → 自动清理 shows it.
func ruleTitle(lang string, id rules.ID) string {
	if s, ok := rules.Lookup(id); ok {
		return engmsg.Render(lang, s.Title)
	}
	return string(id)
}

// postNotices posts the controller's notifications until ctx ends. Only when the user already let Spruce show notifications: background work never asks, so a notification without the permission is dropped. One of an ID replaces the one before.
func postNotices(cx *core.Scope, ctx context.Context, o *store.Overview) {
	ch, stop := o.Notices()
	if ch == nil {
		stop()
		return
	}
	async.Subscribe(cx, ctx, ch, stop, func(n app.Notice) {
		cx.NotificationPermission(func(p core.NotificationPermission) {
			if p == core.NotificationsGranted {
				title, body := NoticeText(language(cx), n)
				_ = cx.ShowNotification(core.Notification{ID: n.ID, Title: title, Body: body}, nil)
			}
		})
	})
}
