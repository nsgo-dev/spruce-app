package kit

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/shared/locales"
)

// titleStrip is the height of the sidebar's top strip, where the traffic lights sit on macOS; it drags the window. The design's is max(the window controls' bottom, 30): the controls of the platform's title bar end above 30 points on macOS (about 23) and are on the right on Windows, so it is 30, while desktop.TitleBar reports the whole bar's height (32 on macOS), which would push the sidebar down.
const titleStrip core.Points = 30

// Navigation is the sidebar's list of pages. Notice, when set, stays in sight above the footer's entries whatever the list is scrolled to.
type Navigation struct {
	Nav         *nav.Navigator
	Blocked     func() bool
	MonitorOnly bool
	Notice      core.Node
}

// blockedOpacity is how far the sidebar fades while an overlay or a dialog blocks it.
const blockedOpacity = 0.45

// Render implements core.Node.
func (s Navigation) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	compact := core.NewSignal(cx, false)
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
			footer = append(footer, s.item(cx, p, r, compact.Get, true))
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
		if r.Reading() {
			if r == nav.CPU {
				group = append(group, s.readings(cx, p, compact.Get))
			}
			continue
		}
		group = append(group, s.item(cx, p, r, compact.Get, false))
	}
	flush()
	scrollBody := core.Scroll{
		Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
		Children: []core.Node{
			core.View{StyleFunc: func() core.Style {
				if compact.Get() {
					return core.Style{Gap: 8, Padding: core.Edges{Bottom: 4}}
				}
				return core.Style{Gap: 14, Padding: core.Edges{Bottom: 8}}
			}, Children: body},
		},
	}
	children := []core.Node{
		strip,
		core.View{Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn}, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 9, Padding: core.Edges{Left: 9, Top: 4, Bottom: 12}}, Children: []core.Node{
			Logo(29),
			Text("Spruce", 18, Bold, p.Text),
		}},
		scrollBody,
	}
	if s.Notice != nil {
		children = append(children, s.Notice)
	}
	children = append(children, core.View{Style: core.Style{FlexShrink: core.NoShrink, Gap: 2, Padding: core.Edges{Top: 10},
		Borders: core.Edges{Top: 1}, BorderColor: p.BorderSubtle}, Children: footer})
	return core.View{Role: core.RoleNavigation, Label: "Spruce", TestID: "sidebar",
		AccessibilityElementsHidden: s.Blocked,
		OnLayout:                    func(b core.Bounds) { compact.Set(!s.MonitorOnly && b.Size.Height < 760) },
		StyleFunc: func() core.Style {
			st := core.Style{Width: core.Pt(SidebarWidth), FlexShrink: core.NoShrink, Gap: 8, Padding: core.Edges{Left: 12, Right: 12, Bottom: 16},
				Background: p.SurfaceSidebar, Borders: core.Edges{Right: 1}, BorderColor: p.BorderSubtle}
			if compact.Get() {
				st.Gap = 4
				st.Padding.Bottom = 8
			}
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

// item is one page's entry: a line icon and a title.
func (s Navigation) item(cx *core.Scope, p Palette, r nav.Route, compact func() bool, footer bool) core.Node {
	m := r.Meta()
	// A drill-down view lights the page it belongs to.
	current := func() bool { cur := s.Nav.Current(); return cur == r || cur.Meta().Parent == r }
	icon := Glyph{Name: m.Glyph, Size: 18, StrokeWidth: 1.75, Color: core.CurrentColor}
	size, color := FontNav, p.TextNav
	if footer {
		size, color = FontNavFooter, p.TextNavFooter
	}
	return core.View{Role: core.RoleLink, LabelFunc: func() string { return r.Title(cx) }, TestID: "nav-" + string(r), Selected: current, Disabled: s.Blocked,
		OnPress: func(core.PressEvent) { s.Nav.Go(r) },
		StyleFunc: func() core.Style {
			height := core.Points(34)
			if compact() {
				height = 29
			}
			st := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, MinHeight: core.Pt(height), Padding: core.Symmetric(0, 10),
				CornerRadius: RadiusNavItem, FontFamily: FontSans(), FontSize: size, Color: color, Cursor: core.CursorPointer,
				FocusVisible: FocusRingOf(p, 2, 2),
				Disabled:     &core.Style{Cursor: core.CursorDefault}}
			if current() {
				st.FontFamily, st.FontWeight, st.Color, st.Background = FontSans(), Semibold, p.Accent, p.SurfaceNavActive
			} else {
				st.Hover = HoverEntryOf(p)
			}
			// The highlight fades from the page left to the page opened, and the entry gives a little under a press.
			return Pressable(st, 0.98)
		},
		Children: []core.Node{icon, core.Text{ContentFunc: func() string { return r.Title(cx) }, Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}}}}
}

// HardwareReading is the current figure of a page's tile in the sidebar. Glyph takes the place of the page's own where the figure is of another kind, such as a temperature on 能耗, Hint is the tile's tooltip, for a figure that needs one, and Level colors the figure.
type HardwareReading struct {
	Value, Glyph, Hint string
	Level              Level
}

// HardwareValues are the figures of the tiles that have one.
type HardwareValues map[nav.Route]HardwareReading

var HardwareValuesKey = core.NewKey[*core.Signal[HardwareValues]]("spruce.hardware.values", nil)

// readings are the tiles of the pages with a figure (nav.Route.Reading), two in a row. A tile is always announced as what its page is called.
func (s Navigation) readings(cx *core.Scope, p Palette, compact func() bool) core.Node {
	values := HardwareValuesKey.Use(cx)
	tile := func(r nav.Route) core.Node {
		selected := func() bool { return s.Nav.Current() == r }
		reading := func() HardwareReading {
			if values == nil {
				return HardwareReading{}
			}
			return values.Get()[r]
		}
		label := func() string {
			title, m := r.Title(cx), locales.For(cx)
			if values == nil {
				return title
			}
			if v := reading().Value; v != "" {
				return m.NavReading(title, v)
			}
			return m.NavNoReading(title)
		}
		glyph := core.NewMemo(cx, func() string {
			if name := reading().Glyph; name != "" {
				return name
			}
			return r.Meta().Glyph
		})
		hint := core.NewMemo(cx, func() string { return reading().Hint })
		level := core.NewMemo(cx, func() Level { return reading().Level })
		content := core.Dynamic(func(*core.Scope) core.Node {
			tint, ink := p.TextSecondary, p.Text
			if selected() {
				tint, ink = p.Accent, p.Accent
			}
			// The level colors the page's sign with its figure; the caption stays as quiet as its neighbors'.
			sign := tint
			switch level.Get() {
			case LevelWarning:
				sign, ink = p.Warning, p.Warning
			case LevelCritical:
				sign, ink = p.Danger, p.Danger
			}
			caption := TextFunc(func() string { return r.TileTitle(cx) }, FontSmall, Medium, tint)
			caption.MaxLines = 1
			caption.Style.MinWidth, caption.Style.FlexShrink = core.Pt(0), core.Shrink(1)
			caption.AdjustsFontSizeToFit, caption.MinimumFontScale = true, .8
			head := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5, MinHeight: core.Pt(16)}, Children: []core.Node{core.Dynamic(func(*core.Scope) core.Node { return Glyph{Name: glyph.Get(), Size: 15, Color: sign} }), caption}}
			if values == nil {
				return head
			}
			size := FontSubheading
			if r == nav.Network || r == nav.Energy {
				// A rate needs the room, and its neighbor in the row goes with it.
				size = FontSmall
			}
			text := Tabular(TextFunc(func() string {
				if v := reading().Value; v != "" {
					return v
				}
				return "—"
			}, size, Semibold, ink))
			text.MaxLines = 1
			return core.View{Style: core.Style{Gap: 1}, Children: []core.Node{head, core.View{Style: core.Style{MinHeight: core.Pt(18), JustifyContent: core.JustifyCenter}, Children: []core.Node{text}}}}
		})
		return core.View{TestID: "nav-" + string(r), Role: core.RoleLink, LabelFunc: label, AccessibilityDescriptionFunc: hint.Get, Selected: selected, Disabled: s.Blocked, OnPress: func(core.PressEvent) { s.Nav.Go(r) },
			Tooltip: core.Show{When: func() bool { return hint.Get() != "" }, Then: func(*core.Scope) core.Node { return TooltipFunc(p, hint.Get) }},
			StyleFunc: func() core.Style {
				h := core.Points(58)
				if compact() {
					h = 48
				}
				st := core.Style{Height: core.Pt(h), FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0), JustifyContent: core.JustifyCenter, Padding: core.Symmetric(0, 10), CornerRadius: 10, Background: p.SurfaceCard, BorderColor: p.BorderCard, BorderWidth: 1, Cursor: core.CursorPointer, FocusVisible: FocusRingOf(p, 2, 1), Disabled: &core.Style{Cursor: core.CursorDefault}}
				if selected() {
					st.Background = p.SurfaceNavActive
					st.BorderColor = p.Accent
				} else {
					st.Hover = HoverEntryOf(p)
				}
				return Pressable(st, .98)
			}, Children: []core.Node{content}}
	}
	pair := func(a, b nav.Route) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{tile(a), tile(b)}}
	}
	// The group's gap and this margin put 8 points between the tiles and the row after them.
	return core.View{TestID: "hardware-nav", Style: core.Style{Gap: 6, Margin: core.Edges{Bottom: 6}}, Children: []core.Node{pair(nav.CPU, nav.Memory), pair(nav.GPU, nav.Disk), pair(nav.Network, nav.Energy)}}
}
