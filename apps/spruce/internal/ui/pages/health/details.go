package health

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"runtime"
	"slices"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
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
func poll[T any](cx *core.Scope, every time.Duration, read func(context.Context) (T, error)) func() (T, string) {
	var zero T
	value := core.NewSignalFunc(cx, zero, nil)
	status := core.NewSignal(cx, pollReading)
	w := cx.CurrentWindow()
	cx.Effect(func() {
		if w != nil && !w.Visible() {
			return
		}
		if DepsKey.Use(cx).Runner == nil {
			status.Set(pollNone)
			return
		}
		scope := cx.Child()
		ctx := scope.Context()
		var run func()
		run = func() {
			async.Do(scope, ctx, read, func(v T, err error) {
				if err != nil {
					status.Set(pollFailed)
				} else {
					status.Set(pollDone)
				}
				value.Set(v)
				scope.AfterFunc(every, run)
			})
		}
		run()
	})
	return func() (T, string) { return value.Get(), status.Get().text(locales.For(cx)) }
}

func section(p kit.Palette, title string, body func() []core.Node) core.Node {
	return kit.Card{Padding: core.Symmetric(16, 20), Gap: 10, Children: []core.Node{
		kit.Text(title, kit.FontCardTitle, kit.Semibold, p.Text),
		core.Dynamic(func(cx *core.Scope) core.Node {
			nodes := body()
			if len(nodes) == 0 {
				return kit.Text(locales.For(cx).NoData(), kit.FontBody, kit.Regular, p.TextMuted)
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
	p := kit.PaletteOf(cx)
	get := poll(cx, 10*time.Second, func(ctx context.Context) ([]sysinfo.Volume, error) { return sysinfo.Volumes(ctx), nil })
	return section(p, locales.For(cx).Volumes(), func() []core.Node {
		list, status := get()
		if status != "" {
			return []core.Node{kit.Text(status, kit.FontBody, kit.Regular, p.TextMuted)}
		}
		var nodes []core.Node
		for _, v := range list {
			used := DiskUsedPercent(v.DiskUsage)
			nodes = append(nodes, metricLine(p, v.Mount+"  ·  "+v.Type, locales.For(cx).VolumeSpace(FormatBytes(float64(v.Free)), FormatBytes(float64(v.Total)))), meter(v.Mount, func() float64 { return used }, func() Level { return UsageLevel(used) }, "volume-"+v.Mount))
		}
		return nodes
	})
}

func interfaces(cx *core.Scope, s *State) core.Node {
	p := kit.PaletteOf(cx)
	return core.Dynamic(func(*core.Scope) core.Node {
		v := s.Latest()
		if v == nil || len(v.Interfaces) == 0 {
			return nil
		}
		var rows []core.Node
		for _, i := range v.Interfaces {
			down, up := "—", "—"
			if i.Rate != nil {
				down, up = FormatRate(i.Rate.DownloadPerSec), FormatRate(i.Rate.UploadPerSec)
			}
			row := line(kit.Glyph{Name: "network", Size: 17, Color: p.TextSecondary}, flexible(clipped(i.Name, p.Text)), flexible(kit.Tabular(kit.Text(down, 13, kit.Medium, p.Text))), flexible(kit.Tabular(kit.Text(up, 13, kit.Medium, p.Text))), flexible(kit.Tabular(kit.Text(capacity(i.Received), 13, kit.Regular, p.TextSecondary))), flexible(kit.Tabular(kit.Text(capacity(i.Sent), 13, kit.Regular, p.TextSecondary))))
			row.Style.Padding = core.Edges{Top: 10}
			row.Style.Borders = core.Edges{Top: 1}
			row.Style.BorderColor = p.BorderSubtle
			row.Tooltip = kit.TooltipOf(p, i.Name)
			rows = append(rows, row)
		}
		header := line(core.View{Style: core.Style{Width: core.Pt(17)}})
		for _, name := range []string{locales.For(cx).Interfaces(), locales.For(cx).Download(), locales.For(cx).Upload(), locales.For(cx).ReceivedBytes(), locales.For(cx).SentBytes()} {
			header.Children = append(header.Children, flexible(kit.Text(name, 12, kit.Medium, p.TextSecondary)))
		}
		return kit.Card{Padding: core.Symmetric(16, 20), Gap: 11, Children: append([]core.Node{header}, rows...)}
	})
}

func topApps(cx *core.Scope, s *State, col column) core.Node {
	p := kit.PaletteOf(cx)
	return core.Dynamic(func(*core.Scope) core.Node {
		peak := 0.
		blue, _ := kit.ActivityColors(p)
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
			if len(nodes) == 0 {
				peak = v
			}
			share := 0.
			if peak > 0 {
				share = min(1, v/peak)
			}
			rank := kit.Tabular(kit.Text(fmt.Sprintf("%02d", len(nodes)+1), 11, kit.Medium, p.TextMuted))
			bar := core.View{Style: core.Style{Width: core.Pt(64), Height: core.Pt(5), CornerRadius: 3, Background: p.CoreBarTrack}, Children: []core.Node{core.View{Style: core.Style{Width: core.Pct(float32(100 * share)), Height: core.Pt(5), CornerRadius: 3, Background: blue}}}}
			value := kit.Tabular(kit.Text(text, 13, kit.Medium, p.Text))
			value.Style.Width = core.Pt(84)
			value.Style.TextAlign = core.TextAlignRight
			row := line(rank, flexible(clipped(r.Name, p.Text)), bar, value)
			row.Tooltip = kit.TooltipOf(p, r.Name)
			row.Style.Height = core.Pt(29)
			row.Style.Borders = core.Edges{Top: 1}
			row.Style.BorderColor = p.BorderSubtle
			row.Style.Padding = core.Symmetric(0, 4)
			nodes = append(nodes, row)
		}
		title := locales.For(cx).AppsRank()
		if col == colRead || col == colWrite {
			title += " · " + col.title(locales.For(cx))
		}
		if len(nodes) == 0 {
			msg := locales.For(cx).NoData()
			v := s.Latest()
			switch {
			case v == nil || v.Skipped&sysinfo.WithProcesses != 0:
				msg = locales.For(cx).WaitingProcesses()
			case v.Processes == nil:
				msg = locales.For(cx).Unreadable()
			case v.MeasuringRates:
				msg = locales.For(cx).Measuring()
			}
			if v == nil || v.Skipped&sysinfo.WithProcesses != 0 || v.MeasuringRates {
				nodes = append(nodes, kit.RankingPlaceholder(p, 8, 29, func() string { return msg }))
			} else {
				nodes = append(nodes, kit.Text(msg, kit.FontBody, kit.Regular, p.TextMuted))
			}
		}
		header := line(headerCell(p, locales.For(cx).AppsShort(), false, false), headerCell(p, col.title(locales.For(cx)), true, true))
		header.Style.Padding = core.Symmetric(6, 4)
		return kit.Card{Padding: core.Symmetric(18, 20), Gap: 8, Children: []core.Node{
			kit.Text(title, kit.FontCardTitle, kit.Semibold, p.Text),
			core.View{Style: core.Style{MinHeight: core.Pt(8*29 + 26)}, Children: append([]core.Node{header}, nodes...)},
		}}
	})
}

func energyDetails(cx *core.Scope, s *State) core.Node {
	p := kit.PaletteOf(cx)
	runner := DepsKey.Use(cx).Runner
	get := poll(cx, 10*time.Second, func(ctx context.Context) ([]string, error) { return sysinfo.Awake(ctx, runner) })
	power := core.Dynamic(func(*core.Scope) core.Node {
		var rows []core.Node
		if v := s.Latest(); v != nil {
			if b := v.Battery; b != nil && !b.Present {
				if b.SystemWatts != nil {
					rows = append(rows, metricLine(p, locales.For(cx).PowerInput(), fmt.Sprintf("%.2f W", *b.SystemWatts)))
				}
				if b.PowerWatts != nil {
					rows = append(rows, metricLine(p, locales.For(cx).PowerBattery(), fmt.Sprintf("%.2f W", *b.PowerWatts)))
				}
			}
			for _, t := range v.Temperatures() {
				rows = append(rows, metricLine(p, t.Name, fmt.Sprintf("%.1f °C", t.Celsius)))
			}
		}
		if len(rows) == 0 {
			return nil
		}
		return section(p, locales.For(cx).SensorsTitle(), func() []core.Node { return rows })
	})
	awake := section(p, locales.For(cx).Awake(), func() []core.Node {
		list, status := get()
		if status != "" {
			return []core.Node{kit.Text(status, kit.FontBody, kit.Regular, p.TextMuted)}
		}
		if len(list) == 0 {
			return []core.Node{kit.Text(locales.For(cx).AwakeNone(), kit.FontBody, kit.Regular, p.TextMuted)}
		}
		var nodes []core.Node
		for _, msg := range list {
			nodes = append(nodes, kit.Text(msg, kit.FontBody, kit.Regular, p.TextSecondary))
		}
		return nodes
	})
	var processes core.Node = processTable{Title: locales.For(cx).TopCPUProcesses(), Sorted: byCPU, TestID: "energy-page-top", Latest: s.Latest}
	if runtime.GOOS == "darwin" {
		processes = tablePair(topApps(cx, s, colEnergy), processes)
	}
	return core.View{Style: core.Style{Gap: 14}, Children: []core.Node{tablePair(power, awake), processes}}
}

func appTraffic(cx *core.Scope, s *State) core.Node {
	if runtime.GOOS != "darwin" {
		return core.Group{}
	}
	p := kit.PaletteOf(cx)
	runner := DepsKey.Use(cx).Runner
	get := TrafficRates(cx, runner)
	return core.Dynamic(func(*core.Scope) core.Node {
		rates, status := get()
		if status != "" {
			if status == locales.For(cx).NoData() {
				return nil
			}
			return hardwareNotice(p, "network", locales.For(cx).AppTraffic()+" · "+status)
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
		if len(nodes) == 0 {
			return nil
		}
		return section(p, locales.For(cx).AppTraffic(), func() []core.Node { return nodes })
	})
}

func ConnectionsPage(cx *core.Scope) core.Node {
	deps := DepsKey.Use(cx)
	s := NewState(cx, deps.Sysinfo)
	q := core.NewSignal(cx, "")
	page := core.NewSignal(cx, 0)
	feed := watchTraffic(cx, deps.Runner)
	return translated(func(cx *core.Scope) core.Node { return connectionsPage(cx, s, q, page, feed) })
}
func connectionsPage(cx *core.Scope, s *State, q *core.Signal[string], page *core.Signal[int], feed *trafficFeed) core.Node {
	p := kit.PaletteOf(cx)
	hosts := core.NewSignalFunc(cx, map[string]string{}, nil)
	rows := core.NewMemoFunc(cx, func() []sysinfo.Connection {
		snap := feed.snapshot.Get()
		names := map[int32]string{}
		for _, proc := range allProcesses(s.Latest()) {
			names[proc.PID] = proc.Name
		}
		var out []sysinfo.Connection
		query := strings.ToLower(strings.TrimSpace(q.Get()))
		for _, c := range snap.Rows {
			c.App = cmp.Or(names[c.PID], c.App, locales.For(cx).ConnectionUnknownApp())
			host, _, _ := net.SplitHostPort(c.Remote)
			search := fmt.Sprint(c.App, " ", c.PID, " ", c.Local, " ", c.Remote, " ", c.State, " ", c.Service, " ", c.Protocol, " ", hosts.Get()[host])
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
		set := func(name string) {
			m := hosts.GetUntracked()
			if len(m) >= 512 {
				m = map[string]string{}
			}
			m[host] = name
			hosts.Set(m)
		}
		set(locales.For(cx).ConnectionLookingUp())
		async.Do(cx, cx.Context(), func(ctx context.Context) ([]string, error) {
			ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			return net.DefaultResolver.LookupAddr(ctx, host)
		}, func(names []string, err error) {
			if err != nil || len(names) == 0 {
				set(locales.For(cx).ConnectionNoHost())
				return
			}
			set(strings.TrimSuffix(names[0], "."))
		})
	}
	shown := func() []sysinfo.Connection {
		items := rows.Get()
		a, b := pageBounds(len(items), page.Get())
		return items[a:b]
	}
	list := core.Show{When: func() bool { return feed.status.Get() != pollDone }, Then: func(*core.Scope) core.Node {
		return kit.TextFunc(func() string { return feed.status.Get().text(locales.For(cx)) }, kit.FontBody, kit.Regular, p.TextSecondary)
	}, Else: func(*core.Scope) core.Node {
		return connectionList(p, locales.For(cx), shown, func(host string) string { return hosts.Get()[host] }, lookup)
	}}
	toolbar := line(kit.Field{Value: q.Get, Glyph: "task/search", Label: locales.For(cx).ConnectionSearch(), Placeholder: locales.For(cx).ConnectionSearchHint(), TestID: "connection-search", OnChange: func(v string) { q.Set(v); page.Set(0) }})
	toolbar.Style.Padding.Bottom = 10
	return kit.Page{TestID: "connections-page", Header: hardwareHeader(cx, nav.Connections, nil, nil), Toolbar: toolbar,
		Section: func() string { return fmt.Sprintf("%d/%s", page.Get(), q.Get()) }, Children: []core.Node{
			kit.Card{Padding: core.Symmetric(14, 20), Gap: 10, Children: []core.Node{
				pager(p, locales.For(cx), page, func() int { return len(rows.Get()) }), list,
				foot(p, func() string {
					return locales.For(cx).ConnectionNote()
				}),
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
		app := fmt.Sprintf("%s · PID %d", c.App, c.PID)
		metadata := func() string {
			c := row()
			return strings.Join(strings.Fields(c.Protocol+" "+c.State+" "+c.Interface+" "+c.Service+" "+c.Latency), "  ")
		}
		usage := func() string {
			c := row()
			if c.Traffic != nil {
				return "↓ " + capacity(c.Traffic.Received) + "    ↑ " + capacity(c.Traffic.Sent)
			}
			return ""
		}
		identity := kit.Text(c.App, 14, kit.Semibold, p.Text)
		identity.MaxLines = 1
		statusText := kit.TextFunc(metadata, 12, kit.Medium, p.TextSecondary)
		statusText.Style.FlexShrink = core.Shrink(1)
		statusText.MaxLines = 1
		appName := flexible(identity)
		appName.Style.FlexBasis = core.Pt(120)
		title := line(appName, statusText)
		address := line(flexible(clipped(c.Local+"   →   "+remote, p.TextSecondary)), kit.TextFunc(usage, 12, kit.Medium, p.TextSecondary))
		pid := kit.Text(fmt.Sprintf("PID %d", c.PID), 11, kit.Medium, p.TextMuted)
		end := line(pid, flexible(clippedFunc(func() string { return nameOf(host) }, p.TextSecondary)))
		if ip := net.ParseIP(host); ip != nil && !ip.IsUnspecified() {
			end.Children = append(end.Children, core.Show{When: func() bool { return nameOf(host) == "" }, Then: func(*core.Scope) core.Node {
				return kit.Button{Text: m.ConnectionLookup(), Variant: kit.ButtonLink, Tooltip: m.ConnectionLookupHint(), OnPress: func() { lookup(host) }}
			}})
		}
		return core.View{Tooltip: kit.TooltipFunc(p, func() string { return app + "\n" + c.Local + " → " + remote + "\n" + metadata() + " " + usage() }), Style: core.Style{Gap: 4, Padding: core.Symmetric(10, 0), Borders: core.Edges{Bottom: 1}, BorderColor: p.BorderSubtle}, Children: []core.Node{title, address, end}}
	})}}
}

func coreDetails(cx *core.Scope, c cards) core.Node {
	p := kit.PaletteOf(cx)
	primary, secondary := kit.ActivityColors(p)
	return core.Dynamic(func(*core.Scope) core.Node {
		cores := c.cpuStats().PerCore
		if len(cores) == 0 {
			return nil
		}
		info := c.info()
		split := info.EfficiencyCores > 0 && info.PerformanceCores > 0 && info.EfficiencyCores+info.PerformanceCores == len(cores)
		head := line(flexible(kit.Text(locales.For(cx).CpuCores(), kit.FontCardTitle, kit.Semibold, p.Text)))
		if split {
			head.Children = append(head.Children, legend(p, legendItem{secondary, func() string { return locales.For(cx).EfficiencyShort() }}, legendItem{primary, func() string { return locales.For(cx).PerformanceShort() }}))
		}
		// Balance large machines across rows and retain each core's numeric reading.
		rows := (len(cores) + 11) / 12
		cols := (len(cores) + rows - 1) / rows
		grid := core.View{Style: core.Style{Display: core.DisplayGrid, GridTemplateColumns: core.GridTracks(fmt.Sprintf("repeat(%d, 1fr)", cols)), Gap: 10}}
		for i, value := range cores {
			tint := primary
			kind := locales.For(cx).CoreShort()
			if split {
				kind = locales.For(cx).PerformanceShort()
				if i < info.EfficiencyCores {
					kind = locales.For(cx).EfficiencyShort()
					tint = secondary
				}
			}
			name := fmt.Sprintf("%s %02d", kind, i+1)
			bar := core.View{Style: core.Style{Height: core.Pt(5), Background: withAlpha(tint, .15), CornerRadius: 3}, Children: []core.Node{core.View{Style: core.Style{Width: core.Pct(float32(min(100, max(0, value)))), Height: core.Pt(5), Background: tint, CornerRadius: 3}}}}
			cell := core.View{TestID: fmt.Sprintf("core-%d", i), Role: core.RoleGroup, Label: name + " " + FormatPercent(value), Tooltip: kit.TooltipOf(p, name+" · "+FormatPercent(value)), Style: core.Style{Gap: 4, MinWidth: core.Pt(0)}, Children: []core.Node{
				kit.Tabular(kit.Text(fmt.Sprintf("%02d", i+1), 11, kit.Medium, p.TextMuted)), bar, kit.Tabular(kit.Text(FormatPercent(value), 13, kit.Semibold, p.Text)),
			}}
			grid.Children = append(grid.Children, cell)
		}
		return kit.Card{Padding: core.Symmetric(15, 20), Gap: 12, Children: []core.Node{head, grid}}
	})
}
