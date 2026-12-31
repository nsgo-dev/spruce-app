// Package settings is the 设置 page: a tab per area (通用, 菜单栏 or 通知区域, 自动清理, 清理, 提醒, 关于), each a column of grouped rows with the label and its description on the left and the control on the right. Every control saves on its own as it changes; there is no Save button.
package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
	"spruce/apps/spruce/internal/ui/shared"
	"spruce/apps/spruce/internal/ui/store"
	"spruce/apps/spruce/internal/ui/updates"
)

// tabsOf are the page's tabs, in order, named in the language of m.
func tabsOf(m locales.Messages, windows bool) []kit.Option[nav.SettingsTab] {
	tray := m.TabMenuBar()
	if windows {
		tray = m.TabNotificationArea()
	}
	return []kit.Option[nav.SettingsTab]{
		{Value: nav.SettingsGeneral, Label: m.TabGeneral(), Glyph: "page/settings", TestID: "tab-general"},
		{Value: nav.SettingsTray, Label: tray, Glyph: "display", TestID: "tab-tray"},
		{Value: nav.SettingsAuto, Label: m.TabAuto(), Glyph: "task/cleanup", TestID: "tab-auto"},
		{Value: nav.SettingsCleanup, Label: m.TabCleanup(), Glyph: "trash", TestID: "tab-cleanup"},
		{Value: nav.SettingsAlerts, Label: m.TabAlerts(), Glyph: "bell", TestID: "tab-alerts"},
		{Value: nav.SettingsAbout, Label: m.TabAbout(), Glyph: "info", TestID: "tab-about"},
	}
}

// tabWith is the tab that holds what a link asks for.
func tabWith(asked nav.SettingsTab) nav.SettingsTab {
	switch asked {
	case nav.SettingsHealth:
		return nav.SettingsAlerts
	case nav.SettingsHistory:
		return nav.SettingsGeneral
	}
	return asked
}

// columnWidth is the most the tabs and the rows under them take, so a label stays near its control in a wide window.
const columnWidth core.Points = 880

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
			tab.Set(tabWith(t))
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
					tab.Set(tabWith(t))
				}
			})
		})
	}
	resetRef, clearRef := new(core.Ref), new(core.Ref)
	resetting, resetBusy, resetErr := core.NewSignal(cx, false), core.NewSignal(cx, false), core.NewSignal[error](cx, nil)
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
					groups = trayTab(cx, stores.Settings, windows)
				case nav.SettingsAuto:
					groups = autoTab(cx, ctx, stores, notify, windows)
				case nav.SettingsCleanup:
					groups = cleanupTab(stores.Settings)
				case nav.SettingsAlerts:
					groups = alertsTab(stores.Settings, notify, windows)
				case nav.SettingsAbout:
					groups = aboutTab(cx, ctx, stores.Settings, deps, notify)
				default:
					groups = generalTab(cx, stores, windows, clearRef, resetRef, func() { clearing.Set(true) }, func() { resetErr.Set(nil); resetting.Set(true) })
				}
				// Each tab fades in as it shows.
				return core.View{TestID: "settings-tab-" + string(t), Style: core.Style{Gap: 22, MaxWidth: core.Pt(columnWidth), Animated: kit.Enter(cx, kit.EnterFade, 0)}, Children: groups}
			})
		})
	}}

	restore := func() {
		resetBusy.Set(true)
		resetErr.Set(nil)
		stores.Settings.Reset(func(err error) {
			resetBusy.Set(false)
			if err != nil {
				resetErr.Set(err)
				return
			}
			updates.Reset(cx)
			resetting.Set(false)
		})
	}
	reset := inLanguage(func(cx *core.Scope) core.Node {
		return kit.ConfirmDialog{Open: resetting.Get, Title: locales.ResetTitle(cx), ConfirmLabel: locales.ResetConfirm(cx), Danger: true, Busy: resetBusy.Get,
			ReturnFocus: resetRef, TestID: "reset-dialog",
			Message:   confirmMessage(text(locales.ResetDescription).in(cx), func() string { return errorText(cx, resetErr.Get()) }, "reset-error"),
			OnConfirm: restore, OnCancel: func() { resetting.Set(false) },
		}
	})

	clear := shared.ClearHistoryDialog{Open: clearing.Get, OnClose: func() { clearing.Set(false) }, ReturnFocus: clearRef}

	tabs := core.View{Style: core.Style{MaxWidth: core.Pt(columnWidth)}, Children: []core.Node{
		inLanguage(func(cx *core.Scope) core.Node {
			m := locales.For(cx)
			return kit.Tabs[nav.SettingsTab]{Label: m.TabsLabel(), Options: tabsOf(m, windows), Value: tab.Get, OnChange: tab.Set}
		}),
		// The menu bar stays in sight while its rows scroll, since each of them changes it.
		core.Show{When: func() bool { return !windows && tab.Get() == nav.SettingsTray && stores.Settings.Loaded() }, Then: func(*core.Scope) core.Node {
			return trayPreview(stores.Settings)
		}},
	}}

	return core.Group{
		kit.Page{TestID: "settings-page", ScrollKey: nav.Settings, Section: func() string { return string(tab.Get()) }, Header: kit.PageHeader{Route: nav.Settings}, Tabs: tabs, Children: []core.Node{content}},
		reset, clear,
	}
}

// confirmMessage is a confirmation's text with the error the action failed with under it.
func confirmMessage(message, err func() string, testID string) core.Node {
	return core.View{Style: core.Style{AlignItems: core.AlignCenter, Gap: 8},
		Children: []core.Node{core.Text{ContentFunc: message}, kit.ErrorLine{Text: err, TestID: testID}}}
}

// group is a group of rows: its title, nil for none, over a glass card holding the rows, with a line between each two. A row that is itself several rows (a folder list) draws its own lines.
func group(title text, testID string, rows ...core.Node) core.Node {
	return groupOf(title, title != nil, testID, func(p kit.Palette) []core.Node { return withLines(p, rows) })
}

// keyedGroup is a titled group with a row per key, each of which moves with it.
func keyedGroup(title text, testID string, keys func() []string, row func(cx *core.Scope, key string) core.Node) core.Node {
	return groupOf(title, true, testID, func(p kit.Palette) []core.Node {
		return []core.Node{core.Each(keys, func(k string) string { return k }, func(cx *core.Scope, key func() string, index func() int) core.Node {
			return core.View{Children: []core.Node{
				core.Show{When: func() bool { return index() > 0 }, Then: func(*core.Scope) core.Node { return line(p) }},
				row(cx, core.Untracked(cx, key)),
			}}
		})}
	})
}

// namedGroup is a group whose name only assistive technology hears, where the rows say it to everyone else.
func namedGroup(name text, testID string, rows ...core.Node) core.Node {
	return groupOf(name, false, testID, func(p kit.Palette) []core.Node { return withLines(p, rows) })
}

func groupOf(title text, shown bool, testID string, rows func(kit.Palette) []core.Node) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		p := kit.PaletteOf(cx)
		var head []core.Node
		var label func() string
		if title != nil {
			label = title.in(cx)
		}
		if shown {
			heading := kit.SectionTitleOf(p, "")
			heading.ContentFunc = label
			head = []core.Node{core.View{Style: core.Style{Padding: core.Edges{Left: 4}}, Children: []core.Node{heading}}}
		}
		return core.View{Role: core.RoleGroup, LabelFunc: label, TestID: testID, Style: core.Style{Gap: 8},
			Children: append(head, kit.Card{Clip: true, Children: rows(p)})}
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
