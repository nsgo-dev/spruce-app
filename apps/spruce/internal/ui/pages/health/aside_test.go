package health

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/healthfake"
	"spruce/apps/spruce/internal/ui/testlang"
)

// Escape in the search clears it, then closes the inspector, which leaves its row selected and the table with the keyboard; Escape there lets go of the row.
func TestEscapeClearsThenClosesThenDeselects(t *testing.T) {
	a, send := processesPage(t, Deps{})
	one, two := sysinfo.ProcessUsage{PID: 71, Created: 1, Name: "Editor"}, sysinfo.ProcessUsage{PID: 72, Created: 2, Name: "Editor helper"}
	send(processID(two), one, two)
	const inspector = "id:process-inspector"
	a.Type("id:process-search", "edit")
	a.Key("down")
	a.WaitFor(inspector, time.Second)
	first := a.Find(inspector).Props.Label
	a.Key("down")
	a.Settle()
	if a.Find(inspector).Props.Label == first {
		t.Error("↓ in the search does not go to the next row")
	}
	a.Key("escape")
	if a.Find("id:process-search").Text != "" || !a.Exists(inspector) {
		t.Fatal("the first Escape does not only clear the search")
	}
	a.Key("escape")
	a.Settle()
	if a.Exists(inspector) {
		t.Fatal("the second Escape leaves the inspector open")
	}
	// The arrows go on from the row that was shown.
	a.Key("up")
	a.WaitFor(inspector, time.Second)
	if got := a.Find(inspector).Props.Label; got != first {
		t.Errorf("↑ went to %q, not to %q", got, first)
	}
	a.Key("escape")
	a.Settle()
	if a.Exists(inspector) {
		t.Fatal("Escape in the table leaves the inspector open")
	}
	a.Key("enter")
	a.WaitFor(inspector, time.Second)
	a.Press("id:inspector-close")
	if a.Exists(inspector) {
		t.Fatal("the button leaves the inspector open")
	}
	// Pressing the row still selected shows it again.
	for _, p := range []sysinfo.ProcessUsage{one, two} {
		a.Press(processID(p))
		a.WaitFor(inspector, time.Second)
		a.Press("id:inspector-close")
		a.Press(processID(p))
		a.WaitFor(inspector, time.Second)
	}
}

func TestEscapeClosesTheConnection(t *testing.T) {
	var asked []string
	a, show := connectionsPage(t, &asked)
	show(sysinfo.Connection{PID: 7, App: "Editor", Protocol: "TCP4", Local: "10.0.0.2:5000", Remote: "192.0.2.7:443"})
	a.Focus("id:connection-search")
	a.Key("down")
	a.WaitFor("id:connection-inspector", time.Second)
	a.Key("escape")
	if a.Exists("id:connection-inspector") {
		t.Fatal("Escape in the empty search leaves the inspector open")
	}
	a.Key("enter")
	a.WaitFor("id:connection-inspector", time.Second)
}

// A page beside a toast that shows keeps its table above it.
func TestTablePageRisesAboveTheToast(t *testing.T) {
	var toast *core.Signal[bool]
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		toast = core.NewSignal(cx, false)
		kit.ToastShownKey.Provide(cx, toast.Get)
		nav.Key.Provide(cx, nav.NewNavigator(cx, nav.Processes))
		provideStores(t, cx)
		Provide(cx, Deps{Sysinfo: &healthfake.Service{}})
		return ProcessesPage(cx)
	}, nsgotest.Size(800, 600), macDesktop)
	before := a.Find("id:" + processTableID).Frame.Size.Height
	a.Post(func() { toast.Set(true) })
	a.Settle()
	if after := a.Find("id:" + processTableID).Frame.Size.Height; after > before-40 {
		t.Errorf("the table is %v high beside the toast, %v without it", after, before)
	}
}

// sampled is a sampler that a test takes the samples of: each asks for the detail twice, as the real one does when a page opens between two samples, and has sensors only when they were asked for.
type sampled struct {
	healthfake.Service
	mu     sync.Mutex
	detail func() sysinfo.Detail
	send   func(sysinfo.Vitals) error
}

func (s *sampled) WatchMetrics(ctx context.Context, detail func() sysinfo.Detail, send func(sysinfo.Vitals) error) {
	s.mu.Lock()
	// A watch that ended before its goroutine ran must not take the place of the next.
	if ctx.Err() == nil {
		s.detail, s.send = detail, send
	}
	s.mu.Unlock()
	<-ctx.Done()
}

func (s *sampled) next(v sysinfo.Vitals, heat float64) (sensors bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v.Sensors, v.Skipped = nil, sysinfo.WithSensors
	s.detail()
	if s.detail()&sysinfo.WithSensors != 0 {
		v.Skipped = 0
		sensors = true
		v.Sensors = []sysinfo.Sensor{{Name: "CPU", Celsius: heat}}
	}
	_ = s.send(v)
	return sensors
}

func TestSidebarKeepsTheTemperatureWithoutABattery(t *testing.T) {
	svc := &sampled{}
	var values *core.Signal[kit.HardwareValues]
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		Provide(cx, Deps{Sysinfo: svc})
		values = kit.HardwareValuesKey.Use(cx)
		WatchSidebar(cx)
		return core.View{}
	})
	a.WaitUntil(5*time.Second, func() bool { svc.mu.Lock(); defer svc.mu.Unlock(); return svc.send != nil })
	at := time.Now()
	read, percent := 0, 0.0
	step := func(battery *sysinfo.BatteryStats) kit.HardwareReading {
		at = at.Add(time.Second)
		v := healthfake.Sample(at)
		v.Battery = battery
		percent++
		v.CPU.Percent = percent
		if svc.next(v, 48) {
			read++
		}
		a.WaitUntil(5*time.Second, func() bool {
			a.Advance(50 * time.Millisecond)
			return values.GetUntracked()[nav.CPU].Value == FormatPercent(percent)
		})
		return values.GetUntracked()[nav.Energy]
	}
	step(nil)
	step(nil)
	for i := range 2 * heatEvery {
		if got := step(nil); got.Value != "48 °C" {
			t.Fatalf("sample %d shows %q", i, got.Value)
		}
	}
	if read != 3 {
		t.Errorf("read the sensors %d times in %d samples", read, 2*heatEvery+2)
	}
	if got := step(&sysinfo.BatteryStats{Present: true, Percent: 87}); got.Value != "87%" || got.Glyph != "" {
		t.Errorf("a battery shows as %+v", got)
	}
	before := read
	for range 2 * heatEvery {
		step(&sysinfo.BatteryStats{Present: true, Percent: 87})
	}
	if read > before+1 {
		t.Errorf("read the sensors %d times beside a battery", read-before)
	}
}

func TestSidebarFigures(t *testing.T) {
	v := healthfake.Sample(time.Now())
	testlang.Start(t, func(cx *core.Scope) core.Node {
		all := hardwareValues(cx, &v)
		if got := all[nav.Network]; got.Value != FormatRate(v.Network.DownloadPerSec+v.Network.UploadPerSec) || got.Hint == "" {
			t.Errorf("network %+v", got)
		}
		return core.View{}
	})
}
