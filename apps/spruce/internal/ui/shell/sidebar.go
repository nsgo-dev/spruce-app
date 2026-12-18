package shell

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/store"
)

// titleStrip is the height of the sidebar's top strip, where the traffic lights sit on macOS; it drags the window. The design's is max(the window controls' bottom, 30): the controls of the platform's title bar end above 30 points on macOS (about 23) and are on the right on Windows, so it is 30, while desktop.TitleBar reports the whole bar's height (32 on macOS), which would push the sidebar down.
const titleStrip core.Points = 30

// Sidebar is the app's sidebar: one entry per page in its group, the current one lit, the footer's two as bare glyphs. While an overlay or a dialog is open it fades to blockedOpacity, its entries disabled, and goes out of reach of assistive technology, so it does not look live while it takes no clicks.
type Sidebar struct {
	Nav   *nav.Navigator
	Block *store.Block
}

// blockedOpacity is how far the sidebar fades while an overlay or a dialog blocks it.
const blockedOpacity = 0.45

// Render implements core.Node.
func (s Sidebar) Render(cx *core.Scope) core.Node {
	p := kit.PaletteOf(cx)
	strip := core.View{Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn}, Style: core.Style{FlexShrink: core.NoShrink, Height: core.Pt(titleStrip)}}
	var body []core.Node
	var group []core.Node
	section := "-"
	flush := func() {
		if group != nil {
			body = append(body, core.View{Style: core.Style{Gap: 2}, Children: group})
		}
		group = nil
	}
	var footer []core.Node
	for _, r := range nav.Pages {
		m := r.Meta()
		if m.Footer {
			footer = append(footer, s.item(p, r, true))
			continue
		}
		if m.Section != section {
			flush()
			section = m.Section
			if section != "" {
				group = append(group, core.Text{Content: section, Style: core.Style{Padding: core.Edges{Left: 10, Right: 10, Bottom: 4},
					FontFamily: kit.FontFace(kit.Semibold), FontSize: kit.FontSection, FontWeight: kit.FaceWeight(kit.Semibold), LetterSpacingEm: kit.LetterSpacingSection,
					Color: p.TextSection}})
			}
		}
		group = append(group, s.item(p, r, false))
	}
	flush()
	scrollBody := core.Scroll{
		Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
		Children: []core.Node{
			core.View{Style: core.Style{Gap: 14, Padding: core.Edges{Bottom: 8}}, Children: body},
		},
	}
	children := []core.Node{
		strip,
		scrollBody,
		core.View{Style: core.Style{FlexShrink: core.NoShrink, Gap: 2, Padding: core.Edges{Top: 10},
			Borders: core.Edges{Top: 1}, BorderColor: p.BorderSubtle}, Children: footer},
	}
	return core.View{Role: core.RoleNavigation, Label: "Spruce", TestID: "sidebar",
		AccessibilityElementsHidden: s.Block.Blocked,
		StyleFunc: func() core.Style {
			st := core.Style{Width: core.Pt(kit.SidebarWidth), FlexShrink: core.NoShrink, Gap: 8, Padding: core.Edges{Left: 14, Right: 14, Bottom: 16},
				Background: p.SurfaceSidebar, Borders: core.Edges{Right: 1}, BorderColor: p.BorderSubtle}
			if !cx.Env().ReduceMotion() {
				st.Transition = core.Transition{Duration: 200 * time.Millisecond, Easing: core.Ease, Properties: core.TransitionOpacity}
			}
			if s.Block.Blocked() {
				st.Opacity = core.Alpha(blockedOpacity)
			}
			return st
		},
		Children: children}
}

// item is one page's entry: a 26-point tile, or in the footer an 18-point glyph, and the title.
func (s Sidebar) item(p kit.Palette, r nav.Route, footer bool) core.Node {
	m := r.Meta()
	// A drill-down view lights the page it belongs to.
	current := func() bool { cur := s.Nav.Current(); return cur == r || cur.Meta().Parent == r }
	var icon core.Node = kit.IconTile{Tone: m.Tone, Size: 24, GlyphSize: 14, Glyph: m.Glyph, StrokeWidth: 1.9}
	height, size, color := core.Points(35), kit.FontNav, p.TextNav
	if footer {
		icon = core.View{Style: core.Style{Margin: core.Symmetric(0, 4)}, Children: []core.Node{kit.Glyph{Name: m.Glyph, Size: 18, StrokeWidth: 1.8, DeferredColor: core.CurrentColor}}}
		height, size, color = 36, kit.FontNavFooter, p.TextNavFooter
	}
	return core.View{Role: core.RoleLink, Label: m.Title, TestID: "nav-" + string(r), Selected: current, Disabled: s.Block.Blocked,
		OnPress: func(core.PressEvent) { s.Nav.Go(r) },
		StyleFunc: func() core.Style {
			st := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, MinHeight: core.Pt(height), Padding: core.Symmetric(0, 10),
				CornerRadius: kit.RadiusNavItem, FontFamily: kit.FontSans, FontSize: size, Color: color, Cursor: core.CursorPointer,
				FocusVisible: kit.FocusRingOf(p, 2, 2),
				Disabled:     &core.Style{Cursor: core.CursorDefault}}
			if current() {
				st.FontFamily, st.FontWeight, st.Color, st.Background = kit.FontFace(kit.Semibold), kit.FaceWeight(kit.Semibold), p.Text, p.SurfaceNavActive
			} else {
				st.Hover = kit.HoverEntryOf(p)
			}
			// The highlight fades from the page left to the page opened, and the entry gives a little under a press.
			return kit.Pressable(st, 0.98)
		},
		Children: []core.Node{icon, core.Text{Content: m.Title}}}
}
