package health

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

// FormatPercent renders a percent rounded to a whole number, e.g. "23%".
func FormatPercent(v float64) string {
	return strconv.Itoa(int(math.Round(max(0, v)))) + "%"
}

// FormatProcessCPU renders a process's CPU percent (of one logical CPU, so it can pass 100) with one decimal below 10, as Activity Monitor does: "0.4%", "12%", "250%".
func FormatProcessCPU(v float64) string {
	v = max(0, v)
	if v < 10 {
		return strconv.FormatFloat(v, 'f', 1, 64) + "%"
	}
	return strconv.Itoa(int(math.Round(v))) + "%"
}

// FormatBytes renders a byte count as the file manager counts it (format.Bytes), rounding a fractional one.
func FormatBytes(v float64) string {
	if math.IsNaN(v) {
		return format.Bytes(0)
	}
	return format.Bytes(int64(math.Round(v)))
}

// FormatMemory renders a size of the memory, which every system counts in 1024s: a Mac with 48 GB is one with 48 GB here too, where FormatBytes would say 51.5.
func FormatMemory(v uint64) string {
	return format.BytesIn(int64(min(v, math.MaxInt64)), true)
}

// FormatWatts renders a power, e.g. "71.8 W", "2.97 W", "637 mW".
func FormatWatts(w float64) string {
	switch w = max(w, 0); {
	case w == 0:
		return "0 W"
	case w < 0.9995:
		return strconv.Itoa(int(math.Round(w*1000))) + " mW"
	case w < 9.995:
		return strconv.FormatFloat(w, 'f', 2, 64) + " W"
	}
	return strconv.FormatFloat(w, 'f', 1, 64) + " W"
}

// FormatHeat renders a temperature, e.g. "52 °C".
func FormatHeat(celsius float64) string { return strconv.FormatFloat(celsius, 'f', 0, 64) + " °C" }

// FormatRate renders a throughput in bytes per second, e.g. "1.2 MB/s".
func FormatRate(bytesPerSecond float64) string { return FormatBytes(bytesPerSecond) + "/s" }

// FormatLoad renders the 1, 5 and 15 minute load averages, e.g. "2.31 / 1.98 / 1.75".
func FormatLoad(l sysinfo.LoadAverage) string {
	return strings.Join([]string{
		strconv.FormatFloat(l.One, 'f', 2, 64), strconv.FormatFloat(l.Five, 'f', 2, 64), strconv.FormatFloat(l.Fifteen, 'f', 2, 64),
	}, " / ")
}

// FormatMinutes renders a battery time estimate, e.g. "45 min", "2 hr 5 min", "3 hr".
func FormatMinutes(m locales.Messages, minutes float64) string {
	n := int(math.Round(max(0, minutes)))
	hours, rest := n/60, n%60
	switch {
	case n < 60:
		return m.DurationMinutes(n)
	case rest == 0:
		return m.DurationHours(hours)
	}
	return m.DurationHoursMinutes(hours, rest)
}

// FormatUptime renders how long the system has been up, e.g. "12 min", "5 hr 3 min", "3 days 4 hr".
func FormatUptime(m locales.Messages, d time.Duration) string {
	minutes := int(max(0, d) / time.Minute)
	hours := minutes / 60
	days, rest := hours/24, hours%24
	switch {
	case minutes < 1:
		return m.DurationUnderAMinute()
	case hours < 24:
		return FormatMinutes(m, float64(minutes))
	case rest == 0:
		return m.DurationDays(days)
	}
	return m.DurationDaysHours(days, rest)
}

// booted reports whether t is a time the system can have started at, rather than an unknown one.
func booted(t time.Time) bool { return !t.IsZero() && t.UTC().Year() > 1 }

// FormatBootTime renders when the system started in local time, without the year, e.g. "Nov 11, 9:12 AM"; "" for an unknown time.
func FormatBootTime(m locales.Messages, f format.Format, t time.Time) string {
	if !booted(t) {
		return ""
	}
	t = t.Local()
	return m.BootTime(f.MonthDay(t, t), f.Clock(t))
}

// BatteryStateText describes what the battery is doing, or "" when unknown.
func BatteryStateText(m locales.Messages, s sysinfo.BatteryState) string {
	switch s {
	case sysinfo.BatteryCharging:
		return m.BatteryCharging()
	case sysinfo.BatteryDischarging:
		return m.BatteryDischarging()
	case sysinfo.BatteryFull:
		return m.BatteryFull()
	case sysinfo.BatteryNotCharging:
		return m.BatteryNotCharging()
	}
	return ""
}

// BatteryTimeText is the time estimate for the battery's state, e.g. "About 3 hr 5 min left" or "38 min until full"; "" when there is none.
func BatteryTimeText(m locales.Messages, s sysinfo.BatteryState, minutes *int) string {
	if minutes == nil || *minutes <= 0 {
		return ""
	}
	switch s {
	case sysinfo.BatteryDischarging:
		return m.BatteryTimeLeft(FormatMinutes(m, float64(*minutes)))
	case sysinfo.BatteryCharging:
		return m.BatteryTimeToFull(FormatMinutes(m, float64(*minutes)))
	}
	return ""
}

// BatteryCaption is the battery card's line under the charge, e.g. "Charging · 38 min until full"; "" when neither part is known.
func BatteryCaption(m locales.Messages, b sysinfo.BatteryStats) string {
	var parts []string
	for _, s := range []string{BatteryStateText(m, b.State), BatteryTimeText(m, b.State, b.MinutesRemaining)} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " · ")
}

// PressureText names a memory pressure level as Activity Monitor's graph colours it.
func PressureText(m locales.Messages, p sysinfo.MemoryPressure) string {
	switch p {
	case sysinfo.PressureWarning:
		return m.PressureWarning()
	case sysinfo.PressureCritical:
		return m.PressureCritical()
	}
	return m.PressureNormal()
}

// CoresText describes the CPU's cores, e.g. "12 cores (8 performance + 4 efficiency)" or "8 cores, 16 threads"; "" when unknown.
func CoresText(m locales.Messages, info sysinfo.SystemInfo) string {
	physical, logical := info.PhysicalCores, info.LogicalCores
	kinds := info.PerformanceCores > 0 && info.EfficiencyCores > 0
	switch {
	case physical <= 0 && logical <= 0:
		return ""
	case physical <= 0:
		return m.CoresThreadsOnly(logical)
	case kinds && logical > physical:
		return m.CoresKindsThreads(physical, info.PerformanceCores, info.EfficiencyCores, logical)
	case kinds:
		return m.CoresKinds(physical, info.PerformanceCores, info.EfficiencyCores)
	case logical > physical:
		return m.CoresThreads(physical, logical)
	}
	return m.CoresPhysical(physical)
}

// CPUFoot is the line beside the CPU page's title, the model and the cores, e.g. "Apple M4 Max · 12 cores"; "" when neither is known. The kinds of cores do not fit beside the ranges in every language, and the cores' own card tells them apart.
func CPUFoot(m locales.Messages, info sysinfo.SystemInfo) string {
	info.PerformanceCores, info.EfficiencyCores = 0, 0
	var parts []string
	for _, s := range []string{info.CPUModel, CoresText(m, info)} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " · ")
}

// OSText renders the system's name and version, e.g. "macOS 26.1" or "Windows 11 Pro 24H2"; the build number has its own row on the 系统 card so the headline fits on one line.
func OSText(info sysinfo.SystemInfo) string {
	var parts []string
	for _, s := range []string{info.OSName, info.OSVersion} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " ")
}

// UptimeText is the 系统 card's 已运行 row: 无法读取 without a boot time, 正在读取… before the first sample, else the time from boot to the latest sample, so it moves with the samples.
func UptimeText(m locales.Messages, info sysinfo.SystemInfo, latest *sysinfo.Vitals) string {
	switch {
	case !booted(info.BootTime):
		return m.Unreadable()
	case latest == nil:
		return m.Reading()
	}
	return FormatUptime(m, latest.At.Sub(info.BootTime))
}

// startedText is when a process started, to the second in local time and without the year, as its inspector shows it; "" where that is unknown.
func startedText(cx *core.Scope, m locales.Messages, p sysinfo.ProcessUsage) string {
	if p.Created <= 0 {
		return ""
	}
	t := time.UnixMilli(p.Created).Local()
	lang := i18n.Language(cx)
	// Chinese keeps the figures alone, month and day first, which no pattern of the language writes.
	if strings.HasPrefix(lang, "zh") {
		return m.InspectorStarted(t.Format("01-02 15:04:05"))
	}
	return m.InspectorStarted(i18n.FormatDate(i18n.WithHourCycle(cx, lang), t, i18n.DateOptions{Skeleton: "MMMdjms"}))
}

// Level is how full a meter is, which colours its fill.
type Level uint8

// The levels.
const (
	LevelNormal Level = iota
	LevelWarning
	LevelCritical
)

// UsageLevel is the level of a disk that is percent used: warning from 85, critical from 95.
func UsageLevel(percent float64) Level {
	switch {
	case percent >= 95:
		return LevelCritical
	case percent >= 85:
		return LevelWarning
	}
	return LevelNormal
}

// PressureLevel is the memory meter's level from the kernel's memory pressure.
func PressureLevel(p sysinfo.MemoryPressure) Level {
	switch p {
	case sysinfo.PressureCritical:
		return LevelCritical
	case sysinfo.PressureWarning:
		return LevelWarning
	}
	return LevelNormal
}

// BatteryLevel is critical while the battery runs the machine at 10% or less.
func BatteryLevel(b sysinfo.BatteryStats) Level {
	if b.State == sysinfo.BatteryDischarging && b.Percent <= 10 {
		return LevelCritical
	}
	return LevelNormal
}

// DiskUsedPercent is the share of the system volume in use, 0 to 100.
func DiskUsedPercent(d sysinfo.DiskUsage) float64 {
	if d.Total == 0 {
		return 0
	}
	return float64(d.Used) / float64(d.Total) * 100
}

// SwapLabel names the swap space as the system does: 页面文件 on Windows, 交换内存 elsewhere.
func SwapLabel(m locales.Messages, goos string) string {
	if goos == "windows" {
		return m.SwapPageFile()
	}
	return m.SwapSpace()
}

// ProcessCPU is a process list's CPU cell, "—" when unknown.
func ProcessCPU(p sysinfo.ProcessUsage) string {
	if p.CPUPercent == nil {
		return "—"
	}
	return FormatProcessCPU(*p.CPUPercent)
}

// ProcessMemory is a process list's memory cell, "—" when unknown.
func ProcessMemory(p sysinfo.ProcessUsage) string {
	if p.Memory == nil {
		return "—"
	}
	return FormatMemory(*p.Memory)
}

// MaxSampleGap is the longest gap between two samples a chart draws a line across; a longer one (sampling stopped while the page was away) leaves the line broken.
const MaxSampleGap = 5 * time.Second

// Chart is what a sparkline draws: X in Unix seconds, oldest first, and one column per series with NaN where a value is missing.
type Chart struct {
	X []float64
	Y [][]float64
}

// Picker reads one series' value from a sample; ok is false where it could not be read.
type Picker func(v sysinfo.Vitals) (value float64, ok bool)

// ChartData turns samples (oldest first) into a Chart with one column per picker. A NaN row is inserted into a gap longer than MaxSampleGap so the line breaks there.
func ChartData(samples []sysinfo.Vitals, pickers ...Picker) Chart {
	return chartOf(samples, func(v sysinfo.Vitals) time.Time { return v.At }, pickers)
}

// PointChart is ChartData for the figures kept of the last hour.
func PointChart(points []sysinfo.Point, pickers ...func(sysinfo.Point) (float64, bool)) Chart {
	return chartOf(points, func(p sysinfo.Point) time.Time { return p.At }, pickers)
}

func chartOf[S any, P ~func(S) (float64, bool)](samples []S, at func(S) time.Time, pickers []P) Chart {
	c := Chart{Y: make([][]float64, len(pickers))}
	gap := MaxSampleGap.Seconds()
	var prev float64
	has := false
	for _, v := range samples {
		if at(v).IsZero() {
			continue
		}
		x := float64(at(v).UnixNano()) / 1e9
		if has && x-prev > gap {
			c.X = append(c.X, (prev+x)/2)
			for i := range c.Y {
				c.Y[i] = append(c.Y[i], math.NaN())
			}
		}
		c.X = append(c.X, x)
		for i, pick := range pickers {
			y := math.NaN()
			if value, ok := pick(v); ok {
				y = value
			}
			c.Y[i] = append(c.Y[i], y)
		}
		prev, has = x, true
	}
	return c
}

// Point is a point of a chart in its own units.
type Point struct{ X, Y float64 }

// Segments splits series i into runs of points between missing values: each is drawn as one line, so the line breaks where a value is missing.
func (c Chart) Segments(i int) [][]Point {
	var out [][]Point
	var cur []Point
	for j, x := range c.X {
		y := c.Y[i][j]
		if math.IsNaN(y) || math.IsInf(y, 0) {
			if len(cur) > 0 {
				out = append(out, cur)
				cur = nil
			}
			continue
		}
		cur = append(cur, Point{x, y})
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// Top is the top of the chart's y axis: fixed when fixed is above 0 (100 for percentages), else 15% above the highest value but never below minTop.
func (c Chart) Top(fixed, minTop float64) float64 {
	if fixed > 0 {
		return fixed
	}
	top := 0.0
	for _, col := range c.Y {
		for _, y := range col {
			if !math.IsNaN(y) && !math.IsInf(y, 0) {
				top = max(top, y)
			}
		}
	}
	return max(top, minTop) * 1.15
}

// HistoryLength is how many samples the page keeps: two minutes at one every two seconds, like the sampler.
const HistoryLength = 60

// AppendSample returns samples with next added, oldest first, keeping the newest HistoryLength. A sample no newer than the last one (the history the sampler sends again when the page watches again) returns samples itself. It never changes samples' backing array.
func AppendSample(samples []sysinfo.Vitals, next sysinfo.Vitals) []sysinfo.Vitals {
	if n := len(samples); n > 0 && !next.At.After(samples[n-1].At) {
		return samples
	}
	keep := samples
	if len(keep) >= HistoryLength {
		keep = keep[len(keep)-HistoryLength+1:]
	}
	out := make([]sysinfo.Vitals, 0, len(keep)+1)
	out = append(out, keep...)
	return append(out, next)
}

// processesKept is how long a list of processes stands in while newer samples skip them.
const processesKept = 2 * time.Minute

// LatestProcesses returns the newest of samples (oldest first) that did not skip the processes, as those taken for the sidebar and other pages do, so that a list is there while the first full sample is read. It is the newest of all, whatever that holds, when the last list is older than processesKept, and nil without samples.
func LatestProcesses(samples []sysinfo.Vitals) *sysinfo.Vitals {
	last := newest(samples)
	for i := len(samples) - 1; i >= 0; i-- {
		v := &samples[i]
		// Wall clock time, as the monotonic one stands still while the computer sleeps.
		if last.At.Round(0).Sub(v.At) > processesKept {
			break
		}
		if v.Skipped&sysinfo.WithProcesses == 0 {
			return v
		}
	}
	return last
}

// count writes a number with the separators of the language, "" for none.
func count(cx *core.Scope, n int) string {
	if n <= 0 {
		return ""
	}
	return i18n.FormatInteger(i18n.Language(cx), float64(n))
}
