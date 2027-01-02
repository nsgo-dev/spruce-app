//go:build darwin

package sysinfo

import (
	"encoding/binary"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"unsafe"

	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
	"golang.org/x/sys/unix"

	"spruce/apps/spruce/internal/engine/execx/execxtest"
)

func TestVMStatistics64Layout(t *testing.T) {
	// mach/vm_statistics.h: HOST_VM_INFO64_COUNT is 38 natural_t (152 bytes).
	if got := unsafe.Sizeof(vmStatistics64{}); got != 152 {
		t.Fatalf("sizeof(vmStatistics64) = %d, want 152", got)
	}
	if hostVMInfo64Count != 38 {
		t.Fatalf("hostVMInfo64Count = %d, want 38", hostVMInfo64Count)
	}
}

func TestFillMemoryBreakdownDarwin(t *testing.T) {
	vm, err := mem.VirtualMemory()
	if err != nil {
		t.Fatalf("VirtualMemory: %v", err)
	}
	m := &MemoryStats{Total: vm.Total, Used: vm.Used, Percent: vm.UsedPercent, Available: vm.Available}
	fillMemoryBreakdown(m, vm)
	if m.App == 0 || m.Wired == 0 {
		t.Fatalf("expected non-zero App and Wired memory, got %+v", m)
	}
	if m.Used > m.Total || m.Available > m.Total {
		t.Fatalf("out-of-range totals: %+v", m)
	}
}

func TestParseInterface(t *testing.T) {
	data := make([]byte, 180)
	copy(data, "utun12")
	binary.NativeEndian.PutUint64(data[116:], 5<<32)
	binary.NativeEndian.PutUint64(data[124:], 7<<32)
	if name, count, ok := parseInterface(data); !ok || name != "utun12" || count != (NetCount{Received: 5 << 32, Sent: 7 << 32}) {
		t.Errorf("%q %+v %v", name, count, ok)
	}
	if _, _, ok := parseInterface(data[:120]); ok {
		t.Error("a short row was read")
	}
	if _, _, ok := parseInterface(make([]byte, 180)); ok {
		t.Error("a row without a name was read")
	}
}

// TestInterfaceCountersMatchNetstat compares the counters with the ones netstat prints (gopsutil runs it), which are neither cut to 32 bits nor from another field.
func TestInterfaceCountersMatchNetstat(t *testing.T) {
	before, err := interfaceCounters(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	nics, err := net.IOCountersWithContext(t.Context(), true)
	if err != nil {
		t.Skip("no netstat: ", err)
	}
	after, err := interfaceCounters(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// netstat rounds down for some readers.
	const slack = 64 << 10
	compared := 0
	for _, n := range nics {
		lo, ok := before[n.Name]
		hi, still := after[n.Name]
		if !ok || !still {
			continue
		}
		compared++
		if n.BytesRecv+slack < lo.Received || n.BytesRecv > hi.Received+slack || n.BytesSent+slack < lo.Sent || n.BytesSent > hi.Sent+slack {
			t.Errorf("%s: netstat says %d and %d, the table %+v to %+v", n.Name, n.BytesRecv, n.BytesSent, lo, hi)
		}
	}
	if compared == 0 {
		t.Error("no interface in common")
	}
}

// TestReadsThisMac checks the figures only the real machine can prove: the ones other users' processes keep to themselves are unknown rather than 0, and everything macOS counts comes back.
func TestReadsThisMac(t *testing.T) {
	src := NewSource(execxtest.New())
	r := src.Read(t.Context(), Full)
	if r.Paging == nil || r.Paging.In == 0 {
		t.Errorf("paging %+v", r.Paging)
	}
	if p := r.Memory.PressurePercent; p == nil || *p < 0 || *p > 100 {
		t.Errorf("pressure %v", deref(p))
	}
	// Reads from a mounted image are reads from the disk it is stored on. This proves something only while an image is mounted.
	disks, err := disk.IOCountersWithContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for name := range disks {
		if _, counted := r.DiskIO[name]; counted == onDiskImage(name) {
			t.Errorf("%s: counted %v", name, counted)
		}
	}
	for _, p := range r.Processes {
		if p.PID == 1 && (p.User != "root" || p.Mine || p.HasCPU || p.HasMemory || p.Threads != 0) {
			t.Errorf("launchd %+v", p)
		}
	}
	for _, v := range Volumes(t.Context()) {
		if v.Mount == "/" && (!strings.HasPrefix(v.Device, "disk") || v.Image) {
			t.Errorf("startup disk %+v", v)
		}
	}
}

func TestCommandName(t *testing.T) {
	const daemon = "/System/Library/CoreServices/coresymbolicationd"
	refused := errors.New("invalid argument")
	for _, c := range []struct {
		short, exe, long string
		err              error
		want             string
		asked            bool
	}{
		{short: "logd", exe: "/usr/libexec/logd", want: "logd"},
		{short: "com.apple.WebKi", exe: "/WebKit/com.apple.WebKit.WebContent", long: "com.apple.WebKit.WebContent", want: "com.apple.WebKit.WebContent", asked: true},
		{short: "coresymbolicati", exe: daemon, err: refused, want: "coresymbolicationd", asked: true},
		{short: "coresymbolicati", err: refused, want: "coresymbolicati", asked: true},
	} {
		asked := false
		got := commandName(c.short, c.exe, func() (string, error) { asked = true; return c.long, c.err })
		if got != c.want || asked != c.asked {
			t.Errorf("%q at %q: %q, asked %v", c.short, c.exe, got, asked)
		}
	}
}

// TestNamesEveryProcessOnce reads the real list: nothing that runs is left out, other users' processes with long names included, and a second reading asks for no name again.
func TestNamesEveryProcessOnce(t *testing.T) {
	src := NewSource(execxtest.New()).(*systemSource)
	running := func() map[procID]bool {
		t.Helper()
		list, err := listProcesses(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		out := make(map[procID]bool, len(list))
		for _, p := range list {
			if p.PID != 0 {
				out[procID{p.PID, p.Created}] = true
			}
		}
		return out
	}
	processes := func() map[procID]string {
		t.Helper()
		list, err := src.Processes(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		out := make(map[procID]string, len(list))
		for _, p := range list {
			out[procID{p.PID, p.Created}] = p.Name
		}
		return out
	}
	before := running()
	named := processes()
	after := running()
	for key := range before {
		if after[key] && named[key] == "" {
			t.Errorf("process %d has no name", key.pid)
		}
	}
	// Every reading puts a new map in place of this one.
	first := src.names
	for key, name := range first {
		name.app = "named before"
		first[key] = name
	}
	processes()
	for key, name := range src.names {
		if old, ok := first[key]; ok && old.listed == name.listed && name.app != old.app {
			t.Errorf("%q was named again", name.app)
		}
	}
}

// TestNamesTheProgramThatTookOver follows a shell that runs another program in its own place, under the same PID and start time.
func TestNamesTheProgramThatTookOver(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", "read go; exec /bin/sleep 600")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	src := NewSource(execxtest.New()).(*systemSource)
	sample := func() (out ProcessSample) {
		t.Helper()
		list, err := src.Processes(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range list {
			if int(p.PID) == cmd.Process.Pid {
				out = p
			}
		}
		return out
	}
	if p := sample(); p.Command == "" || p.Command == "sleep" {
		t.Fatalf("the shell is listed as %+v", p)
	}
	if _, err := stdin.Write([]byte("\n")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the other program", func() bool {
		k, err := unix.SysctlKinfoProc("kern.proc.pid", cmd.Process.Pid)
		return err == nil && unix.ByteSliceToString(k.Proc.P_comm[:]) == "sleep"
	})
	if p := sample(); p.Name != "sleep" || p.Command != "sleep" || p.Executable != "/bin/sleep" {
		t.Errorf("still called %q (%q at %s)", p.Name, p.Command, p.Executable)
	}
}
