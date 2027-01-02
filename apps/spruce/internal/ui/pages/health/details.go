package health

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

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
func poll[T any](cx *core.Scope, every time.Duration, read func(context.Context) (T, error)) func() (T, string) {
	var zero T
	value := core.NewSignalFunc(cx, zero, nil)
	status := core.NewSignal(cx, pollReading)
	w := cx.CurrentWindow()
	cx.Effect(func() {
		if !onScreen(cx, w) {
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

// onScreen is whether anyone can see the window w that cx is in, tracked. A minimized window still counts as visible to NSGo.
func onScreen(cx *core.Scope, w *core.Window) bool {
	return (w == nil || w.Visible()) && !desktop.Minimized(cx)
}

const lineGap core.Points = 10

func line(nodes ...core.Node) core.View {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: lineGap, MinWidth: core.Pt(0)}, Children: nodes}
}
func flexible(n core.Node) core.View {
	return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}, Children: []core.Node{n}}
}
func clipped(text string, color core.Color) core.Text {
	return clippedFunc(func() string { return text }, color)
}
func clippedFunc(text func() string, color core.Color) core.Text {
	return core.Text{ContentFunc: text, MaxLines: 1, EllipsizeMode: core.EllipsizeTail, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: color, MinWidth: core.Pt(0), FlexShrink: core.Shrink(1)}}
}

func cardTitle(p kit.Palette, title string) core.Text {
	text := kit.Text(title, kit.FontCardTitle, kit.Semibold, p.Text)
	text.Role = core.RoleHeader
	return text
}

func section(p kit.Palette, title string, body func() []core.Node) core.Node {
	return kit.Card{Padding: core.Symmetric(16, 20), Gap: 10, Style: core.Style{FlexGrow: 1}, Children: []core.Node{
		cardTitle(p, title),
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

// userVolumes are the volumes the user knows of list: neither those the system keeps for itself nor disk images, each a file on a volume that is listed already.
func userVolumes(list []sysinfo.Volume, goos string) []sysinfo.Volume {
	var out []sysinfo.Volume
	for _, v := range list {
		own := false
		switch goos {
		case "darwin":
			own = v.Mount == "/dev" || strings.HasPrefix(v.Mount, "/System/") || strings.HasPrefix(v.Mount, "/private/")
		case "linux":
			own = strings.HasPrefix(v.Mount, "/snap/")
		}
		if !own && !v.Image {
			out = append(out, v)
		}
	}
	return out
}

// systemMount is where the volume with the system is.
func systemMount(goos string) string {
	if goos == "windows" {
		return cmp.Or(os.Getenv("SystemDrive"), "C:")
	}
	return "/"
}

// volumeName is what the user calls the volume at mount: its folder, or its drive letter.
func volumeName(mount, goos string) string {
	if goos == "windows" {
		return mount
	}
	return path.Base(mount)
}

// volumes lists how full each volume is, the system's first. On a system with 空间透视 a row leads there, to look into the volume.
func volumes(cx *core.Scope) core.Node {
	p, m, system := kit.PaletteOf(cx), locales.For(cx), systemMount(runtime.GOOS)
	read := DepsKey.Use(cx).Volumes
	if read == nil {
		read = sysinfo.Volumes
	}
	get := poll(cx, 10*time.Second, func(ctx context.Context) ([]sysinfo.Volume, error) { return read(ctx), nil })
	isSystem := func(v sysinfo.Volume) bool { return strings.EqualFold(v.Mount, system) }
	list := core.NewMemoFunc(cx, func() []sysinfo.Volume {
		found, _ := get()
		out := userVolumes(found, runtime.GOOS)
		slices.SortStableFunc(out, func(a, b sysinfo.Volume) int {
			switch {
			case isSystem(a) == isSystem(b):
				return 0
			case isSystem(a):
				return -1
			}
			return 1
		})
		return out
	}, nil)
	note := core.NewMemo(cx, func() string {
		_, status := get()
		if status == "" && len(list.Get()) == 0 {
			return m.NoData()
		}
		return status
	})
	open := func(v sysinfo.Volume) func() {
		n := nav.Use(cx)
		if n == nil || runtime.GOOS == "linux" {
			return nil
		}
		return func() {
			// A scan of the whole system disk takes long, and the page has better places in it to start from.
			if isSystem(v) {
				n.Go(nav.Space)
				return
			}
			root := v.Mount
			if runtime.GOOS == "windows" {
				root += `\`
			}
			n.GoSpace(root)
		}
	}
	return kit.Card{TestID: "volumes", Padding: core.Edges{Top: 16, Left: 20, Right: 20, Bottom: 10}, Gap: 8, Children: []core.Node{
		cardTitle(p, m.Volumes()),
		core.Show{When: func() bool { return note.Get() != "" }, Then: func(*core.Scope) core.Node { return kit.TextFunc(note.Get, kit.FontBody, kit.Regular, p.TextMuted) }},
		core.View{Children: []core.Node{core.Each(list.Get, func(v sysinfo.Volume) string { return v.Mount }, func(cx *core.Scope, volume func() sysinfo.Volume, _ func() int) core.Node {
			v := volume()
			name, used := volumeName(v.Mount, runtime.GOOS), func() float64 { return DiskUsedPercent(volume().DiskUsage) }
			label := name
			if isSystem(v) {
				name, label = m.SystemDisk(), m.SystemDiskUsed()
			}
			space := func() string { return m.VolumeSpace(capacity(volume().Free), capacity(volume().Total)) }
			figure := kit.Tabular(kit.TextFunc(space, kit.FontBody, kit.Medium, p.Text))
			figure.Style.Width, figure.Style.FlexShrink, figure.Style.TextAlign = core.Pt(210), core.NoShrink, core.TextAlignRight
			return pressRow(cx, p, core.RoleLink, "volume-row-"+v.Mount, func() string { return m.AboutLine(name, space()) }, kit.TooltipOf(p, v.Mount+" · "+v.Type), open(v), 38,
				flexible(clipped(name, p.Text)), flexible(meter(label, used, func() Level { return UsageLevel(used()) }, "volume-"+v.Mount)), figure)
		})}},
	}}
}

// carries reports whether the interface has moved data of the computer's own, not what another interface sends on.
func carries(i sysinfo.Interface) bool {
	return i.Received+i.Sent > 0 && !sysinfo.VirtualInterface(i.Name)
}

// shownInterfaces are the interfaces that carry the computer's traffic, the ones with the most first, and after them the others while all is set or nothing carries any; more is how many others there are.
func shownInterfaces(list []sysinfo.Interface, all bool) (shown []sysinfo.Interface, more int) {
	list = slices.Clone(list)
	slices.SortFunc(list, func(a, b sysinfo.Interface) int {
		if ca, cb := carries(a), carries(b); ca != cb {
			if ca {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.Received+b.Sent, a.Received+a.Sent), cmp.Compare(a.Name, b.Name))
	})
	first := len(list)
	if i := slices.IndexFunc(list, func(i sysinfo.Interface) bool { return !carries(i) }); i > 0 {
		first = i
	}
	if all {
		return list, len(list) - first
	}
	return list[:first], len(list) - first
}

// interfaces lists the network interfaces with what they move now and moved since the computer started.
func interfaces(cx *core.Scope, s *State, all *core.Signal[bool]) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	type shown struct {
		rows []sysinfo.Interface
		more int
	}
	list := core.NewMemoFunc(cx, func() shown {
		if v := s.Latest(); v != nil {
			rows, more := shownInterfaces(v.Interfaces, all.Get())
			return shown{rows, more}
		}
		return shown{}
	}, nil)
	cell := func(text func() string, quiet bool) core.Node {
		value := kit.Tabular(kit.TextFunc(text, kit.FontBody, kit.Medium, p.Text))
		if quiet {
			value.Style.FontWeight, value.Style.Color = kit.Regular, p.TextSecondary
		}
		value.Role, value.Style.Width, value.Style.FlexShrink, value.Style.TextAlign = core.RoleCell, core.Pt(rankWidth), core.NoShrink, core.TextAlignRight
		return value
	}
	return core.Show{When: func() bool { return len(list.Get().rows) > 0 }, Then: func(*core.Scope) core.Node {
		children := []core.Node{core.View{Role: core.RoleTable, Label: m.Interfaces(), Style: core.Style{Gap: 8}, Children: []core.Node{
			listHead(p, m.Interfaces(), listColumn{title: m.Download()}, listColumn{title: m.Upload()}, listColumn{title: m.ReceivedBytes()}, listColumn{title: m.SentBytes()}),
			core.View{Children: []core.Node{core.Each(func() []sysinfo.Interface { return list.Get().rows }, func(i sysinfo.Interface) string { return i.Name }, func(cx *core.Scope, now func() sysinfo.Interface, _ func() int) core.Node {
				rate := func(of func(sysinfo.NetworkIO) float64) func() string {
					return func() string {
						if r := now().Rate; r != nil {
							return rateText(of(*r))
						}
						return unknown
					}
				}
				name := now().Name
				return pressRow(cx, p, core.RoleRow, "interface-"+name, nil, kit.TooltipOf(p, name), nil, rankRow, flexible(clipped(name, p.Text)),
					cell(rate(func(io sysinfo.NetworkIO) float64 { return io.DownloadPerSec }), false), cell(rate(func(io sysinfo.NetworkIO) float64 { return io.UploadPerSec }), false),
					cell(func() string { return capacity(now().Received) }, true), cell(func() string { return capacity(now().Sent) }, true))
			})}},
		}}, core.Show{When: func() bool { return list.Get().more > 0 }, Then: func(*core.Scope) core.Node {
			text := func() string {
				if all.Get() {
					return m.InterfacesLess()
				}
				return m.InterfacesMore(list.Get().more)
			}
			return core.View{Role: core.RoleButton, TestID: "interfaces-more", Expandable: func() bool { return true }, Expanded: all.Get, OnPress: func(core.PressEvent) { all.Set(!all.GetUntracked()) },
				Style:    core.Style{Direction: core.Row, AlignSelf: core.AlignStart, AlignItems: core.AlignCenter, Gap: 5, Padding: core.Symmetric(2, 0), CornerRadius: 5, Color: p.Accent, Cursor: core.CursorPointer, Hover: &core.Style{Color: p.TextLinkHover}, FocusVisible: kit.FocusRingOf(p, 2, 2)},
				Children: []core.Node{kit.TextFunc(text, kit.FontBody, kit.Medium, core.CurrentColor), kit.Chevron{Open: all.Get}}}
		}}}
		if runtime.GOOS != "darwin" {
			children = append(children, connectionsLink(cx, m))
		}
		return kit.Card{TestID: "interfaces", Padding: core.Edges{Top: 16, Left: 20, Right: 20, Bottom: 12}, Gap: 8, Children: children}
	}}
}

func connectionsLink(cx *core.Scope, m locales.Messages) core.Node {
	return pageLink(cx, m.NetworkConnections(), "all-connections", (*nav.Navigator).GoConnections)
}

// energyUse is what uses the power: the apps, where the system tells their power, else by their CPU use, beside what keeps the computer from sleeping and how hot it is.
func energyUse(cx *core.Scope, s *State) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	runner := DepsKey.Use(cx).Runner
	get := poll(cx, 10*time.Second, func(ctx context.Context) ([]string, error) { return sysinfo.Awake(ctx, runner) })
	awake := section(p, m.Awake(), func() []core.Node {
		list, status := get()
		if status != "" {
			return []core.Node{kit.Text(status, kit.FontBody, kit.Regular, p.TextMuted)}
		}
		if len(list) == 0 {
			return []core.Node{kit.Text(m.AwakeNone(), kit.FontBody, kit.Regular, p.TextMuted)}
		}
		var nodes []core.Node
		for _, r := range sleepRequests(m, list) {
			row := kit.Text(r.who, kit.FontBody, kit.Regular, p.TextSecondary)
			if r.what == "" {
				nodes = append(nodes, row)
				continue
			}
			line := metricLine(p, r.who, r.what).(core.View)
			line.Tooltip = kit.TooltipOf(p, r.raw)
			nodes = append(nodes, line)
		}
		return nodes
	})
	top := appRanking(cx, s, "energy-page-top", m.TopCPU(), pageRanks, colCPU)
	if runtime.GOOS == "darwin" {
		top = appRanking(cx, s, "energy-page-top", m.TopPower(), pageRanks, colEnergy)
	}
	return tablePair(top, core.View{Style: core.Style{Gap: 14, MinWidth: core.Pt(0)}, Children: []core.Node{awake, temperatures(cx, s)}})
}

// temperatures are the readings of the sensors, the CPU's and the battery's first and then the hottest.
func temperatures(cx *core.Scope, s *State) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	return core.Dynamic(func(*core.Scope) core.Node {
		var rows []core.Node
		for _, t := range heats(m, s.Latest()) {
			rows = append(rows, gaugeRow(p, t.Name, "heat-"+t.Name, t.Celsius, FormatHeat(t.Celsius)))
		}
		if len(rows) == 0 {
			return nil
		}
		card := gaugeCard(p, m.HeatShort(), "temperatures", rows)
		card.Style.FlexGrow = 1
		return card
	})
}

// gaugeRow is a name, a bar of percent and the figure.
func gaugeRow(p kit.Palette, name, testID string, percent float64, value string) core.Node {
	figure := kit.Tabular(kit.Text(value, kit.FontBody, kit.Medium, p.Text))
	figure.Style.Width, figure.Style.FlexShrink, figure.Style.TextAlign = core.Pt(52), core.NoShrink, core.TextAlignRight
	row := line(flexible(clipped(name, p.TextSecondary)), core.View{Style: core.Style{Width: core.Pt(96), FlexShrink: core.NoShrink}, Children: []core.Node{
		meter(name, func() float64 { return percent }, func() Level { return LevelNormal }, testID)}}, figure)
	row.Tooltip = kit.TooltipOf(p, name)
	return row
}

// gaugeCard lays gaugeRows out in columns.
func gaugeCard(p kit.Palette, title, testID string, rows []core.Node) kit.Card {
	return kit.Card{TestID: testID, Padding: core.Symmetric(16, 20), Gap: 12, Children: []core.Node{
		cardTitle(p, title),
		core.View{Style: core.Style{Display: core.DisplayGrid, GridTemplateColumns: "repeat(auto-fit, minmax(280px, 1fr))", RowGap: 10, ColumnGap: 40}, Children: rows},
	}}
}

// heats are the temperatures known, the CPU's and the battery's first and then the hottest. A Mac has dozens of sensors, many of one kind: those whose names differ only by a number are one, as hot as its hottest.
func heats(m locales.Messages, v *sysinfo.Vitals) []sysinfo.Sensor {
	if v == nil {
		return nil
	}
	var list []sysinfo.Sensor
	if t, ok := v.CPUHeat(); ok {
		list = append(list, sysinfo.Sensor{Name: "CPU", Celsius: t})
	}
	if b := v.Battery; b != nil && b.Celsius != nil {
		list = append(list, sysinfo.Sensor{Name: m.CardBattery(), Celsius: *b.Celsius})
	}
	first := len(list)
	for _, s := range v.Temperatures() {
		// What the chip compares its other sensors with never changes.
		if strings.Contains(s.Name, "tcal") {
			continue
		}
		name := sensorName(m, s.Name)
		i := slices.IndexFunc(list, func(h sysinfo.Sensor) bool { return h.Name == name })
		switch {
		case s.Celsius <= 0 || i >= 0 && i < first:
		case i >= 0:
			list[i].Celsius = max(list[i].Celsius, s.Celsius)
		default:
			list = append(list, sysinfo.Sensor{Name: name, Celsius: s.Celsius})
		}
	}
	slices.SortStableFunc(list[first:], func(a, b sysinfo.Sensor) int {
		return cmp.Or(cmp.Compare(b.Celsius, a.Celsius), cmp.Compare(a.Name, b.Name))
	})
	return list
}

// sensorName is what a sensor measures, as far as its name tells, without the number that tells it from others of its kind.
func sensorName(m locales.Messages, raw string) string {
	switch key := strings.ToLower(raw); {
	case strings.Contains(key, "battery"):
		return m.CardBattery()
	case strings.Contains(key, "nand"), strings.Contains(key, "nvme"), strings.Contains(key, "ssd"):
		return m.CardDisk()
	case strings.Contains(key, "gpu"):
		return "GPU"
	case strings.Contains(key, "cpu"), strings.Contains(key, "k10temp"), strings.Contains(key, "package id"), strings.HasPrefix(key, "core "), strings.HasPrefix(key, "pacc "), strings.HasPrefix(key, "eacc "), strings.HasPrefix(key, "pmu tdie"):
		return "CPU"
	case strings.HasPrefix(key, "pmu"):
		return m.SensorPower()
	}
	return cmp.Or(strings.TrimRight(raw, "0123456789 _-"), raw)
}

// sleepRequest is a program that keeps the computer or its display awake, as far as the system's line about it tells: what is "" where it is in another form.
type sleepRequest struct{ who, what, raw string }

// sleepRequests reads what macOS says, such as "pid 803(Music) · PreventUserIdleSystemSleep". A program often asks the same twice, which counts once.
func sleepRequests(m locales.Messages, list []string) []sleepRequest {
	var out []sleepRequest
	for _, raw := range list {
		r := sleepRequest{who: raw, raw: raw}
		if who, what, ok := strings.Cut(raw, " · "); ok && strings.HasPrefix(who, "pid ") {
			if _, name, ok := strings.Cut(strings.TrimSuffix(who, ")"), "("); ok && name != "" {
				r.who, r.what = name, m.AwakeSystem()
				if strings.Contains(what, "Display") {
					r.what = m.AwakeDisplay()
				}
			}
		}
		if !slices.ContainsFunc(out, func(o sleepRequest) bool { return o.who == r.who && o.what == r.what }) {
			out = append(out, r)
		}
	}
	return out
}

// appTraffic ranks the apps by what they send and receive, where the system tells.
func appTraffic(cx *core.Scope, s *State) core.Node {
	if runtime.GOOS != "darwin" {
		return core.Group{}
	}
	m := locales.For(cx)
	feed := watchTraffic(cx, DepsKey.Use(cx).Runner, true)
	rows := core.NewMemoFunc(cx, func() []processRow {
		return ranked(byApp(allProcesses(s.WithProcesses()), feed.rates.Get(), nil, processOrder{by: colNetwork, descending: true}), colNetwork, pageRanks)
	}, nil)
	return ranking{TestID: "network-page-top", Title: m.AppTraffic(), By: colNetwork, Columns: []column{colDown, colUp}, Count: pageRanks, Bar: wideBar, Rows: rows.Get, Failed: m.PollFailed(), More: connectionsLink(cx, m),
		State: func() listState {
			v := s.WithProcesses()
			switch status := feed.status.Get(); {
			case status == pollNone, status == pollFailed:
				return listUnreadable
			case status == pollReading, v == nil:
				return listPending
			case len(rows.Get()) > 0:
				return listReady
			case feed.rates.Get() == nil, v.Skipped&sysinfo.WithProcesses != 0:
				return listMeasuring
			}
			return listEmpty
		}}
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
		head := line(flexible(cardTitle(p, locales.For(cx).CpuCores())))
		if split {
			head.Children = append(head.Children, legend(p, legendItem{secondary, locales.For(cx).EfficiencyShort()}, legendItem{primary, locales.For(cx).PerformanceShort()}))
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
