package sysinfo

import (
	"context"
	"strings"

	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/msg"
)

// readGPU reads the IOAccelerator services of the I/O Registry, which hold what Activity Monitor's GPU window shows.
func readGPU(context.Context, execx.Runner, *Readings) (*GPUStats, error) {
	registry, err := loadIORegistry()
	if err != nil {
		return nil, err
	}
	services, err := registry.list("IOAccelerator", "model", "IOClass", "gpu-core-count", "PerformanceStatistics")
	if err != nil {
		return nil, err
	}
	return acceleratorStats(services), nil
}

// acceleratorStats describes the first accelerator that reports its utilization; nil when none does.
func acceleratorStats(services []map[string]any) *GPUStats {
	for _, props := range services {
		stats, _ := props["PerformanceStatistics"].(map[string]any)
		if stats == nil {
			continue
		}
		g := &GPUStats{}
		if model, ok := props["model"].(string); ok {
			g.Model = model
		}
		if n, ok := integer(props["gpu-core-count"]); ok && n > 0 {
			g.Cores = int(n)
		}
		if v, ok := plistFloat(stats["Device Utilization %"]); ok {
			g.UtilizationPercent = clampPercent(v)
		} else {
			continue
		}
		if v, ok := plistFloat(stats["Renderer Utilization %"]); ok {
			g.RendererPercent = clampPercent(v)
			g.Engines = append(g.Engines, EngineUsage{msg.New("maintenance.gpuRenderer", nil), g.RendererPercent})
		}
		if v, ok := plistFloat(stats["Tiler Utilization %"]); ok {
			g.TilerPercent = clampPercent(v)
			g.Engines = append(g.Engines, EngineUsage{msg.New("maintenance.gpuTiler", nil), g.TilerPercent})
		}
		if v, ok := plistUint64(stats["In use system memory"]); ok {
			g.MemoryInUse = v
		}
		if v, ok := plistUint64(stats["Alloc system memory"]); ok {
			g.MemoryAllocated = v
		}
		// Discrete Radeon drivers report video memory independently of system memory. Free VRAM excludes caches, so it cannot be added to the in-use counter to infer the card's capacity.
		if used, ok := plistUint64(stats["inUseVidMemoryBytes"]); ok {
			g.MemoryInUse = used
			g.MemoryAllocated = 0
			g.SharedMemory, _ = plistUint64(stats["inUseSysMemoryBytes"])
		}
		if g.Model == "" {
			name, _ := props["IOClass"].(string)
			if _, part, ok := strings.Cut(name, "_AMDNavi"); ok {
				chip, found := strings.CutSuffix(part, "GraphicsAccelerator")
				if found && chip != "" {
					g.Model = "AMD Radeon · Navi " + chip
				}
			}
		}
		counter := func(key string) *float64 {
			v, ok := plistFloat(stats[key])
			if !ok || v < 0 {
				return nil
			}
			return &v
		}
		device := GPUDevice{Temperature: counter("Temperature(C)"), Power: counter("Total Power(W)"), FanRPM: counter("Fan Speed(RPM)"), CoreMHz: counter("Core Clock(MHz)"), MemoryMHz: counter("Memory Clock(MHz)")}
		if free, ok := plistUint64(stats["vramFreeBytes"]); ok {
			device.FreeVRAM = &free
		}
		if device != (GPUDevice{}) {
			g.Device = &device
		}
		return g
	}
	return nil
}

func plistFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case uint64:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, true
	case int:
		return float64(n), true
	}
	return 0, false
}

func plistUint64(v any) (uint64, bool) {
	switch n := v.(type) {
	case uint64:
		return n, true
	case int64:
		if n >= 0 {
			return uint64(n), true
		}
	case int:
		if n >= 0 {
			return uint64(n), true
		}
	}
	return 0, false
}
