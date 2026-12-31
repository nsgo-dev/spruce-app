// Package table is the app's data table: thousands of rows that change every few seconds, of which only the cells in view exist, under a header that sorts them. It draws NSGo's datatable, which scrolls, hit tests and tells screen readers of a grid, in the app's look, and adds what that has not: rows known by key, one column that takes the width left over, and rows that open and close.
//
// The rows are the caller's, in the order they show: the table asks for a sort (OnSort) and for a row to open (OnToggle), and the caller answers with other rows. Every func a Table or a Column holds is read where it shows, so it follows the signals it reads.
package table

import (
	"cmp"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/base/datatable"
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
)

// Measures of the table, for the card it lies in: its rows reach from side to side with a hairline between them, their text keeping bandInset from the card's sides.
const (
	HeaderHeight core.Points = 34
	RowHeight    core.Points = 34
	FooterHeight core.Points = 38

	bandInset   core.Points = 10
	cellPadding core.Points = 8
	// unsized is the width of a column that gives none, and the least of a flexible one.
	unsized core.Points = 80
)

// Align is where a column's title and cells put their content.
type Align uint8

// The alignments: numbers go at the end, in figures of one width.
const (
	AlignStart Align = iota
	AlignEnd
)

// Emphasis is how much a cell stands out.
type Emphasis uint8

// The emphases: Secondary is for columns of lesser interest (a PID, a user), Muted for values that say nothing (a zero) and Highlight for the ones to look at. On the selected row's fill Muted reads as Secondary and Highlight as plain text, whose contrast the fill leaves enough.
const (
	Normal Emphasis = iota
	Secondary
	Muted
	Highlight
)

// Column is a column of a Table.
type Column[T any] struct {
	// Key names the column in a Sort, and must not change.
	Key   string
	Title string
	// Width is the column's width with its padding, 80 when 0. The Flexible column takes what the others leave, MinWidth (80 when 0) at least: the table scrolls sideways once that does not fit. A table has one, its first column when none says so.
	Width    core.Points
	Flexible bool
	MinWidth core.Points
	Align    Align
	// Unsortable makes its title no button.
	Unsortable bool
	// Drop is how early the column goes where the table is too narrow for all of them: the highest first, 0 never. The one the rows are sorted by goes last of those that can.
	Drop int
	// DescendingFirst sorts from the largest at the first press of its title, as columns of numbers do.
	DescendingFirst bool
	// Text is the cell's text, which the clipboard gets too.
	Text func(row T) string
	// Emphasis is how the cell stands out, Normal when nil.
	Emphasis func(row T) Emphasis
	// Tooltip says more of the cell under a resting pointer and to assistive technology; none when nil or "".
	Tooltip func(row T) string
	// Render draws the cell in place of its text, once for each place in view: the row it shows changes as the table scrolls and refreshes, so everything drawn reads it from cell. It takes no pointer. Text, still what the clipboard gets, comes styled as cell.Text.
	Render func(cx *core.Scope, cell Cell[T]) core.Node
}

// Cell is what a Column's Render draws.
type Cell[T any] struct {
	// Row is the row shown now, and Selected whether it is the selected one (both tracked).
	Row      func() T
	Selected func() bool
	// Text is the column's text, cut where there is no room. Texts and glyphs in core.CurrentColor beside it take the cell's color too.
	Text core.Node
	// Color is the color of emphasis e on this row's fill (tracked), for a part that differs from the rest of the cell.
	Color func(e Emphasis) core.Color
}

// Sort is the column the rows are in the order of, and its direction.
type Sort struct {
	Key        string
	Descending bool
}

// TreeRow is a row's place in a tree, shown in the first column.
type TreeRow struct {
	// Level indents it, 0 for the outermost rows.
	Level int
	// Expandable gives it a chevron, turned down while Expanded.
	Expandable, Expanded bool
	// Count is the badge after its name, none for 0.
	Count int
}

// Footer is the bar under a table.
type Footer struct {
	// Text says what the table shows, and Note, in a fainter color after it, what to know about it.
	Text, Note func() string
	// Trailing is at the bar's end.
	Trailing []core.Node
}

// Table is the data table. It fills the view it is in.
type Table[T any] struct {
	// Columns are the columns in the order they show. Their titles and widths may change, but which there are may not, beside those a table leaves out by their Drop: a page that shows others mounts another table.
	Columns func() []Column[T]
	// Rows are the rows in the order they show, and Key tells them apart: a row keeps its selection by it, wherever it moves.
	Rows func() []T
	Key  func(row T) string
	// Sort is what the rows are sorted by. Pressing a title asks OnSort for its column, and pressing it again for the other direction; without OnSort no title is a button.
	Sort   func() Sort
	OnSort func(Sort)
	// Selected is the selected row's key, "" for none; the table keeps it when nil. A key no row has selects nothing until a row has it. The row of a key the caller chose comes into view. OnSelect receives the key a press or an arrow key moves to, "" as Escape clears it.
	Selected func() string
	OnSelect func(key string)
	// OnPress receives the row of a press, also when it was selected already.
	OnPress func(key string)
	// OnActivate receives the row of a double press or Enter.
	OnActivate func(key string)
	// OnContextMenu receives the row, selected first, and the place in the window for a menu.
	OnContextMenu func(key string, at core.Point)
	// Tree makes the rows a tree. The caller holds which are open: OnToggle asks for the row to open or close, by its chevron or the Left and Right keys, and Rows then has its children after it or not.
	Tree     func(row T) TreeRow
	OnToggle func(key string, expand bool)
	// Empty shows under the header while there are no rows.
	Empty  core.Node
	Footer *Footer
	// Label is what screen readers call the table.
	Label  func() string
	TestID string
	// Ref reaches the mounted table.
	Ref *Ref
}

// Ref puts the keyboard on a mounted Table.
type Ref struct{ grid *datatable.Ref }

// Focus gives the table the keyboard, whose keys go on from the selected row.
func (r *Ref) Focus() {
	if r.grid != nil {
		r.grid.Focus()
	}
}

// RowTestID is the TestID of the row of key in the table of TestID table, on its first cell's content. Only the rows in view have one.
func RowTestID(table, key string) string { return table + "-row-" + key }

// ToggleTestID is the TestID of the chevron of the row of key.
func ToggleTestID(table, key string) string { return table + "-toggle-" + key }

// state is a mounted Table.
type state[T any] struct {
	p  Table[T]
	cx *core.Scope

	columns *core.Memo[[]Column[T]]
	rows    *core.Memo[[]T]
	looks   *core.Memo[looks]
	// width is the datatable's, from the band's start to the table's end.
	width *core.Signal[core.Points]
	// own is the selected key while the caller has none.
	own      *core.Signal[string]
	selected *core.Memo[int]
	// asked counts the selections the datatable made, which it goes back on when the caller did not take them.
	asked *core.Signal[int]

	grid  *datatable.Ref
	frame *core.Ref
	// held keeps the rows in place while a pointer is down on them, so a refresh meanwhile does not put another row under it: a press counts where it ends.
	held *core.Signal[bool]
	// seen is the selected key whose row was brought into view.
	seen string
	last []T
	// touches counts the presses, so the end of one does not let go of the rows for the next.
	touches int
}

// letGo is how long after the pointer went up without pressing anything the rows move again: the press comes after it.
const letGo = 100 * time.Millisecond

// Render implements core.Node.
func (p Table[T]) Render(cx *core.Scope) core.Node {
	t := &state[T]{p: p, cx: cx, width: core.NewSignal(cx, core.Points(0)), own: core.NewSignal(cx, ""), asked: core.NewSignal(cx, 0), held: core.NewSignal(cx, false),
		grid: &datatable.Ref{}, frame: &core.Ref{}}
	if p.Ref != nil {
		p.Ref.grid = t.grid
	}
	t.columns = core.NewMemoFunc(cx, func() []Column[T] {
		columns := p.Columns()
		if !slices.ContainsFunc(columns, func(c Column[T]) bool { return c.Drop > 0 }) {
			return columns
		}
		return fitting(columns, t.width.Get()-bandInset, t.sort().Key)
	}, nil)
	t.rows = core.NewMemoFunc(cx, func() []T {
		if !t.held.Get() {
			t.last = p.Rows()
		}
		return t.last
	}, nil)
	t.looks = core.NewMemoFunc(cx, func() looks { return looksOf(kit.PaletteOf(cx)) }, nil)
	t.selected = core.NewMemo(cx, func() int {
		key := t.selectedKey()
		if key == "" {
			return -1
		}
		return slices.IndexFunc(t.rows.Get(), func(row T) bool { return p.Key(row) == key })
	})

	cx.Effect(t.reveal)

	zero := core.Pt(0)
	children := []core.Node{core.View{
		Ref: t.frame, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: zero},
		OnLayout:       func(b core.Bounds) { t.width.Set(max(b.Size.Width-bandInset, 0)) },
		OnTouchCapture: t.pointed,
		Children: []core.Node{
			t.table(),
			// Without a selected row the keys are those of whatever else has the keyboard, such as a button of Empty.
			core.Show{When: func() bool { return t.selected.Get() >= 0 }, Then: func(cx *core.Scope) core.Node { t.keys(cx); return nil }},
			core.View{PointerEvents: core.PointerEventsNone, StyleFunc: func() core.Style {
				return core.Style{Position: core.Absolute, Left: zero, Right: zero, Top: core.Pt(HeaderHeight - 1), Height: core.Pt(1), Background: t.looks.Get().line}
			}},
		},
	}}
	if p.Footer != nil {
		children = append(children, t.footer())
	}
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: zero, MinWidth: zero}, Children: children}
}

// table is the datatable. It starts at the band's start and reaches the table's end, where its scroll bar belongs, so its rows stop short of it.
func (t *state[T]) table() core.Node {
	p := t.p
	grid := datatable.DataTable{
		Ref: t.grid, TestID: p.TestID, LabelFunc: p.Label,
		Columns:  t.gridColumns,
		RowCount: func() int { return len(t.rows.Get()) },
		Text: func(row, column int) string {
			r, ok := t.rowAt(row)
			c, known := t.columnAt(column)
			if !ok || !known || c.Text == nil {
				return ""
			}
			return c.Text(r)
		},
		RowHeight: RowHeight, HeaderHeight: HeaderHeight,
		FontFamily: kit.FontSans(), FontSize: kit.FontBody,
		NoRowHeader: true, NoColumnSelect: true, NoResizeColumns: true, NoMoveColumns: true, NoLoopSelection: true,
		Selection: func() datatable.Selection {
			t.asked.Get()
			return datatable.Selection{Row: t.selected.Get(), Column: -1}
		},
		OnSelectionChange: func(s datatable.Selection) {
			row, ok := t.rowAt(s.Row)
			if !ok {
				t.choose("")
				return
			}
			t.choose(p.Key(row))
		},
		RowKey: func(i int) string {
			row, ok := t.rowAt(i)
			if !ok {
				return ""
			}
			return p.Key(row)
		},
		OnRowPress: func(at datatable.Press) {
			t.held.Set(false)
			if row, ok := t.rowAt(at.Row); ok && p.OnPress != nil {
				p.OnPress(p.Key(row))
			}
		},
		OnDoublePress: func(i, _ int) { t.activate(i) },
		RenderCell:    t.cell, RenderHeaderCell: t.header,
		Empty:      p.Empty,
		StylesFunc: t.styles,
		Style:      core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), Margin: core.Edges{Left: bandInset}},
		StyleFunc: func() core.Style {
			// A selected row shows where the keyboard is; the ring does without one.
			if t.selected.Get() >= 0 {
				return core.Style{}
			}
			return core.Style{FocusVisible: t.looks.Get().focus}
		},
	}
	if slices.ContainsFunc(core.Untracked(t.cx, t.columns.Get), func(c Column[T]) bool { return c.Tooltip != nil }) {
		grid.CellTooltip = func(row, column int) string {
			r, ok := t.rowAt(row)
			if c, known := t.columnAt(column); ok && known && c.Tooltip != nil {
				return c.Tooltip(r)
			}
			return ""
		}
	}
	if p.Tree != nil {
		grid.RowTree = func(i int) datatable.TreeState {
			row, ok := t.rowAt(i)
			if !ok {
				return datatable.TreeState{}
			}
			at := p.Tree(row)
			return datatable.TreeState{Level: max(at.Level, 0) + 1, Expandable: at.Expandable, Expanded: at.Expanded}
		}
		grid.OnRowToggle = func(i int, expand bool) {
			if row, ok := t.rowAt(i); ok {
				t.toggle(p.Key(row), expand)
			}
		}
	}
	if p.OnSort != nil {
		grid.Sort = func() datatable.Sort {
			s := t.sort()
			return datatable.Sort{Key: s.Key, Descending: s.Descending}
		}
		grid.OnSortChange = t.sortPressed
	}
	if p.OnContextMenu != nil {
		grid.OnContextMenu = func(m datatable.ContextMenu) {
			row, ok := t.rowAt(m.Row)
			if !ok {
				return
			}
			t.grid.ClearMenuTarget()
			t.choose(p.Key(row))
			p.OnContextMenu(p.Key(row), m.At)
		}
	}
	return grid
}

// styles are the datatable's parts.
func (t *state[T]) styles() datatable.Styles {
	l := t.looks.Get()
	all := core.Pct(100)
	return datatable.Styles{
		// Tab stops at a title, where Enter sorts.
		HeaderCell: core.Style{FocusVisible: l.focus},
		// The button lies over the title, so the whole title takes the press; the title shows the direction itself.
		SortIndicator:  core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Width: all, Height: all},
		SortAscending:  core.Style{Display: core.DisplayNone},
		SortDescending: core.Style{Display: core.DisplayNone},
		Row:            core.Style{Width: core.Pt(t.bandWidth()), Borders: core.Edges{Bottom: 1}, BorderColor: l.line},
		RowHover:       core.Style{Background: l.hover},
		RowSelected:    core.Style{Background: l.selected},
		CellTooltip:    l.tooltip,
		// As far from the table's end as the datatable is from its start.
		Empty: core.Style{Padding: core.Edges{Right: bandInset}},
	}
}

// flexible is the column that takes the width left over.
func flexible[T any](columns []Column[T]) int {
	return max(slices.IndexFunc(columns, func(c Column[T]) bool { return c.Flexible }), 0)
}

// widths are the columns' widths with the table as wide as it is now (tracked).
func (t *state[T]) widths() []core.Points {
	columns := t.columns.Get()
	if len(columns) == 0 {
		return nil
	}
	out := make([]core.Points, len(columns))
	flex, left := flexible(columns), t.width.Get()-bandInset
	for i, c := range columns {
		if i != flex {
			if out[i] = c.Width; c.Width == 0 {
				out[i] = unsized
			}
			left -= out[i]
		}
	}
	least := columns[flex].MinWidth
	if least == 0 {
		least = unsized
	}
	out[flex] = max(left, least)
	return out
}

// fitting are the columns that have room in width, in their order.
func fitting[T any](all []Column[T], width core.Points, sorted string) []Column[T] {
	order := make([]int, len(all))
	for i := range order {
		order[i] = i
	}
	rank := func(c Column[T]) int {
		if c.Key == sorted {
			return min(c.Drop, 1)
		}
		// The sorted one goes after all others that can.
		return 2 * c.Drop
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(rank(all[a]), rank(all[b])) })
	kept := make([]bool, len(all))
	for _, i := range order {
		if all[i].Flexible {
			width -= all[i].MinWidth
		} else {
			width -= all[i].Width
		}
		// Once one does not fit, a narrower one that goes before it does not stay in its place.
		if width < 0 && all[i].Drop > 0 {
			break
		}
		kept[i] = true
	}
	out := make([]Column[T], 0, len(all))
	for i, c := range all {
		if kept[i] {
			out = append(out, c)
		}
	}
	return out
}

// bandWidth is how wide the rows are (tracked).
func (t *state[T]) bandWidth() core.Points {
	sum := core.Points(0)
	for _, w := range t.widths() {
		sum += w
	}
	return sum
}

func (t *state[T]) gridColumns() []datatable.Column {
	columns, widths := t.columns.Get(), t.widths()
	out := make([]datatable.Column, len(columns))
	for i, c := range columns {
		w, end := widths[i], cellPadding
		if i == len(columns)-1 {
			// The last column reaches past the band to the table's end.
			w, end = w+bandInset, end+bandInset
		}
		out[i] = datatable.Column{Key: c.Key, Title: c.Title, Width: w, MaxWidth: w, Sortable: !c.Unsortable && t.p.OnSort != nil,
			CellStyle: core.Style{Padding: core.Edges{Left: cellPadding, Right: end}}}
		if c.Align == AlignEnd {
			out[i].Align = datatable.AlignEndColumn
		}
	}
	return out
}

func (t *state[T]) rowAt(i int) (row T, ok bool) {
	rows := t.rows.Get()
	if i < 0 || i >= len(rows) {
		return row, false
	}
	return rows[i], true
}

func (t *state[T]) columnAt(i int) (column Column[T], ok bool) {
	columns := t.columns.Get()
	if i < 0 || i >= len(columns) {
		return column, false
	}
	return columns[i], true
}

func (t *state[T]) sort() Sort {
	if t.p.Sort == nil {
		return Sort{}
	}
	return t.p.Sort()
}

// sortPressed asks for the sort a press of a title means. next is the datatable's own cycle, which ends unsorted, with no column.
func (t *state[T]) sortPressed(next datatable.Sort) {
	t.held.Set(false)
	now := t.sort()
	if next.Key == "" || next.Key == now.Key {
		t.p.OnSort(Sort{Key: now.Key, Descending: !now.Descending})
		return
	}
	for _, c := range t.columns.Get() {
		if c.Key == next.Key {
			t.p.OnSort(Sort{Key: c.Key, Descending: c.DescendingFirst})
			return
		}
	}
}

// pointed follows the pointer's button and the fingers on the table.
func (t *state[T]) pointed(e core.TouchEvent) {
	switch e.Phase {
	case core.TouchStart:
		t.touches++
		t.held.Set(true)
	case core.TouchEnd, core.TouchCancel:
		if slices.ContainsFunc(e.Touches, func(f core.Touch) bool { return !f.Changed }) {
			return
		}
		touch := t.touches
		t.cx.AfterFunc(letGo, func() {
			if touch == t.touches {
				t.held.Set(false)
			}
		})
	}
}

// selectedKey is the selected row's key (tracked).
func (t *state[T]) selectedKey() string {
	if t.p.Selected != nil {
		return t.p.Selected()
	}
	return t.own.Get()
}

// reveal brings the row of a key the caller chose into view, once the table has a size and the row is there. A row pressed here is in view already.
func (t *state[T]) reveal() {
	key, at, laidOut := t.selectedKey(), t.selected.Get(), t.width.Get() > 0
	if key == "" {
		t.seen = ""
		return
	}
	if key == t.seen || at < 0 || !laidOut {
		return
	}
	t.seen = key
	t.cx.AfterFunc(0, func() {
		i := t.selected.GetUntracked()
		if from, to := t.grid.VisibleRows(); i >= 0 && (i < from || i >= to) {
			t.grid.ScrollToRow(i, false)
		}
	})
}

// choose selects the row of key for the user.
func (t *state[T]) choose(key string) {
	t.seen = key
	t.cx.Batch(func() {
		if key != core.Untracked(t.cx, t.selectedKey) {
			t.own.Set(key)
			if t.p.OnSelect != nil {
				t.p.OnSelect(key)
			}
		}
		t.asked.Update(func(n int) int { return n + 1 })
	})
}

func (t *state[T]) activate(row int) {
	if r, ok := t.rowAt(row); ok && t.p.OnActivate != nil {
		t.p.OnActivate(t.p.Key(r))
	}
}

// keys binds in cx what the datatable leaves to the app, while the table has the keyboard.
func (t *state[T]) keys(cx *core.Scope) {
	on := core.KeyOptions{When: core.KeyNotEditing, FocusWithin: t.frame}
	if t.p.OnActivate != nil {
		cx.OnKeyWith("enter", on, func() { t.activate(t.selected.Get()) })
	}
}

func (t *state[T]) toggle(key string, expand bool) {
	t.held.Set(false)
	if t.p.OnToggle != nil {
		t.p.OnToggle(key, expand)
	}
}

// footer is the bar under the table.
func (t *state[T]) footer() core.Node {
	f := t.p.Footer
	text := func(fn func() string, color func(looks) core.Color) core.Node {
		return core.Show{When: func() bool { return fn() != "" }, Then: func(*core.Scope) core.Node {
			return core.Text{ContentFunc: fn, MaxLines: 1, Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontFamily: kit.FontSans(), FontSize: kit.FontSmall},
				StyleFunc: func() core.Style { return core.Style{Color: color(t.looks.Get())} }}
		}}
	}
	var children []core.Node
	if f.Text != nil {
		children = append(children, text(f.Text, func(l looks) core.Color { return l.secondary }))
	}
	if f.Note != nil {
		children = append(children, text(f.Note, func(l looks) core.Color { return l.muted }))
	}
	children = append(children, core.Spacer(),
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 16, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: f.Trailing})
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 16, FlexShrink: core.NoShrink, Height: core.Pt(FooterHeight),
			Padding: core.Symmetric(0, bandInset+cellPadding), Borders: core.Edges{Top: 1}},
		StyleFunc: func() core.Style { return core.Style{BorderColor: t.looks.Get().line} },
		Children:  children,
	}
}
