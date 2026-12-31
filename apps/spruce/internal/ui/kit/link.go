package kit

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/nav"
)

// Link is a text that goes somewhere, such as 去设置 or 查看详情: accent blue, underlined under the pointer. To, when set, is the page it goes to; OnPress runs otherwise. Start aligns it to the start of its column with no left padding, as the cards of 智能扫描 place theirs. Inline is for a link within a sentence, which is always underlined, as its color alone would not tell it from the words around it.
type Link struct {
	Text    func() string
	To      func() nav.Route
	OnPress func()
	Start   bool
	Inline  bool
	TestID  string
}

// Render implements core.Node.
func (l Link) Render(cx *core.Scope) core.Node {
	p := PaletteOf(cx)
	text := TextFunc(l.Text, FontBody, Medium, core.CurrentColor)
	st := core.Style{Padding: core.Symmetric(2, 4), Color: p.Accent, Cursor: core.CursorPointer,
		Hover:        &core.Style{Color: p.TextLinkHover, TextDecoration: core.TextDecorationUnderline},
		FocusVisible: FocusRingOf(p, 2, 2)}
	if l.Inline {
		text.Style.FontWeight, st.TextDecoration = Regular, core.TextDecorationUnderline
	}
	if l.Start {
		st.AlignSelf, st.FlexShrink, st.Padding.Left = core.AlignStart, core.NoShrink, 0
	}
	return core.View{Role: core.RoleLink, LabelFunc: l.Text, TestID: l.TestID, Style: st,
		OnPress: func(core.PressEvent) {
			switch {
			case l.To != nil:
				nav.Use(cx).Go(l.To())
			case l.OnPress != nil:
				l.OnPress()
			}
		},
		Children: []core.Node{text}}
}
