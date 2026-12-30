package kit

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/nav"
)

// titleStrip is the height of the sidebar's top strip, where the traffic lights sit on macOS; it drags the window. The design's is max(the window controls' bottom, 30): the controls of the platform's title bar end above 30 points on macOS (about 23) and are on the right on Windows, so it is 30, while desktop.TitleBar reports the whole bar's height (32 on macOS), which would push the sidebar down.
const titleStrip core.Points = 30

type Navigation struct {
	Nav         *nav.Navigator
	Blocked     func() bool
	MonitorOnly bool
}

// blockedOpacity is how far the sidebar fades while an overlay or a dialog blocks it.
const blockedOpacity = 0.45

// Render implements core.Node.
func (s Navigation) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	strip := core.View{Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn}, Style: core.Style{FlexShrink: core.NoShrink, Height: core.Pt(titleStrip)}}
	var body []core.Node
	var group []core.Node
	section := nav.Section("-")
	flush := func() {
		if group != nil {
			body = append(body, core.View{Style: core.Style{Gap: 2}, Children: group})
		}
		group = nil
	}
	var footer []core.Node
	for _, r := range nav.Pages {
		if s.MonitorOnly && !r.IsLiveHardware() {
			continue
		}
		m := r.Meta()
		if m.Footer {
			footer = append(footer, s.item(cx, p, r, true))
			continue
		}
		if m.Section != section {
			flush()
			section = m.Section
			if section != "" {
				group = append(group, core.Text{ContentFunc: func() string { return m.Section.Title(cx) }, Style: core.Style{Padding: core.Edges{Left: 10, Right: 10, Bottom: 4},
					FontFamily: FontSans(), FontSize: FontSection, FontWeight: Semibold, LetterSpacingEm: LetterSpacingSection,
					Color: p.TextSection}})
			}
		}
		group = append(group, s.item(cx, p, r, false))
	}
	flush()
	scrollBody := core.Scroll{
		Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
		Children: []core.Node{
			core.View{Style: core.Style{Gap: 11, Padding: core.Edges{Bottom: 8}}, Children: body},
		},
	}
	children := []core.Node{
		strip,
		scrollBody,
		core.View{Style: core.Style{FlexShrink: core.NoShrink, Gap: 2, Padding: core.Edges{Top: 10},
			Borders: core.Edges{Top: 1}, BorderColor: p.BorderSubtle}, Children: footer},
	}
	return core.View{Role: core.RoleNavigation, Label: "Spruce", TestID: "sidebar",
		AccessibilityElementsHidden: s.Blocked,
		StyleFunc: func() core.Style {
			st := core.Style{Width: core.Pt(SidebarWidth), FlexShrink: core.NoShrink, Gap: 8, Padding: core.Edges{Left: 14, Right: 14, Bottom: 16},
				Background: p.SurfaceSidebar, Borders: core.Edges{Right: 1}, BorderColor: p.BorderSubtle}
			if !cx.Env().ReduceMotion() {
				st.Transition = core.Transition{Duration: 200 * time.Millisecond, Easing: core.Ease, Properties: core.TransitionOpacity}
			}
			if s.Blocked() {
				st.Opacity = core.Alpha(blockedOpacity)
			}
			return st
		},
		Children: children}
}

// item is one page's entry: a 26-point tile, or in the footer an 18-point glyph, and the title.
func (s Navigation) item(cx *core.Scope, p Palette, r nav.Route, footer bool) core.Node {
	m := r.Meta()
	title := func() string { return r.Title(cx) }
	// A drill-down view lights the page it belongs to.
	current := func() bool { cur := s.Nav.Current(); return cur == r || cur.Meta().Parent == r }
	var icon core.Node = IconTile{Tone: m.Tone, Size: 21, GlyphSize: 13, Glyph: m.Glyph, StrokeWidth: 1.9}
	height, size, color := core.Points(32), FontNav, p.TextNav
	if footer {
		icon = core.View{Style: core.Style{Margin: core.Symmetric(0, 4)}, Children: []core.Node{Glyph{Name: m.Glyph, Size: 18, StrokeWidth: 1.8, Color: core.CurrentColor}}}
		height, size, color = 36, FontNavFooter, p.TextNavFooter
	}
	return core.View{Role: core.RoleLink, LabelFunc: title, TestID: "nav-" + string(r), Selected: current, Disabled: s.Blocked,
		OnPress: func(core.PressEvent) { s.Nav.Go(r) },
		StyleFunc: func() core.Style {
			st := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, MinHeight: core.Pt(height), Padding: core.Symmetric(0, 10),
				CornerRadius: RadiusNavItem, FontFamily: FontSans(), FontSize: size, Color: color, Cursor: core.CursorPointer,
				FocusVisible: FocusRingOf(p, 2, 2),
				Disabled:     &core.Style{Cursor: core.CursorDefault}}
			if current() {
				st.FontFamily, st.FontWeight, st.Color, st.Background = FontSans(), Semibold, p.Text, p.SurfaceNavActive
			} else {
				st.Hover = HoverEntryOf(p)
			}
			// The highlight fades from the page left to the page opened, and the entry gives a little under a press.
			return Pressable(st, 0.98)
		},
		// A name too long for the sidebar wraps, and the entry grows with it.
		Children: []core.Node{icon, core.Text{ContentFunc: title, Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}}}}
}
