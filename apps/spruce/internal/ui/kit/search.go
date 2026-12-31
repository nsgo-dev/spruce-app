package kit

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/shared/locales"
)

// SearchField is the round field that filters a list, with a button that clears it while it holds a text, and the keys it takes while the keyboard is in it: Escape clears what was typed, and with OnMove ↑ and ↓ move through the list. An Escape in an empty field goes to OnEscape, or is left to the page without one.
//
// A search over the whole page goes into Page.Toolbar, where it never scrolls away; one over the list of a card sits at the top of that card. The menu's 查找 focuses it (nav.Commands.Find).
type SearchField struct {
	// Label is the field's placeholder and its name for assistive technology.
	Label    string
	Value    func() string
	OnChange func(string)
	OnSubmit func()
	OnMove   func(delta int)
	OnEscape func()
	Ref      *core.Ref
	TestID   string
}

// clearSize is the size of the button that clears the field.
const clearSize core.Points = 22

// Render implements core.Node.
func (f SearchField) Render(cx *core.Scope) core.Node {
	focused := core.NewSignal(cx, false)
	p := PaletteOf(cx)
	ref := f.Ref
	if ref == nil {
		ref = new(core.Ref)
	}
	typed := func() bool { return f.Value() != "" }
	// The button's place is kept while it is not there, so what is typed does not move.
	clear := core.View{Style: core.Style{Width: core.Pt(clearSize), Height: core.Pt(clearSize), FlexShrink: core.NoShrink}, Children: []core.Node{
		core.Show{When: typed, Then: func(cx *core.Scope) core.Node {
			id := ""
			if f.TestID != "" {
				id = f.TestID + "-clear"
			}
			return core.View{Role: core.RoleButton, LabelFunc: func() string { return locales.For(cx).SearchClear() }, TestID: id, NoFocus: true,
				Style: core.Style{Width: core.Pt(clearSize), Height: core.Pt(clearSize), CornerRadius: clearSize / 2, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					Color: p.TextSecondary, Cursor: core.CursorPointer, Hover: &core.Style{Background: p.SurfaceButtonGhost, Color: p.Text}},
				OnPress:  func(core.PressEvent) { f.OnChange(""); ref.Focus() },
				Children: []core.Node{Glyph{Name: "close", Size: 12, StrokeWidth: 2.4, Color: core.CurrentColor}}}
		}},
	}}
	field := Field{Placeholder: f.Label, Label: f.Label, TestID: f.TestID, Value: f.Value, OnChange: f.OnChange, Ref: ref, Glyph: "task/search", end: clear}
	if f.OnSubmit != nil {
		field.OnSubmit = func(string) { f.OnSubmit() }
	}
	return core.View{
		OnFocusIn:  func() { focused.Set(true) },
		OnFocusOut: func() { focused.Set(false) },
		Style:      core.Style{Direction: core.Row, FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(140), MinWidth: core.Pt(120)},
		Children: []core.Node{
			field,
			core.Show{When: focused.Get, Then: func(cx *core.Scope) core.Node {
				if f.OnMove != nil {
					always := core.KeyOptions{When: core.KeyAlways, Repeat: true}
					cx.OnKeyWith("down", always, func() { f.OnMove(1) })
					cx.OnKeyWith("up", always, func() { f.OnMove(-1) })
				}
				return core.Show{When: func() bool { return typed() || f.OnEscape != nil }, Then: func(cx *core.Scope) core.Node {
					cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, func() {
						if core.Untracked(cx, typed) {
							f.OnChange("")
						} else {
							f.OnEscape()
						}
					})
					return nil
				}}
			}},
		},
	}
}

// SearchText is what a search looks for: raw without the spaces around it, in lower case; "" filters nothing.
func SearchText(raw string) string { return strings.ToLower(strings.TrimSpace(raw)) }

// ShownText says how many of a list's items a search leaves, e.g. "Showing 12 of 300 items", in the language the app shows under cx; a binding that reads it follows a change.
func ShownText(cx *core.Scope, shown, total int) string {
	return locales.For(cx).ListShown(shown, total)
}

// NoMatches is the line a list shows in place of its rows when a search leaves none.
type NoMatches struct {
	TestID string
}

// Render implements core.Node.
func (n NoMatches) Render(cx *core.Scope) core.Node {
	return core.Text{ContentFunc: func() string { return locales.For(cx).ListNoMatches() }, TestID: n.TestID, LiveRegion: core.LiveRegionPolite,
		Style: core.Style{Padding: core.Symmetric(24, 18), TextAlign: core.TextAlignCenter, FontFamily: FontSans(), FontSize: FontBody, Color: PaletteOf(cx).TextMuted}}
}
