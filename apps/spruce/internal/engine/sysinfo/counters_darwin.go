package sysinfo

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/shirou/gopsutil/v4/process"
	"golang.org/x/sys/unix"

	"spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/engine/program"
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

// darwinAPI are the calls of libproc and Mach that read processes and count them.
type darwinAPI struct {
	pidInfo func(pid, flavor int32, arg uint64, buffer unsafe.Pointer, size int32) int32
	// nanoseconds is how many of them one unit of Mach time is.
	nanoseconds float64
	// processorSet is the default set, which every task runs in.
	processorSet  uint32
	setStatistics func(set uint32, flavor int32, info unsafe.Pointer, count *uint32) int32
}

var loadDarwinAPI = sync.OnceValues(func() (*darwinAPI, error) {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY)
	if err != nil {
		return nil, fmt.Errorf("sysinfo: load libSystem: %w", err)
	}
	var (
		api        darwinAPI
		timebase   func(*[2]uint32) int32
		hostSelf   func() uint32
		defaultSet func(host uint32, set *uint32) int32
	)
	purego.RegisterLibFunc(&api.pidInfo, lib, "proc_pidinfo")
	purego.RegisterLibFunc(&api.setStatistics, lib, "processor_set_statistics")
	purego.RegisterLibFunc(&timebase, lib, "mach_timebase_info")
	purego.RegisterLibFunc(&hostSelf, lib, "mach_host_self")
	purego.RegisterLibFunc(&defaultSet, lib, "processor_set_default")
	var ratio [2]uint32
	if status := timebase(&ratio); status != 0 || ratio[1] == 0 {
		return nil, fmt.Errorf("sysinfo: mach_timebase_info: %d", status)
	}
	api.nanoseconds = float64(ratio[0]) / float64(ratio[1])
	if status := defaultSet(hostSelf(), &api.processorSet); status != 0 {
		return nil, fmt.Errorf("sysinfo: processor_set_default: %d", status)
	}
	return &api, nil
})

// readCounts asks Mach for the number of tasks and threads, the figures top prints, without listing anything. Unlike the process list the tasks include kernel_task and leave out processes that have exited but are not collected yet.
func readCounts() (Counts, error) {
	api, err := loadDarwinAPI()
	if err != nil {
		return Counts{}, err
	}
	// mach/processor_info.h: PROCESSOR_SET_LOAD_INFO and struct processor_set_load_info (tasks, threads, load average, Mach factor).
	const loadInfo = 4
	var info [4]int32
	count := uint32(len(info))
	if status := api.setStatistics(api.processorSet, loadInfo, unsafe.Pointer(&info), &count); status != 0 {
		return Counts{}, fmt.Errorf("sysinfo: processor_set_statistics: %d", status)
	}
	return Counts{Processes: int(info[0]), Threads: int(info[1])}, nil
}

// listProcesses takes start time, parent, owner and short name from the kernel's one list of processes; asking for them process by process takes several calls for each.
func listProcesses(context.Context) ([]listedProcess, error) {
	list, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	out := make([]listedProcess, len(list))
	me := uint32(os.Geteuid())
	for i := range list {
		k := &list[i]
		start, uid := k.Proc.P_starttime, k.Eproc.Ucred.Uid
		out[i] = listedProcess{&process.Process{Pid: k.Proc.P_pid}, ProcessSample{
			PID:     k.Proc.P_pid,
			Created: start.Sec*1000 + int64(start.Usec)/1000,
			Parent:  k.Eproc.Ppid,
			User:    userName(uid),
			Mine:    uid == me,
			Command: unix.ByteSliceToString(k.Proc.P_comm[:]),
		}}
	}
	return out, nil
}

// nameProcess names p, which the list of processes calls short, the way the alerts do, and the program it runs.
func nameProcess(ctx context.Context, p *process.Process, short string) processName {
	exe, _ := p.ExeWithContext(ctx)
	command := commandName(short, exe, func() (string, error) { return p.NameWithContext(ctx) })
	return processName{app: health.AppName(command, exe), exe: exe, command: program.Name(command, exe)}
}

// commandName is short, unless the kernel may have cut it off: then it is what long finds in the arguments of the process, or the name of its program at exe when macOS keeps the arguments back, as it does for other users' processes.
func commandName(short, exe string, long func() (string, error)) string {
	if len(short) < 15 {
		return short
	}
	if name, err := long(); err == nil {
		return name
	}
	if exe == "" {
		return short
	}
	return filepath.Base(exe)
}

// readProcess fills in what the list of processes does not hold. The system tells it only about processes of this user; the figures of the others stay unknown.
func readProcess(_ context.Context, p *process.Process, s *ProcessSample) {
	if api, err := loadDarwinAPI(); err == nil {
		const taskInfo = 4 // sys/proc_info.h: PROC_PIDTASKINFO
		var info process.ProcTaskInfo
		size := int32(unsafe.Sizeof(info))
		if api.pidInfo(p.Pid, taskInfo, 0, unsafe.Pointer(&info), size) == size {
			s.CPU, s.HasCPU = time.Duration(float64(info.Total_user+info.Total_system)*api.nanoseconds), true
			s.Memory, s.HasMemory = info.Resident_size, true
			s.Threads = int(info.Threadnum)
		}
	}
	readUsage(p, s)
}

func readUsage(p *process.Process, s *ProcessSample) {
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

// interfaceCounters reads net/if_mib.h's table of interfaces, one row per interface index. The other two ways in do not serve: netstat is a process to start for every sample, and NET_RT_IFLIST2 keeps only the lower 32 bits of the byte counts from apps Apple has not entitled.
func interfaceCounters(context.Context) (map[string]NetCount, error) {
	rows, err := unix.SysctlUint32("net.link.generic.system.ifcount")
	if err != nil {
		return nil, fmt.Errorf("sysinfo: count interfaces: %w", err)
	}
	const general = 1 // IFDATA_GENERAL
	out := make(map[string]NetCount, rows)
	for row := range int(rows) {
		data, err := unix.SysctlRaw("net.link.generic.ifdata", row+1, general)
		if err != nil {
			// The row of an interface that is gone.
			continue
		}
		if name, count, ok := parseInterface(data); ok {
			out[name] = count
		}
	}
	if len(out) == 0 {
		return nil, errors.New("sysinfo: no interface has counters")
	}
	return out, nil
}

// parseInterface reads a struct ifmibdata: the name, some figures of the queue and a struct if_data64, all packed to 4 bytes.
func parseInterface(data []byte) (name string, count NetCount, ok bool) {
	const (
		counters = 52 // offsetof(struct ifmibdata, ifmd_data)
		received = counters + unsafe.Offsetof(unix.IfData64{}.Ibytes)
		sent     = counters + unsafe.Offsetof(unix.IfData64{}.Obytes)
	)
	if len(data) < counters+unix.SizeofIfData64 {
		return "", NetCount{}, false
	}
	name = unix.ByteSliceToString(data[:unix.IFNAMSIZ])
	return name, NetCount{Received: binary.NativeEndian.Uint64(data[received:]), Sent: binary.NativeEndian.Uint64(data[sent:])}, name != ""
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
		v := Volume{Mount: mount, Type: unix.ByteSliceToString(r.Fstypename[:]), DiskUsage: DiskUsage{Total: total, Free: free, Used: total - min(total, free)}}
		// Network and synthetic file systems are not mounted from a disk.
		if disk, ok := strings.CutPrefix(unix.ByteSliceToString(r.Mntfromname[:]), "/dev/disk"); ok {
			v.Device = "disk" + disk
			v.Image = onDiskImage(v.Device)
		}
		out = append(out, v)
	}
	return out
}
