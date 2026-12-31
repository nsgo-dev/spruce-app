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
		if m.Section == nav.CPU.Meta().Section {
			if r == nav.CPU {
				group = append(group, s.hardware(cx, p, compact.Get))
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
		core.View{Style: core.Style{FlexShrink: core.NoShrink, Gap: 2, Padding: core.Edges{Top: 10},
			Borders: core.Edges{Top: 1}, BorderColor: p.BorderSubtle}, Children: footer},
	}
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

// HardwareReading holds the current readings in the navigation rail.
type HardwareReading struct{ Label, Value, Glyph string }
type HardwareValues map[nav.Route]HardwareReading

var HardwareValuesKey = core.NewKey[*core.Signal[HardwareValues]]("spruce.hardware.values", nil)

func (s Navigation) hardware(cx *core.Scope, p Palette, compact func() bool) core.Node {
	values := HardwareValuesKey.Use(cx)
	tile := func(r nav.Route) core.Node {
		meta := r.Meta()
		selected := func() bool { return s.Nav.Current() == r }
		content := core.Dynamic(func(*core.Scope) core.Node {
			tint := p.TextSecondary
			ink := p.Text
			if selected() {
				tint = p.Accent
				ink = p.Accent
			}
			title := func() string {
				if values != nil {
					if label := values.Get()[r].Label; label != "" {
						return label
					}
				}
				return r.Title(cx)
			}
			glyph := core.NewMemo(cx, func() string {
				if values != nil {
					if name := values.Get()[r].Glyph; name != "" {
						return name
					}
				}
				return meta.Glyph
			})
			captionText := TextFunc(title, 12, Medium, tint)
			captionText.MaxLines = 1
			captionText.Style.MinWidth, captionText.Style.FlexShrink = core.Pt(0), core.Shrink(1)
			captionText.AdjustsFontSizeToFit, captionText.MinimumFontScale = true, .8
			caption := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5}, Children: []core.Node{core.Dynamic(func(*core.Scope) core.Node { return Glyph{Name: glyph.Get(), Size: 15, Color: tint} }), captionText}}
			if values == nil {
				return caption
			}
			text := Tabular(TextFunc(func() string {
				if v := values.Get()[r].Value; v != "" {
					return v
				}
				return "—"
			}, 14, Semibold, ink))
			if r == nav.Network || r == nav.Energy {
				text.Style.FontSize = 12
			}
			text.MaxLines = 1
			return core.View{Style: core.Style{Gap: 2}, Children: []core.Node{caption, text}}
		})
		return core.View{TestID: "nav-" + string(r), Role: core.RoleLink, LabelFunc: func() string { return r.Title(cx) }, Selected: selected, Disabled: s.Blocked, OnPress: func(core.PressEvent) { s.Nav.Go(r) }, StyleFunc: func() core.Style {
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
	return core.View{TestID: "hardware-nav", Style: core.Style{Gap: 6}, Children: []core.Node{pair(nav.CPU, nav.Memory), pair(nav.GPU, nav.Disk), pair(nav.Network, nav.Energy), s.item(cx, p, nav.Connections, compact, false), s.item(cx, p, nav.About, compact, false)}}
}
