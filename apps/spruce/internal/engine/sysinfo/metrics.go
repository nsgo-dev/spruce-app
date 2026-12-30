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

func (v *Vitals) driverHeat() (float64, bool) {
	if v == nil || v.GPU == nil || v.GPU.Device == nil || v.GPU.Device.Temperature == nil {
		return 0, false
	}
	t := *v.GPU.Device.Temperature
	return t, t > 0 && t < 150
}

// Hottest reads the first sorted sensor and the GPU without building
// a merged list for every point in the menu bar history.
func (v *Vitals) Hottest() (float64, bool) {
	t, ok := v.driverHeat()
	if v != nil && len(v.Sensors) > 0 && (!ok || v.Sensors[0].Celsius > t) {
		return v.Sensors[0].Celsius, true
	}
	if !ok {
		return 0, false
	}
	return t, true
}

// Temperatures merges a GPU driver's reading with the system sensors,
// hottest first. Published samples and the CLI sensor list stay unchanged.
func (v *Vitals) Temperatures() []Sensor {
	if v == nil {
		return nil
	}
	t, ok := v.driverHeat()
	if !ok {
		return v.Sensors
	}
	idx := len(v.Sensors)
	for i, s := range v.Sensors {
		if s.Celsius == t && (strings.HasPrefix(s.Name, "TG") || strings.Contains(strings.ToLower(s.Name), "gpu")) {
			return v.Sensors
		}
		if s.Celsius < t && idx == len(v.Sensors) {
			idx = i
		}
	}
	out := make([]Sensor, 0, len(v.Sensors)+1)
	out = append(out, v.Sensors[:idx]...)
	out = append(out, Sensor{Name: "GPU", Celsius: t})
	return append(out, v.Sensors[idx:]...)
}

func (v *Vitals) GPUHeat() (float64, bool) {
	if v == nil {
		return 0, false
	}
	if t, ok := v.driverHeat(); ok {
		return t, true
	}
	for _, sensor := range v.Sensors {
		if strings.Contains(strings.ToLower(sensor.Name), "gpu") || strings.HasPrefix(sensor.Name, "TG") {
			return sensor.Celsius, true
		}
	}
	return 0, false
}
