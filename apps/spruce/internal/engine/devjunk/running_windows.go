package devjunk

import (
	"context"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

// vscodeRunning reports whether VS Code runs for any user this process may inspect: a Code.exe. When the processes cannot be listed it says yes, so the VS Code caches start unchecked rather than be deleted under a running editor.
func vscodeRunning(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	procs, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return true
	}
	for _, p := range procs {
		if name, err := p.NameWithContext(ctx); err == nil && strings.EqualFold(name, "Code.exe") {
			return true
		}
	}
	// Reading a name fails once ctx ended, so the list was not read to its end.
	return ctx.Err() != nil
}
