package health

import (
	"cmp"
	"fmt"
	"runtime"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

// cardState is what a vitalCard shows: 正在读取… before the first sample, 无法读取 when its metric could not be read, else the figures.
type cardState uint8

const (
	cardPending cardState = iota
	cardUnreadable
	cardReady
)

// stateOf is a metric's cardState from the latest sample and whether the metric is in it.
func stateOf(latest *sysinfo.Vitals, present bool) cardState {
	switch {
	case latest == nil:
		return cardPending
	case !present:
		return cardUnreadable
	}
	return cardReady
}

const (
	// cardHeight is the height of every overview card in every state, so nothing on the page moves as samples arrive.
	cardHeight core.Points = 172
	// visualHeight is the height of the chart or the bar in it.
	visualHeight core.Points = 40
)

// vitalCard is one overview card of 健康监测, a link to the page about its hardware. All have the same parts at the same heights: the headline figure with a caption at its right, one chart or bar, and one line of facts.
type vitalCard struct {
	TestID string
	Route  nav.Route
	// Order is the card's place on the page: the cards come in one after another.
	Order int
	Title string
	Tone  kit.Tone
	Glyph string
	State func() cardState
	// Level colors the card's sign and its figure, as it does in the sidebar.
	Level func() kit.Level
	// Value is the headline figure and Caption what it is a part of, "" for none.
	Value, Caption func() string
	Visual         core.Node
	// Facts are the last line: one spans it, two share it.
	Facts []cardFact
}

// cardFact is a label and its value, left out while the value is "".
type cardFact struct {
	// Series is the color of the chart's line the fact is about, 0 for none.
	Series       core.Color
	Label, Value func() string
	// Sign stands for the label where it shares the line, "" for the label itself.
	Sign string
	// Color is the value's, the text color when nil.
	Color func() core.Color
}

func always(s string) func() string { return func() string { return s } }

// Render implements core.Node.
func (c vitalCard) Render(cx *core.Scope) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	state, level := core.NewMemo(cx, c.State), core.NewMemo(cx, c.Level)
	headline := func() string {
		switch state.Get() {
		case cardPending:
			return m.Reading()
		case cardUnreadable:
			return m.Unreadable()
		}
		return c.Value()
	}
	title := kit.Text(c.Title, kit.FontCardTitle, kit.Semibold, p.Text)
	title.Role = core.RoleHeader
	head := line(core.Dynamic(func(*core.Scope) core.Node {
		return kit.Glyph{Name: c.Glyph, Size: 18, Color: levelColor(p, level.Get(), kit.TileColor(p, c.Tone))}
	}), flexible(title), kit.Glyph{Name: "chevron-right", Size: 14, Color: p.TextMuted})
	body := core.Dynamic(func(*core.Scope) core.Node {
		if state.Get() != cardReady {
			return kit.TextFunc(headline, kit.FontCardTitle, kit.Medium, p.TextMuted)
		}
		value := kit.Tabular(kit.TextFunc(c.Value, kit.FontStat, kit.Bold, levelColor(p, level.Get(), p.Text)))
		value.Style.LetterSpacingEm, value.Style.FlexShrink = kit.LetterSpacingStat, core.NoShrink
		row := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, Gap: 10}, Children: []core.Node{value}}
		if c.Caption != nil {
			caption := kit.Tabular(clippedFunc(c.Caption, p.TextSecondary))
			caption.Style.FlexGrow, caption.Style.FlexBasis, caption.Style.TextAlign = 1, core.Pt(0), core.TextAlignRight
			row.Children = append(row.Children, caption)
		}
		facts := line()
		facts.Style.JustifyContent, facts.Style.MinHeight = core.JustifySpaceBetween, core.Pt(18)
		for _, f := range c.Facts {
			facts.Children = append(facts.Children, f.nodes(p, len(c.Facts) > 1))
		}
		return core.Group{row,
			core.View{Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(visualHeight), JustifyContent: core.JustifyEnd}, Children: []core.Node{c.Visual}},
			facts}
	})
	return core.View{Role: core.RoleLink, TestID: "detail-" + string(c.Route), LabelFunc: func() string { return m.AboutLine(c.Title, headline()) },
		OnPress: func(core.PressEvent) {
			if n := nav.Use(cx); n != nil {
				n.Go(c.Route)
			}
		},
		Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Cursor: core.CursorPointer, CornerRadius: kit.RadiusCard, FocusVisible: kit.FocusRingOf(p, 2, 2),
			Animated: kit.Enter(cx, kit.EnterRise, kit.StaggerDelay(c.Order))},
		Children: []core.Node{
			kit.Card{TestID: c.TestID, Padding: core.Symmetric(15, 20), Gap: 8, Children: []core.Node{head, body},
				Style: core.Style{Height: core.Pt(cardHeight), MinWidth: core.Pt(0), Overflow: core.Hidden, Hover: &core.Style{Background: p.CardHover}}},
		}}
}

// nodes are the fact's texts: at both ends of the line, or side by side when it shares the line.
func (f cardFact) nodes(p kit.Palette, shares bool) core.Node {
	return core.Show{When: func() bool { return f.Value() != "" }, Then: func(*core.Scope) core.Node {
		label := clippedFunc(f.Label, p.TextSecondary)
		if f.Sign != "" {
			label = kit.Text(f.Sign, kit.FontBody, kit.Regular, p.TextSecondary)
			label.LabelFunc = f.Label
		}
		value := kit.Tabular(kit.TextFunc(f.Value, kit.FontBody, kit.Medium, core.CurrentColor))
		value.Style.FlexShrink = core.NoShrink
		row := core.View{StyleFunc: func() core.Style {
			st := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, MinWidth: core.Pt(0), FlexShrink: core.Shrink(1), Color: p.Text}
			if f.Color != nil {
				st.Color = f.Color()
			}
			if !shares {
				st.FlexGrow, st.JustifyContent = 1, core.JustifySpaceBetween
			}
			return st
		}}
		if f.Series != 0 {
			row.Children = append(row.Children, swatch(f.Series))
		}
		row.Children = append(row.Children, label, value)
		return row
	}}
}

// swatch is the short line that names a series of a chart.
func swatch(color core.Color) core.Node {
	return core.View{Style: core.Style{Width: core.Pt(10), Height: core.Pt(3), CornerRadius: 2, Background: color, FlexShrink: core.NoShrink}}
}

// legendItem is a series' color swatch and its text.
type legendItem struct {
	Color core.Color
	Text  string
}

// legend names a chart's series.
func legend(p kit.Palette, items ...legendItem) core.Node {
	var children []core.Node
	for _, it := range items {
		children = append(children, core.HStack(core.Style{AlignItems: core.AlignCenter, Gap: 6}, swatch(it.Color), kit.Text(it.Text, kit.FontSmall, kit.Regular, p.TextSecondary)))
	}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, RowGap: 4, ColumnGap: 16}, Children: children}
}

// meter is the page's thin bar for a share of a whole, percent from 0 to 100.
func meter(label string, percent func() float64, level func() Level, testID string) core.Node {
	return kit.Meter{Height: 6, Label: label, TestID: testID,
		Value: func() float64 { return percent() / 100 },
		Level: func() kit.Level { return kitLevel(level()) }}
}

// kitLevel is l as the shared controls know it.
func kitLevel(l Level) kit.Level {
	switch l {
	case LevelCritical:
		return kit.LevelCritical
	case LevelWarning:
		return kit.LevelWarning
	}
	return kit.LevelNormal
}

// cards are the page's overview cards, their texts in the language of the scope they were made in.
type cards struct {
	s      *State
	m      locales.Messages
	p      kit.Palette
	f      format.Format
	cpu    *core.Memo[Chart]
	memory *core.Memo[Chart]
	disk   *core.Memo[Chart]
	net    *core.Memo[Chart]
}

func newCards(cx *core.Scope, s *State) cards {
	chart := func(pickers ...Picker) *core.Memo[Chart] {
		return core.NewMemoFunc(cx, func() Chart { return ChartData(s.Samples.Get(), pickers...) }, nil)
	}
	return cards{s: s, m: locales.For(cx), p: kit.PaletteOf(cx), f: format.For(cx),
		cpu: chart(func(v sysinfo.Vitals) (float64, bool) {
			if v.CPU == nil {
				return 0, false
			}
			return v.CPU.Percent, true
		}),
		memory: chart(func(v sysinfo.Vitals) (float64, bool) {
			if v.Memory == nil {
				return 0, false
			}
			return v.Memory.Percent, true
		}),
		disk: chart(func(v sysinfo.Vitals) (float64, bool) {
			if v.DiskIO == nil {
				return 0, false
			}
			return v.DiskIO.ReadPerSec, true
		}, func(v sysinfo.Vitals) (float64, bool) {
			if v.DiskIO == nil {
				return 0, false
			}
			return v.DiskIO.WritePerSec, true
		}),
		net: chart(func(v sysinfo.Vitals) (float64, bool) {
			if v.Network == nil {
				return 0, false
			}
			return v.Network.DownloadPerSec, true
		}, func(v sysinfo.Vitals) (float64, bool) {
			if v.Network == nil {
				return 0, false
			}
			return v.Network.UploadPerSec, true
		}),
	}
}

// hardwareCards are the cards with charts as long as the span the hardware pages have.
func hardwareCards(cx *core.Scope, s *State) cards {
	c := newCards(cx, s)
	chart := func(pickers ...func(sysinfo.Point) (float64, bool)) *core.Memo[Chart] {
		return core.NewMemoFunc(cx, func() Chart { return PointChart(s.Points(), pickers...) }, nil)
	}
	c.cpu = chart(func(p sysinfo.Point) (float64, bool) { return p.CPUPercent, p.HasCPU })
	c.memory = chart(func(p sysinfo.Point) (float64, bool) { return p.MemoryPercent, p.HasMemory })
	c.disk = chart(func(p sysinfo.Point) (float64, bool) { return p.DiskReadPerSec, p.HasDiskIO },
		func(p sysinfo.Point) (float64, bool) { return p.DiskWritePerSec, p.HasDiskIO })
	c.net = chart(func(p sysinfo.Point) (float64, bool) { return p.DownloadPerSec, p.HasNetwork },
		func(p sysinfo.Point) (float64, bool) { return p.UploadPerSec, p.HasNetwork })
	return c
}

// The latest sample's metrics, zero while there is none, so a body that is about to go reads safely.
func (c cards) cpuStats() sysinfo.CPUStats {
	if l := c.s.Latest(); l != nil && l.CPU != nil {
		return *l.CPU
	}
	return sysinfo.CPUStats{}
}

func (c cards) memoryStats() sysinfo.MemoryStats {
	if l := c.s.Latest(); l != nil && l.Memory != nil {
		return *l.Memory
	}
	return sysinfo.MemoryStats{}
}

func (c cards) diskUsage() sysinfo.DiskUsage {
	if l := c.s.Latest(); l != nil && l.Disk != nil {
		return *l.Disk
	}
	return sysinfo.DiskUsage{}
}

func (c cards) diskIO() *sysinfo.DiskIO {
	if l := c.s.Latest(); l != nil {
		return l.DiskIO
	}
	return nil
}

func (c cards) network() sysinfo.NetworkIO {
	if l := c.s.Latest(); l != nil && l.Network != nil {
		return *l.Network
	}
	return sysinfo.NetworkIO{}
}

func (c cards) battery() sysinfo.BatteryStats {
	if l := c.s.Latest(); l != nil && l.Battery != nil {
		return *l.Battery
	}
	return sysinfo.BatteryStats{}
}

func (c cards) info() sysinfo.SystemInfo {
	if i := c.s.Info.Get(); i != nil {
		return *i
	}
	return sysinfo.SystemInfo{}
}

func (c cards) CPU() core.Node {
	heat := func() (float64, bool) { return c.s.Latest().CPUHeat() }
	load := func() *sysinfo.LoadAverage { return c.cpuStats().Load }
	p := c.p
	return vitalCard{Title: "CPU", Route: nav.CPU, Tone: kit.ToneBlue, Glyph: "cpu", Order: 0, TestID: "card-cpu",
		Level: c.s.level(nav.CPU),
		State: func() cardState { l := c.s.Latest(); return stateOf(l, l != nil && l.CPU != nil) },
		Value: func() string { return FormatPercent(c.cpuStats().Percent) },
		Caption: func() string {
			// The line below shows the load where no temperature is known.
			if _, ok := heat(); ok && load() != nil {
				return c.m.Load(fmt.Sprintf("%.2f", load().One))
			}
			return ""
		},
		Visual: Sparkline{Height: visualHeight, Chart: c.cpu.Get, Series: filled(p, c.s.level(nav.CPU)), Max: 100, TestID: "chart-cpu"},
		Facts: []cardFact{{Label: func() string {
			if _, ok := heat(); ok {
				return c.m.HeatShort()
			}
			return c.m.LoadShort()
		}, Value: func() string {
			if t, ok := heat(); ok {
				return FormatHeat(t)
			}
			if l := load(); l != nil {
				return FormatLoad(*l)
			}
			return ""
		}}}}
}

func (c cards) Memory() core.Node {
	p := c.p
	pressure := func() sysinfo.MemoryPressure { return c.memoryStats().Pressure }
	return vitalCard{Title: c.m.CardMemory(), Route: nav.Memory, Tone: kit.ToneViolet, Glyph: "memory", Order: 1, TestID: "card-memory",
		Level:   c.s.level(nav.Memory),
		State:   func() cardState { l := c.s.Latest(); return stateOf(l, l != nil && l.Memory != nil) },
		Value:   func() string { return FormatPercent(c.memoryStats().Percent) },
		Caption: func() string { m := c.memoryStats(); return FormatMemory(m.Used) + " / " + FormatMemory(m.Total) },
		Visual:  Sparkline{Height: visualHeight, Chart: c.memory.Get, Series: filled(p, c.s.level(nav.Memory)), Max: 100, TestID: "chart-memory"},
		Facts: []cardFact{{Label: func() string {
			if pressure() != "" {
				return c.m.MemoryPressure()
			}
			return SwapLabel(c.m, runtime.GOOS)
		}, Value: func() string {
			if pressure() != "" {
				return PressureText(c.m, pressure())
			}
			if sw := c.memoryStats().Swap; sw != nil {
				return FormatMemory(sw.Used)
			}
			return ""
		}, Color: func() core.Color { return levelColor(p, kitLevel(PressureLevel(pressure())), p.Text) }}}}
}

// levelColor is the color of what shows a figure at a level: normal while nothing is wrong.
func levelColor(p kit.Palette, l kit.Level, normal core.Color) core.Color {
	switch l {
	case kit.LevelCritical:
		return p.Danger
	case kit.LevelWarning:
		return p.Warning
	}
	return normal
}

func (c cards) GPU() core.Node {
	gpu := func() sysinfo.GPUStats {
		if l := c.s.Latest(); l != nil && l.GPU != nil {
			return *l.GPU
		}
		return sysinfo.GPUStats{}
	}
	return vitalCard{Title: "GPU", Route: nav.GPU, Tone: kit.ToneBlue, Glyph: "gpu", Order: 2, TestID: "card-gpu",
		Level:   c.s.level(nav.GPU),
		State:   func() cardState { l := c.s.Latest(); return stateOf(l, l != nil && l.GPU != nil) },
		Value:   func() string { return FormatPercent(gpu().UtilizationPercent) },
		Caption: func() string { return gpu().Model },
		Visual: Sparkline{Height: visualHeight, TestID: "chart-gpu", Series: filled(c.p, c.s.level(nav.GPU)), Max: 100, Chart: func() Chart {
			return ChartData(c.s.Samples.Get(), func(v sysinfo.Vitals) (float64, bool) {
				if v.GPU == nil {
					return 0, false
				}
				return v.GPU.UtilizationPercent, true
			})
		}},
		Facts: []cardFact{{Label: c.m.GpuMemoryUse, Value: func() string {
			if n := gpu().MemoryInUse; n > 0 {
				return FormatMemory(n)
			}
			return ""
		}}}}
}

func (c cards) Disk() core.Node {
	used := func() float64 { return DiskUsedPercent(c.diskUsage()) }
	rate := func(of func(sysinfo.DiskIO) float64) func() string {
		return func() string {
			if io := c.diskIO(); io != nil {
				return FormatRate(of(*io))
			}
			return ""
		}
	}
	return vitalCard{Title: c.m.CardDisk(), Route: nav.Disk, Tone: kit.ToneCyan, Glyph: "disk", Order: 3, TestID: "card-disk",
		Level:   c.s.level(nav.Disk),
		State:   func() cardState { l := c.s.Latest(); return stateOf(l, l != nil && l.Disk != nil) },
		Value:   func() string { return capacity(c.diskUsage().Free) },
		Caption: func() string { return c.m.AvailableOf(capacity(c.diskUsage().Total)) },
		Visual:  meter(c.m.SystemDiskUsed(), used, func() Level { return UsageLevel(used()) }, "meter-disk"),
		Facts: []cardFact{
			{Label: c.m.ColumnRead, Value: rate(func(io sysinfo.DiskIO) float64 { return io.ReadPerSec })},
			{Label: c.m.ColumnWrite, Value: rate(func(io sysinfo.DiskIO) float64 { return io.WritePerSec })},
		}}
}

func (c cards) Network() core.Node {
	series := paired(c.p)
	return vitalCard{Title: c.m.CardNetwork(), Route: nav.Network, Tone: kit.ToneBlue, Glyph: "network", Order: 4, TestID: "card-network",
		Level:  c.s.level(nav.Network),
		State:  func() cardState { l := c.s.Latest(); return stateOf(l, l != nil && l.Network != nil) },
		Value:  func() string { return FormatRate(c.network().DownloadPerSec + c.network().UploadPerSec) },
		Visual: Sparkline{Height: visualHeight, Chart: c.net.Get, Series: func() []chartSeries { return series }, MinTop: minRateTop, TestID: "chart-network"},
		Facts: []cardFact{
			{Series: series[0].stroke, Sign: "↓", Label: c.m.Download, Value: func() string { return FormatRate(c.network().DownloadPerSec) }},
			{Series: series[1].stroke, Sign: "↑", Label: c.m.Upload, Value: func() string { return FormatRate(c.network().UploadPerSec) }},
		}}
}

// Battery says 无法读取 when the battery could not be read, which takes longer to find out than the first samples do.
func (c cards) Battery() core.Node {
	return vitalCard{Title: c.m.CardBattery(), Route: nav.Energy, Tone: kit.ToneGreen, Glyph: "battery", Order: 5, TestID: "card-battery",
		Level: c.s.level(nav.Energy),
		State: func() cardState {
			l := c.s.Latest()
			if l != nil && l.BatteryPending {
				return cardPending
			}
			return stateOf(l, l != nil && l.Battery != nil)
		},
		Value: func() string { return FormatPercent(c.battery().Percent) },
		Caption: func() string {
			b := c.battery()
			return cmp.Or(BatteryTimeText(c.m, b.State, b.MinutesRemaining), BatteryStateText(c.m, b.State))
		},
		Visual: meter(c.m.BatteryCharge(), func() float64 { return c.battery().Percent }, func() Level { return BatteryLevel(c.battery()) }, "meter-battery"),
		Facts: []cardFact{{Label: c.m.BatteryHealth, Value: func() string {
			if h := c.battery().HealthPercent; h != nil {
				return FormatPercent(*h)
			}
			return ""
		}}}}
}

// Power is a computer's power without a battery, and Heat its temperature where it does not tell its power either: what the sidebar's 能耗 shows.
func (c cards) Power() core.Node {
	watts := func(v *sysinfo.Vitals) (float64, bool) { return v.MachineWatts() }
	return c.gauge(c.m.ColumnPower(), "battery", watts, FormatWatts, 10)
}

func (c cards) Heat() core.Node {
	return c.gauge(c.m.HeatShort(), "thermometer", (*sysinfo.Vitals).CPUHeat, FormatHeat, 100)
}

func (c cards) gauge(title, glyph string, read func(*sysinfo.Vitals) (float64, bool), text func(float64) string, top float64) core.Node {
	return vitalCard{Title: title, Route: nav.Energy, Tone: kit.ToneGreen, Glyph: glyph, Order: 5, TestID: "card-energy",
		Level: c.s.level(nav.Energy),
		State: func() cardState { l := c.s.Latest(); _, ok := read(l); return stateOf(l, ok) },
		Value: func() string { v, _ := read(c.s.Latest()); return text(v) },
		Visual: Sparkline{Height: visualHeight, TestID: "chart-energy", Series: filled(c.p, c.s.level(nav.Energy)), MinTop: top, Chart: func() Chart {
			return ChartData(c.s.Samples.Get(), func(v sysinfo.Vitals) (float64, bool) { return read(&v) })
		}}}
}
