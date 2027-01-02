package main

import (
	"context"
	"embed"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit/kittest"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health"
	"spruce/apps/spruce/internal/ui/pages/health/healthfake"
	"spruce/apps/spruce/internal/ui/shell"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

// interFonts are the app's bundled fonts, which nsgo.Fonts registers in main and a test must register itself.
//
//go:embed resources/fonts/*.ttf
var interFonts embed.FS

// healthScreensApp is screensApp with the app's fonts registered first, so the target's screenshots draw Inter at every weight as the app does: without them a text of Latin letters only falls back to the system font at the regular weight.
func healthScreensApp(t *testing.T, fakes *storefake.Services, d shell.Deps, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	d.Stores = fakes.Deps()
	a := testlang.StartApp(t, func(cx *core.Scope) {
		files, err := interFonts.ReadDir("resources/fonts")
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			data, err := interFonts.ReadFile("resources/fonts/" + f.Name())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := cx.RegisterFont(data); err != nil {
				t.Fatal(err)
			}
		}
		shell.App(d)(cx)
	}, append([]nsgotest.Option{nsgotest.Size(1280, 820)}, opts...)...)
	a.WaitFor("id:sidebar", 10*time.Second)
	a.Press("id:nav-health")
	return a
}

// screenSamples are two minutes of a busy machine, one sample every two seconds, with sampling stopped for 20 seconds in the middle so the charts show a break. The last sample is at end.
func screenSamples(end time.Time) []sysinfo.Vitals {
	var out []sysinfo.Vitals
	for i := range 60 {
		if i >= 25 && i < 35 {
			continue
		}
		f := float64(i)
		v := healthfake.Sample(end.Add(-time.Duration(59-i) * 2 * time.Second))
		v.Counts = &sysinfo.Counts{Processes: 612, Threads: 3184}
		v.DiskTotals = &sysinfo.DiskCount{Read: 412e9, Written: 268e9}
		v.Battery.LoadWatts = new(24 + 6*math.Sin(f/4))
		cpu := 38 + 18*math.Sin(f/5) + 6*math.Sin(f*1.7)
		perCore := make([]float64, 12)
		for c := range perCore {
			perCore[c] = min(100, max(0, cpu+22*math.Sin(f/3+float64(c))))
		}
		v.CPU.Percent, v.CPU.PerCore = cpu, perCore
		v.CPU.UserPercent, v.CPU.SystemPercent = cpu*.72, cpu*.28
		v.GPU = &sysinfo.GPUStats{Model: "Apple M4 Pro", UtilizationPercent: 20 + 12*math.Sin(f/5), MemoryInUse: 1400000000}
		v.Processes.All = busyMac(v.At, 60).Processes.All
		v.Memory.Total = 36 << 30
		v.Memory.Percent = 70 + 3*math.Sin(f/9)
		v.Memory.Used = uint64(v.Memory.Percent / 100 * float64(v.Memory.Total))
		v.Memory.Available = v.Memory.Total - v.Memory.Used
		v.DiskIO.ReadPerSec = 2.5e6 + 2e6*math.Sin(f/4)
		v.DiskIO.WritePerSec = 1.2e6 + 1e6*math.Cos(f/3)
		v.Network.DownloadPerSec = 900e3 + 700e3*math.Sin(f/6)
		v.Network.UploadPerSec = 150e3 + 120e3*math.Cos(f/5)
		out = append(out, v)
	}
	return out
}

// samplePoints is the hour of chart figures before screenSamples.
func samplePoints(end time.Time) []sysinfo.Point {
	var out []sysinfo.Point
	for at := end.Add(-sysinfo.PointSpan); at.Before(end.Add(-2 * time.Minute)); at = at.Add(2 * time.Second) {
		f := at.Sub(end).Seconds() / 60
		cpu := 32 + 14*math.Sin(f/4) + 7*math.Sin(f*1.3) + 3*math.Sin(f*5)
		out = append(out, sysinfo.Point{At: at.Round(0),
			HasCPU: true, CPUPercent: cpu, CPUUser: cpu * .72, CPUSystem: cpu * .28, HasCPUHeat: true, CPUCelsius: 48 + cpu*.3,
			HasMemory: true, MemoryPercent: 68 + 4*math.Sin(f/11) + math.Sin(f/2),
			HasGPU: true, GPUPercent: 18 + 9*math.Sin(f/5) + 5*math.Sin(f*1.9),
			HasDiskIO: true, DiskReadPerSec: 1.8e6 + 1.2e6*math.Sin(f/3) + 5e5*math.Sin(f*2.3), DiskWritePerSec: 9e5 + 6e5*math.Cos(f/4),
			HasNetwork: true, DownloadPerSec: 7e5 + 5e5*math.Sin(f/6) + 1.5e5*math.Sin(f*1.7), UploadPerSec: 1.4e5 + 9e4*math.Cos(f/5),
			HasBattery: true, BatteryPercent: 87 + f*.5,
			HasMachineWatts: true, MachineWatts: 24 + 5*math.Sin(f/4) + 2*math.Sin(f*1.6)})
	}
	return out
}

// waitSamples waits until the page drew the samples, moving the clock so the batched samples come through.
func waitSamples(a *nsgotest.App, selector string) {
	a.WaitUntil(10*time.Second, func() bool {
		if a.Exists(selector) {
			return true
		}
		a.Advance(50 * time.Millisecond)
		return false
	})
}

// TestScreensHealth shows the 健康监测 page reading, with two minutes of samples, scrolled to its processes, and on a machine without a battery, for comparison with the design.
func TestScreensHealth(t *testing.T) {
	info := healthfake.Info()
	// The reference screenshot's machine.
	info.CPUModel = "Apple M4 Pro"
	svc := &healthfake.Service{SystemInfo: info}
	fakes := storefake.New(t.TempDir())
	fakes.Settings.Health.CPUThreshold, fakes.Settings.Health.SustainMinutes, fakes.Settings.Health.Enabled = 40, 10, true
	a := healthScreensApp(t, fakes, shell.Deps{Health: health.Deps{Sysinfo: svc}})
	a.WaitFor("id:card-cpu", 10*time.Second)
	a.WaitUntil(10*time.Second, func() bool { _, open := svc.Watches(); return open })
	a.Screenshot("health-reading")

	end := time.Date(2026, 11, 14, 9, 2, 0, 0, time.UTC)
	samples := screenSamples(end)
	svc.Send(samples...)
	last := samples[len(samples)-1]
	waitSamples(a, `id:card-cpu >> text:"`+health.FormatPercent(last.CPU.Percent)+`"`)
	a.Screenshot("health-idle")

	a.Resize(960, 680)
	a.Settle()
	a.Screenshot("health-small")
	a.Resize(1280, 820)
	a.Settle()

	noBattery := healthfake.Sample(end.Add(2 * time.Second))
	noBattery.CPU.Percent = 12
	noBattery.Battery = &sysinfo.BatteryStats{Present: false, State: sysinfo.BatteryUnknown}
	svc.Send(noBattery)
	waitSamples(a, `id:card-cpu >> text:"12%"`)
	a.WaitForGone("id:card-battery", 10*time.Second)
	a.Screenshot("health-no-battery")
}

// TestScreensHealthAtTheLimit shows the overview and the CPU's page of a machine whose CPU and disk are at their limits while the system finds its memory fine.
func TestScreensHealthAtTheLimit(t *testing.T) {
	for name, dark := range map[string]bool{"light": false, "dark": true} {
		t.Run(name, func(t *testing.T) {
			svc := &healthfake.Service{SystemInfo: healthfake.Info()}
			a := healthScreensApp(t, storefake.New(t.TempDir()), shell.Deps{Health: health.Deps{Sysinfo: svc}}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: dark}))
			a.WaitUntil(10*time.Second, func() bool { _, open := svc.Watches(); return open })
			samples := screenSamples(time.Date(2026, 11, 14, 9, 2, 0, 0, time.UTC))
			for i := range samples {
				v := &samples[i]
				v.CPU.Percent = min(100, 98+3*math.Sin(float64(i)*.9))
				v.CPU.UserPercent, v.CPU.SystemPercent = v.CPU.Percent*.72, v.CPU.Percent*.28
				v.Memory.Pressure, v.Memory.Percent = sysinfo.PressureNormal, 79+math.Sin(float64(i)/3)
				v.Disk.Used = v.Disk.Total / 100 * 96
				v.Disk.Free = v.Disk.Total - v.Disk.Used
			}
			samples[len(samples)-1].CPU.Percent = 100
			svc.Send(samples...)
			waitSamples(a, `id:card-cpu >> text:"100%"`)
			a.Screenshot("health-limit-" + name)
			a.Press("id:detail-cpu")
			a.WaitFor("id:cpu-page", 10*time.Second)
			a.WaitUntil(10*time.Second, func() bool { return svc.Send(samples...) })
			waitSamples(a, `id:cpu-page >> text:"100%"`)
			a.Screenshot("cpu-limit-" + name)
		})
	}
}

func TestScreensProcessInspector(t *testing.T) {
	svc := &healthfake.Service{SystemInfo: healthfake.Info()}
	a := healthScreensApp(t, storefake.New(t.TempDir()), shell.Deps{Health: health.Deps{Sysinfo: svc}})
	a.WaitUntil(10*time.Second, func() bool { _, open := svc.Watches(); return open })
	a.Press("id:nav-processes")
	a.WaitFor("id:processes-page", 10*time.Second)
	a.WaitUntil(10*time.Second, func() bool { n, open := svc.Watches(); return n == 2 && open })
	samples := screenSamples(time.Now())
	first := samples[len(samples)-1].Processes.All[0]
	row := fmt.Sprintf("id:process-table-row-%d-%d", first.PID, first.Created)
	svc.Send(samples...)
	waitSamples(a, "id:process-table-row-app-"+first.Name)
	a.Screenshot("health-grouped")
	a.Press("id:process-separate")
	a.WaitFor(row, 10*time.Second)
	a.Press(row)
	a.WaitFor("id:process-inspector", 10*time.Second)
	a.Screenshot("health-inspector")
}

// TestHardwarePagesFitLongerTexts opens every page of the hardware and the processes in the smallest window with texts as long as the pseudo locale makes them, and checks that none leaves the view it is in.
func TestHardwarePagesFitLongerTexts(t *testing.T) {
	for _, r := range []nav.Route{nav.Health, nav.Processes, nav.CPU, nav.Memory, nav.GPU, nav.Disk, nav.Network, nav.Connections, nav.Energy, nav.About} {
		t.Run(string(r), func(t *testing.T) {
			svc := &healthfake.Service{SystemInfo: healthfake.Info()}
			fakes := storefake.New(t.TempDir())
			fakes.Settings.Health.CPUThreshold, fakes.Settings.Health.SustainMinutes, fakes.Settings.Health.Enabled = 40, 10, true
			a := testlang.StartApp(t, shell.App(shell.Deps{Health: health.Deps{Sysinfo: svc}, Stores: fakes.Deps()}), nsgotest.Size(960, 680), nsgotest.Locale("en-XA"))
			a.WaitFor("id:nav-"+string(r), 10*time.Second)
			a.Press("id:nav-" + string(r))
			a.WaitFor("id:"+string(r)+"-page", 10*time.Second)
			a.WaitUntil(10*time.Second, func() bool { _, open := svc.Watches(); return open })
			samples := screenSamples(time.Now())
			last := &samples[len(samples)-1]
			last.Battery.State = sysinfo.BatteryNotCharging
			last.Memory.App, last.Memory.Wired, last.Memory.Compressed, last.Memory.Cached = 10e9, 2e9, 3e9, 4e9
			last.Interfaces = []sysinfo.Interface{{Name: "en0", NetCount: sysinfo.NetCount{Received: 123456789, Sent: 23456789}, Rate: last.Network}}
			svc.Send(samples...)
			for range 20 {
				a.Advance(50 * time.Millisecond)
			}
			if r == nav.Processes {
				row := "id:process-table-row-app-" + last.Processes.All[0].Name
				a.WaitFor(row, 10*time.Second)
				a.Press(row)
				a.WaitFor("id:process-inspector", 10*time.Second)
			}
			texts := 0
			for _, v := range a.Query("id:" + string(r) + "-page >> text:/./") {
				if v.Text == "" {
					continue
				}
				texts++
				f := v.WindowFrame()
				for p := v.Parent; p != nil; p = p.Parent {
					// The table lays its rows out in a view without a size.
					if b := p.WindowFrame(); b.Size.Width > 0 && (f.Origin.X < b.Origin.X-0.5 || f.Origin.X+f.Size.Width > b.Origin.X+b.Size.Width+0.5) {
						t.Errorf("%q at %v leaves its view at %v", v.Text, f, b)
						break
					}
				}
			}
			if texts < 3 {
				t.Errorf("the page shows %d texts", texts)
			}
		})
	}
}

func windowTop(v *nsgotest.View) core.Points {
	y := v.Frame.Origin.Y
	for p := v.Parent; p != nil; p = p.Parent {
		y += p.Frame.Origin.Y - p.Offset.Y
	}
	return y
}

// The hardware pages share the sidebar but lay out independent charts and tables.
func TestScreensHardware(t *testing.T) {
	info := healthfake.Info()
	info.CPUModel = "Apple M4 Pro"
	svc := &healthfake.Service{SystemInfo: info, Kept: samplePoints(time.Now())}
	a := healthScreensApp(t, storefake.New(t.TempDir()), shell.Deps{Health: health.Deps{Sysinfo: svc, Runner: new(sampleConnections), Volumes: sampleVolumes}})
	a.WaitUntil(10*time.Second, func() bool { _, open := svc.Watches(); return open })
	a.Resize(960, 680)
	a.Settle()
	last := a.Find("id:nav-connections")
	if windowTop(last)+last.Frame.Size.Height > windowTop(a.Find("id:nav-history")) {
		t.Fatal("last hardware page hidden behind sidebar footer")
	}
	for i, page := range []string{"cpu", "memory", "gpu", "disk", "network", "energy"} {
		a.Press("id:nav-" + page)
		a.WaitFor("id:"+page+"-page", 10*time.Second)
		a.WaitUntil(10*time.Second, func() bool { n, open := svc.Watches(); return open && n == i+2 })
		samples := screenSamples(time.Now())
		last := &samples[len(samples)-1]
		for i := range samples {
			samples[i].Sensors = []sysinfo.Sensor{{Name: "CPU", Celsius: 48 + samples[i].CPU.Percent*.3}, {Name: "GPU", Celsius: 46.8}, {Name: "NAND CH0 temp", Celsius: 38.2}, {Name: "PMU tdev1", Celsius: 44.1}, {Name: "gas gauge battery", Celsius: 31.2}}
		}
		last.Battery.SystemWatts = new(34.2)
		last.Battery.PowerWatts = new(17.1)
		last.Battery.FullChargeMAh, last.Battery.DesignMAh, last.Battery.Celsius, last.Battery.AdapterWatts = new(5512), new(6249), new(31.2), new(96.)
		last.Memory.PressurePercent, last.Memory.PageInsPerSec, last.Memory.PageOutsPerSec = new(38.), new(1240.), new(0.)
		last.GPU.Cores = 20
		last.GPU.MemoryAllocated = 2200000000
		last.GPU.RendererPercent, last.GPU.TilerPercent = 25, 13
		last.GPU.Engines = []sysinfo.EngineUsage{{Name: msg.New("maintenance.gpuRenderer", nil), Percent: 25}, {Name: msg.New("maintenance.gpuTiler", nil), Percent: 13}}
		last.Memory.App, last.Memory.Wired, last.Memory.Compressed, last.Memory.Cached = 17e9, 5e9, 35e8, 42e8
		last.Interfaces = []sysinfo.Interface{
			{Name: "en0", NetCount: sysinfo.NetCount{Received: 67e8, Sent: 23e8}, Rate: last.Network},
			{Name: "utun1", NetCount: sysinfo.NetCount{Received: 791e6, Sent: 18e6}, Rate: &sysinfo.NetworkIO{DownloadPerSec: 41e3, UploadPerSec: 80}},
			{Name: "en5", NetCount: sysinfo.NetCount{Received: 48e6, Sent: 12e6}, Rate: &sysinfo.NetworkIO{}},
			{Name: "awdl0", NetCount: sysinfo.NetCount{Received: 1e6, Sent: 3e6}, Rate: &sysinfo.NetworkIO{}},
			{Name: "bridge0", Rate: &sysinfo.NetworkIO{}},
			{Name: "en1", Rate: &sysinfo.NetworkIO{}},
		}
		svc.Send(samples...)
		a.Advance(350 * time.Millisecond)
		if page == "network" {
			// The traffic takes two reads.
			for range 12 {
				a.Advance(500 * time.Millisecond)
				a.Settle()
			}
		}
		a.Settle()
		if v := a.Find("id:" + page + "-page-chart"); v == nil || v.Frame.Size.Width < 260 || v.Frame.Size.Height < 100 {
			t.Fatalf("%s needs a legible history chart", page)
		}
		a.Screenshot("hardware-" + page)
		if page == "cpu" {
			a.Press("id:range-60")
			a.Settle()
			a.Hover("id:cpu-page-chart-surface")
			a.Settle()
			a.Screenshot("hardware-inspect")
			a.HoverOut()
			a.Press("id:range-3600")
			a.Settle()
		}
		a.Resize(1280, 820)
		a.Settle()
		a.Screenshot("hardware-wide-" + page)
		a.Resize(960, 680)
		a.Settle()
	}
}

func sampleVolumes(context.Context) []sysinfo.Volume {
	return []sysinfo.Volume{
		{Mount: "/", Type: "apfs", DiskUsage: sysinfo.DiskUsage{Total: 494e9, Used: 249e9, Free: 245e9}},
		{Mount: "/Volumes/Archive", Type: "exfat", DiskUsage: sysinfo.DiskUsage{Total: 2e12, Used: 1.7e12, Free: 3e11}},
	}
}

type sampleConnections struct{ nettop }

func (s *sampleConnections) Run(ctx context.Context, cmd execx.Command) (execx.Output, error) {
	if strings.HasSuffix(cmd.Name, "pmset") {
		return execx.Output{Stdout: []byte("   pid 803(Music): [0x1] 00:12:41 PreventUserIdleSystemSleep named: \"a\"\n   pid 802(TV): [0x3] 00:02:10 PreventUserIdleDisplaySleep named: \"b\"\n")}, nil
	}
	return s.nettop.Run(ctx, cmd)
}

func TestScreensHardwareDark(t *testing.T) {
	svc := &healthfake.Service{SystemInfo: sysinfo.SystemInfo{CPUModel: "Intel Xeon W", LogicalCores: 24, PhysicalCores: 12}}
	a := healthScreensApp(t, storefake.New(t.TempDir()), shell.Deps{Health: health.Deps{Sysinfo: svc, Runner: new(sampleConnections), Volumes: sampleVolumes}})
	a.Press("id:nav-settings")
	a.WaitFor("id:appearance-dark", 10*time.Second)
	a.Press("id:appearance-dark")
	a.Advance(300 * time.Millisecond)
	a.Resize(960, 680)
	for _, page := range []string{"cpu", "memory", "gpu", "disk", "network", "energy", "connections"} {
		n, _ := svc.Watches()
		a.Press("id:nav-" + page)
		a.WaitFor("id:"+page+"-page", 10*time.Second)
		a.WaitUntil(10*time.Second, func() bool { m, ok := svc.Watches(); return m > n && ok })
		samples := screenSamples(time.Now())
		last := &samples[len(samples)-1]
		last.CPU.PerCore = append(last.CPU.PerCore, last.CPU.PerCore...)
		for i := range samples {
			samples[i].Sensors = []sysinfo.Sensor{{Name: "CPU", Celsius: 58 + 5*math.Sin(float64(i)/4)}}
			samples[i].Battery = nil
			samples[i].GPU.Model = "AMD Radeon · Navi 21"
			samples[i].GPU.SharedMemory = 403058688
			samples[i].GPU.Device = &sysinfo.GPUDevice{FreeVRAM: new(uint64(9323315200)), CoreMHz: new(330.), MemoryMHz: new(1988.), FanRPM: new(0.), Power: new(38 + 12*math.Sin(float64(i)/3)), Temperature: new(52 + 4*math.Sin(float64(i)/8))}

		}
		svc.Send(samples...)
		a.Advance(350 * time.Millisecond)
		a.Settle()
		if page == "gpu" && (!a.Exists("id:gpu-temperature") || !a.Exists("id:gpu-power")) {
			t.Fatal("discrete GPU plots missing")
		}
		if page == "cpu" {
			last := a.Find("id:core-23")
			if last == nil || windowTop(last)+last.Frame.Size.Height > windowTop(a.Find("id:cpu-page-top")) || windowTop(a.Find("id:cpu-page-top")) >= 600 {
				t.Fatal("24 CPU threads must fit above the process list")
			}
		}
		if page == "energy" && !a.Exists("id:energy-page-chart") {
			t.Fatal("desktop thermal history missing")
		}
		a.Screenshot("hardware-dark-" + page)
	}
}

func TestScreensHardwareConnections(t *testing.T) {
	svc := &healthfake.Service{SystemInfo: healthfake.Info()}
	a := healthScreensApp(t, storefake.New(t.TempDir()), shell.Deps{Health: health.Deps{Sysinfo: svc, Runner: new(sampleConnections), Volumes: sampleVolumes}})
	a.Press("id:nav-connections")
	a.WaitFor("id:connection-search", 10*time.Second)
	a.Resize(960, 680)
	a.Advance(350 * time.Millisecond)
	a.Settle()
	a.Screenshot("hardware-connections")
	a.Resize(1280, 820)
	a.Settle()
	a.Screenshot("hardware-wide-connections")
}

// TestScreensAboutThisMac shows 关于本机 in both appearances and in the smallest window.
func TestScreensAboutThisMac(t *testing.T) {
	info := healthfake.Info()
	info.CPUModel, info.ModelName, info.KernelVersion, info.Architecture = "Apple M4 Pro", "MacBook Pro", "25.1.0", "arm64"
	info.TotalMemory = 36 << 30
	svc := &healthfake.Service{SystemInfo: info}
	displays := []core.DisplayInfo{
		{ID: "builtin", Main: true, Scale: 2, RefreshRate: 120, HDRSupported: true, Frame: core.Bounds{Size: core.Size{Width: 1728, Height: 1117}}},
		{ID: "studio", Scale: 2, RefreshRate: 60, Frame: core.Bounds{Origin: core.Point{X: 1728}, Size: core.Size{Width: 2560, Height: 1440}}},
	}
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-Hans", Displays: displays, DisplayID: "builtin"}
	a := healthScreensApp(t, storefake.New(t.TempDir()), shell.Deps{Health: health.Deps{Sysinfo: svc, Runner: new(sampleConnections), Volumes: sampleVolumes}}, nsgotest.Environment(env))
	n, _ := svc.Watches()
	a.Press("id:nav-about")
	a.WaitFor("id:about-page", 10*time.Second)
	a.WaitUntil(10*time.Second, func() bool { m, ok := svc.Watches(); return m > n && ok })
	samples := screenSamples(time.Now())
	// The CPU at its limit and a full disk in red, the memory under pressure in amber, the rest as usual.
	for i := range samples[len(samples)-3:] {
		v := &samples[len(samples)-3+i]
		v.CPU.Percent, v.GPU.Cores = 98, 20
		v.Disk.Used, v.Disk.Free = 474e9, 20e9
		v.Battery.FullChargeMAh, v.Battery.DesignMAh, v.Battery.AdapterWatts = new(5574), new(6249), new(94.0)
	}
	svc.Send(samples...)
	waitSamples(a, `id:about-parts >> text:"20 核"`)
	a.Screenshot("about-light")
	a.Resize(960, 680)
	a.Settle()
	a.Screenshot("about-small")
	a.Resize(1280, 820)
	// Another look makes the page anew, and its watch starts again.
	look := func(name, cores string) {
		n, _ := svc.Watches()
		a.SetEnvironment(env)
		a.WaitUntil(10*time.Second, func() bool {
			a.Advance(50 * time.Millisecond)
			m, ok := svc.Watches()
			return m > n && ok
		})
		svc.Send(samples...)
		waitSamples(a, `id:about-parts >> text:"`+cores+`"`)
		a.Advance(300 * time.Millisecond)
		a.Settle()
		a.Screenshot(name)
	}
	env.Dark = true
	look("about-dark", "20 核")
	a.Resize(960, 680)
	env.Dark, env.Locale = false, "en"
	look("about-english", "20 cores")
	kittest.Fits(t, a, "id:about-page", 960)
}
