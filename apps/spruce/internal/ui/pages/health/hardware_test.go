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
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health"
	"spruce/apps/spruce/internal/ui/pages/health/healthfake"
	"spruce/apps/spruce/internal/ui/store/storefake"
	"spruce/apps/spruce/internal/ui/testlang"
)

// openHardware mounts the pages of the hardware as the shell does, r first.
func openHardware(t *testing.T, r nav.Route, svc *healthfake.Service, deps health.Deps) *page {
	t.Helper()
	p := &page{t: t, svc: svc}
	deps.Sysinfo = svc
	p.App = testlang.Start(t, func(cx *core.Scope) core.Node {
		storefake.Provide(cx, newFakes(t).Deps())
		p.nav = nav.NewNavigator(cx, r)
		nav.Key.Provide(cx, p.nav)
		health.Provide(cx, deps)
		return core.Dynamic(func(*core.Scope) core.Node { return core.Func(health.Pages[p.nav.Current()]) })
	}, nsgotest.Size(1052, 820))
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
	p.has("cpu-page", "平均 25%   峰值 30%")
	p.Press("id:range-600")
	p.has("cpu-page", "平均 47%   峰值 90%")
	p.Post(func() { p.nav.Go(nav.Memory) })
	p.WaitFor("id:memory-page", wait)
	if !p.Find("id:range-600").Props.Selected {
		t.Error("the range went back as another page opened")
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
	p := openHardware(t, nav.About, svc, health.Deps{Runner: execxtest.New(), Volumes: func(context.Context) []sysinfo.Volume {
		return []sysinfo.Volume{{Mount: "/Volumes/Archive", Type: "exfat", DiskUsage: sysinfo.DiskUsage{Total: 2e12, Used: 1.9e12, Free: 1e11}}}
	}})
	p.fill(sample(0, nil))
	p.has("about-computer", "Apple M4 Max · 48 GB")
	for _, text := range []string{"MacBook Pro", "Mac16,8", "12 核（8 性能核 + 4 能效核）", "48 GB", "arm64"} {
		p.has("about-hardware", text)
	}
	for _, text := range []string{"macOS 26.1", "25B78", "3 天"} {
		p.has("about-software", text)
	}
	p.WaitFor("id:about-page >> text:/Archive/", wait)
	if p.Exists("text:/somebodys-computer/") {
		t.Error("the page shows the computer's name")
	}
	p.Press("id:about-copy")
	copied := p.Clipboard
	for _, line := range []string{"型号：MacBook Pro", "芯片：Apple M4 Max", "内存：48 GB", "系统：macOS 26.1", "版本号：25B78"} {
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
