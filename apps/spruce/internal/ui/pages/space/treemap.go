package space

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/space/locales"
)

// cellTones are the cells' gradients, in turn: the cyan, blue, violet, pink, orange and green tiles.
var cellTones = [...][2]uint32{{0x5cf0e6, 0x10a3c4}, {0x6cc4ff, 0x2f6bff}, {0xc08bff, 0x7a3cff}, {0xff8fc8, 0xe63e8c}, {0xffb25c, 0xff6b2c}, {0x4be3a0, 0x13a86b}}

// cellRadius is a cell's corners (--radius-space-cell).
const cellRadius core.Points = 8

// cellGradient is the gradient of the cell at index i.
func cellGradient(i int, dark bool) core.Gradient {
	t := cellTones[i%len(cellTones)]
	alpha := float32(0.84)
	if dark {
		alpha = 0.72
	}
	return kit.Linear(135, kit.Stops(core.RGBA(t[0], alpha), core.RGBA(t[1], alpha))...)
}

// entryKey names an entry among its folder's children: its path, or its kind for a folded group.
func entryKey(e app.SpaceEntry) string {
	if IsGroup(e) {
		return "group-" + string(e.Kind)
	}
	return e.Path
}

// Treemap draws a folder's children (largest first) as a squarified treemap (LayoutTreemap) of absolutely positioned cells: a cell's area is its share of the folder. Folders are buttons that open them; a file or a folded group picks its row in the list beside the map (OnPick); folders and files have a context menu (Menu). Large cells show the name and size, the others show them as a tooltip. The list beside the map holds the same entries for the keyboard and screen readers, so the cells take no keyboard focus.
type Treemap struct {
	// Lang is the language of its texts.
	Lang    string
	Entries func() []app.SpaceEntry
	// Total is the folder's size, for the share in each tooltip.
	Total func() int64
	// Label is the folder's name, for the map's accessible name.
	Label  func() string
	OnOpen func(app.SpaceEntry)
	OnPick func(app.SpaceEntry)
	Menu   func(cx *core.Scope, e app.SpaceEntry) []desktop.MenuItem
}

// Render implements core.Node.
func (m Treemap) Render(cx *core.Scope) core.Node {
	pal := kit.PaletteOf(cx)
	size := core.NewSignal(cx, core.Size{})
	cells := core.NewMemoFunc(cx, func() []Cell[app.SpaceEntry] {
		sz := size.Get()
		return LayoutTreemap(m.Entries(), func(e app.SpaceEntry) int64 { return e.Size }, float64(sz.Width), float64(sz.Height))
	}, nil)
	return core.View{Role: core.RoleGroup, LabelFunc: func() string { return locales.In(m.Lang).MapOf(m.Label()) }, TestID: "treemap",
		// The cells are placed inside the border, so the area they fill is the box less its 1-point border.
		OnLayout: func(b core.Bounds) {
			size.Set(core.Size{Width: max(0, b.Size.Width-2), Height: max(0, b.Size.Height-2)})
		},
		Style: core.Style{Position: core.Relative, Height: core.Pct(100), MinWidth: core.Pt(0), Overflow: core.Hidden, CornerRadius: kit.RadiusCard,
			Background: pal.SurfaceList, BorderWidth: 1, BorderColor: pal.BorderCard},
		Children: []core.Node{core.Each(cells.Get, func(c Cell[app.SpaceEntry]) string { return entryKey(c.Item) },
			func(cx *core.Scope, cell func() Cell[app.SpaceEntry], index func() int) core.Node {
				return treemapCell(cx, pal, cell, index, m)
			})}}
}

// treemapCell is one cell: a button for a folder; for anything else a picture that picks its row in the list. A cell keeps its entry's key (its path, or a group's kind) and with it its kind; its sizes follow the entry.
func treemapCell(cx *core.Scope, pal kit.Palette, cell func() Cell[app.SpaceEntry], index func() int, m Treemap) core.Node {
	kind := cell().Item.Kind
	entry := func() app.SpaceEntry { return cell().Item }
	msgs := locales.In(m.Lang)
	name := func() string { return EntryLabel(m.Lang, entry()) }
	size := func() string { return format.Bytes(entry().Size) }
	tip := func() string {
		t := name() + " · " + size() + " · " + FormatShare(ShareOf(entry().Size, m.Total()))
		if kind == app.SpaceDir {
			t += "\n" + msgs.ClickToOpen()
		}
		return t
	}
	group := kind == app.SpaceOther || kind == app.SpaceFiles
	style := func() core.Style {
		c := cell()
		st := core.Style{Position: core.Absolute, Left: core.Pt(core.Points(c.X)), Top: core.Pt(core.Points(c.Y)),
			Width: core.Pt(core.Points(c.Width)), Height: core.Pt(core.Points(c.Height)),
			JustifyContent: core.JustifyEnd, AlignItems: core.AlignStart, Gap: 1, Padding: core.Symmetric(6, 8), Overflow: core.Hidden,
			CornerRadius: cellRadius, Color: core.RGB(0xffffff), TextAlign: core.TextAlignLeft,
			TextShadowColor: pal.CellTextShadow, TextShadowOffset: core.Point{Y: 1}, TextShadowRadius: 2,
			// A cell whose share changes (a move to the Trash) slides and resizes to its new place.
			Transition: core.Transition{Duration: 260 * time.Millisecond, Easing: core.Ease, Properties: core.TransitionLayout | core.TransitionBackground}}
		switch {
		case group:
			st.Background, st.BorderWidth, st.BorderColor, st.BorderStyle = pal.CellGroup, 1, pal.CellGroupBorder, core.BorderDashed
			st.Color = pal.Text
			if !pal.Dark {
				st.TextShadowColor = 0
			}
		case pal.HighContrast:
			st.Background, st.BorderWidth, st.BorderColor, st.Color = pal.SurfaceCard, 1, pal.CellEdge, pal.Text
		default:
			st.Gradients = []core.Gradient{cellGradient(index(), pal.Dark)}
			st.Shadows = []core.BoxShadow{{Spread: 1, Color: pal.CellEdge, Inset: true}}
		}
		st.Cursor = core.CursorPointer
		st.Hover = &core.Style{Filters: []core.Filter{core.Brightness(1.15)}}
		return st
	}
	body := core.Show{When: func() bool { c := cell(); return CellShowsLabel(c.Width, c.Height) }, Then: func(*core.Scope) core.Node {
		return core.Group{
			core.Text{ContentFunc: name, MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
				Style: core.Style{MaxWidth: core.Pct(100), FontFamily: kit.FontSans(), FontSize: kit.FontSmall, FontWeight: kit.Semibold}},
			core.Text{ContentFunc: size, MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
				Style: core.Style{MaxWidth: core.Pct(100), FontFamily: kit.FontSans(), FontSize: 11, FontVariant: core.FontTabularNums, Opacity: core.Alpha(0.85)}},
		}
	}}
	v := core.View{StyleFunc: style, Tooltip: core.Dynamic(func(*core.Scope) core.Node { return kit.TooltipOf(pal, tip()) }), Children: []core.Node{body}, NoFocus: true}
	if m.Menu != nil && !group {
		v.OnContextMenu = kit.RowMenu(cx, func() []desktop.MenuItem { return m.Menu(cx, entry()) })
	}
	if kind == app.SpaceDir {
		v.Role = core.RoleButton
		v.LabelFunc = func() string { return msgs.OpenCell(name(), size()) }
		v.OnPress = func(core.PressEvent) { m.OnOpen(entry()) }
	} else {
		// The list holds the same entry for assistive technology.
		v.AccessibilityElementsHidden = func() bool { return true }
		v.OnPress = func(core.PressEvent) {
			if m.OnPick != nil {
				m.OnPick(entry())
			}
		}
	}
	return v
}
