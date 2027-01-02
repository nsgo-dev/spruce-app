package shell

import (
	"runtime"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/ui/links"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/settings"
	sharedlocales "spruce/apps/spruce/internal/ui/shared/locales"
	"spruce/apps/spruce/internal/ui/shell/locales"
	"spruce/apps/spruce/internal/ui/store"
	"spruce/apps/spruce/internal/ui/updates"
	applocales "spruce/apps/spruce/locales"
)

// menuState is what the application menu shows and does.
type menuState struct {
	nav *nav.Navigator
	// blocked is set while an overlay holds the sidebar: nothing in the menu then changes the page or acts on it.
	blocked bool
	// undo is the toast's 撤销, nil while none is offered.
	undo func()
	// mac adds what only the Mac's menu bar has.
	mac bool
	// updating is set while 检查更新… would do nothing (updates.Busy).
	updating bool
	// version is the version running, "" in a development build, and report the form for a problem with it (links.NewIssue).
	version, report string

	// update is 检查更新…, quit 退出 Spruce, which asks first while a run is active, and open shows an address in the browser.
	update, quit func()
	open         func(url string)
	// show brings the main window forward on a page (windows.show), and away reports whether it is out of sight (windows.away): the menu bar stays while it is hidden with no icon to stand in for it.
	show func(nav.Route)
	away func() bool
}

// applicationMenu is the application menu in lang, a BCP 47 tag, but for the items with a role, which NSGo labels: the app menu; 编辑, whose 撤销 is the toast's and whose 拷贝 and 全选 act on the page's items when no text takes them; 操作 with the commands on the page's selection; 显示 with 重新检查 and 查找; 前往 with the sidebar's pages and 返回 from a drill-down view; and on a Mac 窗口 and 帮助. The page shown registers its commands with nav.UseCommands; reading the menu subscribes to the page and its commands. Windows draws no menu bar but chooses the items by their shortcuts, the roles' own too, so 窗口 is left out there: its Ctrl+W would close the window, which ends Spruce.
func applicationMenu(lang string, m menuState) []desktop.MenuItem {
	msgs := locales.In(lang)
	sep := desktop.MenuItem{Separator: true}
	n, cmds := m.nav, m.nav.Commands()
	able := func(c nav.Command, fn func()) bool {
		return !m.blocked && fn != nil && (cmds.Can == nil || cmds.Can(c))
	}
	// seen is fn while the page can be seen; what the user does to a page out of sight only brings it back.
	seen := func(fn func()) func() {
		if fn == nil {
			return nil
		}
		return func() {
			if m.away() {
				m.show("")
				return
			}
			fn()
		}
	}
	action := func(c nav.Command, label, shortcut string, fn func()) desktop.MenuItem {
		return desktop.MenuItem{Label: label, Shortcut: shortcut, When: core.MenuNotEditing, Disabled: !able(c, fn), OnSelect: seen(fn)}
	}
	// The items with an editing role stay enabled for the text they act on, so an unavailable command only takes the callback away.
	role := func(role desktop.MenuRole, able bool, fn func()) desktop.MenuItem {
		if !able {
			return desktop.MenuItem{Role: role}
		}
		return desktop.MenuItem{Role: role, OnSelect: func() {
			if !m.away() {
				fn()
			}
		}}
	}
	goTo := make([]desktop.MenuItem, 0, len(nav.Pages)+2)
	for i, r := range nav.Pages {
		shortcut := ""
		switch {
		case i < 9:
			shortcut = "mod+" + strconv.Itoa(i+1)
		case r == nav.History:
			shortcut = "mod+shift+h"
		}
		goTo = append(goTo, desktop.MenuItem{Label: r.TitleIn(lang), Shortcut: shortcut, Disabled: m.blocked, OnSelect: func() { m.show(r) }})
	}
	goTo = append(goTo, sep, desktop.MenuItem{Label: msgs.MenuBack(), Shortcut: "mod+[", Disabled: m.blocked || n.Current().Meta().Parent == "", OnSelect: seen(n.Back)})
	about := []desktop.MenuItem{{Role: desktop.MenuAbout}, {Label: msgs.MenuUpdates(), Disabled: m.updating, OnSelect: m.update}, sep,
		{Label: msgs.MenuSettings(), Shortcut: "mod+,", Disabled: m.blocked, OnSelect: func() { m.show(nav.Settings) }}, sep}
	// Quick Look is the Mac's, on the key Finder gives it.
	fileManager, quickLook := applocales.In(lang).FileManagerWindows(), ""
	if m.mac {
		about = append(about, desktop.MenuItem{Role: desktop.MenuServices}, sep)
		fileManager, quickLook = applocales.In(lang).FileManagerMac(), "mod+y"
	}
	menu := []desktop.MenuItem{
		{Label: "Spruce", Items: append(about,
			desktop.MenuItem{Role: desktop.MenuHide}, desktop.MenuItem{Role: desktop.MenuHideOthers}, desktop.MenuItem{Role: desktop.MenuShowAll}, sep,
			desktop.MenuItem{Label: msgs.MenuQuit(), Shortcut: "mod+q", OnSelect: m.quit})},
		{Label: msgs.MenuEdit(), Items: []desktop.MenuItem{
			role(desktop.MenuUndo, !m.blocked && m.undo != nil, m.undo), {Role: desktop.MenuRedo}, sep,
			{Role: desktop.MenuCut}, role(desktop.MenuCopy, able(nav.CommandCopy, cmds.Copy), cmds.Copy), {Role: desktop.MenuPaste},
			role(desktop.MenuSelectAll, able(nav.CommandSelectAll, cmds.SelectAll), cmds.SelectAll),
		}},
		{Label: msgs.MenuActions(), Items: []desktop.MenuItem{
			action(nav.CommandOpen, msgs.MenuOpen(), "mod+o", cmds.Open),
			action(nav.CommandReveal, sharedlocales.In(lang).RevealIn(fileManager), "mod+shift+r", cmds.Reveal),
			action(nav.CommandPreview, msgs.MenuPreview(), quickLook, cmds.Preview),
			action(nav.CommandAsk, msgs.MenuAsk(), "mod+i", cmds.Ask), sep,
			action(nav.CommandUp, msgs.MenuUp(), "mod+up", cmds.Up), sep,
			action(nav.CommandTrash, msgs.MenuTrash(), "mod+backspace", cmds.Trash),
			action(nav.CommandQuit, msgs.MenuQuitProcess(), "", cmds.Quit),
		}},
		{Label: msgs.MenuView(), Items: []desktop.MenuItem{
			{Label: msgs.MenuCheckAgain(), Shortcut: "mod+r", When: core.MenuNotEditing, Disabled: m.blocked || !n.CanRefresh(), OnSelect: seen(cmds.Refresh)},
			{Label: msgs.MenuFind(), Shortcut: "mod+f", Disabled: m.blocked || cmds.Find == nil, OnSelect: seen(cmds.Find)},
		}},
		{Label: msgs.MenuGo(), Items: goTo},
	}
	if !m.mac {
		return menu
	}
	page := func(label, url string) desktop.MenuItem {
		return desktop.MenuItem{Label: label, OnSelect: func() { m.open(url) }}
	}
	return append(menu,
		desktop.MenuItem{Label: msgs.MenuWindow(), Role: desktop.MenuWindowMenu, Items: []desktop.MenuItem{
			{Role: desktop.MenuMinimize}, {Role: desktop.MenuZoom}, {Role: desktop.MenuToggleFullScreen}, sep,
			{Role: desktop.MenuClose}, sep, {Role: desktop.MenuBringAllToFront},
		}},
		desktop.MenuItem{Label: msgs.MenuHelp(), Role: desktop.MenuHelpMenu, Items: []desktop.MenuItem{
			page(msgs.MenuSpruceHelp(), links.Site), page(msgs.MenuReleaseNotes(), links.Release(m.version)), page(msgs.MenuReport(), m.report),
		}},
	)
}

// mountMenu keeps the application menu current: the menu bar on macOS, and on Windows, where the window has none, its shortcuts alone.
func mountMenu(app *core.Scope, stores *store.Stores, w *windows) {
	version := stores.Settings.About().Version
	m := menuState{nav: w.nav, mac: runtime.GOOS == "darwin", version: version, report: links.NewIssue(version, settings.SystemName(runtime.GOOS), runtime.GOARCH),
		update: func() {
			w.show("")
			updates.Check(app)
		},
		quit: w.quit, show: w.show, away: w.away,
		open: opener(app, stores.Toasts)}
	app.Effect(func() {
		m.blocked, m.updating = stores.Block.Blocked(), updates.Busy(app)
		m.undo = nil
		if stores.Undo.Offered() {
			m.undo = stores.Undo.Start
		}
		desktop.SetApplicationMenu(app, applicationMenu(i18n.Language(app), m))
	})
}
