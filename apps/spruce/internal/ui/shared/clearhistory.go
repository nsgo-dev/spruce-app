package shared

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/shared/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// ClearHistoryDialog asks before clearing the history, which cannot be undone, and clears on 清空 through the history store. 操作历史 and 设置 both open it. An error keeps it open with the reason; it closes (OnClose) after the history was cleared or on 取消.
type ClearHistoryDialog struct {
	Open func() bool
	// Count is how many runs there are, nil when the caller does not know.
	Count       func() int
	OnClose     func()
	ReturnFocus *core.Ref
}

// Render implements core.Node.
func (d ClearHistoryDialog) Render(cx *core.Scope) core.Node {
	hist := store.Use(cx).History
	busy := core.NewSignal(cx, false)
	failure := core.NewSignalFunc[error](cx, nil, nil)
	closeDialog := func() {
		failure.Set(nil)
		if d.OnClose != nil {
			d.OnClose()
		}
	}
	// The dialog's Show takes the line away after its text ran once more without an error.
	failed := func() string {
		if err := failure.Get(); err != nil {
			return store.ErrorText(i18n.Language(cx), err)
		}
		return ""
	}
	message := core.View{Children: []core.Node{
		core.Text{ContentFunc: func() string {
			msgs, trash := locales.For(cx), format.For(cx).Trash()
			if d.Count == nil {
				return msgs.ClearHistoryAll(trash)
			}
			return msgs.ClearHistoryCount(d.Count(), trash)
		}, TestID: "clear-message"},
		core.Show{When: func() bool { return failure.Get() != nil }, Then: func(cx *core.Scope) core.Node {
			return core.Text{ContentFunc: failed, Role: core.RoleAlert, LiveRegion: core.LiveRegionPolite, TestID: "clear-error",
				Style: core.Style{Margin: core.Edges{Top: 8}, Color: kit.PaletteOf(cx).Warning}}
		}},
	}}
	msgs := locales.For(cx)
	return kit.ConfirmDialog{Open: d.Open, Title: msgs.ClearHistoryTitle(), Message: message, ConfirmLabel: msgs.ClearHistoryConfirm(), Danger: true, Busy: busy.Get,
		ReturnFocus: d.ReturnFocus, TestID: "clear-dialog", OnCancel: closeDialog,
		OnConfirm: func() {
			busy.Set(true)
			failure.Set(nil)
			hist.Clear(func(err error) {
				busy.Set(false)
				if err != nil {
					failure.Set(err)
					return
				}
				closeDialog()
			})
		}}
}
