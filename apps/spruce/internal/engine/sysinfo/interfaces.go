package sysinfo

import (
	"maps"
	"runtime"
	"slices"
	"strings"
)

// VirtualInterface reports whether the interface called name is a tunnel, a bridge or another one the system made up, whose traffic a real interface carries, and so counts, as well. It goes by the names the systems give; one it does not know is real.
func VirtualInterface(name string) bool { return virtualInterface(name, runtime.GOOS) }

func virtualInterface(name, goos string) bool {
	switch goos {
	case "darwin":
		// ppp is a VPN here.
		return numbered(name, "utun", "ipsec", "ppp", "gif", "stf", "bridge", "feth", "vmenet", "vmnet", "llw", "awdl")
	case "linux":
		// A dot parts a VLAN's number from the interface that carries it; bond, team and br gather others.
		return strings.Contains(name, ".") || numbered(name, "tun", "tap", "wg", "docker", "virbr", "vnet", "tailscale", "br", "bond", "team") || prefixed(name, "br-", "veth", "zt", "cni", "flannel", "cali")
	case "windows":
		return prefixed(name, "vethernet", "teredo", "isatap", "6to4", "tailscale", "wireguard", "openvpn", "zerotier", "vmware", "virtualbox")
	}
	return false
}

// numbered reports whether name is one of kinds, alone or with a number after it.
func numbered(name string, kinds ...string) bool {
	return slices.Contains(kinds, strings.TrimRight(name, "0123456789"))
}

func prefixed(name string, prefixes ...string) bool {
	name = strings.ToLower(name)
	return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(name, p) })
}

// machineTraffic adds up what the machine as a whole moved, from what each interface did: the real ones, or the busiest of the others while nothing went through a real one, as a bridge and its members count the same bytes. Of two equally busy ones it takes the first by name, so their mirrored directions do not swap from one reading to the next.
func machineTraffic(moved map[string]NetCount, virtual func(string) bool) NetCount {
	var busiest, real NetCount
	for _, name := range slices.Sorted(maps.Keys(moved)) {
		c := moved[name]
		switch {
		case !virtual(name):
			real.Received, real.Sent = real.Received+c.Received, real.Sent+c.Sent
		case c.Received+c.Sent > busiest.Received+busiest.Sent:
			busiest = c
		}
	}
	if real == (NetCount{}) {
		return busiest
	}
	return real
}

// movedSince is what each interface in both readings moved between them. A counter that went backwards moved nothing.
func movedSince(prev, cur map[string]NetCount) map[string]NetCount {
	out := make(map[string]NetCount, len(cur))
	for name, c := range cur {
		p, ok := prev[name]
		if !ok {
			continue
		}
		var d NetCount
		if c.Received >= p.Received {
			d.Received = c.Received - p.Received
		}
		if c.Sent >= p.Sent {
			d.Sent = c.Sent - p.Sent
		}
		out[name] = d
	}
	return out
}
