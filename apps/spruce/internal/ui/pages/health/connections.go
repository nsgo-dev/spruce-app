package health

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/kit/table"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

// connectionTableID is the TestID of the table of connections.
const connectionTableID = "connection-table"

const (
	lookupTimeout = 3 * time.Second
	// hostsKept bounds the names a page remembers.
	hostsKept = 512
)

// hostName is the name of a connection's remote address, once the user asked for it.
type hostName struct {
	name   string
	status hostStatus
}

// hostStatus is how far the lookup of a hostName is.
type hostStatus uint8

const (
	hostUnasked hostStatus = iota
	hostAsking
	hostNone
	hostFound
)

// text is what the connection shows of h, "" while nobody asked.
func (h hostName) text(m locales.Messages) string {
	switch h.status {
	case hostAsking:
		return m.ConnectionLookingUp()
	case hostNone:
		return m.ConnectionNoHost()
	}
	return h.name
}

// The columns of the connections beside the processes' (colName, colPID).
const (
	colRemote   = "remote"
	colLocal    = "local"
	colService  = "service"
	colProtocol = "protocol"
	colState    = "state"
	colLatency  = "latency"
	colDownload = "download"
	colUpload   = "upload"
	colReceived = "received"
	colSent     = "sent"
)

// connectionRow is a connection with its app's name and program, and its throughput, nil when unknown.
type connectionRow struct {
	sysinfo.Connection
	Key, Program, Command, Owner string
	Rate                         *sysinfo.NetworkIO
}

func (r connectionRow) program() program { return program{r.Program, r.Command, r.Owner} }

// remoteHost is the address without its port, "" when the connection has none.
func (r connectionRow) remoteHost() string {
	host, _, _ := net.SplitHostPort(r.Remote)
	return host
}

// canLookUp reports whether the remote address is one a name can be asked for.
func (r connectionRow) canLookUp() bool {
	ip := net.ParseIP(r.remoteHost())
	return ip != nil && !ip.IsUnspecified()
}

// value is r's figure in a column of numbers, -1 when unknown.
func (r connectionRow) value(by string) float64 {
	switch by {
	case colLatency:
		ms, _, _ := strings.Cut(strings.TrimSpace(r.Latency), " ")
		if v, err := strconv.ParseFloat(ms, 64); err == nil {
			return v
		}
	case colDownload:
		if r.Rate != nil {
			return r.Rate.DownloadPerSec
		}
	case colUpload:
		if r.Rate != nil {
			return r.Rate.UploadPerSec
		}
	case colReceived:
		if r.Traffic != nil {
			return float64(r.Traffic.Received)
		}
	case colSent:
		if r.Traffic != nil {
			return float64(r.Traffic.Sent)
		}
	case string(colPID):
		return float64(r.PID)
	}
	return -1
}

func (r connectionRow) figure(by string) string {
	v := r.value(by)
	switch {
	case v < 0:
		return unknown
	case by == colLatency:
		return strconv.FormatFloat(v, 'f', 0, 64) + " ms"
	case by == colDownload, by == colUpload:
		return rateText(v)
	case v == 0:
		return "0"
	}
	return FormatBytes(v)
}

// stateText puts a state of the system's in words, the many of a connection that ends in one; what it does not know it leaves as it is.
func stateText(m locales.Messages, state string) string {
	switch strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.ToLower(state)) {
	case "established":
		return m.StateEstablished()
	case "listen":
		return m.StateListening()
	case "synsent", "synreceived", "synrecv", "synrcvd":
		return m.StateConnecting()
	case "finwait1", "finwait2", "closewait", "closing", "lastack", "timewait":
		return m.StateClosing()
	case "none":
		return ""
	}
	return state
}

// connectionChoices are what the user chose to see on 连接, kept from one visit to the next while the app runs (Provide).
type connectionChoices struct {
	query   *core.Signal[string]
	sorting *core.Signal[table.Sort]
}

var connectionChoicesKey = core.NewKey[*connectionChoices]("spruce.health.connections", nil)

func newConnectionChoices(cx *core.Scope) *connectionChoices {
	return &connectionChoices{query: core.NewSignal(cx, ""), sorting: core.NewSignal(cx, connectionSort())}
}

// connectionList is the 连接 page's own state.
type connectionList struct {
	cx      *core.Scope
	s       *State
	resolve func(ctx context.Context, host string) ([]string, error)

	*connectionChoices
	selected *core.Signal[*connectionRow]
	hosts    *core.Signal[map[string]hostName]
	icons    *programIcons
	search   *core.Ref
	aside    *aside
	get      func() connections
}

// connections are the connections at one time, what each sends and receives, and whether they could be read.
type connections struct {
	rows   []sysinfo.Connection
	rates  map[sysinfo.ConnectionKey]sysinfo.NetworkIO
	status pollStatus
}

// ConnectionsPage is the 连接 page.
func ConnectionsPage(cx *core.Scope) core.Node {
	deps := DepsKey.Use(cx)
	feed := watchTraffic(cx, deps.Runner, true)
	l := newConnectionList(cx, newState(cx, deps.Sysinfo, noSensors), func() connections {
		return connections{feed.snapshot.Get().Rows, feed.links.Get(), feed.status.Get()}
	}, net.DefaultResolver.LookupAddr)
	return translated(l.page)
}

// connectionSort puts what moves data first where the system tells, and goes by app elsewhere.
func connectionSort() table.Sort {
	if runtime.GOOS == "darwin" {
		return table.Sort{Key: colDownload, Descending: true}
	}
	return table.Sort{Key: string(colName)}
}

func newConnectionList(cx *core.Scope, s *State, read func() connections, resolve func(context.Context, string) ([]string, error)) *connectionList {
	kept := connectionChoicesKey.Use(cx)
	if kept == nil {
		kept = newConnectionChoices(cx)
	}
	l := &connectionList{cx: cx, s: s, resolve: resolve, connectionChoices: kept,
		selected: core.NewSignal[*connectionRow](cx, nil), hosts: core.NewSignalFunc(cx, map[string]hostName{}, nil),
		icons: programIconsOf(cx), search: new(core.Ref), aside: newAside(cx)}
	l.get = hold(cx, s, read, func(c connections) bool { return c.status == pollDone })
	if n := nav.Use(cx); n != nil {
		cx.Effect(func() {
			if n.TakeConnections() {
				l.query.Set("")
			}
		})
	}
	return l
}

func (l *connectionList) host(m locales.Messages, address string) string {
	return l.hosts.Get()[address].text(m)
}

// lookUp asks the system's DNS for the name of an address, which the user pressed for.
func (l *connectionList) lookUp(address string) {
	set := func(h hostName) {
		known := l.hosts.GetUntracked()
		if len(known) >= hostsKept {
			known = map[string]hostName{}
		}
		known[address] = h
		l.hosts.Set(known)
	}
	set(hostName{status: hostAsking})
	async.Do(l.cx, l.cx.Context(), func(ctx context.Context) ([]string, error) {
		ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
		defer cancel()
		return l.resolve(ctx, address)
	}, func(names []string, err error) {
		if err != nil || len(names) == 0 {
			set(hostName{status: hostNone})
			return
		}
		set(hostName{name: strings.TrimSuffix(names[0], "."), status: hostFound})
	})
}

// all are the connections with their processes' names, in no order.
func (l *connectionList) all(m locales.Messages) []connectionRow {
	now := l.get()
	processes := map[int32]sysinfo.ProcessUsage{}
	for _, p := range allProcesses(l.s.WithProcesses()) {
		processes[p.PID] = p
	}
	rows := make([]connectionRow, len(now.rows))
	seen := map[sysinfo.ConnectionKey]int{}
	for i, c := range now.rows {
		id := c.Key()
		r := connectionRow{Connection: c, Key: fmt.Sprintf("%d %s %s %s", c.PID, c.Protocol, c.Local, c.Remote)}
		// Sockets that share an address, as several do for multicast, tell apart by their order only.
		if n := seen[id]; n > 0 {
			r.Key += " " + strconv.Itoa(n)
		}
		seen[id]++
		p := processes[c.PID]
		r.App, r.Program, r.Command, r.Owner = cmp.Or(p.Name, c.App, m.ConnectionUnknownApp()), p.Executable, cmp.Or(p.Command, c.App), p.Owner
		if rate, ok := now.rates[id]; ok && c.Traffic != nil {
			r.Rate = &rate
		}
		rows[i] = r
	}
	return rows
}

func (l *connectionList) find(m locales.Messages, rows []connectionRow) []connectionRow {
	q := kit.SearchText(l.query.Get())
	if q == "" {
		return rows
	}
	var out []connectionRow
	for _, c := range rows {
		text := fmt.Sprint(c.App, " ", c.PID, " ", c.Local, " ", c.Remote, " ", c.State, " ", stateText(m, c.State), " ", c.Service, " ", c.Protocol, " ", c.Interface, " ", l.host(m, c.remoteHost()))
		if strings.Contains(strings.ToLower(text), q) {
			out = append(out, c)
		}
	}
	return out
}

func sortConnections(m locales.Messages, rows []connectionRow, by table.Sort) {
	texts := map[string]func(connectionRow) string{
		string(colName): func(r connectionRow) string { return strings.ToLower(r.App) },
		colRemote:       func(r connectionRow) string { return r.Remote },
		colLocal:        func(r connectionRow) string { return r.Local },
		colService:      func(r connectionRow) string { return r.Service },
		colProtocol:     func(r connectionRow) string { return r.Protocol },
		colState:        func(r connectionRow) string { return stateText(m, r.State) },
	}
	slices.SortStableFunc(rows, func(a, b connectionRow) int {
		c := 0
		if text := texts[by.Key]; text != nil {
			c = strings.Compare(text(a), text(b))
		} else {
			av, bv := a.value(by.Key), b.value(by.Key)
			if (av < 0) != (bv < 0) {
				return cmp.Compare(bv, av)
			}
			c = cmp.Compare(av, bv)
		}
		if by.Descending {
			c = -c
		}
		return cmp.Or(c, cmp.Compare(a.App, b.App), cmp.Compare(a.PID, b.PID), cmp.Compare(a.Remote, b.Remote), cmp.Compare(a.Local, b.Local))
	})
}

// selectedKey is the key of the selected row, "" for none (tracked).
func (l *connectionList) selectedKey() string {
	if r := l.selected.Get(); r != nil {
		return r.Key
	}
	return ""
}

// inspecting reports whether the inspector shows (tracked).
func (l *connectionList) inspecting() bool { return l.selected.Get() != nil && !l.aside.shut.Get() }

func (l *connectionList) page(cx *core.Scope) core.Node {
	m := locales.For(cx)
	all := core.NewMemoFunc(cx, func() []connectionRow { return l.all(m) }, nil)
	rows := core.NewMemoFunc(cx, func() []connectionRow {
		found := slices.Clone(l.find(m, all.Get()))
		sortConnections(m, found, l.sorting.Get())
		return found
	}, nil)
	choose := func(key string) {
		list := core.Untracked(cx, rows.Get)
		l.aside.show()
		if i := slices.IndexFunc(list, func(r connectionRow) bool { return r.Key == key }); i >= 0 {
			l.selected.Set(&list[i])
			return
		}
		l.selected.Set(nil)
	}
	useSearchAndReveal(cx, l.search, nil, nil, nav.Commands{})
	columns := l.columns(m)
	return tablePage{TestID: "connections-page", Problem: watchErrorBanner(l.s), Panel: l.inspector(all.Get), PanelShown: l.inspecting, ClosePanel: l.aside.close,
		Header: kit.PageHeader{Route: nav.Connections, Subtitle: func() string {
			if status := l.get().status; status != pollDone {
				return status.text(m)
			}
			apps := map[int32]struct{}{}
			for _, r := range all.Get() {
				apps[r.PID] = struct{}{}
			}
			return m.ConnectionCounts(len(all.Get()), len(apps))
		}},
		Toolbar: line(
			kit.SearchField{TestID: "connection-search", Label: m.ConnectionSearchHint(), Value: l.query.Get, OnChange: l.query.Set, Ref: l.search,
				OnEscape: func() {
					if core.Untracked(cx, l.inspecting) {
						l.aside.close()
					}
				},
				OnMove: func(delta int) {
					choose(core.Untracked(cx, func() string {
						return moved(rows.Get(), func(r connectionRow) string { return r.Key }, l.selectedKey(), delta)
					}))
				}},
			pauseButton(m, l.s),
		),
		Table: table.Table[connectionRow]{TestID: connectionTableID, Label: func() string { return nav.Connections.Title(cx) },
			Columns: func() []table.Column[connectionRow] { return columns },
			Rows:    rows.Get, Key: func(r connectionRow) string { return r.Key }, Sort: l.sorting.Get, OnSort: l.sorting.Set,
			Selected: l.selectedKey, OnSelect: choose, OnPress: func(string) { l.aside.show() }, OnActivate: func(string) { l.aside.show() }, Ref: &l.aside.table,
			OnContextMenu: func(_ string, at core.Point) { popMenu(cx, l.menu(cx, m), at) },
			Empty: tableNote(cx, func() string {
				if status := l.get().status; status != pollDone {
					return status.text(m)
				}
				return m.NoMatches()
			}),
		}}
}

// remoteText is where a connection goes, by name once it is known.
func (l *connectionList) remoteText(r connectionRow) string {
	host, port, err := net.SplitHostPort(r.Remote)
	if h := l.hosts.Get()[host]; err == nil && h.status == hostFound {
		return net.JoinHostPort(h.name, port)
	}
	if host == "" || host == "*" || port == "*" || port == "0" {
		return "*"
	}
	return r.Remote
}

func (l *connectionList) columns(m locales.Messages) []table.Column[connectionRow] {
	secondary := func(connectionRow) table.Emphasis { return table.Secondary }
	text := func(key, title string, width core.Points, rank int, value, tip func(connectionRow) string, emphasis func(connectionRow) table.Emphasis) table.Column[connectionRow] {
		return table.Column[connectionRow]{Drop: rank, Key: key, Title: title, Width: width, Text: value, Tooltip: tip, Emphasis: emphasis}
	}
	number := func(key, title string, width core.Points, rank int, quiet bool) table.Column[connectionRow] {
		return table.Column[connectionRow]{Drop: rank, Key: key, Title: title, Width: width, Align: table.AlignEnd, DescendingFirst: true,
			Text: func(r connectionRow) string { return r.figure(key) },
			Emphasis: func(r connectionRow) table.Emphasis {
				switch {
				case r.figure(key) == unknown, r.figure(key) == "0":
					return table.Muted
				case quiet:
					return table.Secondary
				}
				return table.Normal
			}}
	}
	remote := func(r connectionRow) string {
		text := l.remoteText(r)
		if text == "*" && stateText(m, r.State) == m.StateListening() {
			return m.ListeningOn(r.Local)
		}
		return text
	}
	name := text(string(colName), m.ProcessColumn(), 146, 0, func(r connectionRow) string { return r.App }, func(r connectionRow) string { return r.App + " · " + strconv.Itoa(int(r.PID)) }, nil)
	name.Render = func(cx *core.Scope, c table.Cell[connectionRow]) core.Node {
		return iconAndName(cx, l.icons, c, connectionRow.program)
	}
	to := text(colRemote, m.ColumnRemote(), 0, 0, remote, func(r connectionRow) string { return r.Remote }, func(r connectionRow) table.Emphasis {
		switch text := l.remoteText(r); {
		case text != "*":
			return table.Normal
		case remote(r) != text:
			return table.Secondary
		}
		return table.Muted
	})
	to.Flexible, to.MinWidth = true, 132
	columns := []table.Column[connectionRow]{name, to,
		text(colService, m.ColumnService(), 80, 3, func(r connectionRow) string { return r.Service }, func(r connectionRow) string {
			if r.Service == "" {
				return ""
			}
			return m.ConnectionServiceNote()
		}, nil),
		text(colLocal, m.ColumnLocal(), 132, 8, func(r connectionRow) string { return r.Local }, func(r connectionRow) string { return r.Local }, secondary),
		text(colProtocol, m.ColumnProtocol(), 68, 7, func(r connectionRow) string { return strings.TrimRight(r.Protocol, "46") }, func(r connectionRow) string { return r.Protocol }, secondary),
		text(colState, m.ColumnState(), 90, 4, func(r connectionRow) string { return stateText(m, r.State) }, func(r connectionRow) string { return r.State }, secondary),
	}
	if runtime.GOOS == "darwin" {
		columns = append(columns,
			number(colLatency, m.ColumnLatency(), 68, 9, true),
			number(colDownload, m.Download(), 96, 1, false),
			number(colUpload, m.Upload(), 76, 2, false),
			number(colReceived, m.ColumnReceived(), 76, 5, true),
			number(colSent, m.ColumnSent(), 76, 6, true))
	}
	pid := text(string(colPID), "PID", 60, 10, func(r connectionRow) string { return strconv.Itoa(int(r.PID)) }, nil, secondary)
	pid.Align = table.AlignEnd
	return append(columns, pid)
}

// menu is the selected row's.
func (l *connectionList) menu(cx *core.Scope, m locales.Messages) []desktop.MenuItem {
	r := l.selected.GetUntracked()
	if r == nil {
		return nil
	}
	var items []desktop.MenuItem
	if r.Remote != "" {
		items = append(items, desktop.MenuItem{Label: m.CopyRemote(), OnSelect: func() { cx.SetClipboard(r.Remote) }})
	}
	items = append(items, desktop.MenuItem{Label: m.CopyLocal(), OnSelect: func() { cx.SetClipboard(r.Local) }})
	if r.canLookUp() && l.hosts.GetUntracked()[r.remoteHost()].status == hostUnasked {
		items = append(items, desktop.MenuItem{Separator: true}, desktop.MenuItem{Label: m.ConnectionLookup(), OnSelect: func() { l.lookUp(r.remoteHost()) }})
	}
	return items
}

// inspector is the panel of the selected connection, nothing while there is none.
func (l *connectionList) inspector(all func() []connectionRow) core.Node {
	key := core.NewMemo(l.cx, l.selectedKey)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if key.Get() == "" {
			return core.Group{}
		}
		return l.inspect(cx, *l.selected.GetUntracked(), all)
	})
}

// addressFact is an address under its name, as one of the sixth version needs the panel's width.
func addressFact(p kit.Palette, label, address string) core.Node {
	value := kit.Tabular(kit.Text(address, kit.FontBody, kit.Medium, p.Text))
	value.Selectable = core.SelectableOn
	return core.View{Style: core.Style{Gap: 1, Padding: core.Edges{Top: 2, Bottom: 4}}, Children: []core.Node{kit.Text(label, kit.FontSmall, kit.Regular, p.TextSecondary), value}}
}

func (l *connectionList) inspect(cx *core.Scope, held connectionRow, all func() []connectionRow) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	// A connection that closed keeps the figures it had last.
	last, open := held, true
	now := core.NewMemoFunc(cx, func() connectionRow {
		rows := all()
		if l.get().status != pollDone {
			// A list that could not be read says nothing of the connection.
			return last
		}
		i := slices.IndexFunc(rows, func(r connectionRow) bool { return r.Key == held.Key })
		if open = i >= 0; open {
			last = rows[i]
		}
		return last
	}, nil)
	closed := core.NewMemo(cx, func() bool { now.Get(); return !open })
	figure := func(by string) func() string {
		return func() string {
			if r := now.Get(); r.value(by) >= 0 {
				return r.figure(by)
			}
			return ""
		}
	}
	host := held.remoteHost()
	var name core.Node = core.Group{}
	if held.canLookUp() {
		name = panelPart(p,
			core.Show{When: func() bool { return l.host(m, host) == "" }, Then: func(*core.Scope) core.Node {
				return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
					kit.Button{Text: m.ConnectionLookup(), Tooltip: m.ConnectionLookupHint(), FullWidth: true, TestID: "connection-lookup", OnPress: func() { l.lookUp(host) }},
					kit.Text(m.ConnectionNote(), kit.FontSmall, kit.Regular, p.TextSecondary)}}
			}, Else: func(*core.Scope) core.Node {
				return core.View{TestID: "connection-host", Children: []core.Node{factLine(p, m.ConnectionHost(), func() string { return l.host(m, host) })}}
			}})
	}
	return panel{TestID: "connection-inspector", Label: held.App, Title: func() string { return now.Get().App }, Detail: func() string { return "PID " + strconv.Itoa(int(held.PID)) },
		Close: l.aside.close,
		Icon:  l.icons.icon(cx, 32, func() program { return now.Get().program() }),
		Body: []core.Node{
			core.Show{When: closed.Get, Then: func(*core.Scope) core.Node {
				return kit.Text(m.ConnectionClosed(), kit.FontSmall, kit.Medium, p.Warning)
			}},
			panelPart(p,
				addressFact(p, m.ColumnRemote(), cmp.Or(held.Remote, "*")),
				addressFact(p, m.ColumnLocal(), held.Local),
				factLine(p, m.ColumnService(), func() string { return now.Get().Service }),
				factLine(p, m.ColumnProtocol(), func() string { return held.Protocol }),
				factLine(p, m.ColumnState(), func() string {
					// Several states of the system's read as closing.
					raw := now.Get().State
					if text := stateText(m, raw); text == m.StateClosing() || text == m.StateConnecting() {
						return text + " (" + raw + ")"
					}
					return stateText(m, raw)
				}),
				factLine(p, m.ConnectionInterface(), func() string { return now.Get().Interface }),
				factLine(p, m.ColumnLatency(), figure(colLatency)),
				factLine(p, m.Download(), figure(colDownload)),
				factLine(p, m.Upload(), figure(colUpload)),
				factLine(p, m.ColumnReceived(), figure(colReceived)),
				factLine(p, m.ColumnSent(), figure(colSent)),
				// The note by the button says it too.
				core.Show{When: func() bool { return now.Get().Service != "" && !held.canLookUp() }, Then: func(*core.Scope) core.Node {
					note := kit.Text(m.ConnectionServiceNote(), kit.FontSmall, kit.Regular, p.TextSecondary)
					note.Style.Margin = core.Edges{Top: 4, Bottom: 3}
					return note
				}},
			), name,
		}}
}
