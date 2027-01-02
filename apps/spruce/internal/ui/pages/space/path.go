package space

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/space/locales"
)

// crumbMax is the widest a name of a folder above the open one gets.
const crumbMax = 180

// hiddenCrumbs is how many of a path's folders, widths wide with what parts them, a menu holds so the others fit in room: the ones after the scanned location, which always shows, as does the last, cut when even those two do not fit. The menu itself takes more.
func hiddenCrumbs(widths []float32, more, room float32) int {
	var whole float32
	for _, w := range widths {
		whole += w
	}
	hidden := 0
	for whole > room && hidden < len(widths)-2 {
		if hidden == 0 {
			whole += more
		}
		hidden++
		whole -= widths[hidden]
	}
	return hidden
}

// breadcrumb is the path from the scanned location to the open folder on one line, each folder above it a link, after a button that goes up one: what of a long path has no room is in a menu after its first folder, so it never wraps and the map under it stays where it is. The folder's size follows its name; the scanned location's is in the header. At the end 这是什么？ asks about the open folder.
func breadcrumb(cx *core.Scope, lang string, r *Results, listing func() app.SpaceListing) core.Node {
	pal, t := kit.PaletteOf(cx), locales.In(lang)
	atRoot := func() bool { return len(listing().Ancestors) < 2 }
	// room is the width the crumbs have, 0 before the first layout.
	room := core.NewSignal(cx, core.Points(0))
	crumbs := core.Dynamic(func(cx *core.Scope) core.Node {
		anc := listing().Ancestors
		var out core.Group
		// A crumb's padding, and the chevron after it.
		const around, chevron = 8, 12
		widths := make([]float32, len(anc))
		for i, a := range anc {
			weight := kit.Regular
			if i == len(anc)-1 {
				weight = kit.Semibold
			}
			widths[i] = min(crumbMax, cx.MeasureText(EntryLabel(lang, a), core.Font{Family: kit.FontSans(), Size: kit.FontBody, Weight: weight}).Width) + around + chevron
		}
		if n := len(anc); n > 1 {
			widths[n-1] += cx.MeasureText(format.Bytes(anc[n-1].Size), core.Font{Family: kit.FontSans(), Size: kit.FontBody}).Width + around - chevron
		}
		hidden := 0
		if w := room.Get(); w > 0 {
			hidden = hiddenCrumbs(widths, 14+around+chevron, float32(w))
		}
		sep := func() {
			out = append(out, kit.Glyph{Name: "chevron-right", Size: 12, StrokeWidth: 2, Color: pal.TextSection})
		}
		for i, a := range anc {
			last := i == len(anc)-1
			switch {
			case last:
				out = append(out, core.Text{Content: EntryLabel(lang, a), TestID: "space-path-current", MaxLines: 1, EllipsizeMode: core.EllipsizeMiddle,
					Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(48), Padding: core.Symmetric(2, 4), FontFamily: kit.FontSans(), FontSize: kit.FontBody,
						FontWeight: kit.Semibold, Color: pal.Text}})
				if i > 0 {
					out = append(out, core.Text{Content: format.Bytes(a.Size), TestID: "space-path-size", Style: core.Style{FlexShrink: core.NoShrink, Padding: core.Symmetric(2, 4),
						FontFamily: kit.FontSans(), FontSize: kit.FontBody, FontVariant: core.FontTabularNums, Color: pal.TextMuted}})
				}
			case i > 0 && i <= hidden:
				if i == 1 {
					out = append(out, foldedCrumbs(cx, pal, lang, r, anc[1:1+hidden]))
					sep()
				}
			default:
				link := crumb(pal, EntryLabel(lang, a), "crumb-"+strconv.Itoa(a.ID), func(core.PressEvent) { r.Open(a) })
				if i == 0 {
					// The open folder's long name gives way first: the scanned location is what the path starts from.
					link.Style.FlexShrink, link.Style.MaxWidth = core.NoShrink, core.Pt(120)
				}
				out = append(out, link)
				sep()
			}
		}
		return out
	})
	return core.View{Role: core.RoleNavigation, Label: t.Location(), TestID: "space-path",
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, MinWidth: core.Pt(0)},
		Children: []core.Node{
			// The glyph, not the button's round, lines up with the map's edge.
			core.View{Style: core.Style{Margin: core.Edges{Left: -6}}, Children: []core.Node{
				kit.IconButton{Glyph: "chevron-up", Label: t.GoUp(), Disabled: atRoot, TestID: "space-up", OnPress: func() { r.Up() }}}},
			core.View{OnLayout: func(b core.Bounds) { room.Set(b.Size.Width) }, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}, Children: []core.Node{crumbs}},
			core.Show{When: func() bool { return !atRoot() && listing().Entry.Locked.IsZero() && r.Ask.Can(listing().Entry) }, Then: func(*core.Scope) core.Node {
				return kit.IconButton{Glyph: "question", Label: t.WhatIsThis(), TestID: "ask-open-folder", OnPress: func() { r.AskAbout(listing().Entry) }}
			}},
		}}
}

// crumb is a folder of the path as a quiet link, its name cut when the path has no room for it.
func crumb(pal kit.Palette, name, testID string, onPress func(core.PressEvent)) core.View {
	return core.View{Role: core.RoleButton, Label: name, TestID: testID, OnPress: onPress,
		Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(24), MaxWidth: core.Pt(crumbMax + 8), Padding: core.Symmetric(2, 4), CornerRadius: 4, Color: pal.TextSecondary, Cursor: core.CursorPointer,
			Hover: &core.Style{Color: pal.TextLinkHover}, FocusVisible: kit.FocusRingOf(pal, 2, 0)},
		Children: []core.Node{core.Text{Content: name, MaxLines: 1, EllipsizeMode: core.EllipsizeMiddle, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody}}}}
}

// foldedCrumbs is the 「…」 in the middle of a long path, whose menu opens the folders it stands for.
func foldedCrumbs(cx *core.Scope, pal kit.Palette, lang string, r *Results, folders []app.SpaceEntry) core.Node {
	ref := new(core.Ref)
	v := crumb(pal, "…", "crumb-more", func(e core.PressEvent) {
		at := e.PagePosition
		if b, ok := ref.Bounds(); ok {
			at = core.Point{X: b.Origin.X, Y: b.Origin.Y + b.Size.Height + 4}
		}
		items := make([]desktop.MenuItem, len(folders))
		for i, f := range folders {
			items[i] = desktop.MenuItem{Label: EntryLabel(lang, f), OnSelect: func() { r.Open(f) }}
		}
		desktop.PopupMenu(cx, items, at, nil)
	})
	v.Style.MinWidth = core.Pt(0)
	v.Style.FlexShrink = core.NoShrink
	v.Ref, v.Label = ref, locales.In(lang).MoreFolders()
	v.Tooltip = kit.TooltipOf(pal, v.Label)
	return v
}
