package sysinfo

import (
	"maps"
	"net/netip"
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
	s := parseNettop([]byte(",state,bytes_in,bytes_out,rtt_avg,\napp.helper.71,,200,100,,\ntcp4 192.0.2.10:5042<->192.0.2.1:443,Established,102,80,2.3 ms,\ntcp6 ::1.22<->*.*,Listen,,,,\ninvalid,,0,0,,\ntcp4 *:80<->*:*,Listen,,,,\n"), map[netip.Addr]string{netip.MustParseAddr("192.0.2.10"): "en0", netip.MustParseAddr("127.0.0.1"): "lo0"})
	if len(s.Rows) != 2 || s.Rows[0].App != "app.helper" || s.Rows[0].PID != 71 || s.Rows[0].Latency != "2.3 ms" || s.Rows[0].Traffic.Sent != 80 || s.Rows[0].Service != "HTTPS" || s.Rows[1].Local != "[::1]:22" || s.Rows[1].Service != "SSH" || s.Rows[0].State != "Established" || s.Rows[0].Interface != "en0" || s.Rows[1].Interface != "lo0" || s.Rows[1].Traffic != nil {
		t.Fatalf("connections %+v", s.Rows)
	}
	s.At = t0.Add(2 * time.Second)
	prev := TrafficSnapshot{At: t0, Totals: map[int32]NetCount{71: {20, 10}}}
	if r := s.Rates(prev)[71]; r.DownloadPerSec != 90 || r.UploadPerSec != 45 {
		t.Fatalf("rates %+v", r)
	}
}

// The socket's own address names its interface, as nettop takes seconds to.
func TestInterfaceOf(t *testing.T) {
	names := map[netip.Addr]string{netip.MustParseAddr("192.0.2.10"): "en0", netip.MustParseAddr("2001:db8::10"): "en0", netip.MustParseAddr("127.0.0.1"): "lo0", netip.MustParseAddr("fe80::1"): ""}
	for endpoint, want := range map[string]string{
		"192.0.2.10:5042": "en0", "[2001:db8::10]:443": "en0", "[::ffff:192.0.2.10]:443": "en0", "127.0.0.53:53": "lo0", "[::1]:22": "lo0",
		"[fe80::7%utun4]:5353": "utun4", "[fe80::1]:5353": "", "198.51.100.9:80": "", "*:80": "", "[*]:*": "", "": "",
	} {
		if got := interfaceOf(endpoint, names); got != want {
			t.Errorf("%q is on %q, want %q", endpoint, got, want)
		}
	}
	if got := interfaceOf("127.0.0.1:80", localInterfaces()); got == "" {
		t.Error("this machine has no loopback interface")
	}
}

func TestHeatIgnoresOtherSensors(t *testing.T) {
	v := Vitals{Sensors: []Sensor{{"GPU", 72}, {"CPU Core", 54}}}
	if temp, ok := v.CPUHeat(); !ok || temp != 54 {
		t.Fatalf("CPU heat %v %t", temp, ok)
	}
	// Sensors come hottest first. Newer Apple Silicon names its sensors by die; the hottest spot of the chip stands for the CPU, but never the storage or the battery.
	v = Vitals{Sensors: []Sensor{{"NAND CH0 temp", 95}, {"PMU tdie1", 89}, {"PMU tdie8", 85}, {"gas gauge battery", 31}}}
	if temp, ok := v.CPUHeat(); !ok || temp != 89 {
		t.Fatalf("die heat %v %t", temp, ok)
	}
	v = Vitals{Sensors: []Sensor{{"PMU tdie1", 89}, {"pACC MTR Temp Sensor0", 70}}}
	if temp, ok := v.CPUHeat(); !ok || temp != 70 {
		t.Fatalf("cluster heat %v %t", temp, ok)
	}
	v = Vitals{Sensors: []Sensor{{"NAND CH0 temp", 50}, {"gas gauge battery", 31}}}
	if temp, ok := v.CPUHeat(); ok {
		t.Fatalf("CPU heat %v from other sensors", temp)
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

func TestConnectionRates(t *testing.T) {
	conn := func(pid int32, local, remote string, received, sent uint64) Connection {
		return Connection{PID: pid, Protocol: "TCP4", Local: local, Remote: remote, Traffic: &NetCount{received, sent}}
	}
	const server = "192.0.2.1:443"
	prev := TrafficSnapshot{At: t0, Rows: []Connection{
		conn(1, "10.0.0.2:5000", server, 100, 10),
		conn(1, "10.0.0.2:5001", server, 900, 900), // restarted
		conn(1, "10.0.0.2:5002", server, 5, 5),     // closed
		conn(2, "*:5353", "*:*", 10, 0), conn(2, "*:5353", "*:*", 20, 0),
		conn(3, "*:5353", "*:*", 10, 0), conn(3, "*:5353", "*:*", 20, 0), // one of the two closes
		{PID: 4, Protocol: "TCP4", Local: "*:80", Remote: "*:*"},
	}}
	cur := TrafficSnapshot{At: t0.Add(2 * time.Second), Rows: []Connection{
		{PID: 4, Protocol: "TCP4", Local: "*:80", Remote: "*:*"},
		conn(3, "*:5353", "*:*", 90, 0),
		conn(2, "*:5353", "*:*", 26, 0), conn(2, "*:5353", "*:*", 14, 0),
		conn(1, "10.0.0.2:5001", server, 3, 3),
		conn(1, "10.0.0.2:5000", server, 300, 30),
		conn(9, "10.0.0.2:5000", server, 7000, 7000), // new
	}}
	want := map[ConnectionKey]NetworkIO{
		cur.Rows[5].Key(): {DownloadPerSec: 100, UploadPerSec: 10},
		cur.Rows[2].Key(): {DownloadPerSec: 5},
	}
	if got := cur.ConnectionRates(prev); !maps.Equal(got, want) {
		t.Errorf("rates %v, want %v", got, want)
	}
	if got := prev.ConnectionRates(cur); len(got) != 0 {
		t.Errorf("rates back in time: %v", got)
	}
}

func TestMachineWatts(t *testing.T) {
	w := func(v float64) *float64 { return &v }
	for name, c := range map[string]struct {
		battery *BatteryStats
		want    float64
		ok      bool
	}{
		"unread battery":              {nil, 0, false},
		"desktop":                     {&BatteryStats{}, 0, false},
		"reported load":               {&BatteryStats{LoadWatts: w(72), SystemWatts: w(67), PowerWatts: w(5), State: BatteryDischarging}, 72, true},
		"on battery":                  {&BatteryStats{PowerWatts: w(9), State: BatteryDischarging}, 9, true},
		"adapter only":                {&BatteryStats{SystemWatts: w(67), PowerWatts: w(30), State: BatteryCharging}, 67, true},
		"charging rate is not a load": {&BatteryStats{PowerWatts: w(30), State: BatteryCharging}, 0, false},
	} {
		v := Vitals{Battery: c.battery}
		if got, ok := v.MachineWatts(); got != c.want || ok != c.ok {
			t.Errorf("%s: %v %v", name, got, ok)
		}
	}
}
