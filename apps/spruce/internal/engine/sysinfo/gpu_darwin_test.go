//go:build darwin

package sysinfo

import (
	"testing"

	"howett.net/plist"
)

func TestAcceleratorStats(t *testing.T) {
	raw := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<array>
	<dict><key>PerformanceStatistics</key><dict/></dict>
	<dict>
		<key>model</key>
		<string>Apple M1 Max</string>
		<key>gpu-core-count</key>
		<integer>32</integer>
		<key>PerformanceStatistics</key>
		<dict>
			<key>Device Utilization %</key>
			<integer>37</integer>
			<key>Renderer Utilization %</key>
			<integer>35</integer>
			<key>Tiler Utilization %</key>
			<integer>28</integer>
			<key>In use system memory</key>
			<integer>1304002560</integer>
			<key>Alloc system memory</key>
			<integer>4252401664</integer>
		</dict>
	</dict>
</array>
</plist>`)
	var services []map[string]any
	if _, err := plist.Unmarshal(raw, &services); err != nil {
		t.Fatal(err)
	}
	g := acceleratorStats(services)
	if g == nil || g.Cores != 32 || g.Model != "Apple M1 Max" || g.UtilizationPercent != 37 || g.RendererPercent != 35 || g.TilerPercent != 28 ||
		g.MemoryInUse != 1304002560 || g.MemoryAllocated != 4252401664 {
		t.Fatalf("got %+v", g)
	}
}

func TestRadeonCounters(t *testing.T) {
	var services []map[string]any
	_, err := plist.Unmarshal([]byte(`<plist version="1.0"><array><dict>
	<key>IOClass</key><string>AMDRadeonX6000_AMDNavi21GraphicsAccelerator</string>
	<key>PerformanceStatistics</key><dict>
	<key>Device Utilization %</key><integer>8</integer>
	<key>inUseVidMemoryBytes</key><integer>3072929792</integer>
	<key>vramFreeBytes</key><integer>9323315200</integer>
	<key>inUseSysMemoryBytes</key><integer>403058688</integer>
	<key>Temperature(C)</key><integer>51</integer>
	<key>Total Power(W)</key><integer>30</integer>
	<key>Fan Speed(RPM)</key><integer>0</integer>
	<key>Memory Clock(MHz)</key><integer>1988</integer>
	</dict></dict></array></plist>`), &services)
	if err != nil {
		t.Fatal(err)
	}
	g := acceleratorStats(services)
	if g == nil || g.Device == nil || g.Model != "AMD Radeon · Navi 21" || g.MemoryInUse != 3072929792 || g.MemoryAllocated != 0 || g.SharedMemory != 403058688 {
		t.Fatalf("GPU: %+v", g)
	}
	d := g.Device
	if d.FreeVRAM == nil || *d.FreeVRAM != 9323315200 || d.Temperature == nil || *d.Temperature != 51 || d.Power == nil || *d.Power != 30 || d.FanRPM == nil || *d.FanRPM != 0 || d.CoreMHz != nil || d.MemoryMHz == nil || *d.MemoryMHz != 1988 {
		t.Fatalf("counters: %+v", d)
	}
}
