package health

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/execx/execxtest"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit/kittest"
	"spruce/apps/spruce/internal/ui/kit/table"
	"spruce/apps/spruce/internal/ui/kit/table/tabletest"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/healthfake"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
	"spruce/apps/spruce/internal/ui/testlang"
)

// connectionsPage is the 连接 page of a machine whose connections show sets, with the names of the addresses looked up in asked.
func connectionsPage(t *testing.T, asked *[]string, opts ...nsgotest.Option) (a *nsgotest.App, show func(list ...sysinfo.Connection)) {
	svc := &healthfake.Service{}
	var now *core.Signal[connections]
	a = testlang.Start(t, func(cx *core.Scope) core.Node {
		nav.Key.Provide(cx, nav.NewNavigator(cx, nav.Connections))
		Provide(cx, Deps{Sysinfo: svc, Runner: execxtest.New()})
		now = core.NewSignalFunc(cx, connections{}, nil)
		return translated(newConnectionList(cx, NewState(cx, svc), now.Get, func(_ context.Context, host string) ([]string, error) {
			*asked = append(*asked, host)
			return []string{"host-of-" + host + "."}, nil
		}).page)
	}, append([]nsgotest.Option{nsgotest.Size(1052, 820), macDesktop}, opts...)...)
	a.WaitUntil(5*time.Second, func() bool { _, ok := svc.Watches(); return ok })
	svc.Send(healthfake.Sample(time.Now()))
	a.WaitUntil(5*time.Second, func() bool { a.Advance(50 * time.Millisecond); return !a.Find("id:pause").Props.Disabled })
	return a, func(list ...sysinfo.Connection) {
		a.Post(func() { now.Set(connections{rows: list, status: pollDone}) })
		a.Settle()
	}
}

func connectionID(c sysinfo.Connection) string {
	return fmt.Sprintf("%d %s %s %s", c.PID, c.Protocol, c.Local, c.Remote)
}

// A list read again can put a row before the one held: the press stays with its connection. An address is looked up only when the user asks for it.
func TestPressStaysOnItsConnection(t *testing.T) {
	var asked []string
	held := sysinfo.Connection{PID: 7, App: "Editor", Protocol: "TCP4", Local: "10.0.0.2:5000", Remote: "192.0.2.7:443", State: "Established", Traffic: &sysinfo.NetCount{Received: 2000}}
	added := sysinfo.Connection{PID: 6, App: "Browser", Protocol: "TCP4", Local: "10.0.0.2:5001", Remote: "192.0.2.6:443"}
	a, show := connectionsPage(t, &asked)
	show(held)
	row := "id:" + table.RowTestID(connectionTableID, connectionID(held))
	a.WaitFor(row, 5*time.Second)
	finger := a.Touch(row, core.Point{X: 40, Y: 12})
	next := held
	next.Traffic = &sysinfo.NetCount{Received: 5000}
	show(added, next)
	finger.Lift()
	a.WaitFor(`id:connection-inspector >> text:"Editor"`, time.Second)
	a.WaitFor("id:"+table.RowTestID(connectionTableID, connectionID(added)), time.Second)
	a.WaitFor("id:connection-inspector >> text:/"+FormatBytes(5000)+"/", time.Second)
	if len(asked) != 0 {
		t.Fatalf("looked up %q unasked", asked)
	}
	a.Press("id:connection-lookup")
	a.WaitFor("id:connection-inspector >> text:host-of-192.0.2.7", time.Second)
	if !slices.Equal(asked, []string{"192.0.2.7"}) {
		t.Fatalf("looked up %q, pressed 192.0.2.7", asked)
	}
	a.Find("id:" + connectionTableID + " >> text:host-of-192.0.2.7:443")

	// A search finds the name too, and a closed connection keeps what was known of it.
	a.Type("id:connection-search", "host-of")
	a.WaitForGone("id:"+table.RowTestID(connectionTableID, connectionID(added)), time.Second)
	a.Clear("id:connection-search")
	show(added)
	a.WaitFor("id:connection-inspector >> text:连接已关闭", time.Second)
	a.Find("id:connection-inspector >> text:/" + FormatBytes(5000) + "/")
	a.RightClick("id:" + table.RowTestID(connectionTableID, connectionID(added)))
	a.ChoosePopup("拷贝远程地址")
	if a.Clipboard != added.Remote {
		t.Errorf("clipboard %q", a.Clipboard)
	}
}

func TestConnectionsPause(t *testing.T) {
	var asked []string
	first := sysinfo.Connection{PID: 7, App: "Editor", Protocol: "TCP4", Local: "10.0.0.2:5000", Remote: "192.0.2.7:443", Traffic: &sysinfo.NetCount{Received: 2000}}
	rows := []sysinfo.Connection{first, first, {PID: 8, App: "Server", Protocol: "TCP4", Local: "*:80", Remote: "*:*", State: "Listen"}}
	a, show := connectionsPage(t, &asked)
	show(rows...)
	a.WaitFor(`text:"3 个连接 · 2 个进程"`, 5*time.Second)
	a.WaitFor("id:"+connectionTableID+" >> text:监听中", time.Second)
	if texts := tabletest.Texts(tabletest.Row(t, a, connectionTableID, connectionID(rows[2]))); !slices.Contains(texts, "监听 *:80") || !slices.Contains(texts, "监听中") {
		t.Errorf("a listening socket reads %q", texts)
	}
	a.Press("id:pause")
	show()
	a.Find("id:" + table.RowTestID(connectionTableID, connectionID(first)))
	a.Find("id:" + table.RowTestID(connectionTableID, connectionID(first)+" 1"))
	a.Press("id:pause")
	a.WaitForGone("id:"+table.RowTestID(connectionTableID, connectionID(first)), time.Second)
	a.Find("text:没有匹配项")
}

func TestSortConnections(t *testing.T) {
	m := locales.In("en")
	rows := []connectionRow{
		{Connection: sysinfo.Connection{PID: 1, App: "b", Latency: "12.5 ms"}, Rate: &sysinfo.NetworkIO{DownloadPerSec: 3}},
		{Connection: sysinfo.Connection{PID: 2, App: "a"}},
		{Connection: sysinfo.Connection{PID: 3, App: "C", Latency: "9 ms"}, Rate: &sysinfo.NetworkIO{DownloadPerSec: 7}},
	}
	for _, tc := range []struct {
		by   table.Sort
		want []int32
	}{{table.Sort{Key: string(colName)}, []int32{2, 1, 3}}, {table.Sort{Key: colLatency}, []int32{3, 1, 2}}, {table.Sort{Key: colLatency, Descending: true}, []int32{1, 3, 2}}, {table.Sort{Key: colDownload, Descending: true}, []int32{3, 1, 2}}} {
		sortConnections(m, rows, tc.by)
		if got := []int32{rows[0].PID, rows[1].PID, rows[2].PID}; !slices.Equal(got, tc.want) {
			t.Errorf("%+v: %v, want %v", tc.by, got, tc.want)
		}
	}
	for state, want := range map[string]string{"Established": "Connected", "ESTABLISHED": "Connected", "LISTEN": "Listening", "TIME_WAIT": "Closing", "CloseWait": "Closing", "SynSent": "Connecting", "NONE": "", "Odd": "Odd"} {
		if got := stateText(m, state); got != want {
			t.Errorf("%s reads %q, want %q", state, got, want)
		}
	}
}

func TestConnectionsFit(t *testing.T) {
	var asked []string
	rows := []sysinfo.Connection{{PID: 91827, App: "A program with a rather long name", Protocol: "TCP6", Local: "[2001:db8:1:2:3:4:5:6]:50000", Remote: "[2001:db8:1:2:3:4:5:7]:443", State: "Established", Interface: "utun4", Latency: "1234.5 ms",
		Service: "HTTPS", Traffic: &sysinfo.NetCount{Received: 123e9, Sent: 45e9}}}
	a, show := connectionsPage(t, &asked, nsgotest.Size(mainArea, 680), nsgotest.Locale("en-XA"))
	show(rows...)
	row := "id:" + table.RowTestID(connectionTableID, connectionID(rows[0]))
	a.WaitFor(row, 5*time.Second)
	kittest.Fits(t, a, "id:connections-page", mainArea)
	a.Press(row)
	a.WaitFor("id:connection-inspector", time.Second)
	kittest.Fits(t, a, "id:connections-page", mainArea)
}

// The page reads the connections with the system's tool, and says so when it fails.
func TestConnectionsOfTheSystem(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("reads nettop")
	}
	var fail atomic.Bool
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		nav.Key.Provide(cx, nav.NewNavigator(cx, nav.Connections))
		Provide(cx, Deps{Sysinfo: &healthfake.Service{}, Runner: runner(func(context.Context, execx.Command) (execx.Output, error) {
			if fail.Load() {
				return execx.Output{}, context.DeadlineExceeded
			}
			return execx.Output{Stdout: []byte(",interface,state,bytes_in,bytes_out,rtt_avg,\nEditor.71,,,200,100,,\ntcp4 192.0.2.10:5042<->192.0.2.1:443,en0,Established,102,80,2.3 ms,\n")}, nil
		})})
		return ConnectionsPage(cx)
	}, nsgotest.Size(1052, 820))
	a.WaitFor("id:"+connectionTableID+" >> text:192.0.2.1:443", 5*time.Second)
	a.Press("id:" + connectionTableID + " >> text:192.0.2.1:443")
	a.WaitFor("id:connection-inspector", time.Second)
	fail.Store(true)
	a.Advance(trafficEvery + 100*time.Millisecond)
	a.WaitFor("id:"+connectionTableID+" >> text:"+locales.In("zh-Hans").PollFailed(), 5*time.Second)
	if a.Exists("text:连接已关闭") {
		t.Error("a list that could not be read closed the connection")
	}
}

type runner func(context.Context, execx.Command) (execx.Output, error)

func (r runner) Run(ctx context.Context, cmd execx.Command) (execx.Output, error) { return r(ctx, cmd) }
