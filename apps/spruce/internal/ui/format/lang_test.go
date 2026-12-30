package format

import (
	"testing"
	"time"
)

// TestSystemNamesInChinese: the Trash and the file manager are named as each system names them.
func TestSystemNamesInChinese(t *testing.T) {
	f := In("zh-Hans")
	for _, c := range []struct {
		windows            bool
		trash, fileManager string
	}{{false, "废纸篓", "访达"}, {true, "回收站", "资源管理器"}} {
		f.windows = c.windows
		if f.Trash() != c.trash || f.FileManager() != c.fileManager {
			t.Errorf("windows %v: %q and %q", c.windows, f.Trash(), f.FileManager())
		}
	}
}

func TestFormatInEnglish(t *testing.T) {
	f := In("en")
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.Local)
	for got, want := range map[string]string{
		f.Duration(0):                                        "Less than 1 sec",
		f.Duration(200 * time.Second):                        "3 min 20 sec",
		f.Duration(3900 * time.Second):                       "1 hr 5 min",
		f.Relative(now.Add(-10*time.Second), now):            "just now",
		f.Relative(now.Add(-time.Minute), now):               "1 minute ago",
		f.Relative(now.Add(-3*time.Hour), now):               "3 hours ago",
		f.Relative(now.Add(-25*time.Hour), now):              "yesterday",
		f.Relative(now.Add(-72*time.Hour), now):              "3 days ago",
		f.Relative(now.Add(-30*24*time.Hour), now):           "Oct 15",
		f.Relative(now.AddDate(-1, 0, 0), now):               "Nov 14, 2025",
		f.Clock(time.Date(2026, 1, 2, 9, 5, 0, 0, time.UTC)): "9:05 AM",
		f.List([]string{"a", "b", "c"}):                      "a, b, and c",
		Format{msgs: f.msgs, windows: true}.Trash():          "Recycle Bin",
		Format{msgs: f.msgs}.FileManager():                   "Finder",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestClockFollowsTheHourCycle(t *testing.T) {
	at := time.Date(2026, 1, 2, 21, 5, 0, 0, time.UTC)
	f := In("en")
	f.clock = "en-u-hc-h23"
	if got := f.Clock(at); got != "21:05" {
		t.Errorf("Clock on a 24-hour clock = %q", got)
	}
}
