package space

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/space/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// targetGlyphs are the tiles of the quick folders by SpaceTarget.ID; any other folder shows the slate folder.
var targetGlyphs = map[string]struct {
	tone  kit.Tone
	glyph string
}{
	"home":         {kit.ToneViolet, "home"},
	"downloads":    {kit.TonePink, "downloads"},
	"applications": {kit.ToneBlue, "apps"},
	"programFiles": {kit.ToneBlue, "apps"},
}

// The columns of the start screen's cards fill its width, so their edges meet those of what is under them: a disk is as wide as the page until there are more.
const (
	volumeColumns = "repeat(auto-fit, minmax(320px, 1fr))"
	targetColumns = "repeat(auto-fit, minmax(200px, 1fr))"
)

// cardSection is a titled grid of columns with a card for each of items, matched by key, and nothing without items. The cards come in one after another from first, the number of cards above. A card stays while its item changes: built anew, it would come in again and drop the press that holds it.
func cardSection[T any](title string, columns core.GridTracks, first func() int, items func() []T, key func(T) string, card func(cx *core.Scope, item func() T) core.Node) core.Node {
	return core.Show{When: func() bool { return len(items()) > 0 }, Then: func(cx *core.Scope) core.Node {
		above := core.Untracked(cx, first)
		return core.View{Style: core.Style{Gap: 10}, Children: []core.Node{
			kit.SectionTitleOf(kit.PaletteOf(cx), title),
			core.View{Role: core.RoleGroup, Label: title,
				Style: core.Style{Display: core.DisplayGrid, GridTemplateColumns: columns, Gap: 14},
				Children: []core.Node{core.Each(items, key, func(cx *core.Scope, item func() T, index func() int) core.Node {
					return kit.Appear{Entrance: kit.EnterRise, Delay: kit.StaggerDelay(above + core.Untracked(cx, index)), Style: core.Style{MinWidth: core.Pt(0)}, Children: []core.Node{card(cx, item)}}
				})}},
		}}
	}}
}

// startView is the page before a scan: the disks with how full they are, the quick folders, 选择其他文件夹 and 最近变化. Choosing any of them starts a scan. The disks are read again each time it shows, since their free space changes outside the app.
func startView(cx *core.Scope, lang string, s *State, files Files) core.Node {
	t := locales.In(lang)
	locs := store.Use(cx).Locations
	// The first read starts loading them; a later one shows what was read before while they load again.
	if core.Untracked(cx, func() bool { _, ok := locs.Get(); return ok }) {
		locs.Bump()
	}
	// The picker answers to this view's scope; once the view goes, an answer that did not come would leave 选择其他文件夹 disabled on the State, which outlives the page.
	cx.Cleanup(func() { s.Choosing.Set(false) })
	startup := new(core.Ref)
	cx.Effect(func() {
		v, ok := locs.Get()
		if !ok || s.arrive.Get() != nav.SpaceDisk {
			return
		}
		i := slices.IndexFunc(v.Volumes, func(v app.SpaceVolume) bool { return v.Startup })
		// The disk's card comes in with the answer that ran this effect, so it takes the focus after it.
		cx.AfterFunc(0, func() {
			if i >= 0 && s.atDisk(v.Volumes[i]) {
				startup.Focus()
			}
		})
	})
	return dropToScan(cx, lang, s, nil).On(cx, core.View{TestID: "space-start", Busy: func() bool { _, ok := locs.Get(); return !ok }, Style: core.Style{Gap: 22},
		Children: []core.Node{
			kit.ErrorLine{Text: func() string { return s.Err.Get().in(lang) }, TestID: "space-error"},
			core.Dynamic(func(cx *core.Scope) core.Node {
				pal := kit.PaletteOf(cx)
				volumes := func() []app.SpaceVolume { v, _ := locs.Get(); return v.Volumes }
				targets := func() []app.SpaceTarget { v, _ := locs.Get(); return v.Targets }
				return core.Group{
					cardSection(t.Disks(), volumeColumns, func() int { return 0 }, volumes, func(v app.SpaceVolume) string { return v.Path },
						func(cx *core.Scope, v func() app.SpaceVolume) core.Node {
							return volumeCard(cx, pal, lang, v, s, startup)
						}),
					cardSection(t.CommonLocations(), targetColumns, func() int { return len(volumes()) }, targets, func(t app.SpaceTarget) string { return t.Path },
						func(cx *core.Scope, target func() app.SpaceTarget) core.Node {
							return targetCard(pal, lang, core.Untracked(cx, target), func() string { v, _ := locs.Get(); return homeOf(v).Path }, s)
						}),
				}
			}),
			growthView(cx, lang, s, files),
		}})
}

// dropToScan has a view of the page scan the folder dragged onto it, unless a dialog holds the window, a scan runs or busy, when set, reports true.
func dropToScan(cx *core.Scope, lang string, s *State, busy func() bool) kit.FileDrop {
	stores := store.Use(cx)
	return kit.FileDrop{Can: func() bool {
		return s.CanDrop() && (stores == nil || !stores.Block.Blocked()) && (busy == nil || !busy())
	}, OnDrop: func(uris []string) {
		if refused := s.Drop(uris); refused != nil && stores != nil {
			stores.Toasts.ShowLater(store.Toast{Text: refused.in(lang)})
		}
	}, Radius: kit.RadiusCard}
}

// cardStyle is a start card's look (.space-card): the glass card as a button.
func cardStyle(pal kit.Palette) core.Style {
	return kit.Pressable(core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14, Padding: core.Symmetric(18, 20), CornerRadius: kit.RadiusCard,
		Background: pal.SurfaceCard, BorderWidth: 1, BorderColor: pal.BorderCard, Color: pal.Text, Cursor: core.CursorPointer,
		Hover:        &core.Style{Background: pal.CardHover},
		FocusVisible: kit.FocusRingOf(pal, 2, 2)}, 0.98)
}

// cardText is the column beside a card's tile: its title and what is under it.
func cardText(pal kit.Palette, title func() string, under ...core.Node) core.Node {
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 4},
		Children: append([]core.Node{kit.TextFunc(title, kit.FontCardTitle, kit.Semibold, pal.Text)}, under...)}
}

// cardLine is a line of a card's text, cut at its end.
func cardLine(text func() string, weight core.FontWeight, color core.Color) core.Text {
	return core.Text{ContentFunc: text, MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
		Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontFamily: kit.FontSans(), FontSize: kit.FontBody, FontWeight: weight, FontVariant: core.FontTabularNums, Color: color}}
}

// cardChevron ends a start card, which goes on to another view.
func cardChevron(pal kit.Palette) core.Node {
	return kit.Glyph{Name: "chevron-right", Size: 16, Color: pal.TextMuted}
}

// volumeCard is a disk: its tile (cyan for the startup disk, whose card startup refers to), name, free and total space, and how full it is, red from 90%.
func volumeCard(cx *core.Scope, pal kit.Palette, lang string, v func() app.SpaceVolume, s *State, startup *core.Ref) core.Node {
	t := locales.In(lang)
	usage := func() VolumeUsage { return UsageOf(lang, v()) }
	name := func() string { v := v(); return engmsg.Named(lang, v.Label, v.Name) }
	bar := core.View{AccessibilityElementsHidden: func() bool { return true },
		Style: core.Style{Height: core.Pt(8), Margin: core.Edges{Top: 6}, CornerRadius: kit.RadiusPill, Background: pal.ProgressTrack, Overflow: core.Hidden,
			Direction: core.Row},
		Children: []core.Node{core.View{StyleFunc: func() core.Style {
			u, fill := usage(), kit.ToneCyan
			if u.Share >= 0.9 {
				fill = kit.ToneRed
			}
			return core.Style{Width: core.Pct(float32(u.Share * 100)), Height: core.Pct(100), CornerRadius: kit.RadiusPill, Gradients: []core.Gradient{fill.Gradient()}}
		}}}}
	// The path is the card's key, and the disk the system runs from stays the same.
	at := core.Untracked(cx, v)
	tone := kit.ToneSlate
	var ref *core.Ref
	if at.Startup {
		tone, ref = kit.ToneCyan, startup
	}
	return core.View{Ref: ref, Role: core.RoleButton, LabelFunc: func() string {
		u := usage()
		return locales.In(lang).VolumeLabel(name(), u.Text, UsedText(lang, u.Share))
	}, TestID: "volume-" + at.Path,
		Style: cardStyle(pal),
		// The disk's used space is about what the scan will count, so the scan can say how far it is.
		OnPress: func(core.PressEvent) {
			v := core.Untracked(cx, v)
			s.Scan(ScanRequest{Path: v.Path, Name: v.Name, Label: v.Label, Expected: UsageOf(lang, v).Used})
		},
		Children: []core.Node{
			kit.IconTile{Tone: tone, Size: 42, GlyphSize: 22, Glyph: "volume", Radius: kit.RadiusCardIcon},
			cardText(pal, name, core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
				cardLine(func() string { return t.VolumeFree(format.Bytes(v().Free)) }, kit.Semibold, pal.Text),
				cardLine(func() string { return t.VolumeTotal(format.Bytes(v().Total)) }, kit.Regular, pal.TextMuted),
			}}, bar),
			core.View{Style: core.Style{FlexShrink: core.NoShrink, Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, Color: pal.Accent}, Children: []core.Node{
				kit.Text(t.Scan(), kit.FontBody, kit.Medium, core.CurrentColor), kit.Glyph{Name: "chevron-right", Size: 16, Color: core.CurrentColor}}},
		}}
}

// targetCard is a quick folder: its tile, name and path (~ for the home folder), the whole path in its tooltip.
func targetCard(pal kit.Palette, lang string, t app.SpaceTarget, home func() string, s *State) core.Node {
	g, ok := targetGlyphs[t.ID]
	if !ok {
		g.tone, g.glyph = kit.ToneSlate, "folder"
	}
	name := engmsg.Named(lang, t.Label, t.Name)
	where := func() string {
		if h := home(); h != t.Path {
			return format.Tilde(t.Path, h)
		}
		return t.Path
	}
	return core.View{Role: core.RoleButton, Label: name, Hint: t.Path, TestID: "target-" + t.ID, Style: cardStyle(pal),
		Tooltip: kit.TooltipOf(pal, t.Path),
		OnPress: func(core.PressEvent) { s.Scan(ScanRequest{Path: t.Path, Name: t.Name, Label: t.Label}) },
		Children: []core.Node{
			kit.IconTile{Tone: g.tone, Size: 42, GlyphSize: 22, Glyph: g.glyph, Radius: kit.RadiusCardIcon},
			cardText(pal, func() string { return name }, cardLine(where, kit.Regular, pal.TextMuted)),
			cardChevron(pal),
		}}
}

// homeOf is the user's home folder among the quick folders, zero while they are not known.
func homeOf(l app.SpaceLocations) app.SpaceTarget {
	for _, t := range l.Targets {
		if t.ID == "home" {
			return t
		}
	}
	return app.SpaceTarget{}
}
