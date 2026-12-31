package health

import (
	"cmp"
	"context"
	"fmt"
	"runtime"
	"slices"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/kit"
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

func volumes(cx *core.Scope) core.Node {
	p := kit.PaletteOf(cx)
	read := DepsKey.Use(cx).Volumes
	if read == nil {
		read = sysinfo.Volumes
	}
	get := poll(cx, 10*time.Second, func(ctx context.Context) ([]sysinfo.Volume, error) { return read(ctx), nil })
	return section(p, locales.For(cx).Volumes(), func() []core.Node {
		list, status := get()
		if status != "" {
			return []core.Node{kit.Text(status, kit.FontBody, kit.Regular, p.TextMuted)}
		}
		var nodes []core.Node
		for _, v := range userVolumes(list, runtime.GOOS) {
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
		for _, r := range byApp(allProcesses(s.Latest()), nil, nil, processOrder{by: col, descending: true}) {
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
			for _, t := range heats(locales.For(cx), v) {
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
		for _, r := range sleepRequests(locales.For(cx), list) {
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
	var processes core.Node = processTable{Title: locales.For(cx).TopCPUProcesses(), Sorted: byCPU, TestID: "energy-page-top", Latest: s.Latest}
	if runtime.GOOS == "darwin" {
		processes = tablePair(topApps(cx, s, colEnergy), processes)
	}
	return core.View{Style: core.Style{Gap: 14}, Children: []core.Node{tablePair(power, awake), processes}}
}

// heats are the temperatures known, the CPU's and the battery's first. A Mac has dozens of sensors, many of one kind: those whose names differ only by a number are one, as hot as its hottest.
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
	slices.SortStableFunc(list[first:], func(a, b sysinfo.Sensor) int { return cmp.Compare(a.Name, b.Name) })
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
