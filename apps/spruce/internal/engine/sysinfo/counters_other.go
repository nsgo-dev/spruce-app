//go:build linux || windows

package sysinfo

import (
	"context"
	"strings"

	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"

	"spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/engine/program"
)

// nameProcess names p the way the alerts do, and the program it runs. listed is the name the list has for it, "" on Linux: an update can rename the file of a running program, and some parts of Windows that run as a process have none. app is empty when the process is gone.
func nameProcess(ctx context.Context, p *process.Process, listed string) processName {
	exe, _ := p.ExeWithContext(ctx)
	command := listed
	if command == "" {
		command, _ = p.NameWithContext(ctx)
	}
	app := health.DisplayName(ctx, p)
	if app == "" {
		app = strings.TrimSuffix(listed, ".exe")
	}
	return processName{app: app, exe: exe, command: program.Name(command, exe)}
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
