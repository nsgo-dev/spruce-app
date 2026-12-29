package procaction

import (
	"context"

	"golang.org/x/sys/unix"

	"spruce/apps/spruce/internal/engine/sysinfo"
)

func quit(ctx context.Context, t sysinfo.ProcessUsage, force bool) error {
	if !verified(ctx, t) {
		return errUnsafe
	}
	return unix.Kill(int(t.PID), signal(force))
}
