package uninstall

import (
	"context"
	"fmt"

	"spruce/apps/spruce/internal/engine/program"
)

// systemProcesses returns the executable path of every process this user may inspect.
func systemProcesses(ctx context.Context) ([]string, error) {
	exes, err := program.Executables(ctx)
	if err != nil {
		return nil, fmt.Errorf("uninstall: %w", err)
	}
	return exes, nil
}
