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

// FoundSoFar is what a running check has found in all sources.
func FoundSoFar(p cleanup.Progress) int64 {
	var n int64
	for _, s := range p.Sources {
		n += s.Bytes
	}
	return n
}

// ConclusionSub is the line under the figure: how many cards, how much of them goes to the Trash first, how much (commands, CleanAll.Commands) the button under it leaves to a card of its own, and how much of the tool caches were used within a day.
func ConclusionSub(lang string, recs []advice.Recommendation, commands int64, now time.Time) string {
	var recent, trashed int64
	for _, r := range recs {
		if r.Action == advice.ActionTrash {
			trashed += r.Bytes
		} else if strings.HasPrefix(r.ID, "tool-") && r.ReasonTimeKind == advice.TimeRelative && !r.ReasonTime.IsZero() && now.Sub(r.ReasonTime) < 24*time.Hour && !r.ReasonTime.After(now) {
			recent += r.Bytes
		}
	}
	m := locales.In(lang)
	parts := []string{m.Suggestions(len(recs))}
	if trashed > 0 {
		parts = append(parts, m.TrashedFirst(format.Bytes(trashed), format.In(lang).Trash()))
	}
	if commands > 0 {
		parts = append(parts, m.CommandApart(format.Bytes(commands)))
	}
	if recent > 0 {
		parts = append(parts, m.RecentTools(format.Bytes(recent)))
	}
	return strings.Join(parts, " · ")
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
	t.Recycled = !canUndo && res.Trashed > 0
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

// CleanAll is what 全部清理 cleans: the checked items of every card in one selection over the cards' categories, each once, merged in the cards' order. A tool's command is left out: it runs a program, which its own card asks about; Commands is how much those checked would free. Cards are the cards with something in it.
type CleanAll struct {
	Categories []cleanup.Category
	Sel        cleanflow.Selection
	Cards      []string
	Commands   int64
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
			if c.Command != "" {
				for _, it := range c.Items {
					if _, checked := ids[it.ID]; checked {
						all.Commands += it.Size
					}
				}
				continue
			}
			if len(ids) == 0 {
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

// sourceOf is the source of a merged category: Category.Source, else the prefix of its ID.
func sourceOf(c cleanup.Category) string {
	if c.Source != "" {
		return c.Source
	}
	src, _, _ := strings.Cut(c.ID, ":")
	return src
}

// Browse is one source's card of 按类别查看. The Trash counts in none of it: it has its own row under the disk.
type Browse struct {
	Source string
	// Bytes and Items are everything the source found.
	Bytes int64
	Items int
	// RecItems and RecBytes are the source's share of the cards.
	RecItems int
	RecBytes int64
	// HeldItems and HeldBytes are what the check found but left unchecked or holds, for the user to judge.
	HeldItems int
	HeldBytes int64
	// Failed is set when the source's check failed, and Error is why, zero when it gave no reason.
	Failed bool
	Error  msg.Msg
}

// BrowseOf splits a result by source, in Sources order.
func BrowseOf(r app.OverviewResult) []Browse {
	out := make([]Browse, len(Sources))
	at := map[string]*Browse{}
	for i, id := range Sources {
		out[i].Source = string(id)
		at[string(id)] = &out[i]
	}
	type found struct {
		source string
		size   int64
	}
	byRef := map[advice.ItemRef]found{}
	for _, c := range r.Scan.Categories {
		b := at[sourceOf(c)]
		if b == nil || c.Kind == cleanup.KindTrash || c.ID == trashCategory {
			continue
		}
		b.Bytes += c.Size
		b.Items += len(c.Items)
		for _, it := range c.Items {
			byRef[advice.ItemRef{CategoryID: c.ID, ItemID: it.ID}] = found{b.Source, it.Size}
			if (!c.Selected && !it.Selected) || !it.Hold.IsZero() {
				b.HeldItems++
				b.HeldBytes += it.Size
			}
		}
	}
	for _, s := range r.Scan.Sources {
		if b := at[s.ID]; b != nil && s.Status == cleanup.SourceFailed {
			b.Failed, b.Error = true, s.Error
		}
	}
	for _, rec := range r.Recommendations {
		for _, ref := range rec.Items {
			if f, ok := byRef[ref]; ok {
				at[f.source].RecItems++
				at[f.source].RecBytes += f.size
			}
		}
	}
	return out
}

// BrowseNotes are the lines under a browse card's size: what the cards take of it and what is left to the user, or how many items there are when neither says anything, or why it could not be checked.
func BrowseNotes(lang string, b Browse) []string {
	m := locales.In(lang)
	if b.Failed {
		return []string{failureText(lang, b.Error)}
	}
	if b.Items == 0 {
		return []string{m.BrowseNothing()}
	}
	var out []string
	if b.RecItems > 0 {
		out = append(out, m.BrowseSuggested(b.RecItems, format.Bytes(b.RecBytes)))
	}
	if b.HeldItems > 0 {
		out = append(out, m.BrowseReview(b.HeldItems, format.Bytes(b.HeldBytes)))
	}
	if len(out) == 0 {
		return []string{m.Items(b.Items)}
	}
	return out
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

// PartOf is the share of d's volume that bytes are.
func PartOf(d app.DiskState, bytes int64) float64 {
	if d.Total <= 0 {
		return 0
	}
	return float64(bytes) / float64(d.Total)
}

// usedPercent is how much of d's volume is in use, as the disk row writes it.
func usedPercent(d app.DiskState) string { return fmt.Sprintf("%.0f%%", UsedFraction(d)*100) }

// DiskMeterText is what the disk's meter is read out as: how much is used and, when the cards would free something, about how much of it.
func DiskMeterText(lang string, d app.DiskState, freeable int64) string {
	if freeable <= 0 {
		return usedPercent(d)
	}
	return locales.In(lang).DiskFreeable(usedPercent(d), format.Bytes(freeable))
}

// DiskText is the disk row: 「Macintosh HD · 可用 120 GB，共 1 TB」.
func DiskText(lang string, d app.DiskState) string {
	return locales.In(lang).Disk(engmsg.Named(lang, d.VolumeLabel, d.Volume), usedPercent(d), format.Bytes(d.Free), format.Bytes(d.Total))
}

// GrowthPeriod is since when a location grew: so many hours within a day, the weekday within a week, else the date.
func GrowthPeriod(lang string, g growth.Growth, now time.Time) string {
	m, age := locales.In(lang), now.Sub(g.Since)
	switch {
	case age < 24*time.Hour:
		return m.GrowthHours(max(1, int(age/time.Hour)))
	case age < 7*24*time.Hour:
		return m.GrowthWeekday(g.Since.In(now.Location()))
	}
	return m.GrowthDate(format.In(lang).MonthDay(g.Since, now))
}

// GrowthFigure is by how much a location grew, at least when part of it could not be measured.
func GrowthFigure(lang string, g growth.Growth) string {
	size := "+" + format.Bytes(g.After-g.Before)
	if g.AtLeast {
		return locales.In(lang).GrowthAtLeast(size)
	}
	return size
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

// MaintenanceValue is the 维护 row's state: when it last ran, or that it never did.
func MaintenanceValue(lang string, run *history.Run, now time.Time) string {
	m, f := locales.In(lang), format.In(lang)
	if run == nil {
		return m.MaintenanceNever()
	}
	return m.MaintenanceLast(cmp.Or(f.Relative(run.EndedAt, now), f.Relative(run.StartedAt, now)))
}

// MaintenanceNote says why 维护 is offered.
func MaintenanceNote(lang string, run *history.Run) string {
	if run == nil {
		return locales.In(lang).MaintenanceNeverNote()
	}
	return locales.In(lang).MaintenanceDueNote(MaintenanceDueDays)
}

// FullDiskAccessNote is what Full Disk Access unlocks in Spruce, as the engines use it (systemjunk's Trash and Safari caches, the 维护 database task, 空间透视's protected folders).
func FullDiskAccessNote(lang string) string {
	return locales.In(lang).AccessOffNote(format.In(lang).Trash(), nav.Space.TitleIn(lang))
}
