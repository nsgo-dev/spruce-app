package overview

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/advice"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
)

// trashCat is the result's Trash category, nil when the Trash was empty.
func trashCat(scan cleanup.ScanResult) *cleanup.Category {
	for i := range scan.Categories {
		if scan.Categories[i].ID == trashCategory {
			c := scan.Categories[i]
			return &c
		}
	}
	return nil
}

// trash is the 废纸篓 row of the storage card.
type trash struct {
	cat *core.Memo[*cleanup.Category]
	// bytes is what the Trash holds: as the check found it, or as measured since something changed it (kept.trash).
	bytes *core.Memo[int64]
	// shown is whether there is a row: the Trash holds something or could not be read.
	shown *core.Memo[bool]
}

func newTrash(cx *core.Scope, p *page) trash {
	cat := core.NewMemo(cx, func() *cleanup.Category { return trashCat(p.scan()) })
	unread := func() bool { c := cat.Get(); return c != nil && len(c.Items) == 0 }
	bytes := core.NewMemo(cx, func() int64 {
		if live := p.kept.trash.Get(); live != nil {
			return live.Bytes
		}
		if c := cat.Get(); c != nil {
			return c.Size
		}
		return 0
	})
	return trash{cat: cat, bytes: bytes, shown: core.NewMemo(cx, func() bool { return p.result() != nil && (unread() || bytes.Get() > 0) })}
}

// row is how much the Trash holds and 清空废纸篓…, which reads the Trash again and asks before emptying it; or why the Trash could not be read. It stands under the disk's meter, since what was moved to the Trash is freed only here.
func (t trash) row(cx *core.Scope, p *page) core.Node {
	ctx := cx.Context()
	ask := p.asker(cx)
	reading := core.NewSignal(cx, false)
	bin := func() string { return format.In(p.lang()).Trash() }
	undoShown := core.NewMemo(cx, func() bool { t := p.stores.Toasts.Current(); return t != nil && t.UndoRun != "" })
	empty := func(info app.TrashInfo, err error) {
		m := p.msgs()
		text := m.EmptyTrashAll(bin())
		switch {
		case err != nil:
		case info.Restorable > 0:
			text = m.EmptyTrashRestorable(info.Items, bin(), format.Bytes(info.Bytes), info.Restorable)
		default:
			text = m.EmptyTrash(info.Items, bin(), format.Bytes(info.Bytes))
		}
		ask(kit.ConfirmDialog{TestID: "empty-trash-confirm", Title: m.EmptyTrashTitle(bin()), Lines: []string{text}, ConfirmLabel: m.EmptyTrashAction(), Danger: true}, func() {
			p.active.Set(emptyTrash)
			undo := p.canUndo()
			stores := p.stores
			// As a card's clean: it outlives the page, its toast comes from the app's scope and the page's lock is the page's.
			p.ov.Clean(p.cx, cleanup.CleanRequest{CategoryIDs: []string{trashCategory}}, app.CleanOrigin{Source: string(app.CleanerSystemJunk)}, nil,
				func(app.OverviewOutcome, error) { p.active.Set("") },
				func(out app.OverviewOutcome, err error) {
					cleaned(stores, p.lang(), advice.ActionDelete, out, err, undo)
				})
		})
	}
	press := func() {
		reading.Set(true)
		p.ov.TrashInfo(cx, ctx, func(info app.TrashInfo, err error) {
			reading.Set(false)
			empty(info, err)
		})
	}
	// A clean takes only what the check it works on found, so a Trash that was empty then is emptied after the next one.
	why := core.NewMemo(cx, func() string {
		switch m := p.msgs(); {
		case undoShown.Get():
			return m.TrashUndoFirst()
		case p.cleaning():
			return m.OtherCleaning()
		case p.checking():
			return m.Verifying()
		case !p.actionable() || t.cat.Get() == nil:
			return m.TrashRecheckFirst()
		}
		return ""
	})
	button := core.Dynamic(func(*core.Scope) core.Node {
		reason := why.Get()
		return core.Func(func(*core.Scope) core.Node {
			return core.View{Style: core.Style{Margin: core.Edges{Right: -4}, FlexShrink: core.NoShrink}, Children: []core.Node{
				kit.Button{Variant: kit.ButtonLink, Quiet: true, TestID: "empty-trash", OnPress: press, Busy: reading.Get, Label: reason, Tooltip: reason,
					Disabled: func() bool { return reason != "" },
					TextFunc: func() string {
						if reading.Get() {
							return p.msgs().TrashReading()
						}
						return p.msgs().TrashEmpty(bin())
					}}}}
		})
	})
	unread := core.NewMemo(cx, func() bool { c := t.cat.Get(); return c != nil && len(c.Items) == 0 })
	return core.Show{When: t.shown.Get, Then: func(cx *core.Scope) core.Node {
		pal := kit.PaletteOf(cx)
		text := core.Text{TestID: "trash-text", ContentFunc: func() string {
			if unread.Get() {
				return engmsg.Render(p.lang(), t.cat.Get().Warning)
			}
			return p.msgs().TrashHolds(bin(), format.Bytes(t.bytes.Get()))
		}, StyleFunc: func() core.Style {
			c := pal.TextSecondary
			if unread.Get() {
				c = pal.Warning
			}
			return core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5, Color: c, FontVariant: core.FontTabularNums}
		}}
		return core.View{TestID: "trash-row", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			kit.Glyph{Name: "trash", Size: 16, Color: pal.TextMuted},
			text,
			core.Show{When: func() bool { return !unread.Get() }, Then: func(*core.Scope) core.Node { return button }},
		}}
	}}
}
