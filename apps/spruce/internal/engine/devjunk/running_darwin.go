package devjunk

import (
	"context"
	"slices"
	"strings"
	"time"

	"spruce/apps/spruce/internal/engine/program"
)

// vscodeRunning reports whether VS Code runs for any user this process may inspect: a process started from inside "Visual Studio Code.app". When the processes cannot be listed it says yes, so the VS Code caches start unchecked rather than be deleted under a running editor.
func vscodeRunning(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	exes, err := program.Executables(ctx)
	return err != nil || slices.ContainsFunc(exes, func(exe string) bool {
		return strings.Contains(exe, "/Visual Studio Code.app/Contents/")
	})
}
