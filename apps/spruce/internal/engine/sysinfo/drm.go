package sysinfo

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"spruce/apps/spruce/internal/engine/msg"
)

// DRM fdinfo can expose the same client via several descriptors. Key by
// device and client ID, keeping only one copy of each cumulative counter.
type drmKey struct{ device, client, engine string }
type drmCounters map[drmKey]uint64

func (out drmCounters) add(fdinfo string) {
	var driver, device, id string
	var counters []string
	for line := range strings.SplitSeq(fdinfo, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch key {
		case "drm-driver":
			driver = strings.TrimSpace(value)
		case "drm-pdev":
			device = strings.TrimSpace(value)
		case "drm-client-id":
			id = strings.TrimSpace(value)
		default:
			if strings.HasPrefix(key, "drm-engine-") {
				counters = append(counters, line)
			}
		}
	}
	if (driver != "i915" && driver != "xe") || id == "" {
		return
	}
	for _, line := range counters {
		engine, v, _ := strings.Cut(strings.TrimPrefix(line, "drm-engine-"), ":")
		fields := strings.Fields(v)
		if len(fields) != 2 || fields[1] != "ns" {
			continue
		}
		if n, err := strconv.ParseUint(fields[0], 10, 64); err == nil {
			k := drmKey{device, id, engine}
			out[k] = max(out[k], n)
		}
	}
}

func intelGPU(before, now drmCounters, seconds float64) *GPUStats {
	if seconds <= 0 {
		return nil
	}
	totals := map[string]float64{}
	for k, n := range now {
		if prior, ok := before[k]; ok && n >= prior {
			totals[k.engine] += float64(n-prior) / 1e9 / seconds * 100
		}
	}
	if len(totals) == 0 {
		return nil
	}
	g := &GPUStats{Model: "Intel · DRM"}
	for engine, n := range totals {
		pct := clampPercent(n)
		g.Engines = append(g.Engines, EngineUsage{msg.Raw(engine), pct})
		g.UtilizationPercent = max(g.UtilizationPercent, pct)
	}
	slices.SortFunc(g.Engines, func(a, b EngineUsage) int { return cmp.Compare(a.Name.Text, b.Name.Text) })
	return g
}
