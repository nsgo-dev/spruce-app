package sysinfo

import (
	"context"
	"fmt"
	"sync"
	"time"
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

// listProcesses takes everything a sample needs from the one list the system keeps. Opening each process for its times, memory and traffic instead costs several calls per process and sample.
func listProcesses(context.Context) ([]listedProcess, error) {
	list, err := systemProcesses()
	if err != nil {
		return nil, err
	}
	accounts.Lock()
	defer accounts.Unlock()
	known := make(map[procID]processAccount, len(list))
	out := make([]listedProcess, 0, len(list))
	for _, info := range list {
		pid := int32(info.UniqueProcessID)
		key := procID{pid, unixMilli(info.CreateTime)}
		account, ok := accounts.known[key]
		if !ok {
			account = accountOf(uint32(pid))
		}
		known[key] = account
		s := ProcessSample{PID: pid, Parent: int32(info.InheritedFromUniqueProcessID), Command: info.ImageName.String(), Threads: int(info.NumberOfThreads)}
		// What this user may not open stays a name, as a process without a start time.
		if account.readable {
			s.Created, s.User, s.Mine = key.created, account.user, account.mine
			s.CPU, s.HasCPU = time.Duration(info.UserTime+info.KernelTime)*100, true
			s.Memory, s.HasMemory = uint64(info.WorkingSetSize), true
			s.Disk = &DiskCount{Read: uint64(info.ReadTransferCount), Written: uint64(info.WriteTransferCount)}
		}
		out = append(out, listedProcess{&process.Process{Pid: pid}, s})
	}
	accounts.known = known
	return out, nil
}

// readProcess has nothing to add: the list holds it all.
func readProcess(context.Context, *process.Process, *ProcessSample) {}

// unixMilli converts a FILETIME, the 100 ns intervals since 1601, the way gopsutil does, so a process has the same start time wherever it is read.
func unixMilli(filetime int64) int64 {
	t := windows.Filetime{LowDateTime: uint32(filetime), HighDateTime: uint32(filetime >> 32)}
	return t.Nanoseconds() / int64(time.Millisecond)
}

// systemProcesses returns the system's list of processes. Each names itself through a pointer into the list's own memory, which it keeps alive.
func systemProcesses() ([]*windows.SYSTEM_PROCESS_INFORMATION, error) {
	size := uint32(1 << 20)
	for {
		// Of 64-bit words, for the alignment of the entries.
		buffer := make([]uint64, size/8+1)
		var need uint32
		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&buffer[0]), uint32(len(buffer)*8), &need)
		if err == windows.STATUS_INFO_LENGTH_MISMATCH {
			// More processes may start before the next try.
			size = max(size, need) + 64<<10
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("sysinfo: NtQuerySystemInformation: %w", err)
		}
		var out []*windows.SYSTEM_PROCESS_INFORMATION
		for at := uintptr(0); ; {
			info := (*windows.SYSTEM_PROCESS_INFORMATION)(unsafe.Add(unsafe.Pointer(&buffer[0]), at))
			out = append(out, info)
			if info.NextEntryOffset == 0 {
				return out, nil
			}
			at += uintptr(info.NextEntryOffset)
		}
	}
}

// processAccount is who runs a process. readable is false when this user may not open it.
type processAccount struct {
	user           string
	mine, readable bool
}

// accounts keeps the account of every process of the last list, which does not change while the process runs.
var accounts struct {
	sync.Mutex
	known map[procID]processAccount
}

func accountOf(pid uint32) processAccount {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return processAccount{}
	}
	defer windows.CloseHandle(h)
	account := processAccount{readable: true}
	var token windows.Token
	if windows.OpenProcessToken(h, windows.TOKEN_QUERY, &token) != nil {
		return account
	}
	defer token.Close()
	owner, err := token.GetTokenUser()
	if err != nil {
		return account
	}
	account.user = accountName(owner.User.Sid)
	if me, err := windows.GetCurrentProcessToken().GetTokenUser(); err == nil {
		account.mine = owner.User.Sid.Equals(me.User.Sid)
	}
	return account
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
