package menubar

import (
	"fmt"
	"math"
	"strings"
	"time"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/menubar/locales"
)

const (
	minRateScale = 4096.0 // 4 KB/s floor so idle network/disk doesn't magnify noise
	// maxHistory is how many samples the charts span, about four minutes, and historySpan is how old one may be.
	maxHistory  = 120
	historySpan = 4*time.Minute + 10*time.Second
	// barsSpan is the time the bars of a panel cover, a little less than the history so that a full one reaches the left edge.
	barsSpan = 236 * time.Second
)

// splitBytes splits format.Bytes output ("23.8 GB") into its number ("23.8") and unit ("GB").
func splitBytes(n uint64) (value, unit string) {
	s := format.Bytes(int64(min(n, math.MaxInt64)))
	if v, u, ok := strings.Cut(s, " "); ok {
		return v, u
	}
	return s, ""
}

// compactRate formats a bytes/sec rate for narrow menu bar slots (e.g. "0 B/s", "50K", "3.6M", "1.2G").
func compactRate(bps float64) string {
	if bps < 0 || math.IsNaN(bps) {
		bps = 0
	}
	units := [...]string{"B", "K", "M", "G", "T"}
	unit := 0
	for bps >= 999.5 && unit < len(units)-1 {
		bps /= 1000
		unit++
	}
	if unit == 0 || bps >= 99.95 {
		return fmt.Sprintf("%.0f%s", bps, units[unit])
	}
	return fmt.Sprintf("%.1f%s", bps, units[unit])
}

// formatRate formats a bytes/sec rate for popover detail labels (e.g. "38.4 MB/s").
func formatRate(bps float64) string {
	if bps < 0 || math.IsNaN(bps) {
		bps = 0
	}
	return format.Bytes(int64(math.Round(bps))) + "/s"
}

// formatUptime formats a system boot time relative to now (e.g. "1 day 10 hr", "45 min").
func formatUptime(msgs locales.Messages, boot, now time.Time) string {
	if boot.IsZero() || !now.After(boot) {
		return "—"
	}
	d := now.Sub(boot)
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	switch {
	case days > 0:
		return msgs.UptimeDays(days, hours)
	case hours > 0:
		return msgs.UptimeHours(hours, mins)
	default:
		return msgs.UptimeMinutes(max(mins, 1))
	}
}

// coreGroupAverages splits per-core CPU percentages into efficiency-core and performance-core averages on Apple Silicon.
func coreGroupAverages(perCore []float64, effCount, perfCount int) (effAvg, perfAvg float64, ok bool) {
	if effCount <= 0 || perfCount <= 0 || len(perCore) < effCount+perfCount {
		return 0, 0, false
	}
	var effSum, perfSum float64
	for i := range effCount {
		effSum += perCore[i]
	}
	for i := effCount; i < effCount+perfCount; i++ {
		perfSum += perCore[i]
	}
	return effSum / float64(effCount), perfSum / float64(perfCount), true
}

// cpuParts are the apps' share of the processor and the system's on top of it.
func cpuParts(samples []sysinfo.Vitals, l look) []part {
	user, system := make([]float64, len(samples)), make([]float64, len(samples))
	for i, v := range samples {
		switch {
		case v.CPU == nil:
			user[i], system[i] = math.NaN(), math.NaN()
		case v.CPU.UserPercent > 0 || v.CPU.SystemPercent > 0:
			user[i], system[i] = v.CPU.UserPercent/100, v.CPU.SystemPercent/100
		default:
			user[i] = v.CPU.Percent / 100
		}
	}
	return []part{{values: user, tint: l.main}, {values: system, tint: l.second}}
}

// memoryParts are what the apps, the kernel and the compressor hold, in the order of their ring.
func memoryParts(samples []sysinfo.Vitals, l look) []part {
	app, wired, compressed := make([]float64, len(samples)), make([]float64, len(samples)), make([]float64, len(samples))
	for i, v := range samples {
		m := v.Memory
		switch {
		case m == nil || m.Total == 0:
			app[i], wired[i], compressed[i] = math.NaN(), math.NaN(), math.NaN()
		case m.App+m.Wired+m.Compressed > 0:
			total := float64(m.Total)
			app[i], wired[i], compressed[i] = float64(m.App)/total, float64(m.Wired)/total, float64(m.Compressed)/total
		default:
			app[i] = float64(m.Used) / float64(m.Total)
		}
	}
	return []part{{values: app, tint: l.main}, {values: wired, tint: l.second}, {values: compressed, tint: l.third}}
}

// coreValues is the history of one logical core.
func coreValues(samples []sysinfo.Vitals, core int) []float64 {
	values := make([]float64, len(samples))
	for i, v := range samples {
		values[i] = math.NaN()
		if v.CPU != nil && core < len(v.CPU.PerCore) {
			values[i] = v.CPU.PerCore[core] / 100
		}
	}
	return values
}

// appendVitals drops what is older than the charts show, also after sleep or a pause in the sampling, so that their peaks stay true. Only the latest sample keeps its interfaces, and only the latest that did not skip them its processes, which nothing reads from the others.
func appendVitals(ring []sysinfo.Vitals, v sysinfo.Vitals) []sysinfo.Vitals {
	for len(ring) > 0 && (len(ring) >= maxHistory || v.At.Sub(ring[0].At) >= historySpan) {
		ring = ring[1:]
	}
	out := make([]sysinfo.Vitals, len(ring)+1)
	copy(out, ring)
	if n := len(ring); n > 0 {
		out[n-1].Interfaces = nil
	}
	if v.Skipped&sysinfo.WithProcesses == 0 {
		for i := range ring {
			out[i].Processes = nil
		}
	}
	out[len(ring)] = v
	return out
}
