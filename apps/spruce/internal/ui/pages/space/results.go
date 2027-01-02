package space

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/space/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// Tab is the results' view.
type Tab uint8

// The tabs: 空间分布 (the open folder) and 大文件.
const (
	TabMap Tab = iota
	TabLarge
)

// NoticeKind is what a notice reports.
type NoticeKind uint8

// The notices: none, and something that did not work. A move that worked shows the toast instead (TrashToast).
const (
	NoticeNone NoticeKind = iota
	NoticeError
)

// Notice is the line under the tabs after an action that did not work.
type Notice struct {
	Kind NoticeKind
	Text sentence
}

// A move to the Trash that can be undone still asks first for what is easy to move by mistake: a folder from bigFolder up or right under the scanned location, a file changed within recentFile, which may be in use, and several entries that come to bigFolder or more together.
const (
	bigFolder  = 1e9
	recentFile = time.Hour
)

// Results is the controller of a location's results: the open folder, the tab, the large files and a move to the Trash. Make it in the scope that shows them (NewResults); a newer scan of the same location moves it onto that scan (Rescanned), a scan of another location replaces it. Its methods run on the engine goroutine.
type Results struct {
	cx    *core.Scope
	ctx   context.Context
	page  *State
	svc   Service
	files Files
	moves Moves
	// scanID is the scan shown, root its location.
	scanID, root string

	Tab *core.Signal[Tab]
	// Listing is the open folder, kept while another loads; nil until the first arrives or after an error (ListingErr).
	Listing    *core.Signal[*app.SpaceListing]
	ListingErr *core.Signal[sentence]
	Fetching   *core.Signal[bool]
	// Large is the scan's large files, nil until the 大文件 tab first shows (or after an error, LargeErr).
	Large    *core.Signal[[]app.SpaceEntry]
	LargeErr *core.Signal[sentence]
	// LargeOrder is how the large files are sorted.
	LargeOrder *core.Signal[LargeOrder]
	// MapQuery is the search over the open folder, "" again in the next one opened; LargeQuery the search over the large files.
	MapQuery, LargeQuery *core.Signal[string]
	// Cursor is the row chosen in the 空间分布 list (by entryKey): the keyboard's, a pressed row's, the folder just left's or a treemap cell's.
	Cursor *base.Selection
	// Chosen are the rows chosen in the 大文件 list, to move to the Trash together.
	Chosen *base.Selection
	// List is the 空间分布 list's, for where it is scrolled to, and LargeList the 大文件 one's.
	List, LargeList *core.Ref
	// View is the results', whose rows move into place after a move to the Trash.
	View *core.Ref
	// Confirming are the entries the move to the Trash waits to be confirmed for, nil when none.
	Confirming *core.Signal[[]app.SpaceEntry]
	// Trashing is set while a move to the Trash runs, confirmed or not.
	Trashing  *core.Signal[bool]
	Notice    *core.Signal[Notice]
	RevealErr *core.Signal[sentence]

	// Ask is the dialog 这是什么？.
	Ask *Ask

	// children and large are the open folder's entries and the large files that the searches leave, as the lists show them.
	children, large *core.Memo[[]app.SpaceEntry]

	listSeq, largeSeq int
	// settle is set after a move to the Trash: the listing and the large files it asks for again move into place (kit.SettleLayout).
	settle bool
	// largeStale is set when a move to the Trash changed the large files while the 大文件 tab was not showing.
	largeStale bool
	// hues are the colours of the open folder's children (huesOf).
	hues map[string]Hue
	// positions are where the list was scrolled to in each folder left, by path, so going back up lands there again.
	positions map[string]core.ListPosition
}

// Moves is how a move to the Trash goes on around the page: whether it asks first and what it does after.
type Moves struct {
	// Undo reports whether a move can be undone from Spruce (macOS with 概览's controller, OverviewState.CanUndo): then it happens at once and the toast offers 撤销, unless it is easy to make by mistake (needsCare); otherwise it is confirmed first.
	Undo func() bool
	// Bump runs after every move (the Trash's size changed).
	Bump func()
	// Toast shows the toast after a move that moved something.
	Toast func(store.Toast)
}

// NewResults makes the controller of the scan sum in cx and opens where the page left the results of its location, at its root the first time.
func NewResults(cx *core.Scope, page *State, sum app.SpaceSummary, files Files, moves Moves, ask *Ask) *Results {
	at := place{root: sum.Root.Path}
	if page.place.root == sum.Root.Path {
		at = page.place
	}
	page.place = at
	r := &Results{cx: cx, ctx: cx.Context(), page: page, svc: page.svc, files: files, moves: moves, Ask: ask, scanID: sum.ScanID, root: sum.Root.Path,
		Tab:        core.NewSignal(cx, at.tab),
		Listing:    core.NewSignalFunc[*app.SpaceListing](cx, nil, nil),
		ListingErr: core.NewSignalFunc[sentence](cx, nil, nil),
		Fetching:   core.NewSignal(cx, false),
		Large:      core.NewSignalFunc[[]app.SpaceEntry](cx, nil, nil),
		LargeErr:   core.NewSignalFunc[sentence](cx, nil, nil),
		LargeOrder: core.NewSignal(cx, LargeBySize),
		MapQuery:   core.NewSignal(cx, ""),
		LargeQuery: core.NewSignal(cx, ""),
		Cursor:     base.NewSelection(cx, false),
		Chosen:     base.NewSelection(cx, true),
		List:       new(core.Ref),
		LargeList:  new(core.Ref),
		View:       new(core.Ref),
		Confirming: core.NewSignalFunc[[]app.SpaceEntry](cx, nil, nil),
		Trashing:   core.NewSignal(cx, false),
		Notice:     core.NewSignalFunc(cx, Notice{}, nil),
		RevealErr:  core.NewSignalFunc[sentence](cx, nil, nil),
		positions:  map[string]core.ListPosition{},
	}
	r.children = core.NewMemoFunc(cx, func() []app.SpaceEntry {
		l := r.Listing.Get()
		if l == nil {
			return nil
		}
		return Matching(l.Children, r.MapQuery.Get(), l.Entry.Path)
	}, nil)
	r.large = core.NewMemoFunc(cx, func() []app.SpaceEntry {
		return r.LargeOrder.Get().sort(Matching(r.Large.Get(), r.LargeQuery.Get(), r.root))
	}, nil)
	// A row the list no longer shows is no longer chosen, so nothing out of sight is ever moved.
	cx.Effect(func() {
		if shown := r.children.Get(); r.Listing.Get() != nil {
			cx.Untrack(func() { keepShown(r.Cursor, shown) })
		}
	})
	cx.Effect(func() {
		if shown := r.large.Get(); r.Large.Get() != nil {
			cx.Untrack(func() { keepShown(r.Chosen, shown) })
		}
	})
	if at.folder != "" {
		r.openPath(at.folder)
	} else {
		r.open(sum.Root.ID)
	}
	if at.tab == TabLarge {
		r.loadLarge()
	}
	cx.Effect(func() {
		next := place{root: r.root, folder: page.place.folder, tab: r.Tab.Get()}
		if l := r.Listing.Get(); l != nil {
			next.folder = l.Entry.Path
		}
		page.place = next
	})
	return r
}

// keepShown takes the rows that are not among shown out of sel.
func keepShown(sel *base.Selection, shown []app.SpaceEntry) {
	keepKeys(sel, func(key any) bool {
		return slices.ContainsFunc(shown, func(e app.SpaceEntry) bool { return entryKey(e) == key })
	})
}

// keepKeys takes the rows keep refuses out of sel, the keyboard's row staying where it is.
func keepKeys(sel *base.Selection, keep func(key any) bool) {
	keys := sel.Keys()
	kept := slices.DeleteFunc(slices.Clone(keys), func(k any) bool { return !keep(k) })
	if len(kept) < len(keys) {
		sel.SetRange(sel.Anchor(), sel.Cursor(), kept...)
	}
}

// Rescanned moves the results onto sum, a newer scan of their location: the folder open stays open, or the nearest folder above it the scan holds, and the large files are asked for again.
func (r *Results) Rescanned(sum app.SpaceSummary) {
	r.scanID = sum.ScanID
	r.openPath(r.folder())
	if r.Tab.GetUntracked() == TabLarge {
		r.loadLarge()
	} else {
		r.largeStale = true
	}
}

// folder is the path of the folder open, or asked for while none shows.
func (r *Results) folder() string {
	if l := r.Listing.GetUntracked(); l != nil {
		return l.Entry.Path
	}
	if f := r.page.place.folder; f != "" {
		return f
	}
	return r.root
}

// reload asks for the folder shown again.
func (r *Results) reload() {
	if l := r.Listing.GetUntracked(); l != nil {
		r.open(l.Entry.ID)
		return
	}
	r.openPath(r.folder())
}

// open asks for the folder id of the scan shown.
func (r *Results) open(id int) {
	scanID := r.scanID
	r.loadListing(func() (app.SpaceListing, error) { return r.svc.Children(scanID, id) })
}

// openPath asks for the folder at path of the scan shown, or the nearest one above it the scan holds.
func (r *Results) openPath(path string) {
	scanID := r.scanID
	r.loadListing(func() (app.SpaceListing, error) { return r.svc.Folder(scanID, path) })
}

// loadListing asks for a folder with fetch; only the latest answer counts, and the folder shown stays until it comes. Before leaving a folder the list's position in it is kept, and the list then lands where it should in the folder that came (land).
func (r *Results) loadListing(fetch func() (app.SpaceListing, error)) {
	r.listSeq++
	seq := r.listSeq
	r.Fetching.Set(true)
	async.Do(r.cx, r.ctx, func(context.Context) (app.SpaceListing, error) { return fetch() },
		func(l app.SpaceListing, err error) {
			if seq != r.listSeq {
				return
			}
			r.Fetching.Set(false)
			if err != nil {
				r.Listing.Set(nil)
				r.ListingErr.Set(errorSentence(err))
				return
			}
			r.ListingErr.Set(nil)
			prev := r.Listing.GetUntracked()
			if r.settle {
				r.settle = false
				if prev != nil && prev.Entry.Path == l.Entry.Path {
					kit.SettleLayout(r.cx, r.View)
				}
			}
			if prev != nil && prev.Entry.Path != l.Entry.Path {
				// The list's place among the rows a search left says nothing about the whole folder.
				if pos, ok := r.List.ListPosition(); ok && r.MapQuery.GetUntracked() == "" {
					r.positions[prev.Entry.Path] = pos
				} else {
					delete(r.positions, prev.Entry.Path)
				}
				r.MapQuery.Set("")
				r.hues = nil
			}
			r.hues = huesOf(l.Children, r.hues)
			r.Listing.Set(&l)
			if prev != nil {
				r.land(prev.Entry.Path, l)
			}
		})
}

// Hue is the colour of e, a child of the open folder.
func (r *Results) Hue(e app.SpaceEntry) Hue { return r.hues[entryKey(e)] }

// land puts the list where it belongs in the folder l, opened from the folder at from: back up where it was in a folder above, the row of the folder just left chosen; at the top in a folder further down. The same folder again (a move, a rescan) stays where it is.
func (r *Results) land(from string, l app.SpaceListing) {
	to := l.Entry.Path
	switch {
	case from == to:
		return
	case within(from, to):
		left := slices.IndexFunc(l.Children, func(c app.SpaceEntry) bool { return c.Kind == app.SpaceDir && within(from, c.Path) })
		if left >= 0 {
			r.Cursor.Set(entryKey(l.Children[left]))
		}
		if pos, ok := r.positions[to]; ok {
			r.List.ScrollToIndexAt(pos.Index, 0, -pos.Offset, false)
		} else if left >= 0 {
			r.List.ScrollToIndexAt(left, 0.5, 0, false)
		}
	default:
		r.Cursor.Clear()
		r.List.ScrollToIndex(0, false)
	}
}

// within reports whether path is dir or inside it.
func within(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, strings.TrimSuffix(dir, string(filepath.Separator))+string(filepath.Separator))
}

// loadLarge asks for the large files.
func (r *Results) loadLarge() {
	r.largeSeq++
	seq, scanID := r.largeSeq, r.scanID
	r.largeStale = false
	async.Do(r.cx, r.ctx, func(context.Context) ([]app.SpaceEntry, error) { return r.svc.LargeFiles(scanID) },
		func(files []app.SpaceEntry, err error) {
			if seq != r.largeSeq {
				return
			}
			if err != nil {
				r.Large.Set(nil)
				r.LargeErr.Set(errorSentence(err))
				return
			}
			r.LargeErr.Set(nil)
			r.Large.Set(files)
		})
}

// SetTab shows tab, asking for the large files whenever 大文件 shows without them (the first time, after an error) or a move changed them.
func (r *Results) SetTab(t Tab) {
	r.Tab.Set(t)
	if t == TabLarge && (r.largeStale || r.Large.GetUntracked() == nil) {
		r.loadLarge()
	}
}

// Open opens the folder e on the 空间分布 tab.
func (r *Results) Open(e app.SpaceEntry) {
	r.Notice.Set(Notice{})
	r.SetTab(TabMap)
	r.open(e.ID)
}

// OpenParent opens the folder holding e on the 空间分布 tab (a large file's location).
func (r *Results) OpenParent(e app.SpaceEntry) {
	r.Notice.Set(Notice{})
	r.SetTab(TabMap)
	r.openPath(filepath.Dir(e.Path))
}

// Up opens the folder above the open one on the 空间分布 tab, if there is one; it reports whether it did.
func (r *Results) Up() bool {
	l := r.Listing.GetUntracked()
	if r.Tab.GetUntracked() != TabMap || l == nil || len(l.Ancestors) < 2 {
		return false
	}
	r.Open(l.Ancestors[len(l.Ancestors)-2])
	return true
}

// Highlight chooses e's row in the 空间分布 list and scrolls it to the middle of the list (a treemap cell pressed). A search that hides the row is cleared.
func (r *Results) Highlight(e app.SpaceEntry) {
	if r.Listing.GetUntracked() == nil {
		return
	}
	key := entryKey(e)
	same := func(c app.SpaceEntry) bool { return entryKey(c) == key }
	if !slices.ContainsFunc(r.children.GetUntracked(), same) {
		r.MapQuery.Set("")
	}
	if i := slices.IndexFunc(r.children.GetUntracked(), same); i >= 0 {
		r.Cursor.Set(key)
		r.List.ScrollToIndexAt(i, 0.5, 0, true)
	}
}

// Reveal shows e in Finder or Explorer.
func (r *Results) Reveal(e app.SpaceEntry) {
	r.RevealErr.Set(nil)
	async.Do(r.cx, r.ctx, func(ctx context.Context) (struct{}, error) { return struct{}{}, r.files.Reveal(ctx, e.Path) },
		func(_ struct{}, err error) {
			if err != nil {
				r.RevealErr.Set(errorSentence(err))
			}
		})
}

// CanPreview reports whether the system can preview entries: regular files only, where it has a preview; reading it subscribes.
func (r *Results) CanPreview(entries ...app.SpaceEntry) bool {
	return len(entries) > 0 && !slices.ContainsFunc(entries, func(e app.SpaceEntry) bool { return e.Kind != app.SpaceFile }) && desktop.CanQuickLook(r.cx)
}

// Preview shows the files entries in the system's preview, the first of them first; one that went since the scan says so.
func (r *Results) Preview(entries ...app.SpaceEntry) {
	if !core.Untracked(r.cx, func() bool { return r.CanPreview(entries...) }) {
		return
	}
	r.Notice.Set(Notice{})
	if !desktop.QuickLook(r.cx, pathsOf(entries), 0) {
		r.Notice.Set(Notice{Kind: NoticeError, Text: func(lang string) string { return locales.In(lang).PreviewFailed(EntryLabel(lang, entries[0])) }})
	}
}

// Copy puts entries on the clipboard as files, as copying them in the file manager does.
func (r *Results) Copy(entries ...app.SpaceEntry) {
	if len(entries) == 0 {
		return
	}
	r.Notice.Set(Notice{})
	r.cx.WriteClipboardFiles(pathsOf(entries), func(err error) {
		if err != nil {
			r.Notice.Set(Notice{Kind: NoticeError, Text: say(locales.Messages.CopyFailed)})
		}
	})
}

// pathsOf are the paths of entries.
func pathsOf(entries []app.SpaceEntry) []string {
	paths := make([]string, len(entries))
	for i, e := range entries {
		paths[i] = e.Path
	}
	return paths
}

// Can reports whether the page's command c can run on what is chosen; reading it subscribes. An entry the page may not move can still be shown, previewed and copied.
func (r *Results) Can(c nav.Command) bool {
	large := r.Tab.Get() == TabLarge
	chosen := r.chosen()
	movable := func(e app.SpaceEntry) bool { return e.Locked.IsZero() }
	switch c {
	case nav.CommandOpen:
		return len(chosen) == 1 && chosen[0].Kind == app.SpaceDir
	case nav.CommandReveal:
		return len(chosen) == 1
	case nav.CommandPreview:
		return r.CanPreview(chosen...)
	case nav.CommandAsk:
		return len(chosen) == 1 && r.Ask.Can(chosen[0])
	case nav.CommandTrash:
		return !r.Busy() && slices.ContainsFunc(chosen, movable)
	case nav.CommandUp:
		l := r.Listing.Get()
		return !large && l != nil && len(l.Ancestors) >= 2
	case nav.CommandCopy:
		return len(chosen) > 0
	case nav.CommandSelectAll:
		return large && slices.ContainsFunc(r.large.Get(), movable)
	}
	return false
}

// OpenChosen opens the folder chosen.
func (r *Results) OpenChosen() {
	if chosen := r.ChosenRows(); len(chosen) == 1 && chosen[0].Kind == app.SpaceDir {
		r.Open(chosen[0])
	}
}

// RevealChosen shows the entry chosen in Finder or Explorer.
func (r *Results) RevealChosen() {
	if chosen := r.ChosenRows(); len(chosen) == 1 {
		r.Reveal(chosen[0])
	}
}

// AskAbout opens 这是什么？ for e, without what an earlier Reveal said, which the dialog shows too.
func (r *Results) AskAbout(e app.SpaceEntry) {
	r.RevealErr.Set(nil)
	r.Ask.Open(e)
}

// CloseAsk closes 这是什么？, and with it what its Reveal said.
func (r *Results) CloseAsk() {
	r.RevealErr.Set(nil)
	r.Ask.Close()
}

// AskChosen opens 这是什么？ for the entry chosen.
func (r *Results) AskChosen() {
	if chosen := r.ChosenRows(); len(chosen) == 1 {
		r.AskAbout(chosen[0])
	}
}

// SelectAll chooses every large file the list shows that can be moved.
func (r *Results) SelectAll() {
	if r.Tab.GetUntracked() != TabLarge {
		return
	}
	var keys []any
	for _, e := range r.large.GetUntracked() {
		if e.Locked.IsZero() {
			keys = append(keys, entryKey(e))
		}
	}
	if len(keys) > 0 {
		r.Chosen.Set(keys...)
	}
}

// dropLocked takes the large files that cannot be moved out of several chosen together (the list's own Mod+A, a range), as their rows have no checkbox; one of them pressed alone stays chosen, to be shown or copied.
func (r *Results) dropLocked() {
	if r.Chosen.Len() < 2 {
		return
	}
	files := r.large.GetUntracked()
	keepKeys(r.Chosen, func(key any) bool {
		return slices.ContainsFunc(files, func(e app.SpaceEntry) bool { return e.Locked.IsZero() && entryKey(e) == key })
	})
}

// chosen are the rows chosen in the list that shows, among the ones a search leaves; reading it subscribes.
func (r *Results) chosen() []app.SpaceEntry {
	entries, sel := r.children, r.Cursor
	if r.Tab.Get() == TabLarge {
		entries, sel = r.large, r.Chosen
	}
	var out []app.SpaceEntry
	for _, e := range entries.Get() {
		if !IsGroup(e) && sel.Has(entryKey(e)) {
			out = append(out, e)
		}
	}
	return out
}

// ChosenRows are the rows chosen in the list that shows, those that cannot be moved included, without subscribing.
func (r *Results) ChosenRows() []app.SpaceEntry { return core.Untracked(r.cx, r.chosen) }

// Menu is the context menu of e, a cell or a row: 打开 for a folder, 快速查看 for a file where the system has a preview, 在访达中显示, 拷贝路径, 这是什么？ where a tool can say, and 移到废纸篓, which goes through RequestTrash; for an entry that cannot be moved the item is disabled and the reason follows it.
func (r *Results) Menu(cx *core.Scope, e app.SpaceEntry) []desktop.MenuItem {
	if IsGroup(e) {
		return nil
	}
	lang := core.Untracked(cx, func() string { return i18n.Language(cx) })
	t, names := locales.In(lang), format.In(lang)
	var items []desktop.MenuItem
	if e.Kind == app.SpaceDir {
		items = append(items, desktop.MenuItem{Label: t.Open(), OnSelect: func() { r.Open(e) }})
	}
	if core.Untracked(cx, func() bool { return r.CanPreview(e) }) {
		items = append(items, desktop.MenuItem{Label: t.QuickLook(), OnSelect: func() { r.Preview(e) }})
	}
	items = append(items, desktop.MenuItem{Label: t.ShowIn(names.FileManager()), OnSelect: func() { r.Reveal(e) }}, kit.CopyPathItem(cx, e.Path))
	if core.Untracked(cx, func() bool { return r.Ask.Can(e) }) {
		items = append(items, desktop.MenuItem{Label: t.WhatIsThis(), OnSelect: func() { r.AskAbout(e) }})
	}
	items = append(items, desktop.MenuItem{Separator: true})
	trash := desktop.MenuItem{Label: t.MoveToTrash(names.Trash()), Disabled: !e.Locked.IsZero() || r.busy(), OnSelect: func() { r.RequestTrash(e) }}
	items = append(items, trash)
	if !e.Locked.IsZero() {
		items = append(items, desktop.MenuItem{Label: engmsg.Render(lang, e.Locked), Disabled: true})
	}
	return items
}

// Selected are the entries the keyboard's move to the Trash (Mod+Backspace) takes: the 空间分布 list's chosen row, or the 大文件 rows chosen.
func (r *Results) Selected() []app.SpaceEntry {
	if r.Tab.GetUntracked() == TabLarge {
		return core.Untracked(r.cx, r.ChosenEntries)
	}
	return r.ChosenRows()
}

// ChosenEntries are the large files chosen that can be moved, largest first, among the ones the search leaves; reading it subscribes.
func (r *Results) ChosenEntries() []app.SpaceEntry {
	var out []app.SpaceEntry
	for _, e := range r.large.Get() {
		if e.Locked.IsZero() && r.Chosen.Has(entryKey(e)) {
			out = append(out, e)
		}
	}
	return LargeBySize.sort(out)
}

// revealChosen keeps the large file chosen last in view as the bar under the list takes some of its height.
func (r *Results) revealChosen() {
	i := slices.IndexFunc(r.large.GetUntracked(), func(e app.SpaceEntry) bool { return any(entryKey(e)) == r.Chosen.Cursor() })
	if i < 0 {
		return
	}
	r.LargeList.Measure(func(frame, _ core.Bounds, ok bool) {
		at, listed := r.LargeList.ListPosition()
		if !ok || !listed {
			return
		}
		if below := core.Points((i-at.Index+1)*rowHeight+listPadding) - at.Offset - frame.Size.Height; below > 0 {
			r.LargeList.ScrollBy(core.Point{Y: below})
		}
	})
}

// Busy reports whether a move to the Trash or a scan runs, while the rows' buttons are dimmed and nothing more can be moved (the service refuses a move during a scan); reading it subscribes.
func (r *Results) Busy() bool { return r.Trashing.Get() || r.page.Scanning.Get() != nil }

// busy is Busy without subscribing.
func (r *Results) busy() bool {
	return r.Trashing.GetUntracked() || r.page.Scanning.GetUntracked() != nil
}

// RequestTrash moves entries to the Trash at once when the move can be undone and nothing in it is easy to make by mistake (needsCare), else asks to confirm it; an entry the page may not move says why instead. Nothing happens while the page is busy (Busy), as the dimmed buttons show.
func (r *Results) RequestTrash(entries ...app.SpaceEntry) {
	if len(entries) == 0 || r.busy() {
		return
	}
	if e := entries[0]; len(entries) == 1 && !e.Locked.IsZero() {
		r.Notice.Set(Notice{Kind: NoticeError, Text: func(lang string) string {
			return locales.In(lang).Locked(EntryLabel(lang, e), engmsg.Render(lang, e.Locked))
		}})
		return
	}
	entries = slices.DeleteFunc(slices.Clone(entries), func(e app.SpaceEntry) bool { return !e.Locked.IsZero() || IsGroup(e) })
	r.Notice.Set(Notice{})
	now := time.Now()
	if r.undoable() && !bulky(entries) && !slices.ContainsFunc(entries, func(e app.SpaceEntry) bool { return r.needsCare(e, now) }) {
		r.trash(entries)
		return
	}
	r.Confirming.Set(entries)
}

// undoable reports whether a move can be undone from Spruce.
func (r *Results) undoable() bool { return r.moves.Undo != nil && r.moves.Undo() }

// needsCare reports whether moving e asks first even where it can be undone: a folder from bigFolder up or right under the scanned location, or a file changed within recentFile of now.
func (r *Results) needsCare(e app.SpaceEntry, now time.Time) bool {
	switch e.Kind {
	case app.SpaceDir:
		return e.Size >= bigFolder || filepath.Dir(e.Path) == filepath.Clean(r.root)
	case app.SpaceFile:
		return !e.ModTime.IsZero() && now.Sub(e.ModTime) < recentFile
	}
	return false
}

// bulky reports whether entries are several that come to bigFolder or more together, as many large files chosen at once do.
func bulky(entries []app.SpaceEntry) bool {
	if len(entries) < 2 {
		return false
	}
	var size int64
	for _, e := range entries {
		size += e.Size
	}
	return size >= bigFolder
}

// ConfirmMessage is what the confirmation says in lang about entries: what moves and how much, a file changed lately, and how to get it back.
func (r *Results) ConfirmMessage(lang string, entries []app.SpaceEntry, now time.Time) string {
	t, trash := locales.In(lang), format.In(lang).Trash()
	var size int64
	recent := 0
	var changed time.Time
	for _, e := range entries {
		size += e.Size
		if e.Kind == app.SpaceFile && r.needsCare(e, now) {
			recent++
			changed = e.ModTime
		}
	}
	move := t.ConfirmItems(len(entries), format.Bytes(size), trash)
	if len(entries) == 1 {
		move = t.ConfirmItem(EntryLabel(lang, entries[0]), format.Bytes(size), trash)
	}
	back := t.CanRestore(trash)
	if r.undoable() {
		back = t.CanUndo()
	}
	switch {
	case recent == 1 && len(entries) == 1:
		if d := now.Sub(changed); d >= 0 && d < time.Minute {
			return t.ConfirmThree(move, t.RecentItemNow(), back)
		}
		return t.ConfirmThree(move, t.RecentItem(format.In(lang).Relative(changed, now)), back)
	case recent > 0:
		return t.ConfirmThree(move, t.RecentFiles(recent), back)
	}
	return t.ConfirmTwo(move, back)
}

// CancelTrash closes the confirmation.
func (r *Results) CancelTrash() {
	if !r.Trashing.GetUntracked() {
		r.Confirming.Set(nil)
	}
}

// ConfirmTrash moves the entries waiting for confirmation to the Trash.
func (r *Results) ConfirmTrash() {
	if entries := r.Confirming.GetUntracked(); len(entries) > 0 {
		r.trash(entries)
	}
}

// unchoose takes paths out of the large files chosen, keeping the others chosen.
func (r *Results) unchoose(paths []string) {
	keys := r.Chosen.Keys()
	kept := slices.DeleteFunc(r.Chosen.Keys(), func(k any) bool { return slices.Contains(paths, k.(string)) })
	if len(kept) < len(keys) {
		r.Chosen.Set(kept...)
	}
}

// trash moves entries to the Trash in one call, one move at a time, then corrects the sizes the page shows and says what happened: the toast when something moved, the notice when nothing did.
func (r *Results) trash(entries []app.SpaceEntry) {
	if r.Trashing.GetUntracked() || len(entries) == 0 {
		return
	}
	undo := r.undoable()
	r.Trashing.Set(true)
	scanID := r.scanID
	paths := make([]string, len(entries))
	for i, e := range entries {
		paths[i] = e.Path
	}
	async.Do(r.cx, r.ctx, func(ctx context.Context) (app.SpaceTrashResult, error) {
		return r.svc.Trash(ctx, scanID, paths)
	}, func(res app.SpaceTrashResult, err error) {
		r.Trashing.Set(false)
		r.Confirming.Set(nil)
		if err != nil {
			r.Notice.Set(Notice{Kind: NoticeError, Text: errorSentence(err)})
			return
		}
		r.unchoose(paths)
		r.settle = true
		r.page.trashed(scanID, res.Root)
		r.page.Moved(res.RunID)
		r.reload()
		if r.Tab.GetUntracked() == TabLarge {
			r.loadLarge()
		} else {
			r.largeStale = true
		}
		if r.moves.Bump != nil {
			r.moves.Bump()
		}
		if res.Items > 0 {
			if r.moves.Toast != nil {
				r.moves.Toast(TrashToast(core.Untracked(r.cx, func() string { return i18n.Language(r.cx) }), res, undo))
			}
			return
		}
		r.Notice.Set(Notice{Kind: NoticeError, Text: func(lang string) string {
			t := locales.In(lang)
			reason := t.ReasonUnknown()
			if len(res.Failed) > 0 {
				reason = engmsg.Render(lang, res.Failed[0].Reason)
			}
			if len(entries) > 1 {
				return t.NoneMoved(len(entries), reason)
			}
			return t.NotMoved(EntryLabel(lang, entries[0]), reason)
		}})
	})
}
