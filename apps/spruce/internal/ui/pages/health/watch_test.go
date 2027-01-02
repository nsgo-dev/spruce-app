package health

import (
	"context"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/healthfake"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
	"spruce/apps/spruce/internal/ui/testlang"
)

// sharedSampler is the app's sampler: it sends each watch the samples it kept and notes what the watches ask for.
type sharedSampler struct {
	healthfake.Service
	kept []sysinfo.Vitals

	mu            sync.Mutex
	started, open int
	asked         sysinfo.Detail
	send          func(sysinfo.Vitals) error
}

func (s *sharedSampler) WatchMetrics(ctx context.Context, detail func() sysinfo.Detail, send func(sysinfo.Vitals) error) {
	s.mu.Lock()
	if ctx.Err() != nil {
		s.mu.Unlock()
		return
	}
	s.started++
	s.open++
	s.asked |= detail()
	s.send = send
	s.mu.Unlock()
	for _, v := range s.kept {
		_ = send(v)
	}
	<-ctx.Done()
	s.mu.Lock()
	s.open--
	s.mu.Unlock()
}

func (s *sharedSampler) watches() (started, open int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started, s.open
}

// showPage mounts the page of r over svc.
func showPage(t *testing.T, r nav.Route, deps Deps, before func(cx *core.Scope)) *nsgotest.App {
	return testlang.Start(t, func(cx *core.Scope) core.Node {
		nav.Key.Provide(cx, nav.NewNavigator(cx, r))
		provideStores(t, cx)
		Provide(cx, deps)
		if before != nil {
			before(cx)
		}
		return Pages[r](cx)
	}, nsgotest.Size(1052, 820), macDesktop)
}

func TestSamplingRestsWhileTheWindowIsOutOfSight(t *testing.T) {
	svc := &sharedSampler{}
	a := showPage(t, nav.Memory, Deps{Sysinfo: svc}, WatchSidebar)
	env := func(change func(*core.Environment)) {
		e := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}
		if change != nil {
			change(&e)
		}
		a.SetEnvironment(e)
	}
	// Both the page and the sidebar watch.
	want := func(what string, started, open int) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(time.Millisecond) {
			a.Settle()
			s, o := svc.watches()
			if s == started && o == open {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: %d watches started and %d open, want %d and %d", what, s, o, started, open)
			}
		}
	}
	want("at first", 2, 2)
	env(func(e *core.Environment) { e.Lifecycle = core.LifecycleInactive })
	a.Advance(time.Minute)
	want("beside another app", 2, 2)
	env(nil)
	want("back in front", 2, 2)
	for i, hide := range []func(*core.Environment){
		func(e *core.Environment) { e.Lifecycle = core.LifecycleBackground },
		func(e *core.Environment) { e.Minimized = true },
	} {
		started := 2 + 2*i
		env(hide)
		a.Advance(restAfter - time.Second)
		env(nil)
		a.Advance(restAfter + time.Second)
		want("after a moment out of sight", started, 2)
		env(hide)
		a.Advance(restAfter + time.Second)
		want("out of sight", started, 0)
		env(nil)
		want("in sight again", started+2, 2)
	}
}

// A covered window keeps the connections it shows.
func TestCoveredWindowKeepsTheConnections(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("reads nettop")
	}
	a := showPage(t, nav.Connections, Deps{Sysinfo: &sharedSampler{}, Runner: runner(func(context.Context, execx.Command) (execx.Output, error) {
		return execx.Output{Stdout: []byte(",state,bytes_in,bytes_out,rtt_avg,\nEditor.71,,200,100,,\ntcp4 192.0.2.10:5042<->192.0.2.1:443,Established,102,80,2.3 ms,\n")}, nil
	})}, nil)
	const row = "id:" + connectionTableID + " >> text:192.0.2.1:443"
	a.WaitFor(row, 20*time.Second)
	for _, l := range []core.Lifecycle{core.LifecycleInactive, core.LifecycleBackground, core.LifecycleActive} {
		a.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Lifecycle: l})
		if !a.Exists(row) {
			t.Errorf("lifecycle %v cleared the connections", l)
		}
		a.Advance(2 * restAfter)
		if !a.Exists(row) {
			t.Errorf("lifecycle %v cleared the connections later", l)
		}
	}
}

// Reading the sensors costs the most of a light sample, so only pages that show a temperature ask for it.
func TestPagesAskForWhatTheyShow(t *testing.T) {
	const list = sysinfo.WithGPU | sysinfo.WithProcesses
	want := map[nav.Route]sysinfo.Detail{
		nav.Health: sysinfo.Full, nav.CPU: sysinfo.Full, nav.Energy: sysinfo.Full, nav.GPU: sysinfo.WithGPU | sysinfo.WithSensors, nav.About: sysinfo.WithGPU,
		nav.Processes: list, nav.Connections: list, nav.Memory: list, nav.Disk: list, nav.Network: list,
	}
	for r := range Pages {
		svc := &sharedSampler{}
		a := showPage(t, r, Deps{Sysinfo: svc}, nil)
		a.WaitUntil(20*time.Second, func() bool { _, open := svc.watches(); return open > 0 })
		svc.mu.Lock()
		if svc.asked != want[r] {
			t.Errorf("%s asks for %b, want %b", r, svc.asked, want[r])
		}
		svc.mu.Unlock()
	}
}

func TestLatestProcesses(t *testing.T) {
	at := time.Now()
	sample := func(ago time.Duration, skipped sysinfo.Detail) sysinfo.Vitals {
		return sysinfo.Vitals{At: at.Add(-ago), Skipped: skipped}
	}
	for _, c := range []struct {
		name    string
		samples []sysinfo.Vitals
		want    int
	}{
		{"none", nil, -1},
		{"the newest has them", []sysinfo.Vitals{sample(4*time.Second, 0), sample(0, sysinfo.WithSensors)}, 1},
		{"the newest skipped them", []sysinfo.Vitals{sample(6*time.Second, 0), sample(4*time.Second, 0), sample(2*time.Second, sysinfo.Full), sample(0, sysinfo.Full)}, 1},
		{"at the limit", []sysinfo.Vitals{sample(processesKept, 0), sample(0, sysinfo.Full)}, 0},
		{"too old", []sysinfo.Vitals{sample(processesKept+time.Second, 0), sample(0, sysinfo.Full)}, 1},
		{"never read", []sysinfo.Vitals{sample(2*time.Second, sysinfo.Full), sample(0, sysinfo.Full)}, 1},
	} {
		got := LatestProcesses(c.samples)
		if i := slices.IndexFunc(c.samples, func(v sysinfo.Vitals) bool { return got != nil && v.At.Equal(got.At) }); i != c.want {
			t.Errorf("%s: sample %d, want %d", c.name, i, c.want)
		}
	}
}

// What was read for another page a moment ago shows at once, and does not decide about the selection of the last visit.
func TestProcessesOfTheLastVisitShowAtOnce(t *testing.T) {
	now := time.Now()
	kept := func(ago time.Duration) []sysinfo.Vitals {
		light := healthfake.Sample(now)
		light.Processes, light.Skipped = nil, sysinfo.WithProcesses|sysinfo.WithSensors
		return []sysinfo.Vitals{healthfake.Sample(now.Add(-ago)), light}
	}
	row := processID(healthfake.Sample(now).Processes.All[0])
	svc := &sharedSampler{kept: kept(20 * time.Second)}
	gone := sysinfo.ProcessUsage{PID: 77, Created: 5, Name: "Started since"}
	var chosen *choices
	a := showPage(t, nav.Processes, Deps{Sysinfo: svc}, func(cx *core.Scope) {
		chosen = choicesKey.Use(cx)
		chosen.selected.Set(&target{Process: gone})
	})
	a.WaitFor(row, 20*time.Second)
	if chosen.selected.GetUntracked() == nil {
		t.Error("an old list dropped the selection")
	}
	a.Press(row)
	a.WaitFor(`id:process-inspector >> text:"148%"`, 5*time.Second)
	if a.Exists("text:" + locales.In("zh-Hans").InspectorGone()) {
		t.Error("the inspector takes the process for gone")
	}
	// The next full sample takes over, also of what ended meanwhile.
	next := healthfake.Sample(now.Add(time.Second))
	next.Processes.All = next.Processes.All[1:]
	svc.mu.Lock()
	_ = svc.send(next)
	svc.mu.Unlock()
	a.WaitUntil(20*time.Second, func() bool { a.Advance(50 * time.Millisecond); return !a.Exists(row) })

	a = showPage(t, nav.Memory, Deps{Sysinfo: &sharedSampler{kept: kept(20 * time.Second)}}, nil)
	a.WaitFor("id:memory-page-top-Xcode", 20*time.Second)

	a = showPage(t, nav.Processes, Deps{Sysinfo: &sharedSampler{kept: kept(3 * time.Minute)}}, nil)
	a.WaitUntil(20*time.Second, func() bool { a.Advance(50 * time.Millisecond); return !a.Find("id:pause").Props.Disabled })
	if a.Exists(row) {
		t.Error("shows a list from three minutes ago")
	}
}
