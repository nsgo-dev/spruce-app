package format

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/locales"
)

// Format writes times, durations and the system's names in one language. Sizes and paths read the same in all of them (Bytes, TruncateMiddle).
type Format struct {
	lang string
	// clock is lang with the hour cycle the user set, for times of day.
	clock string
	msgs  locales.Messages
	// windows is whether names follow Windows rather than macOS.
	windows bool
}

// For is Format in the language the app shows under cx, with the user's 12- or 24-hour clock; a binding that reads it follows both.
func For(cx *core.Scope) Format {
	lang := i18n.Language(cx)
	return Format{lang: lang, clock: i18n.WithHourCycle(cx, lang), msgs: locales.For(cx), windows: windows}
}

// In is Format in lang, a BCP 47 tag, with that language's own clock, for text made outside a scope.
func In(lang string) Format {
	return Format{lang: lang, clock: lang, msgs: locales.In(lang), windows: windows}
}

// Trash is what the system calls the folder deleted files go to.
func (f Format) Trash() string {
	if f.windows {
		return f.msgs.TrashWindows()
	}
	return f.msgs.TrashMac()
}

// FileManager is what the system calls its file manager.
func (f Format) FileManager() string {
	if f.windows {
		return f.msgs.FileManagerWindows()
	}
	return f.msgs.FileManagerMac()
}

// Duration writes d to the second, from 10 minutes to the minute: "Less than 1 sec", "12 sec", "3 min 20 sec", "12 min", "1 hr 5 min".
func (f Format) Duration(d time.Duration) string {
	seconds := int(max(d, 0) / time.Second)
	minutes, hours := seconds/60, seconds/3600
	switch {
	case seconds < 1:
		return f.msgs.DurationUnderASecond()
	case minutes < 1:
		return f.msgs.DurationSeconds(seconds)
	case hours < 1 && (minutes >= 10 || seconds%60 == 0):
		return f.msgs.DurationMinutes(minutes)
	case hours < 1:
		return f.msgs.DurationMinutesSeconds(minutes, seconds%60)
	case minutes%60 == 0:
		return f.msgs.DurationHours(hours)
	}
	return f.msgs.DurationHoursMinutes(hours, minutes%60)
}

// Relative writes t as seen at now: "just now", "5 minutes ago", "3 hours ago", "yesterday", "3 days ago", and from a week on, or for a time to come, its date (MonthDay). The zero time gives "". Days count calendar days in t's location.
func (f Format) Relative(t, now time.Time) string {
	if t.IsZero() || t.Year() <= 1 {
		return ""
	}
	ago := func(n int, unit i18n.RelativeUnit) string {
		return i18n.FormatRelativeTime(f.lang, -float64(n), unit, i18n.RelativeOptions{Named: true})
	}
	switch diff := now.Sub(t); {
	case diff < 0:
		return f.MonthDay(t, now)
	case diff < time.Minute:
		return f.msgs.JustNow()
	case diff < time.Hour:
		return ago(int(diff/time.Minute), i18n.Minutes)
	case diff < 24*time.Hour:
		return ago(int(diff/time.Hour), i18n.Hours)
	}
	now = now.In(t.Location())
	day := func(x time.Time) time.Time { return time.Date(x.Year(), x.Month(), x.Day(), 0, 0, 0, 0, x.Location()) }
	if days := max(int(math.Round(day(now).Sub(day(t)).Hours()/24)), 1); days < 7 {
		return ago(days, i18n.Days)
	}
	return f.MonthDay(t, now)
}

// MonthDay writes t's date, with the year when it is not now's: "Nov 2", "Nov 2, 2025".
func (f Format) MonthDay(t, now time.Time) string {
	skeleton := "yMMMd"
	if t.Year() == now.In(t.Location()).Year() {
		skeleton = "MMMd"
	}
	return i18n.FormatDate(f.lang, t, i18n.DateOptions{Skeleton: skeleton})
}

// Clock writes t's time of day on the user's clock: "9:05 AM", "09:05".
func (f Format) Clock(t time.Time) string {
	return i18n.FormatDate(f.clock, t, i18n.DateOptions{Time: i18n.ShortStyle})
}

// List joins items as a sentence lists them: "a, b, and c".
func (f Format) List(items []string) string {
	return i18n.FormatList(f.lang, items, i18n.Conjunction, i18n.LongWidth)
}
