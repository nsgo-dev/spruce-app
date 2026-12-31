package health

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/execx/execxtest"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/kit/kittest"
	"spruce/apps/spruce/internal/ui/kit/table"
	"spruce/apps/spruce/internal/ui/kit/table/tabletest"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health/healthfake"
	"spruce/apps/spruce/internal/ui/testlang"
)

func TestGroupSortAndFilter(t *testing.T) {
	list := healthfake.Sample(time.Now()).Processes.TopCPU
	list = append(list, sysinfo.ProcessUsage{PID: 22, Name: "Safari", Memory: list[0].Memory, Command: "WebKit"})
	down := func(by column) processOrder { return processOrder{by: by, descending: true} }
	rows := byApp(list, nil, nil, down(colMemory))
	if len(rows) != 2 || rows[0].PID != 0 || rows[0].Count != 2 || *rows[0].Memory != 4100000000 || *list[1].Memory != 1000000000 {
		t.Fatal(rows)
	}
	if rows[0].Created != 0 || rows[0].Key != appKey("Safari") || rows[1].Key != processKey(list[0]) {
		t.Fatalf("an app reads as one of its processes: %+v", rows)
	}
	if r := matching(list, " WebKit "); len(r) != 1 || r[0].PID != 22 {
		t.Fatal(r)
	}
	// What is unknown stays last, whichever way the rows go.
	for _, o := range []processOrder{{by: colCPU}, down(colCPU)} {
		if r := eachProcess(list, nil, o); r[2].PID != 22 || (r[0].PID == 90) == o.descending {
			t.Fatal(o, r)
		}
	}
	// The kernel is PID 0, which an app's row has too.
	open := byApp(list, map[int32]sysinfo.NetworkIO{0: {DownloadPerSec: 900}, 22: {DownloadPerSec: 5}, 90: {UploadPerSec: 2}}, map[string]bool{appKey("Safari"): true, appKey("Gone"): true}, down(colMemory))
	if len(open) != 4 || !open[1].Under || !open[2].Under || open[1].PID != 22 || open[2].PID != 90 || open[0].Net == nil || *open[0].Net != (sysinfo.NetworkIO{DownloadPerSec: 5, UploadPerSec: 2}) {
		t.Fatalf("%+v", open)
	}
}

func TestPollRestsWhileTheWindowIsOutOfSight(t *testing.T) {
	var reads atomic.Int32
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		Provide(cx, Deps{Sysinfo: &healthfake.Service{}, Runner: execxtest.New()})
		get := poll(cx, time.Second, func(context.Context) (int32, error) { return reads.Add(1), nil })
		return core.View{TestID: "read", Children: []core.Node{core.Text{ContentFunc: func() string { n, _ := get(); return fmt.Sprint(n) }}}}
	})
	a.WaitFor("id:read >> text:1", 5*time.Second)
	a.SetEnvironment(core.Environment{Minimized: true})
	a.Advance(10 * time.Second)
	a.Find("id:read >> text:1")
	if n := reads.Load(); n != 1 {
		t.Errorf("%d reads while nobody can see them", n)
	}
	a.SetEnvironment(core.Environment{})
	a.WaitFor("id:read >> text:2", 5*time.Second)
}

func TestProcessFigures(t *testing.T) {
	for want, got := range map[string]string{"0": powerText(0.0001), "63 mW": powerText(0.0634), "1.00 W": powerText(0.9996), "14.20 W": powerText(14.2),
		"0:04.69": clockText(4690 * time.Millisecond), "18:01.25": clockText(18*time.Minute + 1250*time.Millisecond), "1:59:49": clockText(2*time.Hour - 11*time.Second), "0:59.99": clockText(time.Minute - time.Millisecond)} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	empty := processRow{ProcessUsage: sysinfo.ProcessUsage{PID: 9}}
	for _, by := range []column{colCPU, colMemory, colDisk, colNetwork, colEnergy, colThreads, colTime} {
		if got := rowText(empty, by); got != unknown {
			t.Errorf("an unknown %s reads %q", by, got)
		}
	}
	if rowText(empty, colPID) != "9" || rowText(processRow{Count: 2}, colPID) != "" {
		t.Error("the PID of a process and of an app")
	}
}

// macDesktop is where a table has its rows' menus.
var macDesktop = nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})

// processesPage is the 进程 page over svc.
func processesPage(t *testing.T, deps Deps, opts ...nsgotest.Option) (*nsgotest.App, func(selector string, list ...sysinfo.ProcessUsage)) {
	svc := &healthfake.Service{}
	deps.Sysinfo = svc
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		nav.Key.Provide(cx, nav.NewNavigator(cx, nav.Processes))
		provideStores(t, cx)
		Provide(cx, deps)
		return ProcessesPage(cx)
	}, append([]nsgotest.Option{nsgotest.Size(1052, 820), macDesktop}, opts...)...)
	a.WaitUntil(5*time.Second, func() bool { _, ok := svc.Watches(); return ok })
	at := time.Now()
	return a, func(selector string, list ...sysinfo.ProcessUsage) {
		t.Helper()
		at = at.Add(time.Second)
		v := healthfake.Sample(at)
		v.Processes.All = list
		svc.Send(v)
		a.WaitUntil(5*time.Second, func() bool { a.Advance(50 * time.Millisecond); return a.Exists(selector) })
	}
}

func processID(p sysinfo.ProcessUsage) string {
	return "id:" + table.RowTestID(processTableID, processKey(p))
}

func TestInspectorConfirmsOnlyTheSelectedIdentity(t *testing.T) {
	var calls atomic.Int32
	a, send := processesPage(t, Deps{Quit: func(_ context.Context, p sysinfo.ProcessUsage, force bool) error {
		if !force || p.PID != 918273 || p.Created != 10 {
			t.Errorf("bad target %+v", p)
		}
		calls.Add(1)
		return nil
	}})
	proc := sysinfo.ProcessUsage{PID: 918273, Created: 10, Executable: "/app", Name: "Editor"}
	send(processID(proc), proc)
	a.Press(processID(proc))
	a.WaitFor("id:process-inspector", time.Second)
	a.Press("id:quit-process")
	a.Press("id:confirm-cancel")
	if calls.Load() != 0 {
		t.Fatal("cancel sent a request")
	}
	a.Press("id:force-quit-process")
	a.Press("id:confirm-ok")
	a.WaitUntil(5*time.Second, func() bool { return calls.Load() == 1 && a.Exists("text:已发送强制退出请求") })
	// Paused, the page still shows the process that is gone, and does not quit the one that got its PID.
	a.Press("id:pause")
	a.Press("id:force-quit-process")
	next := proc
	next.Created++
	send("text:进程已退出或无法读取", next)
	if !a.Exists(processID(proc)) {
		t.Error("the paused table went on")
	}
	a.Press("id:confirm-ok")
	a.Settle()
	if calls.Load() != 1 {
		t.Fatal("reused PID was targeted")
	}
	a.Press("id:pause")
	a.WaitFor(processID(next), time.Second)
}

// The page follows a change of the language while it is open: what the user chose and the sampling stay, and the confirmations of a quit read in the new language.
func TestInspectorFollowsTheLanguage(t *testing.T) {
	svc := &healthfake.Service{}
	var scope *core.Scope
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		scope = cx
		nav.Key.Provide(cx, nav.NewNavigator(cx, nav.Processes))
		provideStores(t, cx)
		Provide(cx, Deps{Sysinfo: svc, Quit: func(context.Context, sysinfo.ProcessUsage, bool) error { return errors.New("refused") }})
		return ProcessesPage(cx)
	}, nsgotest.Size(1052, 820))
	a.WaitUntil(5*time.Second, func() bool { _, ok := svc.Watches(); return ok })
	sample := healthfake.Sample(time.Now())
	created := time.Date(2026, 11, 14, 21, 5, 7, 0, time.Local)
	editor := sysinfo.ProcessUsage{PID: 918273, Created: created.UnixMilli(), Executable: "/app", Name: "Editor"}
	sample.Processes.All = []sysinfo.ProcessUsage{editor, {PID: 918274, Parent: 918273, Created: created.UnixMilli(), Executable: "/helper", Name: "Helper"}}
	svc.Send(sample)
	a.WaitUntil(5*time.Second, func() bool { a.Advance(50 * time.Millisecond); return a.Exists(processID(editor)) })
	a.Press(processID(editor))
	a.WaitFor("id:process-inspector", time.Second)
	a.Find(`text:"启动于 11-14 21:05:07"`)
	a.Find("id:process-inspector >> text:/app")
	a.Find(`role:button "子进程 · Helper (918274)"`)
	a.Press("id:quit-process")
	a.Find(`text:"退出进程？"`)
	a.Press("id:confirm-cancel")

	a.Post(func() { scope.SetLocale("en") })
	a.WaitFor(`text:"Started Nov 14, 9:05:07 PM"`, time.Second)
	a.Find(`role:button "Child process · Helper (918274)"`)
	if n, open := svc.Watches(); n != 1 || !open {
		t.Errorf("the change of language watched again: %d, %v", n, open)
	}
	for id, title := range map[string]string{"quit-process": "Quit process?", "force-quit-process": "Force quit?"} {
		a.Press("id:" + id)
		a.WaitFor("id:"+id+"-dialog", time.Second)
		a.Find(`text:"` + title + `"`)
		a.Find("text:/This affects only this process of the current user. Unsaved work may be lost./")
		a.Press("id:confirm-cancel")
		a.WaitForGone("id:"+id+"-dialog", time.Second)
	}
	a.Press("id:quit-process")
	a.Press("id:confirm-ok")
	a.WaitFor(`text:"The action failed. Check who owns the process, your permissions, or the state of its window."`, 5*time.Second)
	// Back in Chinese the same process is still selected.
	a.Post(func() { scope.SetLocale("zh-Hans") })
	a.WaitFor(`role:button "子进程 · Helper (918274)"`, time.Second)
}

// A sample can put a row before the one held: the press stays with the row it began on, in the table and among the relatives.
func TestPressStaysOnItsProcess(t *testing.T) {
	a, send := processesPage(t, Deps{})
	ten, five := 10.0, 5.0
	parent := sysinfo.ProcessUsage{PID: 70, Created: 10, Executable: "/app", Name: "Editor", CPUPercent: &five}
	helper := sysinfo.ProcessUsage{PID: 71, Parent: 70, Created: 20, Executable: "/helper", Name: "Helper", CPUPercent: &ten}
	added := sysinfo.ProcessUsage{PID: 72, Parent: 70, Created: 30, Executable: "/added", Name: "Added", CPUPercent: &ten}
	send(processID(parent), helper, parent)
	finger := a.Touch(processID(parent), core.Point{X: 40, Y: 12})
	send("id:processes-page", added, helper, parent)
	a.Advance(100 * time.Millisecond)
	if a.Exists(processID(added)) {
		t.Error("a row came in under the pointer")
	}
	finger.Lift()
	a.WaitFor("id:process-inspector >> text:/PID 70/", time.Second)
	a.WaitFor(processID(added), time.Second)

	send(processID(helper), helper, parent)
	a.WaitForGone(processID(added), time.Second)
	finger = a.Touch("role:button /子进程.*71/", core.Point{X: 10, Y: 8})
	send(processID(added), added, helper, parent)
	finger.Lift()
	a.WaitFor("id:process-inspector >> text:/PID 71/", time.Second)
}

// An app opens to its processes, and only those can be quit.
func TestProcessesByApp(t *testing.T) {
	// Both run off the UI's goroutine.
	var mu sync.Mutex
	var quit []int32
	var shown []string
	quits := func() []int32 { mu.Lock(); defer mu.Unlock(); return slices.Clone(quit) }
	a, send := processesPage(t, Deps{
		Reveal: func(_ context.Context, path string) error {
			mu.Lock()
			defer mu.Unlock()
			shown = append(shown, path)
			return nil
		},
		Quit: func(_ context.Context, p sysinfo.ProcessUsage, force bool) error {
			mu.Lock()
			defer mu.Unlock()
			quit = append(quit, p.PID)
			return nil
		}})
	ten, five := 10.0, 5.0
	main := sysinfo.ProcessUsage{PID: 70, Created: 10, Executable: "/Applications/Editor.app/Contents/MacOS/Editor", Name: "Editor", Command: "Editor", CPUPercent: &five}
	helper := sysinfo.ProcessUsage{PID: 71, Parent: 70, Created: 20, Executable: "/Applications/Editor.app/Contents/Frameworks/Editor Helper", Name: "Editor", Command: "Editor Helper", CPUPercent: &ten}
	system := sysinfo.ProcessUsage{PID: 1, Created: 1, Executable: "/sbin/launchd", Name: "launchd", Command: "launchd"}
	app := table.RowTestID(processTableID, appKey("Editor"))
	send("id:"+app, main, helper, system)
	if a.Exists(processID(main)) {
		t.Error("the app is open")
	}
	if texts := tabletest.Texts(tabletest.Row(t, a, processTableID, appKey("Editor"))); !slices.Contains(texts, "15.0") {
		t.Errorf("the app's row reads %q", texts)
	}
	a.Press("id:" + app)
	a.WaitFor("id:process-inspector", time.Second)
	if a.Exists("id:force-quit-process") {
		t.Error("an app can be forced to quit, which only one process should be")
	}
	a.Press("id:quit-process")
	a.WaitFor("id:quit-process-dialog >> text:/Editor   ·   PID 70/", time.Second)
	a.Find("id:quit-process-dialog >> text:退出「Editor」？")
	a.Press("id:confirm-cancel")
	a.WaitForGone("id:quit-process-dialog", time.Second)
	a.RightClick("id:" + app)
	fileManager := "访达"
	if runtime.GOOS == "windows" {
		fileManager = "资源管理器"
	}
	a.ChoosePopup("在" + fileManager + "中显示")
	a.WaitUntil(time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return slices.Equal(shown, []string{"/Applications/Editor.app"})
	})

	a.Press("id:" + table.ToggleTestID(processTableID, appKey("Editor")))
	a.WaitFor(processID(helper), time.Second)
	a.RightClick(processID(helper))
	a.ChoosePopup("拷贝 PID")
	if a.Clipboard != "71" {
		t.Errorf("clipboard %q", a.Clipboard)
	}
	a.RightClick(processID(helper))
	a.ChoosePopup("退出进程…")
	a.WaitFor("id:quit-process-dialog >> text:/PID 71/", time.Second)
	if len(quits()) != 0 {
		t.Fatal("quit before the confirmation")
	}
	a.Press("id:confirm-ok")
	a.WaitUntil(time.Second, func() bool { return slices.Equal(quits(), []int32{71}) })

	// The first process of the system stays out of reach.
	a.Press(processID(system))
	a.WaitFor("id:process-inspector >> text:/PID 1/", time.Second)
	a.RightClick(processID(system))
	for _, item := range a.PopupMenu {
		if (item.Label == "退出进程…" || item.Label == "强制退出…") && !item.Disabled {
			t.Errorf("launchd's menu offers %s", item.Label)
		}
	}
	a.ClosePopup()
	if !a.Find("id:quit-process").Props.Disabled || !a.Find("id:force-quit-process").Props.Disabled {
		t.Error("launchd can be quit")
	}

	a.Press("id:process-separate")
	a.WaitForGone("id:"+app, time.Second)
	a.Type("id:process-search", "helper")
	a.WaitForGone(processID(main), time.Second)
	a.Find(processID(helper))
	a.Find("text:找到 1 个进程")
}

// What another page asks for shows whatever was searched for before: an app, sorted by what it was ranked by, or a process known by its PID and name, for which a search stands in once it is gone. The choices outlive the page.
func TestAPageOpensAnAppOrAProcess(t *testing.T) {
	svc := &healthfake.Service{}
	var n *nav.Navigator
	var shown *core.Signal[bool]
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		n = nav.NewNavigator(cx, nav.Processes)
		nav.Key.Provide(cx, n)
		provideStores(t, cx)
		Provide(cx, Deps{Sysinfo: svc})
		shown = core.NewSignal(cx, true)
		return core.Show{When: shown.Get, Then: ProcessesPage}
	}, nsgotest.Size(1052, 820), macDesktop)
	low, high := uint64(1e9), uint64(3e9)
	list := []sysinfo.ProcessUsage{
		{PID: 70, Created: 10, Name: "Editor", Command: "Editor", Memory: &low}, {PID: 71, Parent: 70, Created: 20, Name: "Editor", Command: "Editor Helper", Memory: &low},
		{PID: 80, Created: 10, Name: "Browser", Command: "Browser", Memory: &high},
	}
	at := time.Now()
	send := func(selector string) {
		t.Helper()
		a.WaitUntil(5*time.Second, func() bool {
			at = at.Add(time.Second)
			v := healthfake.Sample(at)
			v.Processes.All = list
			svc.Send(v)
			a.Advance(100 * time.Millisecond)
			return a.Exists(selector)
		})
	}
	app := "id:" + table.RowTestID(processTableID, appKey("Editor"))
	send(app)
	a.Type("id:process-search", "browser")
	a.WaitForGone(app, time.Second)

	a.Post(func() { n.GoApp("Editor", string(colMemory)) })
	a.WaitFor(app, time.Second)
	a.WaitFor("id:process-inspector", time.Second)
	if browser := a.Find(processID(list[2])); browser.WindowFrame().Origin.Y >= a.Find(app).WindowFrame().Origin.Y {
		t.Error("the list is not sorted by the memory")
	}

	a.Post(func() { n.GoProcess(sysinfo.ProcessUsage{PID: 71, Name: "Editor"}) })
	send(processID(list[1]))
	a.WaitFor("id:process-inspector >> text:/PID 71/", time.Second)

	a.Post(func() { shown.Set(false) })
	a.WaitForGone("id:processes-page", time.Second)
	a.Post(func() { shown.Set(true) })
	send(processID(list[1]))
	if !a.Exists("id:process-inspector >> text:/PID 71/") {
		t.Error("the page forgot its row")
	}

	a.Post(func() { n.GoProcess(sysinfo.ProcessUsage{PID: 99, Name: "Browser"}) })
	send(processID(list[2]))
	a.WaitForGone(app, time.Second)
	if got := a.Find("id:process-search").Text; got != "Browser" {
		t.Errorf("the search is %q", got)
	}
	if a.Exists("id:process-inspector") {
		t.Error("another process stands in for the one that is gone")
	}

	// The notification of an alert that is over knows the name alone.
	a.Post(func() { n.GoProcess(sysinfo.ProcessUsage{Name: "Editor"}) })
	a.WaitFor(app, time.Second)
	if got := a.Find("id:process-search").Text; got != "Editor" {
		t.Errorf("the search is %q for a process without its PID", got)
	}
}

func TestMainProcess(t *testing.T) {
	const bundle = "/Applications/Editor.app/Contents/"
	main := sysinfo.ProcessUsage{PID: 70, Created: 10, Name: "Editor", Executable: bundle + "MacOS/Editor"}
	helper := sysinfo.ProcessUsage{PID: 71, Parent: 70, Created: 20, Name: "Editor", Executable: bundle + "Frameworks/Editor Helper.app/Contents/MacOS/Editor Helper"}
	other := main
	other.PID = 72
	pid := func(p *sysinfo.ProcessUsage) int32 {
		if p == nil {
			return 0
		}
		return p.PID
	}
	for _, c := range []struct {
		name string
		goos string
		list []sysinfo.ProcessUsage
		want int32
	}{
		{"the app's own program", "darwin", []sysinfo.ProcessUsage{helper, main}, 70},
		{"two copies", "darwin", []sysinfo.ProcessUsage{main, other}, 0},
		{"helpers alone", "darwin", []sysinfo.ProcessUsage{helper}, 0},
		{"the one that started the others", "windows", []sysinfo.ProcessUsage{helper, main}, 70},
		{"none started the other", "windows", []sysinfo.ProcessUsage{main, other}, 0},
	} {
		if got := pid(mainProcess("Editor", c.list, c.goos)); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

// A page of over a thousand processes builds the rows in view, and reads each program's icon once.
func TestManyProcesses(t *testing.T) {
	var reads atomic.Int32
	a, send := processesPage(t, Deps{Icon: func(context.Context, string) string { reads.Add(1); return "" }})
	list := make([]sysinfo.ProcessUsage, 1500)
	for i := range list {
		cpu := float64(1500 - i)
		list[i] = sysinfo.ProcessUsage{PID: int32(i + 100), Created: 10, Executable: fmt.Sprintf("/bin/%d", i%1000), Name: fmt.Sprintf("tool%d", i), CPUPercent: &cpu}
	}
	rows := func() int { return len(a.Query("id:" + processTableID + " >> role:row")) }
	send(processID(list[0]), list...)
	if n := rows(); n == 0 || n > 80 {
		t.Errorf("%d rows are built", n)
	}
	a.Settle()
	first := reads.Load()
	if first == 0 || first > 80 {
		t.Errorf("%d icons were read for one screen", first)
	}
	for range 5 {
		send(processID(list[0]), list...)
	}
	a.Settle()
	if n := reads.Load(); n != first {
		t.Errorf("a refresh read %d icons again", n-first)
	}
}

func TestProgramIconsAreBounded(t *testing.T) {
	// The icons are read beside the test.
	var mu sync.Mutex
	reads := map[string]int{}
	var icons *programIcons
	newest, shown := fmt.Sprint(iconsKept+49), ""
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		Provide(cx, Deps{Sysinfo: &healthfake.Service{}})
		icons = newProgramIcons(cx)
		icons.reads = make(chan struct{}, 1)
		icons.load = func(_ context.Context, program string) string {
			mu.Lock()
			defer mu.Unlock()
			reads[program]++
			return "icon:" + program
		}
		cx.Effect(func() {
			icons.changed.Get()
			shown = icons.found[newest]
		})
		return core.Group{}
	})
	a.Post(func() {
		for i := range iconsKept + 50 {
			icons.url(fmt.Sprint(i))
			icons.url(fmt.Sprint(i))
		}
	})
	a.WaitUntil(5*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		// An icon comes to the page a little after it was read.
		return len(reads) == iconsKept+50 && shown != ""
	})
	a.Settle()
	a.Post(func() {
		mu.Lock()
		defer mu.Unlock()
		if len(icons.found) != iconsKept || len(icons.order) != iconsKept {
			t.Errorf("%d icons are kept", len(icons.found))
		}
		if url := icons.url(newest); url != "icon:"+newest || reads[newest] != 1 {
			t.Errorf("the newest icon is %q", url)
		}
	})
	a.Settle()
}

// mainArea is the smallest window beside the sidebar.
const mainArea = 960 - kit.SidebarWidth

// Longer texts fit in the smallest window with the inspector open.
func TestProcessesFit(t *testing.T) {
	a, send := processesPage(t, Deps{Quit: func(context.Context, sysinfo.ProcessUsage, bool) error { return nil }, Reveal: func(context.Context, string) error { return nil }},
		nsgotest.Size(mainArea, 680), nsgotest.Locale("en-XA"))
	cpu, memory, spent := 148.2, uint64(3.1e9), 100*time.Hour
	main := sysinfo.ProcessUsage{PID: 91827, Created: 10, Executable: "/Applications/Editor.app/Contents/MacOS/Editor", Name: "Editor", CPUPercent: &cpu, Memory: &memory, CPUTime: &spent, Threads: 1234, User: "someone", Disk: &sysinfo.DiskIO{ReadPerSec: 1e9}, Watts: &cpu}
	helper := main
	helper.PID, helper.Parent, helper.Created = 91828, 91827, 20
	helper.Name = "Helper"
	send(processID(main), main, helper)
	kittest.Fits(t, a, "id:page-header", mainArea)
	kittest.Fits(t, a, "id:"+processTableID, mainArea)
	a.Press(processID(main))
	a.WaitFor("id:process-inspector", time.Second)
	kittest.Fits(t, a, "id:processes-page", mainArea)
}
