package overview

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/advice"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/growth"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/rules"
	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/cleanflow"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/overview/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// Sources are the cleaners a check combines, in the order the Go side scans them (internal/engine/smartscan via wire.go). Each one is also a drill-down view.
var Sources = []app.CleanerID{app.CleanerSystemJunk, app.CleanerDevJunk, app.CleanerInstallers}

// SourceScope is what a source looks at, in a few words, for the progress rows.
func SourceScope(lang string, id app.CleanerID) string {
	m := locales.In(lang)
	switch id {
	case app.CleanerSystemJunk:
		return m.ScopeSystemJunk()
	case app.CleanerDevJunk:
		return m.ScopeDevJunk()
	case app.CleanerInstallers:
		return m.ScopeInstallers()
	}
	return ""
}

// trashCategory is the merged ID of the Trash in a check: the 废纸篓 row, never a card.
const trashCategory = "system-junk:trash"

// Toast times: a message alone stays 6 seconds, one with 撤销 or 查看 10.
const (
	toastShort = 6 * time.Second
	toastLong  = 10 * time.Second
)

// RowStatus is where a source is in the progress block: StatusWaiting before its first event, otherwise its cleanup.SourceStatus.
type RowStatus string

// StatusWaiting is a source the check has not reported yet.
const StatusWaiting RowStatus = "waiting"

// SourceRow is one row of the progress block.
type SourceRow struct {
	ID     app.CleanerID
	Status RowStatus
	// Fraction is the share done when Known; a source scanning without a total does not know it.
	Fraction float64
	Known    bool
	Bytes    int64
	Items    int
	Error    msg.Msg
}

// SourceRows turns the latest progress event into one row per source; before the first event (the zero Progress) every source is waiting.
func SourceRows(p cleanup.Progress) []SourceRow {
	rows := make([]SourceRow, len(Sources))
	for i, id := range Sources {
		row := SourceRow{ID: id, Status: StatusWaiting}
		for _, st := range p.Sources {
			if st.ID != string(id) {
				continue
			}
			row = SourceRow{ID: id, Status: RowStatus(st.Status), Bytes: st.Bytes, Items: st.Items, Error: st.Error}
			switch {
			case st.Status != cleanup.SourceScanning:
				row.Fraction, row.Known = 1, true
			case st.Total > 0:
				row.Fraction, row.Known = min(1, float64(st.Done)/float64(st.Total)), true
			}
			break
		}
		rows[i] = row
	}
	return rows
}

// OverallFraction is how far the whole check got, from the event's Done and Total (which add up the sources' shares); not known before the first event.
func OverallFraction(p cleanup.Progress) (float64, bool) {
	if p.Total <= 0 {
		return 0, false
	}
	return min(1, float64(p.Done)/float64(p.Total)), true
}

// RowStatusText is a progress row's state in words of lang.
func RowStatusText(lang string, row SourceRow) string {
	m := locales.In(lang)
	switch row.Status {
	case StatusWaiting:
		return m.RowWaiting()
	case RowStatus(cleanup.SourceScanning):
		return m.RowScanning(format.Bytes(row.Bytes))
	case RowStatus(cleanup.SourceDone):
		if row.Items > 0 {
			return m.RowFound(row.Items, format.Bytes(row.Bytes))
		}
		return m.RowNothing()
	}
	return failureText(lang, row.Error)
}

// failureText is why a source's check failed, or that it did where the scanner gave no reason.
func failureText(lang string, reason msg.Msg) string {
	return cmp.Or(engmsg.Render(lang, reason), locales.In(lang).CheckIncomplete())
}

// ConclusionLabel is the line over the figure.
func ConclusionLabel(lang string, low bool) string {
	if low {
		return locales.In(lang).SafeToFreeLow()
	}
	return locales.In(lang).SafeToFree()
}

// ConclusionSub is the line under the figure: how many cards, and how much of them goes to the Trash first.
func ConclusionSub(lang string, recs []advice.Recommendation, now time.Time) string {
	var recent int64
	var trashed int64
	for _, r := range recs {
		if r.Action == advice.ActionTrash {
			trashed += r.Bytes
		} else if strings.HasPrefix(r.ID, "tool-") && r.ReasonTimeKind == advice.TimeRelative && !r.ReasonTime.IsZero() && now.Sub(r.ReasonTime) < 24*time.Hour && !r.ReasonTime.After(now) {
			recent += r.Bytes
		}
	}
	m := locales.In(lang)
	summary := m.Suggestions(len(recs))
	if trashed > 0 {
		summary = m.SuggestionsTrash(len(recs), format.Bytes(trashed), format.In(lang).Trash())
	}
	if recent > 0 {
		return m.RecentTools(summary, format.Bytes(recent))
	}
	return summary
}

// CheckedAtText is the time line: when the result was checked at, that it may be outdated (stale: Stale, or the last check failed) and that a check is updating it, with how far it is (progress) once it knows. The page's clock moves once a minute, so a result that has just arrived can be later than now; it reads 「刚刚」 rather than a date.
func CheckedAtText(lang string, at time.Time, stale, checking bool, progress cleanup.Progress, now time.Time) string {
	if now.Before(at) {
		now = at
	}
	m, when := locales.In(lang), format.In(lang).Relative(at, now)
	if checking {
		if v, ok := OverallFraction(progress); ok {
			return m.CheckedAtUpdatingPercent(when, int(v*100+0.5))
		}
		return m.CheckedAtUpdating(when)
	}
	if stale {
		return m.CheckedAtStale(when)
	}
	return m.CheckedAt(when)
}

// ReasonText is a card's reason with its time written for the page.
func ReasonText(lang string, r advice.Recommendation, now time.Time) string {
	f := format.In(lang)
	return engmsg.Render(lang, r.ReasonWith(func(t time.Time, kind advice.TimeKind) string {
		if kind == advice.TimeDate {
			return f.MonthDay(t, now)
		}
		return f.Relative(t, now)
	}))
}

// ActionLabel is a card's button for the action of its selection; partial adds the selection's size.
func ActionLabel(lang string, a advice.Action, partial bool, bytes int64) string {
	m := locales.In(lang)
	var s string
	switch a {
	case advice.ActionDelete:
		s = m.ActDelete()
	case advice.ActionCommand:
		s = m.ActCommand()
	case advice.ActionMixed:
		s = m.ActMixed()
	default:
		s = m.ActTrash(format.In(lang).Trash())
	}
	if partial {
		return m.ActPartial(s, format.Bytes(bytes))
	}
	return s
}

// CleanProgressText is a card's progress line while its clean of total bytes runs: 已处理 {done}/{total} over several items. One item (or a command) reports nothing until it ends, so until then it says what is being handled (正在删除 17.2 GB, 正在运行清理命令) rather than a 0 B freed that reads as stuck, and once bytes come how much is freed (or moved to the Trash, for a move) of total.
func CleanProgressText(lang string, a advice.Action, pr cleanup.Progress, total int64) string {
	m, trash := locales.In(lang), format.In(lang).Trash()
	if pr.Total > 1 {
		return m.CleanedItems(pr.Done, pr.Total)
	}
	if pr.Bytes == 0 {
		switch a {
		case advice.ActionDelete:
			return m.CleaningDelete(format.Bytes(total))
		case advice.ActionCommand:
			return m.CleaningCommand()
		case advice.ActionMixed:
			return m.CleaningMixed(format.Bytes(total))
		}
		return m.CleaningTrash(format.Bytes(total), trash)
	}
	if a == advice.ActionTrash {
		return m.CleanedTrash(format.Bytes(pr.Bytes), format.Bytes(total), trash)
	}
	return m.CleanedFreed(format.Bytes(pr.Bytes), format.Bytes(total))
}

// CleanProgressFraction is how far a card's clean of total bytes is, as CleanProgressText counts it: by items over several, by bytes for one.
func CleanProgressFraction(pr cleanup.Progress, total int64) float64 {
	switch {
	case pr.Total > 1:
		return min(1, float64(pr.Done)/float64(pr.Total))
	case total > 0:
		return min(1, float64(pr.Bytes)/float64(total))
	}
	return 0
}

// BusyLabel is a card's button while its action runs.
func BusyLabel(lang string, a advice.Action) string {
	m := locales.In(lang)
	switch a {
	case advice.ActionDelete:
		return m.BusyDelete()
	case advice.ActionCommand:
		return m.BusyCommand()
	case advice.ActionMixed:
		return m.BusyMixed()
	}
	return m.BusyTrash(format.In(lang).Trash())
}

// Badge is the badge of an action.
type Badge struct {
	Text, Glyph string
	Warning     bool
}

// BadgeFor is a card's badge for the action of its selection; canUndo is whether moves to the Trash can be undone (macOS).
func BadgeFor(lang string, a advice.Action, canUndo bool) Badge {
	m := locales.In(lang)
	switch a {
	case advice.ActionDelete:
		// Not every deletion comes back (logs, crash reports, temporary files); what every one shares is that it cannot be undone.
		return Badge{Text: m.BadgeDelete(), Glyph: "alert"}
	case advice.ActionCommand:
		return Badge{Text: m.BadgeCommand(), Glyph: "alert", Warning: true}
	case advice.ActionMixed:
		return Badge{Text: m.BadgeMixed(), Glyph: "alert"}
	}
	if canUndo {
		return Badge{Text: m.BadgeUndo(), Glyph: "check"}
	}
	return Badge{Text: m.BadgeRecycle(), Glyph: "trash"}
}

// NeedsConfirm reports whether acting on a selection of action a asks first: everything but a move to the Trash that can be undone.
func NeedsConfirm(a advice.Action, canUndo bool) bool {
	return a != advice.ActionTrash || !canUndo
}

// Confirm is what a card's confirmation says.
type Confirm struct {
	Title        string
	Message      string
	ConfirmLabel string
	Danger       bool
	// Command, when set, is the command the message names, drawn in the monospaced font: Message is the text before it and After the text after it.
	Command string
	After   string
}

// DeleteConfirm asks before deleting n items of bytes for good.
func DeleteConfirm(lang string, r advice.Recommendation, n int, bytes int64) Confirm {
	m, trash := locales.In(lang), format.In(lang).Trash()
	text := m.ConfirmDelete(format.Bytes(bytes), n, trash)
	if effect := engmsg.Render(lang, r.Effect); effect != "" {
		text = m.ConfirmDeleteEffect(format.Bytes(bytes), n, trash, effect)
	} else if consequence := engmsg.Render(lang, r.Consequence); consequence != "" {
		text = m.ConfirmDeleteConsequence(format.Bytes(bytes), n, trash, consequence)
	}
	return Confirm{Title: m.ConfirmDeleteTitle(engmsg.Render(lang, r.Title)), Message: text, ConfirmLabel: m.ConfirmDeleteAction(), Danger: true}
}

// commandMark stands for the command in the message of CommandConfirm, which is split where it is: a language puts the command where its sentence needs it. No text has this character.
const commandMark = "\x00"

// CommandConfirm asks before running command, which does effect (its category's Effect: the description names the command too, which would say it twice) to about bytes.
func CommandConfirm(lang, command, effect string, bytes int64) Confirm {
	words := strings.Fields(command)
	if len(words) > 2 {
		words = words[:2]
	}
	m := locales.In(lang)
	before, after, _ := strings.Cut(m.ConfirmCommand(commandMark, effect, format.Bytes(bytes)), commandMark)
	return Confirm{Title: m.ConfirmCommandTitle(strings.Join(words, " ")), ConfirmLabel: m.ConfirmCommandAction(), Danger: true, Command: command, Message: before, After: after}
}

// RecycleConfirm asks before moving n items of bytes to the Recycle Bin, where nothing can be undone from Spruce (Windows).
func RecycleConfirm(lang string, r advice.Recommendation, n int, bytes int64) Confirm {
	m := locales.In(lang)
	return Confirm{Title: m.ConfirmRecycleTitle(engmsg.Render(lang, r.Title)), Message: m.ConfirmRecycle(format.Bytes(bytes), n), ConfirmLabel: m.ConfirmRecycleAction()}
}

// CleanToast is the toast after acting on a card or emptying the Trash, from what the action was and what it did, in lang; canUndo is whether moves to the Trash can be undone (macOS). The items another program held open are told apart (cleanflow.SetInUseAside).
func CleanToast(lang string, a advice.Action, out app.OverviewOutcome, canUndo bool) store.Toast {
	res, inUse := cleanflow.SetInUseAside(out.Result)
	m, trash := locales.In(lang), format.In(lang).Trash()
	freed, trashed := format.Bytes(res.Freed), format.Bytes(res.Trashed)
	var t store.Toast
	switch {
	case a == advice.ActionTrash && canUndo:
		t.Text = m.ToastTrashed(trashed)
		if out.NotUndoable > 0 {
			t.Text = m.ToastTrashedPartly(trashed, out.NotUndoable)
		}
	case a == advice.ActionTrash:
		t.Text = m.ToastRecycled(trashed)
	case res.Trashed == 0:
		t.Text = m.ToastFreed(freed)
	case canUndo && out.NotUndoable > 0:
		t.Text = m.ToastFreedTrashedPartly(freed, trashed, trash, out.NotUndoable)
	default:
		t.Text = m.ToastFreedTrashed(freed, trashed, trash)
	}
	if failed := len(res.Failed); failed > 0 {
		t.Text = m.ToastFailed(t.Text, failed)
		t.ViewRun = out.RunID
	}
	if inUse > 0 {
		t.Text = m.ToastInUse(t.Text, inUse)
	}
	if out.NotRecorded {
		t.Text = m.ToastNotRecorded(t.Text)
	}
	if canUndo && out.Undoable {
		t.UndoRun = out.RunID
	}
	t.Duration = toastShort
	if t.UndoRun != "" || (a == advice.ActionTrash && canUndo) {
		t.Duration = toastLong
	}
	return t
}

// Pick is a card's selection, its part of the app's Choice (cleanflow.Kept), which the drill-down views share: Sel holds the checked items of the card by category, and Added counts the card's items a newer check added since the user last changed them, which start unchecked.
type Pick struct {
	Sel   cleanflow.Selection
	Added int
}

// refSet is the set of a card's items.
func refSet(r advice.Recommendation) map[advice.ItemRef]bool {
	m := make(map[advice.ItemRef]bool, len(r.Items))
	for _, ref := range r.Items {
		m[ref] = true
	}
	return m
}

// DefaultPick checks every item of r: a card holds only what starts checked.
func DefaultPick(r advice.Recommendation) Pick {
	sel := cleanflow.Selection{}
	for _, ref := range r.Items {
		if sel[ref.CategoryID] == nil {
			sel[ref.CategoryID] = map[string]struct{}{}
		}
		sel[ref.CategoryID][ref.ItemID] = struct{}{}
	}
	return Pick{Sel: sel}
}

// CardPick is the card r's part of ch over scan: what ch checks among r's items, and how many of them a newer check added to what the user changed.
func CardPick(r advice.Recommendation, ch cleanflow.Choice, scan cleanup.ScanResult) Pick {
	sel := cleanflow.Selection{}
	for _, ref := range r.Items {
		if ch.Sel.Has(ref.CategoryID, ref.ItemID) {
			if sel[ref.CategoryID] == nil {
				sel[ref.CategoryID] = map[string]struct{}{}
			}
			sel[ref.CategoryID][ref.ItemID] = struct{}{}
		}
	}
	return Pick{Sel: sel, Added: ch.Added(cardCategories(scan, r), r.Items)}
}

// ChangeCard is ch once the user checked sel on the card r over scan: r's items take sel's checks, every other check stays, and r's categories count as changed from r's items as they are now.
func ChangeCard(ch cleanflow.Choice, r advice.Recommendation, scan cleanup.ScanResult, sel cleanflow.Selection) cleanflow.Choice {
	return ch.Change(cleanflow.WithinRefs(ch.Sel, r.Items, sel), cardCategories(scan, r), "")
}

// Refs are the checked items, in the card's order.
func (p Pick) Refs(r advice.Recommendation) []advice.ItemRef {
	var out []advice.ItemRef
	for _, ref := range r.Items {
		if p.Sel.Has(ref.CategoryID, ref.ItemID) {
			out = append(out, ref)
		}
	}
	return out
}

// itemsOf returns the items refs names in scan, with their categories, in refs' order; refs the scan lacks are left out.
func itemsOf(scan cleanup.ScanResult, refs []advice.ItemRef) []cleanup.Item {
	byRef := make(map[advice.ItemRef]cleanup.Item, scan.Items)
	for _, c := range scan.Categories {
		for _, it := range c.Items {
			byRef[advice.ItemRef{CategoryID: c.ID, ItemID: it.ID}] = it
		}
	}
	var out []cleanup.Item
	for _, ref := range refs {
		if it, ok := byRef[ref]; ok {
			out = append(out, it)
		}
	}
	return out
}

// Sum adds up the size of the items refs names in scan.
func Sum(scan cleanup.ScanResult, refs []advice.ItemRef) int64 {
	var n int64
	for _, it := range itemsOf(scan, refs) {
		n += it.Size
	}
	return n
}

// CleanRequest is the request for the checked items of a card: every category with a checked item, every checked item named (a card holds part of its categories).
func CleanRequest(r advice.Recommendation, p Pick) cleanup.CleanRequest {
	req := cleanup.CleanRequest{CategoryIDs: []string{}}
	for _, ref := range p.Refs(r) {
		if !slices.Contains(req.CategoryIDs, ref.CategoryID) {
			req.CategoryIDs = append(req.CategoryIDs, ref.CategoryID)
		}
		req.ItemIDs = append(req.ItemIDs, ref.ItemID)
	}
	return req
}

// cardCategories are the scan's categories of a card, in the card's order, each with only the card's items: what its expanded list and its plan show.
func cardCategories(scan cleanup.ScanResult, r advice.Recommendation) []cleanup.Category {
	refs := refSet(r)
	var out []cleanup.Category
	for _, id := range r.Categories {
		for _, c := range scan.Categories {
			if c.ID != id {
				continue
			}
			cat := c
			cat.Items = nil
			cat.Size = 0
			for _, it := range c.Items {
				if refs[advice.ItemRef{CategoryID: c.ID, ItemID: it.ID}] {
					cat.Items = append(cat.Items, it)
					cat.Size += it.Size
				}
			}
			out = append(out, cat)
			break
		}
	}
	return out
}

// CleanAll is what 全部清理 cleans: the checked items of every card in one selection over the cards' categories, each once, merged in the cards' order. A tool's command is left out: it runs a program, which its own card asks about. Cards are the cards with something in it.
type CleanAll struct {
	Categories []cleanup.Category
	Sel        cleanflow.Selection
	Cards      []string
}

// AllOf is 全部清理 over the cards recs, with what ch checks among their items in scan.
func AllOf(recs []advice.Recommendation, ch cleanflow.Choice, scan cleanup.ScanResult) CleanAll {
	all := CleanAll{Sel: cleanflow.Selection{}}
	at := map[string]int{}
	for _, r := range recs {
		pick := CardPick(r, ch, scan)
		in := false
		for _, c := range cardCategories(scan, r) {
			ids := pick.Sel[c.ID]
			if c.Command != "" || len(ids) == 0 {
				continue
			}
			in = true
			items := c.Items
			i, ok := at[c.ID]
			if !ok {
				i, at[c.ID] = len(all.Categories), len(all.Categories)
				c.Items, c.Size = nil, 0
				all.Categories = append(all.Categories, c)
				all.Sel[c.ID] = map[string]struct{}{}
			}
			merged := &all.Categories[i]
			for _, it := range items {
				if _, checked := ids[it.ID]; checked && !slices.ContainsFunc(merged.Items, func(m cleanup.Item) bool { return m.ID == it.ID }) {
					merged.Items = append(merged.Items, it)
					merged.Size += it.Size
					all.Sel[c.ID][it.ID] = struct{}{}
				}
			}
		}
		if in {
			all.Cards = append(all.Cards, r.ID)
		}
	}
	return all
}

// FailedByCard counts the failures of a 全部清理 of cards by the card whose item failed, leaving out cards with none.
func FailedByCard(recs []advice.Recommendation, cards []string, failed []cleanup.Failure) map[string]int {
	out := map[string]int{}
	for _, r := range recs {
		if !slices.Contains(cards, r.ID) {
			continue
		}
		for _, f := range failed {
			if slices.Contains(r.Items, advice.ItemRef{CategoryID: f.CategoryID, ItemID: f.ItemID}) {
				out[r.ID]++
			}
		}
	}
	return out
}

// Review is what starts unchecked in a check (the Trash aside): how many items, their size, and the sources they come from, in Sources order.
type Review struct {
	Count   int
	Bytes   int64
	Sources []string
}

// ReviewOf sums up the items a check leaves unchecked or holds, for 需要你判断.
func ReviewOf(scan cleanup.ScanResult) Review {
	var r Review
	seen := map[string]bool{}
	for _, c := range scan.Categories {
		if c.Kind == cleanup.KindTrash || c.ID == trashCategory {
			continue
		}
		for _, it := range c.Items {
			if (c.Selected || it.Selected) && it.Hold.IsZero() {
				continue
			}
			r.Count++
			r.Bytes += it.Size
			seen[sourceOf(c)] = true
		}
	}
	for _, id := range Sources {
		if seen[string(id)] {
			r.Sources = append(r.Sources, string(id))
		}
	}
	return r
}

// ReviewText is 需要你判断's sentence.
func ReviewText(lang string, r Review) string {
	return locales.In(lang).Review(r.Count, format.Bytes(r.Bytes))
}

// sourceOf is the source of a merged category: Category.Source, else the prefix of its ID.
func sourceOf(c cleanup.Category) string {
	if c.Source != "" {
		return c.Source
	}
	src, _, _ := strings.Cut(c.ID, ":")
	return src
}

// Browse is one source's card of 按类别查看.
type Browse struct {
	Source string
	// Bytes and Items are everything the source found.
	Bytes int64
	Items int
	// RecItems and RecBytes are the source's share of the cards.
	RecItems int
	RecBytes int64
	// Failed is set when the source's check failed, and Error is why, zero when it gave no reason.
	Failed bool
	Error  msg.Msg
}

// BrowseOf splits a result by source, in Sources order.
func BrowseOf(r app.OverviewResult) []Browse {
	sourceOfCat := map[string]string{}
	out := make([]Browse, len(Sources))
	for i, id := range Sources {
		b := Browse{Source: string(id)}
		for _, c := range r.Scan.Categories {
			src := sourceOf(c)
			sourceOfCat[c.ID] = src
			if src == b.Source {
				b.Bytes += c.Size
				b.Items += len(c.Items)
			}
		}
		for _, s := range r.Scan.Sources {
			if s.ID == b.Source && s.Status == cleanup.SourceFailed {
				b.Failed, b.Error = true, s.Error
			}
		}
		out[i] = b
	}
	byRef := map[advice.ItemRef]int64{}
	for _, c := range r.Scan.Categories {
		for _, it := range c.Items {
			byRef[advice.ItemRef{CategoryID: c.ID, ItemID: it.ID}] = it.Size
		}
	}
	for _, rec := range r.Recommendations {
		for _, ref := range rec.Items {
			for i := range out {
				if out[i].Source == sourceOfCat[ref.CategoryID] {
					out[i].RecItems++
					out[i].RecBytes += byRef[ref]
				}
			}
		}
	}
	return out
}

// BrowseNote is a browse card's line under its size.
func BrowseNote(lang string, b Browse) string {
	if b.Failed {
		return failureText(lang, b.Error)
	}
	if b.Items == 0 {
		return locales.In(lang).BrowseNothing()
	}
	return locales.In(lang).BrowseNote(b.Items, b.RecItems, format.Bytes(b.RecBytes))
}

// SkippedNames names the prompting folders a background check did not read, in order and once each: 下载, 桌面, 文稿, iCloud 云盘, a cloud storage provider by its name, 外接磁盘.
func SkippedNames(lang, home string, paths []string) []string {
	m := locales.In(lang)
	var out []string
	add := func(s string) {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	for _, p := range paths {
		p = filepath.Clean(p)
		switch {
		case p == filepath.Join(home, "Downloads"):
			add(m.PlaceDownloads())
		case p == filepath.Join(home, "Desktop"):
			add(m.PlaceDesktop())
		case p == filepath.Join(home, "Documents"):
			add(m.PlaceDocuments())
		case p == filepath.Join(home, "Library", "Mobile Documents"):
			add(m.PlaceICloud())
		case filepath.Dir(p) == filepath.Join(home, "Library", "CloudStorage"):
			name, _, _ := strings.Cut(filepath.Base(p), "-")
			add(name)
		case strings.HasPrefix(p, "/Volumes/"):
			add(m.PlaceExternal())
		default:
			add(filepath.Base(p))
		}
	}
	return out
}

// SkippedText is the notice about them. Chinese sets the names apart with 、 alone, as engmsg does.
func SkippedText(lang string, names []string) string {
	places := strings.Join(names, "、")
	if !strings.HasPrefix(lang, "zh") {
		places = format.In(lang).List(names)
	}
	return locales.In(lang).Skipped(places)
}

// UsedFraction is the share of a volume in use, 0 for a volume without a size.
func UsedFraction(d app.DiskState) float64 {
	if d.Total <= 0 {
		return 0
	}
	return min(1, max(0, 1-float64(d.Free)/float64(d.Total)))
}

// DiskText is the disk row: 「Macintosh HD · 可用 120 GB，共 1 TB」.
func DiskText(lang string, d app.DiskState) string {
	return locales.In(lang).Disk(engmsg.Named(lang, d.VolumeLabel, d.Volume), fmt.Sprintf("%.0f%%", UsedFraction(d)*100), format.Bytes(d.Free), format.Bytes(d.Total))
}

// GrowthSentence is a growth row's sentence, 「从周二到现在涨了 6 GB」: the growth's start is so many hours ago within a day, the weekday within a week, else the date.
func GrowthSentence(lang string, g growth.Growth, now time.Time) string {
	m, size, age := locales.In(lang), format.Bytes(g.After-g.Before), now.Sub(g.Since)
	switch {
	case age < 24*time.Hour:
		hours := max(1, int(age/time.Hour))
		if g.AtLeast {
			return m.GrowthHoursAtLeast(size, hours)
		}
		return m.GrowthHours(size, hours)
	case age < 7*24*time.Hour:
		day := g.Since.In(now.Location())
		if g.AtLeast {
			return m.GrowthWeekdayAtLeast(size, day)
		}
		return m.GrowthWeekday(size, day)
	}
	date := format.In(lang).MonthDay(g.Since, now)
	if g.AtLeast {
		return m.GrowthDateAtLeast(size, date)
	}
	return m.GrowthDate(size, date)
}

// GrowthName is a growth row's name in lang: its label, else its path with the home folder written ~, shortened in the middle.
func GrowthName(lang string, g growth.Growth, home string) string {
	if !g.Label.IsZero() {
		return engmsg.Render(lang, g.Label)
	}
	p := g.Path
	if home != "" {
		if rel, err := filepath.Rel(home, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			p = "~"
			if rel != "." {
				p += string(filepath.Separator) + rel
			}
		}
	}
	return format.TruncateMiddle(p, 48)
}

// Rule is an automatic rule as 概览 offers it under a card (以后自动处理): its label and what it does (设置 → 自动清理 says the same).
type Rule struct {
	Label, Description string
}

// RuleOf is the automatic rule id, a rules.ID, in lang; false for one 概览 does not offer.
func RuleOf(lang, id string) (Rule, bool) {
	m, title := locales.In(lang), ""
	if s, ok := rules.Lookup(rules.ID(id)); ok {
		title = engmsg.Render(lang, s.Title)
	}
	switch id {
	case "app-caches":
		return Rule{Label: title, Description: m.RuleAppCachesText()}, true
	case "installers":
		return Rule{Label: title, Description: m.RuleInstallersText()}, true
	case "build-output":
		return Rule{Label: title, Description: m.RuleBuildOutputText()}, true
	case "incomplete-downloads":
		return Rule{Label: title, Description: m.RuleDownloadsText()}, true
	}
	return Rule{}, false
}

// RuleOn reports whether the automatic rule id is on in a.
func RuleOn(a settings.AutomationSettings, id string) bool {
	switch id {
	case "app-caches":
		return a.AppCaches
	case "installers":
		return a.Installers
	case "build-output":
		return a.BuildOutput
	case "incomplete-downloads":
		return a.IncompleteDownloads
	}
	return false
}

// WithRule is a with the automatic rule id turned on.
func WithRule(a settings.AutomationSettings, id string) settings.AutomationSettings {
	switch id {
	case "app-caches":
		a.AppCaches = true
	case "installers":
		a.Installers = true
	case "build-output":
		a.BuildOutput = true
	case "incomplete-downloads":
		a.IncompleteDownloads = true
	}
	return a
}

// AnyRuleOn reports whether an automatic rule is on.
func AnyRuleOn(a settings.AutomationSettings) bool {
	return a.AppCaches || a.Installers || a.BuildOutput || a.IncompleteDownloads
}

// AutoJustRanText is the conclusion's note about the last automatic run.
func AutoJustRanText(lang string, trashed int64) string {
	return locales.In(lang).AutoRan(format.Bytes(trashed))
}

// autoRecent is how long after an automatic run 概览 still mentions it.
const autoRecent = 24 * time.Hour

// MaintenanceDueDays is the age past which a 维护 run earns a 「去维护」.
const MaintenanceDueDays = 30

// LastMaintenance is the newest 维护 run among runs (newest first), or nil.
func LastMaintenance(runs []history.Run) *history.Run {
	for i := range runs {
		if runs[i].Kind == history.KindMaintenance {
			r := runs[i]
			return &r
		}
	}
	return nil
}

// MaintenanceDue reports whether 维护 should be offered: it never ran, its end is unknown, or it ended more than MaintenanceDueDays ago.
func MaintenanceDue(run *history.Run, now time.Time) bool {
	if run == nil || run.EndedAt.IsZero() {
		return true
	}
	return now.Sub(run.EndedAt) > MaintenanceDueDays*24*time.Hour
}

// MaintenanceValue is the 维护 card's state: when it last ran, or that it never did.
func MaintenanceValue(lang string, run *history.Run, now time.Time) string {
	m, f := locales.In(lang), format.In(lang)
	if run == nil {
		return m.MaintenanceNever()
	}
	return m.MaintenanceLast(cmp.Or(f.Relative(run.EndedAt, now), f.Relative(run.StartedAt, now)))
}

// MaintenanceNote is the 维护 card's line under its state.
func MaintenanceNote(lang string, run *history.Run, due bool) string {
	m := locales.In(lang)
	switch {
	case run == nil:
		return m.MaintenanceNeverNote()
	case due:
		return m.MaintenanceDueNote(MaintenanceDueDays)
	}
	return m.MaintenanceRecentNote()
}

// FullDiskAccessNote is what Full Disk Access unlocks in Spruce, as the engines use it (systemjunk's Trash and Safari caches, the 维护 database task, 空间透视's protected folders).
func FullDiskAccessNote(lang string) string {
	return locales.In(lang).AccessOffNote(format.In(lang).Trash(), nav.Space.TitleIn(lang))
}
