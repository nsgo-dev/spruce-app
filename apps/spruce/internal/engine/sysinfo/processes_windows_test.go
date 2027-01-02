package sysinfo

import (
	"os"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

// The list must tell the same of a process as asking for it alone, above all the start time: quitting checks it.
func TestListedProcessMatchesItself(t *testing.T) {
	list, err := listProcesses(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	me, err := process.NewProcess(int32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	created, _ := me.CreateTime()
	name, _ := me.Name()
	for _, p := range list {
		if p.PID != me.Pid {
			continue
		}
		if p.Created != created || p.Command != name || p.Parent != int32(os.Getppid()) || !p.Mine || p.User == "" {
			t.Errorf("listed as %+v, want start %d, name %q, parent %d and this user", p.ProcessSample, created, name, os.Getppid())
		}
		if !p.HasCPU || !p.HasMemory || p.Memory < 1<<20 || p.Disk == nil || p.Threads == 0 {
			t.Errorf("figures missing: %+v", p.ProcessSample)
		}
		return
	}
	t.Errorf("this process is not among %d", len(list))
}

func TestReadGPU(t *testing.T) {
	g, err := readGPU(t.Context(), nil, &Readings{})
	if err != nil {
		t.Fatal(err)
	}
	if g == nil {
		t.Skip("this computer counts no GPU use")
	}
	start := time.Now()
	if g, err = readGPU(t.Context(), nil, &Readings{}); err != nil || g == nil {
		t.Fatalf("a second reading gives %v, %v", g, err)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("a reading took %v", took)
	}
	if g.UtilizationPercent < 0 || g.UtilizationPercent > 100 || len(g.Engines) == 0 {
		t.Errorf("reading %+v", g)
	}
	t.Logf("graphics card %q", g.Model)
}

func TestGPUUse(t *testing.T) {
	g := gpuUse([]counterValue{
		{"pid_10_luid_0x0_0xd3a1_phys_0_eng_0_engtype_3D", 30},
		{"pid_20_luid_0x0_0xd3a1_phys_0_eng_0_engtype_3D", 25},
		{"pid_10_luid_0x0_0xd3a1_phys_0_eng_5_engtype_Copy", 8},
		{"pid_30_luid_0x0_0xffff_phys_0_eng_0_engtype_3D", 5},
		{"_Total", 68},
	})
	if g == nil || g.UtilizationPercent != 55 || len(g.Engines) != 2 {
		t.Fatalf("use %+v, want the busiest engine's 55%% and two kinds", g)
	}
	if g.Engines[0].Name.Text != "3D" || g.Engines[0].Percent != 55 || g.Engines[1].Name.Text != "Copy" || g.Engines[1].Percent != 8 {
		t.Errorf("engines %+v", g.Engines)
	}
	if gpuUse(nil) != nil {
		t.Error("no instances read as an idle GPU")
	}
}

func TestHardwareBus(t *testing.T) {
	for device, want := range map[string]bool{`PCI\VEN_1002&DEV_73BF`: true, `pci\ven_8086&dev_a780`: true, `ACPI\VEN_QCOM&DEV_0C36`: true, "RdpIdd_IndirectDisplay": false, `ROOT\BasicDisplay`: false, "": false} {
		if got := hardwareBus(device); got != want {
			t.Errorf("%q on a hardware bus: %v, want %v", device, got, want)
		}
	}
}
