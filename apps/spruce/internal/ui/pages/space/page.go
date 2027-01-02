// Package space is the 空间透视 page: pick a disk or a folder, watch the scan, then browse where the space went (a treemap and a list of the open folder, and the largest files) and move what is not needed to the Trash. Its controller lives with the app (Provide): a scan goes on while another page shows, and coming back shows the page as it was left, the running scan or the results at the folder and tab left open.
package space

import (
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/maintenance"
	enginespace "spruce/apps/spruce/internal/engine/space"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/space/locales"
	"spruce/apps/spruce/internal/ui/shared"
	sharedlocales "spruce/apps/spruce/internal/ui/shared/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// inLanguage is what build makes in the language the app shows, built again when that changes; the State and the Results it shows stay.
func inLanguage(build func(cx *core.Scope, lang string) core.Node) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		lang := i18n.Language(cx)
		return core.Func(func(cx *core.Scope) core.Node { return build(cx, lang) })
	})
}

// Page is the 空间透视 page. A link that asked it for a folder or a disk (Navigator.GoSpace) starts scanning that as it opens, one that asked for a view (Navigator.GoSpaceView) shows that; an undo of one of its moves scans its location again.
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
		s.Open(n.TakeSpaceView())
	}
	if stores := store.Use(cx); stores != nil {
		// As the page opens and after every undo: an undo of one of its moves may have come while another page showed.
		cx.Effect(func() {
			stores.Overview.LastUndo()
			cx.Untrack(func() { s.Undone(stores.Overview.Undid) })
		})
		cx.Effect(func() {
			if s.Scanning.Get() == nil {
				return
			}
			if known, ok := stores.Locations.Get(); ok {
				cx.Untrack(func() { s.name(known) })
			}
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
			return core.Func(func(cx *core.Scope) core.Node { return resultsPhase(cx, s, deps) })
		}
		return core.Group{}
	})

	// The bar is pinned under the results, so it stays in view whatever shows above it.
	footer := core.Dynamic(func(*core.Scope) core.Node {
		if phase.Get() != PhaseResults {
			return core.Group{}
		}
		return inLanguage(func(cx *core.Scope, lang string) core.Node { return chosenBar(cx, lang, s) })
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
	}, Header: kit.PageHeader{Route: nav.Space, SubtitleNode: scanLine(cx, s, phase.Get), Actions: []core.Node{actions}, Reread: reread(cx, s, phase.Get)}, Children: []core.Node{body}, Footer: footer}
}

// scanLine is what the header says under the title over the results: the location scanned, its size and when, or how far the scan that reads it again is. Without results it says nothing.
func scanLine(cx *core.Scope, s *State, phase func() Phase) core.Node {
	busy := core.NewMemo(cx, s.InPlace)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if phase() != PhaseResults {
			return nil
		}
		lang := i18n.Language(cx)
		t, pal := locales.In(lang), kit.PaletteOf(cx)
		line := func(text func() string) core.Node {
			return core.Text{ContentFunc: text, TestID: "space-scan-line", MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
				Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontFamily: kit.FontSans(), FontSize: kit.FontBody, FontVariant: core.FontTabularNums, Color: pal.TextSecondary}}
		}
		if busy.Get() {
			return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7}, Children: []core.Node{
				kit.Spinner{Size: 14, Label: t.Rescanning()},
				line(func() string {
					parts := []string{t.Rescanning()}
					if p := s.Progress.Get(); p != nil {
						parts = append(parts, format.Bytes(p.Bytes), s.Percent())
					}
					return strings.Join(parts, " · ")
				}),
			}}
		}
		return line(func() string {
			sum := s.summary()
			when := t.ScannedNow()
			if ago := format.In(lang).Relative(sum.ScannedAt, time.Now()); ago != "" {
				when = t.ScannedAgo(ago)
			}
			return strings.Join([]string{engmsg.Named(lang, sum.Label, sum.Name), format.Bytes(sum.Root.Size), when}, " · ")
		})
	})
}

// reread is the header's 重新扫描 over the results, and 停止 in its place while it runs.
func reread(cx *core.Scope, s *State, phase func() Phase) core.Node {
	busy := core.NewMemo(cx, s.InPlace)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		t := locales.In(i18n.Language(cx))
		switch {
		case phase() != PhaseResults:
			return nil
		case busy.Get():
			return kit.Button{Text: t.Stop(), Variant: kit.ButtonGhost, TestID: "space-stop", OnPress: s.Stop}
		}
		return kit.Reread{Text: t.Rescan(), TestID: "rescan", OnPress: s.Rescan}
	})
}

// commands are the page's commands in any phase; the results add theirs (resultsView).
func commands(s *State) nav.Commands {
	return nav.Commands{Refresh: s.Rescan, Busy: func() bool { return s.Current.Get() == nil || s.Scanning.Get() != nil }}
}

// scanningView takes the page's place while a scan of a new location runs: the ring, which fills against the disk's used space for a disk and spins for a folder (a walk cannot know its length in advance), the files and space counted so far, the folder being read and 停止 (Escape too).
func scanningView(cx *core.Scope, lang string, s *State) core.Node {
	var last string
	name := core.NewMemo(cx, func() string {
		if req := s.Scanning.Get(); req != nil {
			last = engmsg.Named(lang, req.Label, req.Name)
		}
		return last
	})
	return core.Dynamic(func(*core.Scope) core.Node {
		name := name.Get()
		return core.Func(func(cx *core.Scope) core.Node { return scanningOf(cx, lang, s, name) })
	})
}

// scanningOf is scanningView of the location called name.
func scanningOf(cx *core.Scope, lang string, s *State, name string) core.Node {
	t := locales.In(lang)
	pal := kit.PaletteOf(cx)
	title := t.Analyzing(name)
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

// resultsPhase is the page after a scan: why a scan failed, if one did, and the scan's results. One controller shows the location's results while the page does; a newer scan of the location moves it onto that scan where it was (Results.Rescanned), and while that scan runs the results stay.
func resultsPhase(cx *core.Scope, s *State, deps Deps) core.Node {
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
				r := NewResults(cx, s, core.Untracked(cx, summary), deps.Files, moves, newAsk(cx, deps.Ask, stores.Settings, s.answers))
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

// chosenBar rises under the results while rows of 大文件 are chosen: how many, 移到废纸篓 for all of them in one move, and their size.
func chosenBar(cx *core.Scope, lang string, s *State) core.Node {
	t := locales.In(lang)
	chosen := func() []app.SpaceEntry {
		if r := s.results.Get(); r != nil && r.Tab.Get() == TabLarge {
			return r.ChosenEntries()
		}
		return nil
	}
	busy := func() bool { r := s.results.Get(); return r != nil && r.Busy() }
	return core.Show{When: func() bool { return len(chosen()) > 0 }, Then: func(cx *core.Scope) core.Node {
		// The bar takes its height from the list, which keeps the row just chosen in view.
		core.Untracked(cx, s.results.Get).revealChosen()
		return kit.Appear{Entrance: kit.EnterRise, Children: []core.Node{kit.ActionBar{
			Start: func() kit.Stat { return kit.Stat{Label: t.Selected(), Value: t.SelectedItems(len(chosen()))} },
			End: func() kit.Stat {
				var size int64
				for _, e := range chosen() {
					size += e.Size
				}
				return kit.Stat{Label: t.Total(), Value: format.Bytes(size)}
			},
			Button: kit.ActionButton{Label: t.MoveToTrash(format.In(lang).Trash()), TestID: "trash-chosen", Disabled: busy,
				OnPress: func() { core.Untracked(cx, s.results.Get).RequestTrash(core.Untracked(cx, chosen)...) }},
		}}}
	}}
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
		OnAsk:        r.AskAbout,
		Asks:         r.Ask.Installed,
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
	cmds.Ask = run(r.AskChosen)
	cmds.Copy = run(func() { r.Copy(r.ChosenRows()...) })
	cmds.Can = func(c nav.Command) bool { return free() && r.Can(c) }
	nav.UseCommands(cx, cmds)

	noticeErr := kit.ErrorLine{TestID: "space-notice-error", Text: func() string {
		if n := r.Notice.Get(); n.Kind == NoticeError {
			return n.Text.in(lang)
		}
		return ""
	}}
	revealFailed := func() string { return r.RevealErr.Get().in(lang) }
	revealErr := kit.ErrorLine{Text: func() string {
		// 这是什么？ shows its own.
		if r.Ask.Entry.Get() != nil {
			return ""
		}
		return revealFailed()
	}, TestID: "space-reveal-error"}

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

	ask := askDialog(cx, lang, r.Ask, askActions{
		Reveal:    r.Reveal,
		RevealErr: revealFailed,
		CanTrash:  func(e app.SpaceEntry) bool { return e.Locked.IsZero() && e.Path != r.folder() },
		Busy:      r.Busy,
		Close:     r.CloseAsk,
		Trash: func(e app.SpaceEntry) {
			*opener = core.Ref{}
			r.RequestTrash(e)
		},
	})

	return dropToScan(cx, lang, r.page, r.Trashing.Get).On(cx, core.View{TestID: "space-results", Ref: r.View, Busy: func() bool { return r.Trashing.Get() || r.page.InPlace() },
		Style: core.Style{FlexGrow: 1, FlexShrink: core.NoShrink, Gap: 14},
		Children: []core.Node{
			core.Show{When: func() bool { return summary().Denied > 0 }, Then: func(cx *core.Scope) core.Node { return deniedBanner(cx, lang, summary, r.page.Rescan) }},
			noticeErr, revealErr, mapPanel, largePanel, confirm, ask,
		}})
}

// search is the field that filters a list and, while it does, how many of the total entries it leaves. A press that chooses a row takes the keyboard from the field (EntryList.OnSelect), or the keys that move the row to the Trash would edit the search.
func search(cx *core.Scope, lang, label, testID string, query *core.Signal[string], ref *core.Ref, shown func() []app.SpaceEntry, total func() int) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinWidth: core.Pt(0)},
		Children: []core.Node{
			kit.SearchField{Label: label, TestID: testID + "-search", Value: query.Get, OnChange: query.Set, Ref: ref},
			core.Show{When: func() bool { return kit.SearchText(query.Get()) != "" }, Then: func(cx *core.Scope) core.Node {
				return core.Text{TestID: testID + "-shown", LiveRegion: core.LiveRegionPolite, ContentFunc: func() string { return locales.In(lang).SearchShown(len(shown()), total()) },
					Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontFamily: kit.FontSans(), FontSize: kit.FontSmall, FontVariant: core.FontTabularNums, Color: kit.PaletteOf(cx).TextMuted}}
			}},
		}}
}

// found is list, or the line that says the search query left nothing of it.
func found(cx *core.Scope, testID string, query *core.Signal[string], shown func() []app.SpaceEntry, list core.Node) core.Node {
	none := core.NewMemo(cx, func() bool { return kit.SearchText(query.Get()) != "" && len(shown()) == 0 })
	return core.Show{When: none.Get, Then: func(*core.Scope) core.Node { return kit.NoMatches{TestID: testID + "-no-matches"} },
		Else: func(*core.Scope) core.Node { return list }}
}

// mapColumns are the map's and the list's shares of the row; the path and the search stand over them in the same columns.
const mapColumns = "minmax(0, 3fr) minmax(300px, 2fr)"

// mapView is the 空间分布 tab: the path to the open folder and the search over it, then the folder's treemap beside the list of its children, which the search filters; the map always shows the whole folder.
func mapView(cx *core.Scope, lang string, r *Results, actions EntryActions, searchRef *core.Ref) core.Node {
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
		core.Show{When: has, Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Display: core.DisplayGrid, GridTemplateColumns: mapColumns, Gap: 14, AlignItems: core.AlignCenter, FlexShrink: core.NoShrink}, Children: []core.Node{
				breadcrumb(cx, lang, r, listing),
				core.Show{When: func() bool { return len(children()) > 0 }, Then: func(cx *core.Scope) core.Node {
					return search(cx, lang, t.SearchFolder(), "space-list", r.MapQuery, searchRef, r.children.Get, func() int { return countEntries(children()) })
				}},
			}}
		}},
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
			link := newMapLink(cx, children)
			return core.View{Busy: r.Fetching.Get, TestID: "space-browser",
				StyleFunc: func() core.Style {
					// The map and the list share one row that takes the height the page leaves them, never less than 340 points; the list scrolls inside it. A height of 0 to grow from keeps the list's rows out of the height the page measures.
					return core.Style{Display: core.DisplayGrid, GridTemplateColumns: mapColumns, GridTemplateRows: "minmax(0, 1fr)", Gap: 14,
						FlexGrow: 1, FlexShrink: core.NoShrink, FlexBasis: core.Pt(0), Height: core.Pt(0), MinHeight: core.Pt(340), Animated: fade}
				},
				Children: []core.Node{
					Treemap{Lang: lang, Link: link, Total: total, Label: folderName, Hue: r.Hue, Selection: r.Cursor, OnOpen: actions.OnOpen, OnPick: r.Highlight, Menu: actions.Menu},
					core.View{TestID: "space-list-box",
						Style: core.Style{MinWidth: core.Pt(0), MinHeight: core.Pt(0), CornerRadius: kit.RadiusCard, Background: pal.SurfaceCard, BorderWidth: 1, BorderColor: pal.BorderCard,
							Overflow: core.Hidden},
						Children: []core.Node{found(cx, "space-list", r.MapQuery, r.children.Get,
							EntryList{Lang: lang, Label: func() string { return t.ContentsOf(folderName()) }, Entries: r.children.Get, Detail: DetailShare,
								Total: total, Hue: r.Hue, Link: link, Actions: actions, Selection: r.Cursor, OnSelect: searchRef.Blur, Busy: r.Busy, Ref: r.List, TestID: "space-list"})}},
				}}
		}},
	}}
}

// largeView is the 大文件 tab: the files, any number of them chosen to move together, under the search that filters them, their order and the size they start at, a link to 设置 where it is set (settings).
func largeView(cx *core.Scope, lang string, r *Results, actions EntryActions, summary func() app.SpaceSummary, settings func(), searchRef *core.Ref) core.Node {
	pal := kit.PaletteOf(cx)
	t := locales.In(lang)
	locs := store.Use(cx).Locations
	home := func() (path, name string) {
		v, _ := locs.Get()
		h := homeOf(v)
		return h.Path, engmsg.Named(lang, h.Label, h.Name)
	}
	large := func() []app.SpaceEntry { return r.Large.Get() }
	from := core.NewMemo(cx, func() string { return format.Bytes(summary().LargeFileMin) })
	least := core.Dynamic(func(*core.Scope) core.Node {
		text := t.LargeFrom(from.Get())
		return kit.Button{Text: text, Label: t.LargeFromChange(text), Tooltip: t.LargeChange(), Variant: kit.ButtonLink, OnPress: settings, TestID: "space-large-settings"}
	})
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.NoShrink, Gap: 12}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, FlexShrink: core.NoShrink}, Children: []core.Node{
			core.Show{When: func() bool { return len(large()) > 0 }, Then: func(cx *core.Scope) core.Node {
				return core.Group{
					core.View{Style: core.Style{Direction: core.Row, FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(180), MinWidth: core.Pt(120), MaxWidth: core.Pt(400)}, Children: []core.Node{
						search(cx, lang, t.SearchLarge(), "space-large", r.LargeQuery, searchRef, r.large.Get, func() int { return len(large()) })}},
					kit.Segmented[LargeOrder]{Label: t.LargeOrder(), Value: r.LargeOrder.Get, OnChange: r.LargeOrder.Set, Options: []kit.Option[LargeOrder]{
						{Value: LargeBySize, Label: t.LargeBySize(), TestID: "space-large-by-size"}, {Value: LargeByAge, Label: t.LargeByAge(), TestID: "space-large-by-age"}}},
				}
			}},
			core.View{Style: core.Style{FlexGrow: 1}},
			core.Show{When: func() bool { return len(large()) >= largeMax }, Then: func(*core.Scope) core.Node {
				note := kit.Text(t.LargeMost(largeMax), kit.FontSmall, kit.Regular, pal.TextMuted)
				note.TestID, note.MaxLines, note.EllipsizeMode = "space-large-most", 1, core.EllipsizeTail
				note.Style.FlexShrink, note.Style.MinWidth = core.Shrink(1), core.Pt(0)
				return note
			}},
			core.View{Style: core.Style{FlexShrink: core.NoShrink, Margin: core.Edges{Right: -4}}, Children: []core.Node{least}},
		}},
		kit.ErrorLine{Text: func() string { return r.LargeErr.Get().in(lang) }, TestID: "space-large-error"},
		core.Show{When: func() bool { l := large(); return l != nil && len(l) == 0 }, Then: func(*core.Scope) core.Node {
			return core.Dynamic(func(*core.Scope) core.Node {
				return kit.EmptyState{Title: t.LargeEmpty(from.Get()), Tone: kit.ToneCyan, TestID: "space-large-empty"}
			})
		}},
		core.Show{When: func() bool { return len(large()) > 0 }, Then: func(cx *core.Scope) core.Node {
			// The list's card is as tall as its rows, up to the height the page leaves it (a height of 0 to grow from, as the map's row), where it scrolls.
			return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.NoShrink, FlexBasis: core.Pt(0), Height: core.Pt(0), MinHeight: core.Pt(340)},
				Children: []core.Node{core.View{Style: core.Style{MaxHeight: core.Pct(100), CornerRadius: kit.RadiusCard,
					Background: pal.SurfaceCard, BorderWidth: 1, BorderColor: pal.BorderCard, Overflow: core.Hidden},
					Children: []core.Node{found(cx, "space-large", r.LargeQuery, r.large.Get,
						EntryList{Lang: lang, Label: t.TabLarge, Entries: r.large.Get, Detail: DetailLocation, Home: home, Ref: r.LargeList,
							Actions: actions, Selection: r.Chosen, Checks: true, OnSelect: func() { searchRef.Blur(); r.dropLocked() }, Busy: r.Busy, TestID: "space-large"})}}}}
		}},
	}}
}

// largeMax is how many large files a scan lists at most.
const largeMax = enginespace.DefaultMaxLargeFiles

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
		case perm.NeedsRestart():
			return sharedlocales.For(cx).PermissionNeedsRestart()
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
				return shared.GrantButton{Variant: kit.ButtonAccent, TestID: "grant-full-disk-access", Failed: failed,
					OnGuided: func(maintenance.PermissionState) { guided.Set(true) }}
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
