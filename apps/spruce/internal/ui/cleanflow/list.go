package cleanflow

import (
	"context"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/cleanflow/locales"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/store"
)

// timeNow is the clock the items' ages count from.
var timeNow = time.Now

// scrollItemsAfter is how many items a category lists in place; a longer list scrolls inside its card, scrollItemsHeight tall, and mounts only the rows near view (core.List).
const (
	scrollItemsAfter              = 60
	scrollItemsHeight core.Points = 360
	itemRowHeight     core.Points = 48
)

// CategoryList is the result list of the cleaner pages: a toolbar with the totals, 推荐, 全选 (which leaves the Trash to its own checkbox) and 全不选 (acting on these categories only), and one glass card per category with its tri-state checkbox, tile, badge (whether its clean can be undone), size and warning, expanding to its items, each with a checkbox, its folder, age and size and a button that shows it in Finder or Explorer. Selection is controlled: OnChange receives the next one (see selection.go). Reveal shows a path in the file manager; its error shows as a short toast (RevealFailed).
type CategoryList struct {
	Categories func() []cleanup.Category
	Selection  func() Selection
	OnChange   func(Selection)
	// OnRecommend checks what the check recommends of these categories again.
	OnRecommend func()
	// CanUndo reports whether moves to the Trash can be undone, for the badges.
	CanUndo func() bool
	// Label names the list for assistive technology, e.g. 可以清理的系统垃圾.
	Label  string
	Reveal func(ctx context.Context, path string) error
	// Disabled disables every checkbox and 推荐/全选/全不选, e.g. while a clean runs.
	Disabled func() bool
	// Open reports whether a category's items show, by its ID, and OnOpen opens or closes them: the drill-down view keeps them (Drill.Open), so the list opens as it was left.
	Open   func(id string) bool
	OnOpen func(id string, open bool)
	// Expand is the category the view was opened on (nav.Navigator.GoDrill), "" for none; Scroll, when set, receives its card once it is shown, for the page to scroll to it.
	Expand string
	Scroll func(card *core.Ref)
	TestID string
}

// Render implements core.Node.
func (l CategoryList) Render(cx *core.Scope) core.Node {
	reveal := Revealer(cx, l.Reveal)
	disabled := func() bool { return l.Disabled != nil && l.Disabled() }
	summary := func() string {
		cats := l.Categories()
		var total int64
		for _, c := range cats {
			total += c.Size
		}
		// What is checked is the action bar's, pinned under the list.
		return locales.ListSummary(cx, len(cats), format.Bytes(total))
	}
	toolbar := core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, RowGap: 8, ColumnGap: 12}, Children: []core.Node{
		core.View{Style: core.Style{AutoMargin: core.SideRight}, Children: []core.Node{
			kit.Tabular(kit.TextFunc(summary, kit.FontBody, kit.Regular, kit.PaletteOf(cx).TextSecondary))}},
		SelectButtons(cx, SelectActions{Disabled: disabled, Recommended: func() bool { return Recommended(l.Categories(), l.Selection()) }, OnRecommend: l.OnRecommend,
			OnAll:  func() { l.OnChange(SelectAll(core.Untracked(cx, l.Selection), core.Untracked(cx, l.Categories))) },
			OnNone: func() { l.OnChange(NothingSelected) }}),
	}}
	cards := core.Each(l.Categories, func(c cleanup.Category) string { return c.ID }, func(cx *core.Scope, c func() cleanup.Category, index func() int) core.Node {
		return categoryCard(cx, c, l, disabled, reveal, core.Untracked(cx, index))
	})
	// A newer result (after a clean, a check) moves the cards into place: categories that went leave a gap that closes.
	ref, first := new(core.Ref), true
	cx.Effect(func() {
		l.Categories()
		if first {
			first = false
			return
		}
		cx.Untrack(func() { kit.SettleLayout(cx, ref) })
	})
	return core.View{Role: core.RoleRegion, Label: l.Label, TestID: l.TestID, Ref: ref, Style: core.Style{Gap: 12}, Children: []core.Node{toolbar, cards}}
}

// SelectActions are what SelectButtons do; Recommended reports whether what the check recommends is what is checked, when 推荐 has nothing to do.
type SelectActions struct {
	Disabled, Recommended      func() bool
	OnRecommend, OnAll, OnNone func()
}

// SelectButtons are 推荐, 全选 and 全不选 over a list of a drill-down view.
func SelectButtons(cx *core.Scope, a SelectActions) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, ColumnGap: 12, FlexShrink: core.NoShrink, Margin: core.Edges{Right: -4}}, Children: []core.Node{
		kit.Button{Text: locales.Recommended(cx), Variant: kit.ButtonLink, Disabled: func() bool { return a.Disabled() || a.Recommended() }, TestID: "select-recommended", OnPress: a.OnRecommend},
		kit.Button{Text: locales.SelectAll(cx), Variant: kit.ButtonLink, Quiet: true, Disabled: a.Disabled, TestID: "select-all", OnPress: a.OnAll},
		kit.Button{Text: locales.SelectNone(cx), Variant: kit.ButtonLink, Quiet: true, Disabled: a.Disabled, TestID: "select-none", OnPress: a.OnNone},
	}}
}

// Revealer is reveal for the rows of a list made in cx, which tells why it failed as a short toast: the toolbar is often far from the row pressed, and the toast shows wherever the page is scrolled. A toast with 撤销 stays, and the failure shows once it goes (Toasts.ShowLater). nil reveal shows nothing.
func Revealer(cx *core.Scope, reveal func(ctx context.Context, path string) error) func(path string) {
	ctx, toasts := cx.Context(), store.Use(cx).Toasts
	return func(path string) {
		if reveal == nil {
			return
		}
		async.Do(cx, ctx, func(ctx context.Context) (struct{}, error) { return struct{}{}, reveal(ctx, path) }, func(_ struct{}, err error) {
			if err != nil {
				toasts.ShowLater(store.Toast{Text: app.ErrorText(i18n.Language(cx), err), Duration: errorToast})
			}
		})
	}
}

// categoryCard is one category: its head and, once expanded, its items.
func categoryCard(cx *core.Scope, c func() cleanup.Category, l CategoryList, disabled func() bool, reveal func(string), index int) core.Node {
	p := kit.PaletteOf(cx)
	id := core.Untracked(cx, c).ID
	ref := new(core.Ref)
	if id == l.Expand && len(core.Untracked(cx, c).Items) > 0 && l.Scroll != nil {
		cx.Effect(func() { cx.Untrack(func() { l.Scroll(ref) }) })
	}
	state := func() CheckState { return CategoryState(c(), l.Selection()) }
	empty := func() bool { return len(c().Items) == 0 }
	open := func() bool { return l.Open(id) && !empty() }
	toggle := func() {
		if !core.Untracked(cx, empty) {
			l.OnOpen(id, !core.Untracked(cx, open))
		}
	}
	// A category whose items are all held (Item.Hold) has nothing to check.
	none := func() bool { return Selectable(c()) == 0 }
	title := func() string { return engmsg.For(cx, c().Title) }
	line := func() string {
		if w := c().Warning; !w.IsZero() {
			return engmsg.For(cx, w)
		}
		return engmsg.For(cx, c().Description)
	}
	count := func() string {
		cat := c()
		if state() == CheckSome {
			return locales.ItemsSelected(cx, l.Selection().Count(cat.ID), len(cat.Items))
		}
		return locales.Items(cx, len(cat.Items))
	}
	name := kit.TextFunc(title, kit.FontCardTitle, kit.Semibold, p.Text)
	name.Style.FlexShrink = core.Shrink(1)
	badge := core.Dynamic(func(*core.Scope) core.Node {
		b := BadgeFor(i18n.Language(cx), CategoryAction(c()), l.CanUndo())
		level := kit.LevelNormal
		if b.Warning {
			level = kit.LevelWarning
		}
		return core.Func(func(*core.Scope) core.Node {
			return core.View{Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{kit.Badge{Text: b.Text, Glyph: b.Glyph, Level: level, TestID: "badge-" + id}}}
		})
	})
	// The whole head opens and closes the items, and looks it only when there are items to show; the chevron stays the control the keyboard reaches.
	head := core.View{TestID: "head-" + id, NoFocus: true, OnPress: func(core.PressEvent) { toggle() },
		StyleFunc: func() core.Style {
			st := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14, Padding: core.Symmetric(16, 18)}
			if !empty() {
				st.Cursor, st.Hover = core.CursorPointer, &core.Style{Background: p.SurfaceRowHover}
			}
			return st
		},
		Children: []core.Node{
			kit.Checkbox{Label: core.Untracked(cx, title), TestID: "check-" + id,
				Checked:       func() bool { return state() == CheckAll },
				Indeterminate: func() bool { return state() == CheckSome },
				Disabled:      func() bool { return disabled() || none() },
				OnChange:      func(on bool) { l.OnChange(SetCategory(core.Untracked(cx, l.Selection), core.Untracked(cx, c), on)) }},
			core.Dynamic(func(*core.Scope) core.Node {
				icon := c().Icon
				return core.Func(func(*core.Scope) core.Node { return kit.CategoryTile(icon) })
			}),
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2}, Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, ColumnGap: 8, RowGap: 2}, Children: []core.Node{name, badge}},
				core.Text{ContentFunc: line, StyleFunc: func() core.Style {
					color := p.TextMuted
					if !c().Warning.IsZero() {
						color = p.Warning
					}
					return core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5, Color: color}
				}},
			}},
			core.View{Style: core.Style{AlignItems: core.AlignEnd, Gap: 2, FlexShrink: core.NoShrink}, Children: []core.Node{
				kit.Tabular(kit.TextFunc(func() string { return format.Bytes(c().Size) }, kit.FontCardTitle, kit.Bold, p.Text)),
				kit.Tabular(kit.TextFunc(count, kit.FontSmall, kit.Regular, p.TextMuted)),
			}},
			expandButton(cx, id, title, open, toggle, empty),
		}}
	items := core.Show{When: open, Then: func(cx *core.Scope) core.Node {
		return kit.Appear{Entrance: kit.EnterFade, Children: []core.Node{itemList(cx, c, l, disabled, reveal)}}
	}}
	// The cards come in one after another as the view shows them.
	return core.View{Ref: ref, Style: core.Style{FlexShrink: core.NoShrink, Animated: kit.Enter(cx, kit.EnterRise, kit.StaggerDelay(index))}, Children: []core.Node{
		kit.Card{Clip: true, TestID: "category-" + id, Children: []core.Node{head, items}},
	}}
}

// expandButton opens and closes a category's items (.icon-button.category-expand): open reports whether they show, toggle opens or closes them.
func expandButton(cx *core.Scope, id string, title func() string, open func() bool, toggle func(), empty func() bool) core.Node {
	p := kit.PaletteOf(cx)
	return core.View{Role: core.RoleButton, TestID: "expand-" + id, Disabled: empty, Expandable: func() bool { return true }, Expanded: open,
		LabelFunc: func() string {
			if open() {
				return locales.Collapse(cx, title())
			}
			return locales.Expand(cx, title())
		},
		Style: core.Style{Width: core.Pt(30), Height: core.Pt(30), FlexShrink: core.NoShrink, CornerRadius: 15, AlignItems: core.AlignCenter,
			JustifyContent: core.JustifyCenter, Color: p.TextSecondary, Cursor: core.CursorPointer,
			FocusVisible: kit.FocusRingOf(p, 2, 2),
			Hover:        &core.Style{Background: p.SurfaceButtonGhost, Color: p.Text},
			Disabled:     &core.Style{Opacity: core.Alpha(0.45), Cursor: core.CursorDefault}},
		OnPress:  func(core.PressEvent) { toggle() },
		Children: []core.Node{kit.Chevron{Open: open}},
	}
}

// itemList is a category's items under its head: in place up to scrollItemsAfter, otherwise in a list that scrolls inside the card and mounts only the rows near view.
func itemList(cx *core.Scope, c func() cleanup.Category, l CategoryList, disabled func() bool, reveal func(string)) core.Node {
	p := kit.PaletteOf(cx)
	cat := core.Untracked(cx, c)
	st := core.Style{Padding: core.Symmetric(4, 0), Background: p.SurfaceList, Borders: core.Edges{Top: 1}, BorderColor: p.BorderSubtle}
	// anchor is the item the user checked or unchecked last, and how: a Shift-press gives the rows from it to the one pressed the same.
	anchor, anchorOn := "", false
	current := func() (cleanup.Category, bool) {
		for _, c := range l.Categories() {
			if c.ID == cat.ID {
				return c, true
			}
		}
		return cleanup.Category{}, false
	}
	row := func(it cleanup.Item) core.Node {
		return ItemRow{Item: it, Disabled: disabled, Reveal: reveal,
			Checked: func() bool { return l.Selection().Has(cat.ID, it.ID) },
			OnChange: func(on bool) {
				if c, ok := current(); ok {
					anchor, anchorOn = it.ID, on
					l.OnChange(SetItem(l.Selection(), c, it.ID, on))
				}
			},
			OnRange: func() {
				c, ok := current()
				if !ok {
					return
				}
				if anchor == "" {
					anchor, anchorOn = it.ID, !l.Selection().Has(cat.ID, it.ID)
				}
				l.OnChange(SetItems(l.Selection(), c, Between(c.Items, anchor, it.ID), anchorOn))
			}}
	}
	if len(cat.Items) <= scrollItemsAfter {
		children := make([]core.Node, len(cat.Items))
		for i, it := range cat.Items {
			children[i] = row(it)
		}
		return core.View{Role: core.RoleGroup, Label: engmsg.For(cx, cat.Title), TestID: "items-" + cat.ID, Style: st, Children: children}
	}
	st.Height = core.Pt(scrollItemsHeight)
	return core.List{TestID: "items-" + cat.ID, Style: st, EstimatedSize: itemRowHeight,
		Count: func() int { return len(cat.Items) },
		Key:   func(i int) any { return cat.Items[i].ID },
		Row: func(cx *core.Scope, r core.ListRow) core.Node {
			return core.Dynamic(func(*core.Scope) core.Node {
				it := cat.Items[r.Index()]
				return core.Func(func(*core.Scope) core.Node { return row(it) })
			})
		}}
}

// ItemRow is one item of a list: its checkbox, name, folder (and note, the whole path as its tooltip), age, size and 在访达中显示. Checked and OnChange are its checkbox, which a press anywhere on the row toggles too, and its context menu offers with 在访达中显示 and 拷贝路径; Disabled disables it (nil for never), and a held item (Item.Hold) is always disabled, with the reason as the checkbox's tooltip; Reveal shows the item in Finder or Explorer (nil shows nothing). OnRange, when set, takes a Shift-press on the row or its checkbox, for the list to check or uncheck a range up to it. 概览's cards and the drill-down views list items with it.
type ItemRow struct {
	Item     cleanup.Item
	Checked  func() bool
	OnChange func(on bool)
	OnRange  func()
	Disabled func() bool
	Reveal   func(path string)
}

// Render implements core.Node.
func (r ItemRow) Render(*core.Scope) core.Node { return InLanguage(r.row) }

func (r ItemRow) row(cx *core.Scope) core.Node {
	it, f := r.Item, format.For(cx)
	// can reports whether the row's checkbox may change now.
	can := func() bool { return it.Hold.IsZero() && (r.Disabled == nil || !r.Disabled()) }
	reveal := func() {
		if r.Reveal != nil {
			r.Reveal(it.Path)
		}
	}
	press := func(e core.PressEvent) {
		switch {
		case !core.Untracked(cx, can):
		case e.Modifiers.Shift && r.OnRange != nil:
			r.OnRange()
		default:
			r.OnChange(!core.Untracked(cx, r.Checked))
		}
	}
	menu := kit.RowMenu(cx, func() []desktop.MenuItem {
		items := []desktop.MenuItem{kit.RevealItem(cx, f.FileManager(), reveal), kit.CopyPathItem(cx, it.Path)}
		if !core.Untracked(cx, can) {
			return items
		}
		label, on := locales.Select(cx), true
		if core.Untracked(cx, r.Checked) {
			label, on = locales.Deselect(cx), false
		}
		return append(items, desktop.MenuItem{Separator: true}, desktop.MenuItem{Label: label, OnSelect: func() { r.OnChange(on) }})
	})
	name := format.BaseName(it.Path)
	where := []string{}
	if p := format.TruncateMiddle(format.ParentPath(it.Path), 72); p != "" {
		where = append(where, p)
	}
	if !it.Note.IsZero() {
		where = append(where, engmsg.For(cx, it.Note))
	}
	ellipsis := func(t core.Text) core.Text {
		t.MaxLines, t.EllipsizeMode = 1, core.EllipsizeTail
		return t
	}
	pal := kit.PaletteOf(cx)
	var check core.Node = kit.Checkbox{Label: name, TestID: "item-" + it.ID, Disabled: r.Disabled, Checked: r.Checked, OnChange: r.OnChange, OnShift: r.OnRange}
	if !it.Hold.IsZero() {
		check = core.View{Tooltip: kit.TooltipOf(pal, engmsg.For(cx, it.Hold)), Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{
			kit.Checkbox{Label: name, TestID: "item-" + it.ID, Disabled: func() bool { return true }, Checked: r.Checked, OnChange: r.OnChange},
		}}
	}
	children := []core.Node{
		check,
		core.View{Tooltip: kit.TooltipOf(pal, it.Path), Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
			ellipsis(kit.Text(name, kit.FontBody, kit.Regular, pal.Text)),
			ellipsis(kit.Text(strings.Join(where, " · "), kit.FontSmall, kit.Regular, pal.TextMuted)),
		}},
	}
	if age := f.Relative(it.ModTime, timeNow()); age != "" {
		children = append(children, kit.Tabular(kit.Text(age, kit.FontSmall, kit.Regular, pal.TextSecondary)))
	}
	size := kit.Tabular(kit.Text(format.Bytes(it.Size), kit.FontBody, kit.Regular, pal.Text))
	size.Style.MinWidth, size.Style.TextAlign = core.Pt(64), core.TextAlignRight
	children = append(children, size,
		kit.IconButton{Glyph: "reveal", Label: locales.ShowItem(cx, name, f.FileManager()), TestID: "reveal-" + it.ID, OnPress: reveal})
	st := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, Height: core.Pt(itemRowHeight), Padding: core.Symmetric(0, 18),
		Hover: &core.Style{Background: pal.SurfaceRowHover}}
	if it.Hold.IsZero() {
		st.Cursor = core.CursorPointer
	}
	// The checkbox stays the control the keyboard reaches.
	return core.View{TestID: "row-" + it.ID, NoFocus: true, OnPress: press, OnContextMenu: menu, Style: st, Children: children}
}
