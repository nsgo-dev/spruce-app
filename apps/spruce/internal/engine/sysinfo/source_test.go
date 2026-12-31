package sysinfo

import (
	"context"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"spruce/apps/spruce/internal/engine/execx/execxtest"
)

// hasDisks is whether every machine the tests run on has disk counters: some containers and Windows servers have none.
const hasDisks = runtime.GOOS == "darwin"

// TestSystemSourceReads reads the real machine (read-only, no battery): every metric gopsutil supports here must come back, and two readings must derive a sample with every rate.
func TestSystemSourceReads(t *testing.T) {
	src := NewSource(execxtest.New())
	ctx := context.Background()
	first := src.Read(ctx, Full)
	for metric, err := range first.Errors {
		t.Errorf("%s: %v", metric, err)
	}
	if len(first.CPU) == 0 || first.Memory == nil || first.Memory.Total == 0 || first.Memory.Swap == nil || first.Disk == nil || first.Disk.Total == 0 || first.DiskIO == nil && hasDisks || first.Network == nil {
		t.Fatalf("missing metrics: %+v", first)
	}
	for name := range first.Network {
		if isLoopbackName(name) {
			t.Errorf("loopback %q counted", name)
		}
	}
	self := int32(os.Getpid())
	found := false
	for _, p := range first.Processes {
		if p.PID == 0 {
			t.Error("PID 0 listed")
		}
		if p.PID == self {
			found = p.HasCPU && p.CPU > 0 && p.HasMemory && p.Memory > 0 && p.Name != "" && p.Threads > 0 && p.User != "" && p.Mine && p.Parent == int32(os.Getppid())
		}
	}
	if !found {
		t.Errorf("own process missing or incomplete among %d", len(first.Processes))
	}

	time.Sleep(200 * time.Millisecond)
	second := src.Read(ctx, Full)
	v := derive(&first, second, 8)
	if v.CPU == nil || len(v.CPU.PerCore) != len(first.CPU) || v.DiskIO == nil && hasDisks || v.Network == nil || v.Processes == nil || len(v.Processes.TopMemory) == 0 {
		t.Fatalf("derived %+v", v)
	}

	info := src.Info(ctx)
	if info.TotalMemory != first.Memory.Total || info.Architecture == "" || info.KernelVersion == "" || strings.Contains(info.KernelVersion, " ") || info.HostName == "" {
		t.Errorf("machine info incomplete")
	}
	if info.OSName == "" || info.LogicalCores == 0 || info.CPUModel == "" || info.BootTime.IsZero() || info.BootTime.After(time.Now()) {
		t.Errorf("info %+v", info)
	}
}

// TestSystemSourceReadsIndicators proves that a reading without details starts no helper process: the runner knows no command, and PATH holds none that gopsutil could start.
func TestSystemSourceReadsIndicators(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	runner := execxtest.New()
	src := NewSource(runner)
	ctx := context.Background()
	first := src.Read(ctx, Indicators)
	for metric, err := range first.Errors {
		t.Errorf("%s: %v", metric, err)
	}
	if first.Skipped&(WithProcesses|WithSensors) != WithProcesses|WithSensors || first.Processes != nil || first.Sensors != nil {
		t.Errorf("a reading without details holds more than it should: %d processes, %d sensors", len(first.Processes), len(first.Sensors))
	}
	if len(first.CPU) == 0 || first.Memory == nil || first.Disk == nil || first.DiskIO == nil && hasDisks || len(first.Network) == 0 {
		t.Fatalf("missing metrics: %+v", first)
	}
	if first.Counts == nil || first.Counts.Processes < 2 || first.Counts.Threads < first.Counts.Processes {
		t.Errorf("counts %+v", first.Counts)
	}
	time.Sleep(100 * time.Millisecond)
	v := derive(&first, src.Read(ctx, Indicators), 8)
	if v.Skipped&WithProcesses == 0 || v.CPU == nil || v.Network == nil || (v.DiskIO == nil || v.DiskTotals == nil) && hasDisks || v.NetworkTotals == nil || v.Processes != nil {
		t.Errorf("derived %+v", v)
	}
	if calls := runner.Calls(); len(calls) != 0 {
		t.Errorf("ran %v", calls)
	}
}
