package sysinfo

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/yusufpapurcu/wmi"

	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/msg"
)

var gpuBusy atomic.Bool

// WMI exposes one instance per process and hardware engine. Sum clients on each engine, then use the busiest engine for overall utilization. The query wakes the WMI host, so it runs only when asked for.
func readGPU(ctx context.Context, _ execx.Runner, raw *Readings) (*GPUStats, error) {
	if raw.Skipped&WithGPU != 0 {
		return nil, nil
	}
	if !gpuBusy.CompareAndSwap(false, true) {
		return nil, nil
	}
	done := make(chan *GPUStats, 1)
	go func() {
		defer gpuBusy.Store(false)
		var rows []struct {
			Name                  string
			UtilizationPercentage uint64
		}
		if err := wmi.Query("SELECT Name, UtilizationPercentage FROM Win32_PerfFormattedData_GPUPerformanceCounters_GPUEngine", &rows); err != nil || len(rows) == 0 {
			done <- nil
			return
		}
		engines := map[string]float64{}
		for _, row := range rows {
			_, key, ok := strings.Cut(row.Name, "_luid_")
			if ok {
				engines[key] += float64(row.UtilizationPercentage)
			}
		}
		if len(engines) == 0 {
			done <- nil
			return
		}
		g := &GPUStats{Model: "Windows GPU"}
		byType := map[string]float64{}
		for id, v := range engines {
			_, name, ok := strings.Cut(id, "engtype_")
			if !ok {
				name = id
			}
			byType[name] = max(byType[name], clampPercent(v))
			g.UtilizationPercent = max(g.UtilizationPercent, clampPercent(v))
		}
		for name, v := range byType {
			g.Engines = append(g.Engines, EngineUsage{msg.Raw(name), v})
		}
		slices.SortFunc(g.Engines, func(a, b EngineUsage) int { return strings.Compare(a.Name.Text, b.Name.Text) })
		var memory []struct{ DedicatedUsage, SharedUsage uint64 }
		if wmi.Query("SELECT DedicatedUsage, SharedUsage FROM Win32_PerfFormattedData_GPUPerformanceCounters_GPUAdapterMemory", &memory) == nil {
			for _, m := range memory {
				g.MemoryInUse += m.DedicatedUsage
				g.SharedMemory += m.SharedUsage
			}
		}
		done <- g
	}()
	select {
	case g := <-done:
		return g, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(1200 * time.Millisecond):
		return nil, nil
	}
}
