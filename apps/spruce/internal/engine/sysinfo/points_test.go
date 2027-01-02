package sysinfo

import (
	"slices"
	"testing"
	"time"
)

func pointsAt(offsets ...time.Duration) []Point {
	out := make([]Point, len(offsets))
	for i, d := range offsets {
		out[i].At = t0.Add(d)
	}
	return out
}

func TestPointOf(t *testing.T) {
	w := func(v float64) *float64 { return &v }
	v := Vitals{
		At:        time.Now(),
		CPU:       &CPUStats{Percent: 90, UserPercent: 60, SystemPercent: 30},
		Sensors:   []Sensor{{"CPU Core", 70}},
		Memory:    &MemoryStats{Percent: 60, Used: 6, App: 1, Wired: 2, Compressed: 3, Cached: 4},
		GPU:       &GPUStats{UtilizationPercent: 20, Device: &GPUDevice{Temperature: w(63), Power: w(180)}},
		DiskIO:    &DiskIO{ReadPerSec: 7, WritePerSec: 8},
		Network:   &NetworkIO{UploadPerSec: 9, DownloadPerSec: 10},
		Battery:   &BatteryStats{Present: true, Percent: 85, LoadWatts: w(72)},
		Processes: &ProcessLists{All: []ProcessUsage{{Watts: w(1.5)}, {}, {Watts: w(2)}}},
	}
	want := Point{
		At:     v.At.Round(0),
		HasCPU: true, CPUPercent: 90, CPUUser: 60, CPUSystem: 30,
		HasCPUHeat: true, CPUCelsius: 70,
		HasMemory: true, MemoryPercent: 60, MemoryUsed: 6, MemoryApp: 1, MemoryWired: 2, MemoryCompressed: 3, MemoryCached: 4,
		HasGPU: true, GPUPercent: 20, HasGPUHeat: true, GPUCelsius: 63, HasGPUWatts: true, GPUWatts: 180,
		HasDiskIO: true, DiskReadPerSec: 7, DiskWritePerSec: 8,
		HasNetwork: true, DownloadPerSec: 10, UploadPerSec: 9,
		HasBattery: true, BatteryPercent: 85,
		HasMachineWatts: true, MachineWatts: 72,
		HasProcessWatts: true, ProcessWatts: 3.5,
	}
	if got := PointOf(v); got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	// What was not read has no flag, and a machine without a battery no battery.
	if got := PointOf(Vitals{At: t0, Battery: &BatteryStats{}, Processes: &ProcessLists{All: []ProcessUsage{{}}}}); got != (Point{At: t0}) {
		t.Errorf("empty sample %+v", got)
	}
}

func TestAppendPoint(t *testing.T) {
	check := func(name string, got, want []Point) {
		t.Helper()
		if len(got) != len(want) {
			t.Errorf("%s: %d points, want %d", name, len(got), len(want))
			return
		}
		for i := range got {
			if !got[i].At.Equal(want[i].At) {
				t.Errorf("%s: point %d at %v, want %v", name, i, got[i].At, want[i].At)
			}
		}
	}
	add := func(points []Point, at time.Duration) []Point { return AppendPoint(points, Point{At: t0.Add(at)}) }

	kept := pointsAt(0, 2*time.Second, 4*time.Second)
	check("next", add(kept, 6*time.Second), pointsAt(0, 2*time.Second, 4*time.Second, 6*time.Second))
	check("already there", add(kept, 2*time.Second), kept)
	check("clock set back", add(kept, 3*time.Second), pointsAt(0, 2*time.Second, 3*time.Second))
	check("the input stays", kept, pointsAt(0, 2*time.Second, 4*time.Second))
	check("an hour later", add(kept, time.Hour+2*time.Second), pointsAt(2*time.Second, 4*time.Second, time.Hour+2*time.Second))
	check("after a long gap", add(kept, 5*time.Hour), pointsAt(5*time.Hour))
	check("the first", add(nil, 0), pointsAt(0))

	// Several at once are the same as one after the other.
	for _, next := range [][]Point{
		pointsAt(2*time.Second, 4*time.Second, 6*time.Second, 8*time.Second),
		pointsAt(6*time.Second, 3*time.Second, 5*time.Second),
		pointsAt(6*time.Second, time.Hour+3*time.Second),
		nil,
	} {
		want := kept
		for _, p := range next {
			want = AppendPoint(want, p)
		}
		check("a batch", AppendPoint(kept, next...), want)
		check("the input stays after a batch", kept, pointsAt(0, 2*time.Second, 4*time.Second))
	}
}

// A page opens with the points of an hour and the samples of the last two minutes, whose points are all there.
func TestAppendPointCopiesOnce(t *testing.T) {
	var hour []Point
	for i := range 1800 {
		hour = append(hour, Point{At: t0.Add(time.Duration(i) * 2 * time.Second)})
	}
	kept := slices.Clone(hour[len(hour)-60:])
	if n := testing.AllocsPerRun(10, func() { AppendPoint(hour, kept...) }); n != 1 {
		t.Errorf("%v allocations, want the one copy", n)
	}
}

func TestSamplerKeepsPointsAcrossStops(t *testing.T) {
	src := newFakeSource()
	s := testSampler(t, src, nil)
	_, ch, unsubscribe := s.Subscribe()
	first := receive(t, ch)
	for range 8 {
		receive(t, ch)
	}
	unsubscribe()
	waitStopped(t, s)
	before := s.Points()
	// More than Config.History, which bounds only the samples with their process tables.
	if len(before) < 9 || !before[0].At.Equal(first.At) {
		t.Fatalf("%d points", len(before))
	}

	// Ten minutes later the kept samples are stale, the points are not, and the gap stays.
	src.mu.Lock()
	src.at = src.at.Add(10 * time.Minute)
	src.mu.Unlock()
	_, ch, unsubscribe = s.Subscribe()
	next := receive(t, ch)
	points := s.Points()
	if len(points) <= len(before) || !points[0].At.Equal(first.At) || !points[len(before)].At.Equal(next.At) || next.At.Sub(points[len(before)-1].At) < 10*time.Minute {
		t.Fatalf("%d points after %d", len(points), len(before))
	}
	unsubscribe()
	waitStopped(t, s)

	// Points older than an hour go even while nobody samples.
	s.mu.Lock()
	for i := range s.points {
		s.points[i].At = time.Now().Add(-PointSpan - time.Minute)
	}
	s.points[len(s.points)-1].At = time.Now()
	s.mu.Unlock()
	if got := s.Points(); len(got) != 1 {
		t.Fatalf("%d points, want the one of the last hour", len(got))
	}
}
