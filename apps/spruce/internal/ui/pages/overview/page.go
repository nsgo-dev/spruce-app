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
	"spruce/apps/spruce/internal/engine/history"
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
	p := &page{cx: cx, ctx: cx.Context(), stores: stores, ov: stores.Overview, nav: nav.Use(cx), deps: DepsKey.Use(cx), kept: k, choice: cleanflow.UseKept(cx),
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

	mode := core.NewMemo(cx, func() view { return viewOf(p.state()) })
	header := kit.PageHeader{Route: nav.Overview, Actions: []core.Node{
		core.Show{When: func() bool { return p.result() != nil }, Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{MaxWidth: core.Pt(285)}, Children: []core.Node{checkedAt(cx, p)}}
		}},
		recheckButton(cx, p)}}
	body := core.Dynamic(func(*core.Scope) core.Node {
		// Many of the parts take a text once, as they are made, so another language makes them again.
		p.lang()
		switch mode.Get() {
		case viewProgress:
			return core.Func(func(*core.Scope) core.Node {
				return core.Group{
					checkProgress(p),
					checkRefused(p), diskRow(cx, p), statusCards{},
				}
			})
		case viewFailed:
			return core.Func(func(*core.Scope) core.Node {
				return core.Group{failedBlock(cx, p), checkRefused(p), diskRow(cx, p), statusCards{}}
			})
		case viewStopped:
			return core.Func(func(*core.Scope) core.Node {
				return core.Group{stoppedBlock(p), diskRow(cx, p), statusCards{}}
			})
		}
		return core.Func(func(cx *core.Scope) core.Node { return resultBody(cx, p) })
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

// recheckButton is the header's 重新检查: 正在检查… while the first check runs, 停止检查 while one runs over a result (which stays), disabled while a clean runs. It stays one button throughout, so the keyboard focus stays on it, and as 停止检查 it takes presses only stopArmed after it shows.
func recheckButton(cx *core.Scope, p *page) core.Node {
	cleaning := core.NewMemo(cx, p.cleaning)
	over := core.NewMemo(cx, func() bool { return p.checking() && p.result() != nil })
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
	return core.Dynamic(func(*core.Scope) core.Node {
		b := kit.Button{Variant: kit.ButtonGhost, TestID: "recheck", OnPress: press, Disabled: cleaning.Get,
			Busy: func() bool { return p.checking() && !over.Get() },
			TextFunc: func() string {
				switch {
				case over.Get():
					return p.msgs().RecheckStop()
				case p.checking():
					return p.msgs().Checking()
				}
				return p.msgs().Recheck()
			}}
		if cleaning.Get() {
			b.Label = p.msgs().RecheckCleaning()
			b.Tooltip = b.Label
		}
		return core.Func(func(*core.Scope) core.Node { return b })
	})
}

// checkRefused is why 重新检查 was refused, while it holds.
func checkRefused(p *page) core.Node {
	return core.View{Style: core.Style{AlignItems: core.AlignCenter}, Children: []core.Node{kit.ErrorLine{Text: p.refusal, TestID: "recheck-error"}}}
}

// failedBlock is the conclusion of a failed check with no result to keep (state F).
func failedBlock(cx *core.Scope, p *page) core.Node {
	return core.View{Role: core.RoleRegion, Label: p.msgs().ResultLabel(), TestID: "conclusion",
		Style:    core.Style{AlignItems: core.AlignCenter, Gap: 12, Padding: core.Edges{Top: 24, Bottom: 8}, TextAlign: core.TextAlignCenter},
		Children: []core.Node{checkFailed(cx, p)}}
}

// checkFailed is 「这次检查没有完成：…」 and 重试.
func checkFailed(cx *core.Scope, p *page) core.Node {
	return core.View{Style: core.Style{AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
		kit.ErrorLine{TestID: "check-error", Text: func() string {
			if e := p.state().Error; !e.IsZero() {
				return p.msgs().CheckFailed(engmsg.For(cx, e))
			}
			return ""
		}},
		kit.Button{Text: p.msgs().Retry(), Variant: kit.ButtonGhost, TestID: "check-retry", OnPress: p.checkNow, Disabled: p.cleaning},
	}}
}

// stoppedBlock is no result and no check (state G): the one button that starts a check.
func stoppedBlock(p *page) core.Node {
	return core.View{Style: core.Style{FlexShrink: core.NoShrink, AlignItems: core.AlignCenter, Gap: 4}, Children: []core.Node{
		kit.EmptyState{Glyph: "page/overview", Tone: kit.ToneViolet, Title: p.msgs().StoppedTitle(), Description: p.msgs().StoppedText(),
			Action: kit.Button{Text: p.msgs().Start(), Variant: kit.ButtonLight, Large: true, TestID: "check-start", OnPress: p.checkNow, Disabled: p.cleaning}},
		kit.ErrorLine{Text: p.refusal, TestID: "check-error"},
	}}
}

// resultBody is the page with a result (states B to F): the conclusion, the disk, the notices, the cards, what needs judgement, the Trash, the sources, what grew and the other checks.
func resultBody(cx *core.Scope, p *page) core.Node {
	displayed := core.NewMemoFunc(cx, p.displayed, nil)
	hasCards := core.NewMemo(cx, func() bool { return len(displayed.Get()) > 0 })
	conclusion := core.Dynamic(func(*core.Scope) core.Node {
		if hasCards.Get() {
			return core.Func(func(cx *core.Scope) core.Node {
				return kit.Appear{Entrance: kit.EnterRise, Style: core.Style{AlignItems: core.AlignStart, Gap: 5}, Children: []core.Node{figure(cx, p)}}
			})
		}
		return core.Func(func(*core.Scope) core.Node {
			return kit.EmptyState{Glyph: "check", Tone: kit.ToneGreen, TestID: "overview-empty", Title: p.msgs().EmptyTitle(),
				Description: p.msgs().EmptyText()}
		})
	})
	failed := func() bool { return !p.state().Error.IsZero() && !p.checking() }
	head := core.View{Role: core.RoleRegion, Label: p.msgs().ResultLabel(), TestID: "conclusion",
		Style: core.Style{FlexShrink: core.NoShrink, Gap: 10, Padding: core.Symmetric(22, 26), Position: core.Relative, Overflow: core.Hidden},
		Children: []core.Node{
			kit.Landscape(kit.PaletteOf(cx)), conclusion,
			core.Show{When: failed, Then: func(*core.Scope) core.Node { return checkFailed(cx, p) }},
			kit.ErrorLine{Text: p.refusal, TestID: "recheck-error"},
		}}
	return core.Group{
		kit.Card{Clip: true, TestID: "storage-summary", Children: []core.Node{head, core.Show{When: func() bool { return p.state().Disk != nil }, Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Padding: core.Symmetric(15, 26)}, Children: []core.Node{diskRow(cx, p)}}
		}}}},
		notices(cx, p),
		core.Show{When: hasCards.Get, Then: func(cx *core.Scope) core.Node { return cards(cx, p, displayed.Get) }},
		review(cx, p),
		trashRow(cx, p),
		browse(cx, p),
		growthCard(cx, p),
		statusCards{},
	}
}

// figure is the conclusion of a result with cards: 「预计可释放」, the figure and how many cards.
func figure(cx *core.Scope, p *page) core.Node {
	pal := kit.PaletteOf(cx)
	low := func() bool { d := p.state().Disk; return d != nil && d.Low }
	auto := func() *app.AutoRun {
		a := p.state().LastAuto
		if !p.canUndo() || a == nil || a.Trashed <= 0 || p.now.Get().Sub(a.At) > autoRecent || a.At.Equal(p.autoSeen.Get()) {
			return nil
		}
		// Told now, so not again by a page opened later.
		seenAuto.Store(p.ov, a.At)
		return a
	}
	return core.Group{
		core.Text{ContentFunc: func() string { return ConclusionLabel(p.lang(), low()) }, TestID: "conclusion-label",
			Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontCardTitle, Color: pal.TextSecondary}},
		gradientFigure(pal, func() string {
			if r := p.result(); r != nil {
				return format.Bytes(r.Headline)
			}
			return ""
		}, "conclusion-value"),
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, MaxWidth: core.Pt(460)},
			Children: []core.Node{
				bodyText(func() string { return ConclusionSub(p.lang(), p.recs(), p.now.Get()) }, pal.TextMuted, "conclusion-sub"),
				core.Show{When: func() bool { return auto() != nil }, Then: func(*core.Scope) core.Node {
					return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter}, Children: []core.Node{
						bodyText(func() string {
							if a := auto(); a != nil {
								return AutoJustRanText(p.lang(), a.Trashed)
							}
							return ""
						}, pal.TextMuted, ""),
						kit.Link{Text: p.text(locales.Messages.View), TestID: "auto-just-ran", OnPress: func() {
							if a := auto(); a != nil {
								p.autoSeen.Set(a.At)
							}
							p.nav.GoHistory(history.KindAuto, "")
						}},
					}}
				}},
			}},
		core.Func(func(cx *core.Scope) core.Node { return cleanAllRow(cx, p) }),
	}
}

// cleanAllRow is 全部清理 under the figure, while it does more than one card's button on a result that may be cleaned: one question with the plan, then one clean of every card's checked items but a command's (AllOf); while it runs, its progress and 停止 take its place.
func cleanAllRow(cx *core.Scope, p *page) core.Node {
	all := core.NewMemoFunc(cx, func() CleanAll { return AllOf(p.recs(), p.choice.Choice.Get(), p.scan()) }, nil)
	bytes := core.NewMemo(cx, func() int64 { a := all.Get(); return cleanflow.SelectedTotals(a.Categories, a.Sel).Bytes })
	action := core.NewMemo(cx, func() advice.Action {
		a := all.Get()
		return advice.ActionOf(p.scan(), cleanflow.Refs(a.Categories, a.Sel))
	})
	running := core.NewMemo(cx, func() bool { o, ok := p.ov.Running(); return ok && o.All })
	offered := core.NewMemo(cx, func() bool { return len(all.Get().Cards) > 1 && p.actionable() && !p.checking() })
	cleaning := core.NewMemo(cx, p.cleaning)
	ask := p.asker(cx)
	press := func() {
		a := all.GetUntracked()
		if len(a.Cards) == 0 {
			return
		}
		d := cleanflow.CleanPlanDialog(p.lang(), a.Categories, a.Sel)
		d.TestID = "all-confirm"
		act := action.GetUntracked()
		ask(d, func() { p.cleanAll(a, act) })
	}
	box := core.Style{Width: core.Pct(100), MaxWidth: core.Pt(420), AlignItems: core.AlignStart, Margin: core.Edges{Top: 8}}
	return core.Dynamic(func(*core.Scope) core.Node {
		switch {
		case running.Get():
			return core.Func(func(cx *core.Scope) core.Node {
				return core.View{Style: box, Children: []core.Node{core.View{Style: core.Style{AlignSelf: core.AlignStretch}, Children: []core.Node{
					progressRow(p, kit.PaletteOf(cx), "clean-all", action.Get, bytes.Get, p.ov.CleanProgress, p.ov.StopClean)}}}}
			})
		case offered.Get():
			b := kit.Button{Variant: kit.ButtonLight, TestID: "clean-all", OnPress: press, Disabled: cleaning.Get,
				TextFunc: func() string { return p.msgs().CleanAll(format.Bytes(bytes.Get())) }}
			if cleaning.Get() {
				b.Label = p.msgs().OtherCleaning()
				b.Tooltip = b.Label
			}
			return core.Func(func(*core.Scope) core.Node { return core.View{Style: box, Children: []core.Node{b}} })
		}
		return core.Func(func(*core.Scope) core.Node { return core.Group{} })
	})
}

// checkedAt accompanies the refresh button and reports when it was checked, that a check updates it, why a scheduled check waits, and that automatic rules are on.
func checkedAt(cx *core.Scope, p *page) core.Node {
	stale := func() bool {
		r := p.result()
		return r != nil && (r.Stale || !p.state().Error.IsZero())
	}
	pal := kit.PaletteOf(cx)
	warn := func() bool { return stale() && !p.checking() }
	style := func() core.Style {
		c := pal.TextMuted
		if warn() {
			c = pal.Warning
		}
		return core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5, Color: c}
	}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, ColumnGap: 6},
		Children: []core.Node{
			core.Show{When: p.checking, Then: func(*core.Scope) core.Node { return kit.Spinner{Size: 14, Label: p.msgs().CheckingLabel()} }},
			core.Text{TestID: "checked-at", StyleFunc: style, ContentFunc: func() string {
				r := p.result()
				if r == nil {
					return ""
				}
				return CheckedAtText(p.lang(), r.CheckedAt, stale(), p.checking(), p.progress(), p.now.Get())
			}},
			core.Show{When: func() bool { return !p.state().Waiting.IsZero() && !p.checking() }, Then: func(*core.Scope) core.Node {
				return core.Text{TestID: "check-waiting", StyleFunc: style, ContentFunc: func() string { return "· " + engmsg.For(cx, p.state().Waiting) }}
			}},
			core.Show{When: func() bool { return p.canUndo() && AnyRuleOn(p.stores.Settings.Value().Automation) }, Then: func(*core.Scope) core.Node {
				return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter}, Children: []core.Node{
					core.Text{Content: "·", StyleFunc: style},
					kit.Link{Text: p.text(locales.Messages.AutoOn), TestID: "auto-summary", OnPress: func() { p.nav.GoSettings(nav.SettingsAuto) }},
				}}
			}},
		}}
}

// diskRow is the system volume's free space under a meter; when it runs low, the way to 空间透视 and, while the alert is off, 开启提醒.
func diskRow(cx *core.Scope, p *page) core.Node {
	disk := func() app.DiskState {
		if d := p.state().Disk; d != nil {
			return *d
		}
		return app.DiskState{}
	}
	has := func() bool { return p.state().Disk != nil }
	low := func() bool { return has() && disk().Low }
	offer := func() bool {
		return low() && p.stores.Settings.Loaded() && !p.stores.Settings.Value().General.LowDiskAlert
	}
	return core.Show{When: has, Then: func(cx *core.Scope) core.Node {
		pal := kit.PaletteOf(cx)
		return core.View{Role: core.RoleRegion, Label: p.msgs().DiskLabel(), TestID: "disk", Style: core.Style{Gap: 8, FlexShrink: core.NoShrink}, Children: []core.Node{
			core.Text{TestID: "disk-text", ContentFunc: func() string { return DiskText(p.lang(), disk()) }, StyleFunc: func() core.Style {
				c := pal.TextSecondary
				if low() {
					c = pal.Warning
				}
				return core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5, Color: c, FontVariant: core.FontTabularNums}
			}},
			kit.Meter{Value: func() float64 { return UsedFraction(disk()) }, Height: 6, Label: p.msgs().DiskUsedLabel(), TestID: "disk-meter",
				Level: func() kit.Level {
					if low() {
						return kit.LevelCritical
					}
					return kit.LevelNormal
				}},
			core.Show{When: low, Then: func(*core.Scope) core.Node {
				v := row(8, bodyText(p.text(locales.Messages.DiskLow), pal.Warning, ""), kit.Link{Text: p.text(locales.Messages.DiskLowLink), To: to(nav.Space), TestID: "space-link"})
				v.TestID = "disk-low"
				return v
			}},
			core.Show{When: offer, Then: func(cx *core.Scope) core.Node {
				v := row(12, bodyText(p.text(locales.Messages.DiskAlertOffer), pal.TextMuted, ""),
					kit.Button{Text: p.msgs().DiskAlertOn(), Variant: kit.ButtonAccent, TestID: "enable-alert", OnPress: func() {
						next := p.stores.Settings.Value()
						next.General.LowDiskAlert = true
						p.stores.Settings.Save(next, nil)
						p.askToNotify(lowDiskOffer)
					}})
				v.TestID = "low-disk-offer"
				return v
			}},
			p.mutedLine(lowDiskOffer, p.msgs().DiskAlertMuted()),
		}}
	}}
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
	perm := p.stores.Permission
	denied := func() bool {
		return runtime.GOOS != "windows" && p.scan().Denied > 0 && shared.NeedsFullDiskAccess(perm.FullDiskAccess())
	}
	skipped := core.NewMemoFunc(cx, func() []string {
		if r := p.result(); r != nil {
			return r.Skipped
		}
		return nil
	}, slices.Equal)
	return core.View{Style: core.Style{Gap: 8, FlexShrink: core.NoShrink}, Children: []core.Node{
		failed,
		core.Show{When: denied, Then: func(*core.Scope) core.Node {
			n := core.Untracked(cx, func() int64 { return p.scan().Denied })
			return shared.PermissionAction{Text: p.msgs().Denied(int(n)), Start: true, TestID: "denied-notice",
				OnGuided: func(st maintenance.PermissionState) {
					if st == maintenance.PermissionGranted {
						p.checkNow()
					}
				}}
		}},
		core.Show{When: func() bool { return len(skipped.Get()) > 0 }, Then: func(*core.Scope) core.Node {
			return row(12,
				core.View{Style: core.Style{FlexShrink: core.Shrink(1)}, Children: []core.Node{
					kit.Notice{TestID: "skipped-notice", Text: func() string { return SkippedText(p.lang(), SkippedNames(p.lang(), p.deps.Home, skipped.Get())) }}}},
				kit.Button{Text: p.msgs().SkippedCheck(), Variant: kit.ButtonGhost, TestID: "check-skipped", OnPress: p.checkNow, Disabled: func() bool { return p.checking() || p.cleaning() }})
		}},
	}}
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
			return core.View{Style: core.Style{AlignItems: core.AlignStart}, Children: []core.Node{
				kit.Button{Variant: kit.ButtonLink, TestID: "recs-more", OnPress: func() { p.more.Set(true) },
					TextFunc: func() string { return p.msgs().SuggestionsMore(hidden()) }},
			}}
		}},
	}}
}
