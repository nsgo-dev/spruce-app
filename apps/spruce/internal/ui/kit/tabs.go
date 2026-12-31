package kit

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

// Option is one choice of Tabs, a Segmented or a Select.
type Option[T comparable] struct {
	Value T
	Label string
	// Glyph is drawn before the label, by Tabs only.
	Glyph string
	// Sample shows what the choice looks like, before the label, by a Select only: at most 44 by 18 points.
	Sample core.Node
	TestID string
}

// Tabs switches what the page shows, and goes into Page.Tabs. To choose a value within the content, such as a filter, an order, a time range or a setting, use Segmented, or Select where its choices do not fit on one line.
type Tabs[T comparable] struct {
	Options  []Option[T]
	Value    func() T
	OnChange func(T)
	Label    string
}

// tabFit is how the tabs share a row: at their own widths from the left, then without their glyphs, then sharing the row evenly, their labels shrinking to fit.
type tabFit uint8

const (
	tabsWhole tabFit = iota
	tabsBare
	tabsEven
)

const (
	tabPadding core.Points = 15
	tabGap     core.Points = 2
	tabGlyph   core.Points = 16 + 6
)

// fit is how the tabs fit in width.
func (t Tabs[T]) fit(cx *core.Scope, width core.Points) tabFit {
	font := core.Font{Family: FontSans(), Size: FontBody * core.Points(cx.Env().FontScale()), Weight: Semibold}
	bare := tabGap * core.Points(len(t.Options)-1)
	var glyphs core.Points
	for _, o := range t.Options {
		// A point each, for the rounding of the laid out text.
		bare += core.Points(cx.MeasureText(o.Label, font).Width) + 2*tabPadding + 1
		if o.Glyph != "" {
			glyphs += tabGlyph
		}
	}
	switch {
	case width <= 0 || bare+glyphs <= width:
		return tabsWhole
	case bare <= width:
		return tabsBare
	}
	return tabsEven
}

// Render keeps the tab nodes mounted when a resize leaves room only for labels.
func (t Tabs[T]) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	width := core.NewSignal(cx, core.Points(0))
	fit := core.NewMemo(cx, func() tabFit { return t.fit(cx, width.Get()) })
	tabs := make([]core.Node, len(t.Options))
	for i, o := range t.Options {
		selected := func() bool { return t.Value != nil && t.Value() == o.Value }
		var content []core.Node
		if o.Glyph != "" {
			content = append(content, core.Show{When: func() bool { return fit.Get() == tabsWhole }, Then: func(*core.Scope) core.Node {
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
				st := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					Gap: 6, Height: core.Pt(38), Padding: core.Symmetric(0, tabPadding), Borders: core.Edges{Bottom: 2}, BorderColor: core.Transparent,
					FontFamily: FontSans(), FontWeight: Medium, FontSize: FontBody, Color: p.TextSecondary,
					Cursor: core.CursorPointer, FocusVisible: FocusRingOf(p, 2, 1)}
				if fit.Get() == tabsEven {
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
	return core.View{TestID: "section-tabs", Style: core.Style{MinWidth: core.Pt(0), Borders: core.Edges{Bottom: 1}, BorderColor: p.BorderSubtle},
		OnLayout: func(b core.Bounds) { width.Set(b.Size.Width) },
		Children: []core.Node{base.Tabs{Label: t.Label, Children: tabs, Style: core.Style{Direction: core.Row, MaxWidth: core.Pct(100), Gap: tabGap, MinWidth: core.Pt(0)}}}}
}

// Segmented chooses one of a few values within the page: a filter, an order, a time range, a setting. Assistive technology hears a radio group, whose arrow keys choose as they move. Tabs are for switching what the page shows.
type Segmented[T comparable] struct {
	Options  []Option[T]
	Value    func() T
	OnChange func(T)
	Disabled func() bool
	// Label names the group for assistive technology.
	Label  string
	TestID string
}

// Render implements core.Node.
func (s Segmented[T]) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	segments := make([]core.Node, len(s.Options))
	for i, o := range s.Options {
		selected := func() bool { return s.Value != nil && s.Value() == o.Value }
		segments[i] = base.Radio{Label: o.Label, TestID: o.TestID, Checked: selected, Disabled: s.Disabled,
			OnChange: func(bool) {
				if s.OnChange != nil {
					s.OnChange(o.Value)
				}
			},
			StyleFunc: func() core.Style { return segmentStyle(p, selected(), is(s.Disabled)) },
			Children:  []core.Node{core.Text{Content: o.Label}}}
	}
	track := core.Style{Direction: core.Row, AlignSelf: core.AlignStart, AlignItems: core.AlignCenter, Wrap: core.Wrap, MaxWidth: core.Pct(100), FlexShrink: core.Shrink(1), MinWidth: core.Pt(0),
		Gap: segmentGap, Padding: core.All(segmentInset), CornerRadius: 9, Background: p.SegmentTrack}
	if p.HighContrast {
		track.BorderWidth, track.BorderColor = 1, p.BorderCard
	}
	return base.RadioGroup{Label: s.Label, TestID: s.TestID, Children: segments, Style: track}
}

// Width is how wide the control is on one line, for a page that shows a Select in its place where that does not fit.
func (s Segmented[T]) Width(cx *core.Scope) core.Points {
	font := core.Font{Family: FontSans(), Size: FontBody * core.Points(cx.Env().FontScale()), Weight: Medium}
	w := core.Points(2*segmentInset + segmentGap*(len(s.Options)-1))
	for _, o := range s.Options {
		// A point each, for the rounding of the laid out text.
		w += core.Points(cx.MeasureText(o.Label, font).Width) + 2*segmentPadding + 1
	}
	return w
}

// The track's own padding, the gap between its segments and the padding beside a label.
const (
	segmentInset   = 3
	segmentGap     = 2
	segmentPadding = 10
)

// segmentStyle keeps the hit area and label width stable when selection moves.
func segmentStyle(p Palette, selected, disabled bool) core.Style {
	st := core.Style{MinHeight: core.Pt(29), Padding: core.Symmetric(0, segmentPadding), CornerRadius: 6, JustifyContent: core.JustifyCenter,
		FontFamily: FontSans(), FontWeight: Medium, FontSize: FontBody, Color: p.TextSecondary,
		Cursor: core.CursorPointer, FocusVisible: FocusRingOf(p, 2, 1)}
	switch {
	case selected:
		st.Background, st.Color = p.SegmentSelected, p.SegmentText
		st.Shadows = []core.BoxShadow{shadow(1, 2, core.RGBA(0x142b54, .10))}
	case !disabled:
		st.Hover = HoverEntryOf(p)
	}
	if disabled {
		st.Cursor = core.CursorDefault
		return st
	}
	return Pressable(st, .98)
}
