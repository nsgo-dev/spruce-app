package kit

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

// Option is one choice of Tabs or Chips.
type Option[T comparable] struct {
	Value  T
	Label  string
	Glyph  string
	TestID string
}

// Tabs switches page sections. Compact is for local controls such as a chart's time range.
type Tabs[T comparable] struct {
	Options  []Option[T]
	Value    func() T
	OnChange func(T)
	Label    string
	Compact  bool
	Fill     bool
}

// Render keeps the tab nodes mounted when a resize leaves room only for labels.
func (t Tabs[T]) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	icons := core.NewSignal(cx, true)
	tabs := make([]core.Node, len(t.Options))
	for i, o := range t.Options {
		selected := func() bool { return t.Value != nil && t.Value() == o.Value }
		var content []core.Node
		if o.Glyph != "" {
			content = append(content, core.Show{When: icons.Get, Then: func(*core.Scope) core.Node {
				return Glyph{Name: o.Glyph, Size: 16, Color: core.CurrentColor}
			}})
		}
		content = append(content, core.Text{Content: o.Label, MaxLines: 1, AdjustsFontSizeToFit: true, MinimumFontScale: .78, Style: core.Style{MinWidth: core.Pt(0), FlexShrink: core.Shrink(1)}})
		tabs[i] = base.Tab{Label: o.Label, TestID: o.TestID, Selected: selected,
			OnPress: func(core.PressEvent) {
				if t.OnChange != nil && !selected() {
					t.OnChange(o.Value)
				}
			},
			StyleFunc: func() core.Style {
				if t.Compact {
					return SegmentStyle(p, selected())
				}
				st := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					Gap: 6, Height: core.Pt(38), Padding: core.Symmetric(0, 15), Borders: core.Edges{Bottom: 2}, BorderColor: core.Transparent,
					FontFamily: FontSans(), FontWeight: Medium, FontSize: FontBody, Color: p.TextSecondary,
					Cursor: core.CursorPointer, FocusVisible: FocusRingOf(p, 2, 1)}
				if t.Fill {
					st.FlexGrow, st.FlexBasis, st.MinWidth, st.Padding = 1, core.Pt(0), core.Pt(0), core.Symmetric(0, 2)
				}
				if selected() {
					st.Color, st.BorderColor = p.Accent, p.Accent
					st.FontFamily, st.FontWeight = FontSans(), Semibold
				} else {
					st.Hover = &core.Style{Background: p.SurfaceBanner, Color: p.Text, BorderColor: p.BorderCard}
				}
				return st
			}, Children: content}
	}
	if t.Compact {
		return base.Tabs{Label: t.Label, Children: tabs, Style: SegmentTrack(p)}
	}
	return core.View{TestID: "section-tabs", Style: core.Style{MinWidth: core.Pt(0), Margin: core.Edges{Bottom: 10}, Borders: core.Edges{Bottom: 1}, BorderColor: p.BorderSubtle},
		OnLayout: func(b core.Bounds) { icons.Set(!t.Fill || b.Size.Width >= core.Points(len(t.Options))*88) },
		Children: []core.Node{base.Tabs{Label: t.Label, Children: tabs, Style: core.Style{Direction: core.Row, Wrap: core.Wrap, MaxWidth: core.Pct(100), Gap: 2, MinWidth: core.Pt(0)}}}}
}

// SegmentTrack groups mutually exclusive choices within the current page.
func SegmentTrack(p Palette) core.Style {
	return core.Style{Direction: core.Row, AlignSelf: core.AlignStart, AlignItems: core.AlignCenter, Wrap: core.Wrap, Gap: 2, Padding: core.All(3), CornerRadius: 9, Background: p.SurfaceBanner}
}

// SegmentStyle keeps the hit area and label width stable when selection moves.
func SegmentStyle(p Palette, selected bool) core.Style {
	st := core.Style{MinHeight: core.Pt(29), Padding: core.Symmetric(0, 10), CornerRadius: 6, JustifyContent: core.JustifyCenter,
		FontFamily: FontSans(), FontWeight: Medium, FontSize: FontBody, Color: p.TextSecondary,
		Cursor: core.CursorPointer, FocusVisible: FocusRingOf(p, 2, 1)}
	if selected {
		st.Background, st.Color = p.SurfaceCard, p.Accent
		st.Shadows = []core.BoxShadow{shadow(1, 2, core.RGBA(0x142b54, .10))}
	} else {
		st.Hover = HoverEntryOf(p)
	}
	return Pressable(st, .98)
}

// Chips filters or sorts a list without switching pages.
type Chips[T comparable] struct {
	Options  []Option[T]
	Value    func() T
	OnChange func(T)
	Label    string
}

func (c Chips[T]) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	chips := make([]core.Node, len(c.Options))
	for i, o := range c.Options {
		selected := func() bool { return c.Value != nil && c.Value() == o.Value }
		chips[i] = core.View{Role: core.RoleButton, Label: o.Label, TestID: o.TestID, Pressed: selected,
			OnPress: func(core.PressEvent) {
				if c.OnChange != nil && !selected() {
					c.OnChange(o.Value)
				}
			},
			StyleFunc: func() core.Style { return SegmentStyle(p, selected()) },
			Children:  []core.Node{core.Text{Content: o.Label}}}
	}
	return core.View{Role: core.RoleToolbar, Label: c.Label, Style: SegmentTrack(p), Children: chips}
}
