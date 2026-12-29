package sysinfo

import (
	"testing"
	"time"
)

func TestInterfaceRatesAndProcessIdentity(t *testing.T) {
	before, after := uint64(100), uint64(2e9+100)
	prev := Readings{At: t0, Network: map[string]NetCount{"en0": {10, 20}, "en1": {4, 2}}, Processes: []ProcessSample{
		{PID: 42, Created: 1, EnergyNJ: &before, Disk: &DiskCount{1, 2}}, {PID: 43, Created: 1, EnergyNJ: &before, Disk: &DiskCount{1, 2}},
	}}
	cur := Readings{At: t0.Add(2 * time.Second), Network: map[string]NetCount{"en0": {40, 26}, "en1": {0, 1}, "en2": {2, 3}}, Processes: []ProcessSample{
		{PID: 42, Created: 1, EnergyNJ: &after, Disk: &DiskCount{7, 16}}, {PID: 43, Created: 2, EnergyNJ: &after, Disk: &DiskCount{7, 16}},
	}}
	got := derive(&prev, cur, 1)
	if len(got.Interfaces) != 3 || got.Interfaces[0].Rate.DownloadPerSec != 15 || got.Interfaces[1].Rate != nil || got.Interfaces[2].Rate != nil {
		t.Fatalf("interfaces %+v", got.Interfaces)
	}
	all := got.Processes.All
	if len(all) != 2 || all[0].Disk.WritePerSec != 7 || *all[0].Watts != 1 || all[1].Disk != nil || all[1].Watts != nil {
		t.Fatalf("processes %+v", all)
	}
}

func TestNumericConnections(t *testing.T) {
	s := parseNettop([]byte(",interface,state,bytes_in,bytes_out,rtt_avg,\napp.helper.71,,,200,100,,\ntcp4 127.0.0.1:5042<->192.0.2.1:443,en0,Established,102,80,2.3 ms,\ntcp6 ::1.22<->*.*,,Listen,,,,\ninvalid,,,0,0,,\ntcp4 *:80<->*:*,,Listen,,,,\n"))
	if len(s.Rows) != 2 || s.Rows[0].App != "app.helper" || s.Rows[0].PID != 71 || s.Rows[0].Latency != "2.3 ms" || s.Rows[0].Traffic.Sent != 80 || s.Rows[0].Service != "HTTPS" || s.Rows[1].Local != "[::1]:22" || s.Rows[1].Service != "SSH" || s.Rows[1].Traffic != nil {
		t.Fatalf("connections %+v", s.Rows)
	}
	s.At = t0.Add(2 * time.Second)
	prev := TrafficSnapshot{At: t0, Totals: map[int32]NetCount{71: {20, 10}}}
	if r := s.Rates(prev)[71]; r.DownloadPerSec != 90 || r.UploadPerSec != 45 {
		t.Fatalf("rates %+v", r)
	}
}

func TestHeatIgnoresOtherSensors(t *testing.T) {
	v := Vitals{Sensors: []Sensor{{"GPU", 72}, {"CPU Core", 54}}}
	if temp, ok := v.CPUHeat(); !ok || temp != 54 {
		t.Fatalf("CPU heat %v %t", temp, ok)
	}
}

func TestDRMClientCounters(t *testing.T) {
	a, b := drmCounters{}, drmCounters{}
	const client = "drm-driver: i915\ndrm-pdev: 0000:00:02.0\ndrm-client-id: 7\ndrm-engine-render: "
	a.add(client + "300 ns")
	b.add(client + "500000300 ns")
	b.add(client + "500000300 ns")
	b.add(client + "42 ns")
	if gpu := intelGPU(a, b, 2); gpu == nil || gpu.UtilizationPercent != 25 || len(gpu.Engines) != 1 {
		t.Fatalf("gpu %+v", gpu)
	}
	if gpu := intelGPU(b, a, 2); gpu != nil {
		t.Fatalf("counter reset %+v", gpu)
	}
}
