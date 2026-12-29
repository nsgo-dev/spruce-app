//go:build darwin || linux

package procaction

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/process"
	"spruce/apps/spruce/internal/engine/sysinfo"
)

// Keep the child unreaped until Wait so its PID cannot be reused during the test.
func TestQuitOwnedChild(t *testing.T) {
	if os.Geteuid() == 0 || os.Geteuid() != os.Getuid() {
		t.Skip("elevated callers cannot quit processes")
	}
	for _, force := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		cmd := exec.CommandContext(ctx, "/bin/sleep", "12")
		if err := cmd.Start(); err != nil {
			cancel()
			t.Fatal(err)
		}
		p := &process.Process{Pid: int32(cmd.Process.Pid)}
		exe, pathErr := p.ExeWithContext(ctx)
		start, timeErr := p.CreateTimeWithContext(ctx)
		if pathErr != nil || timeErr != nil {
			cancel()
			_ = cmd.Wait()
			t.Fatalf("read child identity: %v, %v", pathErr, timeErr)
		}
		target := sysinfo.ProcessUsage{PID: p.Pid, Executable: exe, Created: start + 1}
		rejected := Quit(ctx, target, force)
		target.Created = start
		err := Quit(ctx, target, force)
		waitErr := cmd.Wait()
		timedOut := ctx.Err()
		cancel()
		if rejected != errUnsafe || err != nil || timedOut != nil || waitErr == nil || cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != signal(force) {
			t.Fatalf("force=%t stale=%v quit=%v wait=%v context=%v", force, rejected, err, waitErr, timedOut)
		}
	}
}
