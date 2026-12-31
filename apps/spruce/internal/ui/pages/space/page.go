// Package space is the 空间透视 page: pick a disk or a folder, watch the scan, then browse where the space went (a treemap and a list of the open folder, and the largest files) and move what is not needed to the Trash. Its controller lives with the app (Provide): a scan goes on while another page shows, and coming back shows the page as it was left, the running scan or the results at the folder and tab left open.
package space

import (
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/space/locales"
	"spruce/apps/spruce/internal/ui/store"
	applocales "spruce/apps/spruce/locales"
)

// inLanguage is what build makes in the language the app shows, built again when that changes; the State and the Results it shows stay.
func inLanguage(build func(cx *core.Scope, lang string) core.Node) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		lang := i18n.Language(cx)
		return core.Func(func(cx *core.Scope) core.Node { return build(cx, lang) })
	})
}

// Page is the 空间透视 page. A link that asked it for a folder (空间变化's 在空间透视中查看, Navigator.GoSpace) starts scanning that folder as it opens; an undo of one of its moves scans its location again.
func Page(cx *core.Scope) core.Node {
	deps := DepsKey.Use(cx)
	s := stateKey.Use(cx)
	if s == nil {
		s = NewState(cx, deps.Space)
	}
	phase := core.NewMemo(cx, s.Phase)
	if n := nav.Use(cx); n != nil {
		if path := n.TakeSpacePath(); path != "" {
			s.ScanPath(path)
		}
	}
	if stores := store.Use(cx); stores != nil {
		// As the page opens and after every undo: an undo of one of its moves may have come while another page showed.
		cx.Effect(func() {
			stores.Overview.LastUndo()
			cx.Untrack(func() { s.Undone(stores.Overview.Undid) })
		})
	}
	// The menu's 重新检查 (Cmd+R) scans the location of the results again.
	nav.UseCommands(cx, commands(s))
	// Back (Escape) stops a scan; the results take it first to go up a folder (resultsView).
	cx.OnBackPress(func() bool {
		if s.Scanning.GetUntracked() == nil {
			return false
		}
		s.Stop()
		return true
	})

	actions := core.Dynamic(func(cx *core.Scope) core.Node {
		t := locales.In(i18n.Language(cx))
		switch phase.Get() {
		case PhaseResults:
			return kit.Button{Text: t.ChangeLocation(), Variant: kit.ButtonGhost, TestID: "change-location", OnPress: s.ChangeLocation}
		case PhaseStart:
			choose := kit.Button{Variant: kit.ButtonGhost, TestID: "choose-folder", Disabled: s.Choosing.Get, OnPress: func() { s.Choose(cx) },
				TextFunc: func() string {
					if s.Choosing.Get() {
						return t.Choosing()
					}
					return t.ChooseFolder()
				}}
			if sum := s.Current.Get(); sum != nil {
				return core.Group{kit.Button{Text: t.ReturnTo(engmsg.Named(i18n.Language(cx), sum.Label, sum.Name)), Variant: kit.ButtonGhost, TestID: "return-results", OnPress: s.Return}, choose}
			}
			return choose
		}
		return core.Group{}
	})

	body := core.Dynamic(func(*core.Scope) core.Node {
		switch phase.Get() {
		case PhaseStart:
			return inLanguage(func(cx *core.Scope, lang string) core.Node { return startView(cx, lang, s, deps.Files) })
		case PhaseScanning:
			return inLanguage(func(cx *core.Scope, lang string) core.Node { return scanningView(cx, lang, s) })
		case PhaseResults:
			return core.Func(func(cx *core.Scope) core.Node { return resultsPhase(cx, s, deps.Files) })
		}
		return core.Group{}
	})

	// The action bar is pinned under the results, so the totals and 重新扫描 stay in view whatever shows above them.
	footer := core.Dynamic(func(*core.Scope) core.Node {
		if phase.Get() != PhaseResults {
			return core.Group{}
		}
		return inLanguage(func(cx *core.Scope, lang string) core.Node { return actionBar(cx, lang, s) })
	})

	tabs := core.Dynamic(func(cx *core.Scope) core.Node {
		t := locales.For(cx)
		r := s.results.Get()
		if r == nil || phase.Get() != PhaseResults {
			return nil
		}
		return kit.Tabs[Tab]{Label: t.ViewAs(), Value: r.Tab.Get, OnChange: r.SetTab,
			Options: []kit.Option[Tab]{{Value: TabMap, Label: t.TabMap(), Glyph: "dashboard", TestID: "tab-map"}, {Value: TabLarge, Label: t.TabLarge(), Glyph: "file", TestID: "tab-large"}}}
	})
	return kit.Page{TestID: "space-page", Tabs: tabs, Section: func() string {
		if r := s.results.Get(); r != nil && r.Tab.Get() == TabLarge {
			return "large"
		}
		return "map"
	}, Header: kit.PageHeader{Route: nav.Space, Actions: []core.Node{actions}}, Children: []core.Node{body}, Footer: footer}
}

// commands are the page's commands in any phase; the results add theirs (resultsView).
func commands(s *State) nav.Commands {
	return nav.Commands{Refresh: s.Rescan, Busy: func() bool { return s.Current.Get() == nil || s.Scanning.Get() != nil }}
}

// scanningView takes the page's place while a scan of a new location runs: the ring, which fills against the disk's used space for a disk and spins for a folder (a walk cannot know its length in advance), the files and space counted so far, the folder being read and 停止 (Escape too).
func scanningView(cx *core.Scope, lang string, s *State) core.Node {
	t := locales.In(lang)
	pal := kit.PaletteOf(cx)
	req := s.Scanning.GetUntracked()
	title := t.Analyzing(engmsg.Named(lang, req.Label, req.Name))
	return core.View{Role: core.RoleGroup, Label: title, Busy: func() bool { return true }, TestID: "space-scanning",
		Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 12, Padding: core.Symmetric(24, 0)},
		Children: []core.Node{
			kit.ProgressRing{Size: 120, Label: title, Value: s.Fraction, TestID: "space-scan-ring", Children: []core.Node{
				kit.Tabular(core.Text{ContentFunc: s.Percent, TestID: "space-scan-percent",
					Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontCardTitle, FontWeight: kit.Bold, Color: pal.Text}}),
			}},
			kit.Text(title, kit.FontTitle, kit.Bold, pal.Text),
			core.Text{ContentFunc: func() string {
				p := s.Progress.Get()
				if p == nil {
					return t.Preparing()
				}
				return t.Scanned(int(p.Files), format.Bytes(p.Bytes))
			}, Style: core.Style{MaxWidth: core.Pt(440), TextAlign: core.TextAlignCenter, LineHeightMultiple: 1.5, FontFamily: kit.FontSans(),
				FontSize: kit.FontSubheading, FontVariant: core.FontTabularNums, Color: pal.TextOverlaySub}},
			core.Text{ContentFunc: func() string {
				if p := s.Progress.Get(); p != nil && p.Path != "" {
					return format.TruncateMiddle(p.Path, 64)
				}
				return " "
			}, MaxLines: 1, EllipsizeMode: core.EllipsizeTail, TestID: "space-scan-path",
				Style: core.Style{MaxWidth: core.Pt(520), FontFamily: kit.FontSans(), FontSize: kit.FontBody, FontVariant: core.FontTabularNums,
					Color: pal.TextMuted}},
			kit.Button{Text: t.Stop(), Variant: kit.ButtonGhost, TestID: "space-stop", OnPress: s.Stop},
		}}
}

// resultsPhase is the page after a scan: why a scan failed, if one did, and the scan's results. One controller shows the location's results while the page does; a newer scan of the location moves it onto that scan where it was (Results.Rescanned), and while that scan runs the results stay, dimmed.
func resultsPhase(cx *core.Scope, s *State, files Files) core.Node {
	stores := store.Use(cx)
	moves := Moves{Undo: func() bool { return stores.Overview.State().CanUndo }, Bump: stores.Trash.Bump, Toast: stores.Toasts.Show}
	scanID := core.NewMemo(cx, func() string {
		if sum := s.Current.Get(); sum != nil {
			return sum.ScanID
		}
		return ""
	})
	summary := s.summary
	has := core.NewMemo(cx, func() bool { return scanID.Get() != "" })
	return core.Group{
		kit.ErrorLine{Text: func() string { return s.Err.Get().in(i18n.Language(cx)) }, TestID: "space-error"},
		core.Dynamic(func(*core.Scope) core.Node {
			if !has.Get() {
				return core.Group{}
			}
			return core.Func(func(cx *core.Scope) core.Node {
				r := NewResults(cx, s, core.Untracked(cx, summary), files, moves)
				s.results.Set(r)
				cx.Cleanup(func() { s.results.Set(nil) })
				cx.Effect(func() {
					if id := scanID.Get(); id != r.scanID {
						cx.Untrack(func() { r.Rescanned(summary()) })
					}
				})
				return inLanguage(func(cx *core.Scope, lang string) core.Node { return resultsView(cx, lang, r, summary) })
			})
		}),
	}
}

// barMode is what the action bar under the results shows.
type barMode uint8

// The bar shows the results' totals with 重新扫描, a scan of their location running with 停止, or the large files chosen with 移到废纸篓.
const (
	barResults barMode = iota
	barRescanning
	barChosen
)

// actionBar is the bar pinned under the results: resultsBar, rescanningBar while their location is scanned again, or chosenBar while rows of 大文件 are chosen.
func actionBar(cx *core.Scope, lang string, s *State) core.Node {
	summary := s.summary
	mode := core.NewMemo(cx, func() barMode {
		switch r := s.results.Get(); {
		case s.InPlace():
			return barRescanning
		case r != nil && r.Tab.Get() == TabLarge && len(r.ChosenEntries()) > 0:
			return barChosen
		}
		return barResults
	})
	return core.Dynamic(func(*core.Scope) core.Node {
		switch mode.Get() {
		case barRescanning:
			return core.Func(func(*core.Scope) core.Node { return rescanningBar(lang, s, summary) })
		case barChosen:
			return core.Func(func(cx *core.Scope) core.Node { return chosenBar(lang, core.Untracked(cx, s.results.Get)) })
		}
		return core.Func(func(*core.Scope) core.Node { return resultsBar(lang, s, summary) })
	})
}

// chosenBar is the action bar while rows of 大文件 are chosen: how many, 移到废纸篓 for all of them in one move, and their size.
func chosenBar(lang string, r *Results) core.Node {
	t := locales.In(lang)
	return kit.ActionBar{
		Start: func() kit.Stat {
			return kit.Stat{Label: t.Selected(), Value: t.SelectedItems(len(r.ChosenEntries()))}
		},
		End: func() kit.Stat {
			var size int64
			for _, e := range r.ChosenEntries() {
				size += e.Size
			}
			return kit.Stat{Label: t.Total(), Value: format.Bytes(size)}
		},
		Button: kit.ActionButton{Label: t.MoveToTrash(format.In(lang).Trash()), TestID: "trash-chosen", Disabled: r.Trashing.Get,
			OnPress: func() { r.RequestTrash(r.ChosenEntries()...) }},
	}
}

// resultsBar is the action bar under the results: the scanned location's size, 重新扫描 and when it was scanned.
func resultsBar(lang string, s *State, summary func() app.SpaceSummary) core.Node {
	t := locales.In(lang)
	return kit.ActionBar{
		Start: func() kit.Stat {
			sum := summary()
			return kit.Stat{Label: engmsg.Named(lang, sum.Label, sum.Name), Value: format.Bytes(sum.Root.Size)}
		},
		End: func() kit.Stat {
			when := format.In(lang).Relative(summary().ScannedAt, time.Now())
			if when == "" {
				when = applocales.In(lang).JustNow()
			}
			return kit.Stat{Label: t.LastScan(), Value: when}
		},
		Button: kit.ActionButton{Label: t.Rescan(), TestID: "rescan", OnPress: s.Rescan},
	}
}

// rescanningBar is the action bar while the location of the results is scanned again: what the scan counted, 停止 and how far it is against the last scan's size.
func rescanningBar(lang string, s *State, summary func() app.SpaceSummary) core.Node {
	t := locales.In(lang)
	return kit.ActionBar{
		Start: func() kit.Stat {
			counted := t.Preparing()
			if p := s.Progress.Get(); p != nil {
				counted = format.Bytes(p.Bytes)
			}
			sum := summary()
			return kit.Stat{Label: engmsg.Named(lang, sum.Label, sum.Name), Value: counted}
		},
		End: func() kit.Stat {
			return kit.Stat{Label: t.Rescanning(), Value: s.Percent()}
		},
		Button: kit.ActionButton{Label: t.Stop(), TestID: "space-stop", OnPress: s.Stop},
	}
}

// resultsView is one scan's results: the banner for folders it could not read, the 空间分布 and 大文件 tabs with what they show, the notices, and the confirmation before a move to the Trash that cannot be undone from Spruce (Windows) or is easy to make by mistake. Back (Escape, Cmd+[), Backspace and Cmd+↑ go up a folder; Cmd+Backspace, or Delete on Windows, moves what is chosen to the Trash. A folder dragged onto the results is scanned.
func resultsView(cx *core.Scope, lang string, r *Results, summary func() app.SpaceSummary) core.Node {
	t := locales.In(lang)
	stores := store.Use(cx)
	navigator := nav.Use(cx)
	// The confirmation gives the focus back to the 移到废纸篓 button that opened it, through this Ref pointed at that button; a move from a menu or a key has none.
	opener := new(core.Ref)
	actions := EntryActions{
		OnOpen:   r.Open,
		OnReveal: r.Reveal,
		OnTrash: func(e app.SpaceEntry, ref *core.Ref) {
			*opener = *ref
			r.RequestTrash(e)
		},
		OnOpenParent: r.OpenParent,
		Menu: func(cx *core.Scope, e app.SpaceEntry) []desktop.MenuItem {
			*opener = core.Ref{}
			return r.Menu(cx, e)
		},
	}
	// The keys act on the results while no dialog holds the window (a binding stays live under a newer layer that does not bind the same key). Backspace and Cmd+↑ go up during a scan of the location too, as a click on the path does; back is left to the page then, which stops the scan.
	free := func() bool { return stores == nil || !stores.Block.Blocked() }
	up := func() {
		if free() {
			r.Up()
		}
	}
	cx.OnBackPress(func() bool { return free() && r.page.Scanning.GetUntracked() == nil && r.Up() })
	cx.OnKeyWith("backspace", core.KeyOptions{When: core.KeyNotEditing}, up)
	trashChosen := func() {
		if free() {
			*opener = core.Ref{}
			r.RequestTrash(r.Selected()...)
		}
	}
	// The application menu's items with these shortcuts take them once it has them; while such an item is disabled the keys still come here, which says why an entry cannot be moved.
	cx.OnKeyWith("mod+up", core.KeyOptions{YieldsToMenu: true}, up)
	cx.OnKeyWith("mod+backspace", core.KeyOptions{YieldsToMenu: true}, trashChosen)
	if core.Untracked(cx, cx.Env().OS) == core.OSWindows {
		cx.OnKeyWith("delete", core.KeyOptions{When: core.KeyNotEditing}, trashChosen)
	}

	mapSearch, largeSearch := new(core.Ref), new(core.Ref)
	run := func(fn func()) func() {
		return func() {
			if free() {
				fn()
			}
		}
	}
	cmds := commands(r.page)
	cmds.Find = func() {
		if r.Tab.GetUntracked() == TabLarge {
			largeSearch.Focus()
			return
		}
		mapSearch.Focus()
	}
	cmds.Open, cmds.Reveal, cmds.Up, cmds.Trash, cmds.SelectAll = run(r.OpenChosen), run(r.RevealChosen), up, trashChosen, run(r.SelectAll)
	cmds.Preview = run(func() { r.Preview(r.ChosenRows()...) })
	cmds.Copy = run(func() { r.Copy(r.ChosenRows()...) })
	cmds.Can = func(c nav.Command) bool { return free() && r.Can(c) }
	nav.UseCommands(cx, cmds)

	noticeErr := kit.ErrorLine{TestID: "space-notice-error", Text: func() string {
		if n := r.Notice.Get(); n.Kind == NoticeError {
			return n.Text.in(lang)
		}
		return ""
	}}
	revealErr := kit.ErrorLine{Text: func() string { return r.RevealErr.Get().in(lang) }, TestID: "space-reveal-error"}

	// A tab's panel fades in as it shows and takes the height the page leaves it.
	panel := core.Style{FlexGrow: 1, FlexShrink: core.NoShrink}
	mapPanel := core.Show{When: func() bool { return r.Tab.Get() == TabMap }, Then: func(cx *core.Scope) core.Node {
		return kit.Appear{Entrance: kit.EnterFade, Style: panel, Children: []core.Node{mapView(cx, lang, r, actions, mapSearch)}}
	}}
	largePanel := core.Show{When: func() bool { return r.Tab.Get() == TabLarge }, Then: func(cx *core.Scope) core.Node {
		settings := func() {
			if navigator != nil {
				navigator.GoSettings(nav.SettingsCleanup)
			}
		}
		return kit.Appear{Entrance: kit.EnterFade, Style: panel, Children: []core.Node{largeView(cx, lang, r, actions, summary, settings, largeSearch)}}
	}}

	move := t.MoveToTrash(format.In(lang).Trash())
	confirm := kit.ConfirmDialog{Open: func() bool { return r.Confirming.Get() != nil }, Title: move, ConfirmLabel: move,
		Busy: r.Trashing.Get, OnConfirm: r.ConfirmTrash, OnCancel: r.CancelTrash, ReturnFocus: opener, TestID: "trash-confirm",
		Message: core.Text{ContentFunc: func() string {
			entries := r.Confirming.Get()
			if len(entries) == 0 {
				return ""
			}
			return r.ConfirmMessage(lang, entries, time.Now())
		}}}

	// While the location is scanned again, the results that are about to change fade back.
	return dropToScan(cx, lang, r.page, r.Trashing.Get).On(cx, core.View{TestID: "space-results", Ref: r.View, Busy: func() bool { return r.Trashing.Get() || r.page.InPlace() },
		StyleFunc: func() core.Style {
			st := core.Style{FlexGrow: 1, FlexShrink: core.NoShrink, Gap: 14, Transition: core.Transition{Duration: 200 * time.Millisecond, Easing: core.Ease, Properties: core.TransitionOpacity}}
			if r.page.InPlace() {
				st.Opacity = core.Alpha(0.5)
			}
			return st
		},
		Children: []core.Node{
			core.Show{When: func() bool { return summary().Denied > 0 }, Then: func(cx *core.Scope) core.Node { return deniedBanner(cx, lang, summary, r.page.Rescan) }},
			noticeErr, revealErr, mapPanel, largePanel, confirm,
		}})
}

// searched is a list under the search field that filters it: the field, how many of the total entries the search leaves, and list, or the line that says it left none. A press that chooses a row takes the keyboard from the field (EntryList.OnSelect), or the keys that move the row to the Trash would edit the search.
func searched(cx *core.Scope, lang, label, testID string, query *core.Signal[string], ref *core.Ref, shown func() []app.SpaceEntry, total func() int, list core.Node) core.Node {
	searching := func() bool { return kit.SearchText(query.Get()) != "" }
	none := core.NewMemo(cx, func() bool { return searching() && len(shown()) == 0 })
	return core.Group{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, FlexShrink: core.NoShrink, Padding: core.Edges{Top: 10, Right: 14, Bottom: 6, Left: 14}},
			Children: []core.Node{
				kit.SearchField{Label: label, TestID: testID + "-search", Value: query.Get, OnChange: query.Set, Ref: ref},
				core.Show{When: searching, Then: func(cx *core.Scope) core.Node {
					return core.Text{TestID: testID + "-shown", LiveRegion: core.LiveRegionPolite, ContentFunc: func() string { return locales.In(lang).SearchShown(len(shown()), total()) },
						Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontFamily: kit.FontSans(), FontSize: kit.FontSmall, FontVariant: core.FontTabularNums, Color: kit.PaletteOf(cx).TextMuted}}
				}},
			}},
		core.Show{When: none.Get, Then: func(*core.Scope) core.Node { return kit.NoMatches{TestID: testID + "-no-matches"} },
			Else: func(*core.Scope) core.Node { return list }},
	}
}

// mapView is the 空间分布 tab: the path to the open folder, then the folder's treemap beside the list of its children, which its search field filters; the map always shows the whole folder.
func mapView(cx *core.Scope, lang string, r *Results, actions EntryActions, search *core.Ref) core.Node {
	t := locales.In(lang)
	listing := func() app.SpaceListing {
		if l := r.Listing.Get(); l != nil {
			return *l
		}
		return app.SpaceListing{}
	}
	has := func() bool { return r.Listing.Get() != nil }
	children := func() []app.SpaceEntry { return listing().Children }
	total := func() int64 { return listing().Entry.Size }
	folderName := func() string { return EntryLabel(lang, listing().Entry) }
	pal := kit.PaletteOf(cx)
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.NoShrink, Gap: 12}, Children: []core.Node{
		core.Show{When: has, Then: func(*core.Scope) core.Node { return breadcrumb(pal, lang, r, listing) }},
		core.Show{When: func() bool { return r.ListingErr.Get() != nil }, Then: func(*core.Scope) core.Node {
			return core.View{Role: core.RoleAlert, Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 12},
				Children: []core.Node{
					core.Text{ContentFunc: func() string { return r.ListingErr.Get().in(lang) }, TestID: "space-listing-error",
						Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5, Color: pal.Warning}},
					kit.Button{Text: t.Rescan(), Variant: kit.ButtonGhost, OnPress: r.page.Rescan},
				}}
		}},
		core.Show{When: func() bool { return has() && len(children()) == 0 }, Then: func(*core.Scope) core.Node {
			return core.Dynamic(func(*core.Scope) core.Node {
				if listing().Entry.Denied {
					return kit.EmptyState{Title: t.FolderDeniedTitle(), Description: t.FolderDenied(), Tone: kit.ToneCyan, TestID: "space-empty"}
				}
				return kit.EmptyState{Title: t.FolderEmpty(), Tone: kit.ToneCyan, TestID: "space-empty"}
			})
		}},
		core.Show{When: func() bool { return has() && len(children()) > 0 }, Then: func(cx *core.Scope) core.Node {
			// Opening another folder fades the map and the list in again.
			fade := kit.FadeOnChange(cx, func() int { return listing().Entry.ID })
			return core.View{Busy: r.Fetching.Get, TestID: "space-browser",
				StyleFunc: func() core.Style {
					// The map and the list share one row that takes the height the page leaves them, never less than 340 points; the list scrolls inside it. A height of 0 to grow from keeps the list's rows out of the height the page measures.
					return core.Style{Display: core.DisplayGrid, GridTemplateColumns: "minmax(0, 3fr) minmax(300px, 2fr)", GridTemplateRows: "minmax(0, 1fr)", Gap: 14,
						FlexGrow: 1, FlexShrink: core.NoShrink, FlexBasis: core.Pt(0), Height: core.Pt(0), MinHeight: core.Pt(340), Animated: fade}
				},
				Children: []core.Node{
					Treemap{Lang: lang, Entries: children, Total: total, Label: folderName, OnOpen: actions.OnOpen, OnPick: r.Highlight, Menu: actions.Menu},
					core.View{TestID: "space-list-box",
						Style: core.Style{MinWidth: core.Pt(0), MinHeight: core.Pt(0), CornerRadius: kit.RadiusCard, Background: pal.SurfaceCard, BorderWidth: 1, BorderColor: pal.BorderCard,
							Overflow: core.Hidden},
						Children: []core.Node{searched(cx, lang, t.SearchFolder(), "space-list", r.MapQuery, search, r.children.Get, func() int { return countEntries(children()) },
							EntryList{Lang: lang, Label: func() string { return t.ContentsOf(folderName()) }, Entries: r.children.Get, Detail: DetailShare,
								Total: total, Actions: actions, Selection: r.Cursor, OnSelect: search.Blur, Busy: r.Busy, Ref: r.List, TestID: "space-list"})}},
				}}
		}},
	}}
}

// breadcrumb is the path from the scanned location to the open folder, each folder above it a link, and the open folder's size.
func breadcrumb(pal kit.Palette, lang string, r *Results, listing func() app.SpaceListing) core.Node {
	sep := func() core.Node {
		return core.Text{Content: "›", Style: core.Style{Margin: core.Symmetric(0, 4), FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: pal.TextSection}}
	}
	crumbs := core.Dynamic(func(*core.Scope) core.Node {
		anc := listing().Ancestors
		var out core.Group
		for i, a := range anc {
			if i > 0 {
				out = append(out, sep())
			}
			if i == len(anc)-1 {
				out = append(out, core.Text{Content: EntryLabel(lang, a), TestID: "space-path-current",
					Style: core.Style{Padding: core.Symmetric(2, 4), FontFamily: kit.FontSans(), FontSize: kit.FontBody,
						FontWeight: kit.Semibold, Color: pal.Text}})
				continue
			}
			out = append(out, kit.Button{Text: EntryLabel(lang, a), Variant: kit.ButtonLink, Quiet: true, TestID: "crumb-" + strconv.Itoa(a.ID), OnPress: func() { r.Open(a) }})
		}
		return out
	})
	return core.View{Role: core.RoleNavigation, Label: locales.In(lang).Location(), TestID: "space-path",
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, MinHeight: core.Pt(28)},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 2, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
				Children: []core.Node{crumbs}},
			kit.Tabular(core.Text{ContentFunc: func() string { return format.Bytes(listing().Entry.Size) },
				Style: core.Style{AutoMargin: core.SideLeft, FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: pal.TextSecondary}}),
		}}
}

// largeView is the 大文件 tab: what it lists, with a link to 设置 where its size is set (settings), and the files, largest first, any number of them chosen to move together, under the search field that filters them.
func largeView(cx *core.Scope, lang string, r *Results, actions EntryActions, summary func() app.SpaceSummary, settings func(), search *core.Ref) core.Node {
	pal := kit.PaletteOf(cx)
	t := locales.In(lang)
	large := func() []app.SpaceEntry { return r.Large.Get() }
	note := core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: pal.TextMuted}
	// The note is one message whose link is a view of its own: it is written with a mark no name can hold in the link's place, and shown as what is before the mark, the link, and what is after it.
	const mark = "\x00"
	around := func() (before, after string) {
		sum := summary()
		before, after, _ = strings.Cut(t.LargeNote(format.Bytes(sum.LargeFileMin), engmsg.Named(lang, sum.Label, sum.Name), mark), mark)
		return before, after
	}
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.NoShrink, Gap: 12}, Children: []core.Node{
		core.View{TestID: "space-large-note", Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter}, Children: []core.Node{
			core.Text{ContentFunc: func() string {
				before, _ := around()
				return before
			}, Style: note},
			kit.Link{Inline: true, Text: func() string { return nav.Settings.TitleIn(lang) }, OnPress: settings, TestID: "space-large-settings"},
			core.Text{ContentFunc: func() string {
				_, after := around()
				return after
			}, Style: note},
		}},
		kit.ErrorLine{Text: func() string { return r.LargeErr.Get().in(lang) }, TestID: "space-large-error"},
		core.Show{When: func() bool { l := large(); return l != nil && len(l) == 0 }, Then: func(*core.Scope) core.Node {
			return kit.EmptyState{Title: t.LargeEmptyTitle(), Description: t.LargeEmpty(), Tone: kit.ToneCyan, TestID: "space-large-empty"}
		}},
		core.Show{When: func() bool { return len(large()) > 0 }, Then: func(cx *core.Scope) core.Node {
			// The list's card is as tall as its rows, up to the height the page leaves it (a height of 0 to grow from, as the map's row), where it scrolls.
			return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.NoShrink, FlexBasis: core.Pt(0), Height: core.Pt(0), MinHeight: core.Pt(340)},
				Children: []core.Node{core.View{Style: core.Style{MaxHeight: core.Pct(100), CornerRadius: kit.RadiusCard,
					Background: pal.SurfaceCard, BorderWidth: 1, BorderColor: pal.BorderCard, Overflow: core.Hidden},
					Children: []core.Node{searched(cx, lang, t.SearchLarge(), "space-large", r.LargeQuery, search, r.large.Get, func() int { return len(large()) },
						EntryList{Lang: lang, Label: t.TabLarge, Entries: r.large.Get, Detail: DetailLocation,
							Actions: actions, Selection: r.Chosen, Checks: true, OnSelect: func() { search.Blur(); r.dropLocked() }, Busy: r.Busy, TestID: "space-large"})}}}}
		}},
	}}
}

// deniedBanner says how many folders the scan could not read and, on macOS without Full Disk Access, offers 去授权 (the same guide as the 维护 page); once granted it offers 重新扫描.
func deniedBanner(cx *core.Scope, lang string, summary func() app.SpaceSummary, rescan func()) core.Node {
	pal := kit.PaletteOf(cx)
	t := locales.In(lang)
	perm := store.Use(cx).Permission
	// The state is read again whenever the banner shows, as the React page's query did.
	perm.Recheck()
	guided := core.NewSignal(cx, false)
	failed := core.NewSignal(cx, false)
	access := perm.FullDiskAccess
	granted := func() bool { return guided.Get() && access() == maintenance.PermissionGranted }
	sub := func() string {
		switch {
		case granted():
			return t.DeniedGranted()
		case access() == maintenance.PermissionDenied:
			return t.DeniedGrant()
		}
		return t.DeniedUncounted()
	}
	text := []core.Node{
		kit.TextFunc(func() string { return t.DeniedFolders(int(summary().Denied)) }, kit.FontCardTitle, kit.Semibold, pal.Text),
		kit.TextFunc(sub, kit.FontBody, kit.Regular, pal.TextSecondary),
		core.Show{When: func() bool { return len(summary().DeniedPaths) > 0 }, Then: func(*core.Scope) core.Node {
			return core.View{Tooltip: core.Dynamic(func(*core.Scope) core.Node { return kit.TooltipOf(pal, strings.Join(summary().DeniedPaths, "\n")) }), Children: []core.Node{
				core.Text{ContentFunc: func() string { return t.DeniedExample(format.TruncateMiddle(summary().DeniedPaths[0], 60)) }, MaxLines: 1,
					EllipsizeMode: core.EllipsizeTail, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontSmall, Color: pal.TextMuted}},
			}}
		}},
	}
	return core.View{TestID: "denied-banner",
		Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, RowGap: 12, ColumnGap: 16, Padding: core.Symmetric(14, 18),
			CornerRadius: kit.RadiusCard, Background: pal.SurfaceBanner, BorderWidth: 1, BorderColor: pal.BorderBanner},
		Children: []core.Node{
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(280), MinWidth: core.Pt(0), Gap: 2}, Children: text},
			core.Show{When: func() bool { return access() == maintenance.PermissionDenied && !granted() }, Then: func(*core.Scope) core.Node {
				return kit.Button{Variant: kit.ButtonAccent, TestID: "grant-full-disk-access", Disabled: perm.Guiding,
					TextFunc: func() string {
						if perm.Guiding() {
							return t.Granting()
						}
						return t.Grant()
					},
					OnPress: func() {
						failed.Set(false)
						perm.Guide(func(_ maintenance.PermissionState, err error) {
							failed.Set(err != nil)
							guided.Set(err == nil)
						})
					}}
			}},
			core.Show{When: granted, Then: func(*core.Scope) core.Node {
				return kit.Button{Text: t.Rescan(), Variant: kit.ButtonGhost, TestID: "denied-rescan", OnPress: rescan}
			}},
			kit.ErrorLine{Text: func() string {
				if failed.Get() {
					return t.SettingsFailed()
				}
				return ""
			}},
		}}
}
