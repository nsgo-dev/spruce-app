package uninstall

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/uninstall/locales"
)

// action is the foot of the detail card, which stays in view while the details scroll: what uninstalling the picked app takes, and 卸载. While the app runs (macOS) it says so instead, with the one thing to do about it: quitting the app, going to it when it may be asking something, or finding what of it goes on.
func action(cx *core.Scope, lang string, s *State, actionRef *core.Ref) core.Node {
	pal := kit.PaletteOf(cx)
	running := core.NewMemo(cx, func() bool { return !s.windows && s.Running() })
	quitRef := new(core.Ref)
	// An uninstall asked for while the app runs goes to the button that quits it.
	held := core.Untracked(cx, s.Held)
	cx.Effect(func() {
		if n := s.Held(); n != held {
			held = n
			cx.AfterFunc(0, quitRef.Focus)
		}
	})
	// keyed is the app the keyboard quit: the button that takes that one's place, 卸载 or what is left to do about the app, takes the focus as soon as it can be pressed.
	keyed := ""
	hand := func(to *core.Ref) {
		keyed = ""
		cx.AfterFunc(0, to.Focus)
	}
	cx.Effect(func() {
		can, step, open, id := s.CanUninstall(), s.Quitting.Get(), running.Get(), s.Selected.Get()
		switch {
		case keyed == "":
		case id != keyed:
			keyed = ""
		case can:
			hand(actionRef)
		case open && step != QuitAsked:
			hand(quitRef)
		}
	})
	quit := func() {
		if quitRef.HoldsFocus() {
			keyed = s.Selected.GetUntracked()
		}
		s.Quit()
	}
	return core.Dynamic(func(*core.Scope) core.Node {
		if !running.Get() {
			return core.Func(func(cx *core.Scope) core.Node { return uninstallRow(cx, lang, s, actionRef) })
		}
		step := s.Quitting.Get()
		return core.Func(func(cx *core.Scope) core.Node { return runningRow(cx, pal, lang, s, step, quitRef, quit) })
	})
}

// actionRow is the foot's box: text beside button, or over it where they do not fit side by side.
func actionRow(testID string, border, background core.Color, children ...core.Node) core.View {
	return core.View{TestID: testID, Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, JustifyContent: core.JustifyEnd,
		RowGap: 10, ColumnGap: 14, FlexShrink: core.NoShrink, MinHeight: core.Pt(63), Padding: core.Symmetric(12, 22), Borders: core.Edges{Top: 1}, BorderColor: border, Background: background},
		Children: children}
}

// uninstallRow is 卸载 beside the size of what it moves to the Trash and what that is; a Windows program's own uninstaller decides what it takes, which the details say.
func uninstallRow(cx *core.Scope, lang string, s *State, actionRef *core.Ref) core.Node {
	pal, t := kit.PaletteOf(cx), locales.In(lang)
	button := kit.Button{Text: t.Uninstall(), Variant: kit.ButtonAccent, Large: true, Ref: actionRef, TestID: "uninstall", OnPress: s.Start, Disabled: func() bool { return !s.CanUninstall() }}
	if s.windows {
		return actionRow("action", pal.BorderSubtle, 0, button)
	}
	size := func() string {
		if s.Plan.Get() != nil {
			_, files := s.Totals()
			return format.BytesIn(s.BundleSize()+files, false)
		}
		// Until its leftovers are found the total is not known: the app's own size, when measured, else an ellipsis, or a dash once the lookup failed.
		if a, ok := s.App(); ok {
			if d := s.DetailsOf(a.ID); d.HasSize {
				return format.BytesIn(d.Size, false)
			}
		}
		if s.PlanErr.Get() != nil {
			return "—"
		}
		return "…"
	}
	takes := func() string {
		bin := trashName(lang, false)
		switch n, _ := s.Totals(); {
		case s.Plan.Get() == nil:
			return " "
		case n == 0:
			return t.TakesApp(bin)
		default:
			return t.TakesAppAndFiles(n, bin)
		}
	}
	what := kit.TextFunc(size, kit.FontCardTitle, kit.Semibold, pal.Text)
	what.TestID = "action-start"
	caption := kit.TextFunc(takes, kit.FontSmall, kit.Regular, pal.TextMuted)
	caption.TestID = "action-end"
	return actionRow("action", pal.BorderSubtle, 0,
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(130), MinWidth: core.Pt(0), Gap: 2}, Children: []core.Node{kit.Tabular(what), core.Show{When: func() bool { return s.PlanErr.Get() == nil }, Then: func(*core.Scope) core.Node { return kit.Tabular(caption) }}}},
		button)
}

// runningRow is why the running app cannot be uninstalled yet, at step of quitting it.
func runningRow(cx *core.Scope, pal kit.Palette, lang string, s *State, step QuitStep, quitRef *core.Ref, quit func()) core.Node {
	t := locales.In(lang)
	name := core.Untracked(cx, func() string { a, _ := s.App(); return a.Name })
	message := t.QuitNeeded()
	button := kit.Button{Text: t.QuitApp(name), Variant: kit.ButtonAccent, Large: true, Ref: quitRef, TestID: "quit-app", OnPress: quit}
	var lead core.Node = kit.Glyph{Name: "alert", Size: 16, Color: pal.Warning}
	switch step {
	case QuitAsked:
		message, lead = t.Quitting(), kit.Spinner{Size: 16, Label: t.Quitting()}
		button.Disabled = func() bool { return true }
	case QuitOpen:
		message = t.QuitOpen()
		button.Text, button.TestID, button.OnPress = t.SwitchTo(name), "show-app", s.ShowApp
	case QuitBackground:
		message = t.QuitBackground()
		button.Text, button.TestID, button.OnPress = t.ShowProcesses(), "show-processes", func() { nav.Use(cx).GoProcess(sysinfo.ProcessUsage{Name: name}) }
	}
	row := actionRow("running", pal.BorderWarning, pal.SurfaceWarning,
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(170), MinWidth: core.Pt(0)}, Children: []core.Node{
			lead,
			core.View{Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
				core.Text{Content: message, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.4, Color: pal.Warning}},
				kit.ErrorLine{Text: func() string { return s.QuitErr.Get().in(lang) }, TestID: "quit-error"},
			}},
		}}, button)
	row.Role = core.RoleAlert
	return row
}
