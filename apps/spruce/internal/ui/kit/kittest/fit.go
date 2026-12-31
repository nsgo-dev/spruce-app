// Package kittest checks the layout of what the headless tests show, for texts longer than the ones a layout was drawn with.
package kittest

import (
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Fits fails t for every text under the views selector finds that runs out of a view around it, or out of a window width wide: a text the user would see cut, or drawn over its neighbour. What a scroll view scrolls to is not cut. NSGo's pseudo-language "en-XA" makes the texts longer than any language the app ships.
func Fits(t testing.TB, a *nsgotest.App, selector string, width core.Points) {
	t.Helper()
	views := a.Query(selector)
	if len(views) == 0 {
		t.Fatalf("nothing on screen is %s", selector)
	}
	texts := 0
	for _, v := range views {
		walk(v, func(text *nsgotest.View) {
			texts++
			if out := cut(text, width); out != "" {
				t.Errorf("%q %s", text.Text, out)
			}
		})
	}
	if texts == 0 {
		t.Fatalf("%s has no text", selector)
	}
}

func walk(v *nsgotest.View, visit func(*nsgotest.View)) {
	// A text without a size is laid out nowhere, as in a column of a table that is left out.
	if v.Kind == nsgotest.KindText && v.Text != "" && v.Frame.Size != (core.Size{}) {
		visit(v)
	}
	for _, c := range v.Children {
		walk(c, visit)
	}
}

// cut says where text runs out of a view around it, "" when it is whole.
func cut(text *nsgotest.View, width core.Points) string {
	const slack = 0.75
	frame := text.WindowFrame()
	left, right, top, bottom := frame.Origin.X, frame.Origin.X+frame.Size.Width, frame.Origin.Y, frame.Origin.Y+frame.Size.Height
	if left < -slack || right > width+slack {
		return fmt.Sprintf("runs out of the window: %.0f to %.0f of %.0f points", left, right, width)
	}
	scrolled := false
	for p := text.Parent; p != nil; p = p.Parent {
		scrolled = scrolled || p.Kind == nsgotest.KindScroll
		around := p.WindowFrame()
		if around.Size.Width == 0 && around.Size.Height == 0 {
			// It only places what is in it, as a table does its rows, which scroll.
			scrolled = true
			continue
		}
		if left < around.Origin.X-slack || right > around.Origin.X+around.Size.Width+slack {
			return fmt.Sprintf("runs out sideways of the view around it (%q): %.0f to %.0f in %.0f to %.0f", p.Props.TestID, left, right, around.Origin.X, around.Origin.X+around.Size.Width)
		}
		if !scrolled && (top < around.Origin.Y-slack || bottom > around.Origin.Y+around.Size.Height+slack) {
			return fmt.Sprintf("runs out of the height of the view around it (%q): %.0f to %.0f in %.0f to %.0f", p.Props.TestID, top, bottom, around.Origin.Y, around.Origin.Y+around.Size.Height)
		}
	}
	return ""
}
