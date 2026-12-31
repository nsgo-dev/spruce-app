package kit

import (
	"cmp"

	"github.com/nsgo-dev/nsgo/core"
)

// ButtonVariant is a button's look.
type ButtonVariant uint8

// ButtonVariant distinguishes primary actions from links and destructive confirmations.
const (
	ButtonGhost ButtonVariant = iota
	ButtonLight
	ButtonAccent
	ButtonDanger
	ButtonLink
)

// Button is a text button, with an optional glyph before its text. TextFunc, when set, replaces Text as it changes (a pending action's "等待授权…"). Busy disables it and tells assistive technology it works; Label replaces its text for assistive technology. Large is for dialog and page actions. A ButtonLink is accent blue, as every text that acts is; Quiet makes it grey, for the ways back and for undoing a choice, which must not compete with what the page is for.
type Button struct {
	Text      string
	TextFunc  func() string
	Variant   ButtonVariant
	Glyph     string
	Disabled  func() bool
	Busy      func() bool
	OnPress   func()
	Ref       *core.Ref
	Label     string
	TestID    string
	Large     bool
	Quiet     bool
	Tooltip   string
	FullWidth bool
	// strong is the weight of a toast's action.
	strong bool
}

// buttonStyle is a variant's look in palette p.
func buttonStyle(p Palette, v ButtonVariant, large bool) core.Style {
	st := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 6,
		FontFamily: FontSans(), FontSize: FontBody, Cursor: core.CursorPointer, FlexShrink: core.NoShrink,
		// A text longer than its row wraps inside the button instead of running out of the card.
		MaxWidth: core.Pct(100), TextAlign: core.TextAlignCenter,
		FocusVisible: FocusRingOf(p, 2, 2)}
	switch v {
	case ButtonGhost:
		st.MinHeight, st.Padding, st.CornerRadius = core.Pt(38), core.Symmetric(0, 15), 9
		st.Background, st.Color = p.SurfaceButtonGhost, p.Text
		if p.HighContrast {
			st.BorderWidth, st.BorderColor = 1, p.BorderCard
		}
		st.Hover = &core.Style{Color: p.TextLinkHover}
		st.Disabled = &core.Style{Opacity: core.Alpha(0.45), Cursor: core.CursorDefault, Color: p.Text}
	case ButtonLight, ButtonDanger:
		st.MinHeight, st.Padding, st.CornerRadius = core.Pt(46), core.Symmetric(0, 28), 10
		st.FontSize, st.FontFamily, st.FontWeight = FontCardTitle, FontSans(), Bold
		st.Background, st.Color = p.ButtonLightBackground, p.ButtonLightText
		st.Hover = hoverFilled(0.92)
		if v == ButtonDanger {
			st.Background, st.Color = 0, p.ButtonDangerText
			if p.HighContrast {
				st.Background = p.DangerFill
			} else {
				st.Gradients = []core.Gradient{GradientDanger()}
			}
			st.Hover = hoverFilled(1.08)
		}
		st.Disabled = &core.Style{Opacity: core.Alpha(0.6), Cursor: core.CursorDefault}
	case ButtonAccent:
		st.MinHeight, st.Padding, st.CornerRadius = core.Pt(32), core.Symmetric(0, 14), 8
		st.FontFamily, st.FontWeight, st.Color = FontSans(), Semibold, p.RunButtonText
		st.Gradients = []core.Gradient{GradientAccent()}
		st.Hover = hoverFilled(1.08)
		st.Disabled = &core.Style{Opacity: core.Alpha(0.6), Cursor: core.CursorDefault}
	case ButtonLink:
		st.Padding, st.Color, st.FontWeight = core.Symmetric(2, 4), p.Accent, Medium
		st.Hover = &core.Style{Color: p.TextLinkHover}
		st.Disabled = &core.Style{Opacity: core.Alpha(0.45), Cursor: core.CursorDefault, Color: p.Accent}
	}
	if large && v == ButtonAccent {
		st.MinHeight, st.MinWidth, st.FontSize = core.Pt(38), core.Pt(104), FontSubheading
	}
	if large && (v == ButtonGhost || v == ButtonLight || v == ButtonDanger) {
		st.MinHeight, st.Padding, st.CornerRadius, st.FontSize = core.Pt(46), core.Symmetric(0, 24), 10, FontCardTitle
	}
	if v == ButtonLink {
		// A link dims while held instead of shrinking: it sits in running text.
		st.Transition = pressTransition
		st.Active = &core.Style{Opacity: core.Alpha(0.6)}
		return st
	}
	return Pressable(st, 0.97)
}

func is(fn func() bool) bool { return fn != nil && fn() }

// Render implements core.Node.
func (b Button) Render(cx *core.Scope) core.Node {
	return b.render(PaletteOf(cx), nil)
}

func (b Button) render(p Palette, tip core.Node) core.Node {
	st := buttonStyle(p, b.Variant, b.Large)
	if b.Quiet {
		st.Color, st.FontWeight, st.Disabled.Color = p.TextSecondary, Regular, p.TextSecondary
	}
	if b.strong {
		st.FontWeight = Semibold
	}
	if b.FullWidth {
		st.AlignSelf = core.AlignStretch
	}
	text := core.Text{Content: b.Text, ContentFunc: b.TextFunc, Style: core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}}
	var children []core.Node
	if b.Glyph != "" {
		children = append(children, Glyph{Name: b.Glyph, Size: 16, Color: core.CurrentColor})
	}
	children = append(children, text)
	disabled := func() bool { return is(b.Disabled) || is(b.Busy) }
	if b.Tooltip != "" {
		tip = TooltipOf(p, b.Tooltip)
	}
	return core.View{Role: core.RoleButton, Label: b.Label, TestID: b.TestID, Ref: b.Ref, Style: st, Tooltip: tip,
		Disabled: disabled, Busy: b.Busy,
		OnPress: func(core.PressEvent) {
			if b.OnPress != nil && !disabled() {
				b.OnPress()
			}
		},
		Children: children}
}

// Reread is the button that reads the page again, last in its header (PageHeader.Reread). Its tooltip is the shortcut of the menu's item for it, so OnPress must be the page's nav.Commands.Refresh.
type Reread struct {
	Text     string
	TextFunc func() string
	Disabled func() bool
	Busy     func() bool
	OnPress  func()
	TestID   string
	// Reason is why it is disabled, the button's name and tooltip in place of the shortcut.
	Reason string
	// Hint, when set, is the tooltip in place of the shortcut, for a button that does something else meanwhile.
	Hint func() string
	Ref  *core.Ref
}

// Render implements core.Node.
func (r Reread) Render(cx *core.Scope) core.Node {
	b := Button{Variant: ButtonGhost, Text: r.Text, TextFunc: r.TextFunc, Disabled: r.Disabled, Busy: r.Busy, OnPress: r.OnPress, Ref: r.Ref, TestID: r.TestID, Label: r.Reason, Tooltip: r.Reason}
	if r.Reason != "" {
		return b
	}
	shortcut, p := cx.KeyLabel("mod+r"), PaletteOf(cx)
	return b.render(p, TooltipFunc(p, func() string {
		if r.Hint != nil {
			return cmp.Or(r.Hint(), shortcut)
		}
		return shortcut
	}))
}

// Tooltip is the small dark label a view shows on hover (a View's Tooltip), such as a shortened path's whole text.
func Tooltip(s string) core.Node {
	return core.View{Style: core.Style{MaxWidth: core.Pt(tooltipWidth), Padding: core.Symmetric(4, 8), CornerRadius: 6, Background: core.RGBA(0x1a1030, 0.92)},
		Children: []core.Node{Text(s, FontSmall, Regular, ColorText)}}
}

// IconButton is a 30-point round button showing only a glyph (.icon-button), such as 在访达中显示; Label names it for assistive technology and its tooltip. GlyphFunc and LabelFunc take their place on a button that says what it does next.
type IconButton struct {
	Glyph     string
	Label     string
	GlyphFunc func() string
	LabelFunc func() string
	Disabled  func() bool
	OnPress   func()
	TestID    string
}

// Render implements core.Node.
func (b IconButton) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	tip := TooltipOf(p, b.Label)
	if b.LabelFunc != nil {
		tip = TooltipFunc(p, b.LabelFunc)
	}
	var glyph core.Node = Glyph{Name: b.Glyph, Size: 16, Color: core.CurrentColor}
	if b.GlyphFunc != nil {
		glyph = core.Dynamic(func(*core.Scope) core.Node { return Glyph{Name: b.GlyphFunc(), Size: 16, Color: core.CurrentColor} })
	}
	return core.View{Role: core.RoleButton, Label: b.Label, LabelFunc: b.LabelFunc, TestID: b.TestID, Tooltip: tip, Disabled: b.Disabled,
		Style: Pressable(core.Style{Width: core.Pt(30), Height: core.Pt(30), FlexShrink: core.NoShrink, CornerRadius: 15, AlignItems: core.AlignCenter,
			JustifyContent: core.JustifyCenter, Color: p.TextSecondary, Cursor: core.CursorPointer, FocusVisible: FocusRingOf(p, 2, 2),
			Hover:    &core.Style{Background: p.SurfaceButtonGhost, Color: p.Text},
			Disabled: &core.Style{Opacity: core.Alpha(0.45), Cursor: core.CursorDefault}}, 0.9),
		OnPress: func(core.PressEvent) {
			if b.OnPress != nil && !is(b.Disabled) {
				b.OnPress()
			}
		},
		Children: []core.Node{glyph}}
}
