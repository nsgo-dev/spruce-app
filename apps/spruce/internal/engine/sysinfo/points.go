package sysinfo

import (
	"slices"
	"time"
)

// PointSpan is how far back the sampler keeps points.
const PointSpan = time.Hour

// Point is what a chart draws of one sample: figures only, so an hour of them stays small where an hour of Vitals, each with its process table, would not. The figures of a group are valid only when its Has flag is set.
type Point struct {
	// At is wall clock time without a monotonic reading, which stands still while the machine sleeps and would close the gap that belongs there.
	At time.Time

	HasCPU                         bool
	CPUPercent, CPUUser, CPUSystem float64
	HasCPUHeat                     bool
	CPUCelsius                     float64
	HasMemory                      bool
	MemoryPercent                  float64
	MemoryUsed, MemoryApp          uint64
	MemoryWired, MemoryCompressed  uint64
	MemoryCached                   uint64
	HasGPU                         bool
	GPUPercent                     float64
	HasGPUHeat                     bool
	GPUCelsius                     float64
	// GPUWatts is known only where the graphics driver reports it.
	HasGPUWatts                     bool
	GPUWatts                        float64
	HasDiskIO                       bool
	DiskReadPerSec, DiskWritePerSec float64
	HasNetwork                      bool
	DownloadPerSec, UploadPerSec    float64
	// HasBattery is false on a machine without one.
	HasBattery     bool
	BatteryPercent float64
	// MachineWatts is Vitals.MachineWatts.
	HasMachineWatts bool
	MachineWatts    float64
	// ProcessWatts sums the processes whose energy the system reports; unknown in a sample that skipped the processes.
	HasProcessWatts bool
	ProcessWatts    float64
}

// PointOf takes the figures of v that charts draw.
func PointOf(v Vitals) Point {
	p := Point{At: v.At.Round(0)}
	if c := v.CPU; c != nil {
		p.HasCPU, p.CPUPercent, p.CPUUser, p.CPUSystem = true, c.Percent, c.UserPercent, c.SystemPercent
	}
	p.CPUCelsius, p.HasCPUHeat = v.CPUHeat()
	if m := v.Memory; m != nil {
		p.HasMemory, p.MemoryPercent, p.MemoryUsed = true, m.Percent, m.Used
		p.MemoryApp, p.MemoryWired, p.MemoryCompressed, p.MemoryCached = m.App, m.Wired, m.Compressed, m.Cached
	}
	if g := v.GPU; g != nil {
		p.HasGPU, p.GPUPercent = true, g.UtilizationPercent
		if d := g.Device; d != nil && d.Power != nil {
			p.HasGPUWatts, p.GPUWatts = true, *d.Power
		}
	}
	p.GPUCelsius, p.HasGPUHeat = v.GPUHeat()
	if d := v.DiskIO; d != nil {
		p.HasDiskIO, p.DiskReadPerSec, p.DiskWritePerSec = true, d.ReadPerSec, d.WritePerSec
	}
	if n := v.Network; n != nil {
		p.HasNetwork, p.DownloadPerSec, p.UploadPerSec = true, n.DownloadPerSec, n.UploadPerSec
	}
	if b := v.Battery; b != nil && b.Present {
		p.HasBattery, p.BatteryPercent = true, b.Percent
	}
	p.MachineWatts, p.HasMachineWatts = v.MachineWatts()
	if v.Processes != nil {
		for i := range v.Processes.All {
			if w := v.Processes.All[i].Watts; w != nil {
				p.HasProcessWatts = true
				p.ProcessWatts += *w
			}
		}
	}
	return p
}

// AppendPoint returns a new slice of points (oldest first) with each of next in turn at its end and without the ones more than PointSpan older than it. A point already there changes nothing, so a page can start with Sampler.Points and append every sample it is sent, the kept ones it gets first included. Points later than a new one were taken before the clock was set back, and are dropped.
func AppendPoint(points []Point, next ...Point) []Point {
	out := slices.Clone(points)
	for _, p := range next {
		out = addPoint(out, p)
	}
	return out
}

// addPoint is AppendPoint of one point changing points in place.
func addPoint(points []Point, p Point) []Point {
	i, found := slices.BinarySearchFunc(points, p, func(a, b Point) int { return a.At.Compare(b.At) })
	if found {
		return points
	}
	return trimPoints(append(points[:i], p), p.At)
}

// trimPoints drops the points more than PointSpan before now.
func trimPoints(points []Point, now time.Time) []Point {
	i := slices.IndexFunc(points, func(p Point) bool { return now.Sub(p.At) <= PointSpan })
	if i < 0 {
		i = len(points)
	}
	return slices.Delete(points, 0, i)
}
