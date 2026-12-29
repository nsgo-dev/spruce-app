package health

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/healthfake"
)

func TestGroupSortAndFilter(t *testing.T) {
	list := healthfake.Sample(time.Now()).Processes.TopCPU
	list = append(list, sysinfo.ProcessUsage{PID: 22, Name: "Safari", Memory: list[0].Memory, Command: "WebKit"})
	rows := processRows(list, "", true, order{column: "内存"})
	if len(rows) != 2 || rows[0].PID != 0 || rows[0].Count != 2 || *rows[0].Memory != 4100000000 || *list[1].Memory != 1000000000 {
		t.Fatal(rows)
	}
	if r := processRows(list, "webkit", false, order{}); len(r) != 1 || r[0].PID != 22 {
		t.Fatal(r)
	}
	if r := processRows(list, "", false, order{"CPU", true}); r[0].PID != 90 || r[2].PID != 22 {
		t.Fatal(r)
	}
	if a, b := pageBounds(13, 42); a != 12 || b != 13 {
		t.Fatal(a, b)
	}
}

func TestInspectorConfirmsOnlyTheSelectedIdentity(t *testing.T) {
	svc := &healthfake.Service{}
	var calls atomic.Int32
	a := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		nav.Key.Provide(cx, nav.NewNavigator(cx, nav.Processes))
		Provide(cx, Deps{Sysinfo: svc, Quit: func(_ context.Context, p sysinfo.ProcessUsage, force bool) error {
			if !force || p.PID != 918273 || p.Created != 10 {
				t.Errorf("bad target %+v", p)
			}
			calls.Add(1)
			return nil
		}})
		return ProcessesPage(cx)
	}, nsgotest.Size(1052, 820))
	a.WaitUntil(5*time.Second, func() bool { _, ok := svc.Watches(); return ok })
	sample := healthfake.Sample(time.Now())
	proc := sysinfo.ProcessUsage{PID: 918273, Created: 10, Executable: "/app", Name: "Editor"}
	sample.Processes.All = []sysinfo.ProcessUsage{proc}
	svc.Send(sample)
	a.WaitUntil(5*time.Second, func() bool { a.Advance(50 * time.Millisecond); return a.Exists("id:process-918273") })
	a.Press("id:process-918273")
	a.WaitFor("id:process-inspector", time.Second)
	a.Press("id:quit-process")
	a.Press("id:confirm-cancel")
	if calls.Load() != 0 {
		t.Fatal("cancel sent a request")
	}
	a.Press("id:force-quit-process")
	a.Press("id:confirm-ok")
	a.WaitUntil(5*time.Second, func() bool { return calls.Load() == 1 && a.Exists("text:已发送强制退出请求") })
	a.Press("id:force-quit-process")
	proc.Created++
	next := healthfake.Sample(sample.At.Add(time.Second))
	next.Processes.All = []sysinfo.ProcessUsage{proc}
	svc.Send(next)
	a.WaitUntil(5*time.Second, func() bool { a.Advance(50 * time.Millisecond); return a.Exists("text:进程已退出或无法读取") })
	a.Press("id:confirm-ok")
	a.Settle()
	if calls.Load() != 1 {
		t.Fatal("reused PID was targeted")
	}
}
