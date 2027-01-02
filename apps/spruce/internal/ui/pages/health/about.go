package health

import (
	"cmp"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

// AboutPage is 关于本机: the computer's hardware, system, displays and battery. It names nothing that tells this computer from others of its kind, neither its serial number nor its name.
func AboutPage(cx *core.Scope) core.Node {
	s := newState(cx, DepsKey.Use(cx).Sysinfo, sysinfo.WithGPU)
	return translated(func(cx *core.Scope) core.Node { return aboutPage(cx, s) })
}

// copiedFor is how long the copy button says that it copied.
const copiedFor = 2 * time.Second

// displayFact is what tells a display from another: its pixels, scale, refresh rate and whether it can show HDR.
func displayFact(m locales.Messages, d core.DisplayInfo) string {
	scale := float64(d.Scale)
	if scale <= 0 {
		scale = 1
	}
	pixels := func(n core.Points) int { return int(math.Round(float64(n) * scale)) }
	parts := []string{fmt.Sprintf("%d × %d", pixels(d.Frame.Size.Width), pixels(d.Frame.Size.Height))}
	if scale != 1 {
		parts = append(parts, m.DisplayScale(FormatPercent(scale*100)))
	}
	if d.RefreshRate > 0 {
		parts = append(parts, fmt.Sprintf("%.0f Hz", d.RefreshRate))
	}
	if d.HDR || d.HDRSupported {
		parts = append(parts, "HDR")
	}
	return strings.Join(parts, " · ")
}

// knownFact is a line whose value is read already.
type knownFact struct{ label, value string }

// displayFacts are the displays, the main one first. A single one needs no number.
func displayFacts(m locales.Messages, displays []core.DisplayInfo) []knownFact {
	displays = slices.Clone(displays)
	slices.SortStableFunc(displays, func(a, b core.DisplayInfo) int {
		switch {
		case a.Main == b.Main:
			return 0
		case a.Main:
			return -1
		}
		return 1
	})
	out := make([]knownFact, len(displays))
	for i, d := range displays {
		label := m.DisplayMain()
		if i > 0 {
			label = m.DisplayOther(i + 1)
		}
		out[i] = knownFact{label, displayFact(m, d)}
	}
	return out
}

// batteryFacts are what a battery is like, which changes over months, not its charge.
func batteryFacts(cx *core.Scope, m locales.Messages, b sysinfo.BatteryStats) []knownFact {
	var out []knownFact
	add := func(label, value string) { out = append(out, knownFact{label, value}) }
	if b.HealthPercent != nil {
		add(m.BatteryHealth(), FormatPercent(*b.HealthPercent))
	}
	if b.CycleCount != nil {
		add(m.BatteryCycles(), count(cx, *b.CycleCount))
	}
	capacity := func(label string, mAh, mWh *int) {
		if mAh != nil {
			add(label, count(cx, *mAh)+" mAh")
		} else if mWh != nil {
			add(label, count(cx, *mWh)+" mWh")
		}
	}
	capacity(m.BatteryCapacity(), b.FullChargeMAh, b.FullChargeMWh)
	capacity(m.BatteryDesign(), b.DesignMAh, b.DesignMWh)
	if b.AdapterWatts != nil {
		add(m.PowerAdapter(), fmt.Sprintf("%.0f W", *b.AdapterWatts))
	}
	return out
}

// partTile is a part of the computer by its size, and the way to the page that watches it at work.
type partTile struct {
	route nav.Route
	title string
	// value is the size and note what it is made of, each "" while unknown.
	value, note func() string
	// level colors the note, nil where it is never a warning.
	level func() Level
}

// Render implements core.Node.
func (t partTile) Render(cx *core.Scope) core.Node {
	p, m := kit.PaletteOf(cx), locales.For(cx)
	title := kit.Text(t.title, kit.FontBody, kit.Medium, p.TextSecondary)
	title.MaxLines = 1
	value := kit.Tabular(kit.TextFunc(func() string { return cmp.Or(t.value(), "—") }, kit.FontStat, kit.Bold, p.Text))
	value.Style.LetterSpacingEm, value.MaxLines = kit.LetterSpacingStat, 1
	value.AdjustsFontSizeToFit, value.MinimumFontScale = true, .5
	note := kit.Tabular(kit.TextFunc(t.note, kit.FontSmall, kit.Regular, core.CurrentColor))
	note.MaxLines = 2
	return core.View{Role: core.RoleLink, TestID: "about-" + string(t.route), LabelFunc: func() string {
		return m.AboutLine(t.title, strings.TrimSpace(cmp.Or(t.value(), "—")+" "+t.note()))
	},
		OnPress: func(core.PressEvent) {
			if n := nav.Use(cx); n != nil {
				n.Go(t.route)
			}
		},
		Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Cursor: core.CursorPointer, CornerRadius: kit.RadiusCard, FocusVisible: kit.FocusRingOf(p, 2, 2)},
		Children: []core.Node{kit.Card{Padding: core.Symmetric(14, 16), Gap: 4, Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(112), Hover: &core.Style{Background: p.CardHover}}, Children: []core.Node{
			line(kit.Glyph{Name: t.route.Meta().Glyph, Size: 16, Color: kit.TileColor(p, t.route.Meta().Tone)}, flexible(title)),
			value,
			core.View{StyleFunc: func() core.Style {
				st := core.Style{Color: p.TextSecondary}
				if t.level != nil {
					if l := t.level(); l != LevelNormal {
						st.Color = levelColor(p, l)
					}
				}
				return st
			}, Children: []core.Node{note}},
		}}}}
}

// aboutFact is a line of 关于本机, "" while its value is unknown.
type aboutFact struct {
	label string
	value func() string
}

func aboutPage(cx *core.Scope, s *State) core.Node {
	p, m, c := kit.PaletteOf(cx), locales.For(cx), newCards(cx, s)
	info := c.info
	gpu := func() sysinfo.GPUStats {
		if v := s.Latest(); v != nil && v.GPU != nil {
			return *v.GPU
		}
		return sysinfo.GPUStats{}
	}
	uptime := func() string {
		if v := s.Latest(); v != nil && booted(info().BootTime) {
			return UptimeText(m, info(), v)
		}
		return ""
	}
	memory := func() string {
		if n := info().TotalMemory; n > 0 {
			return FormatMemory(n)
		}
		return ""
	}
	name := func() string { return cmp.Or(info().ModelName, info().Model) }
	gpuModel := func() string { return unless(gpu().Model, info().CPUModel) }
	storage := func() string {
		if d := c.diskUsage(); d.Total > 0 {
			return m.VolumeSpace(FormatBytes(float64(d.Free)), FormatBytes(float64(d.Total)))
		}
		return ""
	}
	// parts are the facts of the tiles, which the copy names as the lists do theirs.
	parts := []aboutFact{
		{m.AboutCPUCores(), func() string { return CoresText(m, info()) }},
		{m.GpuCores(), func() string { return count(cx, gpu().Cores) }},
		{m.CardMemory(), memory},
		{m.SystemDisk(), storage},
	}
	hardware := []aboutFact{
		{m.SystemModel(), name},
		{m.AboutIdentifier(), func() string { return unless(info().Model, name()) }},
		{m.AboutChip(), func() string { return info().CPUModel }},
		{"GPU", gpuModel},
		{m.AboutArchitecture(), func() string { return info().Architecture }},
	}
	software := []aboutFact{
		{m.CardSystem(), func() string { return OSText(info()) }},
		{m.SystemBuild(), func() string { return info().OSBuild }},
		{m.AboutKernel(), func() string { return kernelText(info(), runtime.GOOS) }},
		{m.SystemBooted(), func() string { return FormatBootTime(m, c.f, info().BootTime) }},
		{m.SystemUptime(), uptime},
	}
	// known are facts that only draw their card again when one of them changed, not with each sample.
	known := func(read func() []knownFact) func() []aboutFact {
		memo := core.NewMemoFunc(cx, read, slices.Equal[[]knownFact])
		return func() []aboutFact {
			var out []aboutFact
			for _, f := range memo.Get() {
				out = append(out, aboutFact{f.label, always(f.value)})
			}
			return out
		}
	}
	displays := known(func() []knownFact { return displayFacts(m, cx.Env().Displays()) })
	battery := known(func() []knownFact {
		if b := c.battery(); b.Present {
			return batteryFacts(cx, m, b)
		}
		return nil
	})

	copied := core.NewSignal(cx, 0)
	button := kit.Button{Glyph: "copy", TestID: "about-copy", Disabled: func() bool { return s.Info.Get() == nil },
		TextFunc: func() string {
			if copied.Get() > 0 {
				return m.AboutCopied()
			}
			return m.AboutCopy()
		},
		OnPress: func() {
			var lines []string
			for _, f := range slices.Concat(hardware, parts, software, core.Untracked(cx, displays), core.Untracked(cx, battery)) {
				if v := core.Untracked(cx, f.value); v != "" {
					lines = append(lines, m.AboutLine(f.label, v))
				}
			}
			cx.SetClipboard(strings.Join(lines, "\n"))
			cx.Announce(m.AboutCopied())
			press := copied.GetUntracked() + 1
			copied.Set(press)
			cx.AfterFunc(copiedFor, func() {
				if copied.GetUntracked() == press {
					copied.Set(0)
				}
			})
		}}

	title := kit.TextFunc(func() string { return cmp.Or(name(), nav.About.Title(cx)) }, kit.FontStat, kit.Bold, p.HeroGradientTo)
	title.Style.LetterSpacingEm = kit.LetterSpacingStat
	caption := func(parts ...func() string) core.Node {
		return kit.Tabular(kit.TextFunc(func() string {
			var known []string
			for _, part := range parts {
				if v := part(); v != "" {
					known = append(known, v)
				}
			}
			return strings.Join(known, " · ")
		}, kit.FontBody, kit.Regular, p.TextSecondary))
	}
	hero := kit.Card{Clip: true, TestID: "about-computer", Children: []core.Node{
		core.View{Style: core.Style{Position: core.Relative, Overflow: core.Hidden, Gap: 5, MinHeight: core.Pt(132), JustifyContent: core.JustifyCenter, Padding: core.Symmetric(22, 26)}, Children: []core.Node{
			kit.Landscape(p), title,
			caption(func() string { return info().CPUModel }),
			caption(func() string { return OSText(info()) }, func() string {
				if t := uptime(); t != "" {
					return m.SystemUp(t)
				}
				return ""
			}),
		}},
	}}
	tiles := core.View{TestID: "about-parts", Style: core.Style{Display: core.DisplayGrid, GridTemplateColumns: "repeat(auto-fit, minmax(150px, 1fr))", Gap: 14}, Children: []core.Node{
		partTile{route: nav.CPU, title: "CPU", value: func() string {
			if n := info().PhysicalCores; n > 0 {
				return m.CoresPhysical(n)
			}
			return CoresText(m, info())
		}, note: func() string {
			i := info()
			switch {
			case i.PerformanceCores > 0 && i.EfficiencyCores > 0:
				return m.AboutCoreKinds(i.PerformanceCores, i.EfficiencyCores)
			case i.PhysicalCores > 0 && i.LogicalCores > i.PhysicalCores:
				return m.CoresThreadsOnly(i.LogicalCores)
			}
			return ""
		}},
		partTile{route: nav.GPU, title: "GPU", value: func() string {
			if n := gpu().Cores; n > 0 {
				return m.CoresPhysical(n)
			}
			return gpu().Model
		}, note: func() string {
			if gpu().Cores > 0 {
				return gpuModel()
			}
			return ""
		}},
		partTile{route: nav.Memory, title: m.CardMemory(), value: memory, note: func() string {
			if s := c.memoryStats(); s.Used > 0 {
				return m.UsedSize(FormatMemory(s.Used))
			}
			return ""
		}},
		partTile{route: nav.Disk, title: m.SystemDisk(), value: func() string {
			if d := c.diskUsage(); d.Total > 0 {
				return FormatBytes(float64(d.Total))
			}
			return ""
		}, note: func() string {
			if d := c.diskUsage(); d.Total > 0 {
				return m.AboutFree(FormatBytes(float64(d.Free)))
			}
			return ""
		}, level: func() Level { return UsageLevel(DiskUsedPercent(c.diskUsage())) }},
	}}
	list := func(title string, facts []aboutFact, testID string) core.Node {
		return core.View{TestID: testID, Style: core.Style{MinWidth: core.Pt(0)}, Children: []core.Node{section(p, title, func() []core.Node {
			if s.Info.Get() == nil {
				return []core.Node{kit.Text(m.Reading(), kit.FontBody, kit.Regular, p.TextMuted)}
			}
			lines := make([]core.Node, len(facts))
			for i, f := range facts {
				lines[i] = factLine(p, f.label, f.value)
			}
			return lines
		})}}
	}
	return kit.Page{TestID: "about-page", ScrollKey: nav.About, Header: kit.PageHeader{Route: nav.About, Actions: []core.Node{button}}, Children: []core.Node{
		watchErrorBanner(s), hero,
		tiles,
		tablePair(list(m.AboutHardware(), hardware, "about-hardware"), list(m.AboutSoftware(), software, "about-software")),
		core.Dynamic(func(*core.Scope) core.Node {
			var cards []core.Node
			if facts := displays(); len(facts) > 0 {
				cards = append(cards, list(m.AboutDisplays(), facts, "about-displays"))
			}
			if facts := battery(); len(facts) > 0 {
				cards = append(cards, list(m.CardBattery(), facts, "about-battery"))
			}
			if len(cards) == 0 {
				return nil
			}
			return tablePair(cards...)
		}),
	}}
}

// unless is s, or "" where it says the same as other.
func unless(s, other string) string {
	if s == other {
		return ""
	}
	return s
}

// kernelText is the kernel by name and version, "" where the version is unknown.
func kernelText(info sysinfo.SystemInfo, goos string) string {
	if info.KernelVersion == "" {
		return ""
	}
	return map[string]string{"darwin": "Darwin ", "linux": "Linux ", "windows": "NT "}[goos] + info.KernelVersion
}
