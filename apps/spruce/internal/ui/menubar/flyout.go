package menubar

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/ui/kit"
)

// flyout is the panel that opens beside another one and tells more about the section under the pointer. It never takes the keyboard, so the panel it belongs to stays open.
type flyout struct {
	cx    *core.Scope
	owner *desktop.Window
	panel *desktop.Window
	// at is the section that it is about, "" while it is hidden.
	at      *core.Signal[string]
	content *core.Signal[func(*core.Scope) core.Node]
	stop    func() bool
}

const (
	// A pointer that only passes over a section opens nothing, and one on its way to the flyout keeps it.
	flyoutDelay = 90 * time.Millisecond
	flyoutGrace = 260 * time.Millisecond
)

// newFlyout is the flyout of owner while cx lives, nil where there is no panel to open it beside.
func newFlyout(cx *core.Scope, owner *desktop.Window) *flyout {
	if owner == nil {
		return nil
	}
	f := &flyout{cx: cx, owner: owner, at: core.NewSignal(cx, ""), content: core.NewSignalFunc[func(*core.Scope) core.Node](cx, nil, nil)}
	cx.Cleanup(func() {
		f.cancel()
		f.panel.Close()
	})
	return f
}

func (f *flyout) cancel() {
	if f.stop != nil {
		f.stop()
		f.stop = nil
	}
}

func (f *flyout) after(d time.Duration, do func()) {
	f.cancel()
	f.stop = f.cx.AfterFunc(d, do)
}

func (f *flyout) open(id string, beside *core.Ref, content func(*core.Scope) core.Node) {
	at := f.at.GetUntracked()
	if at == id {
		f.cancel()
		return
	}
	delay := flyoutDelay
	if at != "" {
		delay = flyoutGrace / 2
	}
	f.after(delay, func() { f.show(id, beside, content) })
}

func (f *flyout) leave() { f.after(flyoutGrace, f.hide) }

func (f *flyout) show(id string, beside *core.Ref, content func(*core.Scope) core.Node) {
	box, ok := beside.Bounds()
	if !ok {
		return
	}
	if f.panel == nil {
		f.panel = desktop.OpenPanel(f.cx, desktop.PanelOptions{Width: flyoutWidth, Height: panelMaxHeight, FitContent: true, NoActivate: true, NoAnimation: true, Material: core.WindowMaterialPopover}, func(cx *core.Scope) core.Node {
			return followAppearance(func(cx *core.Scope) core.Node {
				cx.SetSubtreeAppearance(core.AppearanceDark)
				return core.Dynamic(func(cx *core.Scope) core.Node {
					build := f.content.Get()
					if build == nil {
						return nil
					}
					return core.View{TestID: "monitor-flyout", OnMouseEnter: func(core.MouseEvent) { f.cancel() }, OnMouseLeave: func(core.MouseEvent) { f.leave() },
						Style: core.Style{Width: core.Pt(flyoutWidth), Padding: core.Edges{Bottom: 4}, Background: lookOf(kit.PaletteOf(cx)).sheet, FontFamily: kit.FontSans()}, Children: []core.Node{core.Func(build)}}
				})
			})(cx)
		})
	}
	f.at.Set(id)
	f.content.Set(content)
	frame := f.owner.Frame()
	anchor := core.Bounds{Origin: core.Point{X: frame.X, Y: frame.Y + box.Origin.Y}, Size: core.Size{Width: frame.Width, Height: box.Size.Height}}
	if err := f.panel.ShowAt(anchor, core.PlaceLeft, core.AlignStart); err != nil {
		f.hide()
	}
}

func (f *flyout) hide() {
	f.cancel()
	f.at.Set("")
	f.content.Set(nil)
	f.panel.Hide()
}
