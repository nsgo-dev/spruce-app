package health

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

// pollStatus is how the last query of a poll went.
type pollStatus uint8

const (
	pollReading pollStatus = iota
	pollFailed
	// pollNone is a page without the means to ask, as in tests.
	pollNone
	pollDone
)

// text is the line shown in place of what the poll reads, "" once it was read.
func (s pollStatus) text(m locales.Messages) string {
	switch s {
	case pollReading:
		return m.Reading()
	case pollFailed:
		return m.PollFailed()
	case pollNone:
		return m.NoData()
	}
	return ""
}

// Poll only while this page is mounted. Slow OS queries never overlap.
func poll[T any](cx *core.Scope, every time.Duration, read func(context.Context) (T, error)) func() (T, pollStatus) {
	var zero T
	value := core.NewSignalFunc(cx, zero, nil)
	status := core.NewSignal(cx, pollReading)
	ctx := cx.Context()
	var run func()
	run = func() {
		async.Do(cx, ctx, read, func(v T, err error) {
			if err != nil {
				status.Set(pollFailed)
			} else {
				status.Set(pollDone)
			}
			value.Set(v)
			cx.AfterFunc(every, run)
		})
	}
	if DepsKey.Use(cx).Runner != nil {
		run()
	} else {
		status.Set(pollNone)
	}
	return func() (T, pollStatus) { return value.Get(), status.Get() }
}

func section(p kit.Palette, m locales.Messages, title string, body func() []core.Node) core.Node {
	return kit.Card{Padding: core.Symmetric(16, 20), Gap: 10, Children: []core.Node{
		kit.Text(title, kit.FontCardTitle, kit.Semibold, p.Text),
		core.Dynamic(func(*core.Scope) core.Node {
			nodes := body()
			if len(nodes) == 0 {
				return kit.Text(m.NoData(), kit.FontBody, kit.Regular, p.TextMuted)
			}
			return core.View{Style: core.Style{Gap: 8}, Children: nodes}
		}),
	}}
}

func metricLine(p kit.Palette, name, value string) core.Node {
	row := line(flexible(clipped(name, p.TextSecondary)), kit.Tabular(kit.Text(value, kit.FontBody, kit.Medium, p.Text)))
	row.Tooltip = kit.TooltipOf(p, name)
	return row
}

func volumes(cx *core.Scope) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	get := poll(cx, 10*time.Second, func(ctx context.Context) ([]sysinfo.Volume, error) { return sysinfo.Volumes(ctx), nil })
	return section(p, m, m.Volumes(), func() []core.Node {
		list, status := get()
		if status != pollDone {
			return []core.Node{kit.Text(status.text(m), kit.FontBody, kit.Regular, p.TextMuted)}
		}
		var nodes []core.Node
		for _, v := range list {
			used := DiskUsedPercent(v.DiskUsage)
			nodes = append(nodes, metricLine(p, v.Mount+"  ·  "+v.Type, m.VolumeSpace(FormatBytes(float64(v.Free)), FormatBytes(float64(v.Total)))), meter(v.Mount, func() float64 { return used }, func() Level { return UsageLevel(used) }, "volume-"+v.Mount))
		}
		return nodes
	})
}

func interfaces(cx *core.Scope, s *State) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	return section(p, m, m.Interfaces(), func() []core.Node {
		var nodes []core.Node
		if l := s.Latest(); l != nil {
			for _, i := range l.Interfaces {
				rate := "—"
				if i.Rate != nil {
					rate = "↓ " + FormatRate(i.Rate.DownloadPerSec) + "     ↑ " + FormatRate(i.Rate.UploadPerSec)
				}
				nodes = append(nodes, metricLine(p, m.InterfaceTotals(i.Name, FormatBytes(float64(i.Received)), FormatBytes(float64(i.Sent))), rate))
			}
		}
		return nodes
	})
}

// topApps are the apps with the most of what col shows, titled title.
func topApps(cx *core.Scope, s *State, title string, col column) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	return section(p, m, title, func() []core.Node {
		var nodes []core.Node
		for _, r := range processRows(allProcesses(s.Latest()), "", true, order{column: col}) {
			v := rowValue(r, col)
			if v < 0 || len(nodes) >= 8 {
				break
			}
			text := FormatRate(v)
			switch col {
			case colEnergy:
				text = fmt.Sprintf("%.3f W", v)
			case colCPU:
				text = ProcessCPU(r.ProcessUsage)
			case colMemory:
				text = ProcessMemory(r.ProcessUsage)
			}
			nodes = append(nodes, metricLine(p, r.Name, text))
		}
		return nodes
	})
}

func energyDetails(cx *core.Scope, s *State) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	runner := DepsKey.Use(cx).Runner
	get := poll(cx, 10*time.Second, func(ctx context.Context) ([]string, error) { return sysinfo.Awake(ctx, runner) })
	power := section(p, m, m.Power(), func() []core.Node {
		var rows []core.Node
		if v := s.Latest(); v != nil {
			if b := v.Battery; b != nil {
				if b.SystemWatts != nil {
					rows = append(rows, metricLine(p, m.PowerInput(), fmt.Sprintf("%.2f W", *b.SystemWatts)))
				}
				if b.PowerWatts != nil {
					rows = append(rows, metricLine(p, m.PowerBattery(), fmt.Sprintf("%.2f W", *b.PowerWatts)))
				}
			}
			for _, t := range v.Sensors {
				rows = append(rows, metricLine(p, t.Name, fmt.Sprintf("%.1f °C", t.Celsius)))
			}
		}
		return rows
	})
	awake := section(p, m, m.Awake(), func() []core.Node {
		list, status := get()
		if status != pollDone {
			return []core.Node{kit.Text(status.text(m), kit.FontBody, kit.Regular, p.TextMuted)}
		}
		if len(list) == 0 {
			return []core.Node{kit.Text(m.AwakeNone(), kit.FontBody, kit.Regular, p.TextMuted)}
		}
		var nodes []core.Node
		for _, request := range list {
			nodes = append(nodes, kit.Text(request, kit.FontBody, kit.Regular, p.TextSecondary))
		}
		return nodes
	})
	nodes := []core.Node{power, awake}
	if runtime.GOOS == "darwin" {
		nodes = append([]core.Node{topApps(cx, s, m.AppsByEnergy(), colEnergy)}, nodes...)
	}
	return core.View{Style: core.Style{Gap: 14}, Children: nodes}
}

func appTraffic(cx *core.Scope, s *State) core.Node {
	if runtime.GOOS != "darwin" {
		return core.Group{}
	}
	p, m := kit.PaletteOf(cx), locales.For(cx)
	runner := DepsKey.Use(cx).Runner
	var prev sysinfo.TrafficSnapshot
	get := poll(cx, 2*time.Second, func(ctx context.Context) (map[int32]sysinfo.NetworkIO, error) {
		snap, err := sysinfo.Connections(ctx, runner)
		rates := snap.Rates(prev)
		prev = sysinfo.TrafficSnapshot{At: snap.At, Totals: snap.Totals}
		return rates, err
	})
	return section(p, m, m.AppsByTraffic(), func() []core.Node {
		rates, status := get()
		if status != pollDone {
			return []core.Node{kit.Text(status.text(m), kit.FontBody, kit.Regular, p.TextMuted)}
		}
		type item struct {
			name string
			sysinfo.NetworkIO
		}
		apps := map[string]sysinfo.NetworkIO{}
		for _, proc := range allProcesses(s.Latest()) {
			if r, ok := rates[proc.PID]; ok {
				a := apps[proc.Name]
				a.UploadPerSec += r.UploadPerSec
				a.DownloadPerSec += r.DownloadPerSec
				apps[proc.Name] = a
			}
		}
		var list []item
		for name, r := range apps {
			list = append(list, item{name, r})
		}
		slices.SortFunc(list, func(a, b item) int {
			return cmp.Or(cmp.Compare(b.UploadPerSec+b.DownloadPerSec, a.UploadPerSec+a.DownloadPerSec), cmp.Compare(a.name, b.name))
		})
		var nodes []core.Node
		for _, i := range list[:min(len(list), 8)] {
			nodes = append(nodes, metricLine(p, i.name, "↓ "+FormatRate(i.DownloadPerSec)+"     ↑ "+FormatRate(i.UploadPerSec)))
		}
		return nodes
	})
}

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

// ConnectionsPage is the 连接 page.
func ConnectionsPage(cx *core.Scope) core.Node {
	s := NewState(cx, DepsKey.Use(cx).Sysinfo)
	q := core.NewSignal(cx, "")
	return translated(func(cx *core.Scope) core.Node { return connectionsPage(cx, s, q) })
}

func connectionsPage(cx *core.Scope, s *State, q *core.Signal[string]) core.Node {
	deps := DepsKey.Use(cx)
	p, m := kit.PaletteOf(cx), locales.For(cx)
	page := core.NewSignal(cx, 0)
	get := poll(cx, 3*time.Second, func(ctx context.Context) (sysinfo.TrafficSnapshot, error) {
		return sysinfo.Connections(ctx, deps.Runner)
	})
	hosts := core.NewSignalFunc(cx, map[string]hostName{}, nil)
	rows := core.NewMemoFunc(cx, func() []sysinfo.Connection {
		snap, _ := get()
		names := map[int32]string{}
		for _, proc := range allProcesses(s.Latest()) {
			names[proc.PID] = proc.Name
		}
		var out []sysinfo.Connection
		query := strings.ToLower(strings.TrimSpace(q.Get()))
		for _, c := range snap.Rows {
			c.App = cmp.Or(names[c.PID], c.App, m.ConnectionUnknownApp())
			host, _, _ := net.SplitHostPort(c.Remote)
			search := fmt.Sprint(c.App, " ", c.PID, " ", c.Local, " ", c.Remote, " ", c.State, " ", c.Service, " ", c.Protocol, " ", hosts.Get()[host].text(m))
			if query == "" || strings.Contains(strings.ToLower(search), query) {
				out = append(out, c)
			}
		}
		slices.SortStableFunc(out, func(a, b sysinfo.Connection) int {
			return cmp.Or(cmp.Compare(a.App, b.App), cmp.Compare(a.PID, b.PID), cmp.Compare(a.Remote, b.Remote), cmp.Compare(a.Local, b.Local))
		})
		return out
	}, nil)
	lookup := func(host string) {
		set := func(h hostName) {
			known := hosts.GetUntracked()
			if len(known) >= 512 {
				known = map[string]hostName{}
			}
			known[host] = h
			hosts.Set(known)
		}
		set(hostName{status: hostAsking})
		async.Do(cx, cx.Context(), func(ctx context.Context) ([]string, error) {
			ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			return net.DefaultResolver.LookupAddr(ctx, host)
		}, func(names []string, err error) {
			if err != nil || len(names) == 0 {
				set(hostName{status: hostNone})
				return
			}
			set(hostName{name: strings.TrimSuffix(names[0], "."), status: hostFound})
		})
	}
	shown := func() []sysinfo.Connection {
		items := rows.Get()
		a, b := pageBounds(len(items), page.Get())
		return items[a:b]
	}
	status := func() pollStatus { _, status := get(); return status }
	list := core.Show{When: func() bool { return status() != pollDone },
		Then: func(*core.Scope) core.Node {
			return kit.TextFunc(func() string { return status().text(m) }, kit.FontBody, kit.Regular, p.TextSecondary)
		},
		Else: func(*core.Scope) core.Node {
			return connectionList(p, m, shown, func(host string) string { return hosts.Get()[host].text(m) }, lookup)
		}}
	return kit.Page{TestID: "connections-page", Header: kit.PageHeader{Route: nav.Connections}, Children: []core.Node{
		line(kit.Field{Value: q.Get, Label: m.ConnectionSearch(), Placeholder: m.ConnectionSearchHint(), TestID: "connection-search", OnChange: func(v string) { q.Set(v); page.Set(0) }}),
		kit.Card{Padding: core.Symmetric(14, 20), Gap: 10, Children: []core.Node{
			pager(p, m, page, func() int { return len(rows.Get()) }), list,
			foot(p, m.ConnectionNote),
		}},
	}}
}

// connectionList is a row for each connection, with the name found for its address or the button that looks it up. A row stays with its connection: in a list built anew, a press on that button would go to the connection that took its place.
func connectionList(p kit.Palette, m locales.Messages, shown func() []sysinfo.Connection, nameOf func(host string) string, lookup func(host string)) core.Node {
	key := func(c sysinfo.Connection) string {
		return fmt.Sprintf("%s %d %s %s %s", c.App, c.PID, c.Protocol, c.Local, c.Remote)
	}
	return core.View{Children: []core.Node{core.Each(shown, key, func(cx *core.Scope, row func() sysinfo.Connection, _ func() int) core.Node {
		// What the key names stays as it is.
		c := core.Untracked(cx, row)
		remote := cmp.Or(c.Remote, "*")
		host, _, _ := net.SplitHostPort(remote)
		caption := func() string {
			c, name := row(), nameOf(host)
			text := strings.TrimSpace(c.Protocol + "  " + c.State + "  " + c.Interface + "  " + c.Service + "  " + c.Latency)
			if c.Traffic != nil {
				text += "   ↓ " + FormatBytes(float64(c.Traffic.Received)) + "   ↑ " + FormatBytes(float64(c.Traffic.Sent))
			}
			if name != "" {
				text += "   " + name
			}
			return text
		}
		app := fmt.Sprintf("%s · %d", c.App, c.PID)
		endpoints := c.Local + "   →   " + remote
		top := line(flexible(clipped(app, p.Text)), flexible(clipped(endpoints, p.TextSecondary)))
		if ip := net.ParseIP(host); ip != nil && !ip.IsUnspecified() {
			top.Children = append(top.Children, core.Show{When: func() bool { return nameOf(host) == "" }, Then: func(*core.Scope) core.Node {
				return kit.Button{Text: m.ConnectionLookup(), Variant: kit.ButtonLink, Tooltip: m.ConnectionLookupHint(), OnPress: func() { lookup(host) }}
			}})
		}
		return core.View{Tooltip: kit.TooltipFunc(p, func() string { return app + "\n" + endpoints + "\n" + caption() }),
			Style:    core.Style{Gap: 3, Padding: core.Symmetric(8, 0), Borders: core.Edges{Bottom: 1}, BorderColor: p.BorderSubtle},
			Children: []core.Node{top, clippedFunc(caption, p.TextMuted)}}
	})}}
}

func coreDetails(cx *core.Scope, c cards) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	return section(p, m, m.CpuCores(), func() []core.Node {
		info := c.info()
		cores := c.cpuStats().PerCore
		var nodes []core.Node
		for i, v := range cores {
			name := m.CoreName
			if info.EfficiencyCores > 0 && info.PerformanceCores > 0 && info.EfficiencyCores+info.PerformanceCores == len(cores) {
				name = m.CorePerformance
				if i < info.EfficiencyCores {
					name = m.CoreEfficiency
				}
			}
			label := name(fmt.Sprintf("%02d", i+1))
			nodes = append(nodes, core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
				metricLine(p, label, FormatPercent(v)), meter(label, func() float64 { return v }, func() Level { return UsageLevel(v) }, fmt.Sprintf("core-%d", i)),
			}})
		}
		return []core.Node{core.View{Style: core.Style{Display: core.DisplayGrid, GridTemplateColumns: "repeat(auto-fit, minmax(130px, 1fr))", Gap: 16}, Children: nodes}}
	})
}
