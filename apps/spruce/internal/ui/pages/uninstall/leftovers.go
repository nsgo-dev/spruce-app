package uninstall

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/uninstall/locales"
)

// LeftoverList lists what an app left behind under a row that checks or unchecks them all and says how many are checked and their size, each with its checkbox, kind, path, size and a button that shows it in Finder or Explorer. A press anywhere on a row checks or unchecks it; a secondary click opens its menu: 在访达中显示, 勾选, 拷贝路径.
type LeftoverList struct {
	// Lang is the language of its texts.
	Lang string
	// Home is written as ~ in the paths; "" keeps them whole.
	Home      string
	Leftovers func() []app.UninstallLeftover
	Checked   func() map[string]bool
	OnToggle  func(id string, on bool)
	// OnSet replaces the checked set (all of them, none).
	OnSet    func(map[string]bool)
	OnReveal func(path string)
	Disabled func() bool
	Windows  bool
}

// Render implements core.Node.
func (l LeftoverList) Render(cx *core.Scope) core.Node {
	pal := kit.PaletteOf(cx)
	t := locales.In(l.Lang)
	count := func() (int, int64) { return CheckedTotals(l.Leftovers(), l.Checked()) }
	every := func() bool { n, _ := count(); return n > 0 && n == len(l.Leftovers()) }
	some := func() bool { n, _ := count(); return n > 0 && n < len(l.Leftovers()) }
	set := func(on bool) {
		if on {
			l.OnSet(all(l.Leftovers()))
		} else {
			l.OnSet(map[string]bool{})
		}
	}
	// Its checkbox and figures stand in the columns of the rows under it.
	head := core.View{NoFocus: true, OnPress: func(core.PressEvent) {
		if l.Disabled == nil || !l.Disabled() {
			set(!core.Untracked(cx, every))
		}
	}, TestID: "leftovers-head",
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, MinHeight: core.Pt(40), Padding: core.Edges{Right: 14, Left: 14}, Cursor: core.CursorPointer,
			Borders: core.Edges{Bottom: 1}, BorderColor: pal.BorderSubtle},
		Children: []core.Node{
			kit.Checkbox{Label: t.SelectAll(), TestID: "leftovers-all", Disabled: l.Disabled, Checked: every, Indeterminate: some, OnChange: set},
			core.Text{Content: t.RelatedFiles(), Role: core.RoleHeader, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontFamily: kit.FontSans(), FontSize: kit.FontBody, FontWeight: kit.Semibold, Color: pal.Text}},
			kit.Tabular(core.Text{ContentFunc: func() string {
				n, size := count()
				return t.LeftoverTotals(n, len(l.Leftovers()), format.BytesIn(size, l.Windows))
			}, TestID: "leftover-totals", Style: core.Style{FlexShrink: core.Shrink(1), TextAlign: core.TextAlignEnd, FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: pal.TextSecondary}}),
		}}
	rows := core.Each(l.Leftovers, func(x app.UninstallLeftover) string { return x.ID },
		func(cx *core.Scope, item func() app.UninstallLeftover, _ func() int) core.Node {
			return l.row(cx, pal, item)
		})
	return core.View{Role: core.RoleGroup, Label: t.RelatedFiles(), TestID: "leftovers",
		Style: core.Style{AlignSelf: core.AlignStretch, CornerRadius: 14, BorderWidth: 1, BorderColor: pal.BorderSubtle, Overflow: core.Hidden,
			Background: pal.SurfaceList, TextAlign: core.TextAlignStart},
		Children: []core.Node{head, core.View{Style: core.Style{Padding: core.Symmetric(4, 0)}, Children: []core.Node{rows}}}}
}

// row is one leftover.
func (l LeftoverList) row(cx *core.Scope, pal kit.Palette, item func() app.UninstallLeftover) core.Node {
	x := item()
	t := locales.In(l.Lang)
	name := format.BaseName(x.Path)
	label := kindLabel(l.Lang, x.Kind)
	small := func(text func() string) core.Text {
		return core.Text{ContentFunc: text, MaxLines: 1, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontSmall, Color: pal.TextMuted}}
	}
	path := small(func() string { return format.Tilde(item().Path, l.Home) })
	path.EllipsizeMode = core.EllipsizeMiddle
	note := core.Show{When: func() bool { return !item().Note.IsZero() }, Then: func(cx *core.Scope) core.Node {
		line := small(func() string { return engmsg.For(cx, item().Note) })
		line.MaxLines = 0
		return line
	}}
	size := kit.Tabular(core.Text{ContentFunc: func() string { return format.BytesIn(item().Size, l.Windows) },
		Style: core.Style{FlexShrink: core.NoShrink, TextAlign: core.TextAlignEnd, FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: pal.Text}})
	disabled := func() bool { return l.Disabled != nil && l.Disabled() }
	checked := func() bool { return l.Checked()[item().ID] }
	toggle := func() {
		if !disabled() {
			l.OnToggle(item().ID, !checked())
		}
	}
	menu := kit.RowMenu(cx, func() []desktop.MenuItem {
		path := item().Path
		return []desktop.MenuItem{
			{Label: t.ShowIn(fileManagerName(l.Lang, l.Windows)), OnSelect: func() { l.OnReveal(path) }},
			{Label: t.Select(), Checkable: true, Checked: core.Untracked(cx, checked), Disabled: core.Untracked(cx, disabled), OnSelect: toggle},
			kit.CopyPathItem(cx, path),
		}
	})
	// The row is not a Tab stop of its own: its checkbox takes the keys and speaks for it.
	return core.View{Tooltip: kit.TooltipOf(pal, x.Path), OnPress: func(core.PressEvent) { toggle() }, NoFocus: true, OnContextMenu: menu, TestID: "leftover-row-" + x.ID,
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, MinHeight: core.Pt(48), Padding: core.Edges{Top: 6, Right: 10, Bottom: 6, Left: 14},
			Cursor: core.CursorPointer, Hover: &core.Style{Background: pal.SurfaceRowHover}},
		Children: []core.Node{
			kit.Checkbox{Label: t.LeftoverLabel(label, name), TestID: "leftover-" + x.ID, Disabled: l.Disabled,
				Checked:  func() bool { return l.Checked()[item().ID] },
				OnChange: func(on bool) { l.OnToggle(item().ID, on) }},
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
				// The size shares the kind's line, so the path has the whole width.
				core.View{Style: core.Style{Direction: core.Row, Gap: 12}, Children: []core.Node{
					core.Text{Content: label, MaxLines: 1, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: pal.Text}},
					size,
				}},
				path,
				note,
			}},
			kit.IconButton{Glyph: "reveal", Label: t.ShowItemIn(name, fileManagerName(l.Lang, l.Windows)), TestID: "reveal-" + x.ID,
				OnPress: func() { l.OnReveal(item().Path) }},
		}}
}
