package sysinfo

import (
	"context"
	"strings"
	"time"

	"spruce/apps/spruce/internal/engine/execx"
)

func Connections(ctx context.Context, r execx.Runner) (TrafficSnapshot, error) {
	out, err := r.Run(ctx, execx.Command{Name: "/usr/bin/nettop", Args: []string{"-n", "-L", "1", "-x", "-J", "interface,state,bytes_in,bytes_out,rtt_avg"}, Timeout: 4 * time.Second})
	if err != nil {
		return TrafficSnapshot{}, err
	}
	snap := parseNettop(out.Stdout)
	snap.At = time.Now()
	return snap, nil
}

func Awake(ctx context.Context, r execx.Runner) ([]string, error) {
	out, err := r.Run(ctx, execx.Command{Name: "/usr/bin/pmset", Args: []string{"-g", "assertions"}, Timeout: 3 * time.Second})
	if err != nil {
		return nil, err
	}
	var rows []string
	for line := range strings.SplitSeq(string(out.Stdout), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "pid ") || !strings.Contains(line, "Sleep") {
			continue
		}
		who, rest, ok := strings.Cut(line, "): ")
		if !ok {
			continue
		}
		reason, _, _ := strings.Cut(rest, " named:")
		if f := strings.Fields(reason); len(f) > 0 {
			rows = append(rows, who+") · "+f[len(f)-1])
		}
	}
	return rows, nil
}
