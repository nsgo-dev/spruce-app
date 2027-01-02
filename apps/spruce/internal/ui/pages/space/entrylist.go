package space

import (
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/space/locales"
)

// askWidth is the least width of a row with the 这是什么？ button; narrower ones have it in their menu alone.
const askWidth = 380

// rowHeight is a row's height, for the list's estimate.
const rowHeight = 52

// listPadding is over the first row and under the last.
const listPadding = 4

// Detail is what a row says under an entry's name.
type Detail uint8

// The details: each entry's share of the folder with a bar (a folder's children), or the folder holding it and its age (large files).
const (
	DetailShare Detail = iota
	DetailLocation
)

// EntryActions are what a row does; the page decides how (opening a folder, confirming a move). OnTrash receives the row's 移到废纸篓 button, to take the focus back to, nil from the row's menu. OnOpenParent opens the folder holding a large file on the 空间分布 tab. Menu gives a row's context menu, made as it opens.
type EntryActions struct {
	OnOpen       func(app.SpaceEntry)
	OnReveal     func(app.SpaceEntry)
	OnTrash      func(e app.SpaceEntry, opener *core.Ref)
	OnOpenParent func(app.SpaceEntry)
	// OnAsk opens 这是什么？, whose button the rows with the room for it have while Asks, for entries that can be moved.
	OnAsk func(app.SpaceEntry)
	Asks  func() bool
	Menu  func(cx *core.Scope, e app.SpaceEntry) []desktop.MenuItem
}

// EntryList lists entries largest first, each with what it holds and its actions: 打开 for folders, 这是什么？ where a tool can say, 在访达中显示 (资源管理器) and 移到废纸篓 (回收站). An entry the page may not move keeps its button, which then says why. It is one keyboard list (base.List) that builds only the rows near the view: the arrows, Home, End and typeahead move through Selection, Return opens a folder, and the rows' buttons take no Tab stop of their own. With Checks (大文件) Selection holds any number of rows and every row that can be moved shows a checkbox for it.
type EntryList struct {
	// Lang is the language of its texts.
	Lang    string
	Label   func() string
	Entries func() []app.SpaceEntry
	Detail  Detail
	// Total is the folder's size, for the shares.
	Total func() int64
	// Hue is an entry's colour in the map, which its tile and its share bar repeat, and Link what the map beside the list shares with it; nil without a map (大文件).
	Hue func(app.SpaceEntry) Hue
	// Home is the user's home folder, written ~ in where a large file is, and what the page calls it; nil or "" while it is not known.
	Home      func() (path, name string)
	Link      *mapLink
	Actions   EntryActions
	Selection *base.Selection
	Checks    bool
	// OnSelect runs after the user changed which rows Selection holds.
	OnSelect func()
	// Busy draws the rows' buttons as unavailable while nothing can be moved to the Trash (Results.Busy).
	Busy func() bool
	// Ref is the list's, for its position and ScrollToIndex.
	Ref    *core.Ref
	TestID string
}

// Render implements core.Node.
func (l EntryList) Render(cx *core.Scope) core.Node {
	pal := kit.PaletteOf(cx)
	at := func(i int) app.SpaceEntry {
		if es := l.Entries(); i >= 0 && i < len(es) {
			return es[i]
		}
		return app.SpaceEntry{}
	}
	return core.View{Role: core.RoleGroup, LabelFunc: l.Label, TestID: l.TestID, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)},
		Children: []core.Node{base.List{
			Count:     func() int { return len(l.Entries()) },
			Key:       func(i int) any { return entryKey(at(i)) },
			Selection: l.Selection,
			OnSelectionChange: func(*base.Selection) {
				if l.OnSelect != nil {
					l.OnSelect()
				}
			},
			RowLabel: func(i int) string { return EntryLabel(l.Lang, at(i)) },
			OnActivate: func(i int) {
				if e := at(i); e.Kind == app.SpaceDir {
					l.Actions.OnOpen(e)
				}
			},
			Row: func(cx *core.Scope, row core.ListRow) core.Node {
				return entryRow(cx, func() app.SpaceEntry { return at(row.Index()) }, l)
			},
			EstimatedSize: rowHeight, Ref: l.Ref,
			Style:     core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)},
			ListStyle: core.Style{Padding: core.Symmetric(listPadding, 0)},
			ItemStyle: core.Style{Cursor: core.CursorDefault, Hover: &core.Style{Background: pal.SurfaceRowHover}, AriaSelected: &core.Style{Background: pal.RowSelected}},
		}}}
}

// entryRow is the row of entry: its glyph (or checkbox), its name (a link for a folder), the detail line, the share bar, the size and the actions. A list cell shows one row after another as it scrolls, so the row follows entry, its kind included.
func entryRow(cx *core.Scope, entry func() app.SpaceEntry, l EntryList) core.Node {
	kind := core.NewMemo(cx, func() app.SpaceKind { return entry().Kind })
	return core.Dynamic(func(*core.Scope) core.Node {
		k := kind.Get()
		return core.Func(func(cx *core.Scope) core.Node { return entryRowOf(cx, k, entry, l) })
	})
}

// entryRowOf is entryRow for an entry of kind.
func entryRowOf(cx *core.Scope, kind app.SpaceKind, entry func() app.SpaceEntry, l EntryList) core.Node {
	t := locales.In(l.Lang)
	name := func() string { return EntryLabel(l.Lang, entry()) }
	share := func() float64 {
		if l.Total == nil {
			return 0
		}
		return ShareOf(entry().Size, l.Total())
	}
	// textWidth is the width of the column of the name and what is under it, 0 before the first layout.
	textWidth := core.NewSignal(cx, core.Points(0))
	rowWidth := core.NewSignal(cx, core.Points(0))
	sub := func() string {
		e := entry()
		switch {
		case l.Detail == DetailLocation:
			parent := format.ParentPath(e.Path)
			if l.Home == nil {
				return parent
			}
			home, name := l.Home()
			if parent == home && name != "" {
				return name
			}
			return format.Tilde(parent, home)
		case e.Kind == app.SpaceDir && e.Denied:
			return t.NoAccess()
		case e.Kind == app.SpaceDir:
			// Where the row has no room for the count it goes, rather than being cut.
			whole := FormatShare(share()) + " · " + FileCount(l.Lang, e.Files)
			if w := textWidth.Get(); w == 0 || cx.MeasureText(whole, core.Font{Family: kit.FontSans(), Size: kit.FontSmall}).Width <= float32(w)-2 {
				return whole
			}
		}
		return FormatShare(share())
	}
	group := kind == app.SpaceOther || kind == app.SpaceFiles

	pal := kit.PaletteOf(cx)
	glyph, iconColor := "group", pal.TextSecondary
	switch kind {
	case app.SpaceDir:
		glyph, iconColor = "folder", pal.DirIcon
	case app.SpaceFile:
		glyph = "file"
	}
	// hue is the colour of the entry's own cell; one the map folds away, or draws in the plain look of high contrast, has none.
	hue := func() (Hue, bool) {
		if l.Hue == nil || group || pal.HighContrast || l.Link.folded.Get()[entryKey(entry())] {
			return 0, false
		}
		return l.Hue(entry()), true
	}
	icon := core.View{AccessibilityElementsHidden: func() bool { return true },
		StyleFunc: func() core.Style {
			st := core.Style{Width: core.Pt(28), Height: core.Pt(28), FlexShrink: core.NoShrink, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
				CornerRadius: kit.RadiusNavIcon, Background: pal.RowIconBg, Color: iconColor}
			if h, ok := hue(); ok {
				tone := h.tone()
				st.Background, st.Color = core.RGBA(tone[1], 0.12), core.RGB(tone[1])
				if pal.Dark {
					st.Background, st.Color = core.RGBA(tone[0], 0.22), core.RGB(tone[0])
				}
			} else if l.Hue != nil {
				st.Color = pal.TextSecondary
			}
			return st
		},
		Children: []core.Node{kit.Glyph{Name: glyph, Size: 16, Color: core.CurrentColor}}}

	textStyle := core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: pal.Text}
	var title core.Node = core.Text{ContentFunc: name, MaxLines: 1, EllipsizeMode: core.EllipsizeTail, Style: textStyle}
	if kind == app.SpaceDir {
		title = core.View{Role: core.RoleButton, LabelFunc: name, NoFocus: true, OnPress: func(core.PressEvent) { l.Actions.OnOpen(entry()) },
			Style: core.Style{AlignSelf: core.AlignStart, MaxWidth: core.Pct(100), Cursor: core.CursorPointer, Color: pal.Text,
				Hover: &core.Style{Color: pal.TextLinkHover}},
			Children: []core.Node{core.Text{ContentFunc: name, MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
				Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody}}}}
	}
	detail := core.Node(core.Text{ContentFunc: sub, MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
		Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontSmall, FontVariant: core.FontTabularNums, Color: pal.TextMuted}})
	if l.Detail == DetailLocation && l.Actions.OnOpenParent != nil {
		// A large file's folder opens on the 空间分布 tab.
		detail = core.View{Role: core.RoleLink, LabelFunc: func() string { return t.OpenFolderInMap(format.ParentPath(entry().Path)) }, NoFocus: true,
			OnPress: func(core.PressEvent) { l.Actions.OnOpenParent(entry()) },
			Style: core.Style{AlignSelf: core.AlignStart, MaxWidth: core.Pct(100), Cursor: core.CursorPointer, Color: pal.TextMuted,
				Hover: &core.Style{Color: pal.TextLinkHover}},
			Children: []core.Node{core.Text{ContentFunc: sub, MaxLines: 1, EllipsizeMode: core.EllipsizeMiddle,
				Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontSmall, FontVariant: core.FontTabularNums}}}}
	}
	text := []core.Node{title, detail}
	if l.Detail == DetailShare {
		text = append(text, core.View{AccessibilityElementsHidden: func() bool { return true },
			Style: core.Style{Height: core.Pt(4), CornerRadius: kit.RadiusPill, Background: pal.ProgressTrack, Overflow: core.Hidden, Direction: core.Row},
			Children: []core.Node{core.View{StyleFunc: func() core.Style {
				st := core.Style{Width: core.Pct(float32(share() * 100)), Height: core.Pct(100), CornerRadius: kit.RadiusPill, Background: pal.TextMuted}
				if h, ok := hue(); ok {
					st.Background, st.Gradients = 0, []core.Gradient{h.gradient(90, false)}
				}
				return st
			}}}})
	}

	// 移到废纸篓 stands apart, so aiming at another button does not hit it. The column is as wide in every row, so the sizes line up.
	asks := core.NewMemo(cx, func() bool { return l.Actions.Asks != nil && rowWidth.Get() >= askWidth && l.Actions.Asks() })
	actions := core.View{StyleFunc: func() core.Style {
		st := core.Style{Width: core.Pt(70), FlexShrink: core.NoShrink, Direction: core.Row, JustifyContent: core.JustifyEnd, Gap: 10}
		if asks.Get() {
			st.Width = core.Pt(104)
		}
		return st
	}}
	if !group {
		trashRef := new(core.Ref)
		names := format.In(l.Lang)
		busy := func() bool { return l.Busy != nil && l.Busy() }
		actions.Children = []core.Node{
			core.View{Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
				core.Show{When: func() bool { return asks.Get() && entry().Locked.IsZero() }, Then: func(*core.Scope) core.Node {
					return rowButton{Glyph: "question", Ref: new(core.Ref), TestID: "ask-entry", Label: func() string { return t.WhatIsItem(name()) }, Tip: t.WhatIsThis, OnPress: func() { l.Actions.OnAsk(entry()) }}
				}},
				rowButton{Glyph: "reveal", Ref: new(core.Ref),
					Label:   func() string { return t.ShowItemIn(name(), names.FileManager()) },
					Tip:     func() string { return t.ShowIn(names.FileManager()) },
					OnPress: func() { l.Actions.OnReveal(entry()) }},
			}},
			rowButton{Glyph: "trash", Ref: trashRef,
				Label: func() string { return t.MoveItemToTrash(name(), names.Trash()) },
				Tip: func() string {
					if r := engmsg.For(cx, entry().Locked); r != "" {
						return r
					}
					return t.MoveToTrash(names.Trash())
				},
				Dimmed:  func() bool { return !entry().Locked.IsZero() || busy() },
				OnPress: func() { l.Actions.OnTrash(entry(), trashRef) }},
		}
	}

	lead := core.Node(icon)
	if l.Checks && !group {
		lead = core.Show{When: func() bool { return entry().Locked.IsZero() }, Then: func(*core.Scope) core.Node {
			return rowCheck(pal, entry, func() string { return t.SelectItem(name()) }, l.Selection)
		},
			Else: func(*core.Scope) core.Node { return icon }}
	}

	var menu func(core.ContextMenuEvent)
	if l.Actions.Menu != nil && !group {
		menu = kit.RowMenu(cx, func() []desktop.MenuItem { return l.Actions.Menu(cx, entry()) })
	}
	var changed core.Node
	if l.Detail == DetailLocation {
		changed = core.Text{ContentFunc: func() string { return format.In(l.Lang).Relative(entry().ModTime, time.Now()) }, MaxLines: 1,
			Style: core.Style{FlexShrink: core.NoShrink, MinWidth: core.Pt(76), TextAlign: core.TextAlignRight, FontFamily: kit.FontSans(), FontSize: kit.FontSmall,
				FontVariant: core.FontTabularNums, Color: pal.TextMuted}}
	}
	row := core.View{OnContextMenu: menu, OnLayout: func(b core.Bounds) { rowWidth.Set(b.Size.Width) }, Tooltip: core.Dynamic(func(*core.Scope) core.Node {
		if p := entry().Path; p != "" {
			return kit.TooltipOf(pal, p)
		}
		// A folded group has no path: its name shows whole where the row cuts it, and only there.
		if whole, width := name(), textWidth.Get(); width > 0 && cx.MeasureText(whole, core.Font{Family: textStyle.FontFamily, Size: textStyle.FontSize}).Width > float32(width) {
			return kit.TooltipOf(pal, whole)
		}
		return nil
	}),
		StyleFunc: func() core.Style {
			st := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, MinHeight: core.Pt(rowHeight), Padding: core.Edges{Top: 6, Right: 10, Bottom: 6, Left: 14}}
			// The row whose cell the pointer is on looks as if it were on the row.
			if l.Link != nil && l.Link.onCell.Get() == entryKey(entry()) {
				st.Background = pal.SurfaceRowHover
			}
			return st
		},
		Children: []core.Node{
			lead,
			core.View{OnLayout: func(b core.Bounds) { textWidth.Set(b.Size.Width) }, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 3}, Children: text},
			changed,
			core.Text{ContentFunc: func() string { return format.Bytes(entry().Size) },
				Style: core.Style{FlexShrink: core.NoShrink, MinWidth: core.Pt(64), TextAlign: core.TextAlignRight, FontFamily: kit.FontSans(), FontSize: kit.FontBody,
					FontVariant: core.FontTabularNums, Color: pal.Text}},
			actions,
		}}
	if l.Link != nil {
		// under is the key the pointer marked as it came onto the row.
		under := ""
		leave := func() { pointerLeft(l.Link.onRow, under) }
		row.OnMouseEnter = func(core.MouseEvent) {
			under = entryKey(entry())
			l.Link.onRow.Set(under)
		}
		row.OnMouseLeave = func(core.MouseEvent) { leave() }
		cx.Cleanup(leave)
	}
	return row
}

// rowCheck is a 28-point checkbox in a row's glyph place, called label, chosen with the row in sel: pressing it adds the row to the rows chosen or takes it out, where pressing the row chooses it alone. The list holds the keyboard, so it takes no Tab stop.
func rowCheck(pal kit.Palette, entry func() app.SpaceEntry, label func() string, sel *base.Selection) core.Node {
	checked := func() bool { return sel.Has(entryKey(entry())) }
	return core.View{Role: core.RoleCheckbox, LabelFunc: label, NoFocus: true, Checked: checked,
		OnPress: func(core.PressEvent) { sel.Toggle(entryKey(entry())) },
		Style:   core.Style{Width: core.Pt(28), Height: core.Pt(28), FlexShrink: core.NoShrink, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Cursor: core.CursorPointer},
		Children: []core.Node{core.View{
			StyleFunc: func() core.Style {
				st := core.Style{Width: core.Pt(20), Height: core.Pt(20), CornerRadius: kit.RadiusCheckbox, BorderWidth: 1.5, BorderColor: pal.CheckboxOff,
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}
				if checked() {
					st.Background, st.BorderColor = pal.CheckboxOn, pal.CheckboxOn
				}
				return st
			},
			Children: []core.Node{core.Show{When: checked, Then: func(*core.Scope) core.Node {
				return kit.Glyph{Name: "check", Size: 12, StrokeWidth: 3.4, Color: pal.CheckboxMark}
			}}}}}}
}

// rowButton is a row's 30-point round icon button (.icon-button). Dimmed draws it as unavailable while it still answers, so pressing it can say why (aria-disabled). The list holds the keyboard, so it takes no Tab stop.
type rowButton struct {
	Glyph   string
	Label   func() string
	Tip     func() string
	Dimmed  func() bool
	OnPress func()
	Ref     *core.Ref
	TestID  string
}

// Render implements core.Node.
func (b rowButton) Render(cx *core.Scope) core.Node {
	pal := kit.PaletteOf(cx)
	return core.View{Role: core.RoleButton, LabelFunc: b.Label, Ref: b.Ref, TestID: b.TestID, NoFocus: true,
		Tooltip: core.Dynamic(func(*core.Scope) core.Node { return kit.TooltipOf(pal, b.Tip()) }),
		StyleFunc: func() core.Style {
			st := core.Style{Width: core.Pt(30), Height: core.Pt(30), FlexShrink: core.NoShrink, CornerRadius: 15, AlignItems: core.AlignCenter,
				JustifyContent: core.JustifyCenter, Color: pal.TextSecondary, Cursor: core.CursorPointer,
				Hover: &core.Style{Background: pal.SurfaceButtonGhost, Color: pal.Text}}
			if b.Dimmed != nil && b.Dimmed() {
				st.Opacity = core.Alpha(0.45)
			}
			return st
		},
		OnPress:  func(core.PressEvent) { b.OnPress() },
		Children: []core.Node{kit.Glyph{Name: b.Glyph, Size: 16, Color: core.CurrentColor}}}
}
