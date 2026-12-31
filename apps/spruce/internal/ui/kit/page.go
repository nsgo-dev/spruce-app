package kit

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/nav"
)

// Page is a page's column (.page): Header pinned at the top, where it drags the window, with the Tabs and the Toolbar under it and a hairline below them once the page is scrolled; Children scrolling under it, 18 points apart inside 32-point margins; and Footer pinned at the bottom, rising above the shell's toast while it shows (ToastShownKey). Without a Header or a Footer it is the scroll view alone. Either way the scroll view takes the main area's height, so an ActionBar among the children sits at its bottom. Ref names the scroll view, for ScrollTo, and TestID is its ID. With a ScrollKey the shell's Navigator keeps where the page was scrolled to, and the page lands there again the next time it is shown.
//
// Fixed is for a page whose parts scroll by themselves, such as a table or two columns: the children share the height left between the header and the footer, and one of them grows into it (FlexGrow, MinHeight 0). Without a Footer they rise above the toast as the footer does.
type Page struct {
	Header core.Node
	// Tabs are the Tabs that switch what the page shows, and Toolbar the row that searches, filters or sorts it, under them. Both stay outside the scroll view and the window drag region, and the page keeps their distance to the content, so neither brings a margin.
	Tabs    core.Node
	Toolbar core.Node
	Fixed   bool
	// Section distinguishes panels sharing a page, so a new panel never inherits the previous scroll position.
	Section   func() string
	Children  []core.Node
	Footer    core.Node
	ScrollKey nav.Route
	Ref       *core.Ref
	TestID    string
}

// ToastShownKey provides whether the shell's toast shows at the bottom of the page area (reading it subscribes), so a Page's Footer rises above it. The shell provides it; without it the footer never rises.
var ToastShownKey = core.NewKey[func() bool]("spruce.toast-shown", nil)

// PageMargin is what a page that lays itself out keeps from the sides of the main area, as Page does.
const PageMargin core.Points = pageMargin

// Page spacing: the margins, the gap between the children, and the bottom of the content or of the footer.
const (
	pageMargin = 32
	pageGap    = 18
	pageBottom = 24
	// toolbarGap is from the tabs or the toolbar to the content.
	toolbarGap = 14
	// toolbarBottom is the toolbar's share of it, over the hairline that appears once the page is scrolled.
	toolbarBottom = 10
	// footerRaise is what the shell's toast takes at the bottom of the page area: 24 points below it, at least 44 for itself and 12 to the footer.
	footerRaise = 24 + 44 + 12
)

// Restoring an offset follows the content as it grows, as a page's data can arrive a moment after it mounts: it measures every restoreWait, restoreTries times at most, and each time scrolls as far toward the offset as the content allows.
const (
	restoreWait  = 100 * time.Millisecond
	restoreTries = 10
	// scrollThrottle is how often the scroll view reports where it is.
	scrollThrottle = 100 * time.Millisecond
)

// Render implements core.Node.
func (p Page) Render(cx *core.Scope) core.Node {
	ref := p.Ref
	if ref == nil {
		ref = new(core.Ref)
	}
	scrolled := core.NewSignal(cx, false)
	pad := core.Edges{Left: pageMargin, Right: pageMargin, Bottom: pageBottom}
	switch {
	case p.Toolbar != nil:
		pad.Top = toolbarGap - toolbarBottom
	case p.Tabs != nil:
		pad.Top = toolbarGap
	case p.Header != nil:
		pad.Top = 4
	}
	if p.Footer != nil {
		pad.Bottom = 12
	}
	raised := ToastShownKey.Use(cx)
	bottom := func() core.Points {
		if raised != nil && raised() {
			return footerRaise
		}
		return pageBottom
	}
	var content core.Node
	if p.Fixed {
		content = core.View{Ref: p.Ref, TestID: p.TestID, StyleFunc: func() core.Style {
			pad := pad
			if p.Footer == nil {
				pad.Bottom = bottom()
			}
			return core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), Gap: pageGap, Padding: pad}
		}, Children: p.Children}
	} else {
		content = p.scroll(cx, ref, pad, scrolled)
	}
	if p.Header == nil && p.Footer == nil && p.Toolbar == nil && p.Tabs == nil {
		return content
	}
	inset := core.Symmetric(0, pageMargin)
	var children []core.Node
	if p.Header != nil {
		children = append(children, core.View{Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn}, TestID: "page-header",
			Style:    core.Style{FlexShrink: core.NoShrink, Padding: core.Edges{Left: pageMargin, Right: pageMargin, Bottom: pageGap - 4}},
			Children: []core.Node{p.Header}})
	}
	if p.Tabs != nil {
		children = append(children, core.View{TestID: "page-tabs", Style: core.Style{FlexShrink: core.NoShrink, MinWidth: core.Pt(0), Padding: inset}, Children: []core.Node{p.Tabs}})
	}
	if p.Toolbar != nil {
		pad := core.Edges{Left: pageMargin, Right: pageMargin, Bottom: toolbarBottom}
		if p.Tabs != nil {
			pad.Top = toolbarGap
		}
		children = append(children, core.View{TestID: "page-toolbar", Style: core.Style{FlexShrink: core.NoShrink, MinWidth: core.Pt(0), Padding: pad}, Children: []core.Node{p.Toolbar}})
	}
	if p.Header != nil && !p.Fixed {
		// The rule lies over the bottom point of what is above it, so it continues the tabs' own line to the window's edges instead of doubling it.
		children = append(children, core.View{TestID: "page-header-rule", StyleFunc: func() core.Style {
			st := core.Style{Height: core.Pt(1), FlexShrink: core.NoShrink, Margin: core.Edges{Top: -1}}
			if scrolled.Get() {
				st.Background = PaletteOf(cx).BorderSubtle
			}
			return st
		}})
	}
	children = append(children, content)
	if p.Footer != nil {
		children = append(children, core.View{TestID: "page-footer", StyleFunc: func() core.Style {
			return core.Style{FlexShrink: core.NoShrink, Padding: core.Edges{Left: pageMargin, Right: pageMargin, Bottom: bottom()}}
		}, Children: []core.Node{p.Footer}})
	}
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}, Children: children}
}

// scroll is the page's scroll view ref with its children, which tells scrolled whether it left the top.
func (p Page) scroll(cx *core.Scope, ref *core.Ref, pad core.Edges, scrolled *core.Signal[bool]) core.Node {
	record, laidOut := keepOffset(cx, nav.Use(cx), p.ScrollKey, p.Section, ref, pad.Bottom)
	return core.Scroll{Ref: ref, TestID: p.TestID, ScrollEventThrottle: scrollThrottle,
		OnScroll: func(e core.ScrollEvent) {
			scrolled.Set(e.Offset.Y > 0)
			record(e.Offset.Y)
		},
		OnLayout: func(core.Bounds) { laidOut() },
		Style:    core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), Gap: pageGap, Padding: pad},
		Children: p.Children}
}

// keepOffset lands the scroll view ref, whose content ends bottom points above its end, where navigator last recorded page key, starting at its first layout (laidOut), and returns what records the offset as it scrolls. Without a key or a navigator it does nothing. Each measurement scrolls as far toward the offset as the content allows, so content that came back shorter (sections now closed, items gone) lands at its end at once, in the page's entrance, rather than after the wait; content still growing is followed until it is tall enough (restoreTries at most). The user scrolling first, or the page going, cancels it, and nothing is recorded until then, so a page that goes before it lands keeps the offset it had.
func keepOffset(cx *core.Scope, navigator *nav.Navigator, key nav.Route, section func() string, ref *core.Ref, bottom core.Points) (record func(y core.Points), laidOut func()) {
	var saved core.Points
	canSave := key != "" && navigator != nil
	if canSave {
		saved = navigator.ScrollOffset(key)
	}
	restoring := saved > 0
	if section != nil {
		current := core.Untracked(cx, section)
		cx.Effect(func() {
			if next := section(); next != current {
				current = next
				restoring = false
				if canSave {
					navigator.SetScrollOffset(key, 0)
				}
				ref.ScrollTo(core.Point{}, false)
			}
		})
	}
	cx.Cleanup(func() { restoring = false })
	// landed is where restoring scrolled to last; a scroll elsewhere is the user's.
	var landed core.Points
	var try func(left int)
	try = func(left int) {
		ref.Measure(func(frame, page core.Bounds, ok bool) {
			if !restoring || !ok {
				return
			}
			content, _ := ref.ContentBounds()
			room := content.Origin.Y + content.Size.Height + bottom - page.Origin.Y - frame.Size.Height
			if y := min(saved, room); y > landed {
				landed = y
				ref.ScrollTo(core.Point{Y: y}, false)
			}
			if room >= saved || left == 0 {
				restoring = false
				return
			}
			cx.AfterFunc(restoreWait, func() { try(left - 1) })
		})
	}
	started := false
	laidOut = func() {
		if restoring && !started {
			started = true
			try(restoreTries)
		}
	}
	record = func(y core.Points) {
		if restoring && math.Abs(float64(y-landed)) > 1 {
			restoring = false
		}
		if !restoring && canSave {
			navigator.SetScrollOffset(key, y)
		}
	}
	return record, laidOut
}
