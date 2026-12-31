package shared

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/shared/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// NeedsFullDiskAccess reports whether a page should offer the Full Disk Access guide: "denied" and "unknown" both mean a task or a scan may be skipped.
func NeedsFullDiskAccess(st maintenance.PermissionState) bool {
	return st == maintenance.PermissionDenied || st == maintenance.PermissionUnknown
}

// PermissionAction is the Full Disk Access prompt: Text, then 去授权, which opens System Settings at Full Disk Access and shows 等待授权… while the guide waits there, and an error line when System Settings could not be opened. Start aligns it to the start of its container (inside a card) rather than centering it (on a done card); Row makes it a line of a card, its button plain and at the end. OnGuided receives the state the guide ended with.
type PermissionAction struct {
	Text     string
	Start    bool
	Row      bool
	OnGuided func(maintenance.PermissionState)
	TestID   string
}

// Render implements core.Node.
func (p PermissionAction) Render(cx *core.Scope) core.Node {
	perm := store.Use(cx).Permission
	failed := core.NewSignal(cx, false)
	justify := core.JustifyCenter
	if p.Start {
		justify = core.JustifyStart
	}
	top, grow, variant := core.Points(6), float32(0), kit.ButtonAccent
	if p.Row {
		top, grow, variant = 0, 1, kit.ButtonGhost
	}
	return core.View{TestID: p.TestID,
		Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, JustifyContent: justify, RowGap: 8, ColumnGap: 12,
			Margin: core.Edges{Top: top}},
		Children: []core.Node{
			core.Text{Content: p.Text, Style: core.Style{FlexGrow: grow, FlexShrink: core.Shrink(1), FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5, Color: kit.PaletteOf(cx).TextMuted}},
			kit.Button{Variant: variant, TestID: "grant-full-disk-access",
				TextFunc: func() string {
					if perm.Guiding() {
						return locales.For(cx).PermissionWaiting()
					}
					return locales.For(cx).PermissionGrant()
				},
				Disabled: perm.Guiding,
				OnPress: func() {
					failed.Set(false)
					perm.Guide(func(st maintenance.PermissionState, err error) {
						failed.Set(err != nil)
						if p.OnGuided != nil && err == nil {
							p.OnGuided(st)
						}
					})
				}},
			kit.ErrorLine{Text: settingsFailed(cx, failed.Get)},
		}}
}
