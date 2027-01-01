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
	maxHistory   = 30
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

// cpuMatrixSeries builds stacked system (bottom) + user (top) series for the CPU chart.
func cpuMatrixSeries(samples []sysinfo.Vitals, c indicatorColors) []TelemetrySeries {
	sysVals := make([]float64, len(samples))
	usrVals := make([]float64, len(samples))
	for i, v := range samples {
		if v.CPU == nil {
			sysVals[i], usrVals[i] = math.NaN(), math.NaN()
			continue
		}
		if v.CPU.UserPercent > 0 || v.CPU.SystemPercent > 0 {
			sysVals[i] = clamp01(v.CPU.SystemPercent / 100)
			usrVals[i] = clamp01(v.CPU.UserPercent / 100)
		} else {
			usrVals[i] = clamp01(v.CPU.Percent / 100)
		}
	}
	return []TelemetrySeries{
		{Values: sysVals, Color: c.secondary},
		{Values: usrVals, Color: c.primary},
	}
}

// memoryMatrixSeries builds stacked wired (bottom) + compressed (middle) + app (top) series for the Memory chart.
func memoryMatrixSeries(samples []sysinfo.Vitals, c indicatorColors) []TelemetrySeries {
	wiredVals := make([]float64, len(samples))
	compVals := make([]float64, len(samples))
	appVals := make([]float64, len(samples))
	for i, v := range samples {
		m := v.Memory
		if m == nil || m.Total == 0 {
			wiredVals[i], compVals[i], appVals[i] = math.NaN(), math.NaN(), math.NaN()
			continue
		}
		tot := float64(m.Total)
		if m.App > 0 || m.Wired > 0 || m.Compressed > 0 {
			wiredVals[i] = clamp01(float64(m.Wired) / tot)
			compVals[i] = clamp01(float64(m.Compressed) / tot)
			appVals[i] = clamp01(float64(m.App) / tot)
		} else {
			appVals[i] = clamp01(float64(m.Used) / tot)
		}
	}
	return []TelemetrySeries{
		{Values: wiredVals, Color: c.secondary},
		{Values: compVals, Color: c.compressed},
		{Values: appVals, Color: c.primary},
	}
}

// networkMatrixSeries builds stacked upload (bottom) + download (top) series normalized to the recent peak throughput.
func networkMatrixSeries(samples []sysinfo.Vitals, c indicatorColors) []TelemetrySeries {
	top := minRateScale
	for _, v := range samples {
		if v.Network != nil {
			if sum := v.Network.DownloadPerSec + v.Network.UploadPerSec; sum > top {
				top = sum
			}
		}
	}
	upVals := make([]float64, len(samples))
	downVals := make([]float64, len(samples))
	for i, v := range samples {
		if v.Network == nil {
			upVals[i], downVals[i] = math.NaN(), math.NaN()
			continue
		}
		upVals[i] = clamp01(v.Network.UploadPerSec / top)
		downVals[i] = clamp01(v.Network.DownloadPerSec / top)
	}
	return []TelemetrySeries{
		{Values: upVals, Color: c.secondary},
		{Values: downVals, Color: c.primary},
	}
}

// diskMatrixSeries builds stacked write (bottom) + read (top) series normalized to the recent peak throughput.
func diskMatrixSeries(samples []sysinfo.Vitals, c indicatorColors) []TelemetrySeries {
	top := minRateScale
	for _, v := range samples {
		if v.DiskIO != nil {
			if sum := v.DiskIO.ReadPerSec + v.DiskIO.WritePerSec; sum > top {
				top = sum
			}
		}
	}
	writeVals := make([]float64, len(samples))
	readVals := make([]float64, len(samples))
	for i, v := range samples {
		if v.DiskIO == nil {
			writeVals[i], readVals[i] = math.NaN(), math.NaN()
			continue
		}
		writeVals[i] = clamp01(v.DiskIO.WritePerSec / top)
		readVals[i] = clamp01(v.DiskIO.ReadPerSec / top)
	}
	return []TelemetrySeries{
		{Values: writeVals, Color: c.secondary},
		{Values: readVals, Color: c.primary},
	}
}

// Drop old samples after sleep or a sampling pause so one-minute peaks stay accurate.
func appendVitals(ring []sysinfo.Vitals, v sysinfo.Vitals) []sysinfo.Vitals {
	for len(ring) > 0 && (len(ring) >= maxHistory || v.At.Sub(ring[0].At) >= time.Minute) {
		ring = ring[1:]
	}
	out := make([]sysinfo.Vitals, len(ring)+1)
	copy(out, ring)
	out[len(ring)] = v
	return out
}
