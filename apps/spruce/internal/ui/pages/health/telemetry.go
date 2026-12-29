package health

import (
	"fmt"
	"runtime"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
)

func dashboardGrid(cx *core.Scope, s *State, c cards) core.Node {
	pal := kit.PaletteOf(cx)
	showBattery := func() bool { l := s.Latest(); return l != nil && (l.Battery == nil || l.Battery.Present) }
	gpu := func() *sysinfo.GPUStats {
		if l := s.Latest(); l != nil {
			return l.GPU
		}
		return nil
	}
	tint := pal.ChartDiskWrite
	gpuCard := vitalCard{Title: "GPU", Tone: kit.TonePink, Glyph: "gpu", Order: 2, TestID: "card-gpu",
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
				detailRow{Label: "显存占用", Value: func() string {
					if g := gpu(); g != nil && g.MemoryInUse > 0 {
						return FormatBytes(float64(g.MemoryInUse))
					}
					return "—"
				}},
			}
		}}
	link := func(r nav.Route, child core.Node) core.Node {
		return core.View{Role: core.RoleLink, Label: r.Meta().Title + "详情", TestID: "detail-" + string(r), OnPress: func(core.PressEvent) { nav.Use(cx).Go(r) }, Style: core.Style{Cursor: core.CursorPointer, MinWidth: core.Pt(0), CornerRadius: kit.RadiusCard, Hover: &core.Style{Background: pal.SurfaceRowHover}, FocusVisible: kit.FocusRingOf(pal, 2, 2)}, Children: []core.Node{child}}
	}
	var actions []core.Node
	if runtime.GOOS == "darwin" {
		actions = append(actions, kit.Button{Text: "菜单栏指标", Variant: kit.ButtonLink, TestID: "indicator-settings-link", OnPress: func() { nav.Use(cx).GoSettings(nav.SettingsTray) }})
	}
	actions = append(actions, kit.Button{Text: "全部进程", Glyph: "apps", OnPress: func() { nav.Use(cx).Go(nav.Processes) }})
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14}, Children: append([]core.Node{
			kit.TextFunc(func() string {
				if v := s.Latest(); v != nil {
					return fmt.Sprintf("最近 2 分钟   ·   %s", v.At.Local().Format("15:04:05"))
				}
				return "正在读取…"
			}, kit.FontSmall, kit.Medium, pal.TextSecondary), core.View{Style: core.Style{FlexGrow: 1}}}, actions...)},
		core.View{Style: core.Style{Display: core.DisplayGrid, GridTemplateColumns: "repeat(auto-fill, minmax(280px, 1fr))", Gap: 14}, Children: []core.Node{
			link(nav.CPU, c.CPU()), link(nav.Memory, c.Memory()), link(nav.GPU, gpuCard), link(nav.Disk, c.Disk()), link(nav.Network, c.Network()),
			core.Show{When: showBattery, Then: func(*core.Scope) core.Node { return link(nav.Energy, c.Battery()) }}, c.System(),
		}},
	}}
}

// memoryBreakdownRow shows App / Wired / Compressed / Cached buckets when available on the platform.
func memoryBreakdownRow(pal kit.Palette, mem func() sysinfo.MemoryStats) core.Node {
	has := func() bool {
		m := mem()
		return m.App > 0 || m.Wired > 0 || m.Compressed > 0
	}
	return core.Show{
		When: has,
		Then: func(*core.Scope) core.Node {
			if runtime.GOOS != "darwin" {
				if runtime.GOOS == "windows" {
					return core.Group{}
				}
				return legend(pal, legendItem{pal.TextMuted, func() string { return "缓存 " + FormatBytes(float64(mem().Cached)) }})
			}
			return legend(pal,
				legendItem{pal.ChartMemory, func() string { return "App " + FormatBytes(float64(mem().App)) }},
				legendItem{pal.ChartCPU, func() string { return "不可换出 " + FormatBytes(float64(mem().Wired)) }},
				legendItem{pal.ChartNetDown, func() string { return "压缩 " + FormatBytes(float64(mem().Compressed)) }},
				legendItem{pal.TextMuted, func() string { return "缓存 " + FormatBytes(float64(mem().Cached)) }},
			)
		},
	}
}
