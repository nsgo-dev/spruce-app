package health

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/kit/brand"
	"spruce/apps/spruce/internal/ui/kit/table"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

const (
	// panelWidth is the inspector's, beside the table.
	panelWidth core.Points = 292
	rowIcon    core.Points = 20
)

// tablePage is a page that is a table: Header and Toolbar as every page has them, a line for Problem while there is one, and the table in its card with the inspector of its selected row beside it. The table scrolls, not the page.
type tablePage struct {
	TestID  string
	Header  kit.PageHeader
	Toolbar core.Node
	Problem core.Node
	Table   core.Node
	// Panel is the inspector, mounted while PanelShown, when Escape closes it.
	Panel      core.Node
	PanelShown func() bool
	ClosePanel func()
}

// Render implements core.Node.
func (t tablePage) Render(*core.Scope) core.Node {
	zero := core.Pt(0)
	return kit.Page{Fixed: true, TestID: t.TestID, Header: t.Header, Toolbar: t.Toolbar, Children: []core.Node{
		t.Problem,
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: zero, Direction: core.Row, AlignItems: core.AlignStretch, Gap: 14}, Children: []core.Node{
			kit.Card{Clip: true, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: zero, MinWidth: zero, MinHeight: zero}, Children: []core.Node{t.Table}},
			core.Show{When: t.PanelShown, Then: func(cx *core.Scope) core.Node {
				cx.OnKey("escape", t.ClosePanel)
				return t.Panel
			}},
		}},
	}}
}

// aside is whether the inspector shows beside the table while a row is selected. Closing it keeps the row and gives the table the keyboard, whose arrows go on from there; choosing or pressing a row shows it again.
type aside struct {
	shut  *core.Signal[bool]
	table table.Ref
}

func newAside(cx *core.Scope) *aside { return &aside{shut: core.NewSignal(cx, false)} }

func (a *aside) show() { a.shut.Set(false) }

func (a *aside) close() {
	a.shut.Set(true)
	a.table.Focus()
}

// moved is the key of the row delta rows from selected, which ↑ and ↓ in the search choose: the first without a selected row, "" without rows.
func moved[T any](rows []T, key func(T) string, selected string, delta int) string {
	if len(rows) == 0 {
		return ""
	}
	i := slices.IndexFunc(rows, func(r T) bool { return key(r) == selected })
	if i < 0 {
		return key(rows[0])
	}
	return key(rows[min(max(i+delta, 0), len(rows)-1)])
}

// pauseButton holds a page's figures as they are, and lets them go on.
func pauseButton(m locales.Messages, s *State) core.Node {
	return kit.IconButton{TestID: "pause", OnPress: s.TogglePause, Disabled: func() bool { return !s.CanPause() }, GlyphFunc: func() string {
		if s.Paused() {
			return "play"
		}
		return "pause"
	}, LabelFunc: func() string {
		if s.Paused() {
			return m.ChartResume()
		}
		return m.ChartPause()
	}}
}

// tableNote is what a table shows in place of its rows.
func tableNote(cx *core.Scope, text func() string) core.Node {
	note := kit.TextFunc(text, kit.FontBody, kit.Regular, kit.PaletteOf(cx).TextMuted)
	note.LiveRegion = core.LiveRegionPolite
	return core.View{Style: core.Style{Padding: core.Symmetric(24, 18), AlignItems: core.AlignCenter}, Children: []core.Node{note}}
}

// total is a figure of a table's footer.
func total(p kit.Palette, name string, value func() string) core.Node {
	return core.Show{When: func() bool { return value() != "" }, Then: func(*core.Scope) core.Node {
		// In a narrow footer the names give way, not the figures; an abbreviation has nothing to give.
		shrink := core.Shrink(1)
		if name == "CPU" {
			shrink = core.NoShrink
		}
		label := kit.Text(name, kit.FontSmall, kit.Regular, p.TextSecondary)
		label.MaxLines, label.EllipsizeMode = 1, core.EllipsizeTail
		label.Style.FlexShrink, label.Style.MinWidth = core.Shrink(1), core.Pt(0)
		return core.HStack(core.Style{Gap: 6, AlignItems: core.AlignCenter, FlexShrink: shrink, MinWidth: core.Pt(0)}, label, kit.Tabular(kit.TextFunc(value, kit.FontSmall, kit.Semibold, p.Text)))
	}}
}

// panel is the inspector beside a table: a title over a line that says more, Body scrolling under them and Footer staying at the bottom.
type panel struct {
	TestID, Label string
	Icon          core.Node
	Title         func() string
	Detail        func() string
	Close         func()
	Body          []core.Node
	Footer        core.Node
}

// Render implements core.Node.
func (n panel) Render(cx *core.Scope) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	title := kit.TextFunc(n.Title, kit.FontCardTitle, kit.Semibold, p.Text)
	title.MaxLines, title.Role = 2, core.RoleHeader
	zero := core.Pt(0)
	children := []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, FlexShrink: core.NoShrink, Padding: core.Edges{Top: 14, Left: 18, Right: 10, Bottom: 12}}, Children: []core.Node{
			n.Icon,
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: zero, MinWidth: zero, Gap: 2}, Children: []core.Node{title, kit.Tabular(kit.TextFunc(n.Detail, kit.FontSmall, kit.Regular, p.TextSecondary))}},
			kit.IconButton{Glyph: "close", Label: m.InspectorClose(), TestID: "inspector-close", OnPress: n.Close},
		}},
		core.Scroll{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: zero, Gap: 14, Padding: core.Edges{Left: 18, Right: 18, Bottom: 16}}, Children: n.Body},
	}
	if n.Footer != nil {
		children = append(children, n.Footer)
	}
	return core.View{Role: core.RoleRegion, Label: n.Label, TestID: n.TestID, Style: core.Style{Width: core.Pt(panelWidth), FlexShrink: core.NoShrink, MinHeight: zero}, Children: []core.Node{
		kit.Card{Clip: true, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: zero}, Children: children},
	}}
}

// panelFooter stays at the panel's bottom.
func panelFooter(p kit.Palette, children ...core.Node) core.Node {
	return core.View{Style: core.Style{Gap: 8, FlexShrink: core.NoShrink, Padding: core.Symmetric(12, 18), Borders: core.Edges{Top: 1}, BorderColor: p.BorderSubtle}, Children: children}
}

// panelPart is a part of the panel, under a hairline.
func panelPart(p kit.Palette, children ...core.Node) core.Node {
	return core.View{Style: core.Style{Gap: 6, FlexShrink: core.NoShrink, Padding: core.Edges{Top: 12}, Borders: core.Edges{Top: 1}, BorderColor: p.BorderSubtle}, Children: children}
}

// factLine is a name and its value at the line's end. It is left out while the value is "".
func factLine(p kit.Palette, label string, value func() string) core.Node {
	return core.Show{When: func() bool { return value() != "" }, Then: func(*core.Scope) core.Node {
		text := kit.Tabular(kit.TextFunc(value, kit.FontBody, kit.Medium, p.Text))
		text.Selectable = core.SelectableOn
		text.Style.TextAlign, text.Style.FlexShrink, text.Style.MinWidth = core.TextAlignEnd, core.Shrink(1), core.Pt(0)
		name := kit.Text(label, kit.FontBody, kit.Regular, p.TextSecondary)
		name.Style.FlexShrink = core.NoShrink
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, JustifyContent: core.JustifySpaceBetween, Gap: 12}, Children: []core.Node{name, text}}
	}}
}

// popMenu shows the system's menu of a row.
func popMenu(cx *core.Scope, items []desktop.MenuItem, at core.Point) {
	if len(items) > 0 {
		desktop.PopupMenu(cx, items, at, nil)
	}
}

const (
	// iconsKept bounds the programs whose icon is known, far beyond what a busy machine runs, and iconsAtOnce those read at a time.
	iconsKept   = 4096
	iconsAtOnce = 2
)

// programIcons are the icons of programs, each read once as a row first shows it. The oldest go beyond iconsKept.
type programIcons struct {
	cx *core.Scope
	// ctx ends with cx. cx.Context() in url would be that of the row being drawn, which ends as soon as another icon has the row drawn again.
	ctx  context.Context
	load func(context.Context, string) string
	// found holds what was read, "" for a program without an icon or one that is being read, and order how long.
	found map[string]string
	order []string
	reads chan struct{}
	// changed counts the icons read.
	changed *core.Signal[int]
}

// iconsKey provides the icons the pages of the hardware share while the app runs (Provide).
var iconsKey = core.NewKey[*programIcons]("spruce.health.icons", nil)

func programIconsOf(cx *core.Scope) *programIcons {
	if i := iconsKey.Use(cx); i != nil {
		return i
	}
	return newProgramIcons(cx)
}

func newProgramIcons(cx *core.Scope) *programIcons {
	return &programIcons{cx: cx, ctx: cx.Context(), load: DepsKey.Use(cx).Icon, found: map[string]string{}, reads: make(chan struct{}, iconsAtOnce), changed: core.NewSignal(cx, 0)}
}

// url is the icon of program, "" until it is read (tracked).
func (i *programIcons) url(program string) string {
	i.changed.Get()
	if program == "" || i.load == nil {
		return ""
	}
	// An app's helpers share its icon, so it is read once for all of them.
	if bundle, _, ok := strings.Cut(program, ".app/"); ok {
		program = bundle + ".app"
	}
	if url, ok := i.found[program]; ok {
		return url
	}
	if len(i.order) >= iconsKept {
		delete(i.found, i.order[0])
		i.order = slices.Delete(i.order, 0, 1)
	}
	i.found[program] = ""
	i.order = append(i.order, program)
	async.Do(i.cx, i.ctx, func(ctx context.Context) (string, error) {
		select {
		case i.reads <- struct{}{}:
			defer func() { <-i.reads }()
		case <-ctx.Done():
			return "", ctx.Err()
		}
		return i.load(ctx, program), nil
	}, func(url string, _ error) {
		if _, kept := i.found[program]; kept && url != "" {
			i.found[program] = url
			i.changed.Update(func(n int) int { return n + 1 })
		}
	})
	return ""
}

// program is what an icon is drawn from: the program at Path run as Command, and the bundle of the app it works for (sysinfo.ProcessUsage.Owner).
type program struct{ Path, Command, Owner string }

func programOf(p sysinfo.ProcessUsage) program {
	return program{p.Executable, p.Command, p.Owner}
}

// glyph stands for a program without an icon or a mark: what it is, a part of the system, a command or an app.
func (p program) glyph() string {
	if !strings.HasPrefix(p.Path, "/") {
		return "app"
	}
	for _, dir := range []string{"/System/", "/Library/Apple/", "/Library/Developer/PrivateFrameworks/", "/usr/libexec/", "/usr/sbin/", "/sbin/"} {
		if strings.HasPrefix(p.Path, dir) && !strings.HasPrefix(p.Path, "/System/Applications/") {
			return "service"
		}
	}
	if strings.Contains(p.Path, ".app/") {
		return "app"
	}
	return "terminal"
}

// icon draws the icon of the program at names, size points wide, for one without the mark of its brand, else a glyph.
func (i *programIcons) icon(cx *core.Scope, size core.Points, at func() program) core.Node {
	type look struct {
		url, glyph string
		mark       *core.SVG
	}
	shown := core.NewMemo(cx, func() look {
		p := at()
		if url := i.url(cmp.Or(p.Owner, p.Path)); url != "" {
			return look{url: url}
		}
		if mark := brand.Of(p.Command, p.Path); mark != nil {
			return look{mark: mark}
		}
		return look{glyph: p.glyph()}
	})
	return core.Dynamic(func(*core.Scope) core.Node {
		l := shown.Get()
		if l.url != "" {
			return core.Image{Source: core.Src(l.url), ResizeMode: core.Contain, ElementsHidden: true, Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), FlexShrink: core.NoShrink}}
		}
		if l.mark != nil {
			return brand.Mark(l.mark, size, kit.PaletteOf(cx).Text)
		}
		return kit.IconTile{Glyph: l.glyph, Tone: kit.ToneSlate, Size: size, GlyphSize: size * 0.7, Radius: size * 0.25}
	})
}

// iconAndName is a cell of a program's icon before its text.
func iconAndName[T any](cx *core.Scope, icons *programIcons, cell table.Cell[T], of func(T) program) core.Node {
	return core.HStack(core.Style{Gap: 8, AlignItems: core.AlignCenter, MinWidth: core.Pt(0), FlexShrink: core.Shrink(1)},
		icons.icon(cx, rowIcon, func() program { return of(cell.Row()) }), cell.Text)
}

// useSearchAndReveal gives the app's menu the page's search, the selected row's program and what more the page can do.
func useSearchAndReveal(cx *core.Scope, search *core.Ref, reveal func(), canReveal func() bool, more nav.Commands) {
	more.Find, more.Reveal = search.Focus, reveal
	can := more.Can
	more.Can = func(k nav.Command) bool {
		if k == nav.CommandReveal {
			return canReveal != nil && canReveal()
		}
		return can != nil && can(k)
	}
	nav.UseCommands(cx, more)
}
