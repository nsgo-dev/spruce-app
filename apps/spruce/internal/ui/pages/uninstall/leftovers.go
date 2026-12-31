package uninstall

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/uninstall/locales"
)

// LeftoverList lists what an app left behind under 全选 and 全不选, each with its checkbox, kind, place, size and a button that shows it in Finder or Explorer. A press anywhere on a row checks or unchecks it; a secondary click opens its menu: 在访达中显示, 勾选, 拷贝路径.
type LeftoverList struct {
	// Lang is the language of its texts.
	Lang      string
	Leftovers func() []app.UninstallLeftover
	Checked   func() map[string]bool
	OnToggle  func(id string, on bool)
	// OnSet replaces the checked set (全选, 全不选).
	OnSet    func(map[string]bool)
	OnReveal func(path string)
	Disabled func() bool
	Windows  bool
}

// Render implements core.Node.
func (l LeftoverList) Render(cx *core.Scope) core.Node {
	pal := kit.PaletteOf(cx)
	t := locales.In(l.Lang)
	totals := func() string {
		n, size := CheckedTotals(l.Leftovers(), l.Checked())
		return t.LeftoversSelected(n, len(l.Leftovers()), format.BytesIn(size, l.Windows))
	}
	toolbar := core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, RowGap: 8, ColumnGap: 12},
		Children: []core.Node{
			kit.Tabular(core.Text{ContentFunc: totals, TestID: "leftover-totals", Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(160), MinWidth: core.Pt(0), TextAlign: core.TextAlignLeft, FontFamily: kit.FontSans(),
				FontSize: kit.FontBody, Color: pal.TextSecondary}}),
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), RowGap: 8, ColumnGap: 12}, Children: []core.Node{
				kit.Button{Text: t.SelectAll(), Variant: kit.ButtonLink, Disabled: l.Disabled, TestID: "leftovers-all",
					OnPress: func() { l.OnSet(all(l.Leftovers())) }},
				kit.Button{Text: t.SelectNone(), Variant: kit.ButtonLink, Quiet: true, Disabled: l.Disabled, TestID: "leftovers-none",
					OnPress: func() { l.OnSet(map[string]bool{}) }},
			}},
		}}
	rows := core.Each(l.Leftovers, func(x app.UninstallLeftover) string { return x.ID },
		func(cx *core.Scope, item func() app.UninstallLeftover, _ func() int) core.Node {
			return l.row(cx, pal, item)
		})
	list := core.View{Role: core.RoleGroup, Label: t.RelatedFiles(), TestID: "leftovers",
		Style: core.Style{Padding: core.Symmetric(4, 0), CornerRadius: 14, BorderWidth: 1, BorderColor: pal.BorderSubtle, Overflow: core.Hidden,
			Background: pal.SurfaceList, TextAlign: core.TextAlignStart},
		Children: []core.Node{rows}}
	return core.View{Style: core.Style{Gap: 8, AlignSelf: core.AlignStretch}, Children: []core.Node{toolbar, list}}
}

// row is one leftover.
func (l LeftoverList) row(cx *core.Scope, pal kit.Palette, item func() app.UninstallLeftover) core.Node {
	x := item()
	t := locales.In(l.Lang)
	name := format.BaseName(x.Path)
	label := kindLabel(l.Lang, x.Kind)
	place := func() string {
		x := item()
		parts := []string{format.TruncateMiddle(format.ParentPath(x.Path), 60)}
		if !x.Note.IsZero() {
			parts = append(parts, engmsg.For(cx, x.Note))
		}
		return strings.Join(parts, " · ")
	}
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
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, MinHeight: core.Pt(48), Padding: core.Edges{Right: 10, Left: 14},
			Cursor: core.CursorPointer, Hover: &core.Style{Background: pal.SurfaceRowHover}},
		Children: []core.Node{
			kit.Checkbox{Label: t.LeftoverLabel(label, name), TestID: "leftover-" + x.ID, Disabled: l.Disabled,
				Checked:  func() bool { return l.Checked()[item().ID] },
				OnChange: func(on bool) { l.OnToggle(item().ID, on) }},
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
				core.Text{MaxLines: 1, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: pal.Text},
					Spans: []core.Span{
						{Content: label + "  ", Style: core.Style{FontFamily: kit.FontSans(), FontSize: 11, FontWeight: kit.Semibold,
							Color: pal.AccentBright}},
						{Content: name},
					}},
				core.Text{ContentFunc: place, MaxLines: 1, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontSmall, Color: pal.TextMuted}},
			}},
			kit.Tabular(core.Text{ContentFunc: func() string { return format.BytesIn(item().Size, l.Windows) },
				Style: core.Style{FlexShrink: core.NoShrink, MinWidth: core.Pt(64), TextAlign: core.TextAlignEnd, FontFamily: kit.FontSans(), FontSize: kit.FontBody,
					Color: pal.Text}}),
			kit.IconButton{Glyph: "reveal", Label: t.ShowItemIn(name, fileManagerName(l.Lang, l.Windows)), TestID: "reveal-" + x.ID,
				OnPress: func() { l.OnReveal(item().Path) }},
		}}
}
