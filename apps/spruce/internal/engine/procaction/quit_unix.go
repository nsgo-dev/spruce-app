//go:build linux || darwin

package procaction

import (
	"context"
	"os"

	"github.com/shirou/gopsutil/v4/process"
	"golang.org/x/sys/unix"

	"spruce/apps/spruce/internal/engine/sysinfo"
)

func verified(ctx context.Context, t sysinfo.ProcessUsage) bool {
	uid := os.Geteuid()
	if uid <= 0 || uid != os.Getuid() {
		return false
	}
	p := &process.Process{Pid: t.PID}
	ids, err := p.UidsWithContext(ctx)
	if err != nil || len(ids) == 0 {
		return false
	}
	for _, id := range ids {
		if id != uint32(uid) {
			return false
		}
	}
	exe, err := p.ExeWithContext(ctx)
	if err != nil || exe != t.Executable {
		return false
	}
	created, err := p.CreateTimeWithContext(ctx)
	return err == nil && created == t.Created && ctx.Err() == nil
}

func signal(force bool) unix.Signal {
	if force {
		return unix.SIGKILL
	}
	return unix.SIGTERM
}
