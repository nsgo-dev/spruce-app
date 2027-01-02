//go:build darwin || windows

package health_test

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/execx/execxtest"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health"
	"spruce/apps/spruce/internal/ui/pages/health/healthfake"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

// openHardware mounts the pages of the hardware as the shell does, r first.
func openHardware(t *testing.T, r nav.Route, svc *healthfake.Service, deps health.Deps) *page {
	t.Helper()
	p := &page{t: t, svc: svc, fakes: newFakes(t)}
	deps.Sysinfo = svc
	p.App = testlang.Start(t, func(cx *core.Scope) core.Node {
		storefake.Provide(cx, p.fakes.Deps())
		p.nav = nav.NewNavigator(cx, r)
		nav.Key.Provide(cx, p.nav)
		health.Provide(cx, deps)
		return core.Dynamic(func(*core.Scope) core.Node {
			if page := health.Pages[p.nav.Current()]; page != nil {
				return core.Func(page)
			}
			// Another package's page.
			return nil
		})
	}, nsgotest.Size(1052, 820), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	p.WaitFor("id:"+string(r)+"-page", wait)
	return p
}

// fill sends samples through the page's watch and lets them come through.
func (p *page) fill(samples ...sysinfo.Vitals) {
	p.t.Helper()
	p.WaitUntil(wait, func() bool { return p.svc.Send(samples...) })
	for range 8 {
		p.Advance(100 * time.Millisecond)
	}
}

func cpuAt(sec int, percent float64) sysinfo.Vitals {
	return sample(sec, func(v *sysinfo.Vitals) { v.CPU.Percent = percent })
}

func TestTheRangeMovesTheAverageAndIsKeptAcrossPages(t *testing.T) {
	p := openHardware(t, nav.CPU, newService(), health.Deps{})
	p.fill(cpuAt(0, 90), cpuAt(200, 20), cpuAt(202, 30))
	p.Press("id:range-60")
	p.has("cpu-page", "平均 25%   峰值 30%")
	p.Press("id:range-600")
	p.has("cpu-page", "平均 47%   峰值 90%")
	p.Post(func() { p.nav.Go(nav.Memory) })
	p.WaitFor("id:memory-page", wait)
	if !p.Find("id:range-600").Props.Selected {
		t.Error("the range went back as another page opened")
	}
}

// The large figure of a page has the color of its level, and a temperature in its place has none.
func TestAPageColorsAFigureAtItsLimit(t *testing.T) {
	p := openHardware(t, nav.CPU, newService(), health.Deps{})
	hot := func(sec int) sysinfo.Vitals {
		return sample(sec, func(v *sysinfo.Vitals) {
			v.CPU.Percent, v.Sensors = 99, []sysinfo.Sensor{{Name: "CPU", Celsius: 91}}
		})
	}
	p.fill(hot(0), hot(2), hot(4))
	if got := p.Find(`id:cpu-page >> text:"99%"`).TextStyle.Color; got != kit.LightPalette.Danger {
		t.Errorf("the figure is %v", got)
	}
	p.Press("id:cpu-shows-heat")
	if got := p.Find(`id:cpu-page >> text:"91 °C"`).TextStyle.Color; got != kit.LightPalette.Text {
		t.Errorf("the temperature is %v", got)
	}
}

func TestPausingHoldsThePageAndNotTheSampling(t *testing.T) {
	p := openHardware(t, nav.CPU, newService(), health.Deps{})
	if !p.Find("id:pause").Props.Disabled {
		t.Error("the page can be paused before its first sample")
	}
	p.fill(cpuAt(0, 20))
	p.Press("id:pause")
	p.fill(cpuAt(10, 64))
	p.has("cpu-page", "20%")
	if _, watching := p.svc.Watches(); !watching {
		t.Error("the sampling stopped")
	}
	p.Press("id:pause")
	p.has("cpu-page", "64%")

	// A page opened next has no pause to end.
	p.Press("id:pause")
	p.Post(func() { p.nav.Go(nav.Health) })
	p.WaitFor("id:card-cpu", wait)
	p.fill(cpuAt(12, 70))
	p.has("card-cpu", "70%")
}

func TestAboutCopiesTheFactsAndNamesNoOne(t *testing.T) {
	svc := newService()
	info := &svc.SystemInfo
	info.ModelName, info.TotalMemory, info.Architecture, info.KernelVersion, info.HostName = "MacBook Pro", 48<<30, "arm64", "25.1.0", "somebodys-computer"
	p := openHardware(t, nav.About, svc, health.Deps{Runner: execxtest.New()})
	display := func(id string, w, h core.Points, scale float32, rate float64) core.DisplayInfo {
		return core.DisplayInfo{ID: id, Frame: core.Bounds{Size: core.Size{Width: w, Height: h}}, Scale: scale, RefreshRate: rate}
	}
	side, builtin := display("side", 2560, 1440, 1, 60), display("builtin", 1728, 1117, 2, 120)
	builtin.Main, builtin.HDRSupported = true, true
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-Hans", Displays: []core.DisplayInfo{side, builtin}, DisplayID: side.ID}
	p.SetEnvironment(env)
	p.fill(sample(0, func(v *sysinfo.Vitals) {
		v.Battery.FullChargeMAh, v.Battery.DesignMAh, v.Battery.AdapterWatts = new(5574), new(6249), new(94.0)
	}))
	// The facts are read beside the samples.
	p.WaitFor(`id:about-computer >> text:"Apple M4 Max"`, wait)
	// Windows counts a gigabyte in powers of two.
	total, free := health.FormatBytes(494e9), health.FormatBytes(245e9)
	for _, text := range []string{"12 核", "8 性能核 + 4 能效核", "48 GB", total, free + " 可用"} {
		p.has("about-parts", text)
	}
	for _, text := range []string{"MacBook Pro", "Mac16,8", "arm64"} {
		p.has("about-hardware", text)
	}
	for _, text := range []string{"macOS 26.1", "25B78", "3 天"} {
		p.has("about-software", text)
	}
	for _, text := range []string{"89%", "213", "5,574 mAh", "6,249 mAh", "94 W"} {
		p.has("about-battery", text)
	}
	main, other := "3456 × 2234 · 120 Hz · HDR", "2560 × 1440 · 60 Hz"
	p.has("about-displays", "主显示器")
	p.has("about-displays", main)
	p.has("about-displays", other)
	if p.Exists("text:/somebodys-computer/") {
		t.Error("the page shows the computer's name")
	}
	p.Press("id:about-copy")
	copied := p.Clipboard
	for _, line := range []string{"型号：MacBook Pro", "芯片：Apple M4 Max", "内存：48 GB", "系统：macOS 26.1", "版本号：25B78", "CPU 核心：12 核（8 性能核 + 4 能效核）", "系统盘：" + free + " 可用  /  " + total,
		"主显示器：" + main, "显示器 2：" + other, "循环次数：213"} {
		if !strings.Contains("\n"+copied+"\n", "\n"+line+"\n") {
			t.Errorf("the copy lacks %q:\n%s", line, copied)
		}
	}
	if strings.Contains(copied, "somebodys-computer") {
		t.Error("the copy names the computer")
	}
	p.has("about-copy", "已拷贝")
	p.Advance(3 * time.Second)
	p.has("about-copy", "拷贝信息")
	// A display that goes takes its line along.
	env.Displays = env.Displays[:1]
	p.SetEnvironment(env)
	p.Settle()
	if p.Exists(`id:about-displays >> text:"`+main+`"`) || !p.Exists(`id:about-displays >> text:"`+other+`"`) {
		t.Error("the page still shows the display that went")
	}
}

// A computer without a battery has no card about one, and each tile leads to the page that watches its part.
func TestAboutLeadsToThePartsAndOmitsAMissingBattery(t *testing.T) {
	p := openHardware(t, nav.About, newService(), health.Deps{Runner: execxtest.New()})
	p.fill(sample(0, func(v *sysinfo.Vitals) { v.Battery, v.GPU = nil, &sysinfo.GPUStats{Model: "Radeon Pro"} }))
	p.has("about-parts", "Radeon Pro")
	if p.Exists("id:about-battery") {
		t.Error("a card about a battery that is not there")
	}
	p.Press("id:about-disk")
	if got := p.nav.Current(); got != nav.Disk {
		t.Errorf("the disk's tile leads to %q", got)
	}
}

func TestTheEnergyPageNamesWhatKeepsTheComputerAwake(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the other systems say it in lines of another form")
	}
	runner := execxtest.New()
	runner.On("/usr/bin/pmset", "-g", "assertions").Return("   pid 803(Music): [0x1] 00:12:41 PreventUserIdleSystemSleep named: \"a\"\n   pid 803(Music): [0x2] 00:12:41 PreventUserIdleSystemSleep named: \"b\"\n   pid 802(Blender): [0x3] 00:02:10 PreventUserIdleDisplaySleep named: \"c\"\n", 0)
	p := openHardware(t, nav.Energy, newService(), health.Deps{Runner: runner})
	watts := 24.6
	p.fill(sample(0, func(v *sysinfo.Vitals) { v.Battery.LoadWatts = &watts }))
	p.WaitFor(`id:energy-page >> text:"Music"`, wait)
	for _, text := range []string{"阻止系统睡眠", "Blender", "保持屏幕常亮", "整机功率", "24.6 W"} {
		p.has("energy-page", text)
	}
	if n := len(p.Query(`id:energy-page >> text:"Music"`)); n != 1 {
		t.Errorf("a program that asks twice has %d lines", n)
	}
}

// The chart of the CPU's page shows its use or its temperature, which the page about its energy has only without a battery.
func TestTheCPUPageShowsItsTemperature(t *testing.T) {
	p := openHardware(t, nav.CPU, newService(), health.Deps{})
	p.fill(cpuAt(0, 20))
	if p.Exists("id:cpu-shows-heat") {
		t.Error("a temperature nobody knows can be chosen")
	}
	hot := func(sec int, celsius float64) sysinfo.Vitals {
		return sample(sec, func(v *sysinfo.Vitals) {
			v.CPU.Percent = 20
			v.Sensors = []sysinfo.Sensor{{Name: "CPU", Celsius: celsius}}
		})
	}
	p.fill(hot(2, 50), hot(4, 60))
	p.has("cpu-page", "20%")
	p.Press("id:cpu-shows-heat")
	p.has("cpu-page", "60 °C")
	p.has("cpu-page", "平均 55 °C   峰值 60 °C")
}

// A volume opens in 空间透视: the system's its first page, any other a scan.
func TestAVolumeOpensInSpace(t *testing.T) {
	system, other := "/", "/Volumes/Archive"
	if runtime.GOOS == "windows" {
		system, other = "C:", "D:"
		t.Setenv("SystemDrive", system)
	}
	p := openHardware(t, nav.Disk, newService(), health.Deps{Runner: execxtest.New(), Volumes: func(context.Context) []sysinfo.Volume {
		return []sysinfo.Volume{{Mount: other, Type: "exfat", DiskUsage: sysinfo.DiskUsage{Total: 2e12, Used: 1.9e12, Free: 1e11}}, {Mount: system, Type: "apfs", DiskUsage: sysinfo.DiskUsage{Total: 494e9, Used: 249e9, Free: 245e9}}}
	}})
	p.WaitFor("id:volume-row-"+other, wait)
	if a, b := p.Find("id:volume-row-"+system).WindowFrame().Origin.Y, p.Find("id:volume-row-"+other).WindowFrame().Origin.Y; a >= b {
		t.Error("the system's volume is not first")
	}
	p.has("volume-row-"+system, "系统盘")
	p.Press("id:volume-row-" + other)
	p.WaitUntil(wait, func() bool { return p.nav.Current() == nav.Space })
	if got := p.nav.TakeSpacePath(); !strings.HasPrefix(got, other) {
		t.Errorf("a scan of %q", got)
	}
	p.Post(func() { p.nav.Go(nav.Disk) })
	p.WaitFor("id:volume-row-"+system, wait)
	p.Press("id:volume-row-" + system)
	p.WaitUntil(wait, func() bool { return p.nav.Current() == nav.Space })
	if got := p.nav.TakeSpacePath(); got != "" {
		t.Errorf("the system's volume starts a scan of %q", got)
	}
}

// The interfaces that carry the computer's traffic show, and the others behind a button.
func TestTheNetworkPageListsTheInterfacesInUse(t *testing.T) {
	card, tunnel := "en0", "utun3"
	if runtime.GOOS == "windows" {
		card, tunnel = "Ethernet", "Teredo Tunneling"
	}
	p := openHardware(t, nav.Network, newService(), health.Deps{})
	p.fill(sample(0, func(v *sysinfo.Vitals) {
		v.Interfaces = []sysinfo.Interface{{Name: tunnel, NetCount: sysinfo.NetCount{Received: 9e9}}, {Name: "idle"}, {Name: card, NetCount: sysinfo.NetCount{Received: 5e9, Sent: 1e9}, Rate: &sysinfo.NetworkIO{DownloadPerSec: 2e6}}}
	}))
	p.has("interface-"+card, health.FormatRate(2e6))
	if p.Exists("id:interface-"+tunnel) || p.Exists("id:interface-idle") {
		t.Error("an interface without traffic of its own shows")
	}
	p.has("interfaces-more", "显示其他 2 个")
	p.Focus("id:interfaces-more")
	p.Key("enter")
	p.WaitFor("id:interface-"+tunnel, wait)
	p.has("interfaces-more", "收起")
	p.Press("id:all-connections")
	p.WaitUntil(wait, func() bool { return p.nav.Current() == nav.Connections })
}

// The battery's charge moves too slowly for less than an hour, so its page offers no other range.
func TestTheBatteryChartCoversAnHour(t *testing.T) {
	p := openHardware(t, nav.Energy, newService(), health.Deps{})
	p.fill(sample(0, nil))
	p.has("energy-page", "60 分钟前")
	if p.Exists("id:range-60") {
		t.Error("the page offers ranges its charts do not follow")
	}
}
