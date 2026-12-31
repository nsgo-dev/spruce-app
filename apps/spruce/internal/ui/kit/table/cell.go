package table

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/base/datatable"
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/kit/table/locales"
)

const (
	// chevronWidth is the room of a tree row's chevron, which its rows without one leave free, and indent that of each level.
	chevronWidth core.Points = 24
	chevronGlyph core.Points = 14
	indent       core.Points = 16
)

// header draws a column's title: its text and the chevron of the sorted column's direction.
func (t *state[T]) header(cx *core.Scope, at func() datatable.HeaderCell) core.Node {
	number := core.NewMemo(cx, func() int { return at().Column })
	column := func() Column[T] { c, _ := t.columnAt(number.Get()); return c }
	last := func() bool { return number.Get() == len(t.columns.Get())-1 }
	title := func() string { return column().Title }
	// sort is the table's while it is by this column.
	sort := core.NewMemo(cx, func() Sort {
		if s := t.sort(); s.Key != "" && s.Key == column().Key {
			return s
		}
		return Sort{}
	})
	sorted := func() bool { return sort.Get().Key != "" }
	order := func() string {
		tr := locales.For(cx)
		switch {
		case !sorted():
			return ""
		case sort.Get().Descending:
			return tr.SortedDescending()
		}
		return tr.SortedAscending()
	}
	return core.View{
		Accessible: true, LabelFunc: title, AccessibilityDescriptionFunc: order,
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, Height: core.Pt(HeaderHeight), FontSize: kit.FontSmall},
		StyleFunc: func() core.Style {
			l := t.looks.Get()
			st := core.Style{Color: l.secondary, FontWeight: kit.Medium, Padding: core.Symmetric(0, cellPadding)}
			if last() {
				st.Padding.Right += bandInset
			}
			if column().Align == AlignEnd {
				st.JustifyContent = core.JustifyEnd
			}
			if sorted() {
				st.Color, st.FontWeight = l.text, kit.Semibold
			}
			return st
		},
		Children: []core.Node{
			core.Text{ContentFunc: title, MaxLines: 1, Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}},
			core.Show{When: sorted, Then: func(*core.Scope) core.Node {
				return core.Show{When: func() bool { return sort.Get().Descending },
					Then: func(*core.Scope) core.Node { return sortChevron("chevron-down") },
					Else: func(*core.Scope) core.Node { return sortChevron("chevron-up") }}
			}},
		},
	}
}

func sortChevron(name string) core.Node {
	return kit.Glyph{Name: name, Size: 12, StrokeWidth: 2.5, Color: core.CurrentColor}
}

// cell draws the cell of one place in view. The datatable gives the place other rows, and other columns as it scrolls sideways: a column is drawn once, its row changing under it.
func (t *state[T]) cell(cx *core.Scope, at func() datatable.Cell) core.Node {
	index := core.NewMemo(cx, func() int { return at().Row })
	selected := core.NewMemo(cx, func() bool { return at().Selected })
	number := core.NewMemo(cx, func() int { return at().Column })
	// A place out of view, or of a row that has gone, keeps the row it showed.
	var shown T
	seen := false
	row := core.NewMemoFunc(cx, func() T {
		if r, ok := t.rowAt(index.Get()); ok {
			shown, seen = r, true
		}
		return shown
	}, nil)
	var column Column[T]
	var drawn []string
	return core.Each(func() []string {
		c, ok := t.columnAt(number.Get())
		if row.Get(); ok && seen {
			column, drawn = c, []string{c.Key}
		}
		return drawn
	}, func(key string) string { return key }, func(cx *core.Scope, key func() string, _ func() int) core.Node {
		own := core.Untracked(cx, key)
		c := func() Column[T] {
			for _, c := range t.columns.Get() {
				if c.Key == own {
					return c
				}
			}
			return column
		}
		return t.content(cx, place[T]{index: index, row: row, selected: selected, column: c, text: func() string { return at().Text }})
	})
}

// place is where a cell is drawn, and what it shows now.
type place[T any] struct {
	index    *core.Memo[int]
	row      *core.Memo[T]
	selected *core.Memo[bool]
	column   func() Column[T]
	text     func() string
}

func (t *state[T]) content(cx *core.Scope, at place[T]) core.Node {
	column := core.Untracked(cx, at.column)
	first := core.Untracked(cx, func() bool { return t.columns.Get()[0].Key == column.Key })
	emphasis := core.NewMemo(cx, func() Emphasis {
		if e := at.column().Emphasis; e != nil {
			return e(at.row.Get())
		}
		return Normal
	})
	tree := first && t.p.Tree != nil
	var node core.Node
	switch {
	case column.Render != nil:
		node = column.Render(cx, Cell[T]{Row: at.row.Get, Selected: at.selected.Get, Color: func(e Emphasis) core.Color { return t.looks.Get().ink(e, at.selected.Get()) },
			Text: core.Text{ContentFunc: at.text, MaxLines: 1, Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}}})
	case tree:
		node = core.Text{ContentFunc: at.text, MaxLines: 1, Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}}
	default:
		// The text fills the cell, so a new one moves nothing.
		st := core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}
		if column.Align == AlignEnd {
			st.TextAlign = core.TextAlignEnd
		}
		node = core.Text{ContentFunc: at.text, MaxLines: 1, Style: st}
	}
	children := []core.Node{node}
	if tree {
		children = t.treeCell(cx, at, node)
	}
	view := core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Height: core.Pt(RowHeight), MinWidth: core.Pt(0)},
		StyleFunc: func() core.Style {
			e := emphasis.Get()
			st := core.Style{Color: t.looks.Get().ink(e, at.selected.Get())}
			if e == Highlight {
				st.FontWeight = kit.Semibold
			}
			if column.Align == AlignEnd {
				st.JustifyContent, st.FontVariant = core.JustifyEnd, core.FontTabularNums
			}
			return st
		},
		Children: children,
	}
	if first && t.p.TestID != "" {
		view.TestIDFunc = func() string { return t.testID(at, RowTestID) }
	}
	return view
}

// testID is id of the row at, "" while the place shows none.
func (t *state[T]) testID(at place[T], id func(table, key string) string) string {
	if at.index.Get() < 0 || t.p.TestID == "" {
		return ""
	}
	return id(t.p.TestID, t.p.Key(at.row.Get()))
}

// treeCell is name between its row's chevron and count.
func (t *state[T]) treeCell(cx *core.Scope, at place[T], name core.Node) []core.Node {
	node := core.NewMemo(cx, func() TreeRow { return t.p.Tree(at.row.Get()) })
	return []core.Node{
		core.View{
			Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd, Height: core.Pt(RowHeight), FlexShrink: core.NoShrink},
			StyleFunc: func() core.Style {
				return core.Style{Width: core.Pt(chevronWidth + core.Points(max(node.Get().Level, 0))*indent)}
			},
			Children: []core.Node{core.Show{When: func() bool { return node.Get().Expandable }, Then: func(*core.Scope) core.Node {
				return t.chevron(at, func() bool { return node.Get().Expanded })
			}}},
		},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{name}},
		core.Show{When: func() bool { return node.Get().Count > 0 }, Then: func(*core.Scope) core.Node {
			return core.View{
				Style: core.Style{Margin: core.Edges{Left: 7}, Padding: core.Symmetric(0, 6), Height: core.Pt(15), CornerRadius: kit.RadiusPill, FlexShrink: core.NoShrink, JustifyContent: core.JustifyCenter},
				StyleFunc: func() core.Style {
					l := t.looks.Get()
					st := core.Style{Background: l.badge}
					if l.badgeBorder != 0 {
						st.BorderWidth, st.BorderColor = 1, l.badgeBorder
					}
					return st
				},
				Children: []core.Node{core.Text{ContentFunc: func() string { return strconv.Itoa(node.Get().Count) },
					Style:     core.Style{FontSize: kit.FontSection, FontWeight: kit.Medium, FontVariant: core.FontTabularNums},
					StyleFunc: func() core.Style { return core.Style{Color: t.looks.Get().ink(Secondary, at.selected.Get())} }}},
			}
		}},
	}
}

// chevron is the button that opens and closes a row.
func (t *state[T]) chevron(at place[T], open func() bool) core.Node {
	return datatable.Disclosure{
		LabelFunc: at.text, TestIDFunc: func() string { return t.testID(at, ToggleTestID) },
		Style: core.Style{Width: core.Pt(chevronWidth), Height: core.Pt(RowHeight), Direction: core.Row, AlignItems: core.AlignCenter},
		Children: []core.Node{core.View{
			StyleFunc: func() core.Style {
				st := core.Style{Color: t.looks.Get().ink(Secondary, at.selected.Get())}
				if open() {
					st.Transform.Rotate = 90
				}
				return st
			},
			Children: []core.Node{kit.Glyph{Name: "chevron-right", Size: chevronGlyph, StrokeWidth: 2.2, Color: core.CurrentColor}},
		}},
	}
}
