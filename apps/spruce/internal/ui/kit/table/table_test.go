package table_test

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/kit/table"
	"spruce/apps/spruce/internal/ui/kit/table/tabletest"
	"spruce/apps/spruce/internal/ui/testlang"
	// The app's catalog says which languages the app shows; the tests of a package that does not reach it would run in English.
	_ "spruce/apps/spruce/locales"
)

var macDesktop = nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})

// proc is an invented process.
type proc struct {
	id, parent int
	name, user string
	cpu, mem   float64
}

func (p proc) key() string { return strconv.Itoa(p.id) }

// procs are n processes that use less memory the later they come.
func procs(n int) []proc {
	out := make([]proc, n)
	for i := range out {
		out[i] = proc{id: 100 + i, name: fmt.Sprintf("Worker %04d", i), user: "tester", cpu: float64(i%7) * 1.5, mem: float64(n-i) * 10}
	}
	return out
}

// fixture is a page around a table: what a real one keeps in its store.
type fixture struct {
	rows     *core.Signal[[]proc]
	open     *core.Signal[map[string]bool]
	sort     *core.Signal[table.Sort]
	selected *core.Signal[string]
	// mounted counts the custom cells drawn, and the rest what the table asked for.
	mounted           int
	sorts             []table.Sort
	activated         []string
	menus             []string
	columns           func() []table.Column[proc]
	tree              bool
	footer            *table.Footer
	width, height     core.Points
	widthNow          *core.Signal[core.Points]
	selections, texts int
}

func start(t testing.TB, f *fixture, rows []proc, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	if f.width == 0 {
		f.width, f.height = 700, 400
	}
	return testlang.Start(t, func(cx *core.Scope) core.Node {
		f.rows = core.NewSignalFunc(cx, rows, nil)
		f.open = core.NewSignalFunc(cx, map[string]bool{}, nil)
		f.sort, f.selected, f.widthNow = core.NewSignal(cx, table.Sort{Key: "mem", Descending: true}), core.NewSignal(cx, ""), core.NewSignal(cx, f.width)
		if f.columns == nil {
			f.columns = f.defaultColumns
		}
		p := table.Table[proc]{TestID: "procs", Label: func() string { return "进程" }, Columns: f.columns, Key: proc.key,
			Rows: f.visible, Sort: f.sort.Get, OnSort: func(s table.Sort) { f.sorts = append(f.sorts, s); f.sort.Set(s) },
			Selected: f.selected.Get, OnSelect: func(key string) { f.selections++; f.selected.Set(key) },
			OnActivate:    func(key string) { f.activated = append(f.activated, key) },
			OnContextMenu: func(key string, _ core.Point) { f.menus = append(f.menus, key) },
			Empty:         kit.EmptyState{Title: "没有进程", TestID: "empty"}, Footer: f.footer}
		if f.tree {
			p.Tree = func(row proc) table.TreeRow {
				children := f.children(row.id)
				node := table.TreeRow{Expandable: children > 0, Expanded: f.open.Get()[row.key()], Count: children}
				if row.parent != 0 {
					node.Level = 1
				}
				return node
			}
			p.OnToggle = func(key string, expand bool) {
				f.open.Update(func(open map[string]bool) map[string]bool { open[key] = expand; return open })
			}
		}
		return core.View{StyleFunc: func() core.Style { return core.Style{Width: core.Pt(f.widthNow.Get()), Height: core.Pt(f.height)} }, Children: []core.Node{p}}
	}, append([]nsgotest.Option{nsgotest.Size(1000, 500), macDesktop}, opts...)...)
}

func (f *fixture) children(id int) int {
	n := 0
	for _, p := range f.rows.Get() {
		if p.parent == id {
			n++
		}
	}
	return n
}

// visible are the rows sorted, those under a closed row left out.
func (f *fixture) visible() []proc {
	s := f.sort.Get()
	rows := slices.Clone(f.rows.Get())
	slices.SortStableFunc(rows, func(a, b proc) int {
		c := cmp.Compare(a.mem, b.mem)
		if s.Key == "name" {
			c = cmp.Compare(a.name, b.name)
		}
		if s.Descending {
			c = -c
		}
		return c
	})
	if !f.tree {
		return rows
	}
	var out []proc
	for _, p := range rows {
		if p.parent != 0 {
			continue
		}
		out = append(out, p)
		if f.open.Get()[p.key()] {
			for _, c := range rows {
				if c.parent == p.id {
					out = append(out, c)
				}
			}
		}
	}
	return out
}

func (f *fixture) defaultColumns() []table.Column[proc] {
	number := func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }
	return []table.Column[proc]{
		{Key: "name", Title: "名称", Flexible: true, MinWidth: 160, Text: func(p proc) string { return p.name }},
		{Key: "cpu", Title: "% CPU", Width: 80, Align: table.AlignEnd, DescendingFirst: true, Text: func(p proc) string { f.texts++; return number(p.cpu) },
			Emphasis: func(p proc) table.Emphasis {
				switch {
				case p.cpu == 0:
					return table.Muted
				case p.cpu > 8:
					return table.Highlight
				}
				return table.Normal
			}},
		{Key: "mem", Title: "内存", Width: 100, Align: table.AlignEnd, DescendingFirst: true, Text: func(p proc) string { return number(p.mem) },
			Render: func(_ *core.Scope, c table.Cell[proc]) core.Node { f.mounted++; return c.Text }},
		{Key: "user", Title: "用户", Width: 90, Unsortable: true, Text: func(p proc) string { return p.user }, Emphasis: func(proc) table.Emphasis { return table.Secondary }},
	}
}

func rowID(key string) string { return "id:" + table.RowTestID("procs", key) }

// hit presses the table's hit layer x from the start of the rows and y under the header, where a real pointer lands.
func hit(a *nsgotest.App, x, y core.Points) { a.PressAt("id:data-table-hit", core.Point{X: x, Y: y}) }

// titleOf is the column title of text.
func titleOf(t *testing.T, a *nsgotest.App, text string) *nsgotest.View {
	t.Helper()
	for v := a.Find("text:" + strconv.Quote(text)); v != nil; v = v.Parent {
		if v.Props.Role == core.RoleColumnHeader {
			return v
		}
	}
	t.Fatalf("%s is no column title", text)
	return nil
}

func TestTitlesSortInTwoStates(t *testing.T) {
	f := &fixture{}
	a := start(t, f, procs(5))
	if got := tabletest.Row(t, a, "procs", "100").Frame.Origin.Y; got != 0 {
		t.Errorf("the row of the most memory is at %v", got)
	}
	center := func(title string) {
		b := titleOf(t, a, title).WindowFrame()
		a.PressAt("id:procs", core.Point{X: b.Origin.X + 12 - 16, Y: 14})
	}
	center("内存")
	center("内存")
	center("% CPU")
	center("名称")
	center("用户")
	want := []table.Sort{{Key: "mem"}, {Key: "mem", Descending: true}, {Key: "cpu", Descending: true}, {Key: "name"}}
	if !slices.Equal(f.sorts, want) {
		t.Errorf("sorts %v, want %v", f.sorts, want)
	}
	for _, c := range []struct {
		title, order string
		color        core.Color
	}{{"名称", "升序", kit.LightPalette.Text}, {"内存", "", kit.LightPalette.TextSecondary}} {
		label := a.Find("text:" + strconv.Quote(c.title))
		if label.TextStyle.Color != c.color {
			t.Errorf("%s has color %#x, want %#x", c.title, label.TextStyle.Color, c.color)
		}
		if got := label.Parent.Props; got.Label != c.title || got.Description != c.order {
			t.Errorf("%s reads %q, %q, want order %q", c.title, got.Label, got.Description, c.order)
		}
	}
}

func TestFlexibleColumnTakesTheWidthLeft(t *testing.T) {
	f := &fixture{}
	a := start(t, f, procs(5))
	for _, c := range []struct{ table, name core.Points }{{700, 700 - 20 - 270}, {600, 600 - 20 - 270}, {450, 160}, {380, 160}} {
		a.Post(func() { f.widthNow.Set(c.table) })
		a.Settle()
		row := tabletest.Row(t, a, "procs", "100")
		cells := tabletest.Cells(row)
		if got := cells[0].Frame.Size.Width; got != c.name {
			t.Errorf("in %v points the name takes %v, want %v", c.table, got, c.name)
		}
		// The band ends 10 points before the table and the cells at it, unless they scroll.
		band := row.WindowFrame()
		if band.Origin.X != 10 || band.Size.Width != max(c.table-20, 160+270) {
			t.Errorf("in %v points the band is %v", c.table, band)
		}
		if scrolls := a.Exists("id:data-table-scrollbar"); scrolls != (c.table < 450) {
			t.Errorf("in %v points: scrolls sideways %v", c.table, scrolls)
		}
	}
}

// tree is a parent of two children between two single processes.
func tree() []proc {
	return []proc{{id: 1, name: "Alpha", mem: 40}, {id: 2, name: "Beta", mem: 30}, {id: 21, parent: 2, name: "Beta helper", mem: 20},
		{id: 22, parent: 2, name: "Beta agent", mem: 15}, {id: 3, name: "Gamma", mem: 10}}
}

func TestChevronOpensWithoutSelecting(t *testing.T) {
	f := &fixture{tree: true}
	a := start(t, f, tree())
	a.Press(rowID("1"))
	toggle := a.Find("id:" + table.ToggleTestID("procs", "2"))
	if toggle.Props.Role != core.RoleButton || !toggle.Props.Expandable || toggle.Props.Expanded || toggle.Props.Label != "Beta" {
		t.Errorf("the chevron reads %+v", toggle.Props)
	}
	hit(a, 14, table.RowHeight*3/2)
	if !a.Exists(rowID("21")) || f.selected.GetUntracked() != "1" || f.selections != 1 {
		t.Fatalf("after a press on the chevron: open %v, selected %q", f.open.GetUntracked(), f.selected.GetUntracked())
	}
	if got := tabletest.Texts(tabletest.Row(t, a, "procs", "2"))[0]; got != "Beta 2" {
		t.Errorf("the parent reads %q", got)
	}
	parent, child := a.Find(`text:"Beta"`).WindowFrame().Origin.X, a.Find("text:Beta helper").WindowFrame().Origin.X
	if child-parent != 16 {
		t.Errorf("the child is indented by %v", child-parent)
	}
	// Beside the chevron the row takes the press, also a second one.
	hit(a, 80, table.RowHeight*3/2)
	if f.selected.GetUntracked() != "2" || !a.Exists(rowID("21")) {
		t.Errorf("a press on the name: selected %q, open %v", f.selected.GetUntracked(), f.open.GetUntracked())
	}
	hit(a, 14, table.RowHeight*3/2)
	if a.Exists(rowID("21")) {
		t.Error("the chevron does not close the row")
	}
	// A child without a chevron has none to press there.
	hit(a, 14, 13)
	if f.selected.GetUntracked() != "1" {
		t.Errorf("a press where a row has no chevron selected %q", f.selected.GetUntracked())
	}
}

// A row scrolled under the header leaves the header its presses.
func TestChevronsUnderTheHeaderTakeNoPress(t *testing.T) {
	f := &fixture{tree: true, width: 700, height: table.HeaderHeight + 2*table.RowHeight}
	a := start(t, f, tree())
	a.ScrollTo("id:data-table-scroll", core.Point{Y: 26})
	a.PressAt("id:procs", core.Point{X: 14, Y: 14})
	if len(f.open.GetUntracked()) != 0 || len(f.sorts) != 1 {
		t.Errorf("a press on the title: open %v, sorts %v", f.open.GetUntracked(), f.sorts)
	}
	hit(a, 14, table.RowHeight*3/2)
	if !f.open.GetUntracked()["2"] {
		t.Error("the chevron at the top of the view does not open its row")
	}
}

func TestKeysMoveAndOpen(t *testing.T) {
	f := &fixture{tree: true}
	a := start(t, f, tree())
	a.Press(rowID("2"))
	step := func(key, selected string, open bool) {
		t.Helper()
		a.Key(key)
		if got := f.selected.GetUntracked(); got != selected || a.Exists(rowID("21")) != open {
			t.Errorf("after %s: selected %q, open %v; want %q, %v", key, got, a.Exists(rowID("21")), selected, open)
		}
	}
	step("right", "2", true)
	step("right", "21", true)
	step("down", "22", true)
	step("left", "2", true)
	step("left", "2", false)
	step("left", "2", false)
	step("up", "1", false)
	a.Key("enter")
	if !slices.Equal(f.activated, []string{"1"}) {
		t.Errorf("activated %v", f.activated)
	}
	a.Key("escape")
	if f.selected.GetUntracked() != "" {
		t.Error("Escape keeps the selection")
	}
	a.Key("enter")
	if len(f.activated) != 1 {
		t.Error("Enter activates no row")
	}
}

func selectedKeys(t *testing.T, a *nsgotest.App, keys ...string) []string {
	t.Helper()
	var out []string
	for _, key := range keys {
		if row := tabletest.Row(t, a, "procs", key); row.Props.Selected {
			out = append(out, key)
			if row.Style.Background != kit.LightPalette.SurfaceNavActive {
				t.Errorf("the selected row's fill is %#x", row.Style.Background)
			}
		}
	}
	return out
}

func TestSelectionStaysWithItsRow(t *testing.T) {
	f := &fixture{}
	a := start(t, f, procs(5))
	a.Press(rowID("101"))
	if got := selectedKeys(t, a, "100", "101", "102", "103", "104"); !slices.Equal(got, []string{"101"}) {
		t.Fatalf("selected %v", got)
	}
	a.Post(func() { f.sort.Set(table.Sort{Key: "mem"}) })
	a.Settle()
	if got := selectedKeys(t, a, "100", "101", "102", "103", "104"); !slices.Equal(got, []string{"101"}) || tabletest.Row(t, a, "procs", "101").Frame.Origin.Y != 3*table.RowHeight {
		t.Errorf("after the order turned: selected %v", got)
	}
	a.Key("down")
	if got := f.selected.GetUntracked(); got != "100" {
		t.Errorf("down from the row's new place selects %q", got)
	}
	// A row that goes takes the look of the selection with it, and brings it back.
	all := procs(5)
	a.Post(func() { f.rows.Set(all[1:]) })
	a.Settle()
	if got := selectedKeys(t, a, "101", "102", "103", "104"); len(got) != 0 {
		t.Errorf("without its row: selected %v", got)
	}
	a.Post(func() { f.rows.Set(all) })
	a.Settle()
	if got := selectedKeys(t, a, "100", "101", "102", "103", "104"); !slices.Equal(got, []string{"100"}) {
		t.Errorf("with its row back: selected %v", got)
	}
}

// A refresh while a row is pressed puts no other row under the pointer; it shows as the pointer goes up.
func TestPressStaysOnItsRow(t *testing.T) {
	f := &fixture{}
	a := start(t, f, procs(5))
	all := append([]proc{{id: 7, name: "New", mem: 999}}, procs(5)...)
	finger := a.Touch("id:data-table-hit", core.Point{X: 200, Y: 26 + 13})
	a.Post(func() { f.rows.Set(all) })
	a.Settle()
	if a.Exists(rowID("7")) {
		t.Error("the rows moved under the pointer")
	}
	finger.Lift()
	if got := f.selected.GetUntracked(); got != "101" || !a.Exists(rowID("7")) {
		t.Errorf("selected %q, refreshed %v", got, a.Exists(rowID("7")))
	}
	// Going up elsewhere presses nothing, and lets go of the rows too.
	finger = a.Touch("id:data-table-hit", core.Point{X: 200, Y: 26 + 13})
	finger.Move(core.Point{X: 200, Y: 26 + 80})
	a.Post(func() { f.rows.Set(procs(5)) })
	finger.Lift()
	a.Advance(time.Second)
	if a.Exists(rowID("7")) || f.selected.GetUntracked() != "101" {
		t.Errorf("after a drag: selected %q", f.selected.GetUntracked())
	}
}

func TestCellsSayMore(t *testing.T) {
	f := &fixture{}
	f.columns = func() []table.Column[proc] {
		all := f.defaultColumns()
		all[1].Tooltip = func(p proc) string { return "of one core, " + p.name }
		return all
	}
	a := start(t, f, procs(3))
	cells := tabletest.Cells(tabletest.Row(t, a, "procs", "101"))
	if got := cells[1].Props.Description; got != "of one core, Worker 0001" {
		t.Errorf("the cell reads %q", got)
	}
	if got := cells[0].Props.Description; got != "" {
		t.Errorf("a cell without a tooltip reads %q", got)
	}
}

// A caller that does not take a selection keeps its own on screen.
func TestSelectionIsTheCallers(t *testing.T) {
	a := testlang.Start(t, func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{table.Table[proc]{TestID: "procs", Key: proc.key,
			Columns: func() []table.Column[proc] {
				return []table.Column[proc]{{Key: "name", Text: func(p proc) string { return p.name }}}
			},
			Rows: func() []proc { return procs(3) }, Selected: func() string { return "102" }}}}
	}, macDesktop)
	a.Press(rowID("100"))
	if got := selectedKeys(t, a, "100", "101", "102"); !slices.Equal(got, []string{"102"}) {
		t.Errorf("selected %v", got)
	}
}

// A row the caller selects, as a link from another page does, comes into view; one that is already there stays where it is.
func TestTheCallersSelectionComesIntoView(t *testing.T) {
	selected, rows := (*core.Signal[string])(nil), (*core.Signal[[]proc])(nil)
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		selected, rows = core.NewSignal(cx, "900"), core.NewSignalFunc[[]proc](cx, nil, nil)
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{table.Table[proc]{TestID: "procs", Key: proc.key,
			Columns: func() []table.Column[proc] {
				return []table.Column[proc]{{Key: "name", Text: func(p proc) string { return p.name }}}
			},
			Rows: rows.Get, Selected: selected.Get, OnSelect: selected.Set}}}
	}, macDesktop)
	a.Post(func() { rows.Set(procs(2000)) })
	a.WaitFor(rowID("900"), 5*time.Second)
	top := tabletest.Row(t, a, "procs", "900").WindowFrame()
	a.Post(func() { selected.Set("901") })
	a.Advance(time.Second)
	if got := tabletest.Row(t, a, "procs", "900").WindowFrame(); got != top {
		t.Errorf("the rows moved from %v to %v for a row in view", top, got)
	}
	a.Post(func() { selected.Set("100") })
	a.WaitFor(rowID("100"), 5*time.Second)
}

func TestScrollStaysAsRowsRefresh(t *testing.T) {
	f := &fixture{}
	a := start(t, f, procs(2000))
	a.ScrollTo("id:data-table-scroll", core.Point{Y: table.RowHeight * 500})
	top := tabletest.Row(t, a, "procs", "600").WindowFrame()
	mounted, texts := f.mounted, f.texts
	if mounted > 60 {
		t.Errorf("%d rows drawn for the 15 in view", mounted)
	}
	for i := range 3 {
		next := procs(2000)
		for j := range next {
			next[j].cpu = float64(i + 1)
		}
		a.Post(func() { f.rows.Set(next) })
		a.Settle()
	}
	if got := tabletest.Row(t, a, "procs", "600").WindowFrame(); got != top {
		t.Errorf("the row moved from %v to %v", top, got)
	}
	if got := tabletest.Texts(tabletest.Row(t, a, "procs", "600"))[1]; got != "3.0" {
		t.Errorf("the row shows %q", got)
	}
	if f.mounted != mounted {
		t.Errorf("three refreshes drew %d cells again", f.mounted-mounted)
	}
	if n := f.texts - texts; n > 3*60 {
		t.Errorf("three refreshes made %d texts of a column, want those of the rows in view", n)
	}
}

func TestActivationAndContextMenu(t *testing.T) {
	f := &fixture{}
	a := start(t, f, procs(5))
	a.DoublePress(rowID("102"))
	if !slices.Equal(f.activated, []string{"102"}) {
		t.Errorf("activated %v", f.activated)
	}
	a.RightClick(rowID("103"))
	if !slices.Equal(f.menus, []string{"103"}) || f.selected.GetUntracked() != "103" {
		t.Errorf("menus of %v, selected %q", f.menus, f.selected.GetUntracked())
	}
}

// The pointer takes the keyboard from the grid where it presses; the arrows go on from the selected row after a chevron and a title, and a search field keeps the keyboard through a sort.
func TestPressesKeepTheKeyboard(t *testing.T) {
	f := &fixture{tree: true}
	a := start(t, f, tree())
	a.Press(rowID("1"))
	hit(a, 14, table.RowHeight*3/2)
	a.Key("down")
	if got := f.selected.GetUntracked(); got != "2" {
		t.Errorf("down after a press on a chevron selects %q", got)
	}
	title := func(a *nsgotest.App) { a.PressAt("id:procs", core.Point{X: 12, Y: 14}) }
	title(a)
	a.Key("down")
	if got := f.selected.GetUntracked(); got != "22" {
		t.Errorf("down after a press on a title selects %q", got)
	}

	a = testlang.Start(t, func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			core.Input{TestID: "search", Style: core.Style{Height: core.Pt(30)}},
			table.Table[proc]{TestID: "procs", Key: proc.key, Rows: func() []proc { return procs(3) }, OnSort: func(table.Sort) {},
				Columns: func() []table.Column[proc] {
					return []table.Column[proc]{{Key: "name", Title: "名称", Text: func(p proc) string { return p.name }}}
				}}}}
	}, macDesktop)
	a.Focus("id:search")
	title(a)
	if !a.Find("id:search").Focused {
		t.Error("a press on a title takes the keyboard from the search field")
	}
}

// A refresh between the two presses may bring another row under the pointer, which nobody pressed twice.
func TestDoublePressIsOfOneRow(t *testing.T) {
	f := &fixture{}
	a := start(t, f, procs(5))
	hit(a, 100, 13)
	a.Post(func() { f.sort.Set(table.Sort{Key: "mem"}) })
	a.Settle()
	hit(a, 100, 13)
	if len(f.activated) != 0 {
		t.Errorf("activated %v", f.activated)
	}
	hit(a, 100, table.RowHeight*3/2)
	hit(a, 100, table.RowHeight*3/2)
	if !slices.Equal(f.activated, []string{"103"}) {
		t.Errorf("activated %v, want the row pressed twice", f.activated)
	}
}

// The scroll bar lies over the last row's chevron.
func TestScrollBarKeepsItsPresses(t *testing.T) {
	f := &fixture{tree: true, width: 380, height: table.HeaderHeight + 2*table.RowHeight}
	a := start(t, f, tree())
	a.DragAt("id:data-table-scrollbar", core.Point{X: 14, Y: 6}, core.Point{X: 2})
	if open := f.open.GetUntracked(); len(open) != 0 {
		t.Errorf("a press on the scroll bar: open %v", open)
	}
	hit(a, 14, table.RowHeight+7)
	if !f.open.GetUntracked()["2"] {
		t.Error("the chevron above the scroll bar does not open its row")
	}
}

func TestMenuKeyOpensTheSelectedRowsMenu(t *testing.T) {
	f := &fixture{}
	a := start(t, f, procs(5), nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}))
	a.Press(rowID("102"))
	a.Key("shift+f10")
	if !slices.Equal(f.menus, []string{"102"}) {
		t.Errorf("menus of %v", f.menus)
	}
}

// The table without rows leaves Return to a button in its empty state, which is in its middle; a column without a width gets one.
func TestEmptyStateHasItsKeys(t *testing.T) {
	pressed := 0
	a := testlang.Start(t, func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{table.Table[proc]{TestID: "procs", Key: proc.key,
			Columns: func() []table.Column[proc] {
				return []table.Column[proc]{{Key: "name", Title: "名称", Text: func(p proc) string { return p.name }}, {Key: "id", Title: "PID", Text: proc.key}}
			},
			Rows: func() []proc { return nil }, OnActivate: func(string) {},
			Empty: core.View{TestID: "retry", Role: core.RoleButton, OnPress: func(core.PressEvent) { pressed++ }, Style: core.Style{Width: core.Pt(80), Height: core.Pt(30)}}}}}
	}, macDesktop)
	if b := a.Find("id:retry").WindowFrame(); b.Origin.X+b.Size.Width/2 != 200 {
		t.Errorf("the empty state is at %v", b)
	}
	if b := titleOf(t, a, "PID").WindowFrame(); b.Size.Width != 80+10 || a.Exists("id:data-table-scrollbar") {
		t.Errorf("the column without a width is at %v", b)
	}
	a.Focus("id:retry")
	a.Key("enter")
	if pressed != 1 {
		t.Errorf("Return pressed the button %d times", pressed)
	}
}

func TestCellsTakeTheirEmphasis(t *testing.T) {
	f := &fixture{}
	a := start(t, f, procs(8))
	p := kit.LightPalette
	text := func(key string, column int) *nsgotest.View {
		for v := tabletest.Cells(tabletest.Row(t, a, "procs", key))[column]; ; v = v.Children[0] {
			if v.Kind == nsgotest.KindText {
				return v
			}
		}
	}
	color := func(key string, column int) core.Color { return text(key, column).TextStyle.Color }
	if highlighted, plain := text("106", 1).TextStyle.Font.Weight, text("101", 1).TextStyle.Font.Weight; highlighted <= plain {
		t.Errorf("a highlighted cell weighs %v, a plain one %v", highlighted, plain)
	}
	for _, c := range []struct {
		key    string
		column int
		want   core.Color
	}{{"100", 1, p.TextMuted}, {"101", 1, p.Text}, {"106", 1, p.Text}, {"100", 2, p.Text}, {"100", 3, p.TextSecondary}} {
		if got := color(c.key, c.column); got != c.want {
			t.Errorf("column %d of %s is %#x, want %#x", c.column, c.key, got, c.want)
		}
	}
	if a, b := tabletest.Row(t, a, "procs", "100").Style.Background, tabletest.Row(t, a, "procs", "101").Style.Background; a != 0 || b != 0 {
		t.Errorf("the rows at rest are filled with %#x and %#x", a, b)
	}
	hovered := tabletest.Row(t, a, "procs", "102")
	a.HoverAt("id:data-table-hit", core.Point{X: 200, Y: table.RowHeight * 5 / 2})
	if got := hovered.Style.Background; got != p.SurfaceRowHover {
		t.Errorf("the row under the pointer has %#x", got)
	}
	a.Press(rowID("106"))
	for column, want := range []core.Color{p.Text, p.Text, p.Text, p.TextSecondary} {
		if got := color("106", column); got != want {
			t.Errorf("column %d of the selected row is %#x, want %#x", column, got, want)
		}
	}
}

func TestEmptyAndFooter(t *testing.T) {
	f := &fixture{footer: &table.Footer{Text: func() string { return "显示 0 个进程" }, Note: func() string { return "估算值" }, Trailing: []core.Node{core.Text{Content: "CPU 59%"}}}}
	a := start(t, f, nil)
	if !a.Exists("id:empty") || a.Find("text:名称").Text == "" {
		t.Error("no empty state under the header")
	}
	end := a.Find("text:CPU 59%").WindowFrame()
	if got := end.Origin.X + end.Size.Width; got != 700-18 {
		t.Errorf("the footer's end is at %v", got)
	}
	if got := a.Find("text:显示 0 个进程").WindowFrame(); got.Origin.X != 18 || got.Origin.Y < 370 {
		t.Errorf("the footer's text is at %v", got.Origin)
	}
	a.Post(func() { f.rows.Set(procs(1)) })
	a.Settle()
	if a.Exists("id:empty") || !a.Exists(rowID("100")) {
		t.Error("the empty state stays over the rows")
	}
}

func TestScreenReadersGetAGrid(t *testing.T) {
	f := &fixture{}
	a := start(t, f, procs(3), nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}))
	grid := a.Find("id:procs")
	if grid.Props.Role != core.RoleGrid || grid.Props.Label != "进程" {
		t.Errorf("the table reads %+v", grid.Props)
	}
	if got := tabletest.Texts(tabletest.Row(t, a, "procs", "101")); !slices.Equal(got, []string{"Worker 0001", "1.5", "20.0", "tester"}) {
		t.Errorf("the row reads %q", got)
	}
	if got := titleOf(t, a, "内存").Children[0].Children[0]; got == nil || !a.Exists("id:sort:mem") || a.Exists("id:sort:user") {
		t.Error("the sortable titles are not the buttons")
	}
}

func BenchmarkRefresh2000Rows(b *testing.B) {
	f := &fixture{}
	a := start(b, f, procs(2000))
	sets := [2][]proc{procs(2000), procs(2000)}
	for i := range sets[1] {
		sets[1][i].cpu++
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		a.Post(func() { f.rows.Set(sets[(i+1)%2]) })
		a.Settle()
	}
}

// A table drops the columns it has no room for, the highest Drop first and the sorted one last, and shows them again.
func TestColumnsDropWhereThereIsNoRoom(t *testing.T) {
	f := &fixture{width: 700, height: 300}
	text := func(p proc) string { return p.name }
	columns := []table.Column[proc]{{Key: "name", Title: "name", Flexible: true, MinWidth: 100, Text: text}, {Key: "c", Title: "c", Width: 50, Drop: 1, Text: text},
		{Key: "b", Title: "b", Width: 200, Drop: 2, Text: text}, {Key: "a", Title: "a", Width: 50, Drop: 3, Text: text}}
	f.columns = func() []table.Column[proc] { return columns }
	a := start(t, f, procs(4))
	for _, tc := range []struct {
		width core.Points
		sort  string
		want  string
	}{{700, "", "name c b a"}, {382, "", "name c b"}, {282, "", "name c"}, {182, "", "name c"}, {140, "", "name"}, {232, "a", "name c a"}, {432, "a", "name c b a"}, {182, "a", "name a"}} {
		a.Post(func() { f.sort.Set(table.Sort{Key: tc.sort}); f.widthNow.Set(tc.width) })
		a.Settle()
		var keys []string
		for _, c := range columns {
			if a.Exists(`id:procs >> role:columnheader >> text:"` + c.Key + `"`) {
				keys = append(keys, c.Key)
			}
		}
		if got := strings.Join(keys, " "); got != tc.want {
			t.Errorf("%v wide, sorted by %q: %s, want %s", tc.width, tc.sort, got, tc.want)
		}
	}
}
