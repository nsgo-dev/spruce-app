//go:build darwin

package sysinfo

import (
	"encoding/binary"
	"strings"
	"testing"
	"unsafe"

	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"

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
