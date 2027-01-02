// Package nav names the app's pages and moves between them: the routes, what the sidebar and each page's header show for a page (the one port of src/components/common/pages.tsx), and the Navigator the shell provides.
//
// The sidebar lists the pages (Pages). 系统垃圾, 开发者 and 安装包 are drill-down views of 概览: routes with a Parent, outside the sidebar, which light their parent's entry and draw a link back.
package nav

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit/tone"
	"spruce/apps/spruce/internal/ui/nav/locales"
)

// Route names a page, as the React app's route path without the slash.
type Route string

// The pages.
const (
	Overview    Route = "overview"
	SystemJunk  Route = "system-junk"
	DevJunk     Route = "dev-junk"
	Installers  Route = "installers"
	Uninstall   Route = "uninstall"
	Space       Route = "space"
	Maintenance Route = "maintenance"
	Health      Route = "health"
	Processes   Route = "processes"
	Connections Route = "connections"
	CPU         Route = "cpu"
	Memory      Route = "memory"
	GPU         Route = "gpu"
	Disk        Route = "disk"
	Network     Route = "network"
	Energy      Route = "energy"
	About       Route = "about"
	History     Route = "history"
	Settings    Route = "settings"
)

// Pages lists the sidebar's pages in its order; the drill-down views (SystemJunk, DevJunk, Installers) are not among them.
var Pages = []Route{Overview, Uninstall, Space, Maintenance, Health, Processes, Connections, CPU, Memory, GPU, Disk, Network, Energy, About, History, Settings}

// Start is the page the app opens on.
const Start = Overview

// Section names a group of the sidebar; its Title is what the sidebar shows. The first group, what Spruce does for the user, has none.
type Section string

// The sidebar's groups.
const (
	SectionMonitoring Section = "monitoring"
	SectionHardware   Section = "hardware"
)

// Title is the group's name in the language the app shows under cx.
func (s Section) Title(cx *core.Scope) string {
	msgs := locales.For(cx)
	switch s {
	case SectionMonitoring:
		return msgs.SectionMonitoring()
	case SectionHardware:
		return msgs.SectionHardware()
	}
	return ""
}

// Meta is what the sidebar and a page's header show for a page, besides its name (Route.Title) and what the header says under it (Route.Subtitle).
type Meta struct {
	Tone tone.Tone
	// Glyph names the page's icon in package icons.
	Glyph string
	// Section is the sidebar group the page is under ("" for none); Footer puts it in the sidebar's footer, drawn as a bare glyph.
	Section Section
	Footer  bool
	// Parent is the page a drill-down view belongs to: its header links back there and the sidebar lights it.
	Parent Route
}

var metas = map[Route]Meta{
	Overview:    {Tone: tone.Violet},
	SystemJunk:  {Tone: tone.Green, Parent: Overview},
	DevJunk:     {Tone: tone.Orange, Parent: Overview},
	Installers:  {Tone: tone.Pink, Parent: Overview},
	Uninstall:   {Tone: tone.Blue},
	Space:       {Tone: tone.Cyan},
	Maintenance: {Tone: tone.Amber},
	Health:      {Tone: tone.Red, Section: SectionMonitoring},
	Processes:   {Tone: tone.Violet, Glyph: "processes", Section: SectionMonitoring},
	Connections: {Tone: tone.Cyan, Glyph: "task/network", Section: SectionMonitoring},
	CPU:         {Tone: tone.Amber, Glyph: "cpu", Section: SectionHardware},
	Memory:      {Tone: tone.Violet, Glyph: "memory", Section: SectionHardware},
	GPU:         {Tone: tone.Pink, Glyph: "gpu", Section: SectionHardware},
	Disk:        {Tone: tone.Cyan, Glyph: "disk", Section: SectionHardware},
	Network:     {Tone: tone.Blue, Glyph: "network", Section: SectionHardware},
	Energy:      {Tone: tone.Green, Glyph: "battery", Section: SectionHardware},
	About:       {Tone: tone.Slate, Glyph: "display", Section: SectionHardware},
	History:     {Tone: tone.Slate, Footer: true},
	Settings:    {Tone: tone.Graphite, Footer: true},
}

// texts write each page's name and, for a page whose header has a fixed one, its subtitle.
var texts = map[Route]struct{ title, subtitle func(locales.Messages) string }{
	Overview:    {locales.Messages.OverviewTitle, nil},
	SystemJunk:  {locales.Messages.SystemJunkTitle, locales.Messages.SystemJunkSubtitle},
	DevJunk:     {locales.Messages.DevJunkTitle, locales.Messages.DevJunkSubtitle},
	Installers:  {locales.Messages.InstallersTitle, locales.Messages.InstallersSubtitle},
	Uninstall:   {locales.Messages.UninstallTitle, nil},
	Space:       {locales.Messages.SpaceTitle, nil},
	Maintenance: {locales.Messages.MaintenanceTitle, locales.Messages.MaintenanceSubtitle},
	Health:      {locales.Messages.HealthTitle, nil},
	Processes:   {locales.Messages.ProcessesTitle, nil},
	Connections: {locales.Messages.ConnectionsTitle, nil},
	CPU:         {locales.Messages.CpuTitle, nil},
	Memory:      {locales.Messages.MemoryTitle, nil},
	GPU:         {locales.Messages.GpuTitle, nil},
	Disk:        {locales.Messages.DiskTitle, nil},
	Network:     {locales.Messages.NetworkTitle, nil},
	Energy:      {locales.Messages.EnergyTitle, nil},
	About:       {locales.Messages.AboutTitle, nil},
	History:     {locales.Messages.HistoryTitle, nil},
	Settings:    {locales.Messages.SettingsTitle, nil},
}

// Meta returns what the sidebar and the header show for r.
func (r Route) Meta() Meta {
	m := metas[r]
	if m.Glyph == "" {
		m.Glyph = "page/" + string(r)
	}
	return m
}

// Title is the page's name in the language the app shows under cx; a binding that reads it follows a change.
func (r Route) Title(cx *core.Scope) string { return r.title(locales.For(cx)) }

// TileTitle is Title as the page's small tile in the sidebar has room for it.
func (r Route) TileTitle(cx *core.Scope) string {
	if r == Network {
		return locales.For(cx).NetworkTile()
	}
	return r.Title(cx)
}

// BackTo names the button that goes back to r, as Title.
func (r Route) BackTo(cx *core.Scope) string { return locales.For(cx).BackTo(r.Title(cx)) }

// Subtitle is what the page's header says under its name, as Title, "" for a page that says nothing there or what it shows now (kit.PageHeader).
func (r Route) Subtitle(cx *core.Scope) string {
	if t, ok := texts[r]; ok && t.subtitle != nil {
		return t.subtitle(locales.For(cx))
	}
	return ""
}

// TitleIn is Title in lang, a BCP 47 tag, for text made outside a scope.
func (r Route) TitleIn(lang string) string { return r.title(locales.In(lang)) }

func (r Route) title(msgs locales.Messages) string {
	if t, ok := texts[r]; ok {
		return t.title(msgs)
	}
	return ""
}

// Reading reports whether the sidebar shows r as a tile with its current figure.
func (r Route) Reading() bool {
	switch r {
	case CPU, Memory, GPU, Disk, Network, Energy:
		return true
	}
	return false
}

// IsLiveHardware reports whether r runs a live sysinfo monitor while shown.
func (r Route) IsLiveHardware() bool {
	switch r {
	case Health, Processes, CPU, Memory, GPU, Disk, Network, Connections, Energy, About:
		return true
	}
	return false
}

// SettingsTab is a tab of the 设置 page.
type SettingsTab string

// The 设置 page's tabs, in their order.
const (
	SettingsGeneral SettingsTab = "general"
	SettingsTray    SettingsTab = "tray"
	SettingsAuto    SettingsTab = "auto"
	SettingsCleanup SettingsTab = "cleanup"
	SettingsAlerts  SettingsTab = "alerts"
	SettingsAbout   SettingsTab = "about"

	// SettingsHealth and SettingsHistory are what a link to the CPU alert or to the kept history asks for: GoSettings opens the tab that holds it.
	SettingsHealth  SettingsTab = "health"
	SettingsHistory SettingsTab = "history"
)

// DevTab is a tab of the 开发者 view.
type DevTab string

// The 开发者 view's tabs.
const (
	DevProjects DevTab = "projects"
	DevTools    DevTab = "tools"
)

// SpaceView is what a link opens 空间透视 on when it asks for no folder to scan.
type SpaceView string

// What GoSpaceView opens.
const (
	// SpaceDisk is the startup disk: its scan when 空间透视 keeps one, else the start screen, on the disk's card.
	SpaceDisk SpaceView = "disk"
	// SpaceChanges is 最近变化 on the start screen.
	SpaceChanges SpaceView = "changes"
)

// Navigator holds the current page, where a drill-down view was entered from, and what a link asked the page it opens to show first (a 设置 tab, a category to reveal, a history filter, a 开发者 tab, an 概览 card, a 空间透视 folder). Each of those is read once by the page it is for (Take…), so the next visit opens plainly.
type Navigator struct {
	current     *core.Signal[Route]
	from        Route
	settingsTab SettingsTab
	reveal      string
	histKind    history.Kind
	histRun     string
	devTab      DevTab
	card        string
	spacePath   string
	spaceView   SpaceView
	process     *core.Signal[*ProcessRequest]
	connections *core.Signal[bool]

	// histAsked counts GoHistory's requests, so 操作历史 sees one made while it is already open.
	histAsked *core.Signal[int]
	// settingsAsked counts GoSettings's requests, so 设置 sees one made while it is already open.
	settingsAsked *core.Signal[int]
	// shown counts the times the main window came back after it was hidden, so 概览, which stayed mounted, checks again as it does when it opens.
	shown *core.Signal[int]

	// offsets are where each page was scrolled to when it was last shown (kit.Page with a ScrollKey), so going back to it lands there; a link that asks the page to show something (GoDrill with a category, GoOverviewCard, ...) drops its offset, since the page scrolls to that instead.
	offsets map[Route]core.Points
	// commands are the page commands registered with UseCommands, newest last; the newest is what the menu's 重新检查 and 查找 run.
	commands *core.Signal[[]*Commands]
	// canRefresh is CanRefresh's answer, which changes far less often than what a page's Busy reads.
	canRefresh *core.Memo[bool]
}

// NewNavigator returns a navigator on start.
func NewNavigator(cx *core.Scope, start Route) *Navigator {
	n := &Navigator{current: core.NewSignal(cx, start), process: core.NewSignal[*ProcessRequest](cx, nil), connections: core.NewSignal(cx, false), histAsked: core.NewSignal(cx, 0), settingsAsked: core.NewSignal(cx, 0), shown: core.NewSignal(cx, 0),
		offsets: map[Route]core.Points{}, commands: core.NewSignalFunc[[]*Commands](cx, nil, slices.Equal)}
	n.canRefresh = core.NewMemo(cx, func() bool {
		c := n.Commands()
		return c.Refresh != nil && (c.Busy == nil || !c.Busy())
	})
	return n
}

// Current returns the page shown; reading it subscribes.
func (n *Navigator) Current() Route { return n.current.Get() }

// Go shows page r. Entering a drill-down view remembers the page it was entered from, for Back.
func (n *Navigator) Go(r Route) {
	if r.Meta().Parent != "" {
		if cur := n.current.GetUntracked(); cur != r {
			n.from = cur
		}
	}
	n.current.Set(r)
}

// Back leaves a drill-down view: to the sidebar page it was entered from, else to its parent.
func (n *Navigator) Back() {
	cur := n.current.GetUntracked()
	to := cur.Meta().Parent
	if to == "" {
		return
	}
	if n.from != "" && n.from.InSidebar() {
		to = n.from
	}
	n.from = ""
	n.current.Set(to)
}

// InSidebar reports whether r is one of the sidebar's pages.
func (r Route) InSidebar() bool {
	for _, p := range Pages {
		if p == r {
			return true
		}
	}
	return false
}

// GoDrill opens the drill-down view r with categoryID expanded and scrolled to ("" for none).
func (n *Navigator) GoDrill(r Route, categoryID string) {
	n.reveal = categoryID
	if categoryID != "" {
		delete(n.offsets, r)
	}
	n.Go(r)
}

// TakeReveal returns the category GoDrill asked to reveal, or "", and forgets it.
func (n *Navigator) TakeReveal() string {
	c := n.reveal
	n.reveal = ""
	return c
}

// GoHistory opens 操作历史 with the filter of kind selected ("" for all) and the run runID expanded ("" for none).
func (n *Navigator) GoHistory(kind history.Kind, runID string) {
	n.histKind, n.histRun = kind, runID
	delete(n.offsets, History)
	n.histAsked.Set(n.histAsked.GetUntracked() + 1)
	n.Go(History)
}

// HistoryAsked counts GoHistory's requests; reading it subscribes, so 操作历史 takes a request made while it is open (查看 in a toast shown over it).
func (n *Navigator) HistoryAsked() int { return n.histAsked.Get() }

// TakeHistoryFilter returns what GoHistory asked for, or zero values, and forgets it.
func (n *Navigator) TakeHistoryFilter() (history.Kind, string) {
	k, r := n.histKind, n.histRun
	n.histKind, n.histRun = "", ""
	return k, r
}

// GoDevTab opens the 开发者 view on tab.
func (n *Navigator) GoDevTab(tab DevTab) {
	n.devTab = tab
	delete(n.offsets, DevJunk)
	n.Go(DevJunk)
}

// TakeDevTab returns the tab GoDevTab asked for, or "", and forgets it.
func (n *Navigator) TakeDevTab() DevTab {
	t := n.devTab
	n.devTab = ""
	return t
}

// GoOverviewCard opens 概览 scrolled to the card recID, expanded (空间变化's 去清理).
func (n *Navigator) GoOverviewCard(recID string) {
	n.card = recID
	delete(n.offsets, Overview)
	n.Go(Overview)
}

// TakeOverviewCard returns the card GoOverviewCard asked for, or "", and forgets it.
func (n *Navigator) TakeOverviewCard() string {
	c := n.card
	n.card = ""
	return c
}

// GoSpace opens 空间透视 and starts its scan of path, a folder (空间变化's 在空间透视中查看) or where a disk is mounted.
func (n *Navigator) GoSpace(path string) {
	n.spacePath = path
	delete(n.offsets, Space)
	n.Go(Space)
}

// TakeSpacePath returns the folder GoSpace asked for, or "", and forgets it; 空间透视 reads it once as it opens.
func (n *Navigator) TakeSpacePath() string {
	p := n.spacePath
	n.spacePath = ""
	return p
}

// GoSpaceView opens 空间透视 on view without starting a scan. A scan that runs goes on, and shows instead.
func (n *Navigator) GoSpaceView(view SpaceView) {
	n.spaceView = view
	delete(n.offsets, Space)
	n.Go(Space)
}

// TakeSpaceView returns what GoSpaceView asked for, or "", and forgets it; 空间透视 reads it once as it opens.
func (n *Navigator) TakeSpaceView() SpaceView {
	v := n.spaceView
	n.spaceView = ""
	return v
}

// ProcessRequest is what a link asks 进程 to select: the app App by its name, else Process.
type ProcessRequest struct {
	App     string
	Process sysinfo.ProcessUsage
	// Sort is the key of the column to sort by, "" to keep the order there is.
	Sort string
}

// GoProcess opens 进程 with p selected. p carries the sampled identity, so a reused PID cannot select a different process; one known by its PID and name alone, as an alert has it, has no Created.
func (n *Navigator) GoProcess(p sysinfo.ProcessUsage) { n.goProcesses(ProcessRequest{Process: p}) }

// GoApp opens 进程 with the app called name selected ("" for none), the list sorted by the column sort ("" to keep its order).
func (n *Navigator) GoApp(name, sort string) { n.goProcesses(ProcessRequest{App: name, Sort: sort}) }

func (n *Navigator) goProcesses(r ProcessRequest) {
	n.process.Set(&r)
	n.Go(Processes)
}

// TakeProcess returns what GoProcess or GoApp asked for, or nil, and forgets it; reading it subscribes, so 进程 takes a request made while it is open.
func (n *Navigator) TakeProcess() *ProcessRequest {
	r := n.process.Get()
	if r != nil {
		n.process.Set(nil)
	}
	return r
}

// GoConnections opens 连接 with every connection listed, whatever the search left there leaves out.
func (n *Navigator) GoConnections() {
	n.connections.Set(true)
	n.Go(Connections)
}

// TakeConnections reports whether GoConnections was called, and forgets it; reading it subscribes, as TakeProcess.
func (n *Navigator) TakeConnections() bool {
	asked := n.connections.Get()
	if asked {
		n.connections.Set(false)
	}
	return asked
}

// GoSettings shows 设置 on tab, as a link that names the setting it is about does (开发者垃圾's 更改文件夹 opens 清理).
func (n *Navigator) GoSettings(tab SettingsTab) {
	n.settingsTab = tab
	if tab != "" {
		delete(n.offsets, Settings)
	}
	n.settingsAsked.Set(n.settingsAsked.GetUntracked() + 1)
	n.current.Set(Settings)
}

// SettingsAsked counts GoSettings's requests; reading it subscribes, so 设置 takes a request made while it is open (the menu bar's 自动清理 item over a window on 设置).
func (n *Navigator) SettingsAsked() int { return n.settingsAsked.Get() }

// WindowShown records that the main window came back after it was hidden (关闭窗口后继续在菜单栏运行), which keeps the page mounted.
func (n *Navigator) WindowShown() { n.shown.Set(n.shown.GetUntracked() + 1) }

// Shown counts WindowShown's calls; reading it subscribes, so 概览 treats the window coming back like opening it.
func (n *Navigator) Shown() int { return n.shown.Get() }

// TakeSettingsTab returns the tab GoSettings asked for, or "" when 设置 was opened without one, and forgets it, so the next visit opens on the tab 设置 showed last.
func (n *Navigator) TakeSettingsTab() SettingsTab {
	t := n.settingsTab
	n.settingsTab = ""
	return t
}

// ScrollOffset returns where page r was scrolled to when it was last shown, 0 for its top.
func (n *Navigator) ScrollOffset(r Route) core.Points { return n.offsets[r] }

// SetScrollOffset records where page r is scrolled to, for ScrollOffset.
func (n *Navigator) SetScrollOffset(r Route, y core.Points) {
	if y <= 0 {
		delete(n.offsets, r)
		return
	}
	n.offsets[r] = y
}

// Command names one of the commands on what the page shown has selected or open, for Commands.Can.
type Command string

// The commands Can answers for, each the field of Commands with its name.
const (
	CommandOpen      Command = "open"
	CommandReveal    Command = "reveal"
	CommandPreview   Command = "preview"
	CommandAsk       Command = "ask"
	CommandTrash     Command = "trash"
	CommandQuit      Command = "quit"
	CommandUp        Command = "up"
	CommandCopy      Command = "copy"
	CommandSelectAll Command = "select-all"
)

// Commands are what the page shown does for the app's own commands; each may be nil for a page without it. Refresh and Find are the menu's 重新检查 (Cmd+R) and 查找 (Cmd+F). Busy, when set, reports that Refresh cannot run now (a check or a clean runs); reading it subscribes.
type Commands struct {
	Refresh, Find func()
	Busy          func() bool

	// Open, Reveal (in Finder or Explorer), Preview (Quick Look), Ask (what it is), Trash, Quit (a process, once confirmed) and Copy act on the page's selection, SelectAll selects every item it can and Up goes to the parent folder.
	Open, Reveal, Preview, Ask, Trash, Quit, Up, Copy, SelectAll func()
	// Can reports whether a command the page has can run now (something is selected, nothing holds the page); nil means each of them always can. Reading it subscribes.
	Can func(Command) bool
}

// UseCommands registers c as the page's commands while cx lives; a page calls it as it is made, and the commands go with the page.
func UseCommands(cx *core.Scope, c Commands) {
	n := Use(cx)
	if n == nil {
		return
	}
	entry := &c
	n.commands.Update(func(all []*Commands) []*Commands { return append(slices.Clone(all), entry) })
	cx.Cleanup(func() {
		n.commands.Update(func(all []*Commands) []*Commands {
			return slices.DeleteFunc(slices.Clone(all), func(e *Commands) bool { return e == entry })
		})
	})
}

// Commands returns the commands the newest page registered with UseCommands, the zero Commands when none did; reading it subscribes.
func (n *Navigator) Commands() Commands {
	all := n.commands.Get()
	if len(all) == 0 {
		return Commands{}
	}
	return *all[len(all)-1]
}

// CanRefresh reports whether the newest page's Refresh can run now: it has one and its Busy does not say no. Reading it subscribes, but only to the answer, so a Busy that reads a check's every step does not wake the reader at each one.
func (n *Navigator) CanRefresh() bool { return n.canRefresh.Get() }

// Key provides the shell's Navigator to the pages.
var Key = core.NewKey[*Navigator]("spruce.nav", nil)

// Use returns the Navigator the shell provides.
func Use(cx *core.Scope) *Navigator { return Key.Use(cx) }
