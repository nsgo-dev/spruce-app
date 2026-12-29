// Package procaction handles a single explicit foreground quit request.
// Neither monitoring nor high-CPU alerts have a reference to this action.
package procaction

import (
	"context"
	"errors"
	"os"

	"spruce/apps/spruce/internal/engine/sysinfo"
)

var errUnsafe = errors.New("process identity or ownership could not be verified")

func Quit(ctx context.Context, target sysinfo.ProcessUsage, force bool) error {
	if target.PID <= 1 || int(target.PID) == os.Getpid() || target.Created <= 0 || target.Executable == "" {
		return errUnsafe
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return quit(ctx, target, force)
}
