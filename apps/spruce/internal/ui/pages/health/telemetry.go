package health

import (
	"runtime"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

func dashboardGrid(cx *core.Scope, s *State, c cards) core.Node {
	pal, m := kit.PaletteOf(cx), locales.For(cx)
	showBattery := func() bool { l := s.Latest(); return l != nil && (l.Battery == nil || l.Battery.Present) }
	gpu := func() *sysinfo.GPUStats {
		if l := s.Latest(); l != nil {
			return l.GPU
		}
		return nil
	}
	tint, _ := kit.ActivityColors(pal)
	gpuCard := vitalCard{Title: "GPU", Tone: kit.ToneBlue, Glyph: "gpu", Order: 2, TestID: "card-gpu",
		State: func() cardState { return stateOf(s.Latest(), gpu() != nil) },
		Value: func() string {
			if g := gpu(); g != nil {
				return FormatPercent(g.UtilizationPercent)
			}
			return "—"
		},
		Caption: func() string {
			if g := gpu(); g != nil {
				return g.Model
			}
			return ""
		},
		Body: func(*core.Scope) []core.Node {
			return []core.Node{
				Sparkline{TestID: "chart-gpu", Chart: func() Chart {
					return ChartData(s.Samples.Get(), func(v sysinfo.Vitals) (float64, bool) {
						if v.GPU == nil {
							return 0, false
						}
						return v.GPU.UtilizationPercent, true
					})
				}, Series: []chartSeries{{tint, withAlpha(tint, 0.12)}}, Max: 100},
				detailRow{Label: m.GpuMemoryUse(), Value: func() string {
					if g := gpu(); g != nil && g.MemoryInUse > 0 {
						return FormatBytes(float64(g.MemoryInUse))
					}
					return "—"
				}},
			}
		}}
	link := func(r nav.Route, child core.Node) core.Node {
		return core.View{Role: core.RoleLink, Label: m.CardDetails(r.Title(cx)), TestID: "detail-" + string(r), OnPress: func(core.PressEvent) { nav.Use(cx).Go(r) }, Style: core.Style{Cursor: core.CursorPointer, MinWidth: core.Pt(0), CornerRadius: kit.RadiusCard, Hover: &core.Style{Background: pal.SurfaceRowHover}, FocusVisible: kit.FocusRingOf(pal, 2, 2)}, Children: []core.Node{child}}
	}
	threeColumns := core.NewSignal(cx, true)
	var actions []core.Node
	if runtime.GOOS == "darwin" {
		actions = append(actions, kit.Button{Text: m.DashboardIndicators(), Variant: kit.ButtonLink, TestID: "indicator-settings-link", OnPress: func() { nav.Use(cx).GoSettings(nav.SettingsTray) }})
	}
	actions = append(actions, kit.Button{Text: m.DashboardAllProcesses(), Glyph: "apps", OnPress: func() { nav.Use(cx).Go(nav.Processes) }})
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, RowGap: 8, ColumnGap: 14}, Children: append([]core.Node{
			kit.TextFunc(func() string {
				if v := s.Latest(); v != nil {
					return m.DashboardUpdated(v.At.Local())
				}
				return m.Reading()
			}, kit.FontSmall, kit.Medium, pal.TextSecondary), core.View{Style: core.Style{FlexGrow: 1}}}, actions...)},
		core.View{OnLayout: func(b core.Bounds) { threeColumns.Set(b.Size.Width >= 3*280+2*14) }, StyleFunc: func() core.Style {
			var columns core.GridTracks = "repeat(2, minmax(0, 1fr))"
			if threeColumns.Get() {
				columns = "repeat(3, minmax(0, 1fr))"
			}
			return core.Style{Display: core.DisplayGrid, GridTemplateColumns: columns, Gap: 14}
		}, Children: []core.Node{
			link(nav.CPU, c.CPU()), link(nav.Memory, c.Memory()), link(nav.GPU, gpuCard), link(nav.Disk, c.Disk()), link(nav.Network, c.Network()),
			core.Show{When: showBattery, Then: func(*core.Scope) core.Node { return link(nav.Energy, c.Battery()) }},
			core.Show{When: func() bool { return !showBattery() }, Then: func(*core.Scope) core.Node { return c.System() }},
		}},
		core.Show{When: showBattery, Then: func(*core.Scope) core.Node { return c.systemStrip(pal) }},
	}}
}

// memoryBreakdownRow shows App / Wired / Compressed / Cached buckets when available on the platform.
func memoryBreakdownRow(pal kit.Palette, m locales.Messages, mem func() sysinfo.MemoryStats) core.Node {
	has := func() bool {
		v := mem()
		return v.App > 0 || v.Wired > 0 || v.Compressed > 0
	}
	return core.Show{
		When: has,
		Then: func(*core.Scope) core.Node {
			if runtime.GOOS != "darwin" {
				if runtime.GOOS == "windows" {
					return core.Group{}
				}
				return legend(pal, legendItem{pal.TextMuted, func() string { return m.MemoryCached(FormatBytes(float64(mem().Cached))) }})
			}
			return legend(pal,
				legendItem{pal.ChartMemory, func() string { return m.MemoryApp(FormatBytes(float64(mem().App))) }},
				legendItem{pal.ChartCPU, func() string { return m.MemoryWired(FormatBytes(float64(mem().Wired))) }},
				legendItem{pal.ChartNetDown, func() string { return m.MemoryCompressed(FormatBytes(float64(mem().Compressed))) }},
				legendItem{pal.TextMuted, func() string { return m.MemoryCached(FormatBytes(float64(mem().Cached))) }},
			)
		},
	}
}
