package sysinfo

import (
	"context"
	"fmt"
	"os"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"golang.org/x/sys/unix"
)

// dataVolume holds the user's data since macOS 10.15; the sealed system volume mounted at / is read-only and shares its APFS container.
const dataVolume = "/System/Volumes/Data"

// systemVolume is the Data volume, or / on a system without one.
func systemVolume() string {
	if _, err := os.Stat(dataVolume); err == nil {
		return dataVolume
	}
	return "/"
}

func loadAverage(ctx context.Context) (*LoadAverage, error) {
	a, err := load.AvgWithContext(ctx)
	if err != nil {
		return nil, err
	}
	return &LoadAverage{One: a.Load1, Five: a.Load5, Fifteen: a.Load15}, nil
}

// memoryPressure reads kern.memorystatus_vm_pressure_level: 1 normal, 2 warning, 4 critical (the kernel's kVMPressure levels).
func memoryPressure() (MemoryPressure, error) {
	level, err := unix.SysctlUint32("kern.memorystatus_vm_pressure_level")
	if err != nil {
		return "", fmt.Errorf("sysinfo: memory pressure: %w", err)
	}
	return pressureLevel(level), nil
}

// pressurePercent reads kern.memorystatus_level, the percent of memory still available, and returns the rest.
func pressurePercent() *float64 {
	free, err := unix.SysctlUint32("kern.memorystatus_level")
	if err != nil || free > 100 {
		return nil
	}
	used := float64(100 - free)
	return &used
}

// isPhysicalDisk leaves out mounted disk images, whose traffic the disk holding the file counts already. gopsutil lists whole disks only, not the APFS containers and volumes on them.
func isPhysicalDisk(name string) bool { return !onDiskImage(name) }

func pressureLevel(level uint32) MemoryPressure {
	switch {
	case level >= 4:
		return PressureCritical
	case level >= 2:
		return PressureWarning
	default:
		return PressureNormal
	}
}

// platformInfo fills the macOS version and build, the model identifier and name and, on Apple Silicon, the split into performance and efficiency cores, all from sysctl except the name. The architecture is asked for again because the kernel tells an app running in Rosetta that it is on Intel.
func platformInfo(_ context.Context, info *SystemInfo) {
	info.OSName = "macOS"
	if v, err := unix.Sysctl("kern.osproductversion"); err == nil {
		info.OSVersion = v
	}
	if v, err := unix.Sysctl("kern.osversion"); err == nil {
		info.OSBuild = v
	}
	if v, err := unix.Sysctl("hw.model"); err == nil {
		info.Model = v
	}
	info.ModelName = productName()
	if arm, err := unix.SysctlUint32("hw.optional.arm64"); err == nil && arm == 1 {
		info.Architecture = "arm64"
	}
	// Apple Silicon has two performance levels, perflevel0 the performance cores and perflevel1 the efficiency cores; Intel Macs have one or no hw.nperflevels.
	if n, err := unix.SysctlUint32("hw.nperflevels"); err == nil && n >= 2 {
		p, perr := unix.SysctlUint32("hw.perflevel0.physicalcpu")
		e, eerr := unix.SysctlUint32("hw.perflevel1.physicalcpu")
		if perr == nil && eerr == nil {
			info.PerformanceCores, info.EfficiencyCores = int(p), int(e)
		}
	}
}

// vmStatistics64 matches mach/vm_statistics.h's struct vm_statistics64 (38 natural_t = 152 bytes).
type vmStatistics64 struct {
	FreeCount                          uint32
	ActiveCount                        uint32
	InactiveCount                      uint32
	WireCount                          uint32
	ZeroFillCount                      uint64
	Reactivations                      uint64
	Pageins                            uint64
	Pageouts                           uint64
	Faults                             uint64
	CowFaults                          uint64
	Lookups                            uint64
	Hits                               uint64
	Purges                             uint64
	PurgeableCount                     uint32
	SpeculativeCount                   uint32
	Decompressions                     uint64
	Compressions                       uint64
	Swapins                            uint64
	Swapouts                           uint64
	CompressorPageCount                uint32
	ThrottledCount                     uint32
	ExternalPageCount                  uint32
	InternalPageCount                  uint32
	TotalUncompressedPagesInCompressor uint64
}

const (
	hostVMInfo64      = 4
	hostVMInfo64Count = uint32(unsafe.Sizeof(vmStatistics64{}) / 4)
)

var (
	machVMOnce       sync.Once
	machHostSelf     func() uint32
	hostStatistics64 func(host uint32, flavor int32, info unsafe.Pointer, count *uint32) int32
)

func loadMachVM() {
	machVMOnce.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY)
		if err != nil {
			return
		}
		purego.RegisterLibFunc(&machHostSelf, lib, "mach_host_self")
		purego.RegisterLibFunc(&hostStatistics64, lib, "host_statistics64")
	})
}

// fillMemoryBreakdown populates macOS Activity Monitor's memory buckets (App, Wired, Compressed, Cached) via host_statistics64, falling back to gopsutil's fields if Mach is unavailable, and returns the page counters of the same call.
func fillMemoryBreakdown(m *MemoryStats, vm *mem.VirtualMemoryStat) *PageCount {
	loadMachVM()
	if machHostSelf != nil && hostStatistics64 != nil {
		var st vmStatistics64
		count := hostVMInfo64Count
		if hostStatistics64(machHostSelf(), hostVMInfo64, unsafe.Pointer(&st), &count) == 0 {
			ps := uint64(os.Getpagesize())
			var appPages uint64
			if st.InternalPageCount > st.PurgeableCount {
				appPages = uint64(st.InternalPageCount - st.PurgeableCount)
			}
			m.App = appPages * ps
			m.Wired = uint64(st.WireCount) * ps
			m.Compressed = uint64(st.CompressorPageCount) * ps
			m.Cached = (uint64(st.ExternalPageCount) + uint64(st.PurgeableCount)) * ps
			used := min(m.App+m.Wired+m.Compressed, m.Total)
			if m.Total > 0 {
				m.Used = used
				m.Available = m.Total - used
				m.Percent = float64(used) / float64(m.Total) * 100
			}
			return &PageCount{In: st.Pageins, Out: st.Pageouts}
		}
	}
	m.App = vm.Active
	m.Wired = vm.Wired
	m.Cached = vm.Inactive
	return nil
}
