package uninstall

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/nsgo-dev/nsgo/i18n"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/pages/uninstall/locales"
	"spruce/apps/spruce/internal/ui/store"
	applocales "spruce/apps/spruce/locales"
)

// AppDetails is what Measure has streamed for one app so far.
type AppDetails struct {
	Size     int64
	HasSize  bool
	Usage    app.UninstallUsage
	LastUsed time.Time
	Icon     string
}

// MergeDetails adds streamed updates to what is known of the apps, field by field, in a new map; known is left alone.
func MergeDetails(known map[string]AppDetails, updates []app.UninstallAppDetails) map[string]AppDetails {
	next := make(map[string]AppDetails, len(known)+len(updates))
	for id, d := range known {
		next[id] = d
	}
	for _, u := range updates {
		cur := next[u.ID]
		if u.Size != nil {
			cur.Size, cur.HasSize = *u.Size, true
		}
		if u.Usage != "" {
			cur.Usage, cur.LastUsed = u.Usage, u.LastUsed
		}
		if u.Icon != "" {
			cur.Icon = u.Icon
		}
		next[u.ID] = cur
	}
	return next
}

// SortKey is how the list is ordered. On Windows the third order is by install date, since Windows keeps no record of last use.
type SortKey uint8

// The orders: by name, largest first (the default), and the longest unused first, the apps never used ahead of them (the oldest installed first on Windows).
const (
	SortName SortKey = iota
	SortSize
	SortUnused
)

// nameOrder orders names in Chinese as Intl.Collator("zh-CN", {numeric: true, sensitivity: "base"}) does: pinyin for Chinese, digits by value, case and accents ignored, and Chinese before Latin. x/text's collation puts Latin first and cannot reorder scripts (collate.Reorder is not implemented), so where two names first differ in a Chinese and a non-Chinese letter the Chinese one goes first, as ICU's zh tailoring has it.
type nameOrder struct {
	keys map[string][]byte
}

func newNameOrder(apps []app.UninstallApp) nameOrder {
	c := collate.New(language.SimplifiedChinese, collate.Numeric, collate.Loose)
	var buf collate.Buffer
	keys := make(map[string][]byte, len(apps))
	for _, a := range apps {
		keys[a.Name] = slices.Clone(c.KeyFromString(&buf, a.Name))
		buf.Reset()
	}
	return nameOrder{keys: keys}
}

// scriptClass groups a rune for the reordering: what is not a letter first, then Chinese, then other letters.
func scriptClass(r rune) int {
	switch {
	case unicode.Is(unicode.Han, r) || unicode.Is(unicode.Bopomofo, r):
		return 1
	case unicode.IsLetter(r):
		return 2
	}
	return 0
}

func (o nameOrder) compare(a, b string) int {
	ra, rb := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	for i := 0; i < len(ra) && i < len(rb); i++ {
		if ra[i] == rb[i] {
			continue
		}
		if ca, cb := scriptClass(ra[i]), scriptClass(rb[i]); ca != cb && ca != 0 && cb != 0 {
			return ca - cb
		}
		break
	}
	return bytes.Compare(o.keys[a], o.keys[b])
}

// nameCompare returns how lang orders the names of apps, digits by value, case and accents ignored: Chinese by nameOrder, since NSGo's collator has no pinyin (it orders Chinese characters by code point) and puts Latin first, and any other language by NSGo's collator.
func nameCompare(lang string, apps []app.UninstallApp) func(a, b string) int {
	if strings.HasPrefix(lang, "zh") {
		return newNameOrder(apps).compare
	}
	return i18n.NewCollator(lang, i18n.CollateOptions{Numeric: true, Sensitivity: i18n.SensitivityBase}).Compare
}

// known reports whether t is a real time (not the zero time or year 1).
func known(t time.Time) bool { return !t.IsZero() && t.Year() > 1 }

// RecentTime is the time the 最久未用 order uses: the last use on macOS, the install date on Windows; false when unknown.
func RecentTime(a app.UninstallApp, d AppDetails, windows bool) (time.Time, bool) {
	if windows {
		return a.InstallDate, known(a.InstallDate)
	}
	if d.Usage == app.UninstallUsed && known(d.LastUsed) {
		return d.LastUsed, true
	}
	return time.Time{}, false
}

// unusedRank groups an app for the 最久未用 order: never used (macOS) first, then the apps whose time is known, then the rest.
func unusedRank(a app.UninstallApp, d AppDetails, windows bool) int {
	if !windows && d.Usage == app.UninstallNeverUsed {
		return 0
	}
	if _, ok := RecentTime(a, d, windows); ok {
		return 1
	}
	return 2
}

// matches reports whether a matches the search text q, already trimmed and in lower case: its name, bundle ID or publisher holds it.
func matches(a app.UninstallApp, q string) bool {
	return q == "" || strings.Contains(strings.ToLower(a.Name), q) || strings.Contains(strings.ToLower(a.BundleID), q) ||
		strings.Contains(strings.ToLower(a.Publisher), q)
}

// appAt returns the index of the app whose bundle is at path, -1 for none. A path that names the same bundle in other letters (another case, an accent written as two characters, a link) finds it too.
func appAt(apps []app.UninstallApp, path string) int {
	if i := slices.IndexFunc(apps, func(a app.UninstallApp) bool { return a.Path != "" && filepath.Clean(a.Path) == path }); i >= 0 {
		return i
	}
	dropped, err := os.Stat(path)
	if err != nil {
		return -1
	}
	return slices.IndexFunc(apps, func(a app.UninstallApp) bool {
		if a.Path == "" {
			return false
		}
		listed, err := os.Stat(a.Path)
		return err == nil && os.SameFile(dropped, listed)
	})
}

// VisibleApps filters the apps by the search text (name, bundle ID or publisher, ignoring case) and sorts them: by name, largest first, or the longest unused first; unknown sizes and times go last, ties by name as lang orders names. apps is left as it is.
func VisibleApps(lang string, apps []app.UninstallApp, details map[string]AppDetails, query string, sort SortKey, windows bool) []app.UninstallApp {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]app.UninstallApp, 0, len(apps))
	for _, a := range apps {
		if matches(a, q) {
			out = append(out, a)
		}
	}
	names := nameCompare(lang, out)
	byName := func(a, b app.UninstallApp) int { return names(a.Name, b.Name) }
	switch sort {
	case SortName:
		slices.SortStableFunc(out, byName)
	case SortSize:
		size := func(a app.UninstallApp) int64 {
			if d, ok := details[a.ID]; ok && d.HasSize {
				return d.Size
			}
			return -1
		}
		slices.SortStableFunc(out, func(a, b app.UninstallApp) int {
			if sa, sb := size(a), size(b); sa != sb {
				if sb > sa {
					return 1
				}
				return -1
			}
			return byName(a, b)
		})
	case SortUnused:
		slices.SortStableFunc(out, func(a, b app.UninstallApp) int {
			if ra, rb := unusedRank(a, details[a.ID], windows), unusedRank(b, details[b.ID], windows); ra != rb {
				return ra - rb
			}
			ta, _ := RecentTime(a, details[a.ID], windows)
			tb, _ := RecentTime(b, details[b.ID], windows)
			if c := ta.Compare(tb); c != 0 {
				return c
			}
			return byName(a, b)
		})
	}
	return out
}

// Order is the IDs of the apps in the order sort gives them now in lang. The list keeps it while sizes and times stream in, so rows do not move under the pointer, and takes a new one when the list is read, the order or the language is changed or the measure ends.
func Order(lang string, apps []app.UninstallApp, details map[string]AppDetails, sort SortKey, windows bool) []string {
	sorted := VisibleApps(lang, apps, details, "", sort, windows)
	ids := make([]string, len(sorted))
	for i, a := range sorted {
		ids[i] = a.ID
	}
	return ids
}

// Arrange is the apps the list shows: those matching the search text, in order, then any order does not hold yet in apps' own order.
func Arrange(apps []app.UninstallApp, order []string, query string) []app.UninstallApp {
	q := strings.ToLower(strings.TrimSpace(query))
	byID := make(map[string]app.UninstallApp, len(apps))
	for _, a := range apps {
		byID[a.ID] = a
	}
	out := make([]app.UninstallApp, 0, len(apps))
	for _, id := range order {
		if a, ok := byID[id]; ok {
			delete(byID, id)
			if matches(a, q) {
				out = append(out, a)
			}
		}
	}
	for _, a := range apps {
		if _, ok := byID[a.ID]; ok && matches(a, q) {
			out = append(out, a)
		}
	}
	return out
}

// UsageText is the 最近使用 line of an app: the relative time, 从未使用, or "" when unknown. On Windows it is the install date.
func UsageText(lang string, a app.UninstallApp, d AppDetails, windows bool, now time.Time) string {
	t, f := locales.In(lang), format.In(lang)
	if windows {
		when := f.Relative(a.InstallDate, now)
		switch {
		case when == "":
			return ""
		case justNow(a.InstallDate, now):
			return t.InstalledJustNow()
		}
		return t.InstalledAt(when)
	}
	switch d.Usage {
	case app.UninstallUsed:
		when := f.Relative(d.LastUsed, now)
		switch {
		case when == "":
			return ""
		case justNow(d.LastUsed, now):
			return t.UsedJustNow()
		}
		return t.UsedAt(when)
	case app.UninstallNeverUsed:
		return t.NeverUsed()
	}
	return ""
}

// WhenText is the value under 最近使用 (安装时间 on Windows) in an app's details, whose label says what the time is of: the relative time, 从未使用, or "" when unknown.
func WhenText(lang string, a app.UninstallApp, d AppDetails, windows bool, now time.Time) string {
	if at, ok := RecentTime(a, d, windows); ok {
		return format.In(lang).Relative(at, now)
	}
	if !windows && d.Usage == app.UninstallNeverUsed {
		return locales.In(lang).NeverUsed()
	}
	return ""
}

// justNow reports whether format.Relative writes at as "just now", which stands alone and has its own sentence here.
func justNow(at, now time.Time) bool {
	d := now.Sub(at)
	return d >= 0 && d < time.Minute
}

// SizeText is the size of an app as the list shows it while sizes stream in.
func SizeText(lang string, d AppDetails, measuring, windows bool) string {
	switch {
	case d.HasSize:
		return format.BytesIn(d.Size, windows)
	case measuring:
		return locales.In(lang).Calculating()
	}
	return locales.In(lang).SizeUnknown()
}

// kindLabel is what a kind of leftover is called.
func kindLabel(lang string, kind app.UninstallLeftoverKind) string {
	t := locales.In(lang)
	switch kind {
	case app.UninstallKindApp:
		return t.KindApp()
	case app.UninstallKindSupport:
		return t.KindSupport()
	case app.UninstallKindCaches:
		return t.KindCaches()
	case app.UninstallKindPreferences:
		return t.KindPreferences()
	case app.UninstallKindContainers:
		return t.KindContainers()
	case app.UninstallKindGroupContainers:
		return t.KindGroupContainers()
	case app.UninstallKindSavedState:
		return t.KindSavedState()
	case app.UninstallKindHTTPStorage:
		return t.KindHTTPStorage()
	case app.UninstallKindWebKit:
		return t.KindWebKit()
	case app.UninstallKindLogs:
		return t.KindLogs()
	case app.UninstallKindCookies:
		return t.KindCookies()
	case app.UninstallKindLaunchAgents:
		return t.KindLaunchAgents()
	case app.UninstallKindAppData:
		return t.KindAppData()
	case app.UninstallKindLocalAppData:
		return t.KindLocalAppData()
	case app.UninstallKindPrograms:
		return t.KindPrograms()
	}
	return ""
}

// DefaultChecked is the set of leftovers that start checked.
func DefaultChecked(leftovers []app.UninstallLeftover) map[string]bool {
	out := map[string]bool{}
	for _, l := range leftovers {
		if l.Selected {
			out[l.ID] = true
		}
	}
	return out
}

// KeptChecked is what stays checked when the leftovers of an app the user changed the checks of are found again: what was checked and is still there. Leftovers found since stay unchecked.
func KeptChecked(checked map[string]bool, leftovers []app.UninstallLeftover) map[string]bool {
	out := map[string]bool{}
	for _, l := range leftovers {
		if checked[l.ID] {
			out[l.ID] = true
		}
	}
	return out
}

// CheckedTotals counts and sizes the checked leftovers.
func CheckedTotals(leftovers []app.UninstallLeftover, checked map[string]bool) (count int, size int64) {
	for _, l := range leftovers {
		if checked[l.ID] {
			count++
			size += l.Size
		}
	}
	return count, size
}

// CheckedIDs are the IDs of the checked leftovers, in the list's order.
func CheckedIDs(leftovers []app.UninstallLeftover, checked map[string]bool) []string {
	ids := []string{}
	for _, l := range leftovers {
		if checked[l.ID] {
			ids = append(ids, l.ID)
		}
	}
	return ids
}

// trashName is what the system calls its Trash.
func trashName(lang string, windows bool) string {
	if windows {
		return applocales.In(lang).TrashWindows()
	}
	return applocales.In(lang).TrashMac()
}

// fileManagerName is the system's file manager.
func fileManagerName(lang string, windows bool) string {
	if windows {
		return applocales.In(lang).FileManagerWindows()
	}
	return applocales.In(lang).FileManagerMac()
}

// ConfirmMessage is the question asked before an app goes to the Trash (macOS).
func ConfirmMessage(lang, name string, leftovers int, size int64, windows bool) string {
	t, total, trash := locales.In(lang), format.BytesIn(size, windows), trashName(lang, windows)
	if leftovers > 0 {
		return t.ConfirmAppAndFiles(name, leftovers, total, trash)
	}
	return t.ConfirmApp(name, total, trash)
}

// DoneSummary is what a done card shows.
type DoneSummary struct {
	Title, Big string
	Lines      []string
	Succeeded  bool
}

// maxFailureLines bounds the failed items a done card names.
const maxFailureLines = 8

func leftoverLines(lang string, r cleanup.CleanResult, bin, skipCategory string) []string {
	t := locales.In(lang)
	var lines []string
	moved, failed := 0, 0
	for _, c := range r.Categories {
		if skipCategory != "" && c.CategoryID == skipCategory {
			continue
		}
		moved += c.Removed
		failed += c.Failed
	}
	if moved > 0 {
		lines = append(lines, t.FilesMoved(moved, bin))
	}
	if failed > 0 {
		lines = append(lines, t.FilesFailed(failed))
	}
	for _, f := range r.Failed[:min(len(r.Failed), maxFailureLines)] {
		lines = append(lines, t.Failure(format.BaseName(f.Path), engmsg.Render(lang, f.Reason)))
	}
	if len(r.Failed) > maxFailureLines {
		lines = append(lines, t.MoreFailed(len(r.Failed)-maxFailureLines))
	}
	if r.Skipped > 0 {
		lines = append(lines, t.Skipped(r.Skipped))
	}
	if r.Interrupted {
		lines = append(lines, t.Stopped())
	}
	if r.Trashed > 0 {
		lines = append(lines, t.FreedWhenEmptied(bin))
	}
	return lines
}

// RemoveSummary is the done card after the app (macOS) or its leftovers (Windows) went to the Trash.
func RemoveSummary(lang string, o app.UninstallOutcome, windows bool) DoneSummary {
	t, bin := locales.In(lang), trashName(lang, windows)
	r := o.Result
	if !o.BundleFailure.IsZero() {
		return DoneSummary{Title: t.FailedTitle(o.App), Big: t.NotUninstalled(), Lines: []string{engmsg.Render(lang, o.BundleFailure), t.FilesUntouched()}}
	}
	head, skip, ok := t.AppMoved(o.App, bin), string(app.UninstallKindApp), o.BundleRemoved
	if windows {
		head, skip, ok = t.UninstallerRemoved(o.App), "", r.Removed > 0 || len(r.Failed) == 0
	}
	title := t.DoneTitle(o.App)
	if r.Interrupted {
		title = t.InterruptedTitle()
	}
	return DoneSummary{Title: title, Big: format.BytesIn(r.Trashed, windows), Lines: append([]string{head}, leftoverLines(lang, r, bin, skip)...), Succeeded: ok}
}

// Toasts last 6 s, or 10 s with 撤销 or 查看, as the other pages' do.
const (
	toastShort = 6 * time.Second
	toastLong  = 10 * time.Second
)

// RemoveToast is the toast that ends a removal that did all it was asked, with 撤销 when the run can be put back; false when anything stayed, was stopped or failed, which the done card explains instead.
func RemoveToast(lang string, o app.UninstallOutcome, windows bool) (store.Toast, bool) {
	r := o.Result
	if !o.BundleFailure.IsZero() || !windows && !o.BundleRemoved || r.Interrupted || len(r.Failed) > 0 {
		return store.Toast{}, false
	}
	msgs := locales.In(lang)
	t := store.Toast{Text: msgs.ToastDone(o.App, format.BytesIn(r.Trashed, windows), trashName(lang, windows)), Duration: toastShort}
	if o.NotRecorded {
		t.Text = msgs.ToastNotRecorded(t.Text)
	}
	if o.Undoable && o.RunID != "" {
		t.UndoRun, t.Duration = o.RunID, toastLong
	}
	return t, true
}

// UninstalledSummary is the done card of a Windows program its uninstaller removed and that left nothing behind (or whose leftovers the user kept).
func UninstalledSummary(lang, name string, leftoversFound int) DoneSummary {
	t := locales.In(lang)
	second := t.NoFilesFound()
	if leftoversFound > 0 {
		second = t.FilesKept(leftoversFound)
	}
	return DoneSummary{Title: t.DoneTitle(name), Big: t.OneProgram(), Lines: []string{t.UninstallerRemoved(name), second}, Succeeded: true}
}

// FailedSummary is the done card of an uninstall that could not run, with why.
func FailedSummary(lang, reason string) DoneSummary {
	t := locales.In(lang)
	return DoneSummary{Title: t.NotRunTitle(), Big: t.NotUninstalled(), Lines: []string{reason}}
}

// ProgressLine is the removal overlay's progress line.
func ProgressLine(lang string, p cleanup.Progress, windows bool) string {
	t := locales.In(lang)
	if p.Total > 0 {
		return t.Progress(p.Done, p.Total, format.BytesIn(p.Bytes, windows))
	}
	return t.Preparing()
}
