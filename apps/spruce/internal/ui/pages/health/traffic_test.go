package health

import (
	"context"
	"errors"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/sysinfo"
)

// The rates need two reads: the second follows the first at once, and every other at the pace of the viewers.
func TestTrafficPace(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("reads nettop")
	}
	for _, c := range []struct {
		name  string
		eager bool
		// fails is how many reads fail before the first that does not.
		fails int32
		waits []time.Duration
	}{
		{"eager", true, 0, []time.Duration{trafficFirst, trafficEvery, trafficEvery}},
		{"slow", false, 0, []time.Duration{trafficFirst, trafficEverySlow, trafficEverySlow}},
		{"after errors", false, 2, []time.Duration{trafficEvery, trafficEvery, trafficFirst, trafficEverySlow}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var reads atomic.Int32
			var feed *trafficFeed
			shown := 0
			a := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				Provide(cx, Deps{Runner: runner(func(context.Context, execx.Command) (execx.Output, error) {
					if reads.Add(1) <= c.fails {
						return execx.Output{}, errors.New("no nettop")
					}
					return execx.Output{Stdout: []byte(",state,bytes_in,bytes_out,rtt_avg,\nEditor.71,,200,100,,\n")}, nil
				})})
				feed = watchTraffic(cx, nil, c.eager)
				cx.Effect(func() { feed.snapshot.Get(); shown++ })
				return core.View{}
			})
			// The clock stands still while a read is under way, unlike in WaitUntil.
			read := func(n int) {
				t.Helper()
				for deadline := time.Now().Add(20 * time.Second); shown < n+1; time.Sleep(time.Millisecond) {
					if time.Now().After(deadline) {
						t.Fatalf("read %d did not come", n)
					}
					a.Settle()
				}
			}
			read(1)
			for i, wait := range c.waits {
				a.Advance(wait - time.Millisecond)
				if n := int(reads.Load()); n != i+1 {
					t.Fatalf("%d reads before the wait of %v is over, want %d", n, wait, i+1)
				}
				a.Advance(time.Millisecond)
				read(i + 2)
				if got, want := feed.rates.GetUntracked() != nil, i+1 > int(c.fails); got != want {
					t.Errorf("rates after read %d: %v, want %v", i+2, got, want)
				}
			}
		})
	}
}

func TestSharedTrafficLifetime(t *testing.T) {
	var first, second *trafficFeed
	var page, panel *core.Signal[bool]
	a := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		Provide(cx, Deps{})
		page, panel = core.NewSignal(cx, true), core.NewSignal(cx, true)
		return core.View{Children: []core.Node{
			core.Show{When: page.Get, Then: func(cx *core.Scope) core.Node { first = watchTraffic(cx, nil, false); return core.View{} }},
			core.Show{When: panel.Get, Then: func(cx *core.Scope) core.Node { second = watchTraffic(cx, nil, false); return core.View{} }},
		}}
	})
	a.Settle()
	if first == nil || second != first || first.viewers != 2 {
		t.Fatal("expected one feed with two observers")
	}
	a.Post(func() { first.snapshot.Set(sysinfo.TrafficSnapshot{At: time.Now()}); page.Set(false) })
	a.Settle()
	if second.viewers != 1 || second.snapshot.GetUntracked().At.IsZero() {
		t.Fatal("lost the remaining observer's data")
	}
	a.Post(func() { panel.Set(false) })
	a.Settle()
	if second.viewers != 0 || second.active.GetUntracked() || !second.snapshot.GetUntracked().At.IsZero() {
		t.Fatal("retained traffic after last observer")
	}
}
