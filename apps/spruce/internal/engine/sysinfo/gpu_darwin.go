package sysinfo

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"howett.net/plist"
	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/msg"
)

// ioregGPU lists IOAccelerator services and their PerformanceStatistics as a plist array.
var ioregGPU = execx.Command{Name: "/usr/sbin/ioreg", Args: []string{"-r", "-d", "1", "-c", "IOAccelerator", "-a"}, Timeout: ioregTimeout}

func readGPU(ctx context.Context, runner execx.Runner, _ *Readings) (*GPUStats, error) {
	if runner == nil {
		return nil, nil
	}
	out, err := runner.Run(ctx, ioregGPU)
	if err != nil {
		return nil, fmt.Errorf("sysinfo: ioreg IOAccelerator: %w", err)
	}
	return parseIOAccelerator(out.Stdout)
}

func parseIOAccelerator(out []byte) (*GPUStats, error) {
	if len(bytes.TrimSpace(out)) == 0 {
		return nil, nil
	}
	var services []map[string]any
	if _, err := plist.Unmarshal(out, &services); err != nil {
		return nil, fmt.Errorf("sysinfo: parse ioreg gpu plist: %w", err)
	}
	for _, props := range services {
		stats, _ := props["PerformanceStatistics"].(map[string]any)
		if stats == nil {
			continue
		}
		g := &GPUStats{}
		if model, ok := props["model"].(string); ok {
			g.Model = model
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
		// Discrete Radeon drivers report video memory independently of
		// system memory. Free VRAM excludes caches, so it cannot be added
		// to the in-use counter to infer the card's capacity.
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
		return g, nil
	}
	return nil, nil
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
