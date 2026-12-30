package sysinfo

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/sensors"

	"spruce/apps/spruce/internal/engine/msg"
)

type EngineUsage struct {
	Name    msg.Msg
	Percent float64
}
type Sensor struct {
	Name    string
	Celsius float64
}
type Interface struct {
	Name string
	NetCount
	Rate *NetworkIO
}
type Volume struct {
	Mount, Type string
	DiskUsage
}

func interfaceRates(prev, cur map[string]NetCount, secs float64) []Interface {
	var list []Interface
	for name, c := range cur {
		i := Interface{Name: name, NetCount: c}
		if p, ok := prev[name]; ok && secs > 0 && c.Received >= p.Received && c.Sent >= p.Sent {
			i.Rate = &NetworkIO{DownloadPerSec: float64(c.Received-p.Received) / secs, UploadPerSec: float64(c.Sent-p.Sent) / secs}
		}
		list = append(list, i)
	}
	slices.SortFunc(list, func(a, b Interface) int { return cmp.Compare(a.Name, b.Name) })
	return list
}

func readSensors(ctx context.Context) []Sensor {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	rows, _ := sensors.TemperaturesWithContext(ctx)
	var out []Sensor
	for _, v := range rows {
		if v.Temperature > 0 && v.Temperature < 150 {
			out = append(out, Sensor{v.SensorKey, v.Temperature})
		}
	}
	slices.SortFunc(out, func(a, b Sensor) int { return cmp.Compare(b.Celsius, a.Celsius) })
	return out
}

// CPUHeat returns only sensors identifiable as CPU sensors.
func (v *Vitals) CPUHeat() (float64, bool) {
	if v != nil {
		for _, s := range v.Sensors {
			key := strings.ToLower(s.Name)
			if strings.HasPrefix(s.Name, "TC") || strings.Contains(key, "cpu") || strings.Contains(key, "core") || strings.Contains(key, "k10temp") || strings.Contains(key, "package id") {
				return s.Celsius, true
			}
		}
	}
	return 0, false
}
