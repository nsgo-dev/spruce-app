package menubar

import (
	"fmt"
	"math"
	"strings"
	"time"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/format"
)

const (
	minRateScale = 4096.0 // 4 KB/s floor so idle network/disk doesn't magnify noise
	maxHistory   = 60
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
	switch {
	case bps < 1000:
		return fmt.Sprintf("%.0fB", bps)
	case bps < 1000*1000:
		v := bps / 1000
		if v >= 100 {
			return fmt.Sprintf("%.0fK", v)
		}
		return fmt.Sprintf("%.1fK", v)
	case bps < 1000*1000*1000:
		v := bps / (1000 * 1000)
		if v >= 100 {
			return fmt.Sprintf("%.0fM", v)
		}
		return fmt.Sprintf("%.1fM", v)
	default:
		return fmt.Sprintf("%.1fG", bps/(1000*1000*1000))
	}
}

// formatRate formats a bytes/sec rate for popover detail labels (e.g. "38.4 MB/s").
func formatRate(bps float64) string {
	if bps < 0 || math.IsNaN(bps) {
		bps = 0
	}
	return format.Bytes(int64(math.Round(bps))) + "/s"
}

// splitRate splits formatRate into number and unit ("38.4", "MB/s").
func splitRate(bps float64) (value, unit string) {
	s := formatRate(bps)
	if v, u, ok := strings.Cut(s, " "); ok {
		return v, u
	}
	return s, ""
}

// formatUptime formats a system boot time relative to now (e.g. "1天 10小时", "45 分钟").
func formatUptime(boot, now time.Time) string {
	if boot.IsZero() || !now.After(boot) {
		return "—"
	}
	d := now.Sub(boot)
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	switch {
	case days > 0:
		return fmt.Sprintf("%d天 %d小时", days, hours)
	case hours > 0:
		return fmt.Sprintf("%d小时 %d分钟", hours, mins)
	default:
		return fmt.Sprintf("%d 分钟", max(mins, 1))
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

// cpuMatrixSeries builds stacked system (bottom) + user (top) series for the CPU CapsuleChart.
func cpuMatrixSeries(samples []sysinfo.Vitals, c indicatorColors) []TelemetrySeries {
	sysVals := make([]float64, len(samples))
	usrVals := make([]float64, len(samples))
	for i, v := range samples {
		if v.CPU == nil {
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
		{Values: sysVals, Color: c.cpuSys},
		{Values: usrVals, Color: c.cpuUser},
	}
}

// memoryMatrixSeries builds stacked wired (bottom) + compressed (middle) + app (top) series for the Memory CapsuleChart.
func memoryMatrixSeries(samples []sysinfo.Vitals, c indicatorColors) []TelemetrySeries {
	wiredVals := make([]float64, len(samples))
	compVals := make([]float64, len(samples))
	appVals := make([]float64, len(samples))
	for i, v := range samples {
		m := v.Memory
		if m == nil || m.Total == 0 {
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
		{Values: wiredVals, Color: c.memWired},
		{Values: compVals, Color: c.memComp},
		{Values: appVals, Color: c.memApp},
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
			continue
		}
		upVals[i] = clamp01(v.Network.UploadPerSec / top)
		downVals[i] = clamp01(v.Network.DownloadPerSec / top)
	}
	return []TelemetrySeries{
		{Values: upVals, Color: c.netUp},
		{Values: downVals, Color: c.netDown},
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
			continue
		}
		writeVals[i] = clamp01(v.DiskIO.WritePerSec / top)
		readVals[i] = clamp01(v.DiskIO.ReadPerSec / top)
	}
	return []TelemetrySeries{
		{Values: writeVals, Color: c.diskWrite},
		{Values: readVals, Color: c.diskRead},
	}
}

// appendVitals appends v to ring, keeping at most maxHistory samples.
func appendVitals(ring []sysinfo.Vitals, v sysinfo.Vitals) []sysinfo.Vitals {
	n := len(ring) + 1
	if n > maxHistory {
		n = maxHistory
	}
	out := make([]sysinfo.Vitals, n)
	if len(ring) >= maxHistory {
		copy(out, ring[len(ring)-(maxHistory-1):])
	} else {
		copy(out, ring)
	}
	out[n-1] = v
	return out
}
