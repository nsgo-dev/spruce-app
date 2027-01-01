package main

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/engine/uninstall"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health"
	"spruce/apps/spruce/internal/ui/pages/health/healthfake"
	"spruce/apps/spruce/internal/ui/shell"
	"spruce/apps/spruce/internal/ui/store/storefake"
)

// busyMac is a sample of a Mac with n processes: apps with their helpers, tools and the system's own, which keep their figures to themselves.
func busyMac(at time.Time, n int) sysinfo.Vitals {
	v := healthfake.Sample(at)
	v.Processes.All = nil
	v.Counts = &sysinfo.Counts{Processes: n, Threads: n * 5}
	watts := 14.2
	v.Battery.LoadWatts = &watts
	seconds := float64(at.Unix() % 600)
	add := func(name, command, executable string, parent int32, cpu, memory float64) int32 {
		i := len(v.Processes.All)
		wave := 1 + 0.4*math.Sin(seconds/7+float64(i))
		used, bytes, time_ := cpu*wave, uint64(memory*1e6*(1+0.05*math.Sin(seconds/9+float64(i)))), time.Duration(cpu*float64(37+i))*time.Second+time.Duration(i*130)*time.Millisecond
		w := used / 100 * 0.9
		p := sysinfo.ProcessUsage{PID: int32(400 + i*7), Parent: parent, Created: at.Add(-time.Duration(1+i%50)*time.Hour).Truncate(time.Hour).UnixMilli() + int64(i), Name: name, Command: command, Executable: executable,
			CPUPercent: &used, Memory: &bytes, CPUTime: &time_, Watts: &w, Threads: 3 + i*7%41, User: "me", Mine: true, Disk: &sysinfo.DiskIO{}}
		if i%3 == 0 {
			p.Disk = &sysinfo.DiskIO{ReadPerSec: cpu * 9100 * wave, WritePerSec: cpu * 23000 * wave}
		}
		v.Processes.All = append(v.Processes.All, p)
		return p.PID
	}
	app := func(name string, helpers int, cpu, memory float64) {
		bundle := "/System/Applications/" + name + ".app/Contents/"
		main := add(name, name, bundle+"MacOS/"+name, 1, cpu, memory)
		for i := range helpers {
			add(name, name+" Helper", bundle+"Frameworks/"+name+" Helper", main, cpu/float64(i+3), memory/float64(i+2))
		}
	}
	for i, name := range []string{"Music", "Mail", "Photos", "Maps", "Notes", "Preview", "Calendar", "Messages", "Freeform", "Reminders", "Weather", "TV", "Home", "Stocks", "News", "Clock"} {
		app(name, []int{6, 3, 12, 0, 2, 1, 0}[i%7], []float64{64, 21, 9, 3.2, 1.4, 0.6, 0.1}[i%7], []float64{1240, 860, 2300, 412, 188, 96, 54}[i%7])
	}
	for i, name := range []string{"node", "zsh", "claude", "git", "ssh-agent"} {
		add(name, name, "/usr/local/bin/"+name, 1, []float64{18, 0, 33, 0.2, 0}[i], []float64{640, 6, 920, 12, 4}[i])
	}
	// Programs outside every app: helpers that work for one, a command and parts of the system.
	for i, p := range []struct{ name, exe, owner string }{
		{"com.apple.WebKit.WebContent", "/System/Library/Frameworks/WebKit.framework/Versions/A/XPCServices/com.apple.WebKit.WebContent.xpc/Contents/MacOS/com.apple.WebKit.WebContent", "/System/Applications/Mail.app"},
		{"com.apple.WebKit.Networking", "/System/Library/Frameworks/WebKit.framework/Versions/A/XPCServices/com.apple.WebKit.Networking.xpc/Contents/MacOS/com.apple.WebKit.Networking", "/System/Applications/Mail.app"},
		{"ssh", "/usr/bin/ssh", ""},
		{"mds_stores", "/System/Library/Frameworks/CoreServices.framework/Versions/A/Frameworks/Metadata.framework/Versions/A/Support/mds_stores", ""},
		{"logd", "/usr/libexec/logd", ""},
	} {
		add(p.name, p.name, p.exe, 1, []float64{38, 16, 12, 28, 7}[i], []float64{890, 120, 14, 310, 46}[i])
		v.Processes.All[len(v.Processes.All)-1].Owner = p.owner
	}
	for i := len(v.Processes.All); i < n; i++ {
		p := sysinfo.ProcessUsage{PID: int32(9000 + i), Parent: 1, Created: at.Add(-50 * time.Hour).Truncate(time.Hour).UnixMilli(), Name: fmt.Sprintf("systemd%03d", i), User: "root", Executable: fmt.Sprintf("/usr/libexec/systemd%03d", i)}
		v.Processes.All = append(v.Processes.All, p)
	}
	return v
}

// nettop answers as the system's tool does, for the processes of busyMac.
type nettop struct{ reads int }

func (n *nettop) Run(context.Context, execx.Command) (execx.Output, error) {
	n.reads++
	var out strings.Builder
	out.WriteString(",interface,state,bytes_in,bytes_out,rtt_avg,\n")
	for i, p := range busyMac(time.Unix(0, 0), 60).Processes.All {
		if i%2 == 1 && i > 6 {
			continue
		}
		in, sent := 81234*(i%9)*n.reads+1200*i, 9120*(i%5)*n.reads+300*i
		fmt.Fprintf(&out, "%s.%d,,,%d,%d,,\n", p.Command, p.PID, in, sent)
		fmt.Fprintf(&out, "tcp4 192.0.2.10:%d<->203.0.113.%d:443,en0,Established,%d,%d,%d.4 ms,\n", 50100+i, 10+i, in, sent, 8+i*3)
		switch i % 4 {
		case 0:
			fmt.Fprintf(&out, "tcp6 2001:db8::10.%d<->2001:db8:4860:4802:32::%d.443,en0,%s,%d,%d,21.0 ms,\n", 51100+i, i, []string{"Established", "CloseWait", "SynSent"}[i/4%3], in/3, sent/3)
		case 2:
			fmt.Fprintf(&out, "udp4 *:%d<->*:*,,,,,,\n", 5353)
		case 3:
			fmt.Fprintf(&out, "tcp4 127.0.0.1:%d<->*:*,,Listen,,,,\n", 3000+i)
		}
	}
	return execx.Output{Stdout: []byte(out.String())}, nil
}

// TestScreensProcesses shows the 进程 and 连接 pages by app, one by one, with a process selected, paused, and in the smallest window. Each look is a test of its own, as 1,100 processes take the race detector a minute and check.sh runs the tests side by side.
func TestScreensProcesses(t *testing.T) { processScreens(t, "light") }

// TestScreensProcessesDark is TestScreensProcesses in the dark appearance.
func TestScreensProcessesDark(t *testing.T) { processScreens(t, "dark") }

// TestScreensProcessesContrast is TestScreensProcesses with more contrast.
func TestScreensProcessesContrast(t *testing.T) { processScreens(t, "contrast") }

// TestScreensProcessesEnglish is TestScreensProcesses in English.
func TestScreensProcessesEnglish(t *testing.T) { processScreens(t, "english") }

// processScreens takes the screenshots of TestScreensProcesses in the look name: light, dark, contrast or english.
func processScreens(t *testing.T, name string) {
	t.Helper()
	// Without the apps installed here, the commands look the same on every machine.
	icons := uninstall.New(uninstall.Config{Runner: execx.OSRunner{}, IconCache: t.TempDir(), AppDirs: []string{t.TempDir()}})
	// The pictures do not wait for the icons, so they are made before.
	for _, p := range busyMac(time.Now(), 0).Processes.All {
		icons.ProcessIcon(t.Context(), cmp.Or(p.Owner, p.Executable))
	}
	light := healthfake.Sample(time.Now())
	svc := &healthfake.Service{SystemInfo: healthfake.Info(), Light: &light}
	locale := "zh-Hans"
	if name == "english" {
		locale = "en"
	}
	a := healthScreensApp(t, storefake.New(t.TempDir()), shell.Deps{Health: health.Deps{Sysinfo: svc, Runner: &nettop{}, Icon: icons.ProcessIcon,
		Quit: func(context.Context, sysinfo.ProcessUsage, bool) error { return nil }, Reveal: func(context.Context, string) error { return nil }}},
		nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: name == "dark", IncreaseContrast: name == "contrast"}), nsgotest.Locale(locale))
	open := func(r nav.Route, samples int) {
		before, _ := svc.Watches()
		a.Press("id:nav-" + string(r))
		a.WaitFor("id:"+string(r)+"-page", 10*time.Second)
		a.WaitUntil(10*time.Second, func() bool { n, open := svc.Watches(); return n > before && open })
		end := time.Date(2026, 11, 14, 9, 2, 0, 0, time.UTC)
		for i := range samples {
			svc.Send(busyMac(end.Add(time.Duration(i+1-samples)*2*time.Second), 1100))
		}
	}
	settle := func() {
		for range 12 {
			a.Advance(100 * time.Millisecond)
		}
	}
	open(nav.Processes, 60)
	waitSamples(a, "id:process-table-row-app-Music")
	// The traffic takes two reads.
	a.Advance(6 * time.Second)
	settle()
	a.Screenshot("processes-" + name)
	a.Press("id:process-table-toggle-app-Music")
	settle()
	a.Press("id:process-table-row-" + firstProcess())
	a.WaitFor("id:process-inspector", 10*time.Second)
	settle()
	a.Screenshot("processes-selected-" + name)
	a.Resize(960, 680)
	settle()
	a.Screenshot("processes-small-" + name)
	a.Press("id:quit-process")
	a.WaitFor("id:quit-process-dialog", 10*time.Second)
	settle()
	a.Screenshot("processes-quit-" + name)
	a.Press("id:confirm-cancel")
	a.Resize(1280, 820)
	a.Press("id:inspector-close")
	a.Press("id:process-separate")
	settle()
	a.Screenshot("processes-each-" + name)

	if runtime.GOOS != "darwin" {
		// The connections there are the real machine's.
		return
	}
	open(nav.Connections, 1)
	waitSamples(a, "id:connection-table >> text:Mail")
	a.Advance(4 * time.Second)
	settle()
	a.Screenshot("connections-" + name)
	a.Press("id:connection-table >> text:/203.0.113/ >> nth=0")
	a.WaitFor("id:connection-inspector", 10*time.Second)
	settle()
	a.Screenshot("connections-selected-" + name)
	a.Resize(960, 680)
	settle()
	a.Screenshot("connections-small-" + name)
}

// firstProcess is the key of the first process of busyMac's rows.
func firstProcess() string {
	p := busyMac(time.Date(2026, 11, 14, 9, 2, 0, 0, time.UTC), 1).Processes.All[0]
	return fmt.Sprintf("%d-%d", p.PID, p.Created)
}
