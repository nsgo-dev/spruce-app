// Package uninstall is the 应用卸载 page: the installed apps with their sizes, icons and last use, the picked app's details and leftovers, and the uninstall itself. On macOS the app and the checked leftovers go to the Trash; on Windows the program's own uninstaller runs, then the page offers what it left in the user's folders.
package uninstall

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/uninstall/locales"
)

// bodyMode is what the page's body shows.
type bodyMode uint8

const (
	bodyLoading bodyMode = iota
	bodyFailed
	bodyEmpty
	bodyApps
)

// Page is the 应用卸载 page, over the State Provide made: it reads the apps on its first showing and shows them as they were on the next ones. A change of the app's language builds it again in that language; what it shows is the State's, which stays.
func Page(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		lang := i18n.Language(cx)
		return core.Func(func(cx *core.Scope) core.Node { return pageIn(cx, lang) })
	})
}

// pageIn is Page in lang.
func pageIn(cx *core.Scope, lang string) core.Node {
	t := locales.In(lang)
	s := stateKey.Use(cx)
	s.Visit()
	actionRef, searchRef := new(core.Ref), new(core.Ref)
	windows := s.Windows()
	bin := trashName(lang, windows)
	// ⌘R reads the list again, ⌘F goes to the search field; the others are about the picked app, 移到废纸篓 asking first as 卸载 does.
	trash := func() {
		if core.Untracked(cx, func() bool { return s.Can(nav.CommandTrash) }) {
			s.Start()
		}
	}
	nav.UseCommands(cx, nav.Commands{Refresh: s.Refresh, Find: searchRef.Focus,
		Busy:   func() bool { return s.Fetching.Get() || s.Step.Get() != StepIdle },
		Reveal: s.RevealPicked, Trash: trash, Copy: func() { s.CopyPicked(cx) }, Can: s.Can})
	// ⌘⌫ asks to uninstall the picked app until the application menu has an item with that shortcut, which then takes it. Windows' own key for it is Delete.
	cx.OnKeyWith("mod+backspace", core.KeyOptions{YieldsToMenu: true}, trash)
	if windows {
		cx.OnKeyWith("delete", core.KeyOptions{When: core.KeyNotEditing}, trash)
	}
	// Coming back to Spruce after quitting the picked app clears its 运行中 at once.
	lifecycle := core.Untracked(cx, cx.Env().Lifecycle)
	cx.Effect(func() {
		now := cx.Env().Lifecycle()
		if now == core.LifecycleActive && lifecycle != core.LifecycleActive {
			cx.Untrack(s.Active)
		}
		lifecycle = now
	})

	refresh := kit.Button{Variant: kit.ButtonGhost, TestID: "refresh", Disabled: s.Fetching.Get, OnPress: s.Refresh,
		TextFunc: func() string {
			if s.Fetching.Get() && s.Apps.Get() != nil {
				return t.Refreshing()
			}
			return t.Refresh()
		}}

	type bodyKey struct {
		mode bodyMode
		err  string
	}
	key := core.NewMemo(cx, func() bodyKey {
		switch {
		case !s.Loaded.Get():
			return bodyKey{mode: bodyLoading}
		case s.AppsErr.Get() != nil:
			return bodyKey{mode: bodyFailed, err: s.AppsErr.Get().in(lang)}
		case len(s.Apps.Get()) == 0:
			return bodyKey{mode: bodyEmpty}
		}
		return bodyKey{mode: bodyApps}
	})
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		k := key.Get()
		return core.Func(func(cx *core.Scope) core.Node {
			switch k.mode {
			case bodyLoading:
				return core.View{Role: core.RoleGroup, Label: t.InstalledApps(), Busy: func() bool { return true }, TestID: "apps-loading",
					Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 12, Padding: core.Symmetric(24, 0)},
					Children: []core.Node{
						kit.ProgressRing{Size: 64, Label: t.LoadingLabel()},
						core.Text{Content: t.Loading(), Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontSubheading, LineHeightMultiple: 1.5,
							Color: kit.PaletteOf(cx).TextOverlaySub}},
					}}
			case bodyFailed:
				return kit.EmptyState{Title: t.LoadFailed(), Description: k.err, Tone: kit.ToneRed, Glyph: "error", TestID: "apps-error",
					Action: kit.Button{Text: t.Retry(), Variant: kit.ButtonGhost, OnPress: s.LoadApps, TestID: "retry"}}
			case bodyEmpty:
				desc := t.EmptyMac()
				if windows {
					desc = t.EmptyWindows()
				}
				return kit.EmptyState{Title: t.EmptyTitle(), Description: desc, Tone: kit.ToneBlue, Glyph: nav.Uninstall.Meta().Glyph, TestID: "apps-empty"}
			}
			return columns(cx, lang, s, searchRef)
		})
	})

	footnote := t.FootnoteMac()
	if windows {
		footnote = t.FootnoteWindows(bin)
	}

	bar := kit.ActionBar{
		Start: func() kit.Stat {
			_, ok := s.App()
			switch {
			case !ok:
				return kit.Stat{Label: t.Selected(), Value: t.SelectedItems(0)}
			case windows:
				return kit.Stat{Label: t.Selected(), Value: t.OneProgram()}
			}
			n, _ := s.Totals()
			return kit.Stat{Label: t.Selected(), Value: t.SelectedItems(1 + n)}
		},
		End: func() kit.Stat {
			if windows {
				return kit.Stat{Label: t.Method(), Value: t.OwnUninstaller()}
			}
			label := t.ToTrash(bin)
			a, ok := s.App()
			if !ok {
				return kit.Stat{Label: label, Value: format.BytesIn(0, windows)}
			}
			if s.Plan.Get() == nil {
				// Until its leftovers are found the total is not known: the app's own size, when measured, else an ellipsis, or a dash once the lookup failed.
				if d := s.DetailsOf(a.ID); d.HasSize {
					return kit.Stat{Label: label, Value: format.BytesIn(d.Size, windows)}
				}
				if s.PlanErr.Get() != nil {
					return kit.Stat{Label: label, Value: "—"}
				}
				return kit.Stat{Label: label, Value: "…"}
			}
			_, size := s.Totals()
			return kit.Stat{Label: label, Value: format.BytesIn(s.BundleSize()+size, windows)}
		},
		Button: kit.ActionButton{Label: t.Uninstall(), Ref: actionRef, TestID: "uninstall", OnPress: s.Start, Disabled: func() bool { return !s.CanUninstall() },
			Tooltip: blockedTip(cx, lang, s)},
	}

	return core.Group{
		column{Children: []core.Node{
			kit.PageHeader{Route: nav.Uninstall, Actions: []core.Node{refresh}},
			body,
			core.Text{Content: footnote, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontSmall, LineHeightMultiple: 1.5, Color: kit.PaletteOf(cx).TextMuted}},
			bar,
		}},
		kit.LiveStatus{Text: func() string { return s.LiveText(lang) }},
		flow(cx, lang, s, actionRef),
	}
}

// blockedTip is the tooltip of 卸载 while the picked app runs, which says why it is off; it shows nothing otherwise.
func blockedTip(cx *core.Scope, lang string, s *State) core.Node {
	reason := core.NewMemo(cx, func() string {
		if a, ok := s.App(); ok && !s.windows && s.Running() {
			return locales.In(lang).QuitFirst(a.Name)
		}
		return ""
	})
	return core.Dynamic(func(*core.Scope) core.Node {
		r := reason.Get()
		if r == "" {
			return core.Group{}
		}
		return core.Func(func(cx *core.Scope) core.Node { return kit.TooltipOf(kit.PaletteOf(cx), r) })
	})
}

// column is the page's column as kit.Page lays it out, without its scroll view: the columns take the height between the header and the action bar and scroll inside, as the design's grid row minmax(0, 1fr) does, which a scroll view's unbounded content height cannot. It fills the shell's main area absolutely, so its content never sizes the main area. The window's minimum height leaves the columns more than their 300-point minimum, so the page itself never needs to scroll.
type column struct {
	Children []core.Node
}

// Render implements core.Node.
func (c column) Render(*core.Scope) core.Node {
	return core.View{TestID: "uninstall-page", Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0),
		Left: core.Pt(0), Gap: 18, Padding: core.Edges{Left: 32, Right: 32, Bottom: 24}}, Children: c.Children}
}

// narrowBelow is the width of the columns under which they share it evenly and the rows drop the App Store badge: the design's 1080-point window less the sidebar and the page's margins.
const narrowBelow = 1080 - kit.SidebarWidth - 64

// columns is the page's body once the apps are listed: the app list and the picked app side by side, filling the height between the header and the action bar. On macOS an app dragged in from the Finder is picked in the list.
func columns(cx *core.Scope, lang string, s *State, searchRef *core.Ref) core.Node {
	narrow := core.NewSignal(cx, false)
	share := func(grow float32, minWide, minNarrow core.Points) func() core.Style {
		return func() core.Style {
			if narrow.Get() {
				return core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinWidth: core.Pt(minNarrow), MinHeight: core.Pt(0)}
			}
			return core.Style{FlexGrow: grow, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinWidth: core.Pt(minWide), MinHeight: core.Pt(0)}
		}
	}
	body := core.View{
		OnLayout: func(b core.Bounds) { narrow.Set(b.Size.Width <= narrowBelow) },
		Style:    core.Style{Direction: core.Row, Gap: 16, FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(300)},
		Children: []core.Node{
			core.View{StyleFunc: share(1, 280, 260), Children: []core.Node{appList(cx, lang, s, searchRef, narrow.Get)}},
			core.View{StyleFunc: share(1.15, 300, 280), Children: []core.Node{detail(cx, lang, s)}},
		},
	}
	if s.Windows() {
		// A Windows program is no single item to drag here.
		return body
	}
	return kit.FileDrop{Can: s.CanDrop, OnDrop: s.Drop, Radius: kit.RadiusCard}.On(cx, body)
}
