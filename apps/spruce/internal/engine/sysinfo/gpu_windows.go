package sysinfo

import (
	"context"

	"spruce/apps/spruce/internal/engine/execx"
)

// readGPU is currently macOS-only; Windows returns nil gracefully.
func readGPU(context.Context, execx.Runner) (*GPUStats, error) {
	return nil, nil
}
