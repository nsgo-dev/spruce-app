package shell

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	sharedlocales "spruce/apps/spruce/internal/ui/shared/locales"
	"spruce/apps/spruce/internal/ui/shell/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// Root is the window's root view: the sidebar and the page area over the page background, with the toast at the bottom of the page area, above the pages and below the dialogs. It shows the page of the navigator the app provides (nav.Key), which outlives the window, so a window opened again shows the page the last one did; it hides the system's title bar (the sidebar and the page headers drag the window) and reports the window's place to frame as it changes. Escape (back) leaves a drill-down view unless an overlay holds the sidebar. notices, about what went wrong before this start, and gate's questions before quitting show over the page. The whole view is made again as the appearance, the contrast or the language changes, so a text a page or a component read as it was made follows the language too.
func Root(cx *core.Scope, block *store.Block, frame *frameKeeper, gate *quitGate, notices *startupNotices) core.Node {
	desktop.SetTitleBar(cx, desktop.TitleBarHidden, 0)
	navigator := nav.Use(cx)
	// The dialogs and overlays, modal layers, take back first.
	cx.OnBackPress(func() bool {
		if block.Blocked() || navigator.Current().Meta().Parent == "" {
			return false
		}
		navigator.Back()
		return true
	})
	windowsKeys(cx, navigator, block)
	frame.follow(cx)
	cx.Untrack(notices.begin)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		_, _ = cx.Dark(), cx.Env().IncreaseContrast()
		kit.UseLanguage(cx)
		msgs := locales.For(cx)
		main := core.View{TestID: "main",
			Style: core.Style{FlexGrow: 999, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(kit.MainMinWidth), MinWidth: core.Pt(0), Overflow: core.Hidden,
				Position: core.Relative},
			Children: []core.Node{
				core.Dynamic(func(cx *core.Scope) core.Node {
					// core.Func mounts the page untracked: what the page reads as it is made does not remake it. Each page comes in rising as it is shown.
					return kit.Appear{Entrance: kit.EnterRise, TestID: "page-area",
						Style:    core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), MinWidth: core.Pt(0), Position: core.Relative},
						Children: []core.Node{core.Func(pages[navigator.Current()])}}
				}),
				toastLayer(cx, store.Use(cx), navigator),
			}}
		return kit.PageBackground{Children: []core.Node{Sidebar{Nav: navigator, Block: block}, main, notices.dialogs(msgs), gate.dialogs(msgs)}}
	})
}

// toastLayer shows the stores' toast centred at the bottom of the page area, a new kit.Toast for every message so its time starts again. 撤销 puts the run's items back (store.Undo, which 编辑 > 撤销 shares); 查看 opens the run in 操作历史.
func toastLayer(cx *core.Scope, stores *store.Stores, navigator *nav.Navigator) core.Node {
	if stores == nil {
		return core.Group{}
	}
	toasts := stores.Toasts
	// shown is the toast on screen: it stays after the stores dismissed it until its exit has played (leaving), so it sinks away instead of vanishing.
	shown := core.NewSignal[*store.Toast](cx, nil)
	leaving := core.NewSignal(cx, false)
	cx.Effect(func() {
		t := toasts.Current()
		cx.Untrack(func() {
			if t != nil {
				leaving.Set(false)
				shown.Set(t)
			} else if shown.GetUntracked() != nil {
				leaving.Set(true)
			}
		})
	})
	gone := func() {
		if leaving.GetUntracked() {
			leaving.Set(false)
			shown.Set(nil)
		}
	}
	undo := stores.Undo
	return core.View{PointerEvents: core.PointerEventsBoxNone,
		Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(24), AlignItems: core.AlignCenter,
			Padding: core.Symmetric(0, 24), ZIndex: 10},
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			t := shown.Get()
			if t == nil {
				return core.Group{}
			}
			text := func() string {
				if t.UndoRun != "" && undo.Running() {
					return locales.For(cx).ToastUndoing()
				}
				return t.In(i18n.Language(cx))
			}
			var actions []kit.ToastAction
			if t.UndoRun != "" {
				actions = append(actions, kit.ToastAction{Text: locales.For(cx).ToastUndo(), TestID: "toast-undo", Busy: undo.Running, OnPress: undo.Start})
			}
			if t.ViewRun != "" {
				runID := t.ViewRun
				actions = append(actions, kit.ToastAction{Text: locales.For(cx).ToastView(), TestID: "toast-details", OnPress: func() { navigator.GoHistory("", runID) }})
			}
			if t.Recycled && stores.Trash.CanOpen() {
				actions = append(actions, kit.ToastAction{Text: sharedlocales.For(cx).OpenTrash(format.For(cx).Trash()), TestID: "toast-open-trash", OnPress: func() {
					stores.Trash.Open(func(err error) {
						if err != nil {
							toasts.Show(store.ErrorToast(err))
						}
					})
				}})
			}
			return kit.Toast{Text: text, Actions: actions, Duration: t.Duration, OnClose: toasts.Dismiss, Leaving: leaving.Get, OnGone: gone}
		})}}
}
