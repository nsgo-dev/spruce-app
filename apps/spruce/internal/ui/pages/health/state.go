package health

import (
	"context"
	"fmt"
	"slices"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
)

// sampleEvery bounds how often samples reach the page: the sampler sends one every two seconds, but its history (up to HistoryLength samples) arrives at once and is drawn in one go.
const sampleEvery = 100 * time.Millisecond

// The spans the hardware pages' charts can have, in seconds.
const (
	minute      = 60
	defaultSpan = 10 * minute
	pointsSpan  = 60 * minute
)

// spanKey provides the span the charts of the hardware pages have, which they share and which is kept while the app runs (Provide).
var spanKey = core.NewKey[*core.Signal[int]]("spruce.health.span", nil)

// moment is what was known when a page was paused.
type moment struct {
	samples []sysinfo.Vitals
	points  []sysinfo.Point
}

// State is the 健康监测 page's controller: the system's static facts, the samples of the last two minutes and the figures of the last hour. Make it in the page's component (NewState); sampling stops when the page goes, as the page's scope ends the watch. Its methods run on the engine goroutine.
type State struct {
	cx     *core.Scope
	ctx    context.Context
	svc    Service
	detail sysinfo.Detail

	// Samples are the samples so far, oldest first: the history the sampler kept, then one every two seconds. Each value is a new slice.
	Samples *core.Signal[[]sysinfo.Vitals]
	// points are the figures charts draw of the last hour's samples, oldest first. They reach back before the page opened, as every page's sampling leaves them.
	points *core.Signal[[]sysinfo.Point]
	// Info is the system's static facts, nil until read.
	Info *core.Signal[*sysinfo.SystemInfo]
	// Failed is set when the watch ended while the page was still there; Retry starts it again.
	Failed *core.Signal[bool]

	// ring is Samples' value, read and written only on the engine goroutine.
	ring []sysinfo.Vitals
	// held is what the page stands still at while it is paused.
	held   *core.Signal[*moment]
	span   *core.Signal[int]
	cursor *core.Signal[float64]
	// A cancelled watch cannot mark a later one as failed.
	watch  int
	cancel context.CancelFunc
}

// noSensors is what the pages without a temperature ask for: reading the sensors can take longer than all the rest of a sample.
const noSensors = sysinfo.WithGPU | sysinfo.WithProcesses

// NewState makes the controller in cx, the page's scope, reads the static facts and starts watching.
func NewState(cx *core.Scope, svc Service) *State {
	return newState(cx, svc, sysinfo.Full)
}
func newState(cx *core.Scope, svc Service, detail sysinfo.Detail) *State {
	span := spanKey.Use(cx)
	if span == nil {
		span = core.NewSignal(cx, defaultSpan)
	}
	s := &State{detail: detail, cx: cx, ctx: cx.Context(), svc: svc,
		span: span, cursor: core.NewSignal(cx, -1.0), held: core.NewSignal[*moment](cx, nil),
		points:  core.NewSignalFunc[[]sysinfo.Point](cx, nil, nil),
		Samples: core.NewSignalFunc[[]sysinfo.Vitals](cx, nil, nil),
		Info:    core.NewSignalFunc[*sysinfo.SystemInfo](cx, nil, nil),
		Failed:  core.NewSignal(cx, false),
	}
	async.Do(cx, s.ctx, func(ctx context.Context) (sysinfo.SystemInfo, error) { return svc.Info(ctx), nil },
		func(info sysinfo.SystemInfo, _ error) { s.Info.Set(&info) })
	_, shared := svc.(sysinfo.MetricsWatcher)
	if values := kit.HardwareValuesKey.Use(cx); values != nil && !shared {
		cx.Effect(func() {
			if samples := s.Samples.Get(); len(samples) > 0 {
				values.Set(hardwareValues(cx, samples))
			}
		})
		cx.Cleanup(func() { values.Set(nil) })
	}
	if shared {
		whileInSight(cx, func() {
			s.Failed.Set(false)
			s.start()
		}, func() {
			s.watch++
			s.cancel()
			s.cancel = nil
		})
	} else {
		s.start()
	}
	return s
}

// restAfter is how long the window is out of sight before its sampling stops: another window that passes in front must not start it anew.
const restAfter = 5 * time.Second

// whileInSight calls start once the window cx is in can be seen, and stop when it has been hidden, minimized or covered for restAfter.
func whileInSight(cx *core.Scope, start, stop func()) {
	w := cx.CurrentWindow()
	// The lifecycle also changes as the user goes to another app and back, which must not run the effect.
	seen := core.NewMemo(cx, func() bool { return onScreen(cx, w) && cx.Env().Lifecycle() != core.LifecycleBackground })
	running := false
	cx.Effect(func() {
		switch {
		case !seen.Get():
			// The effect's next run stops the timer.
			cx.AfterFunc(restAfter, func() {
				if running {
					running = false
					stop()
				}
			})
		case !running:
			running = true
			start()
		}
	})
}

// Newest returns the newest sample, nil before the first; reading it subscribes. It moves on while the page is paused.
func (s *State) Newest() *sysinfo.Vitals { return newest(s.Samples.Get()) }

func newest(samples []sysinfo.Vitals) *sysinfo.Vitals {
	if len(samples) == 0 {
		return nil
	}
	return &samples[len(samples)-1]
}

// Latest returns the sample the page shows: the newest, or while it is paused the one of that moment.
func (s *State) Latest() *sysinfo.Vitals { return newest(s.shownSamples()) }

// WithProcesses returns the sample the page takes its processes from, which is Latest unless that skipped them (LatestProcesses).
func (s *State) WithProcesses() *sysinfo.Vitals { return LatestProcesses(s.shownSamples()) }

func (s *State) shownSamples() []sysinfo.Vitals {
	if m := s.held.Get(); m != nil {
		return m.samples
	}
	return s.Samples.Get()
}

// Points are the figures the charts draw, up to the sample Latest returns.
func (s *State) Points() []sysinfo.Point {
	if m := s.held.Get(); m != nil {
		return m.points
	}
	return s.points.Get()
}

// Paused reports whether what the page shows stands still; the sampling goes on.
func (s *State) Paused() bool { return s.held.Get() != nil }

// CanPause reports whether there is something to hold: a page paused before its first sample would wait for it forever.
func (s *State) CanPause() bool { return s.Paused() || s.Newest() != nil }

// TogglePause holds the page at this moment, or lets it go on with what was sampled meanwhile.
func (s *State) TogglePause() {
	if s.held.GetUntracked() != nil {
		s.held.Set(nil)
		return
	}
	if len(s.ring) > 0 {
		s.held.Set(&moment{samples: s.ring, points: s.points.GetUntracked()})
	}
}

// hold has what get reads stand still while the page is paused, once it is full: what had not come before the pause still fills.
func hold[T any](cx *core.Scope, s *State, get func() T, full func(T) bool) func() T {
	var last T
	return core.NewMemoFunc(cx, func() T {
		if !s.Paused() || !full(last) {
			last = get()
		}
		return last
	}, nil).Get
}

// Retry watches again after a failure, keeping the samples already drawn.
func (s *State) Retry() {
	if !s.Failed.GetUntracked() {
		return
	}
	s.Failed.Set(false)
	s.start()
}

// start watches the sampler until the page goes. The samples go through a batch, so the history arrives in one update; the ring is kept here on the engine goroutine, never on the watch's.
func (s *State) start() {
	if s.cancel != nil {
		s.cancel()
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.cancel = cancel
	s.watch++
	watch := s.watch
	if kept, ok := s.svc.(interface{ Points() []sysinfo.Point }); ok {
		if points := kept.Points(); len(points) > 0 {
			s.points.Set(points)
		}
	}
	samples := async.NewBatch(s.cx, sampleEvery, func(vs []sysinfo.Vitals) {
		if ctx.Err() != nil {
			return
		}
		ring := s.ring
		for _, v := range vs {
			ring = AppendSample(ring, v)
		}
		if len(ring) == len(s.ring) && (len(ring) == 0 || &ring[0] == &s.ring[0]) {
			return
		}
		s.ring = ring
		points := make([]sysinfo.Point, len(vs))
		for i, v := range vs {
			points[i] = sysinfo.PointOf(v)
		}
		s.points.Set(sysinfo.AppendPoint(s.points.GetUntracked(), points...))
		s.Samples.Set(ring)
	})
	async.Do(s.cx, ctx, func(ctx context.Context) (struct{}, error) {
		defer samples.Flush()
		send := func(v sysinfo.Vitals) error { samples.Send(v); return ctx.Err() }
		if svc, ok := s.svc.(sysinfo.MetricsWatcher); ok {
			svc.WatchMetrics(ctx, func() sysinfo.Detail { return s.detail }, send)
		} else {
			s.svc.Watch(ctx, send)
		}
		return struct{}{}, nil
	}, func(struct{}, error) {
		// The page's scope ending cancels the watch and drops this callback; a watch that ends while the page is there failed.
		if watch == s.watch && s.ctx.Err() == nil {
			s.Failed.Set(true)
		}
	})
}

// levelSamples is how many samples in a row the CPU or the GPU must be busy for before its figure says so: every program that starts has a moment of it.
const levelSamples = 3

// steadyLevel is the level that a use held through the last samples, normal before there are levelSamples of them.
func steadyLevel(recent []sysinfo.Vitals, use func(*sysinfo.Vitals) (float64, bool)) kit.Level {
	if len(recent) < levelSamples {
		return kit.LevelNormal
	}
	least, last := 100.0, recent[len(recent)-levelSamples:]
	for i := range last {
		percent, ok := use(&last[i])
		if !ok {
			return kit.LevelNormal
		}
		least = min(least, percent)
	}
	return kitLevel(UsageLevel(least))
}

// memoryLevel is the system's own judgment of the memory where it has one, since a healthy system fills most of it, and otherwise the level of the share in use.
func memoryLevel(s sysinfo.MemoryStats) Level {
	if s.Pressure == "" {
		return UsageLevel(s.Percent)
	}
	return PressureLevel(s.Pressure)
}

// hardwareLevel is how near its limit the hardware that the page at route is about is, from the newest samples, oldest first.
func hardwareLevel(route nav.Route, recent []sysinfo.Vitals) kit.Level {
	v := newest(recent)
	if v == nil {
		return kit.LevelNormal
	}
	switch route {
	case nav.CPU:
		return steadyLevel(recent, func(v *sysinfo.Vitals) (float64, bool) {
			if v.CPU == nil {
				return 0, false
			}
			return v.CPU.Percent, true
		})
	case nav.GPU:
		return steadyLevel(recent, func(v *sysinfo.Vitals) (float64, bool) {
			if v.GPU == nil {
				return 0, false
			}
			return v.GPU.UtilizationPercent, true
		})
	case nav.Memory:
		if v.Memory != nil {
			return kitLevel(memoryLevel(*v.Memory))
		}
	case nav.Disk:
		if v.Disk != nil && v.Disk.Total > 0 {
			return kitLevel(UsageLevel(DiskUsedPercent(*v.Disk)))
		}
	case nav.Energy:
		if v.Battery != nil && v.Battery.Present {
			return kitLevel(BatteryLevel(*v.Battery))
		}
	}
	return kit.LevelNormal
}

// level is the hardwareLevel of what the page shows.
func (s *State) level(route nav.Route) func() kit.Level {
	return func() kit.Level { return hardwareLevel(route, s.shownSamples()) }
}

// hardwareValues are the figures of the sidebar's tiles from the newest samples, oldest first.
func hardwareValues(cx *core.Scope, recent []sysinfo.Vitals) kit.HardwareValues {
	out := kit.HardwareValues{}
	if len(recent) == 0 {
		return out
	}
	v, m := newest(recent), locales.For(cx)
	if v.CPU != nil {
		out[nav.CPU] = kit.HardwareReading{Value: FormatPercent(v.CPU.Percent), Level: hardwareLevel(nav.CPU, recent)}
	}
	if v.GPU != nil {
		out[nav.GPU] = kit.HardwareReading{Value: FormatPercent(v.GPU.UtilizationPercent), Level: hardwareLevel(nav.GPU, recent)}
	}
	if v.Memory != nil {
		r := kit.HardwareReading{Value: FormatPercent(v.Memory.Percent), Level: hardwareLevel(nav.Memory, recent)}
		if r.Level != kit.LevelNormal && v.Memory.Pressure != "" {
			r.Hint = m.AboutLine(m.MemoryPressure(), PressureText(m, v.Memory.Pressure))
		}
		out[nav.Memory] = r
	}
	if v.Disk != nil && v.Disk.Total > 0 {
		out[nav.Disk] = kit.HardwareReading{Value: FormatPercent(DiskUsedPercent(*v.Disk)), Level: hardwareLevel(nav.Disk, recent)}
	}
	if v.Network != nil {
		out[nav.Network] = kit.HardwareReading{Value: FormatRate(v.Network.DownloadPerSec + v.Network.UploadPerSec), Hint: m.NetworkCombined()}
	}
	if b := v.Battery; b != nil && b.Present {
		out[nav.Energy] = kit.HardwareReading{Value: FormatPercent(b.Percent), Level: hardwareLevel(nav.Energy, recent)}
	} else if b != nil && b.SystemWatts != nil {
		out[nav.Energy] = kit.HardwareReading{Value: fmt.Sprintf("%.0f W", *b.SystemWatts)}
	} else if temp, ok := v.CPUHeat(); ok && !v.BatteryPending {
		out[nav.Energy] = kit.HardwareReading{Glyph: "thermometer", Value: fmt.Sprintf("%.0f °C", temp)}
	}
	return out
}

// needsHeat reports whether the sidebar's 能耗 tile can only show the processor's temperature: v tells of no battery and of no power drawn.
func needsHeat(v *sysinfo.Vitals) bool {
	return !v.BatteryPending && (v.Battery == nil || !v.Battery.Present && v.Battery.SystemWatts == nil)
}

// heatEvery is how many samples share one reading of the sensors for the sidebar: they cost more than all the other figures beside a page together, and a temperature moves slowly.
const heatEvery = 10

// sidebarNeeds is what the sidebar asks of the next sample. The sampler asks on its own goroutine and as often as it likes; only the samples that came count.
type sidebarNeeds struct {
	heat atomic.Bool
	// since is how many samples came since the sensors were last read, that one included, 0 when it is time to read them.
	since atomic.Uint32
}

func (n *sidebarNeeds) detail() sysinfo.Detail {
	if n.heat.Load() && n.since.Load() == 0 {
		return sysinfo.WithGPU | sysinfo.WithSensors
	}
	return sysinfo.WithGPU
}

// saw takes note of the samples that came.
func (n *sidebarNeeds) saw(vs []sysinfo.Vitals) {
	since := n.since.Load()
	for i := range vs {
		switch {
		case vs[i].Skipped&sysinfo.WithSensors == 0:
			since = 1
		case since > 0:
			since = (since + 1) % heatEvery
		}
	}
	n.since.Store(since)
	n.heat.Store(needsHeat(&vs[len(vs)-1]))
}

// WatchSidebar keeps navigation current independently of the mounted page.
// The shared sampler only needs counters while the window can be seen.
func WatchSidebar(cx *core.Scope) {
	svc, ok := DepsKey.Use(cx).Sysinfo.(sysinfo.MetricsWatcher)
	values := kit.HardwareValuesKey.Use(cx)
	if !ok || values == nil {
		return
	}
	var needs sidebarNeeds
	// energy is the tile's last figure, which stays between two readings of the sensors.
	var energy kit.HardwareReading
	// recent are the last samples, as many as a level takes.
	var recent []sysinfo.Vitals
	show := func(vs []sysinfo.Vitals) {
		needs.saw(vs)
		for i := range vs {
			if e, ok := hardwareValues(cx, vs[i:i+1])[nav.Energy]; ok {
				energy = e
			}
		}
		recent = append(recent, vs...)
		recent = slices.Clone(recent[max(0, len(recent)-levelSamples):])
		now := hardwareValues(cx, recent)
		if energy.Value != "" {
			now[nav.Energy] = energy
		}
		values.Set(now)
	}
	scope := cx.Context()
	var stop context.CancelFunc
	whileInSight(cx, func() {
		ctx, cancel := context.WithCancel(scope)
		stop = cancel
		batch := async.NewBatch(cx, sampleEvery, func(vs []sysinfo.Vitals) {
			if ctx.Err() == nil && len(vs) > 0 {
				show(vs)
			}
		})
		go func() {
			defer batch.Flush()
			svc.WatchMetrics(ctx, needs.detail, func(v sysinfo.Vitals) error { batch.Send(v); return ctx.Err() })
		}()
	}, func() { stop() })
}
