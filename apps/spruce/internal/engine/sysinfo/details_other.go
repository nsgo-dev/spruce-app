//go:build linux || windows

package sysinfo

import (
	"context"
	"net"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	gnet "github.com/shirou/gopsutil/v4/net"

	"spruce/apps/spruce/internal/engine/execx"
)

func Connections(ctx context.Context, _ execx.Runner) (TrafficSnapshot, error) {
	rows, err := gnet.ConnectionsWithContext(ctx, "inet")
	out := TrafficSnapshot{At: time.Now()}
	endpoint := func(a gnet.Addr) string {
		if a.IP == "" {
			return ""
		}
		return net.JoinHostPort(a.IP, strconv.Itoa(int(a.Port)))
	}
	for _, r := range rows {
		protocol := "TCP"
		if r.Type == 2 {
			protocol = "UDP"
		}
		c := Connection{PID: r.Pid, Protocol: protocol, Local: endpoint(r.Laddr), Remote: endpoint(r.Raddr), State: r.Status}
		c.Service = service(c)
		out.Rows = append(out.Rows, c)
	}
	return out, err
}

func Awake(ctx context.Context, r execx.Runner) ([]string, error) {
	cmd := execx.Command{Name: "/usr/bin/systemd-inhibit", Args: []string{"--list", "--no-pager", "--no-legend"}, Timeout: 3 * time.Second}
	if runtime.GOOS == "windows" {
		cmd.Name = filepath.Join(systemVolume(), "Windows", "System32", "powercfg.exe")
		cmd.Args = []string{"/requests"}
	}
	out, err := r.Run(ctx, cmd)
	if err != nil {
		return nil, err
	}
	var rows []string
	for line := range strings.SplitSeq(string(out.Stdout), "\n") {
		line = strings.TrimSpace(line)
		if runtime.GOOS == "windows" && strings.HasPrefix(line, "[") || runtime.GOOS == "linux" && strings.Contains(line, "sleep") {
			rows = append(rows, line)
		}
	}
	return rows, nil
}
