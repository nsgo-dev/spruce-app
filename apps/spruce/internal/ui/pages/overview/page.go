// Package overview is 概览, the app's home: the conclusion of the latest check (「预计可释放 18.7 GB」), the recommendation cards to act on one at a time, what needs the user's judgement, the Trash, the three sources to drill into, what grew and the other checks. Its state and actions come from 概览's controller through store.Overview; the page never scans or cleans on its own.
package overview

import (
	"cmp"
	"context"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/advice"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/engine/scancache"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/cleanflow"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/overview/locales"
	"spruce/apps/spruce/internal/ui/shared"
	"spruce/apps/spruce/internal/ui/store"
)

// shownCards is how many cards show before 再显示 {n} 条建议.
const shownCards = 5

// leaveTime is how long a card that was acted on takes to go.
const leaveTime = 200 * time.Millisecond

// stopArmed is how long the header's 停止检查 waits after it shows before it takes a press, about a double click's interval: the second press of a double press on 重新检查 does not stop the check the first one started.
const stopArmed = 500 * time.Millisecond

// view is which body the page shows.
type view uint8

const (
	// viewResult is a result, being checked again or not (states B to F with a result).
	viewResult view = iota
	// viewProgress is the first check, with no result yet (state A).
	viewProgress
	// viewFailed is a failed check with no result (state F).
	viewFailed
	// viewStopped is no result and no check (state G).
	viewStopped
	// viewLoading is before the controller has answered.
	viewLoading
)

// viewOf is the body for st.
func viewOf(st app.OverviewState) view {
	switch {
	case st.Result != nil:
		return viewResult
	case st.Phase == app.OverviewChecking:
		return viewProgress
	case !st.Error.IsZero():
		return viewFailed
	}
	return viewStopped
}

// heldCard is a card the page acted on, kept in its place until the action ends and then, once the result no longer has it, while it goes.
type heldCard struct {
	rec       advice.Recommendation
	index     int
	checkedAt time.Time
	released  bool
	leaving   bool
}

// page is the state the page's parts share.
type page struct {
	cx *core.Scope
	// checkRef is the storage card's button that checks, and keyed is set once the keyboard pressed it: the header's button, which takes its place, takes its focus.
	checkRef *core.Ref
	keyed    bool
	// ctx is the page's context, taken as it is made: work for the whole page (a card's clean) ends with the page, not with the part that started it.
	ctx    context.Context
	stores *store.Stores
	ov     *store.Overview
	nav    *nav.Navigator
	deps   Deps
	// kept and choice are what the page keeps in the app's scope: its own, and what is checked, which the drill-down views share.
	kept   *kept
	choice *cleanflow.Kept
	ref    *core.Ref
	// active is the card whose action runs, or emptyTrash, "" for none: one thing at a time.
	active *core.Signal[string]
	// checkErr is why the last 重新检查 or 开始检查 was refused.
	checkErr *core.Signal[error]
	// more shows every card.
	more *core.Signal[bool]
	// focus is the card GoOverviewCard asked for, until it is shown.
	focus *core.Signal[string]
	held  *core.Signal[map[string]heldCard]
	// dialog is the confirmation open, nil for none. It is written in the language of the part that asked, which a change of language makes again and which takes it away as it goes (asker).
	dialog *core.Signal[*kit.ConfirmDialog]
	// now is the clock the times read, moved every minute.
	now *core.Signal[time.Time]
	// autoSeen is the automatic run told already: 概览 tells one once per app (seenAuto).
	autoSeen *core.Signal[time.Time]
	reduce   func() bool
	// muted is where the user turned on something that notifies while the system lets no notification of Spruce through: lowDiskOffer or a card's ID, "" for nowhere.
	muted *core.Signal[string]
}

// lowDiskOffer is page.muted for 开启提醒 in the disk row.
const lowDiskOffer = "\x00low-disk"

// askToNotify asks for the notifications what the user turned on at where sends; the system prompts only the first time.
func (p *page) askToNotify(where string) {
	p.cx.RequestNotificationPermission(func(got core.NotificationPermission) {
		p.muted.Set("")
		if got == core.NotificationsDenied {
			p.muted.Set(where)
		}
	})
}

// mutedLine says at where that what was turned on cannot notify.
func (p *page) mutedLine(where, text string) core.Node {
	return shared.NotifyBlocked{Text: text, When: func() bool { return p.muted.Get() == where }, TestID: "notify-blocked"}
}

// seenAuto is, by the app's store.Overview, the automatic run 概览 told: a page opened again does not tell it again.
var seenAuto sync.Map

// emptyTrash is page.active while the Trash is emptied, and cleanAllID while 全部清理 runs.
const (
	emptyTrash = "\x00trash"
	cleanAllID = "\x00all"
)

// lang is the language the page shows; what reads it follows a change.
func (p *page) lang() string { return i18n.Language(p.cx) }

// msgs are the page's messages in lang.
func (p *page) msgs() locales.Messages { return locales.For(p.cx) }

func (p *page) state() app.OverviewState { return p.ov.State() }

func (p *page) result() *app.OverviewResult { return p.state().Result }

func (p *page) checking() bool { return p.state().Phase == app.OverviewChecking }

// progress is the running check's, zero when none runs or it has not reported yet.
func (p *page) progress() cleanup.Progress {
	if pr := p.state().Progress; pr != nil {
		return *pr
	}
	return cleanup.Progress{}
}

// cleaning reports whether a clean runs: one of this page, one the store started (a drill-down view, 撤销) or one the controller runs.
func (p *page) cleaning() bool {
	return p.active.Get() != "" || p.ov.Busy() || p.state().Phase == app.OverviewCleaning
}

// actionable reports whether the result may be acted on now.
func (p *page) actionable() bool {
	r := p.result()
	return r != nil && r.Actionable
}

// cleaningAll reports whether a 全部清理 runs that cleans the card id; reading it subscribes.
func (p *page) cleaningAll(id string) bool {
	o, ok := p.ov.Running()
	return ok && o.All && slices.Contains(p.kept.all.Get(), id)
}

// canUndo is whether moves to the Trash can be undone: macOS, where the automatic rules run too.
func (p *page) canUndo() bool { return p.state().CanUndo }

func (p *page) recs() []advice.Recommendation {
	if r := p.result(); r != nil {
		return r.Recommendations
	}
	return nil
}

func (p *page) scan() cleanup.ScanResult {
	if r := p.result(); r != nil {
		return r.Scan
	}
	return cleanup.ScanResult{}
}

// checkNow starts a foreground check; a refusal shows under the conclusion.
func (p *page) checkNow() {
	p.checkErr.Set(nil)
	p.ov.CheckNow(p.checkErr.Set)
}

// checkFromCard is the press of the storage card's button.
func (p *page) checkFromCard() {
	p.keyed = p.checkRef.HoldsFocus()
	p.checkNow()
}

// refusal is why the last check was refused, "" when it was not.
func (p *page) refusal() string {
	if err := p.checkErr.Get(); err != nil {
		return app.ErrorText(p.lang(), err)
	}
	return ""
}

// ask opens d, which runs confirm once confirmed, and returns the confirmation it opened.
func (p *page) ask(d kit.ConfirmDialog, confirm func()) *kit.ConfirmDialog {
	d.OnConfirm = func() {
		p.dialog.Set(nil)
		confirm()
	}
	d.OnCancel = func() { p.dialog.Set(nil) }
	p.dialog.Set(&d)
	return &d
}

// asker is ask for the part of the page made in cx: a confirmation it opened closes when cx is disposed (a card that a newer result moved past the first ones or dropped), so a confirmation never outlives what it confirms. Call it as the part is made, so the cleanup belongs to cx and not to whatever scope runs a handler.
func (p *page) asker(cx *core.Scope) func(kit.ConfirmDialog, func()) {
	var opened *kit.ConfirmDialog
	cx.Cleanup(func() {
		if opened != nil && p.dialog.GetUntracked() == opened {
			p.dialog.Set(nil)
		}
	})
	return func(d kit.ConfirmDialog, confirm func()) { opened = p.ask(d, confirm) }
}

// cleaned is what a clean of 概览 leaves once it ended, in lang, shown in the app's scope so leaving the page does not lose it: the disks and the Trash read again, and the toast (CleanToast, with 撤销 when undo was possible as it started).
func cleaned(stores *store.Stores, lang string, a advice.Action, out app.OverviewOutcome, err error, undo bool) {
	stores.Locations.Bump()
	stores.Trash.Bump()
	if err != nil {
		stores.Toasts.Show(store.Toast{Text: app.ErrorText(lang, err), Duration: toastShort})
		return
	}
	stores.Toasts.Show(CleanToast(lang, a, out, undo))
}

// cleanAll cleans a, 全部清理's selection, whose action is act, in one clean through the store, as a card's clean goes: it outlives the page, the cards in it stay in place and show it while it runs, and what failed stays with the card it is of.
func (p *page) cleanAll(a CleanAll, act advice.Action) {
	req := cleanflow.ItemsRequest(a.Categories, a.Sel)
	if len(req.ItemIDs) == 0 || !p.actionable() || p.cleaning() {
		return
	}
	undo := p.canUndo()
	stores, k, recs := p.stores, p.kept, p.recs()
	p.active.Set(cleanAllID)
	k.all.Set(a.Cards)
	for i, r := range recs {
		if slices.Contains(a.Cards, r.ID) {
			p.hold(r, i)
			k.setFailed(r.ID, 0, "")
		}
	}
	p.ov.Clean(p.cx, req, app.CleanOrigin{All: true}, nil,
		func(app.OverviewOutcome, error) {
			p.active.Set("")
			for _, id := range a.Cards {
				p.release(id)
			}
		},
		func(out app.OverviewOutcome, err error) {
			k.all.Set(nil)
			if err == nil {
				for id, n := range FailedByCard(recs, a.Cards, out.Result.Failed) {
					k.setFailed(id, n, out.RunID)
				}
			}
			cleaned(stores, p.lang(), act, out, err, undo)
		})
}

// drill opens the drill-down view of source, on the 开发者 tab when tab is set, revealing categoryID.
func (p *page) drill(source, categoryID string, tab nav.DevTab) {
	r := nav.Route(source)
	if r == nav.DevJunk && tab != "" {
		p.nav.GoDevTab(tab)
	}
	p.nav.GoDrill(r, categoryID)
}

// hold keeps the card r, at index, in its place while its action runs.
func (p *page) hold(r advice.Recommendation, index int) {
	var at time.Time
	if res := p.result(); res != nil {
		at = res.CheckedAt
	}
	next := cloneHeld(p.held.GetUntracked())
	next[r.ID] = heldCard{rec: r, index: index, checkedAt: at}
	p.held.Set(next)
}

// release ends the hold of the card id once its action ended: it goes as soon as the result no longer has it.
func (p *page) release(id string) {
	next := cloneHeld(p.held.GetUntracked())
	if h, ok := next[id]; ok {
		h.released = true
		next[id] = h
	}
	p.held.Set(next)
	p.settle()
}

// settle follows the result for the held cards: one still there takes its new content and goes once a later check keeps it; one released and gone starts to leave (at once with reduced motion).
func (p *page) settle() {
	held := p.held.GetUntracked()
	if len(held) == 0 {
		return
	}
	cur := core.Untracked(p.cx, p.recs)
	var at time.Time
	if r := core.Untracked(p.cx, p.result); r != nil {
		at = r.CheckedAt
	}
	next := map[string]heldCard{}
	for id, h := range held {
		if i := slices.IndexFunc(cur, func(r advice.Recommendation) bool { return r.ID == id }); i >= 0 {
			if h.released && !at.Equal(h.checkedAt) {
				continue
			}
			h.rec, h.index = cur[i], i
			next[id] = h
			continue
		}
		if h.released && !h.leaving {
			if p.reduce() {
				continue
			}
			h.leaving = true
		}
		next[id] = h
	}
	p.held.Set(next)
}

func cloneHeld(m map[string]heldCard) map[string]heldCard {
	out := make(map[string]heldCard, len(m)+1)
	for k, v := range m {
		out[k] = v
	}
	return out
}

// displayed are the cards the page shows: the result's, with the held cards it no longer has kept in their place.
func (p *page) displayed() []advice.Recommendation {
	cur := p.recs()
	held := p.held.Get()
	if len(held) == 0 {
		return cur
	}
	type entry struct {
		id string
		h  heldCard
	}
	var extra []entry
	for id, h := range held {
		if !slices.ContainsFunc(cur, func(r advice.Recommendation) bool { return r.ID == id }) {
			extra = append(extra, entry{id, h})
		}
	}
	if len(extra) == 0 {
		return cur
	}
	slices.SortFunc(extra, func(a, b entry) int { return cmp.Or(cmp.Compare(a.h.index, b.h.index), cmp.Compare(a.id, b.id)) })
	out := slices.Clone(cur)
	for _, e := range extra {
		out = slices.Insert(out, min(e.h.index, len(out)), e.h.rec)
	}
	return out
}

// leaving reports whether the card id is going.
func (p *page) leaving(id string) bool { return p.held.Get()[id].leaving }

// shouldCheck reports whether opening 概览 on st starts a foreground check: there is no result yet, or the one shown comes from the cache, may be outdated or can no longer be acted on, and nothing runs.
func shouldCheck(st app.OverviewState) bool {
	if st.Phase != app.OverviewIdle {
		return false
	}
	if st.Result == nil {
		return st.Error.IsZero()
	}
	return st.Result.FromCache || st.Result.Stale || !st.Result.Actionable
}

// unanswered reports whether st is the store's state before the controller has loaded: its answer then may hold nothing else (Windows, no cache, no disk read, no rules), so only Loaded tells them apart.
func unanswered(st app.OverviewState) bool { return !st.Loaded }

// Page is 概览.
func Page(cx *core.Scope) core.Node {
	stores := store.Use(cx)
	k := keptKey.Use(cx)
	p := &page{cx: cx, checkRef: new(core.Ref), ctx: cx.Context(), stores: stores, ov: stores.Overview, nav: nav.Use(cx), deps: DepsKey.Use(cx), kept: k, choice: cleanflow.UseKept(cx),
		ref: new(core.Ref), active: core.NewSignal(cx, ""), checkErr: core.NewSignalFunc[error](cx, nil, nil), more: k.more, focus: core.NewSignal(cx, ""),
		held: core.NewSignalFunc(cx, map[string]heldCard{}, nil), dialog: core.NewSignal[*kit.ConfirmDialog](cx, nil), now: core.NewSignal(cx, cx.WallTime()),
		reduce: cx.Env().ReduceMotion, muted: core.NewSignal(cx, "")}
	// Spruce may have been let through in the system's settings meanwhile.
	shared.OnReturn(cx, func() {
		if p.muted.Get() != "" {
			cx.NotificationPermission(func(got core.NotificationPermission) {
				if got == core.NotificationsGranted {
					p.muted.Set("")
				}
			})
		}
	})
	seen, _ := seenAuto.Load(p.ov)
	at, _ := seen.(time.Time)
	p.autoSeen = core.NewSignal(cx, at)
	if id := p.nav.TakeOverviewCard(); id != "" {
		p.focus.Set(id)
	}
	// The times read again every minute, on the scope's clock (a test's manual clock and wall time).
	var tick func()
	tick = func() {
		p.now.Set(cx.WallTime())
		cx.AfterFunc(time.Minute, tick)
	}
	cx.AfterFunc(time.Minute, tick)

	// Opening 概览 shows free space as it is now.
	p.ov.ReadDisk()
	// The menu's 重新检查 (⌘R) checks again as the header's does.
	nav.UseCommands(cx, nav.Commands{Refresh: p.checkNow, Busy: func() bool { return p.checking() || p.cleaning() }})
	// Opening 概览 checks again when what it shows may be outdated; a check opened this way is the foreground's, not held back by power or load. It decides once, on the controller's state: the store answers it after the page opens at launch.
	decided := false
	cx.Effect(func() {
		st := p.state()
		if decided || !p.ov.Connected() || unanswered(st) {
			return
		}
		decided = true
		if shouldCheck(st) {
			cx.Untrack(p.checkNow)
		}
	})
	// The window coming back after it was hidden (关闭窗口后继续在菜单栏运行) is opening it again for 概览, which stayed mounted: it decides again, on the state then.
	shown := core.Untracked(cx, p.nav.Shown)
	cx.Effect(func() {
		n := p.nav.Shown()
		if n == shown {
			return
		}
		shown = n
		cx.Untrack(func() {
			if decided && shouldCheck(p.state()) {
				p.checkNow()
			}
		})
	})
	// A change of what a check looks at (exclusions, folders) while 概览 is open checks again at once.
	base, have := "", false
	cx.Effect(func() {
		if !stores.Settings.Loaded() {
			return
		}
		k := scancache.Key(stores.Settings.Value())
		if !have {
			base, have = k, true
			return
		}
		if k == base {
			return
		}
		base = k
		cx.Untrack(func() {
			if p.ov.Connected() && !p.cleaning() {
				p.checkNow()
			}
		})
	})
	cx.Effect(func() {
		p.recs()
		cx.Untrack(p.settle)
	})
	// Cards that leave go after leaveTime; the timer belongs to this effect, so it is set again when another starts to leave.
	cx.Effect(func() {
		var gone []string
		for id, h := range p.held.Get() {
			if h.leaving {
				gone = append(gone, id)
			}
		}
		if len(gone) == 0 {
			return
		}
		cx.AfterFunc(leaveTime, func() {
			rest := cloneHeld(p.held.GetUntracked())
			for _, id := range gone {
				delete(rest, id)
			}
			p.held.Set(rest)
		})
	})
	// A card GoOverviewCard asked for past the first ones shows them all.
	cx.Effect(func() {
		id := p.focus.Get()
		if id == "" {
			return
		}
		if i := slices.IndexFunc(p.displayed(), func(r advice.Recommendation) bool { return r.ID == id }); i >= shownCards {
			cx.Untrack(func() { p.more.Set(true) })
		}
	})

	mode := core.NewMemo(cx, func() view {
		if st := p.state(); unanswered(st) && p.ov.Connected() {
			return viewLoading
		}
		return viewOf(p.state())
	})
	// Without a result, or with one that may no longer be acted on, the conclusion's own button checks, so the header has none.
	header := kit.PageHeader{Route: nav.Overview, SubtitleNode: statusLine(cx, p),
		Reread: core.Show{When: func() bool { m := mode.Get(); return (m == viewResult && !p.outdated()) || m == viewProgress }, Then: func(cx *core.Scope) core.Node { return recheckButton(cx, p) }}}
	body := core.Dynamic(func(*core.Scope) core.Node {
		// Many of the parts take a text once, as they are made, so another language makes them again.
		p.lang()
		return core.Func(func(cx *core.Scope) core.Node {
			displayed := core.NewMemoFunc(cx, p.displayed, nil)
			hasCards := core.NewMemo(cx, func() bool { return len(displayed.Get()) > 0 })
			return core.Group{
				storageCard(cx, p, mode.Get, hasCards.Get),
				core.Show{When: func() bool { return mode.Get() == viewProgress }, Then: func(*core.Scope) core.Node { return sources(p) }},
				core.Show{When: func() bool { return mode.Get() == viewResult }, Then: func(cx *core.Scope) core.Node {
					return core.Group{
						notices(cx, p),
						core.Show{When: hasCards.Get, Then: func(cx *core.Scope) core.Node { return cards(cx, p, displayed.Get) }},
						browse(cx, p),
						growthSection(cx, p),
					}
				}},
				status(cx, p),
			}
		})
	})

	live := kit.LiveStatus{Text: func() string {
		st, m := p.state(), p.msgs()
		switch {
		case st.Phase == app.OverviewChecking:
			return m.Checking()
		case !st.Error.IsZero():
			return m.LiveUnfinished()
		case st.Result != nil && len(st.Result.Recommendations) > 0:
			return m.LiveDone(format.Bytes(st.Result.Headline))
		case st.Result != nil:
			return m.EmptyTitle()
		}
		return ""
	}}

	dialog := core.Dynamic(func(*core.Scope) core.Node {
		d := p.dialog.Get()
		if d == nil {
			return core.Group{}
		}
		return core.Func(func(*core.Scope) core.Node {
			c := *d
			c.Open = func() bool { return true }
			return c
		})
	})

	return core.Group{
		kit.Page{TestID: "overview-page", Ref: p.ref, ScrollKey: nav.Overview, Header: header, Children: []core.Node{body}},
		live, dialog,
	}
}

// recheckButton is the header's 重新检查, 停止检查 while a check runs, disabled while a clean runs. It stays one button throughout, so the keyboard focus stays on it, and as 停止检查 it takes presses only stopArmed after it shows.
func recheckButton(cx *core.Scope, p *page) core.Node {
	cleaning := core.NewMemo(cx, p.cleaning)
	over := core.NewMemo(cx, p.checking)
	armed := core.NewSignal(cx, false)
	cx.Effect(func() {
		armed.Set(false)
		if over.Get() {
			cx.AfterFunc(stopArmed, func() { armed.Set(true) })
		}
	})
	press := func() {
		switch {
		case !over.GetUntracked():
			p.checkNow()
		case armed.GetUntracked():
			p.ov.StopCheck()
		}
	}
	ref := new(core.Ref)
	if p.keyed && core.Untracked(cx, p.checking) {
		cx.AfterFunc(0, ref.Focus)
	}
	p.keyed = false
	return core.Dynamic(func(*core.Scope) core.Node {
		b := kit.Reread{TestID: "recheck", OnPress: press, Disabled: cleaning.Get, Ref: ref,
			Hint: func() string {
				if over.Get() {
					return p.msgs().RecheckStop()
				}
				return ""
			},
			TextFunc: func() string {
				if over.Get() {
					return p.msgs().RecheckStop()
				}
				return p.msgs().Recheck()
			}}
		if cleaning.Get() {
			b.Reason = p.msgs().RecheckCleaning()
		}
		return core.Func(func(*core.Scope) core.Node { return b })
	})
}

// notices are what the result leaves out: sources that failed, locations Spruce may not read (macOS) and the folders a background check skipped.
func notices(cx *core.Scope, p *page) core.Node {
	failedSources := core.NewMemoFunc(cx, func() []cleanup.SourceState {
		var out []cleanup.SourceState
		for _, s := range p.scan().Sources {
			if s.Status == cleanup.SourceFailed {
				out = append(out, s)
			}
		}
		return out
	}, func(a, b []cleanup.SourceState) bool { return slices.EqualFunc(a, b, cleanup.SourceState.Equal) })
	failed := core.Dynamic(func(*core.Scope) core.Node {
		list := failedSources.Get()
		nodes := make([]core.Node, len(list))
		for i, s := range list {
			nodes[i] = kit.Notice{Tone: kit.LevelWarning, TestID: "source-failed-" + s.ID, Text: func() string {
				source := nav.Route(s.ID).TitleIn(p.lang())
				if why := engmsg.Render(p.lang(), s.Error); why != "" {
					return p.msgs().SourceFailed(source, why)
				}
				return p.msgs().SourceFailedUnknown(source)
			}}
		}
		return core.Func(func(*core.Scope) core.Node { return core.Group(nodes) })
	})
	denied := func() bool { return p.denied() }
	skipped := core.NewMemoFunc(cx, func() []string {
		if r := p.result(); r != nil {
			return r.Skipped
		}
		return nil
	}, slices.Equal)
	any := core.NewMemo(cx, func() bool { return len(failedSources.Get()) > 0 || denied() || len(skipped.Get()) > 0 })
	return core.Show{When: any.Get, Then: func(cx *core.Scope) core.Node {
		return kit.Card{Children: []core.Node{core.View{Style: core.Style{Gap: 10, Padding: core.Symmetric(12, 18)}, Children: []core.Node{
			failed,
			core.Show{When: denied, Then: func(*core.Scope) core.Node {
				n := core.Untracked(cx, func() int64 { return p.scan().Denied })
				return shared.PermissionAction{Text: p.msgs().Denied(int(n)), Start: true, Row: true, TestID: "denied-notice",
					OnGuided: func(st maintenance.PermissionState) {
						if st == maintenance.PermissionGranted {
							p.checkNow()
						}
					}}
			}},
			core.Show{When: func() bool { return len(skipped.Get()) > 0 }, Then: func(*core.Scope) core.Node {
				return row(12,
					core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)}, Children: []core.Node{
						kit.Notice{TestID: "skipped-notice", Text: func() string { return SkippedText(p.lang(), SkippedNames(p.lang(), p.deps.Home, skipped.Get())) }}}},
					kit.Button{Text: p.msgs().SkippedCheck(), Variant: kit.ButtonGhost, TestID: "check-skipped", OnPress: p.checkNow, Disabled: func() bool { return p.checking() || p.cleaning() }})
			}},
		}}}}
	}}
}

// denied reports whether the result leaves out locations Full Disk Access would open (macOS).
func (p *page) denied() bool {
	return runtime.GOOS != "windows" && p.scan().Denied > 0 && shared.NeedsFullDiskAccess(p.stores.Permission.FullDiskAccess())
}

// cards are the recommendation cards, the first shownCards and then 再显示 {n} 条建议.
func cards(cx *core.Scope, p *page, displayed func() []advice.Recommendation) core.Node {
	shown := core.NewMemoFunc(cx, func() []advice.Recommendation {
		list := displayed()
		if !p.more.Get() && len(list) > shownCards {
			return list[:shownCards]
		}
		return list
	}, nil)
	hidden := func() int {
		if p.more.Get() {
			return 0
		}
		return max(0, len(displayed())-shownCards)
	}
	return core.View{Role: core.RoleRegion, Label: p.msgs().SuggestionsTitle(), TestID: "recs", Style: core.Style{Gap: 12, FlexShrink: core.NoShrink}, Children: []core.Node{
		kit.SectionTitleOf(kit.PaletteOf(cx), p.msgs().SuggestionsTitle()),
		core.Each(shown.Get, func(r advice.Recommendation) string { return r.ID }, func(cx *core.Scope, r func() advice.Recommendation, i func() int) core.Node {
			return recCard(cx, p, r, i)
		}),
		core.Show{When: func() bool { return hidden() > 0 }, Then: func(*core.Scope) core.Node {
			return core.View{Style: core.Style{AlignItems: core.AlignStart, Margin: core.Edges{Left: -4}}, Children: []core.Node{
				kit.Button{Variant: kit.ButtonLink, TestID: "recs-more", OnPress: func() { p.more.Set(true) },
					TextFunc: func() string { return p.msgs().SuggestionsMore(hidden()) }},
			}}
		}},
	}}
}
