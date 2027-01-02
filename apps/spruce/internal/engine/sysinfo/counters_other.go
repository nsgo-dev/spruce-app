//go:build linux || windows

package sysinfo

import (
	"context"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"

	"spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/engine/program"
)

// nameProcess names p the way the alerts do, and the program it runs. app is empty when the process is gone.
func nameProcess(ctx context.Context, p *process.Process, _ string) processName {
	exe, _ := p.ExeWithContext(ctx)
	command, _ := p.NameWithContext(ctx)
	return processName{app: health.DisplayName(ctx, p), exe: exe, command: program.Name(command, exe)}
}

// readProcess fills in what the list of processes does not hold.
func readProcess(ctx context.Context, p *process.Process, s *ProcessSample) {
	if t, err := p.TimesWithContext(ctx); err == nil {
		s.CPU, s.HasCPU = time.Duration((t.User+t.System)*float64(time.Second)), true
	}
	if m, err := p.MemoryInfoWithContext(ctx); err == nil && m != nil {
		s.Memory, s.HasMemory = m.RSS, true
	}
	if io, err := p.IOCountersWithContext(ctx); err == nil && io != nil {
		s.Disk = &DiskCount{Read: io.ReadBytes, Written: io.WriteBytes}
	}
}

func interfaceCounters(ctx context.Context) (map[string]NetCount, error) {
	nics, err := net.IOCountersWithContext(ctx, true)
	if err != nil {
		return nil, err
	}
	out := make(map[string]NetCount, len(nics))
	for _, c := range nics {
		out[c.Name] = NetCount{Received: c.BytesRecv, Sent: c.BytesSent}
	}
	return out, nil
}

func Volumes(ctx context.Context) []Volume {
	parts, _ := disk.PartitionsWithContext(ctx, false)
	var out []Volume
	for _, p := range parts {
		if ctx.Err() != nil {
			break
		}
		if u, err := disk.UsageWithContext(ctx, p.Mountpoint); err == nil && u.Total > 0 {
			out = append(out, Volume{Mount: p.Mountpoint, Type: p.Fstype, Device: p.Device, Image: strings.HasPrefix(p.Device, "/dev/loop"), DiskUsage: DiskUsage{Total: u.Total, Used: u.Used, Free: u.Free}})
		}
	}
	return out
}
