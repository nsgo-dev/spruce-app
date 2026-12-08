//go:build darwin

package sysinfo

import (
	"testing"
	"unsafe"

	"github.com/shirou/gopsutil/v4/mem"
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
