package health

import (
	"context"
	"fmt"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
)

// sampleEvery bounds how often samples reach the page: the sampler sends one every two seconds, but its history (up to HistoryLength samples) arrives at once and is drawn in one go.
const sampleEvery = 100 * time.Millisecond

// State is the 健康监测 page's controller: the system's static facts and the samples of the last two minutes. Make it in the page's component (NewState); sampling stops when the page goes, as the page's scope ends the watch. Its methods run on the engine goroutine.
type State struct {
	cx     *core.Scope
	ctx    context.Context
	svc    Service
	detail sysinfo.Detail

	// Samples are the samples so far, oldest first: the history the sampler kept, then one every two seconds. Each value is a new slice.
	Samples *core.Signal[[]sysinfo.Vitals]
	// Info is the system's static facts, nil until read.
	Info *core.Signal[*sysinfo.SystemInfo]
	// Failed is set when the watch ended while the page was still there; Retry starts it again.
	Failed *core.Signal[bool]

	// ring is Samples' value, read and written only on the engine goroutine.
	ring   []sysinfo.Vitals
	span   *core.Signal[int]
	cursor *core.Signal[float64]
	// A cancelled watch cannot mark a later one as failed.
	watch  int
	cancel context.CancelFunc
}

// NewState makes the controller in cx, the page's scope, reads the static facts and starts watching.
func NewState(cx *core.Scope, svc Service) *State {
	return newState(cx, svc, sysinfo.Full)
}
func newState(cx *core.Scope, svc Service, detail sysinfo.Detail) *State {
	s := &State{detail: detail, cx: cx, ctx: cx.Context(), svc: svc,
		span: core.NewSignal(cx, windowSeconds), cursor: core.NewSignal(cx, -1.0),
		Samples: core.NewSignalFunc[[]sysinfo.Vitals](cx, nil, nil),
		Info:    core.NewSignalFunc[*sysinfo.SystemInfo](cx, nil, nil),
		Failed:  core.NewSignal(cx, false),
	}
	async.Do(cx, s.ctx, func(ctx context.Context) (sysinfo.SystemInfo, error) { return svc.Info(ctx), nil },
		func(info sysinfo.SystemInfo, _ error) { s.Info.Set(&info) })
	_, shared := svc.(sysinfo.MetricsWatcher)
	if values := kit.HardwareValuesKey.Use(cx); values != nil && !shared {
		cx.Effect(func() {
			if v := s.Latest(); v != nil {
				values.Set(hardwareValues(cx, v))
			}
		})
		cx.Cleanup(func() { values.Set(nil) })
	}
	if w := cx.CurrentWindow(); w != nil && shared {
		cx.Effect(func() {
			if w.Visible() {
				s.Failed.Set(false)
				s.start()
			} else if s.cancel != nil {
				s.watch++
				s.cancel()
				s.cancel = nil
			}
		})
	} else {
		s.start()
	}
	return s
}

// Latest returns the newest sample, nil before the first; reading it subscribes.
func (s *State) Latest() *sysinfo.Vitals {
	samples := s.Samples.Get()
	if len(samples) == 0 {
		return nil
	}
	return &samples[len(samples)-1]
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

func hardwareValues(cx *core.Scope, v *sysinfo.Vitals) kit.HardwareValues {
	out := kit.HardwareValues{}
	if v.CPU != nil {
		out[nav.CPU] = kit.HardwareReading{Label: "", Value: FormatPercent(v.CPU.Percent)}
	}
	if v.GPU != nil {
		out[nav.GPU] = kit.HardwareReading{Label: "", Value: FormatPercent(v.GPU.UtilizationPercent)}
	}
	if v.Memory != nil {
		out[nav.Memory] = kit.HardwareReading{Label: "", Value: FormatPercent(v.Memory.Percent)}
	}
	if v.Disk != nil && v.Disk.Total > 0 {
		out[nav.Disk] = kit.HardwareReading{Label: "", Value: FormatPercent(DiskUsedPercent(*v.Disk))}
	}
	if v.Network != nil {
		out[nav.Network] = kit.HardwareReading{Label: locales.For(cx).NetworkCombined(), Value: strings.Replace(FormatRate(v.Network.DownloadPerSec+v.Network.UploadPerSec), " ", "", 1)}
	}
	if b := v.Battery; b != nil && b.Present {
		out[nav.Energy] = kit.HardwareReading{Label: locales.For(cx).CardBattery(), Value: FormatPercent(b.Percent)}
	} else if b != nil && b.SystemWatts != nil {
		out[nav.Energy] = kit.HardwareReading{Label: locales.For(cx).InputShort(), Value: fmt.Sprintf("%.0f W", *b.SystemWatts)}
	} else if temp, ok := v.CPUHeat(); ok {
		out[nav.Energy] = kit.HardwareReading{Label: locales.For(cx).HeatShort(), Glyph: "thermometer", Value: fmt.Sprintf("CPU %.0f°", temp)}
	}
	return out
}

// WatchSidebar keeps navigation current independently of the mounted page.
// The shared sampler only needs counters while the window is visible.
func WatchSidebar(cx *core.Scope) {
	svc, ok := DepsKey.Use(cx).Sysinfo.(sysinfo.MetricsWatcher)
	values := kit.HardwareValuesKey.Use(cx)
	if !ok || values == nil {
		return
	}
	w := cx.CurrentWindow()
	var stop context.CancelFunc
	cx.Effect(func() {
		if stop != nil {
			stop()
			stop = nil
		}
		if w != nil && !w.Visible() {
			return
		}
		ctx, cancel := context.WithCancel(cx.Context())
		stop = cancel
		batch := async.NewBatch(cx, sampleEvery, func(vs []sysinfo.Vitals) {
			if ctx.Err() == nil && len(vs) > 0 {
				values.Set(hardwareValues(cx, &vs[len(vs)-1]))
			}
		})
		go func() {
			defer batch.Flush()
			svc.WatchMetrics(ctx, func() sysinfo.Detail { return sysinfo.WithGPU }, func(v sysinfo.Vitals) error { batch.Send(v); return ctx.Err() })
		}()
	})
}
