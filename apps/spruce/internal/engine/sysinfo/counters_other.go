//go:build linux || windows

package sysinfo

import (
	"context"

	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/process"
)

func readProcessCounters(ctx context.Context, p *process.Process, s *ProcessSample) {
	if io, err := p.IOCountersWithContext(ctx); err == nil && io != nil {
		s.Disk = &DiskCount{Read: io.ReadBytes, Written: io.WriteBytes}
	}
}

func Volumes(ctx context.Context) []Volume {
	parts, _ := disk.PartitionsWithContext(ctx, false)
	var out []Volume
	for _, p := range parts {
		if ctx.Err() != nil {
			break
		}
		if u, err := disk.UsageWithContext(ctx, p.Mountpoint); err == nil && u.Total > 0 {
			out = append(out, Volume{p.Mountpoint, p.Fstype, DiskUsage{Total: u.Total, Used: u.Used, Free: u.Free}})
		}
	}
	return out
}
