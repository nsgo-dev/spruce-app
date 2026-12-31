package sysinfo

import (
	"context"
	"fmt"
	"sync"
	"unsafe"

	"github.com/shirou/gopsutil/v4/process"
	"golang.org/x/sys/windows"
)

// performanceInformation is psapi.h's PERFORMANCE_INFORMATION.
type performanceInformation struct {
	Size                                               uint32
	CommitTotal, CommitLimit, CommitPeak               uintptr
	PhysicalTotal, PhysicalAvailable, SystemCache      uintptr
	KernelTotal, KernelPaged, KernelNonpaged, PageSize uintptr
	Handles, Processes, Threads                        uint32
}

var getPerformanceInfo = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetPerformanceInfo")

// readCounts asks for the totals the Task Manager shows, without listing anything.
func readCounts() (Counts, error) {
	info := performanceInformation{Size: uint32(unsafe.Sizeof(performanceInformation{}))}
	if err := getPerformanceInfo.Find(); err != nil {
		return Counts{}, err
	}
	if ok, _, err := getPerformanceInfo.Call(uintptr(unsafe.Pointer(&info)), uintptr(info.Size)); ok == 0 {
		return Counts{}, fmt.Errorf("sysinfo: GetPerformanceInfo: %w", err)
	}
	return Counts{Processes: int(info.Processes), Threads: int(info.Threads)}, nil
}

func listProcesses(ctx context.Context) ([]listedProcess, error) {
	procs, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return nil, err
	}
	threads := threadCounts()
	me, _ := windows.GetCurrentProcessToken().GetTokenUser()
	out := make([]listedProcess, len(procs))
	for i, p := range procs {
		out[i] = listedProcess{p, ProcessSample{PID: p.Pid, Threads: threads[uint32(p.Pid)]}}
		s := &out[i].ProcessSample
		s.Created, _ = p.CreateTimeWithContext(ctx)
		s.Parent, _ = p.PpidWithContext(ctx)
		if sid := ownerOf(uint32(p.Pid)); sid != nil {
			s.User = accountName(sid)
			s.Mine = me != nil && sid.Equals(me.User.Sid)
		}
	}
	return out, nil
}

// threadCounts reads the thread count of every process from one snapshot. gopsutil has them from its own but only gives them out by taking a new snapshot for each process.
func threadCounts() map[uint32]int {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)
	out := map[uint32]int{}
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		out[entry.ProcessID] = int(entry.Threads)
	}
	return out
}

// ownerOf returns the user a process runs as, nil when this user may not ask.
func ownerOf(pid uint32) *windows.SID {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(h)
	var token windows.Token
	if windows.OpenProcessToken(h, windows.TOKEN_QUERY, &token) != nil {
		return nil
	}
	defer token.Close()
	owner, err := token.GetTokenUser()
	if err != nil {
		return nil
	}
	return owner.User.Sid
}

// accountNames caches account names by SID, because looking up a domain account may ask a server.
var accountNames sync.Map

// accountName is the account's name without its domain, or the SID itself when no account has it.
func accountName(sid *windows.SID) string {
	key := sid.String()
	if name, ok := accountNames.Load(key); ok {
		return name.(string)
	}
	name, _, _, err := sid.LookupAccount("")
	if err != nil || name == "" {
		name = key
	}
	accountNames.Store(key, name)
	return name
}
