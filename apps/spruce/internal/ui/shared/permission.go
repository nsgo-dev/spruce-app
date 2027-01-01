package shared

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/shared/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// NeedsFullDiskAccess reports whether a page should offer the Full Disk Access guide: "denied" and "unknown" both mean a task or a scan may be skipped.
func NeedsFullDiskAccess(st maintenance.PermissionState) bool {
	return st == maintenance.PermissionDenied || st == maintenance.PermissionUnknown
}

// GrantButton is 去授权, the same wherever Full Disk Access is missing: it opens System Settings with the guide, says 等待授权… while the guide waits there, and becomes 重新打开 Spruce once the permission is given but waits for a restart. Failed is set when System Settings could not be opened; OnGuided receives the state the guide ended with.
type GrantButton struct {
	Variant  kit.ButtonVariant
	Failed   *core.Signal[bool]
	OnGuided func(maintenance.PermissionState)
	TestID   string
}

// Render implements core.Node.
func (b GrantButton) Render(cx *core.Scope) core.Node {
	perm := store.Use(cx).Permission
	return kit.Button{Variant: b.Variant, TestID: b.TestID, Disabled: perm.Guiding,
		TextFunc: func() string {
			switch m := locales.For(cx); {
			case perm.Guiding():
				return m.PermissionWaiting()
			case perm.NeedsRestart():
				return m.PermissionRestart()
			default:
				return m.PermissionGrant()
			}
		},
		OnPress: func() {
			if perm.NeedsRestart() {
				desktop.RequestRestart(cx)
				return
			}
			b.Failed.Set(false)
			perm.Guide(func(st maintenance.PermissionState, err error) {
				b.Failed.Set(err != nil)
				if b.OnGuided != nil && err == nil {
					b.OnGuided(st)
				}
			})
		}}
}

// PermissionAction is the Full Disk Access prompt: Text, then GrantButton, and an error line when System Settings could not be opened. Once the permission waits for a restart the text says so. Start aligns it to the start of its container (inside a card) rather than centering it (on a done card); Row makes it a line of a card, its button plain and at the end. OnGuided receives the state the guide ended with.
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
	text := func() string {
		if perm.NeedsRestart() {
			return locales.For(cx).PermissionNeedsRestart()
		}
		return p.Text
	}
	return core.View{TestID: p.TestID,
		Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, JustifyContent: justify, RowGap: 8, ColumnGap: 12,
			Margin: core.Edges{Top: top}},
		Children: []core.Node{
			core.Text{ContentFunc: text, Style: core.Style{FlexGrow: grow, FlexShrink: core.Shrink(1), FontFamily: kit.FontSans(), FontSize: kit.FontBody, LineHeightMultiple: 1.5, Color: kit.PaletteOf(cx).TextMuted}},
			GrantButton{Variant: variant, TestID: "grant-full-disk-access", Failed: failed, OnGuided: p.OnGuided},
			kit.ErrorLine{Text: settingsFailed(cx, failed.Get)},
		}}
}
