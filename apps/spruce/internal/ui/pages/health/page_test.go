//go:build darwin || windows

package health_test

import (
	"errors"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	enginehealth "spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health"
	"spruce/apps/spruce/internal/ui/pages/health/healthfake"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

const wait = 5 * time.Second

var t0 = time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)

type page struct {
	*nsgotest.App
	t     *testing.T
	svc   *healthfake.Service
	fakes *storefake.Services
	nav   *nav.Navigator
	shown *core.Signal[bool]
}

func newService() *healthfake.Service { return &healthfake.Service{SystemInfo: healthfake.Info()} }

func newFakes(t *testing.T) *storefake.Services {
	f := storefake.New(t.TempDir())
	f.Settings.Health.CPUThreshold, f.Settings.Health.SustainMinutes, f.Settings.Health.Enabled = 40, 10, true
	return f
}

// start mounts the page as the shell does, under a switch the test turns off to take the page away.
func start(t *testing.T, svc *healthfake.Service, fakes *storefake.Services, opts ...nsgotest.Option) *page {
	t.Helper()
	p := &page{t: t, svc: svc, fakes: fakes}
	p.App = testlang.Start(t, func(cx *core.Scope) core.Node {
		storefake.Provide(cx, fakes.Deps())
		p.nav = nav.NewNavigator(cx, nav.Health)
		nav.Key.Provide(cx, p.nav)
		health.DepsKey.Provide(cx, health.Deps{Sysinfo: svc})
		p.shown = core.NewSignal(cx, true)
		return core.Show{When: p.shown.Get, Then: health.Page}
	}, append([]nsgotest.Option{nsgotest.Size(1052, 820)}, opts...)...)
	p.WaitFor("id:card-cpu", wait)
	return p
}

// waitTicking settles until cond holds, moving the manual clock so batched samples (async.Batch) come through.
func (p *page) waitTicking(cond func() bool) {
	p.WaitUntil(wait, func() bool {
		if cond() {
			return true
		}
		p.Advance(50 * time.Millisecond)
		return false
	})
}

// send delivers samples through the page's watch and waits until the newest shows (its CPU figure is unique to it).
func (p *page) send(samples ...sysinfo.Vitals) {
	p.WaitUntil(wait, func() bool { _, open := p.svc.Watches(); return open })
	if !p.svc.Send(samples...) {
		p.t.Fatal("the page does not watch")
	}
	last := samples[len(samples)-1]
	if last.CPU == nil {
		p.waitTicking(func() bool { return p.Exists(`id:card-cpu >> text:"无法读取"`) })
		return
	}
	p.waitTicking(func() bool { return p.Exists(`id:card-cpu >> text:"` + health.FormatPercent(last.CPU.Percent) + `"`) })
}

// has fails the test unless scope shows text as a whole text.
func (p *page) has(scope, text string) {
	p.t.Helper()
	if !p.Exists("id:" + scope + ` >> text:"` + text + `"`) {
		p.t.Errorf("%s does not show %q", scope, text)
	}
}

// strokes returns the points of each line chart's stroked line, in drawing order.
func (p *page) strokes(id string) []int {
	var out []int
	n := 0
	for _, op := range p.Find("id:" + id).Ops {
		switch op.Kind {
		case core.DrawBeginPath:
			n = 0
		case core.DrawMoveTo, core.DrawLineTo:
			n++
		case core.DrawStroke:
			out = append(out, n)
		}
	}
	return out
}

func sample(sec int, edit func(*sysinfo.Vitals)) sysinfo.Vitals {
	v := healthfake.Sample(t0.Add(time.Duration(sec) * time.Second))
	if edit != nil {
		edit(&v)
	}
	return v
}

// waiting checks that a ranking says to assistive technology why its rows are still grey.
func (p *page) waiting(id, status string) {
	p.t.Helper()
	if !p.Exists("id:" + id + " >> label:\"" + status + "\"") {
		p.t.Errorf("%s does not say %q", id, status)
	}
}

func TestReadingUntilTheFirstSample(t *testing.T) {
	svc := newService()
	p := start(t, svc, newFakes(t))
	p.Find(`role:header "健康监测"`)
	p.has("page-header", "正在读取…")
	p.has("card-cpu", "正在读取…")
	p.has("card-network", "正在读取…")
	p.waiting("top-cpu", "正在采集进程…")
	p.has("card-battery", "正在读取…")
	p.WaitUntil(wait, func() bool { n, open := svc.Watches(); return n == 1 && open })
}

func TestShowsEveryCardFromASample(t *testing.T) {
	p := start(t, newService(), newFakes(t))
	p.send(sample(0, nil))

	p.has("card-cpu", "23%")
	p.has("card-cpu", "2.31 / 1.98 / 1.75")

	p.has("card-memory", "68%")
	// Every system counts the memory in 1024s.
	p.has("card-memory", health.FormatMemory(24.5e9)+" / "+health.FormatMemory(36e9))
	p.has("card-memory", "偏高")

	p.has("card-disk", health.FormatBytes(245e9))
	p.has("card-disk", "可用，共 "+health.FormatBytes(494e9))
	p.has("card-disk", health.FormatRate(1.2e6))
	p.has("card-disk", health.FormatRate(300e3))
	if got := p.Find("id:meter-disk").Props.Label; got != "系统磁盘已用" {
		t.Errorf("the disk's bar is %q", got)
	}

	p.has("card-network", health.FormatRate(2.62e6))
	p.has("card-network", health.FormatRate(2.5e6))
	p.has("card-network", health.FormatRate(120e3))

	p.has("card-battery", "87%")
	p.has("card-battery", "充满还需 38 分钟")
	p.has("card-battery", "89%")
	p.has("page-header", "更新于 "+t0.Local().Format("15:04:05"))
}

// A figure at its limit has the color that its tile in the sidebar has, on its card and on its page.
func TestTheCardsColorAFigureAtItsLimit(t *testing.T) {
	p := start(t, newService(), newFakes(t))
	busy := func(sec int) sysinfo.Vitals {
		return sample(sec, func(v *sysinfo.Vitals) { v.CPU.Percent, v.Memory.Pressure = 100, sysinfo.PressureNormal })
	}
	color := func(scope, text string) core.Color {
		t.Helper()
		return p.Find("id:" + scope + ` >> text:"` + text + `"`).TextStyle.Color
	}
	p.send(busy(0), busy(2))
	calm := color("card-cpu", "100%")
	if got := color("card-memory", "68%"); got != calm {
		t.Errorf("two busy samples color the CPU %v beside %v", calm, got)
	}
	p.send(busy(4))
	p.waitTicking(func() bool { return color("card-cpu", "100%") != calm })
	if got := color("card-memory", "68%"); got != calm {
		t.Errorf("memory without pressure is %v", got)
	}
	p.send(sample(6, nil))
	p.waitTicking(func() bool { return color("card-cpu", "23%") == calm })
}

// The temperature takes the last line of the CPU's card where it is known, and the load of the last minute goes up.
func TestTheCPUCardPutsTheTemperatureFirst(t *testing.T) {
	p := start(t, newService(), newFakes(t))
	p.send(sample(0, func(v *sysinfo.Vitals) { v.Sensors = []sysinfo.Sensor{{Name: "CPU", Celsius: 51.6}} }))
	p.has("card-cpu", "温度")
	p.has("card-cpu", "52 °C")
	p.has("card-cpu", "负载 2.31")
}

// Every card is as high as the others in every state, and those of a row begin and end together.
func TestTheCardsStandInRows(t *testing.T) {
	p := start(t, newService(), newFakes(t))
	at := func(id string) core.Bounds { return p.Find("id:" + id).WindowFrame() }
	reading := at("card-cpu").Size.Height
	p.send(sample(0, nil))
	first := at("card-cpu")
	if first.Size.Height != reading {
		t.Errorf("the card grew from %v to %v with its figures", reading, first.Size.Height)
	}
	for _, row := range [][]string{{"card-cpu", "card-memory", "card-gpu"}, {"card-disk", "card-network", "card-battery"}} {
		for _, id := range row {
			if f := at(id); f.Origin.Y != at(row[0]).Origin.Y || f.Size != first.Size {
				t.Errorf("%s at %v beside %v", id, f, at(row[0]))
			}
		}
	}
}

func TestShowsTheCardsInEnglish(t *testing.T) {
	p := start(t, newService(), newFakes(t), nsgotest.Locale("en"))
	p.has("card-cpu", "Reading…")
	p.send(sample(0, nil))
	p.has("card-cpu", "Load · 1 / 5 / 15 min")
	p.has("card-memory", "Elevated")
	p.has("card-disk", "available of "+health.FormatBytes(494e9))
	p.has("card-battery", "38 min until full")
	// The settings load on their own.
	p.WaitFor("id:alert-settings >> text:High CPU alerts: when one process uses more than 40% CPU for 10 minutes", wait)
	p.has("top-cpu", "Highest CPU use")
	p.has("top-cpu", "% of one core")
	p.Find("id:top-memory-launchd-helper >> text:launchd-helper")
}

func TestDrawsTheHistoryThenEveryNewSample(t *testing.T) {
	p := start(t, newService(), newFakes(t))
	low := func(v *sysinfo.Vitals) { v.CPU.Percent = 11 }
	p.send(sample(0, low), sample(2, low), sample(4, nil))
	for _, id := range []string{"chart-cpu", "chart-memory"} {
		if got := p.strokes(id); !slices.Equal(got, []int{3}) {
			t.Errorf("%s strokes %v", id, got)
		}
	}
	p.send(sample(6, func(v *sysinfo.Vitals) { v.CPU.Percent = 40 }))
	// The network draws two series.
	for id, want := range map[string][]int{"chart-cpu": {4}, "chart-memory": {4}, "chart-network": {4, 4}} {
		if got := p.strokes(id); !slices.Equal(got, want) {
			t.Errorf("%s strokes %v, want %v", id, got, want)
		}
	}
	// The history the sampler sends again when the page watches again is not drawn twice.
	p.svc.Send(sample(2, nil), sample(4, nil))
	p.Advance(time.Second)
	if got := p.strokes("chart-cpu"); !slices.Equal(got, []int{4}) {
		t.Errorf("resent history drawn: %v", got)
	}
}

func TestBreaksTheLineAcrossAGap(t *testing.T) {
	p := start(t, newService(), newFakes(t))
	p.send(sample(0, nil), sample(2, nil), sample(60, nil), sample(62, func(v *sysinfo.Vitals) { v.CPU.Percent = 50 }))
	if got := p.strokes("chart-cpu"); !slices.Equal(got, []int{2, 2}) {
		t.Errorf("strokes %v", got)
	}
}

func TestShowsUnreadableMetricsAndKeepsTheOthers(t *testing.T) {
	p := start(t, newService(), newFakes(t))
	p.send(sample(0, func(v *sysinfo.Vitals) { v.CPU.Percent, v.Battery, v.BatteryPending = 12, nil, true }))
	p.has("card-battery", "正在读取…")
	p.send(sample(1, func(v *sysinfo.Vitals) { v.Network, v.Disk, v.Battery, v.Processes = nil, nil, nil, nil }))
	p.has("card-network", "无法读取")
	p.has("card-disk", "无法读取")
	// The battery could not be read: its card says so rather than disappearing.
	p.has("card-battery", "无法读取")
	p.has("card-cpu", "23%")
	p.has("top-cpu", "无法读取")
}

// A computer without a battery has its power in that place, else its temperature, and five cards that fill the rows where it tells neither.
func TestTheSixthCardWithoutABattery(t *testing.T) {
	p := start(t, newService(), newFakes(t))
	none := func(edit func(*sysinfo.Vitals)) func(*sysinfo.Vitals) {
		return func(v *sysinfo.Vitals) {
			v.Battery = &sysinfo.BatteryStats{Present: false, State: sysinfo.BatteryUnknown}
			edit(v)
		}
	}
	watts := 71.8
	p.send(sample(0, none(func(v *sysinfo.Vitals) { v.Battery.SystemWatts = &watts })))
	p.WaitForGone("id:card-battery", wait)
	p.has("card-energy", "71.8 W")

	p.send(sample(2, none(func(v *sysinfo.Vitals) {
		v.CPU.Percent = 12
		v.Sensors = []sysinfo.Sensor{{Name: "CPU", Celsius: 48}}
	})))
	p.has("card-energy", "48 °C")

	p = start(t, newService(), newFakes(t))
	p.send(sample(0, none(func(*sysinfo.Vitals) {})))
	p.WaitForGone("id:card-battery", wait)
	if p.Exists("id:card-energy") {
		t.Error("a card shows a power nobody knows")
	}
	right := func(id string) core.Points {
		f := p.Find("id:" + id).WindowFrame()
		return f.Origin.X + f.Size.Width
	}
	if a, b := right("card-gpu"), right("card-network"); a-b > 0.5 || b-a > 0.5 {
		t.Errorf("the rows of five cards end at %v and %v", a, b)
	}
}

func TestStopsWatchingWhenThePageGoes(t *testing.T) {
	svc := newService()
	p := start(t, svc, newFakes(t))
	p.WaitUntil(wait, func() bool { _, open := svc.Watches(); return open })
	p.Post(func() { p.shown.Set(false) })
	p.WaitForGone("id:card-cpu", wait)
	p.WaitUntil(wait, func() bool { _, open := svc.Watches(); return !open })
}

func TestOffersARetryWhenWatchingFails(t *testing.T) {
	svc := newService()
	svc.Fail = 1
	p := start(t, svc, newFakes(t))
	p.WaitFor("id:watch-error", wait)
	p.Find("id:watch-error >> text:无法读取系统状态")
	p.Press("id:watch-retry")
	p.WaitForGone("id:watch-error", wait)
	p.WaitUntil(wait, func() bool { n, open := svc.Watches(); return n == 2 && open })
	p.send(sample(0, nil))
	p.has("card-cpu", "23%")
}

func TestRanksTheAppsAndOpensOne(t *testing.T) {
	p := start(t, newService(), newFakes(t))
	percent, bytes := 30., uint64(2e9)
	p.send(sample(0, func(v *sysinfo.Vitals) {
		// A second process of Safari's, which count together.
		v.Processes.All = append(v.Processes.All, sysinfo.ProcessUsage{PID: 91, Name: "Safari", Command: "Safari Helper", CPUPercent: &percent, Memory: &bytes})
	}))
	p.has("top-cpu-Xcode", "148%")
	p.has("top-cpu-Safari", "34%")
	p.has("top-memory-Safari", health.FormatMemory(3e9))
	p.has("top-memory-launchd-helper", health.FormatMemory(2e9))
	if p.Exists("id:top-cpu-launchd-helper") {
		t.Error("an app whose CPU use is unknown has a rank")
	}
	if a, b := p.Find("id:top-cpu-Xcode").WindowFrame().Origin.Y, p.Find("id:top-cpu-Safari").WindowFrame().Origin.Y; a >= b {
		t.Error("the busiest app is not first")
	}
	if got := p.Find("id:top-cpu-Safari").Props.Label; got != "Safari：34%" {
		t.Errorf("the row is called %q", got)
	}
	p.Press("id:top-memory-Safari")
	p.WaitUntil(wait, func() bool { return p.nav.Current() == nav.Processes })
	if r := p.nav.TakeProcess(); r == nil || r.App != "Safari" || r.Sort != "memory" {
		t.Errorf("asked 进程 for %+v", r)
	}
}

func TestOverviewHasNoQuitControls(t *testing.T) {
	p := start(t, newService(), newFakes(t))
	p.send(sample(0, nil))
	if p.Exists("role:button /结束|退出|强制/") {
		t.Error("the page offers to end a process")
	}
	p.Press("id:all-processes")
	p.WaitUntil(wait, func() bool { return p.nav.Current() == nav.Processes })
}

func TestProcessesOpensTheSystemMonitor(t *testing.T) {
	name := map[string]string{"darwin": "活动监视器", "windows": "任务管理器"}[runtime.GOOS]
	p := openHardware(t, nav.Processes, newService(), health.Deps{})
	p.Press(`role:button "在` + name + `中打开"`)
	p.WaitUntil(wait, func() bool { m, _ := p.fakes.Counts(); return m == 1 })
	if p.Exists("id:open-monitor-error") {
		t.Error("an error shows after the monitor opened")
	}
	p.fakes.MonitorErr = errors.New("boom")
	p.Press("id:open-monitor")
	if got := p.WaitFor("id:open-monitor-error", wait).Text; got != "无法打开"+name {
		t.Errorf("error %q", got)
	}
}

func TestShowsTheSustainedCPUAlert(t *testing.T) {
	fakes := newFakes(t)
	fakes.Alerts = []enginehealth.Alert{{PID: 812, Name: "Xcode", CPUPercent: 148, Since: t0, Duration: 12 * time.Minute, Threshold: 40}}
	p := start(t, newService(), fakes)
	p.WaitFor("id:alert-banner", wait)
	p.Find("id:alert-banner >> text:Xcode 已经持续占用 148% CPU 有 12 分钟")
	p.Press("id:alert-open-monitor")
	p.WaitUntil(wait, func() bool { return p.nav.Current() == nav.Processes })
	if r := p.nav.TakeProcess(); r == nil || r.Process.PID != 812 || r.Process.Name != "Xcode" {
		t.Errorf("asked 进程 for %+v", r)
	}
	fakes.Alert(nil)
	p.WaitForGone("id:alert-banner", wait)
}

func TestStatesTheAlertSettingsAndLinksToSettings(t *testing.T) {
	p := start(t, newService(), newFakes(t))
	p.WaitFor("id:alert-settings >> text:高 CPU 提醒：单个进程持续 10 分钟占用超过 40% CPU 时提醒", wait)
	p.Press(`role:link "调整阈值"`)
	p.WaitUntil(wait, func() bool { return p.nav.Current() == nav.Settings })
	if got := p.nav.TakeSettingsTab(); got != nav.SettingsHealth {
		t.Errorf("设置 opens on %q", got)
	}
}

func TestSaysWhenTheAlertIsOff(t *testing.T) {
	fakes := newFakes(t)
	fakes.Settings.Health.Enabled = false
	p := start(t, newService(), fakes)
	p.WaitFor("id:alert-settings >> text:高 CPU 提醒已关闭", wait)
	p.Press(`role:link "去设置开启"`)
	p.WaitUntil(wait, func() bool { return p.nav.Current() == nav.Settings })
	if got := p.nav.TakeSettingsTab(); got != nav.SettingsHealth {
		t.Errorf("设置 opens on %q", got)
	}
}

func TestProcessRanksWaitForDemand(t *testing.T) {
	p := start(t, newService(), newFakes(t))
	p.send(sample(0, func(v *sysinfo.Vitals) {
		v.Skipped = sysinfo.WithProcesses
		v.Processes = nil
		v.CPU.Percent = 11
	}))
	for _, id := range []string{"top-cpu", "top-memory"} {
		p.waiting(id, "正在采集进程…")
	}
	p.send(sample(1, func(v *sysinfo.Vitals) {
		v.CPU.Percent = 12
		v.Processes.All = nil
		v.MeasuringRates = true
	}))
	p.waiting("top-cpu", "正在测量…")
	p.send(sample(2, func(v *sysinfo.Vitals) {
		v.CPU.Percent = 13
		v.Processes.All = nil
	}))
	p.has("top-cpu", "暂无活动")
	p.send(sample(3, nil))
	p.Find("id:top-cpu-Xcode")
}
