package kit

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/shared/locales"
)

// SearchField is the round field that filters a page's list, with the keys it takes while the keyboard is in it: Escape clears what was typed, and with OnMove ↑ and ↓ move through the list. An Escape in an empty field is left to the page.
type SearchField struct {
	// Label is the field's placeholder and its name for assistive technology.
	Label    string
	Value    func() string
	OnChange func(string)
	OnSubmit func()
	OnMove   func(delta int)
	Ref      *core.Ref
	TestID   string
}

// Render implements core.Node.
func (f SearchField) Render(cx *core.Scope) core.Node {
	focused := core.NewSignal(cx, false)
	field := Field{Placeholder: f.Label, Label: f.Label, TestID: f.TestID, Value: f.Value, OnChange: f.OnChange, Ref: f.Ref}
	if f.OnSubmit != nil {
		field.OnSubmit = func(string) { f.OnSubmit() }
	}
	return core.View{
		OnFocusIn:  func() { focused.Set(true) },
		OnFocusOut: func() { focused.Set(false) },
		Style:      core.Style{Direction: core.Row, FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(140), MinWidth: core.Pt(0)},
		Children: []core.Node{
			field,
			core.Show{When: focused.Get, Then: func(cx *core.Scope) core.Node {
				if f.OnMove != nil {
					always := core.KeyOptions{When: core.KeyAlways, Repeat: true}
					cx.OnKeyWith("down", always, func() { f.OnMove(1) })
					cx.OnKeyWith("up", always, func() { f.OnMove(-1) })
				}
				return core.Show{When: func() bool { return f.Value() != "" }, Then: func(cx *core.Scope) core.Node {
					cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, func() { f.OnChange("") })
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
