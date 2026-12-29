package procaction

import (
	"context"

	"golang.org/x/sys/unix"

	"spruce/apps/spruce/internal/engine/sysinfo"
)

func quit(ctx context.Context, t sysinfo.ProcessUsage, force bool) error {
	fd, err := unix.PidfdOpen(int(t.PID), 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if !verified(ctx, t) {
		return errUnsafe
	}
	return unix.PidfdSendSignal(fd, signal(force), nil, 0)
}
