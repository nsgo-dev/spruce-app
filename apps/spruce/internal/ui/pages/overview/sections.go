package overview

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/advice"
	"spruce/apps/spruce/internal/engine/growth"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/overview/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// growthWindow is how far back 空间变化 looks on 概览.
const growthWindow = 7 * 24 * time.Hour

// growthRows is how many locations 空间变化 lists on 概览.
const growthRows = 3

// browse is 按类别查看: one card per source with what it found, what the cards take of it and what is left to the user, each opening the source's drill-down view. It shows, all three cards together, while any source found something or failed; three cards of 「0 B」 would only repeat the empty conclusion.
func browse(cx *core.Scope, p *page) core.Node {
	list := core.NewMemoFunc(cx, func() []Browse {
		if r := p.result(); r != nil {
			return BrowseOf(*r)
		}
		return nil
	}, nil)
	shown := core.NewMemo(cx, func() bool {
		return slices.ContainsFunc(list.Get(), func(b Browse) bool { return b.Items > 0 || b.Failed })
	})
	pal := kit.PaletteOf(cx)
	cards := make([]core.Node, len(Sources))
	for i, id := range Sources {
		meta, title := nav.Route(id).Meta(), nav.Route(id).TitleIn(p.lang())
		b := func() Browse {
			if l := list.Get(); i < len(l) {
				return l[i]
			}
			return Browse{Source: string(id)}
		}
		tab := nav.DevTab("")
		if id == app.CleanerDevJunk {
			tab = nav.DevProjects
		}
		st := cardStyle(pal)
		st.Cursor = core.CursorPointer
		st.Hover = &core.Style{Background: pal.SurfaceRowHover}
		st.FocusVisible = kit.FocusRingOf(pal, 2, 2)
		cards[i] = core.View{Role: core.RoleLink, Label: title, TestID: "browse-" + string(id), Style: st,
			OnPress: func(core.PressEvent) { p.drill(string(id), "", tab) },
			Children: []core.Node{
				cardHead(pal, meta.Tone, meta.Glyph, 36, 18, title),
				core.Text{ContentFunc: func() string { return format.Bytes(b().Bytes) }, TestID: "browse-size-" + string(id),
					Style: core.Style{FontFamily: kit.FontSans(), FontWeight: kit.Bold, FontSize: kit.FontStat,
						LetterSpacingEm: kit.LetterSpacingStat, FontVariant: core.FontTabularNums, Color: pal.Text}},
				mutedText(pal, func() string { return strings.Join(BrowseNotes(p.lang(), b()), "\n") }, func() bool { return b().Failed }, "browse-note-"+string(id)),
			}}
	}
	section := core.View{Role: core.RoleRegion, Label: p.msgs().BrowseTitle(), Style: core.Style{Gap: 12, FlexShrink: core.NoShrink}, Children: []core.Node{
		kit.SectionTitleOf(pal, p.msgs().BrowseTitle()),
		cardGrid(p.msgs().BrowseTitle(), "browse", cards...),
	}}
	return core.Show{When: shown.Get, Then: func(*core.Scope) core.Node { return section }}
}

// growthState is what 空间变化 read.
type growthState struct {
	list   []growth.Growth
	err    error
	loaded bool
}

// growthSection is 空间变化: the locations that grew most over the last 7 days, read again with every new result, each opening 在空间透视, with 去清理 when a card covers it.
func growthSection(cx *core.Scope, p *page) core.Node {
	s := core.NewSignalFunc(cx, growthState{}, nil)
	ctx := cx.Context()
	seq := 0
	checked := core.NewMemo(cx, func() time.Time {
		if r := p.result(); r != nil {
			return r.CheckedAt
		}
		return time.Time{}
	})
	cx.Effect(func() {
		checked.Get()
		seq++
		mine := seq
		cx.Untrack(func() {
			p.ov.Growth(cx, ctx, growthWindow, func(list []growth.Growth, err error) {
				if mine == seq {
					s.Set(growthState{list: list, err: err, loaded: true})
				}
			})
		})
	})
	reveal := func(path string) {
		if p.deps.Files == nil {
			return
		}
		async.Do(cx, ctx, func(ctx context.Context) (struct{}, error) { return struct{}{}, p.deps.Files.Reveal(ctx, path) },
			func(_ struct{}, err error) {
				if err != nil {
					p.stores.Toasts.ShowLater(store.Toast{Text: app.ErrorText(p.lang(), err), Duration: toastShort})
				}
			})
	}
	pal := kit.PaletteOf(cx)
	line := func(n core.Node) core.Node {
		return core.View{Style: core.Style{Padding: core.Symmetric(14, 18)}, Children: []core.Node{n}}
	}
	body := core.Dynamic(func(*core.Scope) core.Node {
		g := s.Get()
		switch {
		// Fewer than two snapshots, or no controller to keep them; any other error is records that cannot be read, as 空间透视's 最近变化 says.
		case errors.Is(g.err, growth.ErrNoHistory), g.err != nil && !p.ov.Connected():
			return core.Func(func(*core.Scope) core.Node {
				return line(bodyText(p.text(locales.Messages.GrowthNoHistory), pal.TextMuted, "growth-empty"))
			})
		case g.err != nil:
			return core.Func(func(*core.Scope) core.Node {
				return line(kit.ErrorLine{Text: p.text(locales.Messages.GrowthError), TestID: "growth-error"})
			})
		case len(g.list) == 0:
			return core.Func(func(*core.Scope) core.Node {
				return line(bodyText(p.text(locales.Messages.GrowthNone), pal.TextMuted, "growth-empty"))
			})
		}
		list := g.list[:min(growthRows, len(g.list))]
		return core.Func(func(cx *core.Scope) core.Node {
			rows := make([]core.Node, len(list))
			for i, item := range list {
				rows[i] = growthRow(cx, pal, p, i, item, reveal)
			}
			return core.Group(rows)
		})
	})
	return core.Show{When: func() bool { return s.Get().loaded }, Then: func(*core.Scope) core.Node {
		return core.View{Role: core.RoleRegion, Label: p.msgs().GrowthTitle(), TestID: "growth", Style: core.Style{Gap: 12, FlexShrink: core.NoShrink}, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
				kit.SectionTitleOf(pal, p.msgs().GrowthTitle()),
				kit.Text(p.msgs().GrowthPeriod(), kit.FontSection, kit.Regular, pal.TextMuted),
				core.View{Style: core.Style{AutoMargin: core.SideLeft, Margin: core.Edges{Right: -4, Top: -4, Bottom: -4}}, Children: []core.Node{
					kit.Link{Text: p.text(locales.Messages.GrowthAll), OnPress: func() { p.nav.GoSpaceView(nav.SpaceChanges) }, TestID: "growth-more"}}},
			}},
			kit.Card{Clip: true, Children: []core.Node{body}},
		}}
	}}
}

// growthRow is one location that grew: its tile, name and since when, 去清理 when a card covers it, and by how much over the sizes then and now. It opens the location in 空间透视, and its menu shows it in the file manager.
func growthRow(cx *core.Scope, pal kit.Palette, p *page, i int, g growth.Growth, reveal func(string)) core.Node {
	icon := g.Icon
	if icon == "" {
		icon = "folder"
	}
	id := "growth-row-" + strconv.Itoa(i)
	name := GrowthName(p.lang(), g, p.deps.Home)
	clean := core.Dynamic(func(*core.Scope) core.Node {
		card := advice.Covering(p.recs(), p.scan(), g.Path)
		return core.Func(func(*core.Scope) core.Node {
			if card == "" {
				return core.Group{}
			}
			return kit.Link{Text: p.text(locales.Messages.GrowthClean), TestID: id + "-clean", OnPress: func() {
				p.more.Set(true)
				p.focus.Set(card)
			}}
		})
	})
	st := listRow(pal, i == 0)
	st.Cursor = core.CursorPointer
	st.Hover = &core.Style{Background: pal.SurfaceRowHover}
	st.FocusVisible = kit.FocusRingOf(pal, 2, -2)
	tile := kit.CategoryTile(icon)
	tile.Size, tile.GlyphSize = 36, 18
	return core.View{Role: core.RoleLink, Label: p.msgs().ViewIn(name, nav.Space.TitleIn(p.lang())), TestID: id, Style: st,
		OnPress: func(core.PressEvent) { p.nav.GoSpace(g.Path) },
		OnContextMenu: kit.RowMenu(cx, func() []desktop.MenuItem {
			return []desktop.MenuItem{kit.RevealItem(cx, format.In(p.lang()).FileManager(), func() { reveal(g.Path) }), kit.CopyPathItem(cx, g.Path)}
		}),
		Children: []core.Node{
			tile,
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2}, Children: []core.Node{
				oneLine(name, pal.Text),
				mutedText(pal, func() string { return GrowthPeriod(p.lang(), g, p.now.Get()) }, nil, id+"-text"),
			}},
			clean,
			core.View{Style: core.Style{AlignItems: core.AlignEnd, Gap: 2, FlexShrink: core.NoShrink, MinWidth: core.Pt(120)}, Children: []core.Node{
				kit.Tabular(kit.Text(GrowthFigure(p.lang(), g), kit.FontCardTitle, kit.Bold, pal.Text)),
				kit.Tabular(kit.Text(format.Bytes(g.Before)+" → "+format.Bytes(g.After), kit.FontSmall, kit.Regular, pal.TextMuted)),
			}},
		}}
}
