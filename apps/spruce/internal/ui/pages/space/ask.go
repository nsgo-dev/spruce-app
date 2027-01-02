package space

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/askai"
	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/space/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// askKey is a question whose answer is kept: the tool asked, the path and the language of the answer.
type askKey struct{ tool, path, lang string }

// Ask is the controller of 这是什么？, the dialog in which an AI tool the user has installed says what an entry is. Nothing is sent before Send, and the answer changes nothing of what the page lets the user do.
type Ask struct {
	cx       *core.Scope
	ctx      context.Context
	asker    Asker
	settings *store.Settings
	// answers are the ones kept (State.answers), so the same question is not asked twice.
	answers map[askKey]askai.Answer

	// Tools are the tools installed; without one the page does not offer to ask.
	Tools *core.Signal[[]askai.Tool]
	// Entry is the entry asked about, nil while the dialog is closed.
	Entry  *core.Signal[*app.SpaceEntry]
	Busy   *core.Signal[bool]
	Answer *core.Signal[*askai.Answer]
	Err    *core.Signal[sentence]
	// tool is the ID of the tool chosen, "" until the user chooses one here.
	tool *core.Signal[string]
	// stop ends the question running; a question that is not the newest (seq) no longer answers.
	stop context.CancelFunc
	seq  int
}

func newAsk(cx *core.Scope, asker Asker, settings *store.Settings, answers map[askKey]askai.Answer) *Ask {
	a := &Ask{cx: cx, ctx: cx.Context(), asker: asker, settings: settings, answers: answers,
		Tools:  core.NewSignalFunc[[]askai.Tool](cx, nil, nil),
		Entry:  core.NewSignal[*app.SpaceEntry](cx, nil),
		Busy:   core.NewSignal(cx, false),
		Answer: core.NewSignal[*askai.Answer](cx, nil),
		Err:    core.NewSignalFunc[sentence](cx, nil, nil),
		tool:   core.NewSignal(cx, ""),
	}
	if asker != nil {
		async.Do(cx, a.ctx, func(context.Context) ([]askai.Tool, error) { return asker.Tools(), nil }, func(found []askai.Tool, _ error) { a.Tools.Set(found) })
	}
	return a
}

// Installed reports whether there is a tool to ask; reading it subscribes.
func (a *Ask) Installed() bool { return len(a.Tools.Get()) > 0 }

// Can reports whether e can be asked about; reading it subscribes.
func (a *Ask) Can(e app.SpaceEntry) bool { return a.Installed() && !IsGroup(e) && e.Path != "" }

// Tool is the tool that is asked: the one chosen here, else the one chosen last time, else the first installed.
func (a *Ask) Tool() askai.Tool {
	found := a.Tools.Get()
	for _, id := range []string{a.tool.Get(), a.settings.Value().General.AskTool} {
		if i := slices.IndexFunc(found, func(t askai.Tool) bool { return t.ID == id }); i >= 0 {
			return found[i]
		}
	}
	if len(found) == 0 {
		return askai.Tool{}
	}
	return found[0]
}

// Choose asks the tool called id from now on; what another one answered gives way to what this one did, if it was asked before.
func (a *Ask) Choose(id string) {
	if id == core.Untracked(a.cx, a.Tool).ID {
		return
	}
	a.clear()
	a.tool.Set(id)
	// A choice that cannot be kept still holds until the page closes.
	a.settings.Change(func(s *settings.AppSettings) { s.General.AskTool = id })
	a.recall()
}

// Open shows the dialog for e.
func (a *Ask) Open(e app.SpaceEntry) {
	if !core.Untracked(a.cx, func() bool { return a.Can(e) }) {
		return
	}
	a.clear()
	a.Entry.Set(&e)
	a.recall()
}

// key is the question the dialog asks now.
func (a *Ask) key() askKey {
	return core.Untracked(a.cx, func() askKey { return askKey{a.Tool().ID, a.Entry.Get().Path, i18n.Language(a.cx)} })
}

// recall shows the answer kept to the question of the dialog, if there is one.
func (a *Ask) recall() {
	if got, ok := a.answers[a.key()]; ok {
		a.Answer.Set(&got)
	}
}

// Close closes the dialog and ends a question still running.
func (a *Ask) Close() {
	a.clear()
	a.Entry.Set(nil)
}

func (a *Ask) clear() {
	if a.stop != nil {
		a.stop()
		a.stop = nil
	}
	a.seq++
	a.Busy.Set(false)
	a.Answer.Set(nil)
	a.Err.Set(nil)
}

// Send asks the tool about the entry.
func (a *Ask) Send() {
	e, tool := a.Entry.GetUntracked(), core.Untracked(a.cx, a.Tool)
	if e == nil || a.Busy.GetUntracked() {
		return
	}
	a.clear()
	seq, key := a.seq, a.key()
	ctx, stop := context.WithCancel(a.ctx)
	a.stop = stop
	a.Busy.Set(true)
	t := locales.In(key.lang)
	a.cx.Announce(t.AskBusy())
	q := askai.Question{Path: e.Path, Folder: e.Kind == app.SpaceDir, Size: format.Bytes(e.Size), Modified: e.ModTime, Language: key.lang}
	async.Do(a.cx, ctx, func(ctx context.Context) (askai.Answer, error) { return a.asker.Ask(ctx, tool.ID, q) }, func(got askai.Answer, err error) {
		if seq != a.seq {
			return
		}
		stop()
		a.Busy.Set(false)
		if err != nil {
			a.Err.Set(askError(tool, err))
			return
		}
		a.answers[key] = got
		a.Answer.Set(&got)
		verdict, _, _ := verdictOf(t, got.Verdict)
		a.cx.Announce(strings.Join([]string{got.Owner, verdict, got.What, got.Consequence}, "\n"))
	})
}

// askError is what the dialog says when tool did not answer because of err.
func askError(tool askai.Tool, err error) sentence {
	return say(func(t locales.Messages) string {
		switch {
		case errors.Is(err, askai.ErrTimeout):
			return t.AskTimeout(tool.Name)
		case errors.Is(err, askai.ErrNoAnswer):
			return t.AskFailed(tool.Name, tool.ID)
		case errors.Is(err, askai.ErrOutdated):
			return t.AskOutdated(tool.Name)
		case errors.Is(err, askai.ErrNotInstalled):
			return t.AskMissing(tool.Name)
		}
		return t.AskProblem(tool.Name)
	})
}

// verdictOf is how the dialog draws v: its words, its glyph and its level.
func verdictOf(t locales.Messages, v askai.Verdict) (text, glyph string, level kit.Level) {
	switch v {
	case askai.VerdictRebuilt:
		return t.AskRebuilt(), "undo", kit.LevelNormal
	case askai.VerdictLost:
		return t.AskLost(), "alert", kit.LevelWarning
	}
	return t.AskUnknown(), "", kit.LevelNormal
}

// askActions are what the dialog can do with the entry beside asking about it.
type askActions struct {
	Reveal func(app.SpaceEntry)
	// RevealErr says why the last Reveal failed.
	RevealErr func() string
	// CanTrash reports whether the page offers to move the entry at all, Busy whether it cannot now.
	CanTrash func(app.SpaceEntry) bool
	Busy     func() bool
	Close    func()
	Trash    func(app.SpaceEntry)
}

// askDialog is the dialog of a: what is sent, the choice of the tool when there are several, and the answer, after which the entry can be moved to the Trash as from its row.
func askDialog(cx *core.Scope, lang string, a *Ask, do askActions) core.Node {
	t, names, pal := locales.In(lang), format.In(lang), kit.PaletteOf(cx)
	small := func(text string) core.Node { return kit.Text(text, kit.FontSmall, kit.Regular, pal.TextMuted) }
	// The dialog keeps the last entry while it goes.
	var last app.SpaceEntry
	entry := func() app.SpaceEntry {
		if e := a.Entry.Get(); e != nil {
			last = *e
		}
		return last
	}
	path := func() string {
		if e := entry(); e.Path != "" {
			return a.asker.Hide(e.Path)
		}
		return ""
	}
	facts := func() string {
		e := entry()
		kind := t.AskFile()
		if e.Kind == app.SpaceDir {
			kind = t.AskFolder()
		}
		parts := []string{kind, format.Bytes(e.Size)}
		if !e.ModTime.IsZero() {
			parts = append(parts, t.AskModified(i18n.FormatDate(lang, e.ModTime, i18n.DateOptions{Skeleton: "yMMMd"})))
		}
		return strings.Join(parts, " · ")
	}
	sent := core.View{TestID: "ask-sent", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Edges{Top: 10, Right: 8, Bottom: 10, Left: 14}, CornerRadius: kit.RadiusNavIcon, Background: pal.RowIconBg}, Children: []core.Node{
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 3}, Children: []core.Node{
			kit.TextFunc(path, kit.FontBody, kit.Regular, pal.Text),
			kit.TextFunc(facts, kit.FontSmall, kit.Regular, pal.TextMuted),
		}},
		kit.IconButton{Glyph: "reveal", Label: t.ShowIn(names.FileManager()), TestID: "ask-reveal", OnPress: func() { do.Reveal(entry()) }},
	}}
	// Under what is sent: where it goes, then that the wait is usual; an answer needs neither.
	where := core.Dynamic(func(*core.Scope) core.Node {
		switch {
		case a.Busy.Get():
			return core.View{TestID: "ask-wait", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7}, Children: []core.Node{kit.Spinner{Size: 14, Label: t.AskBusy()}, small(t.AskWait())}}
		case a.Answer.Get() == nil:
			return small(t.AskPrivacy(a.Tool().Name))
		}
		return nil
	})
	choice := core.Dynamic(func(*core.Scope) core.Node {
		found := a.Tools.Get()
		if len(found) < 2 {
			return nil
		}
		options := make([]kit.Option[string], len(found))
		for i, tool := range found {
			options[i] = kit.Option[string]{Value: tool.ID, Label: tool.Name, TestID: "ask-tool-" + tool.ID}
		}
		return kit.Segmented[string]{Label: t.AskTool(), Options: options, Value: func() string { return a.Tool().ID }, OnChange: a.Choose, Disabled: a.Busy.Get, TestID: "ask-tools"}
	})
	answer := core.Dynamic(func(*core.Scope) core.Node {
		got := a.Answer.Get()
		if got == nil {
			return nil
		}
		var head []core.Node
		if got.Owner != "" {
			head = append(head, core.View{Style: core.Style{FlexShrink: core.Shrink(1), MaxWidth: core.Pct(100)}, Children: []core.Node{kit.Text(got.Owner, kit.FontCardTitle, kit.Semibold, pal.Text)}})
		}
		verdict, glyph, level := verdictOf(t, got.Verdict)
		head = append(head, kit.Badge{Text: verdict, Glyph: glyph, Level: level, TestID: "ask-verdict"})
		lines := []core.Node{
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, ColumnGap: 8, RowGap: 4}, Children: head},
			kit.Text(got.What, kit.FontBody, kit.Regular, pal.Text),
		}
		if got.Consequence != "" {
			lines = append(lines, kit.Text(got.Consequence, kit.FontBody, kit.Regular, pal.Text))
		}
		return kit.Appear{Entrance: kit.EnterFade, Children: []core.Node{
			core.View{TestID: "ask-answer", Style: core.Style{Gap: 8}, Children: append(lines, small(t.AskCaveat(a.Tool().Name)))}}}
	})
	return kit.Dialog{Open: func() bool { return a.Entry.Get() != nil }, Title: t.WhatIsThis(), Description: func() string { return path() + "\n" + facts() }, OnClose: do.Close, TestID: "ask-dialog",
		Children: []core.Node{core.Scroll{Style: core.Style{Width: core.Pt(400), MaxWidth: core.Pct(100), FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}, Children: []core.Node{
			core.View{Style: core.Style{Gap: 14, TextAlign: core.TextAlignLeft}, Children: []core.Node{
				core.View{Style: core.Style{Gap: 8}, Children: []core.Node{sent, kit.ErrorLine{Text: do.RevealErr, TestID: "ask-reveal-error"}, where}},
				choice, answer, kit.ErrorLine{Text: func() string { return a.Err.Get().in(lang) }, TestID: "ask-error"},
			}}}}},
		Actions: []kit.DialogAction{
			{Text: t.MoveToTrash(names.Trash()), Variant: kit.ButtonGhost, Disabled: do.Busy, Hidden: func() bool { return a.Answer.Get() == nil || !do.CanTrash(entry()) }, TestID: "ask-trash",
				OnPress: func() {
					e := entry()
					do.Close()
					do.Trash(e)
				}},
			{Text: t.AskClose(), Variant: kit.ButtonGhost, Initial: true, OnPress: do.Close, TestID: "ask-close"},
			{TextFunc: func() string {
				if a.Busy.Get() {
					return t.AskBusy()
				}
				return t.AskSend(a.Tool().Name)
			}, Variant: kit.ButtonLight, Initial: true, OnPress: a.Send, Busy: a.Busy.Get, Hidden: func() bool { return a.Answer.Get() != nil }, TestID: "ask-send"},
		}}
}
