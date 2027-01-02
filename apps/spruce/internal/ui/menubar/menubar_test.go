package menubar

import (
	"bytes"
	"image/png"
	"math"
	"slices"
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

func TestChartParts(t *testing.T) {
	l := lookOf(kit.DarkPalette)
	samples := []sysinfo.Vitals{
		{},
		{
			CPU:     &sysinfo.CPUStats{Percent: 80, UserPercent: 60, SystemPercent: 20, PerCore: []float64{70, 90}},
			Memory:  &sysinfo.MemoryStats{Total: 1000, Used: 700, App: 300, Wired: 200, Compressed: 200},
			Network: &sysinfo.NetworkIO{DownloadPerSec: 6000, UploadPerSec: 2048},
		},
	}
	check := func(name string, parts []part, want ...float64) {
		t.Helper()
		if len(parts) != len(want) {
			t.Fatalf("%s has %d parts", name, len(parts))
		}
		for i, b := range parts {
			if !math.IsNaN(b.values[0]) || math.Abs(b.values[1]-want[i]) > 1e-9 {
				t.Errorf("%s part %d is %v, want a gap and %v", name, i, b.values, want[i])
			}
		}
	}
	check("CPU", cpuParts(samples, l), .6, .2)
	check("memory", memoryParts(samples, l), .3, .2, .2)
	check("core", []part{{values: coreValues(samples, 1)}}, .9)
	// Each direction has its own scale, and a slow one does not fill it.
	check("network", []part{{values: flowValues(samples, KindNetwork, true)}, {values: flowValues(samples, KindNetwork, false)}}, 1, .5)
}

// The bars cover the whole history, and a sample that comes only adds to the last one or moves them along.
func TestPerBar(t *testing.T) {
	const n = 71
	var samples []sysinfo.Vitals
	p := part{}
	add := func(value float64) {
		samples = append(samples, sysinfo.Vitals{At: time.Unix(1_800_000_000+int64(2*len(samples)), 0)})
		p.values = append(p.values, value)
	}
	for i := range maxHistory {
		add(float64(i % 7))
	}
	before := perBar(samples, p, n, barsSpan)
	missing := 0
	for _, v := range before {
		if math.IsNaN(v) {
			missing++
		}
	}
	if missing > 0 {
		t.Errorf("%d of %d bars are empty with a full history", missing, n)
	}
	add(3)
	after := perBar(samples, p, n, barsSpan)
	if !slices.Equal(before[2:n-1], after[2:n-1]) && !slices.Equal(before[2:n-1], after[1:n-2]) {
		t.Error("a new sample changes the bars before it")
	}
	// A reading holds over the bars until the next, and a peak is not averaged away.
	start := time.UnixMilli((barsSpan / n).Milliseconds() * 500_000_000)
	samples = []sysinfo.Vitals{{At: start}, {At: start.Add(time.Second)}, {At: start.Add(time.Minute)}}
	p = part{values: []float64{.2, .8, .4}, peak: true}
	got := perBar(samples, p, n, barsSpan)
	if got[n-1] != .4 || got[n-2] != .8 {
		t.Errorf("the last bars are %v", got[n-3:])
	}
	if p.peak = false; perBar(samples, p, n, barsSpan)[n-2] != .5 {
		t.Errorf("the mean is %v", perBar(samples, p, n, barsSpan)[n-2])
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

// A process table per sample would hold megabytes for charts that never read it.
func TestHistoryKeepsOneProcessTable(t *testing.T) {
	var ring []sysinfo.Vitals
	for i := range 3 {
		ring = appendVitals(ring, sysinfo.Vitals{At: time.Unix(int64(i), 0), CPU: &sysinfo.CPUStats{}, Processes: &sysinfo.ProcessLists{}, Interfaces: []sysinfo.Interface{{}}})
	}
	for i, v := range ring {
		if last := i == 2; (v.Processes != nil) != last || (v.Interfaces != nil) != last || v.CPU == nil {
			t.Errorf("sample %d: %+v", i, v)
		}
	}
	// One taken without the processes leaves the last ones there.
	ring = appendVitals(ring, sysinfo.Vitals{At: time.Unix(3, 0), Skipped: sysinfo.WithProcesses})
	if ring[2].Processes == nil || ring[2].Interfaces != nil || ring[3].Processes != nil {
		t.Errorf("after a sample without processes: %+v", ring)
	}
	ring = appendVitals(ring, sysinfo.Vitals{At: time.Unix(4, 0), Processes: &sysinfo.ProcessLists{}})
	if ring[2].Processes != nil || ring[4].Processes == nil {
		t.Errorf("after the next with processes: %+v", ring)
	}
}

// A panel opened again shows the processes read a moment ago until the next are there, but none from long before.
func TestLeadersWhileTheNextAreRead(t *testing.T) {
	for _, c := range []struct {
		ago     time.Duration
		pending bool
	}{{10 * time.Second, false}, {3 * time.Minute, true}} {
		testlang.Start(t, func(cx *core.Scope) core.Node {
			now := time.Now()
			full := fullSample()
			full.At = now.Add(-c.ago)
			st := newState(cx)
			st.samples.Set(appendVitals([]sysinfo.Vitals{full}, sysinfo.Vitals{At: now, CPU: full.CPU, Skipped: sysinfo.Full}))
			for _, k := range []Kind{KindCPU, KindMemory} {
				if list, status, pending := leaders(cx, st, k); pending != c.pending || (len(list) == 0) != c.pending {
					t.Errorf("%s with processes %v old: %d rows, status %q, pending %v", k, c.ago, len(list), status, pending)
				}
			}
			return core.View{}
		})
	}
}

func TestHistoryAfterSleep(t *testing.T) {
	now := time.Now()
	ring := []sysinfo.Vitals{{At: now.Add(-2 * time.Hour)}, {At: now.Add(-historySpan)}, {At: now.Add(-2 * time.Second)}}
	got := appendVitals(ring, sysinfo.Vitals{At: now})
	if len(got) != 2 || !got[0].At.Equal(ring[2].At) || !got[1].At.Equal(now) {
		t.Fatal("expected only what the charts span")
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
	for _, kind := range panelKinds[1:] {
		text := renderTrayPresentation(locales.In("zh-Hans"), kind, enginesettings.TrayStyleText, samples)
		if text.title == "" || len(text.icon) != 0 || text.iconKey != "none" {
			t.Fatalf("%s text style: title=%q key=%q bytes=%d", kind, text.title, text.iconKey, len(text.icon))
		}
		lights := renderTrayPresentation(locales.In("zh-Hans"), kind, enginesettings.TrayStyleLights, samples)
		img, err := png.Decode(bytes.NewReader(lights.icon))
		if err != nil || lights.title != "" {
			t.Fatalf("%s lights: title=%q error=%v", kind, lights.title, err)
		}
		if b := img.Bounds(); b.Dx() != iconPx || b.Dy() != iconPx {
			t.Fatalf("%s lights are %v, want %d pixels square", kind, b, iconPx)
		}
	}
	if got := lightLevels(KindCPU, samples); got != [lightCols]int{4: 2} {
		t.Errorf("one sample of 42%% lights %v", got)
	}
}

// A sample without the counter is a gap in the chart, not a reading of zero.
func TestMetricValuesKeepGaps(t *testing.T) {
	samples := []sysinfo.Vitals{{CPU: &sysinfo.CPUStats{Percent: 40}}, {}, {CPU: &sysinfo.CPUStats{}}}
	values := metricValues(samples, KindCPU, maxHistory)
	if len(values) != 3 || values[0] != .4 || !math.IsNaN(values[1]) || values[2] != 0 {
		t.Errorf("series %v", values)
	}
	if got := metricValues(samples, KindCPU, 2); len(got) != 2 {
		t.Errorf("a span of two holds %v", got)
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
				monitorPanel(cx, st, KindCPU, Config{}, nil),
				monitorPanel(cx, st, KindMemory, Config{}, nil),
				monitorPanel(cx, st, KindNetwork, Config{}, nil),
				monitorPanel(cx, st, KindDisk, Config{}, nil),
			},
		}
	}, append([]nsgotest.Option{nsgotest.Size(360, 1800)}, opts...)...)
	for _, id := range []string{"id:popover-cpu-matrix", "id:popover-memory-matrix", "id:popover-network-matrix", "id:popover-disk-matrix"} {
		app.WaitFor(id, 5*time.Second)
	}
	return app
}

// A metric that the system does not give says so, and the rest of the panel stays.
func TestPanelWithoutReading(t *testing.T) {
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		st := newState(cx)
		st.info.Set(&sysinfo.SystemInfo{BootTime: time.Now().Add(-time.Hour)})
		st.samples.Set([]sysinfo.Vitals{{At: time.Now()}})
		return monitorPanel(cx, st, KindCPU, Config{}, nil)
	}, nsgotest.Size(360, 700))
	a.WaitFor("text:暂无可用的CPU数据", 5*time.Second)
	if a.Exists("text:已运行") || !a.Exists("id:panel-open") {
		t.Error("the panel shows the uptime in place of the reading, or has no way to the window")
	}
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
	if st.detail() != sysinfo.WithGPU|sysinfo.WithProcesses || primes != 1 {
		t.Fatal("no fresh baseline on reopen")
	}
	endNetwork()
	if st.detail() != sysinfo.WithGPU {
		t.Fatal("a pinned GPU indicator should ask for the GPU alone")
	}
	st.gpu.Store(false)
	st.heat.Store(true)
	if st.detail() != sysinfo.WithGPU|sysinfo.WithSensors {
		t.Fatal("a pinned temperature indicator lost its sensors")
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
	for _, c := range []struct {
		name string
		list []sysinfo.Vitals
		want bool
	}{
		{"a busy moment", cpu(20, 20, 20, 20, 100), false},
		{"ten busy seconds", cpu(20, 95, 100, 100, 91, 100), true},
		{"the first samples", cpu(100, 100), false},
		{"no reading", make([]sysinfo.Vitals, 6), false},
	} {
		if got := strained(c.list); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
