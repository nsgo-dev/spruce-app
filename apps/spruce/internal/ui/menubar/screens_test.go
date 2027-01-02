package menubar

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	_ "github.com/nsgo-dev/nsgo" // Link the native host for macOS window tests.
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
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
		spike := math.Pow(math.Abs(math.Sin(x*.21)*math.Cos(x*.083)), 9)
		sample.CPU.UserPercent = 7 + 3*math.Sin(x*1.7) + 3*math.Cos(x*2.9) + 62*spike
		sample.CPU.SystemPercent = 6 + 3*math.Cos(x*2.3) + 9*spike
		sample.CPU.Load = &sysinfo.LoadAverage{One: 2.1 + 2.4*math.Pow(math.Sin(x*.031), 8) + .2*math.Sin(x*.9), Five: 2 + .4*math.Sin(x*.035), Fifteen: 2.05 + .1*math.Sin(x*.03)}
		sample.CPU.Percent = sample.CPU.UserPercent + sample.CPU.SystemPercent
		sample.CPU.PerCore = make([]float64, 12)
		for j := range sample.CPU.PerCore {
			y := float64(j)
			sample.CPU.PerCore[j] = 9 + 5*math.Sin(x*1.3+y*2) + 70*math.Pow(math.Abs(math.Sin(x*(.06+y*.011)+y)), 12)
		}
		sample.Memory.App, sample.Memory.Wired, sample.Memory.Compressed = uint64(15e9+2e9*math.Sin(x*.06)), uint64(5e9+6e8*math.Sin(x*.31)), uint64(6e9+4e9*spike)
		sample.Memory.Available = sample.Memory.Total - sample.Memory.Used
		sample.Memory.Percent += 3 * math.Sin(x/4)
		pressure := 34 + 3*math.Sin(x/9)
		sample.Memory.Pressure, sample.Memory.PressurePercent = sysinfo.PressureNormal, &pressure
		sample.DiskIO.ReadPerSec *= .1 + 3*spike
		sample.DiskIO.WritePerSec *= .1 + 2*math.Pow(math.Abs(math.Cos(x*.13)), 9)
		sample.Network.DownloadPerSec *= .05 + 2*math.Pow(math.Abs(math.Sin(x*.17)), 14)
		sample.Network.UploadPerSec *= .05 + 2*math.Pow(math.Abs(math.Cos(x*.11)), 30)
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

// openMonitor shows the panel of k with a full history, and goes on with what it opened.
func openMonitor(t *testing.T, k Kind, cfg Config, opts ...nsgotest.Option) (*nsgotest.App, *core.Scope) {
	t.Helper()
	var scope *core.Scope
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		scope = cx
		st := newState(cx)
		info := healthfake.Info()
		st.info.Set(&info)
		st.samples.Set(panelSamples())
		return followAppearance(func(cx *core.Scope) core.Node { return monitorPanel(cx, st, k, cfg, nil) })(cx)
	}, append([]nsgotest.Option{nsgotest.Size(panelWidth, panelMaxHeight)}, opts...)...)
	a.WaitFor("id:monitor-panel", 5*time.Second)
	a.Settle()
	return a, scope
}

// Every section of the overview goes to its page, and so does each panel of a metric.
func TestPanelsOpenTheWindow(t *testing.T) {
	var opened Kind
	var settings bool
	var inspected int32
	cfg := Config{OpenProcess: func(p sysinfo.ProcessUsage) { inspected = p.PID }, Summary: func() string { return "可释放 27.5 GB" }, OpenKind: func(k Kind) { opened = k }, OpenSettings: func() { settings = true }}
	a, _ := openMonitor(t, KindDashboard, cfg)
	for _, k := range panelKinds[1:] {
		if a.Press("id:summary-" + string(k)); opened != k {
			t.Errorf("the section of %s opens %s", k, opened)
		}
	}
	if a.Press("id:panel-cleanup"); opened != KindOverview {
		t.Errorf("the cleanup opens %s", opened)
	}
	if a.Press("id:panel-list"); opened != KindProcesses {
		t.Errorf("the list opens %s", opened)
	}
	if a.Press("id:panel-settings"); !settings {
		t.Error("the settings stay closed")
	}
	a, _ = openMonitor(t, KindNetwork, cfg)
	if a.Press("id:panel-list"); opened != KindConnections {
		t.Errorf("the list of the network opens %s", opened)
	}
	if a.Press("id:panel-open"); opened != KindNetwork {
		t.Errorf("the panel of the network opens %s", opened)
	}
	a, _ = openMonitor(t, KindCPU, cfg)
	if a.Press("id:inspect-812"); inspected != 812 {
		t.Errorf("inspected %d", inspected)
	}
}

// Whichever icon opened the panel, its tabs lead to every other metric, and what that one needs is read in place of the last.
func TestPanelTabs(t *testing.T) {
	var st *state
	var opened Kind
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		st = newState(cx)
		info := healthfake.Info()
		st.info.Set(&info)
		st.samples.Set(panelSamples())
		return monitorPanel(cx, st, KindCPU, Config{OpenKind: func(k Kind) { opened = k }}, nil)
	}, nsgotest.Size(panelWidth, panelMaxHeight))
	a.WaitFor("id:tab-cpu", 5*time.Second)
	for _, k := range panelKinds {
		a.Press("id:tab-" + string(k))
		a.Settle()
		for _, other := range panelKinds {
			if got := a.Find("id:tab-" + string(other)).Props.Selected; got != (other == k) {
				t.Errorf("with %s on show the tab of %s is selected: %v", k, other, got)
			}
		}
		if a.Press("id:panel-open"); opened != k {
			t.Errorf("the panel of %s opens %s", k, opened)
		}
	}
	if st.panels.Load() != 0 || st.gpuPanels.Load() != 0 {
		t.Errorf("the battery asks for processes %d times and sensors %d times", st.panels.Load(), st.gpuPanels.Load())
	}
	a.Press("id:tab-memory")
	if a.Settle(); st.panels.Load() != 1 || !a.Exists("id:popover-memory-matrix") {
		t.Errorf("the memory shows %v and asks for the processes %d times", a.Exists("id:popover-memory-matrix"), st.panels.Load())
	}
}

// On a low display the sections scroll between the tabs and the foot.
func TestPanelOnALowDisplay(t *testing.T) {
	const room = 560
	display := core.DisplayInfo{ID: "low", Main: true, Scale: 2, Frame: core.Bounds{Size: core.Size{Width: 1024, Height: 600}}, VisibleFrame: core.Bounds{Origin: core.Point{Y: 40}, Size: core.Size{Width: 1024, Height: room}}}
	a, _ := openMonitor(t, KindDashboard, Config{}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-Hans", Displays: []core.DisplayInfo{display}, DisplayID: display.ID}))
	if h := a.Find("id:monitor-panel").Frame.Size.Height; h != room {
		t.Errorf("%v points high with room for %d", h, room)
	}
	sheet := a.Find("id:sheet")
	if sheet.Content.Height <= sheet.Frame.Size.Height {
		t.Errorf("%v of %v show without scrolling", sheet.Frame.Size.Height, sheet.Content.Height)
	}
	if h := a.Find("id:panel-open").Frame.Size.Height; h != 24 {
		t.Errorf("the foot is %v high", h)
	}
}

// An icon that takes longer than a sample to read still arrives.
func TestLeaderIconsOutliveSamples(t *testing.T) {
	var st *state
	read := make(chan struct{})
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		st = newState(cx)
		st.icon = func(ctx context.Context, _ string) string {
			<-read
			if ctx.Err() != nil {
				return ""
			}
			return "data:image/png;base64,iVBORw0KGgo="
		}
		list := panelSamples()
		for i := range list[len(list)-1].Processes.TopMemory {
			list[len(list)-1].Processes.TopMemory[i].Executable = "/Applications/App.app/Contents/MacOS/app"
		}
		st.samples.Set(list)
		return monitorPanel(cx, st, KindMemory, Config{}, nil)
	}, nsgotest.Size(panelWidth, panelMaxHeight))
	a.WaitFor("id:popover-process-rows", 5*time.Second)
	a.Post(func() { st.samples.Set(slices.Clone(st.samples.GetUntracked())) })
	a.Settle()
	close(read)
	var images func(*nsgotest.View) int
	images = func(v *nsgotest.View) (n int) {
		if v.Kind == nsgotest.KindImage {
			n++
		}
		for _, child := range v.Children {
			n += images(child)
		}
		return n
	}
	a.WaitUntil(5*time.Second, func() bool { return images(a.Find("id:popover-process-rows")) == leaderRows })
}

// The panel beside the one in the menu bar tells more about the section under the pointer, and goes with the pointer.
func TestFlyout(t *testing.T) {
	var owner *desktop.Window
	var st *state
	a := testlang.StartApp(t, func(cx *core.Scope) {
		st = newState(cx)
		info := healthfake.Info()
		st.info.Set(&info)
		st.samples.Set(panelSamples())
		owner = openPanel(cx, KindDashboard, st, Config{})
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-Hans"}))
	a.Post(func() {
		if err := owner.ShowAt(core.Bounds{Origin: core.Point{X: 900}, Size: core.Size{Width: 40, Height: 24}}, core.PlaceBottom); err != nil {
			t.Error(err)
		}
	})
	a.Settle()
	panel := a.Surface("id:monitor-panel")
	flyouts := func() (n int) {
		for _, s := range a.Surfaces() {
			if s.Config().NoActivate {
				n++
			}
		}
		return n
	}
	if flyouts() != 0 {
		t.Fatal("a flyout is there before the pointer")
	}
	panel.Hover("id:summary-memory")
	a.Advance(flyoutDelay)
	a.Settle()
	if flyouts() != 1 || st.panels.Load() != 1 {
		t.Fatalf("%d flyouts, %d of them ask for the processes", flyouts(), st.panels.Load())
	}
	beside := a.Surface("id:monitor-flyout")
	if !beside.Exists("id:popover-memory-matrix") {
		t.Error("the flyout does not tell about the memory")
	}
	requests := beside.Window()
	if last := requests[len(requests)-1]; last.Placement == 0 || last.AnchorBounds.Size.Width != panelWidth {
		t.Errorf("the flyout stands at %+v", last)
	}
	// On its way the pointer leaves both for a moment.
	panel.HoverOut()
	a.Advance(flyoutGrace / 2)
	beside.Hover("id:popover-memory-matrix")
	a.Advance(2 * flyoutGrace)
	if a.Settle(); st.panels.Load() != 1 {
		t.Error("the flyout went while the pointer was on it")
	}
	beside.HoverOut()
	a.Advance(flyoutGrace)
	if a.Settle(); st.panels.Load() != 0 {
		t.Error("the flyout stays without the pointer")
	}
	panel.Hover("id:summary-cpu")
	a.Advance(flyoutDelay)
	a.Post(owner.Hide)
	a.Settle()
	if flyouts() != 0 || st.gpuPanels.Load() != 0 {
		t.Errorf("%d flyouts stay after the panel, %d ask for the sensors", flyouts(), st.gpuPanels.Load())
	}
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
	// A machine at its limit, where the charts are almost full.
	busy := slices.Clone(samples)
	for i := range busy {
		cpu, memory := *busy[i].CPU, *busy[i].Memory
		cpu.Percent = 97 - 24*math.Pow(math.Abs(math.Sin(float64(i)*.37)), 7) + 3*math.Sin(float64(i)*1.9)
		memory.Percent = 74 + 2*math.Sin(float64(i)*.3)
		cpu.UserPercent, cpu.SystemPercent = cpu.Percent*.7, cpu.Percent*.3
		memory.App, memory.Wired, memory.Compressed = memory.Total*45/100, memory.Total*14/100, memory.Total*15/100
		busy[i].CPU, busy[i].Memory = &cpu, &memory
	}
	a.Post(func() { state.samples.Set(busy) })
	a.Settle()
	a.Screenshot("status-busy-light")
	a.Post(func() { scope.SetAppearance(core.AppearanceDark) })
	a.Settle()
	a.Screenshot("status-busy-dark")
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
		last.Battery.Percent = 100
		st.samples.Set([]sysinfo.Vitals{last})
		var rows []core.Node
		for _, font := range []core.Points{-1, 0, 1} {
			for _, space := range []core.Points{-4, 0} {
				layout := statusLayout{font: font, space: space}
				for _, style := range drawnStyles {
					row := horizontal(8)
					for _, k := range panelKinds[1:] {
						row.Children = append(row.Children, layout.indicator(cx, k, st, style))
					}
					rows = append(rows, row)
				}
			}
		}
		return core.View{Style: core.Style{Gap: 8}, Children: rows}
	}, nsgotest.Size(760, 760))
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
			}, nsgotest.Size(panelWidth, panelMaxHeight))
			a.WaitFor("label:正在采集进程…", 5*time.Second)
			a.Settle()
			height := a.Find("id:monitor-panel").Frame.Size.Height
			footer := a.Find("id:panel-open").Frame.Origin.Y
			a.Post(func() { st.samples.Set(ready) })
			a.WaitFor("text:Terminal", 5*time.Second)
			if k == KindCPU && !a.Exists("text:APPLE M4 MAX") {
				t.Error("the graphics keep the name they had before they were read")
			}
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

// Every panel in every language, and a processor that has been full since the app started.
func TestPanelScreens(t *testing.T) {
	full := panelSamples()
	busy := panelSamples()[maxHistory-12:]
	for i := range busy {
		cpu := *busy[i].CPU
		cpu.Percent, cpu.UserPercent, cpu.SystemPercent = 100, 61, 39
		cpu.PerCore = slices.Repeat([]float64{100}, 12)
		busy[i].CPU, busy[i].Processes, busy[i].Sensors, busy[i].Skipped = &cpu, nil, nil, sysinfo.WithProcesses|sysinfo.WithSensors
	}
	show := func(name, lang string, list []sysinfo.Vitals, k Kind) {
		t.Run(name, func(t *testing.T) {
			a := testlang.Start(t, func(cx *core.Scope) core.Node {
				// An app started before this one in the same process may have left its own.
				cx.SetAppearance(core.AppearanceLight)
				st := newState(cx)
				info := healthfake.Info()
				st.info.Set(&info)
				st.samples.Set(list)
				return core.Dynamic(func(cx *core.Scope) core.Node {
					p := kit.PaletteOf(cx)
					round := func(n core.Node) core.Node {
						return core.View{Style: core.Style{CornerRadius: 9, Overflow: core.Hidden, BorderWidth: 1, BorderColor: p.BorderCard, FlexShrink: core.NoShrink}, Children: []core.Node{n}}
					}
					nodes := []core.Node{round(monitorPanel(cx, st, k, Config{Summary: func() string { return "可释放 27.5 GB" }}, nil))}
					if k == KindCPU {
						b := newBoard(cx, st, nil)
						nodes = append([]core.Node{round(core.View{TestID: "cores", Style: core.Style{Width: core.Pt(flyoutWidth), Background: b.l.sheet}, Children: []core.Node{core.Func(b.cores)}})}, nodes...)
					}
					root := horizontal(0, nodes...)
					root.Style.Background, root.Style.AlignItems, root.Style.JustifyContent, root.Style.Padding, root.Style.FlexGrow = p.SurfaceSidebar, core.AlignStart, core.JustifyCenter, core.All(12), 1
					return root
				})
			}, nsgotest.Size(600, 860), nsgotest.Locale(lang))
			a.WaitFor("id:monitor-panel", 5*time.Second)
			a.Settle()
			a.Screenshot("panel-" + name)
			if h := a.Find("id:monitor-panel").Frame.Size.Height; h >= panelMaxHeight {
				t.Errorf("%v points high, so its foot may be cut", h)
			}
			kittest.Fits(t, a, "id:monitor-panel", 600)
			if k == KindCPU {
				kittest.Fits(t, a, "id:cores", 600)
			}
		})
	}
	for _, k := range panelKinds {
		show(string(k), "zh-Hans", full, k)
		show(string(k)+"-en", "en", full, k)
		for _, lang := range []string{"zh-Hant", "ja", "ko"} {
			show(string(k)+"-"+lang, lang, full, k)
		}
	}
	show("cpu-busy", "zh-Hans", busy, KindCPU)
	// A system that tells the state of the memory without a figure.
	state := panelSamples()
	for i := range state {
		memory := *state[i].Memory
		memory.Pressure, memory.PressurePercent = sysinfo.PressureWarning, nil
		state[i].Memory = &memory
	}
	show("memory-state-en", "en", state, KindMemory)
}
