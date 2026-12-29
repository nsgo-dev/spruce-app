package sysinfo

import (
	"context"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/shirou/gopsutil/v4/process"
	"golang.org/x/sys/unix"
)

// sys/resource.h rusage_info_v6 extends v2 with cumulative energy in nanojoules.
type usageV6 struct {
	UUID          [16]byte
	BeforeDisk    [16]uint64
	Read, Written uint64
	BeforeEnergy  [22]uint64
	EnergyNJ      uint64
	Tail          [15]uint64
}

var usageAPI = sync.OnceValue(func() func(int32, int32, *usageV6) int32 {
	lib, err := purego.Dlopen("/usr/lib/libproc.dylib", purego.RTLD_LAZY)
	if err != nil {
		return nil
	}
	addr, err := purego.Dlsym(lib, "proc_pid_rusage")
	if err != nil {
		return nil
	}
	var fn func(int32, int32, *usageV6) int32
	purego.RegisterFunc(&fn, addr)
	return fn
})

func readProcessCounters(_ context.Context, p *process.Process, s *ProcessSample) {
	fn := usageAPI()
	if fn == nil {
		return
	}
	var r usageV6
	if fn(p.Pid, 6, &r) == 0 {
		if r.EnergyNJ > 0 {
			energy := r.EnergyNJ
			s.EnergyNJ = &energy
		}
	} else if fn(p.Pid, 2, &r) != 0 {
		return
	}
	s.Disk = &DiskCount{Read: r.Read, Written: r.Written}
}

// MNT_NOWAIT uses cached metadata without opening removable or protected folders.
func Volumes(_ context.Context) []Volume {
	n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil {
		return nil
	}
	rows := make([]unix.Statfs_t, n+8)
	n, err = unix.Getfsstat(rows, unix.MNT_NOWAIT)
	if err != nil {
		return nil
	}
	var out []Volume
	for _, r := range rows[:min(n, len(rows))] {
		if r.Blocks == 0 || r.Bsize == 0 {
			continue
		}
		mount := unix.ByteSliceToString(r.Mntonname[:])
		total, free := r.Blocks*uint64(r.Bsize), r.Bavail*uint64(r.Bsize)
		out = append(out, Volume{mount, unix.ByteSliceToString(r.Fstypename[:]), DiskUsage{Total: total, Free: free, Used: total - min(total, free)}})
	}
	return out
}
