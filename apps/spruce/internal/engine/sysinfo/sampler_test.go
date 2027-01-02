package sysinfo

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"spruce/apps/spruce/internal/engine/health"
)

// fakeSource counts reads and returns readings whose counters grow by a fixed amount per read, with a fake clock.
type fakeSource struct {
	mu        sync.Mutex
	reads     int
	lights    int // the reads that left something out
	primes    int // the baselines of the process rates
	batteries int
	infos     int
	// at is the time of the next reading; it advances by step per read.
	at   time.Time
	step time.Duration
	// failNetwork makes every reading miss the network.
	failNetwork bool
	batteryErr  error
	// ctxs are the contexts of the reads, to check that stopping cancels them.
	ctxs []context.Context
}

func newFakeSource() *fakeSource {
	return &fakeSource{at: time.Now(), step: 2 * time.Second}
}

func (f *fakeSource) Read(ctx context.Context, detail Detail) Readings {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	f.ctxs = append(f.ctxs, ctx)
	n := uint64(f.reads)
	r := Readings{
		At:        f.at,
		CPU:       []CPUTime{{Busy: float64(n), Total: float64(4 * n)}},
		Memory:    &MemoryStats{Total: 100, Used: 50, Percent: 50},
		DiskIO:    map[string]DiskCount{"disk0": {Read: 1000 * n, Written: 0}},
		Network:   map[string]NetCount{"en0": {Received: 2000 * n, Sent: 0}},
		Processes: []ProcessSample{{PID: 7, Created: 1, Name: "busy", CPU: time.Duration(n) * time.Second, HasCPU: true}},
		Errors:    map[string]error{},
	}
	if f.failNetwork {
		r.Network = nil
		r.Errors[MetricNetwork] = errors.New("netstat failed")
	}
	f.at = f.at.Add(f.step)
	r.Skipped = Full &^ detail
	if detail&WithProcesses == 0 {
		r.Processes = nil
	}
	if detail != Full {
		f.lights++
	}
	return r
}

func (f *fakeSource) Processes(context.Context) ([]ProcessSample, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.primes++
	return []ProcessSample{{PID: 7, Created: 1, Name: "busy", CPU: time.Duration(f.reads) * time.Second, HasCPU: true}}, nil
}

func (f *fakeSource) Battery(context.Context) (BatteryStats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.batteries++
	if f.batteryErr != nil {
		return BatteryStats{}, f.batteryErr
	}
	return BatteryStats{Present: true, Percent: 80, State: BatteryDischarging}, nil
}

func (f *fakeSource) Info(ctx context.Context) SystemInfo {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.infos++
	return SystemInfo{OSName: "macOS", LogicalCores: 8}
}

func (f *fakeSource) counts() (reads, batteries int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads, f.batteries
}

func testSampler(t *testing.T, src Source, log *slog.Logger) *Sampler {
	t.Helper()
	cfg := Config{Interval: 5 * time.Millisecond, History: 5, BatteryEvery: time.Minute, TopN: 3}
	s, err := New(cfg, src, log)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func receive(t *testing.T, ch <-chan Vitals) Vitals {
	t.Helper()
	select {
	case v, ok := <-ch:
		if !ok {
			t.Fatal("channel closed")
		}
		return v
	case <-time.After(10 * time.Second):
		t.Fatal("no sample")
	}
	return Vitals{}
}

// waitStopped waits until every sampling goroutine has returned.
func waitStopped(t *testing.T, s *Sampler) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		s.runs.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("sampling did not stop")
	}
}

func TestSamplerLifecycle(t *testing.T) {
	src := newFakeSource()
	s := testSampler(t, src, nil)
	if reads, _ := src.counts(); reads != 0 {
		t.Fatal("New read the machine")
	}

	history, ch, unsubscribe := s.Subscribe()
	if len(history) != 0 {
		t.Fatalf("history before any sample: %d", len(history))
	}
	// The first sample already has rates: the run reads a baseline first.
	v := receive(t, ch)
	if v.CPU == nil || v.CPU.Percent != 25 || v.DiskIO == nil || v.DiskIO.ReadPerSec != 500 || v.Network == nil || v.Network.DownloadPerSec != 1000 {
		t.Fatalf("first sample %+v", v)
	}

	// A second subscriber shares the run and gets the history so far.
	history2, ch2, unsubscribe2 := s.Subscribe()
	if len(history2) == 0 || !history2[0].At.Equal(v.At) {
		t.Fatalf("second subscriber's history %d", len(history2))
	}
	receive(t, ch2)
	unsubscribe2()
	unsubscribe2() // idempotent
	if _, ok := <-ch2; ok {
		t.Fatal("channel open after unsubscribe")
	}
	// Still sampling for the first subscriber.
	for range 6 {
		receive(t, ch)
	}
	waitFor(t, "the battery", func() bool { b := receive(t, ch).Battery; return b != nil && b.Present })

	unsubscribe()
	waitStopped(t, s)
	reads, _ := src.counts()
	src.mu.Lock()
	for _, ctx := range src.ctxs {
		if ctx.Err() == nil {
			t.Error("a read's context was not cancelled when sampling stopped")
		}
	}
	src.mu.Unlock()

	// History is bounded by Config.History and survives the stop.
	s.mu.Lock()
	kept := s.history.len()
	s.mu.Unlock()
	if kept != 5 {
		t.Fatalf("kept %d samples, want 5", kept)
	}

	time.Sleep(20 * time.Millisecond)
	if after, _ := src.counts(); after != reads {
		t.Fatalf("read %d more times after the last unsubscribe", after-reads)
	}

	// Coming back shows the history at once and starts sampling again.
	history3, ch3, unsubscribe3 := s.Subscribe()
	defer unsubscribe3()
	if len(history3) != 5 {
		t.Fatalf("history on return: %d", len(history3))
	}
	for i := 1; i < len(history3); i++ {
		if !history3[i].At.After(history3[i-1].At) {
			t.Fatal("history not oldest first")
		}
	}
	next := receive(t, ch3)
	if !next.At.After(history3[len(history3)-1].At) {
		t.Fatal("new sample older than the history")
	}
}

func TestSamplerDropsStaleHistory(t *testing.T) {
	src := newFakeSource()
	s := testSampler(t, src, nil)
	_, ch, unsubscribe := s.Subscribe()
	receive(t, ch)
	unsubscribe()
	waitStopped(t, s)

	// Pretend the kept samples are from long ago (more than History intervals).
	s.mu.Lock()
	vals := s.history.values()
	s.history.reset()
	for _, v := range vals {
		v.At = v.At.Add(-time.Hour)
		s.history.push(v)
	}
	s.mu.Unlock()

	history, _, unsubscribe := s.Subscribe()
	defer unsubscribe()
	if len(history) != 0 {
		t.Fatalf("stale history returned: %d samples", len(history))
	}
}

func TestSamplerLateRunDoesNotPublish(t *testing.T) {
	src := newFakeSource()
	s := testSampler(t, src, nil)
	_, _, unsubscribe := s.Subscribe()
	s.mu.Lock()
	oldGen := s.gen
	s.mu.Unlock()
	unsubscribe()
	waitStopped(t, s)

	_, ch, unsubscribe := s.Subscribe()
	defer unsubscribe()
	// A sample from the stopped run that arrives now (it was still reading when it was stopped) is dropped.
	marker := Vitals{At: t0}
	s.publish(oldGen, marker)
	s.mu.Lock()
	kept := s.history.values()
	s.mu.Unlock()
	for _, v := range append(kept, drain(ch)...) {
		if v.At.Equal(t0) {
			t.Fatal("a stopped run published")
		}
	}
}

func drain(ch <-chan Vitals) []Vitals {
	var out []Vitals
	for {
		select {
		case v := <-ch:
			out = append(out, v)
		default:
			return out
		}
	}
}

func TestSamplerBatteryCached(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		s := testSampler(t, src, nil)
		_, ch, unsubscribe := s.Subscribe()
		for range 5 {
			if v := receive(t, ch); v.Battery == nil || v.Battery.Percent != 80 {
				t.Fatalf("battery %+v", v.Battery)
			}
		}
		unsubscribe()
		waitStopped(t, s)
		// The fake clock advances 2 s per reading and BatteryEvery is a minute: one battery read for all five samples.
		if _, batteries := src.counts(); batteries != 1 {
			t.Fatalf("battery read %d times", batteries)
		}

		// With a 10 s step, the reading is refreshed every 6 samples or so.
		src.mu.Lock()
		src.step = 10 * time.Second
		src.mu.Unlock()
		_, ch, unsubscribe = s.Subscribe()
		for range 14 {
			receive(t, ch)
		}
		unsubscribe()
		waitStopped(t, s)
		if _, batteries := src.counts(); batteries < 3 || batteries > 4 {
			t.Fatalf("battery read %d times in total, want 3 or 4", batteries)
		}
	})
}

func TestSamplerMetricErrorsAreIndependentAndLoggedOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		src.failNetwork = true
		src.step = 20 * time.Second // the battery is read again every three samples
		src.batteryErr = errors.New("ioreg failed")
		var buf bytes.Buffer
		var mu sync.Mutex
		log := slog.New(slog.NewTextHandler(&lockedWriter{w: &buf, mu: &mu}, nil))
		s := testSampler(t, src, log)
		_, ch, unsubscribe := s.Subscribe()
		for range 9 {
			v := receive(t, ch)
			if v.Network != nil || v.Battery != nil {
				t.Fatalf("failed metrics present: %+v", v)
			}
			if v.CPU == nil || v.Memory == nil || v.DiskIO == nil {
				t.Fatalf("working metrics missing: %+v", v)
			}
		}
		unsubscribe()
		waitStopped(t, s)
		mu.Lock()
		out := buf.String()
		mu.Unlock()
		if n := strings.Count(out, "metric=network"); n != 1 {
			t.Errorf("network failure logged %d times:\n%s", n, out)
		}
		if _, batteries := src.counts(); batteries < 3 {
			t.Errorf("battery read %d times", batteries)
		}
		if n := strings.Count(out, "metric=battery"); n != 1 {
			t.Errorf("battery failure logged %d times:\n%s", n, out)
		}
	})
}

type lockedWriter struct {
	w  *bytes.Buffer
	mu *sync.Mutex
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func TestSamplerSlowSubscriberKeepsLatest(t *testing.T) {
	src := newFakeSource()
	s := testSampler(t, src, nil)
	_, ch, unsubscribe := s.Subscribe()
	defer unsubscribe()
	// Never reading while many samples are published must not block sampling.
	deadline := time.Now().Add(10 * time.Second)
	for {
		if reads, _ := src.counts(); reads > 3*subscriberBuffer {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("sampling blocked on a slow subscriber")
		}
		time.Sleep(time.Millisecond)
	}
	// Sampling goes on while the test reads, so draining until empty can pick up a sample published after the check; read only what was buffered at this moment.
	n := len(ch)
	got := make([]Vitals, 0, n)
	for range n {
		got = append(got, <-ch)
	}
	if len(got) == 0 || len(got) > subscriberBuffer {
		t.Fatalf("buffered %d samples", len(got))
	}
	for i := 1; i < len(got); i++ {
		if !got[i].At.After(got[i-1].At) {
			t.Fatal("buffered samples out of order")
		}
	}
}

func TestSamplerInfoCached(t *testing.T) {
	src := newFakeSource()
	s := testSampler(t, src, nil)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	s.Info(cancelled) // not cached: it may be incomplete
	for range 3 {
		if got := s.Info(context.Background()); got.OSName != "macOS" || got.LogicalCores != 8 {
			t.Fatalf("info %+v", got)
		}
	}
	src.mu.Lock()
	defer src.mu.Unlock()
	if src.infos != 2 {
		t.Fatalf("Info read %d times, want 2", src.infos)
	}
}

func TestNewValidates(t *testing.T) {
	if err := DefaultConfig().Validate(); err != nil {
		t.Fatal(err)
	}
	for i, mutate := range []func(*Config){
		func(c *Config) { c.Interval = 0 },
		func(c *Config) { c.History = 0 },
		func(c *Config) { c.BatteryEvery = -1 },
		func(c *Config) { c.TopN = 0 },
	} {
		cfg := DefaultConfig()
		mutate(&cfg)
		if _, err := New(cfg, newFakeSource(), nil); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
	if _, err := New(DefaultConfig(), nil, nil); err == nil {
		t.Error("nil source accepted")
	}
}

// waitFor polls cond, which a sampling goroutine makes true.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for ", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func (f *fakeSource) fullReads() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads - f.lights
}

func TestSamplerPageJoinsIndicators(t *testing.T) {
	src := newFakeSource()
	s := testSampler(t, src, nil)
	_, other, leave := s.subscribe(func() Detail { return Indicators })
	waitFor(t, "the battery", func() bool { return receive(t, other).Battery != nil })
	for range 3 {
		if v := receive(t, other); v.Skipped != Full || v.Processes != nil || v.CPU == nil || v.Network == nil || v.Battery == nil {
			t.Fatalf("sample without details %+v", v)
		}
	}
	if n := src.fullReads(); n != 0 {
		t.Fatalf("%d full reads for a subscriber that needs none", n)
	}

	// A page joins: neither its history nor its samples leave anything out. Only the first can come too soon for the CPU figure of each process.
	history, full, unsubscribe := s.Subscribe()
	if len(history) != 0 {
		t.Fatalf("samples without processes in the history: %+v", history)
	}
	for i := range 3 {
		v := receive(t, full)
		if i == 0 && v.MeasuringRates {
			continue
		}
		if v.Skipped != 0 || v.Processes == nil || len(v.Processes.TopCPU) != 1 || *v.Processes.TopCPU[0].CPUPercent != 50 {
			t.Fatalf("full sample %+v", v)
		}
	}
	// The other subscriber stays on its channel and gets the full samples now.
	waitFor(t, "a full sample for the other subscriber", func() bool { return receive(t, other).Skipped == 0 })

	unsubscribe()
	waitFor(t, "samples without details again", func() bool { return receive(t, other).Skipped == Full })
	leave()
	waitStopped(t, s)

	// The points hold every sample; a page gets only the ones that left nothing out.
	points := s.Points()
	if len(points) < 7 {
		t.Errorf("%d points", len(points))
	}
	for i, p := range points {
		if !p.HasCPU || !p.HasNetwork || p.CPUPercent != 25 || i > 0 && !p.At.After(points[i-1].At) {
			t.Fatalf("point %d: %+v", i, p)
		}
	}
	history, _, unsubscribe = s.Subscribe()
	defer unsubscribe()
	if len(history) == 0 {
		t.Error("the full samples are gone")
	}
	for _, v := range history {
		if v.Skipped != 0 {
			t.Fatalf("history holds %+v", v)
		}
	}
}

// A page or a panel that opens right after a sample doesn't wait the whole interval for what that sample left out.
func TestSamplerAnswersANewPageSoon(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := DefaultConfig()
		s, err := New(cfg, newFakeSource(), nil)
		if err != nil {
			t.Fatal(err)
		}
		_, light, leave := s.subscribe(func() Detail { return Indicators })
		<-light
		opened := time.Now()
		_, full, unsubscribe := s.Subscribe()
		if v := <-full; v.Skipped != 0 || v.Processes == nil {
			t.Errorf("sample %+v", v)
		}
		if waited := time.Since(opened); waited != cfg.Interval/4 {
			t.Errorf("waited %v", waited)
		}
		<-full
		if waited := time.Since(opened); waited != cfg.Interval/4+cfg.Interval {
			t.Errorf("the second sample came after %v", waited)
		}
		unsubscribe()
		leave()
		s.runs.Wait()
	})
}

func TestSamplerKeepsTheRunBetweenPages(t *testing.T) {
	src := newFakeSource()
	cfg := DefaultConfig()
	cfg.Interval = time.Hour // only the baseline is read
	s, err := New(cfg, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _, leave := s.subscribe(func() Detail { return Indicators })
	defer leave()
	s.mu.Lock()
	gen := s.gen
	s.mu.Unlock()
	// A page that joins before the first reading is served by that reading, without a baseline of its own.
	waitFor(t, "the first reading", func() bool { reads, _ := src.counts(); return reads == 1 })
	primes := func(want int) func() bool {
		return func() bool { src.mu.Lock(); defer src.mu.Unlock(); return src.primes == want }
	}
	_, _, unsubscribe := s.Subscribe()
	waitFor(t, "the baseline of the process rates", primes(1))
	// Going from one page to the next leaves the other subscriber alone for a moment; the run goes on with the baseline it has.
	unsubscribe()
	_, _, unsubscribe = s.Subscribe()
	defer unsubscribe()
	waitFor(t, "the request of the second page", func() bool { return len(s.prime) == 0 })
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != gen || !primes(1)() {
		t.Errorf("run %d, was %d; or the baseline was read again", s.gen, gen)
	}
}

func TestSamplerBatteryHeatFromSensor(t *testing.T) {
	sensors := []Sensor{{"PMU tdie1", 80}, {"gas gauge battery", 31}}
	read := &BatteryStats{Present: true}
	if got := withSensorHeat(read, sensors); deref64(got.Celsius) != 31 || read.Celsius != nil {
		t.Errorf("got %+v from %+v", got, read)
	}
	own := 25.0
	if got := withSensorHeat(&BatteryStats{Present: true, Celsius: &own}, sensors); *got.Celsius != 25 {
		t.Errorf("the battery's own figure was replaced: %v", *got.Celsius)
	}
	if got := withSensorHeat(&BatteryStats{}, sensors); got.Celsius != nil {
		t.Error("a temperature without a battery")
	}
	if withSensorHeat(nil, sensors) != nil {
		t.Error("an unread battery became one")
	}
}

func deref64(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// hangingBattery answers its first battery read only when that read is cancelled, as a helper process does.
type hangingBattery struct {
	*fakeSource
	once    sync.Once
	reading chan struct{}
}

func (h *hangingBattery) Battery(ctx context.Context) (BatteryStats, error) {
	first := false
	h.once.Do(func() { first = true })
	if first {
		close(h.reading)
		<-ctx.Done()
		return BatteryStats{}, ctx.Err()
	}
	return h.fakeSource.Battery(ctx)
}

func TestSamplerStoppedBatteryReadIsNoFailure(t *testing.T) {
	var (
		buf bytes.Buffer
		mu  sync.Mutex
	)
	src := &hangingBattery{fakeSource: newFakeSource(), reading: make(chan struct{})}
	s := testSampler(t, src, slog.New(slog.NewTextHandler(&lockedWriter{w: &buf, mu: &mu}, nil)))
	_, _, leave := s.subscribe(func() Detail { return Indicators })
	<-src.reading
	// The only subscriber leaves while the run reads the battery, which stops that run and its read, and a page opens.
	leave()
	_, full, unsubscribe := s.Subscribe()
	defer unsubscribe()
	// The stopped read does not leave the next run without a battery.
	waitFor(t, "the battery", func() bool { return receive(t, full).Battery != nil })
	mu.Lock()
	defer mu.Unlock()
	if buf.Len() != 0 {
		t.Errorf("logged %s", buf.String())
	}
}

// slowBattery takes its time to answer.
type slowBattery struct {
	*fakeSource
	takes time.Duration
}

func (s *slowBattery) Battery(ctx context.Context) (BatteryStats, error) {
	b, err := s.fakeSource.Battery(ctx)
	select {
	case <-time.After(s.takes):
		return b, err
	case <-ctx.Done():
		return BatteryStats{}, ctx.Err()
	}
}

func TestSamplerDoesNotWaitForTheBattery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := DefaultConfig()
		// Longer than BatteryEvery, so a second reading would be due while the first one runs.
		src := &slowBattery{newFakeSource(), 43500 * time.Millisecond}
		s, err := New(cfg, src, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, ch, unsubscribe := s.Subscribe()
		began := time.Now()
		for i := range 60 {
			v := <-ch
			at := cfg.Interval/2 + time.Duration(i)*cfg.Interval
			if waited := time.Since(began); waited != at {
				t.Fatalf("sample %d came after %v", i, waited)
			}
			if answered := at > src.takes; answered != (v.Battery != nil) || answered == v.BatteryPending {
				t.Errorf("after %v: battery %+v, pending %v", at, v.Battery, v.BatteryPending)
			}
			// The next reading begins with the sample that holds the last, 44 s after the last one began.
			want := 1 + int((at-time.Second)/(44*time.Second))
			synctest.Wait()
			if _, batteries := src.counts(); batteries != want {
				t.Errorf("after %v: %d readings, want %d", at, batteries, want)
			}
		}
		unsubscribe()
		s.runs.Wait()
	})
}

func TestSamplerLogsAMetricOnceAcrossDetails(t *testing.T) {
	var buf bytes.Buffer
	s := testSampler(t, newFakeSource(), slog.New(slog.NewTextHandler(&buf, nil)))
	failed := map[string]error{MetricProcesses: errors.New("no list"), MetricGPU: errors.New("no GPU"), MetricBattery: errors.New("no battery"), MetricNetwork: errors.New("no network")}
	s.noteErrors(0, failed, true)
	// Neither a sample without details nor a baseline asked for the first three, so only the network is known to work again.
	s.noteErrors(Full, nil, false)
	s.noteErrors(0, failed, true)
	for metric, want := range map[string]int{MetricProcesses: 1, MetricGPU: 1, MetricBattery: 1, MetricNetwork: 2} {
		if n := strings.Count(buf.String(), "metric="+metric+" "); n != want {
			t.Errorf("%s logged %d times, want %d", metric, n, want)
		}
	}
	s.noteErrors(0, nil, true)
	if len(s.failing) != 0 {
		t.Errorf("still failing: %v", s.failing)
	}
}

type recordingSource struct {
	*fakeSource
	levels chan Detail
}

func (f *recordingSource) Read(ctx context.Context, level Detail) Readings {
	select {
	case f.levels <- level:
	case <-ctx.Done():
	}
	r := f.fakeSource.Read(ctx, level)
	r.At = time.Now()
	if level == Full {
		r.Processes = []ProcessSample{{PID: 42, Created: 123, Name: "Test", HasCPU: true, CPU: time.Second}, {PID: 100, Name: "protected"}}
	}
	return r
}

type fallbackSource struct{ calls int }

func (f *fallbackSource) Sample(context.Context) (health.Snapshot, error) {
	f.calls++
	return health.Snapshot{}, nil
}

func TestSamplingFollowsVisibleConsumers(t *testing.T) {
	src := &recordingSource{newFakeSource(), make(chan Detail, 16)}
	sampler := testSampler(t, src, nil)
	var gpu atomic.Bool
	_, _, stop := sampler.subscribe(func() Detail {
		if gpu.Load() {
			return WithGPU
		}
		return Indicators
	})
	defer stop()
	expect := func(want Detail) {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for {
			select {
			case got := <-src.levels:
				if got == want {
					return
				}
			case <-deadline:
				t.Fatalf("no read at detail %v", want)
			}
		}
	}
	expect(Indicators)
	gpu.Store(true)
	expect(WithGPU)
	_, ch, closePage := sampler.Subscribe()
	defer closePage()
	expect(Full)
	for receive(t, ch).Processes == nil {
	}
	fallback := &fallbackSource{}
	alerts := sampler.Alerts(fallback)
	snap, err := alerts.Sample(t.Context())
	if err != nil || len(snap.Processes) != 1 || snap.Processes[0].CreateTime.UnixMilli() != 123 || snap.Processes[0].CPUTime != time.Second || fallback.calls != 0 {
		t.Fatalf("bad shared snapshot: %+v, %v", snap, err)
	}
	closePage()
	expect(WithGPU)
	gpu.Store(false)
	expect(Indicators)
	stop()
	waitStopped(t, sampler)
	sampler.processAt = time.Now().Add(-time.Minute)
	listed := src.primes
	if _, err := alerts.Sample(t.Context()); err != nil || src.primes-listed+fallback.calls != 1 {
		t.Fatalf("a stale reading led to %d own readings and %d of the fallback: %v", src.primes-listed, fallback.calls, err)
	}
	if mac := runtime.GOOS == "darwin"; mac != (fallback.calls == 0) {
		t.Errorf("the fallback was asked %d times", fallback.calls)
	}
}

// listSource has nothing but a list of processes.
type listSource struct {
	Source
	procs []ProcessSample
	err   error
}

func (s listSource) Processes(context.Context) ([]ProcessSample, error) { return s.procs, s.err }

func TestAlertsListProcessesWithTheSamplersSource(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the fallback lists them here")
	}
	sample := func(src Source) (health.Snapshot, error) {
		return testSampler(t, src, nil).Alerts(&fallbackSource{}).Sample(t.Context())
	}
	before := time.Now()
	snap, err := sample(listSource{procs: []ProcessSample{
		{PID: 42, Created: 123, Name: "Test", HasCPU: true, CPU: time.Second},
		{PID: 100, Created: 123, Name: "another user's"},
		{PID: 101, Name: "without a start time", HasCPU: true},
	}})
	if err != nil || len(snap.Processes) != 1 || snap.Processes[0].PID != 42 || snap.At.Before(before) {
		t.Errorf("snapshot %+v, %v", snap, err)
	}
	failure := errors.New("no list")
	if _, err := sample(listSource{err: failure}); !errors.Is(err, failure) {
		t.Errorf("error %v", err)
	}
}

type baselineSource struct {
	*fakeSource
	calls int
}

func (s *baselineSource) Processes(context.Context) ([]ProcessSample, error) {
	s.calls++
	return []ProcessSample{{PID: 61, Created: 100, Name: "app", HasCPU: true, CPU: time.Second}}, nil
}

func TestProcessBaselineOnDemand(t *testing.T) {
	src := &baselineSource{fakeSource: newFakeSource()}
	s := testSampler(t, src, nil)
	prev := Readings{At: time.Now().Add(-time.Second), Skipped: WithGPU | WithProcesses}
	s.subs[make(chan Vitals)] = func() Detail { return WithGPU }
	s.seedProcesses(t.Context(), &prev)
	if src.calls != 0 {
		t.Fatal("GPU seeded process counters")
	}
	s.subs[make(chan Vitals)] = func() Detail { return WithProcesses }
	if s.demand() != WithGPU|WithProcesses {
		t.Fatal("independent details did not combine")
	}
	s.seedProcesses(t.Context(), &prev)
	s.seedProcesses(t.Context(), &prev)
	if src.calls != 1 || prev.Skipped != WithGPU {
		t.Fatal("expected a single baseline read")
	}
	cur := Readings{At: prev.At.Add(2 * time.Second), processTime: prev.processTime.Add(time.Second), Processes: []ProcessSample{{PID: 61, Created: 100, Name: "app", HasCPU: true, CPU: 1500 * time.Millisecond}}}
	v := derive(&prev, cur, 8)
	if v.MeasuringRates || len(v.Processes.TopCPU) != 1 || *v.Processes.TopCPU[0].CPUPercent != 50 {
		t.Fatalf("expected 50%% over the process interval, got %+v", v.Processes)
	}
	cur.processTime = prev.processTime.Add(50 * time.Millisecond)
	if v := derive(&prev, cur, 8); !v.MeasuringRates || len(v.Processes.TopCPU) != 0 {
		t.Fatal("unreliable short interval shown as measured")
	}
}

func TestTemperatureSources(t *testing.T) {
	temp := 68.
	v := Vitals{Sensors: []Sensor{{"CPU", 58}, {"GPU", 47}}, GPU: &GPUStats{Device: &GPUDevice{Temperature: &temp}}}
	if got := v.Temperatures(); len(got) != 3 || got[0].Celsius != 68 || v.Sensors[0].Celsius != 58 {
		t.Fatal(got)
	}
	if got, ok := v.Hottest(); !ok || got != 68 {
		t.Fatal(got)
	}
	temp = 47
	if len(v.Temperatures()) != 2 {
		t.Fatal("duplicate GPU sensor")
	}
	temp = 0
	if got, ok := v.GPUHeat(); !ok || got != 47 {
		t.Fatal(got)
	}
	if got, ok := v.Hottest(); !ok || got != 58 {
		t.Fatal(got)
	}
}
