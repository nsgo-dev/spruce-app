package health

import (
	"runtime"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

// cardState is what a VitalCard shows: 正在读取… before the first sample, 无法读取 when its metric could not be read, else the figures.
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

// vitalCard is one overview card of the page: an icon and title, the headline figure, its caption and the details below. The body changes only when State does, so the meters and charts in it stay mounted from sample to sample.
type vitalCard struct {
	Title  string
	Tone   kit.Tone
	Glyph  string
	TestID string
	// Order is the card's place on the page: the cards come in one after another.
	Order   int
	State   func() cardState
	Value   func() string
	Caption func() string
	Body    func(cx *core.Scope) []core.Node
}

// Render implements core.Node.
func (c vitalCard) Render(cx *core.Scope) core.Node {
	pal, m := kit.PaletteOf(cx), locales.For(cx)
	state := core.NewMemo(cx, c.State)
	head := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{
		kit.Glyph{Name: c.Glyph, Size: 19, Color: kit.TileColor(pal, c.Tone)},
		core.Text{Content: c.Title, Role: core.RoleHeader, Style: core.Style{FontFamily: kit.FontSans(), FontWeight: kit.Semibold,
			FontSize: kit.FontCardTitle, Color: pal.Text}},
	}}
	if c.TestID != "card-system" {
		head.Children = append(head.Children, core.View{Style: core.Style{FlexGrow: 1}}, kit.Glyph{Name: "chevron-right", Size: 14, Color: pal.TextMuted})
	}
	body := core.Dynamic(func(*core.Scope) core.Node {
		switch state.Get() {
		case cardPending:
			return pendingValue(pal, m.Reading())
		case cardUnreadable:
			return pendingValue(pal, m.Unreadable())
		}
		return core.Func(func(cx *core.Scope) core.Node {
			nodes := []core.Node{kit.Tabular(core.Text{ContentFunc: c.Value, Style: core.Style{FontFamily: kit.FontSans(),
				FontWeight: kit.Bold, FontSize: kit.FontStat, LetterSpacingEm: kit.LetterSpacingStat, Color: pal.Text}})}
			if c.Caption != nil {
				nodes = append(nodes, core.Show{When: func() bool { return c.Caption() != "" }, Then: func(*core.Scope) core.Node {
					return core.View{Style: core.Style{Margin: core.Edges{Top: -6}}, Children: []core.Node{
						kit.Tabular(kit.TextFunc(c.Caption, kit.FontBody, kit.Regular, pal.TextSecondary)),
					}}
				}})
			}
			if c.Body != nil {
				nodes = append(nodes, c.Body(cx)...)
			}
			return core.Group(nodes)
		})
	})
	return core.View{Role: core.RoleRegion, Label: c.Title, TestID: c.TestID,
		Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Animated: kit.Enter(cx, kit.EnterRise, kit.StaggerDelay(c.Order))}, Children: []core.Node{
			kit.Card{Padding: core.Symmetric(18, 19), Gap: 10, Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)}, Children: []core.Node{head, body}},
		}}
}

// pendingValue is the headline while there is no figure.
func pendingValue(pal kit.Palette, s string) core.Node {
	return kit.Text(s, kit.FontCardTitle, kit.Medium, pal.TextMuted)
}

// detailRow is one label and value pair under a card's headline; Color colors the value (the text color when 0).
type detailRow struct {
	Label string
	Value func() string
	Color func() core.Color
}

// detailList shows label and value pairs under a card's headline.
func detailList(rows ...core.Node) core.Node {
	return core.View{Style: core.Style{Gap: 4}, Children: rows}
}

// Render implements core.Node.
func (r detailRow) Render(cx *core.Scope) core.Node {
	pal := kit.PaletteOf(cx)
	value := core.Text{ContentFunc: r.Value, StyleFunc: func() core.Style {
		c := pal.Text
		if r.Color != nil {
			c = r.Color()
		}
		return core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: c, TextAlign: core.TextAlignRight,
			FontVariant: core.FontTabularNums, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}
	}}
	return core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, Gap: 12}, Children: []core.Node{
		core.Text{Content: r.Label, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontBody, Color: pal.TextMuted, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}},
		value,
	}}
}

// foot is a card's quiet last line (.vital-card-foot).
func foot(pal kit.Palette, fn func() string) core.Node {
	t := kit.Tabular(kit.TextFunc(fn, kit.FontBody, kit.Regular, pal.TextMuted))
	return t
}

// legendItem is a series' color swatch and its text.
type legendItem struct {
	Color core.Color
	Text  func() string
}

// legend names a chart's series under it.
func legend(pal kit.Palette, items ...legendItem) core.Node {
	var children []core.Node
	for _, it := range items {
		children = append(children, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(10), Height: core.Pt(3), CornerRadius: 2, Background: it.Color, FlexShrink: core.NoShrink}},
			kit.Tabular(kit.TextFunc(it.Text, kit.FontBody, kit.Regular, pal.TextSecondary)),
		}})
	}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, RowGap: 4, ColumnGap: 16}, Children: children}
}

// meter is the page's thin bar for a share of a whole, percent from 0 to 100.
func meter(label string, percent func() float64, level func() Level, testID string) core.Node {
	return kit.Meter{Height: 6, Label: label, TestID: testID,
		Value: func() float64 { return percent() / 100 },
		Level: func() kit.Level {
			switch level() {
			case LevelCritical:
				return kit.LevelCritical
			case LevelWarning:
				return kit.LevelWarning
			}
			return kit.LevelNormal
		}}
}

// coreBars are the CPU card's bars, one per logical CPU, filled to its use.
func coreBars(pal kit.Palette, m locales.Messages, perCore func() []float64) core.Node {
	indices := func() []int {
		out := make([]int, len(perCore()))
		for i := range out {
			out[i] = i
		}
		return out
	}
	return core.View{Role: core.RoleImage, LabelFunc: func() string { return CoresLabel(m, perCore()) }, TestID: "core-bars",
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignEnd, Gap: 3, Height: core.Pt(28)},
		Children: []core.Node{core.Each(indices, func(i int) int { return i }, func(_ *core.Scope, index func() int, _ func() int) core.Node {
			fill := core.View{StyleFunc: func() core.Style {
				p := 0.0
				if cores := perCore(); index() < len(cores) {
					p = min(100, max(0, cores[index()]))
				}
				col := pal.ChartCPU
				switch {
				case p >= 80:
					col = pal.Danger
				case p >= 45:
					col = pal.Warning
				}
				return core.Style{Height: core.Pct(float32(p)), Background: col,
					Transition: core.Transition{Duration: 300 * time.Millisecond, Easing: core.Ease, Properties: core.TransitionLayout}}
			}}
			return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), Height: core.Pct(100), JustifyContent: core.JustifyEnd,
				CornerRadius: 2, Background: pal.CoreBarTrack, Overflow: core.Hidden}, Children: []core.Node{fill}}
		})}}
}

// cards are the page's overview cards, their texts in the language of the scope they were made in.
type cards struct {
	s      *State
	m      locales.Messages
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
	return cards{s: s, m: locales.For(cx), f: format.For(cx),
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
	return vitalCard{Title: "CPU", Tone: kit.ToneBlue, Glyph: "cpu", Order: 0, TestID: "card-cpu",
		State: func() cardState { l := c.s.Latest(); return stateOf(l, l != nil && l.CPU != nil) },
		Value: func() string { return FormatPercent(c.cpuStats().Percent) },
		Caption: func() string {
			if load := c.cpuStats().Load; load != nil {
				return c.m.Load(FormatLoad(*load))
			}
			return ""
		},
		Body: func(cx *core.Scope) []core.Node {
			pal := kit.PaletteOf(cx)
			return []core.Node{
				coreBars(pal, c.m, func() []float64 { return c.cpuStats().PerCore }),
				Sparkline{Chart: c.cpu.Get, Series: cpuSeries(pal), Max: 100, TestID: "chart-cpu"},
				core.Show{
					When: func() bool {
						st := c.cpuStats()
						return st.UserPercent > 0 || st.SystemPercent > 0
					},
					Then: func(*core.Scope) core.Node {
						return legend(pal,
							legendItem{pal.ChartCPU, func() string { return c.m.CpuUser(FormatPercent(c.cpuStats().UserPercent)) }},
							legendItem{pal.Danger, func() string { return c.m.CpuSystem(FormatPercent(c.cpuStats().SystemPercent)) }},
						)
					},
				},
				core.Show{When: func() bool { return CPUFoot(c.m, c.info()) != "" }, Then: func(*core.Scope) core.Node {
					return foot(pal, func() string { return CPUFoot(c.m, c.info()) })
				}},
			}
		}}
}

func (c cards) Memory() core.Node {
	return vitalCard{Title: c.m.CardMemory(), Tone: kit.ToneViolet, Glyph: "memory", Order: 1, TestID: "card-memory",
		State: func() cardState { l := c.s.Latest(); return stateOf(l, l != nil && l.Memory != nil) },
		Value: func() string { return FormatPercent(c.memoryStats().Percent) },
		Caption: func() string {
			mem := c.memoryStats()
			return c.m.UsedOfTotal(FormatMemory(mem.Used), FormatMemory(mem.Total))
		},
		Body: func(cx *core.Scope) []core.Node {
			pal := kit.PaletteOf(cx)
			swap := detailRow{Label: SwapLabel(c.m, runtime.GOOS), Value: func() string {
				if sw := c.memoryStats().Swap; sw != nil {
					return c.m.UsedSize(FormatMemory(sw.Used))
				}
				return c.m.Unreadable()
			}}
			pressure := core.Show{When: func() bool { return c.memoryStats().Pressure != "" }, Then: func(*core.Scope) core.Node {
				return detailRow{Label: c.m.MemoryPressure(), Value: func() string { return PressureText(c.m, c.memoryStats().Pressure) }, Color: func() core.Color {
					switch PressureLevel(c.memoryStats().Pressure) {
					case LevelCritical:
						return pal.Danger
					case LevelWarning:
						return pal.Warning
					}
					return pal.PressureNormal
				}}
			}}
			return []core.Node{
				meter(c.m.MemoryUsed(), func() float64 { return c.memoryStats().Percent }, func() Level { return PressureLevel(c.memoryStats().Pressure) }, "meter-memory"),
				Sparkline{Chart: c.memory.Get, Series: memorySeries(pal), Max: 100, TestID: "chart-memory"},
				memoryBreakdownRow(pal, c.m, c.memoryStats),
				detailList(swap, pressure),
			}
		}}
}

func (c cards) Disk() core.Node {
	return vitalCard{Title: c.m.CardDisk(), Tone: kit.ToneCyan, Glyph: "disk", Order: 2, TestID: "card-disk",
		State: func() cardState { l := c.s.Latest(); return stateOf(l, l != nil && l.Disk != nil) },
		Value: func() string { return c.m.AvailableSize(FormatBytes(float64(c.diskUsage().Free))) },
		Caption: func() string {
			d := c.diskUsage()
			return c.m.UsedOfTotal(FormatBytes(float64(d.Used)), FormatBytes(float64(d.Total)))
		},
		Body: func(cx *core.Scope) []core.Node {
			pal := kit.PaletteOf(cx)
			used := func() float64 { return DiskUsedPercent(c.diskUsage()) }
			return []core.Node{
				meter(c.m.SystemDiskUsed(), used, func() Level { return UsageLevel(used()) }, "meter-disk"),
				Sparkline{Chart: c.disk.Get, Series: diskSeries(pal), MinTop: minRateTop, TestID: "chart-disk"},
				core.Show{When: func() bool { return c.diskIO() != nil },
					Then: func(*core.Scope) core.Node {
						rate := func(read bool) string {
							io := c.diskIO()
							if io == nil {
								return ""
							}
							if read {
								return c.m.ReadRate(FormatRate(io.ReadPerSec))
							}
							return c.m.WriteRate(FormatRate(io.WritePerSec))
						}
						return legend(pal, legendItem{pal.ChartCPU, func() string { return rate(true) }}, legendItem{pal.ChartNetUp, func() string { return rate(false) }})
					},
					Else: func(*core.Scope) core.Node { return foot(pal, c.m.RatesUnreadable) }},
			}
		}}
}

func (c cards) Network() core.Node {
	return vitalCard{Title: c.m.CardNetwork(), Tone: kit.ToneBlue, Glyph: "network", Order: 3, TestID: "card-network",
		State:   func() cardState { l := c.s.Latest(); return stateOf(l, l != nil && l.Network != nil) },
		Value:   func() string { return "↓ " + FormatRate(c.network().DownloadPerSec) },
		Caption: func() string { return "↑ " + FormatRate(c.network().UploadPerSec) },
		Body: func(cx *core.Scope) []core.Node {
			pal := kit.PaletteOf(cx)
			return []core.Node{
				Sparkline{Chart: c.net.Get, Series: networkSeries(pal), MinTop: minRateTop, TestID: "chart-network"},
				legend(pal, legendItem{pal.ChartNetDown, c.m.Download}, legendItem{pal.ChartNetUp, c.m.Upload}),
			}
		}}
}

// Battery is shown on a machine with a battery, and says 无法读取 when the battery could not be read.
func (c cards) Battery() core.Node {
	return vitalCard{Title: c.m.CardBattery(), Tone: kit.ToneGreen, Glyph: "battery", Order: 4, TestID: "card-battery",
		State:   func() cardState { l := c.s.Latest(); return stateOf(l, l != nil && l.Battery != nil) },
		Value:   func() string { return FormatPercent(c.battery().Percent) },
		Caption: func() string { return BatteryCaption(c.m, c.battery()) },
		Body: func(*core.Scope) []core.Node {
			return []core.Node{
				meter(c.m.BatteryCharge(), func() float64 { return c.battery().Percent }, func() Level { return BatteryLevel(c.battery()) }, "meter-battery"),
				detailList(
					detailRow{Label: c.m.BatteryCycles(), Value: func() string {
						if n := c.battery().CycleCount; n != nil {
							return c.m.BatteryCyclesValue(*n)
						}
						return c.m.Unreadable()
					}},
					detailRow{Label: c.m.BatteryCapacity(), Value: func() string {
						if p := c.battery().HealthPercent; p != nil {
							return c.m.BatteryCapacityValue(FormatPercent(*p))
						}
						return c.m.Unreadable()
					}},
				),
			}
		}}
}

func (c cards) System() core.Node {
	orUnknown := func(s string) string {
		if s == "" {
			return c.m.Unreadable()
		}
		return s
	}
	return vitalCard{Title: c.m.CardSystem(), Tone: kit.ToneSlate, Glyph: "display", Order: 5, TestID: "card-system",
		State: func() cardState {
			if c.s.Info.Get() == nil {
				return cardPending
			}
			return cardReady
		},
		Value: func() string { return orUnknown(OSText(c.info())) },
		Body: func(*core.Scope) []core.Node {
			return []core.Node{detailList(
				detailRow{Label: c.m.SystemBuild(), Value: func() string { return orUnknown(c.info().OSBuild) }},
				detailRow{Label: c.m.SystemModel(), Value: func() string { return orUnknown(c.info().Model) }},
				detailRow{Label: c.m.SystemUptime(), Value: func() string { return UptimeText(c.m, c.info(), c.s.Latest()) }},
				detailRow{Label: c.m.SystemBooted(), Value: func() string { return orUnknown(FormatBootTime(c.m, c.f, c.info().BootTime)) }},
			)}
		}}
}

// The extra system details occupy one line on laptops, leaving two even rows for the live cards.
func (c cards) systemStrip(p kit.Palette) core.Node {
	val := func(fn func() string) core.Node {
		return kit.Tabular(kit.TextFunc(func() string {
			if s := fn(); s != "" {
				return s
			}
			return "—"
		}, kit.FontBody, kit.Medium, p.Text))
	}
	nodes := []core.Node{kit.Glyph{Name: "display", Size: 17, Color: p.TextSecondary}, val(func() string { return OSText(c.info()) })}
	for _, field := range []struct {
		label string
		get   func() string
	}{
		{c.m.SystemBuild(), func() string { return c.info().OSBuild }},
		{c.m.SystemModel(), func() string { return c.info().Model }},
		{c.m.SystemUptime(), func() string { return UptimeText(c.m, c.info(), c.s.Latest()) }},
		{c.m.SystemBooted(), func() string { return FormatBootTime(c.m, c.f, c.info().BootTime) }},
	} {
		nodes = append(nodes, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7, Margin: core.Edges{Left: 12}}, Children: []core.Node{kit.Text(field.label, kit.FontSmall, kit.Regular, p.TextMuted), val(field.get)}})
	}
	return core.View{TestID: "card-system", Role: core.RoleRegion, Label: c.m.CardSystem(), Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 9, AlignItems: core.AlignCenter, Padding: core.Symmetric(13, 18), BorderWidth: 1, BorderColor: p.BorderCard, Background: p.SurfaceCard, CornerRadius: kit.RadiusCard}, Children: nodes}
}
