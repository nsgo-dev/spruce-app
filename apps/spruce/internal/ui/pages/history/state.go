package history

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	enginehist "spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/history/locales"
	"spruce/apps/spruce/internal/ui/pages/maintenance"
	"spruce/apps/spruce/internal/ui/store"
)

// State is the 操作历史 page's controller: the recorded runs, loaded again whenever the history's generation changes (a run recorded anywhere, 清空历史), which of them 放回原处 can put back, the chosen filter and the maintenance catalog that names a maintenance run's tasks. Make it in the page's component (NewState); its methods run on the engine goroutine.
type State struct {
	cx     *core.Scope
	ctx    context.Context
	hist   *store.History
	stores *store.Stores

	// Runs are the recorded runs, newest first, as the last successful load left them.
	Runs *core.Signal[[]enginehist.Run]
	// Loaded is set once a load succeeded.
	Loaded *core.Signal[bool]
	// LoadErr is the last load's failure, nil once a load succeeds.
	LoadErr *core.Signal[error]
	// Filter is the kind the user chose, "" for every kind.
	Filter *core.Signal[enginehist.Kind]
	// Query is what the user typed into 搜索记录, for this visit of the page.
	Query *core.Signal[string]
	// Catalog is the maintenance tasks, which name a maintenance run's tasks; nil until loaded.
	Catalog *core.Signal[[]app.TaskView]
	// Restorable are the IDs of the runs 放回原处 can put back, as of the last load.
	Restorable *core.Signal[map[string]bool]
	// Restoring is the run being put back, "" for none, and restoringItem the path of the one item of it that is, "" for the whole run.
	Restoring     *core.Signal[string]
	restoringItem *core.Signal[string]

	// open holds the IDs of the runs shown open.
	open *core.Signal[map[string]bool]

	// home is the user's home folder.
	home  string
	kinds *core.Memo[[]enginehist.Kind]
	// seq numbers the loads, so only the latest one's answer is shown.
	seq int
}

// NewState makes the controller in cx, the page's scope, loads the catalog, and loads the runs now and on every change of the history's generation. The filter and the runs shown open are the ones Provide keeps (the page's own when it is mounted without Provide), so a visit comes back to them; a GoHistory request made since the page last took one sets the filter and opens the run it names, as does every later request while the page is open (查看 in a toast shown over it). nav is nil in tests that mount the page alone.
func NewState(cx *core.Scope, stores *store.Stores, deps Deps, n *nav.Navigator) *State {
	hist := stores.History
	k := keptKey.Use(cx)
	if k == nil {
		k = newKept(cx)
	}
	s := &State{cx: cx, ctx: cx.Context(), hist: hist, stores: stores,
		Runs:       core.NewSignalFunc[[]enginehist.Run](cx, nil, nil),
		Loaded:     core.NewSignal(cx, false),
		LoadErr:    core.NewSignalFunc[error](cx, nil, nil),
		Filter:     k.filter,
		Query:      core.NewSignal(cx, ""),
		Catalog:    core.NewSignalFunc[[]app.TaskView](cx, nil, nil),
		Restorable: core.NewSignalFunc[map[string]bool](cx, nil, nil),
		Restoring:  core.NewSignal(cx, ""),
		open:       k.open,
		home:       deps.Home,

		restoringItem: core.NewSignal(cx, ""),
	}
	if n != nil {
		take := func() {
			kind, run := n.TakeHistoryFilter()
			s.Filter.Set(kind)
			s.Query.Set("")
			if run != "" {
				s.SetOpen(run, true)
			}
		}
		cx.Effect(func() {
			asked := n.HistoryAsked()
			if asked == k.asked {
				return
			}
			k.asked = asked
			cx.Untrack(take)
		})
	}
	s.kinds = core.NewMemoFunc(cx, func() []enginehist.Kind { return KindsIn(s.Runs.Get()) }, slices.Equal)
	if catalog := deps.Catalog; catalog != nil {
		async.Do(cx, s.ctx, func(context.Context) ([]app.TaskView, error) { return catalog.Catalog(), nil },
			func(tasks []app.TaskView, _ error) { s.Catalog.Set(tasks) })
	}
	cx.Effect(func() {
		hist.Generation()
		cx.Untrack(s.Load)
	})
	return s
}

// Load reads the runs again; the answer of an older load that arrives later is dropped.
func (s *State) Load() {
	s.seq++
	seq := s.seq
	s.hist.Load(s.cx, s.ctx, Limit, func(runs []enginehist.Run, err error) {
		if seq != s.seq {
			return
		}
		if err != nil {
			s.LoadErr.Set(err)
			return
		}
		s.LoadErr.Set(nil)
		s.Runs.Set(runs)
		s.Loaded.Set(true)
		s.hist.Restorable(s.cx, s.ctx, runs, func(ids map[string]bool) {
			if seq == s.seq {
				s.Restorable.Set(ids)
			}
		})
	})
}

// IsOpen reports whether the run id shows its details; reading it subscribes.
func (s *State) IsOpen(id string) bool { return s.open.Get()[id] }

// SetOpen shows or hides the details of the run id.
func (s *State) SetOpen(id string, open bool) {
	s.open.Update(func(m map[string]bool) map[string]bool {
		next := make(map[string]bool, len(m)+1)
		for k, v := range m {
			if v {
				next[k] = v
			}
		}
		if open {
			next[id] = true
		} else {
			delete(next, id)
		}
		return next
	})
}

// CanRestore reports whether the run id shows 放回原处; reading it subscribes.
func (s *State) CanRestore(id string) bool { return s.Restorable.Get()[id] }

// restorableItems is what 放回原处 can still put back of run, read in cx, the scope of its details, now and after every load; none for a run whose title names its only item.
func (s *State) restorableItems(cx *core.Scope, run enginehist.Run) *core.Signal[[]app.RestorableItem] {
	items := core.NewSignalFunc[[]app.RestorableItem](cx, nil, nil)
	if onlyMoved(run, s.home) != "" {
		return items
	}
	seq := 0
	cx.Effect(func() {
		can := s.CanRestore(run.ID)
		seq++
		asked := seq
		if !can {
			items.Set(nil)
			return
		}
		s.hist.RestorableItems(cx, cx.Context(), run.ID, func(list []app.RestorableItem) {
			if asked == seq {
				items.Set(list)
			}
		})
	})
	return items
}

// CanRestoreNow reports whether 放回原处 can start: nothing is being cleaned or put back; reading it subscribes.
func (s *State) CanRestoreNow() bool {
	return s.Restoring.Get() == "" && !s.stores.Overview.Busy()
}

// RestoringRun reports whether the run id is being put back whole, and RestoringItem whether its item that was at path is; reading them subscribes.
func (s *State) RestoringRun(id string) bool {
	return s.Restoring.Get() == id && s.restoringItem.Get() == ""
}

// RestoringItem is RestoringRun for one item.
func (s *State) RestoringItem(id, path string) bool {
	return s.Restoring.Get() == id && s.restoringItem.Get() == path
}

// Restore puts back what the run id moved to the Trash, or with only just the item that was at that path, through 概览's controller (which then checks again), shows the outcome in the toast and loads the runs again. One at a time: it does nothing while anything is being cleaned or put back.
func (s *State) Restore(id string, only ...string) {
	if !core.Untracked(s.cx, s.CanRestoreNow) {
		return
	}
	item := ""
	if len(only) == 1 {
		item = only[0]
	}
	s.restoringItem.Set(item)
	s.Restoring.Set(id)
	stores := s.stores
	s.stores.Overview.UndoItems(s.cx, id, only, func(app.RestoreOutcome, error) {
		s.Restoring.Set("")
		s.Load()
	}, func(out app.RestoreOutcome, err error) {
		// In the app's scope: leaving 操作历史 while it runs does not lose the toast.
		stores.Trash.Bump()
		stores.Locations.Bump()
		if err != nil {
			stores.Toasts.Show(store.Toast{Text: app.ErrorText(i18n.Language(s.cx), err), Duration: toastShort})
			return
		}
		text, view, d := RestoreToast(locales.For(s.cx), out)
		stores.Toasts.Show(store.Toast{Text: text, ViewRun: view, Duration: d})
	})
}

// Kinds returns the kinds the runs hold, in the sidebar's order; reading it subscribes.
func (s *State) Kinds() []enginehist.Kind { return s.kinds.Get() }

// Active returns the filter in effect: the chosen kind while runs of it remain (清空历史 takes them away), else "" for every kind.
func (s *State) Active() enginehist.Kind {
	f := s.Filter.Get()
	if f != "" && slices.Contains(s.Kinds(), f) {
		return f
	}
	return ""
}

// Shown returns the runs the filter and the search let through.
func (s *State) Shown() []enginehist.Run {
	runs, active, q := s.Runs.Get(), s.Active(), kit.SearchText(s.Query.Get())
	if active == "" && q == "" {
		return runs
	}
	var has func(enginehist.Run) bool
	if q != "" {
		has = finder(locales.For(s.cx), i18n.Language(s.cx), q, s.Catalog.Get(), s.home)
	}
	return slices.DeleteFunc(slices.Clone(runs), func(r enginehist.Run) bool {
		return active != "" && r.Kind != active || has != nil && !has(r)
	})
}

// Narrowed reports whether the filter or a search narrows the list; reading it subscribes.
func (s *State) Narrowed() bool { return s.Active() != "" || kit.SearchText(s.Query.Get()) != "" }

// finder returns whether a run holds the search text q (kit.SearchText) in what the page shows of it in lang and its messages m: its kind's name or its own title, or a line of its details, which name the apps, folders and files it was about; a maintenance run's are its tasks by the names catalog gives them.
func finder(m locales.Messages, lang, q string, catalog []app.TaskView, home string) func(enginehist.Run) bool {
	has := func(s string) bool { return strings.Contains(strings.ToLower(s), q) }
	return func(r enginehist.Run) bool {
		if has(KindTitle(m, lang, r.Kind)) || has(RunTitle(m, lang, r, catalog, home)) ||
			slices.ContainsFunc(r.Lines, func(l enginehist.Line) bool { return has(engmsg.Line(lang, l)) || has(l.Path) }) ||
			len(r.Lines) == 0 && slices.ContainsFunc(r.Details, has) {
			return true
		}
		return slices.ContainsFunc(maintenance.TaskLines(lang, r.Results, catalog), func(l maintenance.TaskLine) bool { return has(l.Title) || has(l.Message) })
	}
}

// Groups returns the shown runs by local day as of now.
func (s *State) Groups() []DayGroup {
	return GroupByDay(locales.For(s.cx), format.For(s.cx), s.Shown(), time.Now())
}
