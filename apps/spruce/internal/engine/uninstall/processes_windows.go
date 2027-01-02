package uninstall

import (
	"context"
	"fmt"

	"github.com/shirou/gopsutil/v4/process"
)

// systemProcesses returns the executable path of every process this user may inspect.
func systemProcesses(ctx context.Context) ([]string, error) {
	procs, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("uninstall: list processes: %w", err)
	}
	exes := make([]string, 0, len(procs))
	for _, p := range procs {
		if exe, err := p.ExeWithContext(ctx); err == nil && exe != "" {
			exes = append(exes, exe)
		}
	}
	// Reading a path fails once ctx ended, and what is missing would count as not running.
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("uninstall: list processes: %w", err)
	}
	return exes, nil
}
