package sysinfo

import (
	"cmp"
	"context"
	"slices"
	"time"
)

// Source reads the machine. Implementations must be safe for concurrent use: a sampler that stops and starts again may briefly overlap two reads.
type Source interface {
	// Read takes the counters and gauges of one instant, with the details asked for. A metric that fails is left nil and its error recorded in Readings.Errors; Read itself never fails. Without any detail it lists no process and starts no helper process, so it can run for as long as a window shows.
	Read(ctx context.Context, detail Detail) Readings
	// Processes reads what WithProcesses adds to a reading alone.
	Processes(ctx context.Context) ([]ProcessSample, error)
	// Battery reads the battery; a machine without one returns Present false and no error.
	Battery(ctx context.Context) (BatteryStats, error)
	// Info reads the static facts; fields that fail stay empty.
	Info(ctx context.Context) SystemInfo
}

// Metric names, the keys of Readings.Errors.
const (
	MetricCPU       = "cpu"
	MetricLoad      = "load"
	MetricMemory    = "memory"
	MetricSwap      = "swap"
	MetricPressure  = "pressure"
	MetricDisk      = "disk"
	MetricDiskIO    = "diskIo"
	MetricNetwork   = "network"
	MetricProcesses = "processes"
	MetricBattery   = "battery"
	MetricGPU       = "gpu"
	MetricCounts    = "counts"
)

// Readings are the raw values of one instant; Vitals are derived from two consecutive ones. A nil field could not be read.
type Readings struct {
	drm drmCounters
	// Skipped is what Read was not asked for and did not get as a by-product.
	Skipped Detail
	// processTime is when the processes were read, which can be another moment than At (see Sampler.seedProcesses).
	processTime time.Time
	Counts      *Counts
	// Paging holds the cumulative number of pages; nil where the system does not count them.
	Paging  *PageCount
	Sensors []Sensor
	At      time.Time
	// CPU holds each logical CPU's cumulative times.
	CPU    []CPUTime
	Load   *LoadAverage
	Memory *MemoryStats
	Disk   *DiskUsage
	// DiskIO holds cumulative byte counts by physical disk; nil when the system shows none.
	DiskIO map[string]DiskCount
	// Network holds cumulative byte counts by interface, loopback excluded.
	Network   map[string]NetCount
	GPU       *GPUStats
	Processes []ProcessSample
	// Errors says why a metric is missing, by Metric name.
	Errors map[string]error
}

// CPUTime is one logical CPU's cumulative time in seconds: Busy is everything but idle (and I/O wait), Total includes idle. User and System optionally break Busy into user-space and kernel time.
type CPUTime struct {
	Busy   float64
	Total  float64
	User   float64
	System float64
}

// DiskCount is one disk's cumulative bytes read and written.
type DiskCount struct {
	Read    uint64
	Written uint64
}

// NetCount is one interface's cumulative bytes received and sent.
type NetCount struct {
	Received uint64
	Sent     uint64
}

// PageCount is the cumulative number of pages read back from disk and written out.
type PageCount struct {
	In  uint64
	Out uint64
}

// ProcessSample is one process at one instant.
type ProcessSample struct {
	PID int32
	// Created tells a reused PID from the process that had it before (Unix milliseconds).
	Created             int64
	Parent              int32
	Executable, Command string
	Disk                *DiskCount
	EnergyNJ            *uint64
	Name                string
	// Threads is 0 and User "" when unknown.
	Threads int
	User    string
	Mine    bool
	// CPU is the cumulative user plus system time; valid when HasCPU.
	CPU    time.Duration
	HasCPU bool
	// Memory is the resident memory in bytes; valid when HasMemory.
	Memory    uint64
	HasMemory bool
}

// derive turns two consecutive readings into a sample: rates come from the change since prev (absent without prev, or when a metric is missing from either), gauges from cur. topN bounds the CPU and memory rankings.
func derive(prev *Readings, cur Readings, topN int) Vitals {
	v := Vitals{Skipped: cur.Skipped, Counts: cur.Counts, Sensors: cur.Sensors, At: cur.At, Memory: cur.Memory, Disk: cur.Disk, GPU: cur.GPU}
	if cur.DiskIO != nil {
		v.DiskTotals = &DiskCount{}
		for _, c := range cur.DiskIO {
			v.DiskTotals.Read += c.Read
			v.DiskTotals.Written += c.Written
		}
	}
	if cur.Network != nil {
		v.NetworkTotals = &NetCount{}
		for _, c := range cur.Network {
			v.NetworkTotals.Received += c.Received
			v.NetworkTotals.Sent += c.Sent
		}
	}
	var secs float64
	if prev != nil {
		secs = cur.At.Sub(prev.At).Seconds()
	}
	if secs <= 0 {
		prev = nil
	}

	if prev != nil {
		if v.GPU == nil && len(cur.drm) > 0 {
			v.GPU = intelGPU(prev.drm, cur.drm, secs)
		}
		if c, ok := cpuStats(prev.CPU, cur.CPU); ok {
			c.Load = cur.Load
			v.CPU = &c
		}
		if p, c := prev.Paging, cur.Paging; v.Memory != nil && p != nil && c != nil && c.In >= p.In && c.Out >= p.Out {
			in, out := float64(c.In-p.In)/secs, float64(c.Out-p.Out)/secs
			m := *v.Memory
			m.PageInsPerSec, m.PageOutsPerSec = &in, &out
			v.Memory = &m
		}
		if prev.DiskIO != nil && cur.DiskIO != nil {
			v.DiskIO = &DiskIO{
				ReadPerSec:  float64(sumDelta(prev.DiskIO, cur.DiskIO, func(c DiskCount) uint64 { return c.Read })) / secs,
				WritePerSec: float64(sumDelta(prev.DiskIO, cur.DiskIO, func(c DiskCount) uint64 { return c.Written })) / secs,
			}
		}
		if prev.Network != nil && cur.Network != nil {
			v.Interfaces = interfaceRates(prev.Network, cur.Network, secs)
			v.Network = &NetworkIO{
				UploadPerSec:   float64(sumDelta(prev.Network, cur.Network, func(c NetCount) uint64 { return c.Sent })) / secs,
				DownloadPerSec: float64(sumDelta(prev.Network, cur.Network, func(c NetCount) uint64 { return c.Received })) / secs,
			}
		}
	}
	if cur.Processes != nil {
		var before []ProcessSample
		if prev != nil {
			before = prev.Processes
		}
		elapsed := secs
		if prev != nil && !prev.processTime.IsZero() && !cur.processTime.IsZero() {
			elapsed = cur.processTime.Sub(prev.processTime).Seconds()
			// A panel opened just before a sample can leave too little time to measure a reliable rate. Still publish memory and process identities.
			if elapsed < 0.2 {
				before = nil
			}
		}
		v.Processes = topProcesses(before, cur.Processes, elapsed, topN)
		v.MeasuringRates = before == nil
	}
	return v
}

// cpuStats computes each CPU's use between two readings of the same CPUs. It fails when either reading is missing or the number of CPUs changed.
func cpuStats(prev, cur []CPUTime) (CPUStats, bool) {
	if len(cur) == 0 || len(prev) != len(cur) {
		return CPUStats{}, false
	}
	per := make([]float64, len(cur))
	var busy, total, user, sys float64
	for i := range cur {
		db, dt := cur[i].Busy-prev[i].Busy, cur[i].Total-prev[i].Total
		if dt > 0 && db >= 0 {
			per[i] = clampPercent(db / dt * 100)
			busy += db
			total += dt
			if du := cur[i].User - prev[i].User; du > 0 {
				user += du
			}
			if ds := cur[i].System - prev[i].System; ds > 0 {
				sys += ds
			}
		}
	}
	if total <= 0 {
		return CPUStats{}, false
	}
	return CPUStats{
		Percent:       clampPercent(busy / total * 100),
		UserPercent:   clampPercent(user / total * 100),
		SystemPercent: clampPercent(sys / total * 100),
		PerCore:       per,
	}, true
}

func clampPercent(p float64) float64 {
	return min(max(p, 0), 100)
}

// sumDelta adds up how much field grew for every key present in both maps. A counter that went backwards (reset or replaced) adds nothing, and keys that appear or disappear are ignored, so a disk plugged in or an interface coming up never reads as a burst.
func sumDelta[T any](prev, cur map[string]T, field func(T) uint64) uint64 {
	var sum uint64
	for k, c := range cur {
		p, ok := prev[k]
		if !ok {
			continue
		}
		if a, b := field(p), field(c); b >= a {
			sum += b - a
		}
	}
	return sum
}

type procID struct {
	pid     int32
	created int64
}

// topProcesses returns the topN processes by CPU (percent of one logical CPU over secs, from the change since prev) and by memory.
func topProcesses(prev, cur []ProcessSample, secs float64, topN int) *ProcessLists {
	before := make(map[procID]ProcessSample, len(prev))
	for _, p := range prev {
		before[procID{p.PID, p.Created}] = p
	}
	all := make([]ProcessUsage, 0, len(cur))
	for _, p := range cur {
		u := ProcessUsage{PID: p.PID, Created: p.Created, Parent: p.Parent, Name: p.Name, Executable: p.Executable, Command: p.Command, Threads: p.Threads, User: p.User, Mine: p.Mine}
		if p.HasCPU {
			t := p.CPU
			u.CPUTime = &t
		}
		if b, ok := before[procID{p.PID, p.Created}]; ok && secs > 0 {
			if p.Disk != nil && b.Disk != nil && p.Disk.Read >= b.Disk.Read && p.Disk.Written >= b.Disk.Written {
				u.Disk = &DiskIO{ReadPerSec: float64(p.Disk.Read-b.Disk.Read) / secs, WritePerSec: float64(p.Disk.Written-b.Disk.Written) / secs}
			}
			if p.EnergyNJ != nil && b.EnergyNJ != nil && *p.EnergyNJ >= *b.EnergyNJ {
				watts := float64(*p.EnergyNJ-*b.EnergyNJ) / 1e9 / secs
				u.Watts = &watts
			}
		}
		if p.HasMemory {
			m := p.Memory
			u.Memory = &m
		}
		if b, ok := before[procID{p.PID, p.Created}]; ok && secs > 0 && p.HasCPU && b.HasCPU && p.CPU >= b.CPU {
			pct := (p.CPU - b.CPU).Seconds() / secs * 100
			u.CPUPercent = &pct
		}
		all = append(all, u)
	}

	byCPU := slices.DeleteFunc(slices.Clone(all), func(u ProcessUsage) bool { return u.CPUPercent == nil })
	slices.SortFunc(byCPU, func(a, b ProcessUsage) int {
		if c := cmp.Compare(*b.CPUPercent, *a.CPUPercent); c != 0 {
			return c
		}
		return cmp.Compare(a.PID, b.PID)
	})
	byMemory := slices.DeleteFunc(slices.Clone(all), func(u ProcessUsage) bool { return u.Memory == nil })
	slices.SortFunc(byMemory, func(a, b ProcessUsage) int {
		if c := cmp.Compare(*b.Memory, *a.Memory); c != 0 {
			return c
		}
		return cmp.Compare(a.PID, b.PID)
	})
	// Keep the full sample in enumeration order for the inspector.
	return &ProcessLists{All: all, TopCPU: slices.Clone(byCPU[:min(topN, len(byCPU))]), TopMemory: slices.Clone(byMemory[:min(topN, len(byMemory))])}
}
