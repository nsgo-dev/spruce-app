// Package settings is the 设置 page: a tab per area (通用, 菜单栏 or 通知区域, 自动清理, 清理, 健康监测, 历史记录, 关于), each a column of grouped rows with the label and its description on the left and the control on the right. Every control saves on its own as it changes; there is no Save button.
package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/shared"
	"spruce/apps/spruce/internal/ui/store"
	"spruce/apps/spruce/internal/ui/updates"
)

// tabsOf are the page's tabs, in order.
func tabsOf(windows bool) []kit.Option[nav.SettingsTab] {
	tray := "菜单栏"
	if windows {
		tray = "通知区域"
	}
	return []kit.Option[nav.SettingsTab]{
		{Value: nav.SettingsGeneral, Label: "通用", TestID: "tab-general"},
		{Value: nav.SettingsTray, Label: tray, TestID: "tab-tray"},
		{Value: nav.SettingsAuto, Label: "自动清理", TestID: "tab-auto"},
		{Value: nav.SettingsCleanup, Label: "清理", TestID: "tab-cleanup"},
		{Value: nav.SettingsHealth, Label: "健康监测", TestID: "tab-health"},
		{Value: nav.SettingsHistory, Label: "历史记录", TestID: "tab-history"},
		{Value: nav.SettingsAbout, Label: "关于", TestID: "tab-about"},
	}
}

// Page is the 设置 page. It opens on the tab a link asked for (nav.Navigator.GoSettings), else on the tab it showed last (Provide keeps it; 通用 at first, and on every visit when the page is mounted without Provide).
func Page(cx *core.Scope) core.Node {
	deps := DepsKey.Use(cx)
	stores := store.Use(cx)
	ctx := cx.Context()
	tab := tabKey.Use(cx)
	if tab == nil {
		tab = core.NewSignal(cx, nav.SettingsGeneral)
	}
	n := nav.Use(cx)
	var asked int
	if n != nil {
		asked = core.Untracked(cx, n.SettingsAsked)
		if t := n.TakeSettingsTab(); t != "" {
			tab.Set(t)
		}
	}
	// A link made while 设置 is open (the menu bar's 自动清理 item over a window on 设置) switches the tab in place.
	if n != nil {
		cx.Effect(func() {
			a := n.SettingsAsked()
			if a == asked {
				return
			}
			asked = a
			cx.Untrack(func() {
				if t := n.TakeSettingsTab(); t != "" {
					tab.Set(t)
				}
			})
		})
	}
	resetRef, clearRef := new(core.Ref), new(core.Ref)
	resetting, resetBusy, resetErr := core.NewSignal(cx, false), core.NewSignal(cx, false), core.NewSignal(cx, "")
	clearing := core.NewSignal(cx, false)
	notify := newNotifyPermission(cx, deps.NotificationPermission)
	// What the user allows in System Settings (打开登录项, 打开通知设置) is not announced, so the page reads it again as Spruce comes back to the front.
	shared.OnReturn(cx, func() {
		stores.Settings.Reload()
		notify.read()
	})
	windows := deps.windows()

	// 恢复默认设置 counts a generation, which draws the tab again so every control drops its draft and its notes.
	content := core.Show{When: stores.Settings.Loaded, Then: func(*core.Scope) core.Node {
		return core.Dynamic(func(*core.Scope) core.Node {
			stores.Settings.Generation()
			t := tab.Get()
			return core.Func(func(cx *core.Scope) core.Node {
				var groups []core.Node
				switch t {
				case nav.SettingsTray:
					groups = trayTab(stores.Settings, windows)
				case nav.SettingsAuto:
					groups = autoTab(cx, stores, notify, windows)
				case nav.SettingsCleanup:
					groups = cleanupTab(stores.Settings)
				case nav.SettingsHealth:
					groups = healthTab(stores.Settings, notify)
				case nav.SettingsHistory:
					groups = historyTab(stores.Settings, clearRef, func() { clearing.Set(true) })
				case nav.SettingsAbout:
					groups = aboutTab(cx, ctx, stores.Settings, deps, notify)
				default:
					groups = generalTab(stores, notify, windows, resetRef, func() { resetErr.Set(""); resetting.Set(true) })
				}
				// Each tab fades in as it shows.
				return core.View{TestID: "settings-tab-" + string(t), Style: core.Style{Gap: 22, Animated: kit.Enter(cx, kit.EnterFade, 0)}, Children: groups}
			})
		})
	}}

	reset := kit.ConfirmDialog{Open: resetting.Get, Title: "恢复默认设置？", ConfirmLabel: "恢复默认", Danger: true, Busy: resetBusy.Get,
		ReturnFocus: resetRef, TestID: "reset-dialog",
		Message: confirmMessage(resetText, resetErr.Get, "reset-error"),
		OnConfirm: func() {
			resetBusy.Set(true)
			resetErr.Set("")
			stores.Settings.Reset(func(err error) {
				resetBusy.Set(false)
				if err != nil {
					resetErr.Set(err.Error())
					return
				}
				updates.Reset(cx)
				resetting.Set(false)
			})
		},
		OnCancel: func() { resetting.Set(false) },
	}

	clear := shared.ClearHistoryDialog{Open: clearing.Get, OnClose: func() { clearing.Set(false) }, ReturnFocus: clearRef}

	return core.Group{
		kit.Page{TestID: "settings-page", ScrollKey: nav.Settings, Header: kit.PageHeader{Route: nav.Settings}, Children: []core.Node{
			kit.Tabs[nav.SettingsTab]{Label: "设置分类", Options: tabsOf(windows), Value: tab.Get, OnChange: tab.Set},
			content,
		}},
		reset, clear,
	}
}

// confirmMessage is a confirmation's text with the error the action failed with under it.
func confirmMessage(text string, err func() string, testID string) core.Node {
	return core.View{Style: core.Style{AlignItems: core.AlignCenter, Gap: 8},
		Children: []core.Node{core.Text{Content: text}, kit.ErrorLine{Text: err, TestID: testID}}}
}

// group is a titled group of rows: its title over a glass card holding the rows, with a line between each two. A row that is itself several rows (a folder list) draws its own lines.
func group(title, testID string, rows ...core.Node) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		p := kit.PaletteOf(cx)
		var head []core.Node
		if title != "" {
			head = []core.Node{core.View{Style: core.Style{Padding: core.Edges{Left: 4}}, Children: []core.Node{kit.SectionTitleOf(p, title)}}}
		}
		return core.View{Role: core.RoleGroup, Label: title, TestID: testID, Style: core.Style{Gap: 8},
			Children: append(head, kit.Card{Clip: true, Children: withLines(p, rows)})}
	})
}

// withLines puts a line between each two of rows.
func withLines(p kit.Palette, rows []core.Node) []core.Node {
	out := make([]core.Node, 0, 2*len(rows))
	for i, r := range rows {
		if i > 0 {
			out = append(out, line(p))
		}
		out = append(out, r)
	}
	return out
}

// line is the line between two rows of a group, inset from the left as the rows' text is.
func line(p kit.Palette) core.Node {
	return core.View{Style: core.Style{Height: core.Pt(1), FlexShrink: core.NoShrink, Margin: core.Edges{Left: 18}, Background: p.BorderSubtle}}
}
