package uninstall

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/uninstall/locales"
)

// flowKey is what the dialog or overlay on screen is built from; a change of it builds another.
type flowKey struct {
	step Step
	// launched is set once a Windows uninstaller runs (the waiting overlay's title).
	launched bool
	// recheck is what 再次检查 found (a line of the still-installed card).
	recheck string
}

// flow is the dialog or overlay of the step the uninstall is at, over the main area. A dialog that goes with its step does not give the focus back itself, so the page gives it to 卸载 after 取消; after the done card the list lands near the app it was about (State.Close), and keeps the keys it had.
func flow(cx *core.Scope, lang string, s *State, actionRef *core.Ref) core.Node {
	t := locales.In(lang)
	windows := s.Windows()
	bin := trashName(lang, windows)
	key := core.NewMemo(cx, func() flowKey {
		k := flowKey{step: s.Step.Get()}
		switch k.step {
		case StepWaiting:
			k.launched = s.Launched.Get()
		case StepNotRemoved:
			k.recheck = s.RecheckErr.Get().in(lang)
		}
		return k
	})
	at := func(step Step) func() bool { return func() bool { return s.Step.Get() == step } }
	return core.Dynamic(func(cx *core.Scope) core.Node {
		k := key.Get()
		return core.Func(func(cx *core.Scope) core.Node {
			target := s.Target.GetUntracked()
			switch k.step {
			case StepConfirm:
				message := t.ConfirmUninstaller(target.Name, bin)
				confirm := t.OpenUninstaller()
				if !windows {
					var n int
					var size int64
					core.Untracked(cx, func() struct{} {
						n, size = s.Totals()
						size += s.BundleSize()
						return struct{}{}
					})
					message = ConfirmMessage(lang, target.Name, n, size, false)
					confirm = t.Uninstall()
				}
				return kit.ConfirmDialog{Open: at(StepConfirm), Title: t.ConfirmTitle(target.Name), Lines: []string{message}, ConfirmLabel: confirm,
					OnConfirm: s.Confirm, OnCancel: func() { s.Cancel(); actionRef.Focus() }, TestID: "confirm"}
			case StepRemoving:
				return kit.Overlay{Open: at(StepRemoving), Title: t.Uninstalling(target.Name), TestID: "removing",
					Sub: func() string { return t.MovingBack(bin) },
					Ring: kit.ProgressRing{Value: func() (float64, bool) {
						p := s.Progress.Get()
						if p.Total <= 0 {
							return 0, false
						}
						return float64(p.Done) / float64(p.Total), true
					}},
					Lines:    func() []string { return removingLines(lang, s.Progress.Get(), windows) },
					OnCancel: s.Stop}
			case StepWaiting:
				title := t.Opening()
				if k.launched {
					title = t.Waiting()
				}
				return kit.Overlay{Open: at(StepWaiting), Title: title, TestID: "waiting", CancelLabel: t.StopWaiting(), OnCancel: s.Stop,
					Sub: func() string { return t.WaitingSub(target.Name) },
					Note: func() string {
						if s.Launched.Get() {
							return ""
						}
						return t.WaitingAdmin()
					}}
			case StepNotRemoved:
				first := t.NotRemovedStopped(target.Name)
				if s.Waited.GetUntracked() {
					first = t.NotRemovedExited(target.Name)
				}
				lines := []string{first, t.NotRemovedHint()}
				if k.recheck != "" {
					lines = append(lines, k.recheck)
				}
				return kit.DoneDialog{Open: at(StepNotRemoved), Title: t.NotRemovedTitle(), Big: t.NotUninstalled(), Lines: lines, OnClose: s.Close, TestID: "not-removed",
					Children: []core.Node{kit.Button{Variant: kit.ButtonGhost, Disabled: s.Checking.Get, OnPress: s.Recheck, TestID: "recheck",
						TextFunc: func() string {
							if s.Checking.Get() {
								return t.Checking()
							}
							return t.CheckAgain()
						}}}}
			case StepLeftovers:
				return leftoversDialog(cx, lang, s, at(StepLeftovers))
			case StepDone:
				sum := s.Summary.GetUntracked()(lang)
				var undo []core.Node
				if s.UndoRun() != "" {
					undo = []core.Node{kit.Button{Text: t.Undo(), Variant: kit.ButtonGhost, OnPress: s.Undo, TestID: "done-undo"}}
				}
				return kit.DoneDialog{Open: at(StepDone), Title: sum.Title, Big: sum.Big, Lines: sum.Lines, Succeeded: sum.Succeeded, OnClose: s.Close,
					TestID: "done", Children: undo}
			}
			return core.Group{}
		})
	})
}

// removingLines are the removal overlay's progress line and the item it is at.
func removingLines(lang string, p cleanup.Progress, windows bool) []string {
	lines := []string{ProgressLine(lang, p, windows)}
	if p.Path != "" {
		lines = append(lines, format.TruncateMiddle(p.Path, 64))
	}
	return lines
}

// leftoversDialog offers what a Windows program left in the user's folders once its uninstaller removed it. Escape keeps them.
func leftoversDialog(cx *core.Scope, lang string, s *State, open func() bool) core.Node {
	pal := kit.PaletteOf(cx)
	t := locales.In(lang)
	windows := s.Windows()
	bin := trashName(lang, windows)
	name := s.Target.GetUntracked().Name
	totals := func() (int, int64) { return CheckedTotals(s.Found.Get().Leftovers, s.FoundChecked.Get()) }
	return kit.Dialog{Open: open, Title: t.LeftoversTitle(name), OnClose: s.Keep, TestID: "leftovers-dialog", Children: []core.Node{
		core.Text{Content: t.LeftoversMessage(name, bin),
			Style: core.Style{MaxWidth: core.Pct(100), FontFamily: kit.FontSans(), FontSize: kit.FontSubheading, LineHeightMultiple: 1.6, Color: pal.TextNavFooter}},
		core.Scroll{Style: core.Style{FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), AlignSelf: core.AlignStretch}, Children: []core.Node{
			LeftoverList{
				Lang:      lang,
				Leftovers: func() []app.UninstallLeftover { return s.Found.Get().Leftovers },
				Checked:   s.FoundChecked.Get,
				OnToggle:  s.ToggleFound,
				OnSet:     func(set map[string]bool) { s.FoundChecked.Set(set) },
				OnReveal:  s.Reveal,
				Windows:   windows,
			},
		}},
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 12, Margin: core.Edges{Top: 10}},
			Children: []core.Node{
				kit.Button{Text: t.Keep(), Variant: kit.ButtonGhost, Large: true, OnPress: s.Keep, TestID: "keep"},
				kit.Button{Variant: kit.ButtonLight, Large: true, OnPress: s.RemoveFound, TestID: "remove-found",
					Disabled: func() bool { n, _ := totals(); return n == 0 },
					TextFunc: func() string {
						_, size := totals()
						return t.MoveFound(bin, format.BytesIn(size, windows))
					}},
			}},
	}}
}
