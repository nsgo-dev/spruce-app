package main

import (
	"embed"
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/sysinfo"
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
func healthScreensApp(t *testing.T, fakes *storefake.Services, d shell.Deps) *nsgotest.App {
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
	}, nsgotest.Size(1280, 820))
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
		cpu := 38 + 18*math.Sin(f/5) + 6*math.Sin(f*1.7)
		perCore := make([]float64, 12)
		for c := range perCore {
			perCore[c] = min(100, max(0, cpu+22*math.Sin(f/3+float64(c))))
		}
		v.CPU.Percent, v.CPU.PerCore = cpu, perCore
		v.GPU = &sysinfo.GPUStats{Model: "Apple M4 Pro", UtilizationPercent: 20 + 12*math.Sin(f/5), MemoryInUse: 1400000000}
		v.Processes.All = []sysinfo.ProcessUsage{
			{PID: 812, Created: end.Add(-time.Hour).UnixMilli(), Name: "Xcode", Command: "Xcode", Executable: "/Applications/Xcode.app/Contents/MacOS/Xcode", CPUPercent: &cpu, Memory: v.Processes.TopCPU[0].Memory},
			{PID: 90, Created: end.Add(-10 * time.Minute).UnixMilli(), Name: "Safari", Command: "Safari", Executable: "/Applications/Safari.app/Contents/MacOS/Safari", CPUPercent: v.Processes.TopCPU[1].CPUPercent, Memory: v.Processes.TopCPU[1].Memory},
			{PID: 815, Parent: 812, Created: end.Add(-5 * time.Minute).UnixMilli(), Name: "Xcode", Command: "SourceKitService", CPUPercent: v.Processes.TopCPU[1].CPUPercent, Memory: v.Processes.TopMemory[1].Memory},
		}
		v.Memory.Percent = 70 + 3*math.Sin(f/9)
		v.Memory.Used = uint64(v.Memory.Percent / 100 * float64(v.Memory.Total))
		v.DiskIO.ReadPerSec = 2.5e6 + 2e6*math.Sin(f/4)
		v.DiskIO.WritePerSec = 1.2e6 + 1e6*math.Cos(f/3)
		v.Network.DownloadPerSec = 900e3 + 700e3*math.Sin(f/6)
		v.Network.UploadPerSec = 150e3 + 120e3*math.Cos(f/5)
		out = append(out, v)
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

	a.Scroll("id:health-page", 1000)
	a.Screenshot("health-processes")
	a.Scroll("id:health-page", -1000)

	noBattery := healthfake.Sample(end.Add(2 * time.Second))
	noBattery.CPU.Percent = 12
	noBattery.Battery = &sysinfo.BatteryStats{Present: false, State: sysinfo.BatteryUnknown}
	svc.Send(noBattery)
	waitSamples(a, `id:card-cpu >> text:"12%"`)
	a.WaitForGone("id:card-battery", 10*time.Second)
	a.Screenshot("health-no-battery")
}

func TestScreensProcessInspector(t *testing.T) {
	svc := &healthfake.Service{SystemInfo: healthfake.Info()}
	a := healthScreensApp(t, storefake.New(t.TempDir()), shell.Deps{Health: health.Deps{Sysinfo: svc}})
	a.WaitUntil(10*time.Second, func() bool { _, open := svc.Watches(); return open })
	a.Press("id:nav-processes")
	a.WaitFor("id:processes-page", 10*time.Second)
	a.WaitUntil(10*time.Second, func() bool { n, open := svc.Watches(); return n == 2 && open })
	svc.Send(screenSamples(time.Now())...)
	waitSamples(a, "id:process-812")
	a.Press("id:process-812")
	a.WaitFor("id:process-inspector", 10*time.Second)
	a.Screenshot("health-inspector")
}

// TestHardwarePagesFitLongerTexts opens every page of the hardware and the processes in the smallest window with texts as long as the pseudo locale makes them, and checks that none leaves the view it is in.
func TestHardwarePagesFitLongerTexts(t *testing.T) {
	for _, r := range []nav.Route{nav.Health, nav.Processes, nav.CPU, nav.Memory, nav.GPU, nav.Disk, nav.Network, nav.Connections, nav.Energy} {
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
				a.WaitFor("id:process-812", 10*time.Second)
				a.Press("id:process-812")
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
					if b := p.WindowFrame(); f.Origin.X < b.Origin.X-0.5 || f.Origin.X+f.Size.Width > b.Origin.X+b.Size.Width+0.5 {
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
