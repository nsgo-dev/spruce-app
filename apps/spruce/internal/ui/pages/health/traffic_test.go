package health

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/sysinfo"
)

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
