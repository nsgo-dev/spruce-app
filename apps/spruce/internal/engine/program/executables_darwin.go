package program

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// pidPathMax is PROC_PIDPATHINFO_MAXSIZE of sys/proc_info.h.
const pidPathMax = 4096

var loadPidPath = sync.OnceValues(func() (func(pid int32, buf unsafe.Pointer, size uint32) int32, error) {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY)
	if err != nil {
		return nil, err
	}
	addr, err := purego.Dlsym(lib, "proc_pidpath")
	if err != nil {
		return nil, err
	}
	var fn func(pid int32, buf unsafe.Pointer, size uint32) int32
	purego.RegisterFunc(&fn, addr)
	return fn, nil
})

// Executables returns the executable path of every running process the system tells it for. Callers take a program that is missing for one that is not running, so a list cut short by an error or the end of ctx comes as an error.
//
// It asks the kernel directly: gopsutil makes several calls and loads libSystem again for each process, which takes half a second on a Mac with many of them.
func Executables(ctx context.Context) ([]string, error) {
	pidPath, err := loadPidPath()
	if err != nil {
		return nil, fmt.Errorf("program: load proc_pidpath: %w", err)
	}
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, fmt.Errorf("program: list processes: %w", err)
	}
	exes := make([]string, 0, len(procs))
	buf := make([]byte, pidPathMax)
	for i := range procs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// Kernel tasks, and processes that ended since, have no path.
		if n := pidPath(procs[i].Proc.P_pid, unsafe.Pointer(&buf[0]), pidPathMax); n > 0 {
			exes = append(exes, string(buf[:n]))
		}
	}
	if len(exes) == 0 {
		return nil, errors.New("program: no process has a path, not even this one")
	}
	return exes, nil
}
