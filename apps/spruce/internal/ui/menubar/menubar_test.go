package menubar

import (
	"bytes"
	"image/png"
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/menubar/locales"
	"spruce/apps/spruce/internal/ui/testlang"
)

func TestCompactRate(t *testing.T) {
	cases := []struct {
		bps  float64
		want string
	}{
		{-5, "0B"},
		{0, "0B"},
		{512, "512B"},
		{999_999, "1.0M"},
		{999_800_000, "1.0G"},
		{1500, "1.5K"},
		{250_000, "250K"},
		{3_600_000, "3.6M"},
		{150_000_000, "150M"},
		{1_250_000_000, "1.2G"},
	}
	for _, tc := range cases {
		if got := compactRate(tc.bps); got != tc.want {
			t.Errorf("compactRate(%v) = %q, want %q", tc.bps, got, tc.want)
		}
	}
}

func TestFormatUptime(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	if got := formatUptime(locales.In("zh-Hans"), time.Time{}, now); got != "—" {
		t.Errorf("zero boot = %q", got)
	}
	if got := formatUptime(locales.In("zh-Hans"), now.Add(time.Minute), now); got != "—" {
		t.Errorf("future boot = %q", got)
	}
	if got := formatUptime(locales.In("zh-Hans"), now.Add(-20*time.Second), now); got != "1 分钟" {
		t.Errorf("20s = %q", got)
	}
	if got := formatUptime(locales.In("zh-Hans"), now.Add(-3*time.Hour-25*time.Minute), now); got != "3小时 25分钟" {
		t.Errorf("3h25m = %q", got)
	}
	if got := formatUptime(locales.In("zh-Hans"), now.Add(-34*time.Hour), now); got != "1天 10小时" {
		t.Errorf("34h = %q", got)
	}
}

func TestCoreGroupAverages(t *testing.T) {
	eff, perf, ok := coreGroupAverages([]float64{80, 100, 40, 60, 80, 100}, 2, 4)
	if !ok || math.Abs(eff-90) > 1e-9 || math.Abs(perf-70) > 1e-9 {
		t.Fatalf("got eff=%v perf=%v ok=%v", eff, perf, ok)
	}
	if _, _, ok := coreGroupAverages([]float64{50, 50}, 0, 2); ok {
		t.Error("expected ok=false when effCount=0")
	}
	if _, _, ok := coreGroupAverages([]float64{50}, 2, 2); ok {
		t.Error("expected ok=false when perCore is shorter than eff+perf")
	}
}

func TestMatrixSeriesBuilders(t *testing.T) {
	c := colorsFor(kit.LightPalette)
	samples := []sysinfo.Vitals{
		{
			CPU:     &sysinfo.CPUStats{Percent: 80, UserPercent: 60, SystemPercent: 20},
			Memory:  &sysinfo.MemoryStats{Total: 1000, Used: 700, App: 300, Wired: 200, Compressed: 200},
			Network: &sysinfo.NetworkIO{DownloadPerSec: 6000, UploadPerSec: 2000},
			DiskIO:  &sysinfo.DiskIO{ReadPerSec: 8000, WritePerSec: 2000},
		},
	}

	cpuS := cpuMatrixSeries(samples, c)
	if len(cpuS) != 2 || math.Abs(cpuS[0].Values[0]-0.2) > 1e-9 || math.Abs(cpuS[1].Values[0]-0.6) > 1e-9 {
		t.Fatalf("cpuMatrixSeries = %+v", cpuS)
	}

	memS := memoryMatrixSeries(samples, c)
	if len(memS) != 3 || math.Abs(memS[0].Values[0]-0.2) > 1e-9 || math.Abs(memS[1].Values[0]-0.2) > 1e-9 || math.Abs(memS[2].Values[0]-0.3) > 1e-9 {
		t.Fatalf("memoryMatrixSeries = %+v", memS)
	}

	netS := networkMatrixSeries(samples, c)
	if len(netS) != 2 || math.Abs(netS[0].Values[0]-0.25) > 1e-9 || math.Abs(netS[1].Values[0]-0.75) > 1e-9 {
		t.Fatalf("networkMatrixSeries = %+v", netS)
	}

	diskS := diskMatrixSeries(samples, c)
	if len(diskS) != 2 || math.Abs(diskS[0].Values[0]-0.2) > 1e-9 || math.Abs(diskS[1].Values[0]-0.8) > 1e-9 {
		t.Fatalf("diskMatrixSeries = %+v", diskS)
	}
}

func TestAppendVitalsCapsHistory(t *testing.T) {
	var ring []sysinfo.Vitals
	for i := range maxHistory + 10 {
		ring = appendVitals(ring, sysinfo.Vitals{At: time.Unix(int64(i), 0)})
	}
	if len(ring) != maxHistory {
		t.Fatalf("len = %d, want %d", len(ring), maxHistory)
	}
	if ring[0].At.Unix() != 10 || ring[len(ring)-1].At.Unix() != maxHistory+9 {
		t.Fatalf("bounds = [%d, %d]", ring[0].At.Unix(), ring[len(ring)-1].At.Unix())
	}
}

func TestHistoryAfterSleep(t *testing.T) {
	now := time.Now()
	ring := []sysinfo.Vitals{{At: now.Add(-2 * time.Hour)}, {At: now.Add(-time.Minute)}, {At: now.Add(-2 * time.Second)}}
	got := appendVitals(ring, sysinfo.Vitals{At: now})
	if len(got) != 2 || !got[0].At.Equal(ring[2].At) || !got[1].At.Equal(now) {
		t.Fatal("expected only the last minute")
	}
}

func TestIndicatorMenu(t *testing.T) {
	var opened, hidden, settings, quit bool
	items := indicatorMenu(
		locales.In("zh-Hans"),
		func() { opened = true },
		func() { hidden = true },
		func() { settings = true },
		func() { quit = true },
	)
	for _, it := range items {
		if it.OnSelect != nil {
			it.OnSelect()
		}
	}
	if !opened || !hidden || !settings || !quit {
		t.Fatalf("callbacks not wired: opened=%v hidden=%v settings=%v quit=%v", opened, hidden, settings, quit)
	}
}

func TestRenderTrayPresentation(t *testing.T) {
	samples := []sysinfo.Vitals{
		{
			CPU:     &sysinfo.CPUStats{Percent: 42},
			Memory:  &sysinfo.MemoryStats{Total: 32 << 30, Used: 20 << 30, Percent: 62.5},
			Network: &sysinfo.NetworkIO{DownloadPerSec: 3_600_000, UploadPerSec: 50_000},
			Disk:    &sysinfo.DiskUsage{Total: 1000 << 30, Used: 750 << 30, Free: 250 << 30},
			DiskIO:  &sysinfo.DiskIO{ReadPerSec: 12_000_000, WritePerSec: 3_000_000},
		},
	}
	for _, kind := range []Kind{KindCPU, KindMemory, KindNetwork, KindDisk, KindTemperature, KindGPU, KindBattery} {
		p := renderTrayPresentation(locales.In("zh-Hans"), kind, enginesettings.TrayStyleIconText, samples)
		if p.title == "" || p.iconKey == "" || len(p.icon) == 0 {
			t.Fatalf("%s icon-text returned incomplete presentation: title=%q key=%q bytes=%d", kind, p.title, p.iconKey, len(p.icon))
		}
		img, err := png.Decode(bytes.NewReader(p.icon))
		if err != nil {
			t.Fatalf("%s icon-text invalid PNG: %v", kind, err)
		}
		if b := img.Bounds(); b.Dx() != iconPx || b.Dy() != iconPx {
			t.Fatalf("%s icon-text PNG size = %v, want %dx%d", kind, b, iconPx, iconPx)
		}

		pIcon := renderTrayPresentation(locales.In("zh-Hans"), kind, enginesettings.TrayStyleIcon, samples)
		if pIcon.title != "" || len(pIcon.icon) == 0 {
			t.Fatalf("%s icon style: title=%q bytes=%d", kind, pIcon.title, len(pIcon.icon))
		}

		pText := renderTrayPresentation(locales.In("zh-Hans"), kind, enginesettings.TrayStyleText, samples)
		if pText.title == "" || len(pText.icon) != 0 || pText.iconKey != "none" {
			t.Fatalf("%s text style: title=%q key=%q bytes=%d", kind, pText.title, pText.iconKey, len(pText.icon))
		}

		lights := renderTrayPresentation(locales.In("zh-Hans"), kind, enginesettings.TrayStyleLights, samples)
		if _, err := png.Decode(bytes.NewReader(lights.icon)); err != nil || !lights.colored || lights.title != "" {
			t.Fatalf("%s lights: colored=%t title=%q error=%v", kind, lights.colored, lights.title, err)
		}
		pChart := renderTrayPresentation(locales.In("zh-Hans"), kind, enginesettings.TrayStyleChart, samples)
		if pChart.title != "" || len(pChart.icon) == 0 {
			t.Fatalf("%s chart style: title=%q bytes=%d", kind, pChart.title, len(pChart.icon))
		}
		cImg, err := png.Decode(bytes.NewReader(pChart.icon))
		if err != nil {
			t.Fatalf("%s chart invalid PNG: %v", kind, err)
		}
		if b := cImg.Bounds(); b.Dx() != chartWidthPx || b.Dy() != iconPx {
			t.Fatalf("%s chart PNG size = %v, want %dx%d", kind, b, chartWidthPx, iconPx)
		}
	}
}

// fullSample is a sample with a figure for everything the panels show.
func fullSample() sysinfo.Vitals {
	cpuPct := 42.5
	memRSS := uint64(512 << 20)
	return sysinfo.Vitals{
		At: time.Now(),
		CPU: &sysinfo.CPUStats{
			Percent:       64,
			UserPercent:   48,
			SystemPercent: 16,
			PerCore:       []float64{80, 90, 50, 60},
			Load:          &sysinfo.LoadAverage{One: 2.1, Five: 1.8, Fifteen: 1.5},
		},
		Memory: &sysinfo.MemoryStats{
			Total:      32 << 30,
			Used:       20 << 30,
			Available:  12 << 30,
			App:        9 << 30,
			Wired:      4 << 30,
			Compressed: 7 << 30,
			Cached:     5 << 30,
			Percent:    62.5,
			Pressure:   sysinfo.PressureNormal,
			Swap:       &sysinfo.SwapStats{Total: 2 << 30, Used: 0},
		},
		Disk:    &sysinfo.DiskUsage{Total: 1000 << 30, Used: 750 << 30, Free: 250 << 30},
		DiskIO:  &sysinfo.DiskIO{ReadPerSec: 38 << 20, WritePerSec: 12 << 20},
		Network: &sysinfo.NetworkIO{DownloadPerSec: 4 << 20, UploadPerSec: 500 << 10},
		Processes: &sysinfo.ProcessLists{
			TopCPU:    []sysinfo.ProcessUsage{{PID: 1, Name: "Spruce", CPUPercent: &cpuPct}},
			TopMemory: []sysinfo.ProcessUsage{{PID: 1, Name: "Spruce", Memory: &memRSS}},
		},
	}
}

// startPanels shows the panels under each other.
func startPanels(t *testing.T, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	app := testlang.Start(t, func(cx *core.Scope) core.Node {
		st := newState(cx)
		st.samples.Set([]sysinfo.Vitals{fullSample()})
		st.info.Set(&sysinfo.SystemInfo{
			EfficiencyCores:  2,
			PerformanceCores: 2,
			BootTime:         time.Now().Add(-26*time.Hour - 30*time.Minute),
		})
		return core.View{
			TestID: "panels",
			Style:  core.Style{Width: core.Pt(360), Gap: 8},
			Children: []core.Node{
				detailPanel(cx, st, KindCPU, nil),
				detailPanel(cx, st, KindMemory, nil),
				detailPanel(cx, st, KindNetwork, nil),
				detailPanel(cx, st, KindDisk, nil),
			},
		}
	}, append([]nsgotest.Option{nsgotest.Size(360, 1800)}, opts...)...)
	for _, id := range []string{"id:popover-cpu-matrix", "id:popover-memory-matrix", "id:popover-network-matrix", "id:popover-disk-matrix"} {
		app.WaitFor(id, 5*time.Second)
	}
	return app
}

func TestPanelsBuild(t *testing.T) { startPanels(t) }

// A panel lives as long as its indicator, so it takes the palette again when the system's contrast or appearance changes.
func TestPanelsFollowTheContrast(t *testing.T) {
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}
	builds, contrast := 0, false
	a := testlang.Start(t, followAppearance(func(cx *core.Scope) core.Node {
		builds++
		contrast = kit.PaletteOf(cx).HighContrast
		return core.Text{Content: "panel"}
	}), nsgotest.Environment(env))
	if builds != 1 || contrast {
		t.Fatalf("built %d times, high contrast %v", builds, contrast)
	}
	env.IncreaseContrast = true
	a.SetEnvironment(env)
	a.Settle()
	if builds != 2 || !contrast {
		t.Errorf("built %d times, high contrast %v after the setting changed", builds, contrast)
	}
}

func TestPopoverDemand(t *testing.T) {
	primes := 0
	st := &state{prime: func() { primes++ }}
	for _, k := range []Kind{KindDashboard, KindGPU, KindTemperature, KindBattery} {
		primes = 0
		end := st.request(k)
		want, asked := sysinfo.WithGPU|sysinfo.WithSensors, 1
		if k == KindBattery {
			want, asked = sysinfo.Indicators, 0
		}
		if st.detail() != want || primes != asked {
			t.Fatalf("unnecessary sampling for %s", k)
		}
		end()
	}
	primes = 0
	endMem := st.request(KindMemory)
	if st.detail() != sysinfo.WithProcesses {
		t.Fatal("memory should only request processes")
	}
	endCPU := st.request(KindCPU)
	if st.detail() != sysinfo.Full || primes != 2 {
		t.Fatal("CPU should ask for the GPU and share the processes")
	}
	endCPU()
	endMem()
	if st.detail() != sysinfo.Indicators {
		t.Fatal("sampling continued after close")
	}
	st.gpu.Store(true)
	primes = 0
	endNetwork := st.request(KindNetwork)
	if st.detail() != sysinfo.Full || primes != 1 {
		t.Fatal("no fresh baseline on reopen")
	}
	endNetwork()
	if st.detail() != sysinfo.WithGPU|sysinfo.WithSensors {
		t.Fatal("pinned indicator lost its GPU feed")
	}
}

func TestBusiestApps(t *testing.T) {
	disk := func(pid int32, name string, rate float64) sysinfo.ProcessUsage {
		return sysinfo.ProcessUsage{PID: pid, Name: name, Disk: &sysinfo.DiskIO{ReadPerSec: rate}}
	}
	all := []sysinfo.ProcessUsage{disk(1, "Mail", 300), disk(2, "Browser", 200), disk(3, "Browser", 250), disk(4, "Idle", 0), disk(5, "Tick", .2)}
	list := busiestApps(all, func(p sysinfo.ProcessUsage) float64 { return p.Disk.ReadPerSec })
	if len(list) != 2 || list[0].proc.PID != 3 || list[0].usage != 450 || list[1].proc.PID != 1 {
		t.Fatalf("%+v", list)
	}
}

func TestStrainedReadings(t *testing.T) {
	cpu := func(loads ...float64) (list []sysinfo.Vitals) {
		for _, n := range loads {
			list = append(list, sysinfo.Vitals{CPU: &sysinfo.CPUStats{Percent: n}})
		}
		return list
	}
	low := []sysinfo.Vitals{{Battery: &sysinfo.BatteryStats{Present: true, State: sysinfo.BatteryDischarging, Percent: 8}}}
	for _, c := range []struct {
		name string
		kind Kind
		list []sysinfo.Vitals
		want bool
	}{
		{"a busy moment", KindCPU, cpu(20, 20, 20, 20, 100), false},
		{"ten busy seconds", KindCPU, cpu(20, 95, 100, 100, 91, 100), true},
		{"the first samples", KindCPU, cpu(100, 100), false},
		{"nearly empty", KindBattery, low, true},
		{"no reading", KindBattery, nil, false},
		{"full memory", KindMemory, []sysinfo.Vitals{{Memory: &sysinfo.MemoryStats{Percent: 99}}}, false},
	} {
		if got := strained(c.kind, c.list); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
