package health

import (
	"context"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/async"
)

// One read serves the network page, the connection list and the popover.
// The last viewer leaving discards the rate baseline and socket addresses.
type trafficFeed struct {
	viewers  int
	active   *core.Signal[bool]
	snapshot *core.Signal[sysinfo.TrafficSnapshot]
	rates    *core.Signal[map[int32]sysinfo.NetworkIO]
	status   *core.Signal[pollStatus]
}

var trafficKey = core.NewKey[*trafficFeed]("spruce.traffic", nil)

func newTrafficFeed(cx *core.Scope, runner execx.Runner) *trafficFeed {
	f := &trafficFeed{
		active:   core.NewSignal(cx, false),
		snapshot: core.NewSignalFunc(cx, sysinfo.TrafficSnapshot{}, nil),
		rates:    core.NewSignalFunc[map[int32]sysinfo.NetworkIO](cx, nil, nil),
		status:   core.NewSignal(cx, pollReading),
	}
	cx.Effect(func() {
		if !f.active.Get() {
			return
		}
		if runner == nil {
			f.status.Set(pollNone)
			return
		}
		scope := cx.Child()
		ctx := scope.Context()
		var prev sysinfo.TrafficSnapshot
		var sample func()
		sample = func() {
			async.Do(scope, ctx, func(ctx context.Context) (sysinfo.TrafficSnapshot, error) {
				return sysinfo.Connections(ctx, runner)
			}, func(s sysinfo.TrafficSnapshot, err error) {
				if err != nil {
					f.status.Set(pollFailed)
					f.rates.Set(nil)
					prev = sysinfo.TrafficSnapshot{}
				} else {
					f.status.Set(pollDone)
					if !prev.At.IsZero() && s.At.Sub(prev.At) <= MaxSampleGap {
						f.rates.Set(s.Rates(prev))
					} else {
						f.rates.Set(nil)
					}
					prev = sysinfo.TrafficSnapshot{At: s.At, Totals: s.Totals}
				}
				f.snapshot.Set(s)
				scope.AfterFunc(2*time.Second, sample)
			})
		}
		sample()
	})
	return f
}

func watchTraffic(cx *core.Scope, runner execx.Runner) *trafficFeed {
	f := trafficKey.Use(cx)
	if f == nil {
		f = newTrafficFeed(cx, runner)
	}
	w := cx.CurrentWindow()
	cx.Effect(func() {
		if w != nil && !w.Visible() {
			return
		}
		f.viewers++
		f.active.Set(true)
		cx.Cleanup(func() {
			f.viewers--
			if f.viewers == 0 {
				f.active.Set(false)
				f.snapshot.Set(sysinfo.TrafficSnapshot{})
				f.rates.Set(nil)
				f.status.Set(pollReading)
			}
		})
	})
	return f
}

// TrafficRates delivers deltas only after two successful visible samples.
func TrafficRates(cx *core.Scope, runner execx.Runner) func() (map[int32]sysinfo.NetworkIO, string) {
	f := watchTraffic(cx, runner)
	return func() (map[int32]sysinfo.NetworkIO, string) {
		rates, status := f.rates.Get(), f.status.Get().text(locales.For(cx))
		if status == "" && rates == nil {
			status = locales.For(cx).Measuring()
		}
		return rates, status
	}
}
