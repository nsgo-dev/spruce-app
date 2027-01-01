package sysinfo

import (
	"context"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/shirou/gopsutil/v4/process"
)

// responsiblePID is libSystem's responsibility_get_pid_responsible_for_pid, the call Activity Monitor groups processes by; no header declares it, so it is nil where a release lacks it.
var responsiblePID = sync.OnceValue(func() func(int32) int32 {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY)
	if err != nil {
		return nil
	}
	addr, err := purego.Dlsym(lib, "responsibility_get_pid_responsible_for_pid")
	if err != nil {
		return nil
	}
	var fn func(int32) int32
	purego.RegisterFunc(&fn, addr)
	return fn
})

// ownerApp is the bundle of the app the process pid works for, "" for none.
func ownerApp(ctx context.Context, pid int32) string {
	fn := responsiblePID()
	if fn == nil {
		return ""
	}
	owner := fn(pid)
	if owner <= 0 || owner == pid {
		return ""
	}
	exe, err := (&process.Process{Pid: owner}).ExeWithContext(ctx)
	if err != nil {
		return ""
	}
	return appBundle(exe)
}
