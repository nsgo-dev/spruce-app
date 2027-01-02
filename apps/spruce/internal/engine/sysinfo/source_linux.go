package sysinfo

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/process"

	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/msg"
)

func systemVolume() string { return "/" }
func loadAverage(ctx context.Context) (*LoadAverage, error) {
	l, err := load.AvgWithContext(ctx)
	if err != nil {
		return nil, err
	}
	return &LoadAverage{l.Load1, l.Load5, l.Load15}, nil
}
func sysText(path string) string { b, _ := os.ReadFile(path); return strings.TrimSpace(string(b)) }
func sysUint(path string) (uint64, bool) {
	n, err := strconv.ParseUint(sysText(path), 10, 64)
	return n, err == nil
}
func memoryPressure() (MemoryPressure, error) { return "", nil }
func pressurePercent() *float64               { return nil }

// isPhysicalDisk leaves out partitions and the devices stacked on a disk (LVM, encryption, loop), whose traffic the disk below counts already.
func isPhysicalDisk(name string) bool {
	// sysfs writes the slash of names such as "cciss/c0d0" as "!".
	_, err := os.Stat("/sys/block/" + strings.ReplaceAll(name, "/", "!") + "/device")
	return err == nil
}

// pageCount reads the pages swapped in and out from the text of /proc/vmstat.
func pageCount(vmstat string) *PageCount {
	var c PageCount
	var found int
	for line := range strings.SplitSeq(vmstat, "\n") {
		name, value, _ := strings.Cut(line, " ")
		n, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			continue
		}
		switch name {
		case "pswpin":
			c.In = n
			found++
		case "pswpout":
			c.Out = n
			found++
		}
	}
	if found != 2 {
		return nil
	}
	return &c
}

// readCounts counts the process folders of /proc; the threads are the total of its loadavg ("0.20 0.18 0.12 1/80 11206").
func readCounts() (Counts, error) {
	dir, err := os.Open("/proc")
	if err != nil {
		return Counts{}, err
	}
	defer dir.Close()
	names, err := dir.Readdirnames(-1)
	if err != nil {
		return Counts{}, err
	}
	var c Counts
	for _, name := range names {
		if name[0] >= '0' && name[0] <= '9' {
			c.Processes++
		}
	}
	if f := strings.Fields(sysText("/proc/loadavg")); len(f) > 3 {
		_, total, _ := strings.Cut(f[3], "/")
		c.Threads, _ = strconv.Atoi(total)
	}
	return c, nil
}

func listProcesses(ctx context.Context) ([]listedProcess, error) {
	procs, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]listedProcess, len(procs))
	for i, p := range procs {
		out[i] = listedProcess{p, ProcessSample{PID: p.Pid}}
		s := &out[i].ProcessSample
		s.Created, _ = p.CreateTimeWithContext(ctx)
		s.Parent, _ = p.PpidWithContext(ctx)
		// The real, effective, saved and file system user; the effective one decides what the process may do.
		if uids, err := p.UidsWithContext(ctx); err == nil && len(uids) > 1 {
			s.User, s.Mine = userName(uids[1]), uids[1] == uint32(os.Geteuid())
		}
		if n, err := p.NumThreadsWithContext(ctx); err == nil {
			s.Threads = int(n)
		}
	}
	return out, nil
}

// readProcess fills in what the list of processes does not hold.
func readProcess(ctx context.Context, p *process.Process, s *ProcessSample) {
	if t, err := p.TimesWithContext(ctx); err == nil {
		s.CPU, s.HasCPU = time.Duration((t.User+t.System)*float64(time.Second)), true
	}
	if m, err := p.MemoryInfoWithContext(ctx); err == nil && m != nil {
		s.Memory, s.HasMemory = m.RSS, true
	}
	if io, err := p.IOCountersWithContext(ctx); err == nil && io != nil {
		s.Disk = &DiskCount{Read: io.ReadBytes, Written: io.WriteBytes}
	}
}

func fillMemoryBreakdown(m *MemoryStats, vm *mem.VirtualMemoryStat) *PageCount {
	m.Cached = vm.Cached
	m.App = vm.Used
	for line := range strings.SplitSeq(sysText("/proc/pressure/memory"), "\n") {
		if strings.HasPrefix(line, "some avg10=") {
			field, _, _ := strings.Cut(strings.TrimPrefix(line, "some avg10="), " ")
			if x, err := strconv.ParseFloat(field, 64); err == nil {
				m.StallPercent = &x
			}
		}
	}
	return pageCount(sysText("/proc/vmstat"))
}
func platformInfo(ctx context.Context, i *SystemInfo) {
	i.OSName, i.OSVersion, i.OSBuild = "Linux", "", ""
	if h, err := host.InfoWithContext(ctx); err == nil {
		i.OSName, i.OSVersion, i.OSBuild = h.Platform, h.PlatformVersion, h.KernelVersion
	}
	i.Model = sysText("/sys/class/dmi/id/product_name")
}
func readBattery(_ context.Context, _ execx.Runner) (BatteryStats, error) {
	dirs, _ := filepath.Glob("/sys/class/power_supply/*")
	for _, d := range dirs {
		if sysText(d+"/type") != "Battery" || sysText(d+"/present") == "0" || sysText(d+"/scope") == "Device" {
			continue
		}
		b := BatteryStats{Present: true, State: BatteryUnknown}
		switch sysText(d + "/status") {
		case "Charging":
			b.State = BatteryCharging
		case "Discharging":
			b.State = BatteryDischarging
		case "Full":
			b.State = BatteryFull
		case "Not charging":
			b.State = BatteryNotCharging
		}
		cap, hasCap := sysUint(d + "/capacity")
		b.Percent = clampPercent(float64(cap))
		if c, ok := sysUint(d + "/cycle_count"); ok {
			n := int(c)
			b.CycleCount = &n
		}
		if p, ok := sysUint(d + "/power_now"); ok && p > 0 {
			watts := float64(p) / 1e6
			b.PowerWatts = &watts
		}
		// In tenths of a degree.
		if t, ok := sysUint(d + "/temp"); ok && t > 0 && t < 1000 {
			c := float64(t) / 10
			b.Celsius = &c
		}
		for _, unit := range []string{"energy", "charge"} {
			full, ok := sysUint(d + "/" + unit + "_full")
			if !ok || full == 0 {
				continue
			}
			if design, ok := sysUint(d + "/" + unit + "_full_design"); ok && design > 0 {
				h := float64(full) / float64(design) * 100
				b.HealthPercent = &h
				// In µWh and µAh.
				f, d := int(full/1000), int(design/1000)
				if unit == "energy" {
					b.FullChargeMWh, b.DesignMWh = &f, &d
				} else {
					b.FullChargeMAh, b.DesignMAh = &f, &d
				}
			}
			if now, ok := sysUint(d + "/" + unit + "_now"); ok {
				if !hasCap {
					b.Percent = clampPercent(100 * float64(now) / float64(full))
					hasCap = true
				}
				rate := "power_now"
				if unit == "charge" {
					rate = "current_now"
				}
				if r, ok := sysUint(d + "/" + rate); ok && r > 0 {
					if b.State == BatteryCharging {
						now = full - min(full, now)
					}
					minutes := int(60 * now / r)
					if minutes > 0 && minutes < 1440 {
						b.MinutesRemaining = &minutes
					}
				}
			}
			break
		}
		if !hasCap {
			return BatteryStats{}, os.ErrNotExist
		}
		return b, nil
	}
	return BatteryStats{}, nil
}

func readGPU(ctx context.Context, r execx.Runner, raw *Readings) (*GPUStats, error) {
	cards, _ := filepath.Glob("/sys/class/drm/card[0-9]*")
	for _, card := range cards {
		if strings.Contains(filepath.Base(card), "-") {
			continue
		}
		device := card + "/device/"
		driver, _ := os.Readlink(device + "driver")
		if filepath.Base(driver) == "i915" || filepath.Base(driver) == "xe" {
			// Without processes there are no descriptors to look at.
			if raw.Skipped&(WithGPU|WithProcesses) == 0 {
				raw.drm = intelCounters(ctx, raw.Processes)
			}
			continue
		}
		if filepath.Base(driver) == "nvidia" && r != nil {
			if raw.Skipped&WithGPU != 0 {
				// Going on to the next card would mix two GPUs in one chart.
				return nil, nil
			}
			o, err := r.Run(ctx, execx.Command{Name: "/usr/bin/nvidia-smi", Args: []string{"--query-gpu=name,utilization.gpu,memory.used,memory.total", "--format=csv,noheader,nounits"}, Timeout: time.Second})
			if err == nil {
				line, _, _ := strings.Cut(string(o.Stdout), "\n")
				f := strings.Split(line, ", ")
				if len(f) == 4 {
					pct, err := strconv.ParseFloat(f[1], 64)
					if err == nil {
						used, _ := strconv.ParseUint(f[2], 10, 64)
						total, _ := strconv.ParseUint(f[3], 10, 64)
						return &GPUStats{Model: f[0], UtilizationPercent: clampPercent(pct), MemoryInUse: used << 20, MemoryAllocated: total << 20}, nil
					}
				}
			}
		}
		busy, ok := sysUint(device + "gpu_busy_percent")
		if !ok {
			continue
		}
		g := &GPUStats{Model: filepath.Base(driver) + " · " + filepath.Base(card), UtilizationPercent: clampPercent(float64(busy))}
		g.MemoryInUse, _ = sysUint(device + "mem_info_vram_used")
		g.MemoryAllocated, _ = sysUint(device + "mem_info_vram_total")
		if v, ok := sysUint(device + "mem_busy_percent"); ok {
			g.Engines = []EngineUsage{{msg.New("maintenance.gpuMemoryController", nil), clampPercent(float64(v))}}
		}
		return g, nil
	}
	return nil, nil
}

// Only inspect descriptors for DRM devices, never the target of a process's
// open file. Permission-denied clients are absent from the engine totals.
func intelCounters(ctx context.Context, procs []ProcessSample) drmCounters {
	out := drmCounters{}
	for _, p := range procs {
		if ctx.Err() != nil {
			break
		}
		root := "/proc/" + strconv.Itoa(int(p.PID)) + "/"
		fds, _ := os.ReadDir(root + "fd")
		for _, fd := range fds {
			target, err := os.Readlink(root + "fd/" + fd.Name())
			if err == nil && strings.HasPrefix(target, "/dev/dri/") {
				out.add(sysText(root + "fdinfo/" + fd.Name()))
			}
		}
	}
	return out
}
