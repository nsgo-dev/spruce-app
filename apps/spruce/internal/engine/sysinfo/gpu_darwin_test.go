//go:build darwin

package sysinfo

import "testing"

func TestParseIOAccelerator(t *testing.T) {
	raw := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<array>
	<dict><key>PerformanceStatistics</key><dict/></dict>
	<dict>
		<key>model</key>
		<string>Apple M1 Max</string>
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
	g, err := parseIOAccelerator(raw)
	if err != nil {
		t.Fatalf("parseIOAccelerator: %v", err)
	}
	if g == nil || g.Model != "Apple M1 Max" || g.UtilizationPercent != 37 || g.RendererPercent != 35 || g.TilerPercent != 28 ||
		g.MemoryInUse != 1304002560 || g.MemoryAllocated != 4252401664 {
		t.Fatalf("got %+v", g)
	}
}
