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

// How long the feed waits between two reads: each costs the system's tool about a third of a second of a core, so a page that shows the traffic beside other figures reads it less often.
const (
	trafficEvery      = 2 * time.Second
	trafficEverySlow  = 5 * time.Second
	trafficGapOverrun = MaxSampleGap - trafficEvery
)

// One read serves the network page, the process and connection lists and the popover.
// The last viewer leaving discards the rate baseline and socket addresses.
type trafficFeed struct {
	// viewers are all who look, and eager those who want every read.
	viewers, eager int
	active         *core.Signal[bool]
	snapshot       *core.Signal[sysinfo.TrafficSnapshot]
	rates          *core.Signal[map[int32]sysinfo.NetworkIO]
	// links are the rates of single connections.
	links  *core.Signal[map[sysinfo.ConnectionKey]sysinfo.NetworkIO]
	status *core.Signal[pollStatus]
}

var trafficKey = core.NewKey[*trafficFeed]("spruce.traffic", nil)

func newTrafficFeed(cx *core.Scope, runner execx.Runner) *trafficFeed {
	f := &trafficFeed{
		active:   core.NewSignal(cx, false),
		snapshot: core.NewSignalFunc(cx, sysinfo.TrafficSnapshot{}, nil),
		rates:    core.NewSignalFunc[map[int32]sysinfo.NetworkIO](cx, nil, nil),
		links:    core.NewSignalFunc[map[sysinfo.ConnectionKey]sysinfo.NetworkIO](cx, nil, nil),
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
		wait := trafficEvery
		var sample func()
		sample = func() {
			async.Do(scope, ctx, func(ctx context.Context) (sysinfo.TrafficSnapshot, error) {
				return sysinfo.Connections(ctx, runner)
			}, func(s sysinfo.TrafficSnapshot, err error) {
				if err != nil {
					f.status.Set(pollFailed)
					f.rates.Set(nil)
					f.links.Set(nil)
					prev = sysinfo.TrafficSnapshot{}
				} else {
					f.status.Set(pollDone)
					if !prev.At.IsZero() && s.At.Sub(prev.At) <= wait+trafficGapOverrun {
						f.rates.Set(s.Rates(prev))
						f.links.Set(s.ConnectionRates(prev))
					} else {
						f.rates.Set(nil)
						f.links.Set(nil)
					}
					prev = s
				}
				f.snapshot.Set(s)
				if wait = trafficEverySlow; f.eager > 0 || f.rates.GetUntracked() == nil {
					wait = trafficEvery
				}
				scope.AfterFunc(wait, sample)
			})
		}
		sample()
	})
	return f
}

// watchTraffic keeps the feed reading while cx's window shows, at the pace of the most eager of its viewers.
func watchTraffic(cx *core.Scope, runner execx.Runner, eager bool) *trafficFeed {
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
		if eager {
			f.eager++
		}
		f.active.Set(true)
		cx.Cleanup(func() {
			f.viewers--
			if eager {
				f.eager--
			}
			if f.viewers == 0 {
				f.active.Set(false)
				f.snapshot.Set(sysinfo.TrafficSnapshot{})
				f.rates.Set(nil)
				f.links.Set(nil)
				f.status.Set(pollReading)
			}
		})
	})
	return f
}

// TrafficRates delivers deltas only after two successful visible samples.
func TrafficRates(cx *core.Scope, runner execx.Runner) func() (map[int32]sysinfo.NetworkIO, string) {
	f := watchTraffic(cx, runner, true)
	return func() (map[int32]sysinfo.NetworkIO, string) {
		rates, status := f.rates.Get(), f.status.Get().text(locales.For(cx))
		if status == "" && rates == nil {
			status = locales.For(cx).Measuring()
		}
		return rates, status
	}
}
