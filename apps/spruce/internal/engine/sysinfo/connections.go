package sysinfo

import (
	"bytes"
	"encoding/csv"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

type Connection struct {
	PID                                                              int32
	App, Protocol, Local, Remote, State, Interface, Latency, Service string
	Traffic                                                          *NetCount
}

type TrafficSnapshot struct {
	At     time.Time
	Rows   []Connection
	Totals map[int32]NetCount
}

// Rates uses process totals, so sockets that close between samples still count.
func (s TrafficSnapshot) Rates(prev TrafficSnapshot) map[int32]NetworkIO {
	rates := map[int32]NetworkIO{}
	secs := s.At.Sub(prev.At).Seconds()
	if secs <= 0 {
		return rates
	}
	for pid, v := range s.Totals {
		if b, ok := prev.Totals[pid]; ok && v.Received >= b.Received && v.Sent >= b.Sent {
			rates[pid] = NetworkIO{DownloadPerSec: float64(v.Received-b.Received) / secs, UploadPerSec: float64(v.Sent-b.Sent) / secs}
		}
	}
	return rates
}

// ConnectionKey identifies a connection across snapshots.
type ConnectionKey struct {
	PID                     int32
	Protocol, Local, Remote string
}

// Key returns the identity ConnectionRates files c under.
func (c Connection) Key() ConnectionKey {
	return ConnectionKey{c.PID, c.Protocol, c.Local, c.Remote}
}

// ConnectionRates returns the throughput of each connection present in both snapshots. One that has no counters (listening sockets, and every connection on Windows and Linux) or whose counters restarted is absent. Sockets of one process that share a key, such as several listening on one UDP port, are summed, and absent while their number changes because their counters then no longer describe the same sockets.
func (s TrafficSnapshot) ConnectionRates(prev TrafficSnapshot) map[ConnectionKey]NetworkIO {
	rates := map[ConnectionKey]NetworkIO{}
	secs := s.At.Sub(prev.At).Seconds()
	if secs <= 0 {
		return rates
	}
	before := prev.byKey()
	for k, v := range s.byKey() {
		if b, ok := before[k]; ok && v.sockets == b.sockets && v.Received >= b.Received && v.Sent >= b.Sent {
			rates[k] = NetworkIO{DownloadPerSec: float64(v.Received-b.Received) / secs, UploadPerSec: float64(v.Sent-b.Sent) / secs}
		}
	}
	return rates
}

type keyTraffic struct {
	NetCount
	sockets int
}

func (s TrafficSnapshot) byKey() map[ConnectionKey]keyTraffic {
	out := make(map[ConnectionKey]keyTraffic, len(s.Rows))
	for _, c := range s.Rows {
		if c.Traffic == nil {
			continue
		}
		t := out[c.Key()]
		t.Received += c.Traffic.Received
		t.Sent += c.Traffic.Sent
		t.sockets++
		out[c.Key()] = t
	}
	return out
}

var services = map[string]string{"20": "FTP", "21": "FTP", "22": "SSH", "25": "SMTP", "53": "DNS", "67": "DHCP", "68": "DHCP", "80": "HTTP", "110": "POP3", "123": "NTP", "143": "IMAP", "443": "HTTPS", "445": "SMB", "465": "SMTPS", "587": "SMTP", "853": "DNS over TLS", "993": "IMAPS", "995": "POP3S", "3306": "MySQL", "3389": "RDP", "5353": "mDNS", "5432": "PostgreSQL", "6379": "Redis", "8080": "HTTP-alt", "8443": "HTTPS-alt"}

func service(c Connection) string {
	_, port, _ := net.SplitHostPort(c.Remote)
	if port == "" || port == "*" || port == "0" {
		_, port, _ = net.SplitHostPort(c.Local)
	}
	if port == "443" && strings.HasPrefix(c.Protocol, "UDP") {
		return "QUIC / HTTPS"
	}
	if name := services[port]; name != "" {
		return name
	}
	return port
}

func nettopEndpoint(s string, ipv6 bool) string {
	if ipv6 {
		if i := strings.LastIndexByte(s, '.'); i >= 0 {
			return net.JoinHostPort(s[:i], s[i+1:])
		}
	}
	return s
}

// localInterfaces are the names of this machine's interfaces by address. An address that several have, as link-local ones may, names none.
func localInterfaces() map[netip.Addr]string {
	out := map[netip.Addr]string{}
	list, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, i := range list {
		addrs, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			prefix, err := netip.ParsePrefix(a.String())
			if err != nil {
				continue
			}
			addr := prefix.Addr().Unmap()
			if name, taken := out[addr]; taken && name != i.Name {
				out[addr] = ""
				continue
			}
			out[addr] = i.Name
		}
	}
	return out
}

// interfaceOf is the interface that a socket's own address belongs to, "" for a socket open on all of them.
func interfaceOf(endpoint string, names map[netip.Addr]string) string {
	host, _, err := net.SplitHostPort(endpoint)
	if err != nil {
		return ""
	}
	addr, err := netip.ParseAddr(host)
	switch {
	case err != nil:
		return ""
	case addr.Zone() != "":
		return addr.Zone()
	case addr.IsLoopback():
		// All of 127.0.0.0/8 is the loopback interface's, which lists one address of it.
		addr = netip.AddrFrom4([4]byte{127, 0, 0, 1})
	}
	return names[addr.Unmap()]
}

// nettop in numeric CSV mode emits a process summary before its sockets.
// Empty byte columns mean unknown, as on listening sockets.
func parseNettop(data []byte, interfaces map[netip.Addr]string) TrafficSnapshot {
	out := TrafficSnapshot{Totals: map[int32]NetCount{}}
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	var pid int32
	var name string
	for {
		f, err := r.Read()
		if err != nil {
			break
		}
		if len(f) < 5 {
			pid = 0
			continue
		}
		label := strings.TrimSpace(f[0])
		received, e1 := strconv.ParseUint(f[2], 10, 64)
		sent, e2 := strconv.ParseUint(f[3], 10, 64)
		var count *NetCount
		if e1 == nil && e2 == nil {
			count = &NetCount{Received: received, Sent: sent}
		}
		local, remote, ok := strings.Cut(label, "<->")
		if !ok {
			pid = 0
			i := strings.LastIndexByte(label, '.')
			if i <= 0 {
				continue
			}
			n, err := strconv.ParseInt(label[i+1:], 10, 32)
			if err != nil || n <= 0 {
				continue
			}
			pid, name = int32(n), label[:i]
			if count != nil {
				out.Totals[pid] = *count
			}
			continue
		}
		proto, local, ok := strings.Cut(local, " ")
		if !ok || pid == 0 {
			continue
		}
		v6 := strings.HasSuffix(proto, "6")
		c := Connection{PID: pid, App: name, Protocol: strings.ToUpper(proto), Local: nettopEndpoint(strings.TrimSpace(local), v6), Remote: nettopEndpoint(strings.TrimSpace(remote), v6), State: f[1], Latency: f[4], Traffic: count}
		c.Service, c.Interface = service(c), interfaceOf(c.Local, interfaces)
		out.Rows = append(out.Rows, c)
	}
	return out
}
