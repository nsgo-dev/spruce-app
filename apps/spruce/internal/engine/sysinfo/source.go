package sysinfo

import (
	"context"
	"errors"
	"fmt"
	stdnet "net"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/process"
	"spruce/apps/spruce/internal/engine/execx"
)

// NewSource returns the gopsutil-backed Source of this platform. On macOS runner runs ioreg for the battery; Windows reads the battery driver and does not use it.
func NewSource(runner execx.Runner) Source {
	return &systemSource{runner: runner, names: make(map[procID]processName)}
}

// processName is what a process is called. listed is the short name the list had for it then: a process that starts another program in its own place, as a shell does with exec, keeps its PID and start time but not that.
type processName struct{ app, exe, command, owner, listed string }

type systemSource struct {
	runner execx.Runner

	mu sync.Mutex
	// names caches display names by process, so the executable path (and on Windows its version resource) is read once per program a process runs rather than once per sample.
	names map[procID]processName
}

// Read implements Source. The CPU times are read first, closest to Readings.At.
func (s *systemSource) Read(ctx context.Context, detail Detail) Readings {
	r := Readings{At: time.Now(), Skipped: Full &^ detail, Errors: make(map[string]error)}
	fail := func(metric string, err error) { r.Errors[metric] = err }

	if times, err := cpu.TimesWithContext(ctx, true); err != nil {
		fail(MetricCPU, err)
	} else if len(times) == 0 {
		fail(MetricCPU, errors.New("sysinfo: no CPU times"))
	} else {
		r.CPU = make([]CPUTime, len(times))
		for i, t := range times {
			// macOS reports user, system, nice and idle. Windows reports user, system (kernel minus idle), idle and interrupt, and its interrupt time is already part of the kernel time, so Irq is not added.
			kernel := t.System
			if runtime.GOOS == "linux" {
				kernel += t.Irq + t.Softirq
			}
			total := t.User + kernel + t.Nice + t.Idle + t.Iowait + t.Steal
			r.CPU[i] = CPUTime{Busy: total - t.Idle - t.Iowait, Total: total, User: t.User + t.Nice, System: kernel}
		}
	}
	if load, err := loadAverage(ctx); err != nil {
		fail(MetricLoad, err)
	} else {
		r.Load = load
	}

	if vm, err := mem.VirtualMemoryWithContext(ctx); err != nil {
		fail(MetricMemory, err)
	} else {
		m := &MemoryStats{Total: vm.Total, Used: vm.Used, Percent: vm.UsedPercent, Available: vm.Available}
		r.Paging = fillMemoryBreakdown(m, vm)
		if sw, err := mem.SwapMemoryWithContext(ctx); err != nil {
			fail(MetricSwap, err)
		} else {
			m.Swap = &SwapStats{Total: sw.Total, Used: sw.Used}
		}
		if p, err := memoryPressure(); err != nil {
			fail(MetricPressure, err)
		} else {
			m.Pressure = p
			m.PressurePercent = pressurePercent()
		}
		r.Memory = m
	}

	if u, err := disk.UsageWithContext(ctx, systemVolume()); err != nil {
		fail(MetricDisk, err)
	} else {
		r.Disk = &DiskUsage{Total: u.Total, Free: u.Free, Used: u.Total - min(u.Free, u.Total)}
	}

	if io, err := disk.IOCountersWithContext(ctx); err != nil {
		fail(MetricDiskIO, err)
	} else {
		physical := make(map[string]DiskCount, len(io))
		for name, c := range io {
			if !isPhysicalDisk(name) {
				continue
			}
			physical[name] = DiskCount{Read: c.ReadBytes, Written: c.WriteBytes}
		}
		// Containers and some virtual machines show no disk of their own; that is unknown traffic, not none.
		if len(physical) > 0 {
			r.DiskIO = physical
		}
	}

	if nics, err := interfaceCounters(ctx); err != nil {
		fail(MetricNetwork, err)
	} else {
		loop := loopbackNames()
		r.Network = make(map[string]NetCount, len(nics))
		for name, c := range nics {
			if !loop[name] && !isLoopbackName(name) {
				r.Network[name] = c
			}
		}
	}

	if counts, err := readCounts(); err != nil {
		fail(MetricCounts, err)
	} else {
		r.Counts = &counts
	}

	// The sensors take about as long as the processes, so a sample that needs both reads them side by side.
	var sensors sync.WaitGroup
	if detail&WithSensors != 0 {
		sensors.Go(func() { r.Sensors = readSensors(ctx) })
	}
	if detail&WithProcesses != 0 {
		r.processTime = time.Now()
		if procs, err := s.Processes(ctx); err != nil {
			fail(MetricProcesses, err)
		} else {
			r.Processes = procs
		}
	}
	sensors.Wait()
	if gpu, err := readGPU(ctx, s.runner, &r); err != nil {
		fail(MetricGPU, err)
	} else if gpu != nil {
		r.GPU = gpu
		r.Skipped &^= WithGPU
	}

	return r
}

// loopbackNames names the interfaces flagged as loopback. A failure to list them leaves isLoopbackName to decide.
func loopbackNames() map[string]bool {
	ifs, err := stdnet.Interfaces()
	if err != nil {
		return nil
	}
	out := make(map[string]bool)
	for _, ifi := range ifs {
		if ifi.Flags&stdnet.FlagLoopback != 0 {
			out[ifi.Name] = true
		}
	}
	return out
}

// isLoopbackName recognises the loopback interface by its usual name: lo0 on macOS, "Loopback Pseudo-Interface 1" on Windows.
func isLoopbackName(name string) bool {
	return name == "lo" || name == "lo0" || strings.HasPrefix(name, "Loopback Pseudo-Interface")
}

// listedProcess is a process as the platform's list describes it: the sample has its PID, start time (0 when this user may not read it) and parent, and its owner, threads and short name (as Command) where the list holds them.
type listedProcess struct {
	proc *process.Process
	ProcessSample
}

// Processes implements Source: every process this user may inspect with its CPU time and memory. Protected processes may only have a name. PID 0 (kernel_task on macOS, System Idle Process on Windows) is not a process the user can do anything about and is left out too.
func (s *systemSource) Processes(ctx context.Context) ([]ProcessSample, error) {
	procs, err := listProcesses(ctx)
	if err != nil {
		return nil, fmt.Errorf("sysinfo: list processes: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make(map[procID]processName, len(procs))
	out := make([]ProcessSample, 0, len(procs))
	for _, listed := range procs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p, ps := listed.proc, listed.ProcessSample
		if p.Pid == 0 {
			continue
		}
		if ps.Created <= 0 {
			if name, err := p.NameWithContext(ctx); err == nil && name != "" {
				ps.Command = name
			}
			if ps.Name = ps.Command; ps.Name != "" {
				out = append(out, ps)
			}
			continue
		}
		readProcess(ctx, p, &ps)
		key := procID{p.Pid, ps.Created}
		name, ok := s.names[key]
		if !ok || name.listed != ps.Command {
			if name = nameProcess(ctx, p, ps.Command); name.app == "" {
				continue
			}
			name.listed = ps.Command
			if isHelper(name.exe) {
				name.owner = ownerApp(ctx, p.Pid)
			}
		}
		names[key] = name
		ps.Name, ps.Executable, ps.Command, ps.Owner = name.app, name.exe, name.command, name.owner
		out = append(out, ps)
	}
	// Keeping only this reading's processes bounds the cache by the number of running processes.
	s.names = names
	return out, nil
}

// Battery implements Source.
func (s *systemSource) Battery(ctx context.Context) (BatteryStats, error) {
	return readBattery(ctx, s.runner)
}

// Info implements Source.
func (s *systemSource) Info(ctx context.Context) SystemInfo {
	var info SystemInfo
	if cpus, err := cpu.InfoWithContext(ctx); err == nil && len(cpus) > 0 {
		info.CPUModel = strings.Join(strings.Fields(cpus[0].ModelName), " ")
	}
	if n, err := cpu.CountsWithContext(ctx, false); err == nil {
		info.PhysicalCores = n
	}
	if n, err := cpu.CountsWithContext(ctx, true); err == nil {
		info.LogicalCores = n
	}
	if boot, err := host.BootTimeWithContext(ctx); err == nil && boot > 0 {
		info.BootTime = time.Unix(int64(boot), 0)
	}
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		info.TotalMemory = vm.Total
	}
	if arch, err := host.KernelArch(); err == nil {
		info.Architecture = architecture(arch)
	}
	if kernel, err := host.KernelVersionWithContext(ctx); err == nil {
		// Windows adds the build again: "10.0.26100.2314 Build 26100.2314".
		info.KernelVersion, _, _ = strings.Cut(kernel, " ")
	}
	info.HostName, _ = os.Hostname()
	platformInfo(ctx, &info)
	if info.ModelName == "" && runtime.GOOS != "darwin" {
		info.ModelName = info.Model
	}
	return info
}

// architecture gives the two processor families one name each across the systems, which spell them differently.
func architecture(kernel string) string {
	switch kernel {
	case "aarch64":
		return "arm64"
	case "amd64":
		return "x86_64"
	}
	return kernel
}
