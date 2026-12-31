package kit

import (
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

// Select chooses one of several values from a list it opens, where a Segmented of them would not fit on one line. It is as wide as Width, 180 points when 0, and shows the option's Sample before its label, in the field and in the list, or with ListSamples after it and in the list alone, for samples wider than the field has room for. Plain fills the field as the buttons are, without the border of a field to type in, for the rows of a page of settings.
type Select[T comparable] struct {
	Options  []Option[T]
	Value    func() T
	OnChange func(T)
	Disabled func() bool
	// Label names the field for assistive technology.
	Label       string
	ListSamples bool
	Plain       bool
	Width       core.Points
	TestID      string
}

// selectWidth is a Select's width unless it says otherwise.
const selectWidth core.Points = 180

// Render implements core.Node.
func (s Select[T]) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	open := core.NewSignal(cx, false)
	chosen := core.NewMemo(cx, func() int {
		if s.Value == nil {
			return -1
		}
		v := s.Value()
		return slices.IndexFunc(s.Options, func(o Option[T]) bool { return o.Value == v })
	})
	items := make([]base.SelectItem, len(s.Options))
	for i, o := range s.Options {
		items[i] = base.SelectItem{Value: strconv.Itoa(i), Title: o.Label}
	}
	label := func(o Option[T]) core.Text {
		return core.Text{Content: o.Label, MaxLines: 1, EllipsizeMode: core.EllipsizeTail, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}}
	}
	border := p.BorderDialog
	if p.HighContrast {
		border = p.BorderCard
	}
	// The field's look is on what the trigger holds, not on the trigger: base.Select places the list against that.
	field := core.View{StyleFunc: func() core.Style {
		st := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, MinHeight: core.Pt(34), Padding: core.Edges{Left: 12, Right: 10}, CornerRadius: 9, BorderWidth: 1, BorderColor: p.InputBorder, Background: p.InputBackground}
		if s.Plain {
			st.Background, st.BorderColor = p.SurfaceButtonGhost, core.Transparent
			if p.HighContrast {
				st.BorderColor = p.BorderCard
			}
		}
		if open.Get() {
			st.BorderColor = p.Accent
		}
		return st
	}, Children: []core.Node{
		core.Dynamic(func(*core.Scope) core.Node {
			i := chosen.Get()
			if i < 0 {
				return core.View{Style: core.Style{FlexGrow: 1}}
			}
			if s.ListSamples {
				return label(s.Options[i])
			}
			return core.Group{s.Options[i].Sample, label(s.Options[i])}
		}),
		Glyph{Name: "chevron-down", Size: 14, Color: p.TextSecondary},
	}}
	width := s.Width
	if width == 0 {
		width = selectWidth
	}
	return base.Select{Label: s.Label, TestID: s.TestID, Disabled: s.Disabled, Open: open.Get, OnOpenChange: func(v bool, _ base.Reason) { open.Set(v) },
		Items: func() []base.SelectItem { return items },
		Value: func() *string {
			if i := chosen.Get(); i >= 0 {
				v := strconv.Itoa(i)
				return &v
			}
			return nil
		},
		OnChange: func(v *string) {
			if v == nil || s.OnChange == nil {
				return
			}
			if i, err := strconv.Atoi(*v); err == nil && i < len(s.Options) {
				s.OnChange(s.Options[i].Value)
			}
		},
		Placement: core.PlaceBottom, Offset: 4, Margin: 8,
		RootStyle: core.Style{Width: core.Pt(width), MaxWidth: core.Pct(100), FlexShrink: core.Shrink(1), AlignSelf: core.AlignCenter},
		Style: core.Style{CornerRadius: 9, Color: p.Text, FontFamily: FontSans(), FontSize: FontBody, FontWeight: Medium, LineHeightMultiple: lineBox(FontBody), Cursor: core.CursorPointer,
			FocusVisible: FocusRingOf(p, 1, 0),
			Disabled:     &core.Style{Opacity: core.Alpha(0.45), Cursor: core.CursorDefault}},
		Trigger: field,
		PopupStyle: core.Style{MinWidth: core.Pt(width), Padding: core.All(5), CornerRadius: 10, Background: p.SurfaceCard, BorderWidth: 1, BorderColor: border,
			Color: p.Text, FontFamily: FontSans(), FontSize: FontBody, LineHeightMultiple: lineBox(FontBody), Shadows: []core.BoxShadow{shadow(8, 24, p.ShadowDialog)}},
		ListStyle: core.Style{MaxHeight: core.Pt(320)},
		ItemStyle: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, MinHeight: core.Pt(30), Padding: core.Symmetric(0, 8), CornerRadius: 6, Cursor: core.CursorPointer,
			Hover: &core.Style{Background: p.SurfaceRowHover}, Focus: &core.Style{Background: p.SurfaceRowHover},
			Selected: &core.Style{Color: p.Accent, FontWeight: Semibold}},
		RenderItem: func(e base.SelectEntry) core.Node {
			if e.Index < 0 || e.Index >= len(s.Options) {
				return nil
			}
			o := s.Options[e.Index]
			what := []core.Node{o.Sample, label(o)}
			if s.ListSamples {
				slices.Reverse(what)
			}
			return core.View{TestID: o.TestID, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, FlexGrow: 1}, Children: append(what,
				core.View{Style: core.Style{Width: core.Pt(14)}, Children: []core.Node{core.Show{When: func() bool { return chosen.Get() == e.Index }, Then: func(*core.Scope) core.Node {
					return Glyph{Name: "check", Size: 14, StrokeWidth: 2.4, Color: core.CurrentColor}
				}}}},
			)}
		},
	}
}
