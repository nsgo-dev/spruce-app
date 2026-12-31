package space

import (
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/space/locales"
)

// cellTones are the hues of the map's cells. The darker stop sits behind the white labels along each cell's lower edge.
var cellTones = [...][2]uint32{{0x508ded, 0x2355bf}, {0x489fb0, 0x107684}, {0x9380de, 0x624eb2}, {0x509f95, 0x247568}, {0x807ec7, 0x525195}}

// lockedTone is HueLocked's slate.
var lockedTone = [2]uint32{0x6b89be, 0x3f6096}

// tone is the two stops of h, which is not HueGroup.
func (h Hue) tone() [2]uint32 {
	if h == HueLocked {
		return lockedTone
	}
	return cellTones[int(h)%len(cellTones)]
}

// gradient runs through h's stops at angle, softened over a dark window.
func (h Hue) gradient(angle float32, dark bool) core.Gradient {
	t, alpha := h.tone(), float32(1)
	if dark {
		alpha = .82
	}
	return kit.Linear(angle, kit.Stops(core.RGBA(t[0], alpha), core.RGBA(t[1], alpha))...)
}

// entryKey names an entry among its folder's children: its path, or its kind for a folded group.
func entryKey(e app.SpaceEntry) string {
	if IsGroup(e) {
		return "group-" + string(e.Kind)
	}
	return e.Path
}

// mapLink is what the map and the list beside it share: the cells, and which entry the pointer is on in either, so the other can mark it.
type mapLink struct {
	size  *core.Signal[core.Size]
	cells *core.Memo[[]Cell[mapEntry]]
	// folded are the keys of the entries the map shows as one cell.
	folded *core.Memo[map[string]bool]
	// onCell and onRow are the entryKey under the pointer in the map and in the list, "" for none.
	onCell, onRow *core.Signal[string]
}

func newMapLink(cx *core.Scope, entries func() []app.SpaceEntry) *mapLink {
	l := &mapLink{size: core.NewSignal(cx, core.Size{}), onCell: core.NewSignal(cx, ""), onRow: core.NewSignal(cx, "")}
	l.cells = core.NewMemoFunc(cx, func() []Cell[mapEntry] {
		w, h := float64(l.size.Get().Width), float64(l.size.Get().Height)
		return LayoutTreemap(foldSmall(entries(), w*h), func(e mapEntry) int64 { return e.Size }, w, h)
	}, nil)
	l.folded = core.NewMemoFunc(cx, func() map[string]bool {
		keys := map[string]bool{}
		for _, c := range l.cells.Get() {
			for _, e := range c.Item.Folded {
				keys[entryKey(e)] = true
			}
		}
		return keys
	}, nil)
	return l
}

// Treemap draws a folder's children (largest first) as a squarified treemap (LayoutTreemap) of absolutely positioned cells: a cell's area is its share of the folder, and the entries too small for one share the last (foldSmall). Folders are buttons that open them; a file or a folded group picks its row in the list beside the map (OnPick); folders and files have a context menu (Menu). A cell says as much as it has room for (LabelOf) and the rest as a tooltip. The list beside the map holds the same entries for the keyboard and screen readers, so the cells take no keyboard focus; the cell of the list's row, chosen or under the pointer, is ringed.
type Treemap struct {
	// Lang is the language of its texts.
	Lang string
	Link *mapLink
	// Total is the folder's size, for the share in each tooltip.
	Total func() int64
	// Label is the folder's name, for the map's accessible name.
	Label func() string
	// Hue is an entry's colour, and Selection the list's.
	Hue       func(app.SpaceEntry) Hue
	Selection *base.Selection
	OnOpen    func(app.SpaceEntry)
	OnPick    func(app.SpaceEntry)
	Menu      func(cx *core.Scope, e app.SpaceEntry) []desktop.MenuItem
}

// Render implements core.Node.
func (m Treemap) Render(cx *core.Scope) core.Node {
	pal := kit.PaletteOf(cx)
	return core.View{Role: core.RoleGroup, LabelFunc: func() string { return locales.In(m.Lang).MapOf(m.Label()) }, TestID: "treemap",
		// The cells are placed inside the border, so the area they fill is the box less its 1-point border.
		OnLayout: func(b core.Bounds) {
			m.Link.size.Set(core.Size{Width: max(0, b.Size.Width-2), Height: max(0, b.Size.Height-2)})
		},
		Style: core.Style{Position: core.Relative, Height: core.Pct(100), MinWidth: core.Pt(0), Overflow: core.Hidden, CornerRadius: kit.RadiusCard,
			Background: pal.SurfaceList, BorderWidth: 1, BorderColor: pal.BorderCard},
		Children: []core.Node{core.Each(m.Link.cells.Get, func(c Cell[mapEntry]) string {
			if c.Item.Folded != nil {
				return "folded"
			}
			return entryKey(c.Item.SpaceEntry)
		}, func(cx *core.Scope, cell func() Cell[mapEntry], _ func() int) core.Node {
			return treemapCell(cx, pal, cell, m)
		})}}
}

// treemapCell is one cell: a button for a folder; for anything else a picture that picks its row in the list. A cell keeps its entry's key (its path, or a group's kind) and with it its kind; its sizes follow the entry.
func treemapCell(cx *core.Scope, pal kit.Palette, cell func() Cell[mapEntry], m Treemap) core.Node {
	kind := cell().Item.Kind
	entry := func() app.SpaceEntry { return cell().Item.SpaceEntry }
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
	// has reports whether the cell stands for an entry that is accepts.
	has := func(is func(key string) bool) bool {
		if folded := cell().Item.Folded; folded != nil {
			return slices.ContainsFunc(folded, func(e app.SpaceEntry) bool { return is(entryKey(e)) })
		}
		return is(entryKey(entry()))
	}
	chosen := core.NewMemo(cx, func() bool { return has(func(k string) bool { return m.Selection.Has(k) }) })
	pointed := core.NewMemo(cx, func() bool {
		on := m.Link.onRow.Get()
		return on != "" && has(func(k string) bool { return k == on })
	})
	// A cell under the pointer is edged in light, the chosen row's ringed in the accent with a light line inside, which parts it from a blue cell.
	hover := []core.BoxShadow{{Spread: 3, Color: core.RGBA(0xffffff, .48), Inset: true}}
	ring := []core.BoxShadow{{Spread: 2.5, Color: pal.Accent, Inset: true}, {Spread: 4, Color: core.RGB(0xffffff), Inset: true}}
	if group || pal.HighContrast {
		hover, ring = []core.BoxShadow{{Spread: 2, Color: pal.Accent.WithAlpha(.4), Inset: true}}, ring[:1]
	}
	label := core.NewMemo(cx, func() CellLabel { c := cell(); return LabelOf(c.Width, c.Height) })
	style := func() core.Style {
		c := cell()
		st := core.Style{Position: core.Absolute, Left: core.Pt(core.Points(c.X)), Top: core.Pt(core.Points(c.Y)),
			Width: core.Pt(core.Points(c.Width)), Height: core.Pt(core.Points(c.Height)),
			JustifyContent: core.JustifyEnd, AlignItems: core.AlignStart, Gap: 1, Overflow: core.Hidden,
			CornerRadius: min(7, core.Points(min(c.Width, c.Height))/5), Color: core.RGB(0xffffff), TextAlign: core.TextAlignLeft,
			// A cell whose share changes (a move to the Trash) slides and resizes to its new place.
			Transition: core.Transition{Duration: 260 * time.Millisecond, Easing: core.Ease, Properties: core.TransitionLayout | core.TransitionBackground}}
		switch label.Get() {
		case LabelLarge:
			st.Padding, st.Gap = core.Symmetric(10, 12), 2
		case LabelBoth, LabelName:
			st.Padding = core.Edges{Top: 4, Right: 6, Bottom: 5, Left: 7}
		}
		switch {
		case group:
			st.Background, st.BorderWidth, st.BorderColor, st.BorderStyle = pal.CellGroup, 1, pal.CellGroupBorder, core.BorderDashed
			st.Color = pal.Text
		case pal.HighContrast:
			st.Background, st.BorderWidth, st.BorderColor, st.Color = pal.SurfaceCard, 1, pal.CellEdge, pal.Text
		default:
			st.TextShadowColor, st.TextShadowOffset, st.TextShadowRadius = pal.CellTextShadow, core.Point{Y: 1}, 2
			st.Gradients = []core.Gradient{m.Hue(entry()).gradient(160, pal.Dark)}
			st.Shadows = []core.BoxShadow{{Spread: 1, Color: pal.CellEdge, Inset: true}}
		}
		st.Cursor = core.CursorPointer
		switch {
		case chosen.Get():
			st.Shadows = ring
		case pointed.Get():
			st.Shadows = hover
		default:
			st.Hover = &core.Style{Shadows: hover}
		}
		return st
	}
	body := core.Dynamic(func(*core.Scope) core.Node {
		l := label.Get()
		if l == LabelNone {
			return nil
		}
		nameSize, sizeSize := core.Points(kit.FontSmall), core.Points(kit.FontSection)
		if l == LabelLarge {
			nameSize, sizeSize = kit.FontSubheading, kit.FontSmall
		}
		short := func() string {
			// The number alone says more of a group than a name cut after it.
			if n := name(); !group || cx.MeasureText(n, core.Font{Family: kit.FontSans(), Size: nameSize, Weight: kit.Semibold}).Width <= float32(cell().Width)-13 {
				return n
			}
			return "+" + format.Thousands(int64(entry().Count))
		}
		out := core.Group{core.Text{ContentFunc: short, MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
			Style: core.Style{MaxWidth: core.Pct(100), FontFamily: kit.FontSans(), FontSize: nameSize, FontWeight: kit.Semibold}}}
		if l > LabelName {
			out = append(out, core.Text{ContentFunc: size, MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
				Style: core.Style{MaxWidth: core.Pct(100), FontFamily: kit.FontSans(), FontSize: sizeSize, FontVariant: core.FontTabularNums, Opacity: core.Alpha(0.85)}})
		}
		return out
	})
	// pick is the entry whose row the cell marks: its own, or the largest of the folded.
	pick := func() app.SpaceEntry {
		if f := cell().Item.Folded; f != nil {
			return f[0]
		}
		return entry()
	}
	v := core.View{StyleFunc: style, Tooltip: core.Dynamic(func(*core.Scope) core.Node { return kit.TooltipOf(pal, tip()) }), Children: []core.Node{body}, NoFocus: true}
	// under is the key the pointer marked as it came onto the cell.
	under := ""
	leave := func() { pointerLeft(m.Link.onCell, under) }
	v.OnMouseEnter = func(core.MouseEvent) {
		under = entryKey(pick())
		m.Link.onCell.Set(under)
	}
	v.OnMouseLeave = func(core.MouseEvent) { leave() }
	cx.Cleanup(leave)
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
				m.OnPick(pick())
			}
		}
	}
	return v
}

// pointerLeft clears on once the pointer left the entry key, unless it is on another by then.
func pointerLeft(on *core.Signal[string], key string) {
	if key != "" && on.GetUntracked() == key {
		on.Set("")
	}
}
