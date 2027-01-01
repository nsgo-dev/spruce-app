package menubar

import (
	"math"
	"slices"
	"testing"
	"time"

	_ "github.com/nsgo-dev/nsgo" // Link the native host for macOS window tests.
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/kit/kittest"
	"spruce/apps/spruce/internal/ui/pages/health/healthfake"
	"spruce/apps/spruce/internal/ui/testlang"
)

func panelSamples() []sysinfo.Vitals {
	var list []sysinfo.Vitals
	var all []sysinfo.ProcessUsage
	for i, name := range []string{"Xcode", "Spotlight", "Safari", "Terminal", "Music"} {
		all = append(all, sysinfo.ProcessUsage{PID: int32(812 + i), Name: name, Disk: &sysinfo.DiskIO{ReadPerSec: float64(5-i) * 81e3, WritePerSec: 12e3}})
	}
	for i := range maxHistory {
		sample := healthfake.Sample(time.Date(2026, 11, 14, 9, 2, 0, 0, time.UTC).Add(time.Duration(i-maxHistory+1) * 2 * time.Second))
		x := float64(i)
		sample.CPU.UserPercent = 26 + 12*math.Sin(x/2) + 5*math.Cos(x*3) + 8*math.Sin(x*1.8)
		sample.CPU.SystemPercent = 10 + 5*math.Cos(x)
		sample.CPU.Percent = sample.CPU.UserPercent + sample.CPU.SystemPercent
		sample.CPU.PerCore = []float64{15, 24, 31, 9, 20, 45, 58, 24, 31, 26, 47, 29}
		sample.Memory.App, sample.Memory.Wired, sample.Memory.Compressed = 16e9, 5e9, 35e8
		sample.Memory.Available = sample.Memory.Total - sample.Memory.Used
		sample.Memory.Percent += 3 * math.Sin(x/4)
		sample.DiskIO.ReadPerSec *= 1 + 0.8*math.Cos(x/2)
		sample.Network.DownloadPerSec *= 1 + 0.7*math.Sin(x/3) + 0.2*math.Cos(x*1.7)
		sample.GPU = &sysinfo.GPUStats{Model: "Apple M4 Max", MemoryAllocated: 2400000000, RendererPercent: 31, UtilizationPercent: 20 + 13*math.Sin(x/3), MemoryInUse: 12e8}
		sample.Sensors = []sysinfo.Sensor{{Name: "CPU", Celsius: 52 + 6*math.Sin(x/3)}, {Name: "GPU", Celsius: 49}}
		sample.Processes.All = all
		for j, name := range []string{"Terminal", "Music", "Preview"} {
			mem := uint64(15e8 - j*2e8)
			sample.Processes.TopMemory = append(sample.Processes.TopMemory, sysinfo.ProcessUsage{PID: int32(600 + j), Memory: &mem, Name: name})
			pct := 4 - float64(j)
			sample.Processes.TopCPU = append(sample.Processes.TopCPU, sysinfo.ProcessUsage{PID: int32(600 + j), CPUPercent: &pct, Name: name})
		}
		list = append(list, sample)
	}
	return list
}

func TestMonitorPanel(t *testing.T) {
	var scope *core.Scope
	var opened Kind
	var settings bool
	var inspected int32
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		scope = cx
		st := newState(cx)
		info := healthfake.Info()
		st.info.Set(&info)
		st.samples.Set(panelSamples())
		cfg := Config{OpenProcess: func(p sysinfo.ProcessUsage) { inspected = p.PID }, Summary: func() string { return "可释放 27.5 GB" }, OpenKind: func(k Kind) { opened = k }, OpenSettings: func() { settings = true }}
		return core.Dynamic(func(cx *core.Scope) core.Node {
			p := kit.PaletteOf(cx)
			bar := horizontal(13, statusLayout{}.indicator(cx, KindCPU, st, enginesettings.TrayStyleIconText), statusLayout{}.indicator(cx, KindMemory, st, enginesettings.TrayStyleIconText), statusLayout{}.indicator(cx, KindNetwork, st, enginesettings.TrayStyleIconText), statusLayout{}.indicator(cx, KindTemperature, st, enginesettings.TrayStyleIconText))
			bar.Style.Background = p.SurfaceCard
			bar.Style.JustifyContent = core.JustifyCenter
			bar.Style.Height = core.Pt(30)
			return core.View{Style: core.Style{Background: p.SurfaceSidebar, FlexGrow: 1, Gap: 8, AlignItems: core.AlignCenter, Padding: core.Edges{Top: 30}}, Children: []core.Node{
				bar, core.View{Style: core.Style{CornerRadius: 15, Overflow: core.Hidden, BorderWidth: 1, BorderColor: p.BorderCard}, Children: []core.Node{monitorPanel(cx, st, KindDashboard, cfg, nil)}},
			}}
		})
	}, nsgotest.Size(398, 730))
	a.WaitFor("id:summary-cpu", 5*time.Second)
	if h := a.Find("id:summary-temperature >> text:最高温").Frame.Size.Height; h > 22 {
		t.Fatalf("temperature label wrapped to %v points", h)
	}
	a.Screenshot("menubar-summary")
	a.Press("id:summary-cpu")
	a.WaitFor("id:popover-cpu-matrix", 5*time.Second)
	a.Screenshot("menubar-cpu")
	a.WaitFor("id:core-bars", 5*time.Second)
	a.Press("id:inspect-812")
	if inspected != 812 {
		t.Fatal(inspected)
	}
	for _, k := range panelKinds[1:] {
		a.Press("id:tab-" + string(k))
		a.WaitFor("id:popover-"+string(k)+"-matrix", 5*time.Second)
		if k == KindNetwork || k == KindTemperature {
			a.Screenshot("menubar-" + string(k))
		}
		a.Settle()
		if h := a.Find("id:monitor-panel").Frame.Size.Height; h > panelMaxHeight {
			t.Errorf("%s height %v", k, h)
		}
		a.Press("id:panel-open")
		if opened != k {
			t.Fatalf("opening %s went to %s", k, opened)
		}
	}
	a.Press("id:tab-network")
	a.Press("id:panel-list")
	if opened != KindConnections {
		t.Fatal(opened)
	}
	a.Press("id:tab-dashboard")
	a.Press("id:panel-cleanup")
	if opened != KindOverview {
		t.Fatal(opened)
	}
	a.Press("id:panel-settings")
	if !settings {
		t.Fatal("settings")
	}
	a.Post(func() { scope.SetAppearance(core.AppearanceDark) })
	a.Settle()
	a.Press("id:summary-memory")
	a.WaitFor("id:popover-memory-matrix", 5*time.Second)
	a.Screenshot("menubar-memory-dark")
}

func TestMain(m *testing.M) { nsgotest.Main(m) }

// drawnStyles are the looks that the app draws itself.
var drawnStyles = []string{enginesettings.TrayStyleIconText, enginesettings.TrayStyleTrend, enginesettings.TrayStyleIcon, enginesettings.TrayStyleChart}

func TestStatusIndicators(t *testing.T) {
	var scope *core.Scope
	var state *state
	samples := panelSamples()
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		scope = cx
		state = newState(cx)
		state.samples.Set(samples)
		return core.Dynamic(func(cx *core.Scope) core.Node {
			pal := kit.PaletteOf(cx)
			var rows []core.Node
			for _, style := range drawnStyles {
				row := horizontal(16)
				for _, kind := range panelKinds[1:] {
					row.Children = append(row.Children, statusLayout{}.indicator(cx, kind, state, style))
				}
				rows = append(rows, row)
			}
			return core.View{Style: core.Style{Background: pal.SurfaceCard, Padding: core.All(14), Gap: 12, AlignItems: core.AlignCenter, FlexGrow: 1}, Children: rows}
		})
	}, nsgotest.Size(638, 156))
	a.Settle()
	a.Screenshot("status-light")
	var widths []core.Points
	for _, kind := range panelKinds[1:] {
		for _, v := range a.Query("id:status-" + string(kind)) {
			widths = append(widths, v.Frame.Size.Width)
		}
	}
	if len(widths) != 7*len(drawnStyles) {
		t.Fatal(widths)
	}
	last := healthfake.Sample(time.Now())
	last.CPU.Percent, last.Memory.Percent = 100, 100
	last.Network.DownloadPerSec = 999.8e6
	last.Network.UploadPerSec = 999_999
	last.DiskIO.ReadPerSec = 999.8e6
	last.DiskIO.WritePerSec = 1.2e9
	last.Sensors = []sysinfo.Sensor{{Name: "CPU", Celsius: 101}}
	a.Post(func() { state.samples.Set([]sysinfo.Vitals{last}); scope.SetAppearance(core.AppearanceDark) })
	a.Settle()
	a.Screenshot("status-dark")
	i := 0
	for _, kind := range panelKinds[1:] {
		for _, v := range a.Query("id:status-" + string(kind)) {
			for _, child := range v.Children {
				if child.Frame.Origin.X+child.Frame.Size.Width > v.Frame.Size.Width+1 || child.Frame.Size.Height > v.Frame.Size.Height+1 {
					t.Errorf("%s overflows %v with %v", kind, v.Frame, child.Frame)
				}
			}
			if i >= len(widths) || v.Frame.Size.Width != widths[i] {
				t.Fatalf("%s changed width", kind)
			}
			i++
		}
	}

	if i != len(widths) {
		t.Fatalf("missing items: got %d of %d", i, len(widths))
	}
}

func TestCompactMenuReadingsFit(t *testing.T) {
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		st := newState(cx)
		last := healthfake.Sample(time.Now())
		last.CPU.Percent, last.Memory.Percent = 100, 100
		last.GPU = &sysinfo.GPUStats{UtilizationPercent: 100}
		last.Network.DownloadPerSec, last.Network.UploadPerSec = 999e6, 999e6
		last.DiskIO.ReadPerSec, last.DiskIO.WritePerSec = 999e6, 999e6
		last.Sensors = []sysinfo.Sensor{{Name: "CPU", Celsius: 101}}
		st.samples.Set([]sysinfo.Vitals{last})
		var rows []core.Node
		for _, font := range []core.Points{-1, 0, 1} {
			layout := statusLayout{font: font, space: -4}
			for _, style := range drawnStyles {
				row := horizontal(8)
				for _, k := range panelKinds[1:] {
					row.Children = append(row.Children, layout.indicator(cx, k, st, style))
				}
				rows = append(rows, row)
			}
		}
		return core.View{Style: core.Style{Gap: 8}, Children: rows}
	}, nsgotest.Size(700, 380))
	a.Settle()
	for _, k := range panelKinds[1:] {
		for _, v := range a.Query("id:status-" + string(k)) {
			for _, child := range v.Children {
				b := child.Frame
				if b.Origin.X < -1 || b.Origin.X+b.Size.Width > v.Frame.Size.Width+1 || b.Size.Height > v.Frame.Size.Height+1 {
					t.Errorf("%s overflows %v with %v", k, v.Frame, b)
				}
			}
		}
	}
}

func TestPopoverLoadingLayout(t *testing.T) {
	for _, k := range []Kind{KindCPU, KindMemory} {
		t.Run(string(k), func(t *testing.T) {
			var st *state
			ready := panelSamples()
			light := ready[len(ready)-1]
			light.Processes, light.GPU, light.Sensors, light.Skipped = nil, nil, nil, sysinfo.Full
			a := testlang.Start(t, func(cx *core.Scope) core.Node {
				st = newState(cx)
				info := healthfake.Info()
				st.info.Set(&info)
				st.samples.Set([]sysinfo.Vitals{light})
				return monitorPanel(cx, st, k, Config{}, nil)
			}, nsgotest.Size(328, 740))
			a.WaitFor("label:正在采集进程…", 5*time.Second)
			a.Settle()
			height := a.Find("id:monitor-panel").Frame.Size.Height
			footer := a.Find("id:panel-open").Frame.Origin.Y
			a.Post(func() { st.samples.Set(ready) })
			a.WaitFor("text:Terminal", 5*time.Second)
			a.Settle()
			if got := a.Find("id:monitor-panel").Frame.Size.Height; got != height {
				t.Errorf("height changed from %v to %v", height, got)
			}
			if got := a.Find("id:panel-open").Frame.Origin.Y; got != footer {
				t.Errorf("footer moved from %v to %v", footer, got)
			}
		})
	}
}

// Every tab as it opens, and a processor that has been full since the app started.
func TestPanelTabs(t *testing.T) {
	full := panelSamples()
	busy := panelSamples()[18:]
	for i := range busy {
		cpu := *busy[i].CPU
		cpu.Percent, cpu.UserPercent, cpu.SystemPercent = 100, 61, 39
		cpu.PerCore = slices.Repeat([]float64{100}, 12)
		busy[i].CPU, busy[i].Processes, busy[i].Sensors, busy[i].Skipped = &cpu, nil, nil, sysinfo.WithProcesses|sysinfo.WithSensors
	}
	show := func(name, lang string, list []sysinfo.Vitals, k Kind, dark bool) {
		t.Run(name, func(t *testing.T) {
			a := testlang.Start(t, func(cx *core.Scope) core.Node {
				if dark {
					cx.SetAppearance(core.AppearanceDark)
				}
				st := newState(cx)
				info := healthfake.Info()
				st.info.Set(&info)
				st.samples.Set(list)
				return core.Dynamic(func(cx *core.Scope) core.Node {
					p := kit.PaletteOf(cx)
					return core.View{Style: core.Style{Background: p.SurfaceSidebar, FlexGrow: 1, AlignItems: core.AlignCenter, Padding: core.All(12)}, Children: []core.Node{
						core.View{Style: core.Style{CornerRadius: 15, Overflow: core.Hidden, BorderWidth: 1, BorderColor: p.BorderCard}, Children: []core.Node{monitorPanel(cx, st, k, Config{}, nil)}}}}
				})
			}, nsgotest.Size(356, 680), nsgotest.Locale(lang))
			a.WaitFor("id:monitor-panel", 5*time.Second)
			a.Settle()
			a.Screenshot("panel-" + name)
			if h := a.Find("id:monitor-panel").Frame.Size.Height; h > panelMaxHeight {
				t.Errorf("%v points high", h)
			}
			kittest.Fits(t, a, "id:monitor-panel", 356)
		})
	}
	for _, k := range panelKinds {
		show(string(k), "zh-Hans", full, k, false)
		show(string(k)+"-en", "en", full, k, false)
	}
	show("cpu-busy", "zh-Hans", busy, KindCPU, false)
	show("cpu-busy-dark", "zh-Hans", busy, KindCPU, true)
	for _, lang := range []string{"zh-Hant", "ja", "ko"} {
		show("cpu-"+lang, lang, full, KindCPU, false)
		show("memory-"+lang, lang, full, KindMemory, true)
		show("gpu-"+lang, lang, full, KindGPU, false)
	}
}
