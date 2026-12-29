package sysinfo

import (
	"bytes"
	"encoding/csv"
	"net"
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

// nettop in numeric CSV mode emits a process summary before its sockets.
// Empty byte columns mean unknown, as on listening sockets.
func parseNettop(data []byte) TrafficSnapshot {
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
		if len(f) < 6 {
			pid = 0
			continue
		}
		label := strings.TrimSpace(f[0])
		received, e1 := strconv.ParseUint(f[3], 10, 64)
		sent, e2 := strconv.ParseUint(f[4], 10, 64)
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
		c := Connection{PID: pid, App: name, Protocol: strings.ToUpper(proto), Local: nettopEndpoint(strings.TrimSpace(local), v6), Remote: nettopEndpoint(strings.TrimSpace(remote), v6), State: f[2], Interface: f[1], Latency: f[5], Traffic: count}
		c.Service = service(c)
		out.Rows = append(out.Rows, c)
	}
	return out
}
