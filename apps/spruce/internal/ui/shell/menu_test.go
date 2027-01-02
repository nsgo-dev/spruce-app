package shell

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/ui/links"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/testlang"
)

// item returns the item at path of menu, its labels from the menu bar down.
func item(t *testing.T, menu []desktop.MenuItem, path ...string) desktop.MenuItem {
	t.Helper()
	for i, label := range path {
		k := slices.IndexFunc(menu, func(it desktop.MenuItem) bool { return it.Label == label })
		if k < 0 {
			t.Fatalf("no menu item %q", path[:i+1])
		}
		if i == len(path)-1 {
			return menu[k]
		}
		menu = menu[k].Items
	}
	return desktop.MenuItem{}
}

func TestApplicationMenu(t *testing.T) {
	root := core.NewRoot(core.RootOptions{Post: func(fn func()) { fn() }, Report: func(err error) { t.Errorf("graph failed: %v", err) }})
	t.Cleanup(root.Dispose)
	n := nav.NewNavigator(root, nav.Overview)
	quits := 0
	menu := applicationMenu("zh-Hans", menuState{nav: n, show: n.Go, away: inSight, mac: true, quit: func() { quits++ }})

	// The sidebar's pages: first nine on Cmd+1 to Cmd+9, 操作历史 on Cmd+Shift+H, the rest without.
	goTo := item(t, menu, "前往").Items
	for i, r := range nav.Pages {
		wantKey := ""
		if i < 9 {
			wantKey = "mod+" + string(rune('1'+i))
		} else if r == nav.History {
			wantKey = "mod+shift+h"
		}
		if it := goTo[i]; it.Label != r.TitleIn("zh-Hans") || it.Shortcut != wantKey || it.Disabled {
			t.Errorf("前往 item %d: %+v", i, it)
		}
	}
	// The commands on the page's items have their keys too, none of which another item of the menu takes.
	for label, key := range map[string]string{"打开": "mod+o", "在访达中显示": "mod+shift+r", "快速查看": "mod+y", "这是什么？": "mod+i"} {
		if it := item(t, menu, "操作", label); it.Shortcut != key || it.When != core.MenuNotEditing {
			t.Errorf("%s: %+v", label, it)
		}
	}
	seen := map[string]string{}
	var walk func(items []desktop.MenuItem)
	walk = func(items []desktop.MenuItem) {
		for _, it := range items {
			walk(it.Items)
			key := it.Shortcut
			if key == "" {
				key = it.Role.Shortcut(true)
			}
			if other, taken := seen[key]; taken && key != "" {
				t.Errorf("%s is %q and %q", key, other, it.Label)
			}
			seen[key] = it.Label
		}
	}
	walk(menu)
	item(t, menu, "前往", "空间透视").OnSelect()
	if n.Current() != nav.Space {
		t.Errorf("前往 → 空间透视 shows %q", n.Current())
	}
	if !item(t, applicationMenu("zh-Hans", menuState{nav: n, show: n.Go, away: inSight, mac: true}), "前往", "返回").Disabled {
		t.Error("返回 enabled on a sidebar page")
	}
	n.Go(nav.DevJunk)
	back := item(t, applicationMenu("zh-Hans", menuState{nav: n, show: n.Go, away: inSight, mac: true}), "前往", "返回")
	if back.Disabled || back.Shortcut != "mod+[" {
		t.Fatalf("返回 on a drill-down view: %+v", back)
	}
	back.OnSelect()
	if n.Current() != nav.Space {
		t.Errorf("返回 from 开发者 entered from 空间透视 shows %q", n.Current())
	}

	settings := item(t, menu, "Spruce", "设置…")
	if settings.Shortcut != "mod+," {
		t.Errorf("设置… shortcut %q", settings.Shortcut)
	}
	settings.OnSelect()
	if n.Current() != nav.Settings {
		t.Errorf("设置… shows %q", n.Current())
	}
	quit := item(t, menu, "Spruce", "退出 Spruce")
	if quit.Shortcut != "mod+q" || quit.Role != desktop.MenuRoleNone {
		t.Errorf("退出 Spruce %+v: the platform's quit would skip the question", quit)
	}
	quit.OnSelect()
	if quits != 1 {
		t.Error("退出 Spruce did not go through quit")
	}

	if window := item(t, menu, "窗口"); window.Role != desktop.MenuWindowMenu || window.Items[len(window.Items)-1].Role != desktop.MenuBringAllToFront ||
		!slices.ContainsFunc(window.Items, func(it desktop.MenuItem) bool { return it.Role == desktop.MenuClose }) {
		t.Errorf("窗口 on a Mac: %+v", window)
	}
	if !slices.ContainsFunc(item(t, menu, "Spruce").Items, func(it desktop.MenuItem) bool { return it.Role == desktop.MenuServices }) {
		t.Error("no 服务 in the app menu")
	}
	if last := menu[len(menu)-1]; last.Label != "帮助" || last.Role != desktop.MenuHelpMenu {
		t.Errorf("the last menu is %+v, not 帮助", last)
	}

	// Without a page's commands 重新检查 and 查找 do nothing.
	if !item(t, menu, "显示", "重新检查").Disabled || !item(t, menu, "显示", "查找").Disabled {
		t.Error("重新检查 or 查找 enabled without a page that has them")
	}

	// While an overlay holds the sidebar nothing changes the page; 退出 stays.
	blocked := applicationMenu("zh-Hans", menuState{nav: n, show: n.Go, away: inSight, mac: true, blocked: true})
	for _, path := range [][]string{{"前往", "概览"}, {"前往", "设置"}, {"Spruce", "设置…"}, {"显示", "重新检查"}} {
		if !item(t, blocked, path...).Disabled {
			t.Errorf("%v enabled while blocked", path)
		}
	}
	if item(t, blocked, "Spruce", "退出 Spruce").Disabled {
		t.Error("退出 Spruce disabled while blocked")
	}
}

// A page's commands drive 显示: 重新检查 (Cmd+R, not while typing) runs its Refresh until Busy says no, and they go with the page.
func TestMenuRunsThePageCommands(t *testing.T) {
	var refreshes, finds int
	var busy, mounted *core.Signal[bool]
	a := testlang.Start(t, core.AppRoot(func(app *core.Scope) {
		n := nav.NewNavigator(app, nav.Overview)
		nav.Key.Provide(app, n)
		busy, mounted = core.NewSignal(app, false), core.NewSignal(app, true)
		app.Effect(func() {
			desktop.SetApplicationMenu(app, applicationMenu("zh-Hans", menuState{nav: n, show: n.Go, away: inSight, mac: true}))
		})
		app.SetMainView(func(cx *core.Scope) core.Node {
			return core.Show{When: mounted.Get, Then: func(cx *core.Scope) core.Node {
				nav.UseCommands(cx, nav.Commands{Refresh: func() { refreshes++ }, Find: func() { finds++ }, Busy: busy.Get})
				return core.Text{Content: "页面"}
			}}
		})
	}))
	a.WaitFor("text:页面", 5*time.Second)
	a.ChooseMenu("显示", "重新检查")
	a.ChooseMenu("显示", "查找")
	if refreshes != 1 || finds != 1 {
		t.Fatalf("refreshes %d, finds %d", refreshes, finds)
	}
	entry := func(label string) (disabled, notInText bool, shortcut string) {
		for _, m := range a.Menu {
			for _, it := range m.Items {
				if it.Label == label {
					return it.Disabled, it.NotInText, it.Shortcut
				}
			}
		}
		t.Fatalf("no menu item %q", label)
		return
	}
	if _, notInText, key := entry("重新检查"); !notInText || key != "mod+r" {
		t.Errorf("重新检查: shortcut %q, not in text %v", key, notInText)
	}
	a.Post(func() { busy.Set(true) })
	a.Settle()
	if off, _, _ := entry("重新检查"); !off {
		t.Error("重新检查 enabled while the page is busy")
	}
	a.Post(func() { mounted.Set(false) })
	a.Settle()
	if off, _, _ := entry("查找"); !off {
		t.Error("查找 outlived the page")
	}
}

// Windows draws no menu bar but chooses items by their shortcuts, a role's own when it has none (but the editing roles', which the focused field handles): only the planned ones are there, and no Ctrl+W to close the window, which would end Spruce.
func TestApplicationMenuOnWindowsHasOnlyItsOwnShortcuts(t *testing.T) {
	root := core.NewRoot(core.RootOptions{Post: func(fn func()) { fn() }, Report: func(err error) { t.Errorf("graph failed: %v", err) }})
	t.Cleanup(root.Dispose)
	var keys []string
	var walk func(items []desktop.MenuItem)
	walk = func(items []desktop.MenuItem) {
		for _, it := range items {
			walk(it.Items)
			key := it.Shortcut
			if key == "" && !it.Role.EditsText() {
				key = it.Role.Shortcut(false)
			}
			if key != "" {
				keys = append(keys, key)
			}
		}
	}
	walk(applicationMenu("zh-Hans", menuState{nav: nav.NewNavigator(root, nav.Overview), away: inSight}))
	want := []string{"mod+,", "mod+q", "mod+o", "mod+shift+r", "mod+i", "mod+up", "mod+backspace", "mod+r", "mod+f", "mod+1", "mod+2", "mod+3", "mod+4", "mod+5", "mod+6", "mod+7", "mod+8", "mod+9", "mod+shift+h", "mod+["}
	if !slices.Equal(keys, want) {
		t.Errorf("shortcuts on Windows %v, want %v", keys, want)
	}
}

func TestMenuUpdatesAndHelp(t *testing.T) {
	root := core.NewRoot(core.RootOptions{Post: func(fn func()) { fn() }, Report: func(err error) { t.Errorf("graph failed: %v", err) }})
	t.Cleanup(root.Dispose)
	var opened []string
	checks := 0
	m := menuState{nav: nav.NewNavigator(root, nav.Overview), mac: true, blocked: true, version: "1.2.3", report: "report",
		update: func() { checks++ }, open: func(url string) { opened = append(opened, url) }}
	// Looking for an update changes nothing on the page, so an overlay does not hold it back.
	check := item(t, applicationMenu("zh-Hans", m), "Spruce", "检查更新…")
	if check.Disabled {
		t.Error("检查更新… disabled while blocked")
	}
	check.OnSelect()
	if checks != 1 {
		t.Error("检查更新… checked nothing")
	}
	m.updating = true
	if !item(t, applicationMenu("zh-Hans", m), "Spruce", "检查更新…").Disabled {
		t.Error("检查更新… enabled during a check")
	}
	for _, label := range []string{"Spruce 帮助", "更新日志", "报告问题"} {
		item(t, applicationMenu("zh-Hans", m), "帮助", label).OnSelect()
	}
	if want := []string{links.Site, links.Release("1.2.3"), "report"}; !slices.Equal(opened, want) {
		t.Errorf("帮助 opened %q, want %q", opened, want)
	}
}

// 操作, 拷贝 and 全选 run the page's commands, as far as the page can and nothing holds it.
func TestMenuActsOnThePagesSelection(t *testing.T) {
	var ran []string
	var can *core.Signal[bool]
	var n *nav.Navigator
	testlang.Start(t, core.AppRoot(func(app *core.Scope) {
		n = nav.NewNavigator(app, nav.Space)
		nav.Key.Provide(app, n)
		can = core.NewSignal(app, true)
		run := func(name string) func() { return func() { ran = append(ran, name) } }
		app.SetMainView(func(cx *core.Scope) core.Node {
			nav.UseCommands(cx, nav.Commands{Open: run("open"), Reveal: run("reveal"), Ask: run("ask"), Up: run("up"), Trash: run("trash"), Quit: run("quit"), Copy: run("copy"), SelectAll: run("all"),
				Can: func(nav.Command) bool { return can.Get() }})
			return core.Text{Content: "页面"}
		})
	}))
	roles := func(m menuState) (copied, all desktop.MenuItem) {
		for _, it := range item(t, applicationMenu("zh-Hans", m), "编辑").Items {
			switch it.Role {
			case desktop.MenuCopy:
				copied = it
			case desktop.MenuSelectAll:
				all = it
			}
		}
		return
	}
	free := menuState{nav: n, show: n.Go, away: inSight, mac: true}
	for _, label := range []string{"打开", "在访达中显示", "这是什么？", "上层文件夹", "移到废纸篓", "退出进程…"} {
		it := item(t, applicationMenu("zh-Hans", free), "操作", label)
		if it.Disabled || it.When != core.MenuNotEditing {
			t.Errorf("%s: %+v", label, it)
			continue
		}
		it.OnSelect()
	}
	copied, all := roles(free)
	copied.OnSelect()
	all.OnSelect()
	if want := []string{"open", "reveal", "ask", "up", "trash", "quit", "copy", "all"}; !slices.Equal(ran, want) {
		t.Errorf("ran %q, want %q", ran, want)
	}
	if !item(t, applicationMenu("zh-Hans", free), "操作", "快速查看").Disabled {
		t.Error("快速查看 enabled on a page without it")
	}
	off := func(what string, m menuState) {
		for _, it := range item(t, applicationMenu("zh-Hans", m), "操作").Items {
			if !it.Separator && !it.Disabled {
				t.Errorf("%s: %s enabled", what, it.Label)
			}
		}
		if copied, all := roles(m); copied.OnSelect != nil || all.OnSelect != nil || copied.Disabled || all.Disabled {
			t.Errorf("%s: 拷贝 and 全选 do not leave the text to its field: %+v %+v", what, copied, all)
		}
	}
	off("blocked", menuState{nav: n, show: n.Go, away: inSight, mac: true, blocked: true})
	can.Set(false)
	off("page can't", free)
}

func TestDockMenu(t *testing.T) {
	checks := 0
	var opened []nav.Route
	items := dockMenu("zh-Hans", false, func() { checks++ }, func(r nav.Route) { opened = append(opened, r) })
	for _, it := range items {
		if it.Disabled {
			t.Errorf("%s disabled", it.Label)
		}
		it.OnSelect()
	}
	if checks != 1 || !slices.Equal(opened, []nav.Route{nav.Space, nav.Uninstall, nav.History}) {
		t.Errorf("%d checks, opened %q", checks, opened)
	}
	if busy := dockMenu("zh-Hans", true, nil, nil); !busy[0].Disabled || busy[1].Disabled {
		t.Errorf("during a check: %+v", busy)
	}
}

// inSight is windows.away while the main window shows.
func inSight() bool { return false }

// The menu bar stays while the window is hidden with no icon to stand in for it. Its items then bring the window forward, and nothing happens to a page nobody sees.
func TestMenuShowsAHiddenWindowFirst(t *testing.T) {
	root := core.NewRoot(core.RootOptions{Post: func(fn func()) { fn() }, Report: func(err error) { t.Errorf("graph failed: %v", err) }})
	t.Cleanup(root.Dispose)
	n := nav.NewNavigator(root, nav.Space)
	var ran []string
	run := func(name string) func() { return func() { ran = append(ran, name) } }
	nav.Key.Provide(root, n)
	nav.UseCommands(root, nav.Commands{Refresh: run("refresh"), Find: run("find"), Open: run("open"), Trash: run("trash"), Quit: run("quit"), Copy: run("copy"), SelectAll: run("all")})
	var shown []nav.Route
	menu := applicationMenu("zh-Hans", menuState{nav: n, mac: true, away: func() bool { return true }, show: func(r nav.Route) { shown = append(shown, r) }})
	for _, path := range [][2]string{{"Spruce", "设置…"}, {"前往", "概览"}, {"操作", "移到废纸篓"}, {"显示", "重新检查"}, {"显示", "查找"}} {
		item(t, menu, path[0], path[1]).OnSelect()
	}
	if want := []nav.Route{nav.Settings, nav.Overview, "", "", ""}; !slices.Equal(shown, want) {
		t.Errorf("shown %q, want %q", shown, want)
	}
	for _, it := range item(t, menu, "编辑").Items {
		if it.OnSelect != nil {
			it.OnSelect()
		}
	}
	if len(ran) != 0 || len(shown) != 5 {
		t.Errorf("ran %q on a page out of sight, shown %d times", ran, len(shown))
	}
}

// 编辑 > 撤销 is the toast's 撤销 while it is offered and nothing holds the page; otherwise the role only serves the text it acts on, and stays enabled for it.
func TestMenuUndoIsTheToasts(t *testing.T) {
	root := core.NewRoot(core.RootOptions{Post: func(fn func()) { fn() }, Report: func(err error) { t.Errorf("graph failed: %v", err) }})
	t.Cleanup(root.Dispose)
	undos := 0
	m := menuState{nav: nav.NewNavigator(root, nav.Overview), away: inSight, mac: true}
	undo := func() desktop.MenuItem {
		items := item(t, applicationMenu("zh-Hans", m), "编辑").Items
		return items[slices.IndexFunc(items, func(it desktop.MenuItem) bool { return it.Role == desktop.MenuUndo })]
	}
	if it := undo(); it.OnSelect != nil || it.Disabled {
		t.Errorf("nothing to undo: %+v", it)
	}
	m.undo = func() { undos++ }
	undo().OnSelect()
	if undos != 1 {
		t.Errorf("%d undos", undos)
	}
	m.blocked = true
	if it := undo(); it.OnSelect != nil || it.Disabled {
		t.Errorf("blocked: %+v", it)
	}
	m.blocked, m.away = false, func() bool { return true }
	undo().OnSelect()
	if undos != 1 {
		t.Error("undid with the window out of sight")
	}
}
