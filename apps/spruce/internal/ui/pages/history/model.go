package history

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"spruce/apps/spruce/internal/app"
	enginehist "spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/rules"
	"spruce/apps/spruce/internal/engine/taskresult"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit/tone"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/history/locales"
)

// Limit is how many runs the page asks for: everything the store keeps.
const Limit = enginehist.MaxRuns

// KindOrder lists the kinds in the order the filter chips show them: the sidebar's, 自动清理 after 清理建议 and 放回原处 last.
var KindOrder = []enginehist.Kind{
	enginehist.KindSmartScan,
	enginehist.KindAuto,
	enginehist.KindSystemJunk,
	enginehist.KindDevJunk,
	enginehist.KindInstallers,
	enginehist.KindUninstall,
	enginehist.KindSpace,
	enginehist.KindMaintenance,
	enginehist.KindRestore,
}

var kindRoutes = map[enginehist.Kind]nav.Route{
	enginehist.KindMaintenance: nav.Maintenance,
	enginehist.KindSystemJunk:  nav.SystemJunk,
	enginehist.KindDevJunk:     nav.DevJunk,
	enginehist.KindInstallers:  nav.Installers,
	enginehist.KindUninstall:   nav.Uninstall,
	enginehist.KindSpace:       nav.Space,
	enginehist.KindSmartScan:   nav.Overview,
}

// kindMetas are the looks of the kinds that belong to no page of their own: the automatic rules and 放回原处.
var kindMetas = map[enginehist.Kind]nav.Meta{
	enginehist.KindAuto:    {Tone: tone.Green, Glyph: "check"},
	enginehist.KindRestore: {Tone: tone.Slate, Glyph: "undo"},
}

// KindMeta is the look of the page a run's kind belongs to, its tile's tone and glyph; KindTitle is its title. A kind this build does not know, written by a newer version, shows as the history page's own.
func KindMeta(k enginehist.Kind) nav.Meta {
	if m, ok := kindMetas[k]; ok {
		return m
	}
	if r, ok := kindRoutes[k]; ok {
		return r.Meta()
	}
	return nav.History.Meta()
}

// KindTitle is the title of the page a run's kind belongs to, in lang and its messages m; 概览's cleans are titled 清理建议, as the page itself is 概览, and a kind this build does not know 其他操作.
func KindTitle(m locales.Messages, lang string, k enginehist.Kind) string {
	switch k {
	case enginehist.KindAuto:
		return m.KindAuto()
	case enginehist.KindRestore:
		return m.KindRestore()
	case enginehist.KindSmartScan:
		return m.KindSmartScan()
	}
	if r, ok := kindRoutes[k]; ok {
		return r.TitleIn(lang)
	}
	return m.KindOther()
}

// RunTitle is a row's title: an automatic run's rule label, as 设置 → 自动清理 shows it, else its kind's title.
func RunTitle(m locales.Messages, lang string, r enginehist.Run) string {
	if r.Kind == enginehist.KindAuto {
		if s, ok := rules.Lookup(rules.ID(r.Rule)); ok {
			return engmsg.Render(lang, s.Title)
		}
	}
	return KindTitle(m, lang, r.Kind)
}

// DayGroup is the runs of one local calendar day, newest first.
type DayGroup struct {
	// Key is the day as YYYY-MM-DD, unique per group.
	Key string
	// Label is 今天, 昨天, or the date: "Nov 2", "Nov 2, 2025" in another year.
	Label string
	Runs  []enginehist.Run
}

func dayKey(t time.Time) string { return t.Format("2006-01-02") }

// DayLabel names date's day as seen on now's day, in now's location.
func DayLabel(m locales.Messages, f format.Format, date, now time.Time) string {
	date = date.In(now.Location())
	if dayKey(date) == dayKey(now) {
		return m.Today()
	}
	if dayKey(date) == dayKey(time.Date(now.Year(), now.Month(), now.Day()-1, 12, 0, 0, 0, now.Location())) {
		return m.Yesterday()
	}
	return f.MonthDay(date, now)
}

// GroupByDay splits runs (newest first, as History.List returns them) into days in now's location by their start, keeping the order.
func GroupByDay(m locales.Messages, f format.Format, runs []enginehist.Run, now time.Time) []DayGroup {
	var groups []DayGroup
	index := map[string]int{}
	for _, r := range runs {
		started := r.StartedAt.In(now.Location())
		key := dayKey(started)
		i, ok := index[key]
		if !ok {
			i = len(groups)
			index[key] = i
			groups = append(groups, DayGroup{Key: key, Label: DayLabel(m, f, started, now)})
		}
		groups[i].Runs = append(groups[i].Runs, r)
	}
	return groups
}

// Clock renders t's local time of day, "2:03 PM".
func Clock(f format.Format, t time.Time) string { return f.Clock(t.Local()) }

// RunTimes is when a run started and ended, to the second in local time, and how long it took: "Started 2:03:12 PM · Ended 2:03:40 PM · Took 28 sec".
func RunTimes(m locales.Messages, f format.Format, r enginehist.Run) string {
	return m.Times(r.StartedAt.Local(), r.EndedAt.Local(), f.Duration(r.EndedAt.Sub(r.StartedAt)))
}

// CompletedCount counts the maintenance tasks that completed, as the 维护 done card's big number does: applied or nothing to change.
func CompletedCount(results []taskresult.Result) int {
	n := 0
	for _, r := range results {
		if r.Outcome == taskresult.Applied || r.Outcome == taskresult.Unchanged {
			n++
		}
	}
	return n
}

// RunSummary is a row's one line: for maintenance "5 tasks completed, 1 not completed"; for a clean-up the space freed, what went to the Trash, the items and the failures, e.g. "Freed 1.2 GB, 34 items, 2 items could not be processed".
func RunSummary(m locales.Messages, f format.Format, r enginehist.Run) string {
	if r.Kind == enginehist.KindMaintenance {
		done := CompletedCount(r.Results)
		return m.SummaryTasks(done, len(r.Results)-done)
	}
	s := r.Summary
	switch {
	case s == nil:
		return m.SummaryNone()
	case r.Kind == enginehist.KindRestore:
		return m.SummaryRestored(s.Items, format.Bytes(s.Trashed), max(s.Failed, 0))
	case s.Trashed <= 0:
		return m.SummaryFreed(format.Bytes(s.Freed), s.Items, max(s.Failed, 0))
	case s.Freed <= 0:
		return m.SummaryTrashed(format.Bytes(s.Trashed), f.Trash(), s.Items, max(s.Failed, 0))
	}
	return m.SummaryFreedTrashed(format.Bytes(s.Freed), format.Bytes(s.Trashed), f.Trash(), s.Items, max(s.Failed, 0))
}

// TotalFreed adds up the space the clean-ups among runs freed for good (what went to the Trash is freed only once it is emptied); cleanups counts those runs.
func TotalFreed(runs []enginehist.Run) (bytes int64, cleanups int) {
	for _, r := range runs {
		if r.Summary == nil || r.Kind == enginehist.KindRestore {
			continue
		}
		bytes += r.Summary.Freed
		cleanups++
	}
	return bytes, cleanups
}

// KindsIn lists the kinds that occur in runs, in KindOrder, unknown kinds last in the order they first occur.
func KindsIn(runs []enginehist.Run) []enginehist.Kind {
	var kinds []enginehist.Kind
	for _, r := range runs {
		if !slices.Contains(kinds, r.Kind) {
			kinds = append(kinds, r.Kind)
		}
	}
	rank := func(k enginehist.Kind) int {
		if i := slices.Index(KindOrder, k); i >= 0 {
			return i
		}
		return len(KindOrder)
	}
	slices.SortStableFunc(kinds, func(a, b enginehist.Kind) int { return rank(a) - rank(b) })
	return kinds
}

// CountText is the overview's count of the records, with the days the history keeps when the settings are known.
func CountText(m locales.Messages, n, retentionDays int, known bool) string {
	if !known {
		return m.Count(n)
	}
	return m.CountKept(n, retentionDays)
}

// RunLines are the lines a run's row shows when open: the Lines it was recorded with, or for a run from before they existed its Details with the paths read from their text (DetailPath).
func RunLines(r enginehist.Run, home string) []enginehist.Line {
	if len(r.Lines) > 0 {
		return r.Lines
	}
	lines := make([]enginehist.Line, len(r.Details))
	for i, text := range r.Details {
		path, moved := DetailPath(text, home)
		lines[i] = enginehist.Line{Text: text, Path: path, Moved: moved}
	}
	return lines
}

// DetailPath returns the file or folder a detail line of a run recorded without Lines names, as a whole path with ~ for home: the path a line starts with, such as 「~/Library/Caches/x：文件正在使用，已跳过」, or the one it ends with, such as 「已移到废纸篓：~/Movies/a.mov」, where moved is set since the line names the place the item was moved from; "" when it names none.
func DetailPath(line, home string) (path string, moved bool) {
	before, after, ok := strings.Cut(line, "：")
	if !ok {
		return "", false
	}
	if p := wholePath(before, home); p != "" {
		return p, false
	}
	p := wholePath(after, home)
	return p, p != ""
}

// wholePath returns p, written with ~ for home, as a whole path; "" when p is not a path.
func wholePath(p, home string) string {
	if rest, found := strings.CutPrefix(p, "~"); found {
		if home == "" || rest != "" && !strings.HasPrefix(rest, "/") && !strings.HasPrefix(rest, `\`) {
			return ""
		}
		return filepath.Join(home, rest)
	}
	if filepath.IsAbs(p) {
		return p
	}
	return ""
}

// RestoredNote is what a run's summary line adds once 放回原处 put its items back, from the KindRestore runs among runs: 「 · 已放回原处」 when one left nothing in the Trash (a restore that stopped part-way counts what it did not get to as Failed), else 「 · 已放回 {a} 项」 with all they put back; "" before any.
func RestoredNote(m locales.Messages, run enginehist.Run, runs []enginehist.Run) string {
	restored, whole := 0, false
	for _, r := range runs {
		if r.Kind != enginehist.KindRestore || r.RestoreOf != run.ID || r.Summary == nil {
			continue
		}
		restored += r.Summary.Items
		if r.Summary.Failed == 0 && r.Summary.Items > 0 {
			whole = true
		}
	}
	switch {
	case whole:
		return " · " + m.NoteRestored()
	case restored > 0:
		return " · " + m.NoteRestoredSome(restored)
	}
	return ""
}

// Restore toasts last 6 s, or 10 s with 查看.
const (
	toastShort = 6 * time.Second
	toastLong  = 10 * time.Second
)

// RestoreToast is the toast after 放回原处: 「已放回原处 {n} 项」, or 「已放回 {a} 项，{b} 项没能放回」 with 查看 (the 放回原处 run, whose details say why).
func RestoreToast(m locales.Messages, out app.RestoreOutcome) (text, viewRun string, d time.Duration) {
	switch {
	case out.Failed == 0 && out.NotRecorded:
		return m.ToastRestoredNotRecorded(out.Restored), "", toastShort
	case out.Failed == 0:
		return m.ToastRestored(out.Restored), "", toastShort
	case out.NotRecorded:
		return m.ToastRestoredSomeNotRecorded(out.Restored, out.Failed), out.RunID, toastLong
	}
	return m.ToastRestoredSome(out.Restored, out.Failed), out.RunID, toastLong
}
