package space

import (
	"context"
	"errors"
	"math"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/advice"
	"spruce/apps/spruce/internal/engine/growth"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/space/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// growthMax is how many locations 最近变化 lists.
const growthMax = 20

// growthActionWidth is the least width of the column of a row's action, 去清理 or 扫描; it grows to the wider of the two in the language shown (actionWidth).
const growthActionWidth = 48

// linkFont is a kit.Link's font.
func linkFont() core.Font {
	return core.Font{Family: kit.FontSans(), Size: kit.FontBody, Weight: kit.Regular}
}

// actionWidth is the width of the column of the rows' actions, one for every row, so the figures beside it line up: that of the wider of labels as a kit.Link, whose padding is 4 points a side.
func actionWidth(cx *core.Scope, labels ...string) core.Points {
	width := core.Points(growthActionWidth)
	for _, l := range labels {
		width = max(width, core.Points(math.Ceil(float64(cx.MeasureText(l, linkFont()).Width)))+8)
	}
	return width
}

// growthRead is what 最近变化 read for one tab.
type growthRead struct {
	window GrowthWindow
	list   []growth.Growth
	err    error
	loaded bool
}

// growthView is the start screen's 最近变化: the locations that grew most over the tab's window (24 小时, 7 天, 30 天), each with 去清理 when a card of 概览 covers it, else 扫描 (the folder, on this page), and 在访达中显示. It reads the snapshots again whenever the tab changes; before two snapshots exist (or without 概览's controller) it says they are coming, and when they cannot be read it says so. How long the records are kept is said once: under the rows, or in the line that says they are coming.
func growthView(cx *core.Scope, lang string, s *State, files Files) core.Node {
	t := locales.In(lang)
	stores := store.Use(cx)
	navigator := nav.Use(cx)
	ctx := cx.Context()
	window := core.NewSignal(cx, GrowthWeek)
	read := core.NewSignalFunc(cx, growthRead{}, nil)
	revealErr := core.NewSignalFunc[sentence](cx, nil, nil)
	seq := 0
	cx.Effect(func() {
		w := window.Get()
		seq++
		mine := seq
		cx.Untrack(func() {
			stores.Overview.Growth(cx, ctx, time.Duration(w), func(list []growth.Growth, err error) {
				if mine == seq {
					read.Set(growthRead{window: w, list: list, err: err, loaded: true})
				}
			})
		})
	})
	home := func() string {
		v, _ := stores.Locations.Get()
		return homeOf(v).Path
	}
	actions := growthActions{
		clean: func(path string) string {
			res := stores.Overview.State().Result
			if res == nil {
				return ""
			}
			return advice.Covering(res.Recommendations, res.Scan, path)
		},
		goCard: func(id string) {
			if navigator != nil {
				navigator.GoOverviewCard(id)
			}
		},
		scan: s.ScanPath,
		reveal: func(path string) {
			revealErr.Set(nil)
			async.Do(cx, ctx, func(ctx context.Context) (struct{}, error) { return struct{}{}, files.Reveal(ctx, path) },
				func(_ struct{}, err error) {
					if err != nil {
						revealErr.Set(errorSentence(err))
					}
				})
		},
	}

	tabs := kit.Segmented[GrowthWindow]{Label: t.GrowthRange(), Value: window.Get, OnChange: window.Set, Options: []kit.Option[GrowthWindow]{
		{Value: GrowthDay, Label: GrowthDay.Label(lang), TestID: "growth-24h"},
		{Value: GrowthWeek, Label: GrowthWeek.Label(lang), TestID: "growth-7d"},
		{Value: GrowthMonth, Label: GrowthMonth.Label(lang), TestID: "growth-30d"},
	}}
	// Without records there is nothing to choose a time range of.
	ranged := core.NewMemo(cx, func() bool { g := read.Get(); return g.loaded && g.err == nil })
	pal := kit.PaletteOf(cx)
	body := core.Dynamic(func(*core.Scope) core.Node {
		g := read.Get()
		switch {
		case !g.loaded:
			return core.Group{}
		case errors.Is(g.err, growth.ErrNoHistory), g.err != nil && !stores.Overview.Connected():
			return core.Func(func(*core.Scope) core.Node {
				return mutedLine(pal, t.GrowthComing(), "growth-empty")
			})
		case g.err != nil:
			return core.Func(func(*core.Scope) core.Node {
				return kit.ErrorLine{Text: t.GrowthFailed, TestID: "growth-error"}
			})
		case len(g.list) == 0:
			return core.Func(func(*core.Scope) core.Node { return mutedLine(pal, GrowthNone(lang, g.window), "growth-empty") })
		}
		list := g.list[:min(growthMax, len(g.list))]
		// The names write the home folder as ~ once the start screen's folders arrive.
		h := home()
		return core.Func(func(cx *core.Scope) core.Node {
			// The rows name days in the user's time zone (GrowthWhen takes now's): the wall time a test clock gives (core.ManualClock.SetWallTime) comes in UTC whatever time zone it was set from (https://github.com/nsgo-dev/nsgo/issues/279).
			now := cx.WallTime().Local()
			width := actionWidth(cx, t.CleanUp(), t.Scan())
			rows := make([]core.Node, len(list))
			for i, item := range list {
				rows[i] = growthRow(pal, lang, width, i, item, GrowthName(lang, item, h), now, actions)
			}
			return core.Group{
				kit.Card{Clip: true, Padding: core.Symmetric(6, 0), Children: rows},
				mutedLine(pal, t.GrowthNote(), "growth-note"),
			}
		})
	})
	ref := new(core.Ref)
	cx.Effect(func() {
		if !read.Get().loaded || s.arrive.Get() != nav.SpaceChanges {
			return
		}
		cx.Untrack(func() {
			s.arrive.Set("")
			ref.Reveal(core.RevealOptions{})
		})
	})
	return core.View{Ref: ref, Role: core.RoleRegion, Label: t.GrowthTitle(), TestID: "space-growth", Busy: func() bool { return !read.Get().loaded }, Style: core.Style{Gap: 10},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 12},
				Children: []core.Node{kit.SectionTitleOf(pal, t.GrowthTitle()), core.Show{When: ranged.Get, Then: func(*core.Scope) core.Node { return tabs }}}},
			body,
			kit.ErrorLine{Text: func() string { return revealErr.Get().in(lang) }, TestID: "growth-reveal-error"},
		}}
}

// mutedLine is a line of muted body text.
func mutedLine(pal kit.Palette, text, testID string) core.Node {
	return core.Text{Content: text, TestID: testID, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5, Color: pal.TextMuted}}
}

// growthActions are what a row of 最近变化 does.
type growthActions struct {
	// clean returns the card of 概览 that covers path, "" for none.
	clean  func(path string) string
	goCard func(id string)
	scan   func(path string)
	reveal func(path string)
}

// growthRow is one location that grew, its action in a column of width: its tile and name, since when, by how much and from what, and what to do about it.
func growthRow(pal kit.Palette, lang string, width core.Points, i int, g growth.Growth, name string, now time.Time, a growthActions) core.Node {
	t := locales.In(lang)
	id := "growth-row-" + strconv.Itoa(i)
	icon := g.Icon
	if icon == "" {
		icon = "folder"
	}
	action := core.Dynamic(func(*core.Scope) core.Node {
		card := a.clean(g.Path)
		return core.Func(func(*core.Scope) core.Node {
			if card != "" {
				return kit.Link{Text: t.CleanUp, TestID: id + "-clean", OnPress: func() { a.goCard(card) }}
			}
			return kit.Link{Text: t.Scan, TestID: id + "-space", OnPress: func() { a.scan(g.Path) }}
		})
	})
	return core.View{TestID: id, Tooltip: kit.TooltipOf(pal, g.Path),
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, Padding: core.Symmetric(8, 16)},
		Children: []core.Node{
			kit.CategoryTile(icon),
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2}, Children: []core.Node{
				core.Text{Content: name, MaxLines: 1, EllipsizeMode: core.EllipsizeMiddle, Style: core.Style{FontFamily: kit.FontSans(),
					FontWeight: kit.Semibold, FontSize: kit.FontBody, Color: pal.Text}},
				core.Text{Content: GrowthWhen(lang, g.Since, now), TestID: id + "-text", MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
					Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: pal.TextMuted}},
			}},
			core.View{Style: core.Style{AlignItems: core.AlignEnd, Gap: 2, FlexShrink: core.NoShrink}, Children: []core.Node{
				kit.Tabular(kit.Text(GrowthFigure(lang, g), kit.FontCardTitle, kit.Bold, pal.Text)),
				kit.Tabular(kit.Text(format.Bytes(g.Before)+" → "+format.Bytes(g.After), kit.FontSmall, kit.Regular, pal.TextMuted)),
			}},
			// The action column has one width, so the figures beside it line up from row to row.
			core.View{Style: core.Style{Width: core.Pt(width), FlexShrink: core.NoShrink, Direction: core.Row, JustifyContent: core.JustifyEnd},
				Children: []core.Node{action}},
			kit.IconButton{Glyph: "reveal", Label: t.ShowItemIn(name, format.In(lang).FileManager()), TestID: id + "-reveal", OnPress: func() { a.reveal(g.Path) }},
		}}
}
