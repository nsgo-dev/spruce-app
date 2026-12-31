package sysinfo

import (
	"testing"
	"time"
)

func TestVirtualInterface(t *testing.T) {
	for goos, names := range map[string]struct{ virtual, real []string }{
		"darwin":  {[]string{"utun3", "ipsec0", "ppp0", "gif0", "stf0", "bridge0", "bridge100", "feth12", "vmenet0", "llw0", "awdl0"}, []string{"en0", "en12", "ap1", "pdp_ip0", "unknown"}},
		"linux":   {[]string{"tun0", "tap1", "wg0", "docker0", "br0", "br-4f1c", "veth9a2b", "tailscale0", "bond0", "eth0.100"}, []string{"eth0", "enp3s0", "wlan0", "wlp2s0", "wwan0", "usb0", "ppp0"}},
		"windows": {[]string{"vEthernet (Default Switch)", "Teredo Tunneling Pseudo-Interface", "Tailscale", "OpenVPN Wintun"}, []string{"Ethernet", "Ethernet 2", "Wi-Fi", "以太网", "Local Area Connection* 1"}},
	} {
		for _, n := range names.virtual {
			if !virtualInterface(n, goos) {
				t.Errorf("%s: %s counts as real", goos, n)
			}
		}
		for _, n := range names.real {
			if virtualInterface(n, goos) {
				t.Errorf("%s: %s counts as virtual", goos, n)
			}
		}
	}
}

// What a VPN moves is counted by its tunnel and again by the interface that carries it.
func TestMachineTraffic(t *testing.T) {
	virtual := func(name string) bool { return virtualInterface(name, "darwin") }
	for _, c := range []struct {
		name      string
		prev, cur map[string]NetCount
		want      NetCount
	}{
		{"a VPN over Wi-Fi", map[string]NetCount{"en0": {10, 10}, "utun3": {0, 0}}, map[string]NetCount{"en0": {1010, 110}, "utun3": {900, 80}}, NetCount{1000, 100}},
		{"two real interfaces", map[string]NetCount{"en0": {0, 0}, "en5": {0, 0}}, map[string]NetCount{"en0": {5, 1}, "en5": {7, 2}}, NetCount{12, 3}},
		{"only the tunnel moved", map[string]NetCount{"en0": {10, 10}, "utun3": {0, 0}}, map[string]NetCount{"en0": {10, 10}, "utun3": {9, 8}}, NetCount{9, 8}},
		{"a virtual machine and its host", map[string]NetCount{"bridge100": {0, 0}, "vmenet0": {0, 0}}, map[string]NetCount{"bridge100": {90, 80}, "vmenet0": {80, 90}}, NetCount{90, 80}},
		{"the real interface restarted", map[string]NetCount{"en0": {100, 10}}, map[string]NetCount{"en0": {5, 30}}, NetCount{0, 20}},
		{"an interface that came up", map[string]NetCount{}, map[string]NetCount{"en0": {5, 30}}, NetCount{}},
	} {
		if got := machineTraffic(movedSince(c.prev, c.cur), virtual); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestDeriveKeepsEveryInterface(t *testing.T) {
	prev := Readings{At: t0, Network: map[string]NetCount{"en0": {}, "utun3": {}}}
	cur := Readings{At: t0.Add(time.Second), Network: map[string]NetCount{"en0": {10, 1}, "utun3": {8, 1}}}
	if v := derive(&prev, cur, 8); len(v.Interfaces) != 2 {
		t.Errorf("interfaces %+v", v.Interfaces)
	}
}
