package sysinfo

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"runtime"
	"slices"
	"sync"
	"time"

	"spruce/apps/spruce/internal/engine/health"
)

// Config tunes the sampler.
type Config struct {
	// Interval is the time between samples; the first comes Interval/2 after sampling starts.
	Interval time.Duration
	// History is how many samples are kept for a page that subscribes later.
	History int
	// BatteryEvery is how often the battery is read; samples in between reuse the last reading.
	BatteryEvery time.Duration
	// TopN is the length of each process list.
	TopN int
}

// DefaultConfig samples every 2 s, keeps 2 minutes of history, reads the battery every 30 s and lists 8 processes.
func DefaultConfig() Config {
	return Config{Interval: 2 * time.Second, History: 60, BatteryEvery: 30 * time.Second, TopN: 8}
}

// Validate reports a configuration the sampler cannot use.
func (c Config) Validate() error {
	switch {
	case c.Interval <= 0:
		return errors.New("sysinfo: Interval must be positive")
	case c.History < 1:
		return errors.New("sysinfo: History must be at least 1")
	case c.BatteryEvery < 0:
		return errors.New("sysinfo: BatteryEvery must not be negative")
	case c.TopN < 1:
		return errors.New("sysinfo: TopN must be at least 1")
	}
	return nil
}

// subscriberBuffer is how many samples a subscriber may fall behind before it loses the oldest.
const subscriberBuffer = 4

// Detail names the parts of a reading that cost more than a glance. Requests are combined on every sample, so opening a page or a panel never resets the rate baseline.
type Detail uint32

const (
	Indicators    Detail = 0
	WithGPU       Detail = 1
	WithProcesses Detail = 2
	WithSensors   Detail = 4
	Full                 = WithGPU | WithProcesses | WithSensors
)

// Sampler samples the machine while anyone subscribes.
type Sampler struct {
	cfg Config
	src Source
	log *slog.Logger

	mu      sync.Mutex
	history *ring[Vitals]
	points  []Point
	subs    map[chan Vitals]func() Detail
	prime   chan struct{}
	// gen counts sampling runs; a run publishes only while it is the current one, so a run that is still finishing a read after it was stopped never adds to the history of the next.
	gen  uint64
	stop context.CancelFunc
	// The last battery reading, nil when it failed, and when it began. Samples reuse it until the next one has answered.
	battery   *BatteryStats
	batteryAt time.Time
	// failing holds the error text of each metric that failed in the latest reading, so a persistent failure is logged once.
	failing map[string]string
	// runs counts sampling goroutines that have not returned (tests wait on it).
	runs sync.WaitGroup

	processAt time.Time
	processes []ProcessSample
	infoMu    sync.Mutex
	info      *SystemInfo
}

// New returns a Sampler over src with cfg. It takes no samples until the first Subscribe.
func New(cfg Config, src Source, log *slog.Logger) (*Sampler, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if src == nil {
		return nil, errors.New("sysinfo: nil Source")
	}
	if log == nil {
		log = slog.Default()
	}
	return &Sampler{
		cfg:     cfg,
		src:     src,
		log:     log.With("component", "sysinfo"),
		history: newRing[Vitals](cfg.History),
		subs:    make(map[chan Vitals]func() Detail),
		prime:   make(chan struct{}, 1),
		failing: make(map[string]string),
	}, nil
}

// Subscribe starts sampling if nobody else listens and returns the samples kept from earlier (oldest first), a channel that receives every later sample, and a function that unsubscribes and closes the channel. Sampling stops when the last subscriber leaves; the history stays for the next one unless it is older than History intervals by then. A subscriber more than a few samples behind loses the oldest ones. Neither the history nor the channel holds a sample that leaves anything out (see Vitals.Skipped): what was sampled for others before is only in Points.
func (s *Sampler) Subscribe() (history []Vitals, samples <-chan Vitals, unsubscribe func()) {
	return s.subscribe(nil)
}

// subscribe adds a subscriber that needs what detail says at each sample, or full samples when it is nil.
func (s *Sampler) subscribe(detail func() Detail) ([]Vitals, <-chan Vitals, func()) {
	ch := make(chan Vitals, subscriberBuffer)
	s.mu.Lock()
	if s.stop == nil {
		s.start()
	}
	s.subs[ch] = detail
	history := s.history.values()
	s.mu.Unlock()
	if detail == nil {
		history = slices.DeleteFunc(history, func(v Vitals) bool { return v.Skipped != 0 })
	}
	s.PrimeProcesses()
	var once sync.Once
	return history, ch, func() {
		once.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			delete(s.subs, ch)
			close(ch)
			if len(s.subs) == 0 && s.stop != nil {
				s.stop()
				s.stop = nil
				s.gen++
			}
		})
	}
}

// Points returns what the samples of the last hour (PointSpan) held for charts, oldest first, whatever each of them left out. Time nobody was sampling is missing from them, so a chart must place points by At. The slice is the caller's.
func (s *Sampler) Points() []Point {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.points = trimPoints(s.points, time.Now().Round(0))
	return slices.Clone(s.points)
}

// start begins a sampling run; s.mu is held.
func (s *Sampler) start() {
	if last, ok := s.history.last(); ok && time.Since(last.At) > time.Duration(s.cfg.History)*s.cfg.Interval {
		// Every kept sample is older than the window the page draws; it would only draw a stale line.
		s.history.reset()
	}
	s.gen++
	ctx, cancel := context.WithCancel(context.Background())
	s.stop = cancel
	s.runs.Add(1)
	go s.run(ctx, s.gen)
}

// demand is what the subscribers need at this moment.
func (s *Sampler) demand() Detail {
	s.mu.Lock()
	defer s.mu.Unlock()
	level := Indicators
	for _, get := range s.subs {
		if get == nil {
			return Full
		}
		level |= get()
	}
	return level
}

// read takes the reading the subscribers need at this moment.
func (s *Sampler) read(ctx context.Context, gen uint64) Readings {
	r := s.src.Read(ctx, s.demand())
	if r.Processes != nil && ctx.Err() == nil {
		s.mu.Lock()
		if gen == s.gen {
			s.processAt, s.processes = r.At, r.Processes
		}
		s.mu.Unlock()
	}
	return r
}

// Alerts reuses complete process readings at their original timestamp, and without a recent one lists the processes again: on macOS with the sampler's own source, which takes a fraction of the calls fallback does, elsewhere with fallback. The alert monitor keeps its own schedule even with every window closed.
func (s *Sampler) Alerts(fallback health.ProcessSource) health.ProcessSource {
	return &alertSource{sampler: s, fallback: fallback}
}

type alertSource struct {
	sampler  *Sampler
	fallback health.ProcessSource
}

func (a *alertSource) Sample(ctx context.Context) (health.Snapshot, error) {
	s := a.sampler
	s.mu.Lock()
	at, procs := s.processAt, s.processes
	s.mu.Unlock()
	if age := time.Since(at); age < 0 || age > s.cfg.Interval+500*time.Millisecond || procs == nil {
		if runtime.GOOS != "darwin" {
			return a.fallback.Sample(ctx)
		}
		var err error
		at = time.Now()
		if procs, err = s.src.Processes(ctx); err != nil {
			return health.Snapshot{}, err
		}
	}
	snap := health.Snapshot{At: at, Processes: make([]health.ProcessSample, 0, len(procs))}
	for _, p := range procs {
		if p.HasCPU && p.Created > 0 && p.Name != "" {
			snap.Processes = append(snap.Processes, health.ProcessSample{PID: p.PID, Name: p.Name, CPUTime: p.CPU, CreateTime: time.UnixMilli(p.Created)})
		}
	}
	return snap, ctx.Err()
}

// PrimeProcesses wakes the sampler after a change of visible metrics. Only the sampler may read the baseline, and only while a consumer needs rates.
func (s *Sampler) PrimeProcesses() {
	select {
	case s.prime <- struct{}{}:
	default:
	}
}

// seedProcesses reads the baseline of the process rates between ticks, without publishing an extra chart point or changing the interval of the machine-wide counters.
func (s *Sampler) seedProcesses(ctx context.Context, prev *Readings) {
	if prev.Skipped&WithProcesses == 0 || s.demand()&WithProcesses == 0 {
		return
	}
	at := time.Now()
	if procs, err := s.src.Processes(ctx); err == nil {
		prev.Processes = procs
		prev.processTime = at
		prev.Skipped &^= WithProcesses
	}
}

// run reads a baseline, then a sample Interval/2 later and every Interval after that, until ctx is done.
func (s *Sampler) run(ctx context.Context, gen uint64) {
	defer s.runs.Done()
	prev := s.read(ctx, gen)
	// A run stopped during a reading failed at whatever it had not read yet, which says nothing about the machine.
	if ctx.Err() != nil {
		return
	}
	s.noteErrors(prev.Skipped, prev.Errors, false)
	// Begun with the baseline, the reading has normally answered by the first sample.
	battery := s.startBattery(ctx, prev.At)
	wait := s.cfg.Interval / 2
	timer, next := time.NewTimer(wait), time.Now().Add(wait)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.prime:
			missing := prev.Skipped&s.demand() != 0
			s.seedProcesses(ctx, &prev)
			// Someone just opened a page or a panel that shows what the last samples left out, so the next one comes as soon as it can hold a rate.
			if soon := s.cfg.Interval / 4; missing && time.Until(next) > soon {
				timer.Reset(soon)
				next = time.Now().Add(soon)
			}
			continue
		case <-timer.C:
		}
		// Reset before reading, so the cadence does not drift by the time a reading takes.
		timer.Reset(s.cfg.Interval)
		next = time.Now().Add(s.cfg.Interval)
		cur := s.read(ctx, gen)
		if ctx.Err() != nil {
			return
		}
		v := derive(&prev, cur, s.cfg.TopN)
		errs := cur.Errors
		answered := false
		select {
		case b := <-battery:
			battery, answered = nil, true
			s.keepBattery(ctx, b)
			if b.err != nil {
				errs = withError(errs, MetricBattery, b.err)
			}
		default:
		}
		if ctx.Err() != nil {
			return
		}
		if battery == nil {
			battery = s.startBattery(ctx, cur.At)
		}
		s.mu.Lock()
		v.Battery, v.BatteryPending = withSensorHeat(s.battery, v.Sensors), s.batteryAt.IsZero()
		s.mu.Unlock()
		s.noteErrors(cur.Skipped, errs, answered)
		prev = cur
		s.publish(gen, v)
	}
}

// withSensorHeat takes the battery's temperature from its own sensor when the battery did not report one. The reading is shared by several samples, so it changes a copy.
func withSensorHeat(b *BatteryStats, sensors []Sensor) *BatteryStats {
	if b == nil || !b.Present || b.Celsius != nil {
		return b
	}
	for _, s := range sensors {
		if s.Name == "gas gauge battery" {
			out := *b
			out.Celsius = &s.Celsius
			return &out
		}
	}
	return b
}

// batteryReading is the answer to a reading of the battery that began at at.
type batteryReading struct {
	at    time.Time
	stats BatteryStats
	err   error
}

// startBattery begins to read the battery when the last reading is BatteryEvery old at now, and returns nil when it is not. The reading runs beside the samples because the tool it takes can need seconds to answer.
func (s *Sampler) startBattery(ctx context.Context, now time.Time) <-chan batteryReading {
	s.mu.Lock()
	at := s.batteryAt
	s.mu.Unlock()
	if age := now.Sub(at); !at.IsZero() && age >= 0 && age < s.cfg.BatteryEvery {
		return nil
	}
	answer := make(chan batteryReading, 1)
	s.runs.Go(func() {
		stats, err := s.src.Battery(ctx)
		answer <- batteryReading{now, stats, err}
	})
	return answer
}

// keepBattery keeps b for the samples to come.
func (s *Sampler) keepBattery(ctx context.Context, b batteryReading) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Runs are stopped under s.mu. One stopped during the read must not leave its failure behind: the next run would show no battery until BatteryEvery has passed.
	if ctx.Err() != nil {
		return
	}
	s.battery, s.batteryAt = nil, b.at
	if b.err == nil {
		s.battery = &b.stats
	}
}

func withError(errs map[string]error, metric string, err error) map[string]error {
	out := make(map[string]error, len(errs)+1)
	maps.Copy(out, errs)
	out[metric] = err
	return out
}

// noteErrors logs each metric that starts failing, or fails differently, and forgets the ones that recovered. What was not asked for (the skipped details, the battery until its next reading answers) has not recovered.
func (s *Sampler) noteErrors(skip Detail, errs map[string]error, battery bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for metric := range s.failing {
		skipped := metric == MetricBattery && !battery || metric == MetricProcesses && skip&WithProcesses != 0 || metric == MetricGPU && skip&WithGPU != 0
		if errs[metric] == nil && !skipped {
			delete(s.failing, metric)
		}
	}
	for metric, err := range errs {
		if err == nil {
			continue
		}
		if text := err.Error(); s.failing[metric] != text {
			s.failing[metric] = text
			s.log.Warn("cannot read metric", "metric", metric, "err", err)
		}
	}
}

// publish keeps v and sends it to every subscriber, if run gen is still the current one.
func (s *Sampler) publish(gen uint64, v Vitals) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.gen {
		return
	}
	s.history.push(v)
	s.points = addPoint(s.points, PointOf(v))
	for ch, detail := range s.subs {
		// A page that joined while this sample was being read did not have its say in it.
		if detail == nil && v.Skipped != 0 {
			continue
		}
		offer(ch, v)
	}
}

// offer sends v, dropping the oldest buffered sample when ch is full. Only publish sends, under s.mu, so the send after dropping cannot block.
func offer(ch chan Vitals, v Vitals) {
	select {
	case ch <- v:
		return
	default:
	}
	select {
	case <-ch:
	default:
	}
	ch <- v
}

// Info returns the static facts, read on the first call that is not cancelled and cached after it.
func (s *Sampler) Info(ctx context.Context) SystemInfo {
	s.infoMu.Lock()
	defer s.infoMu.Unlock()
	if s.info != nil {
		return *s.info
	}
	info := s.src.Info(ctx)
	if ctx.Err() == nil {
		s.info = &info
	}
	return info
}

// Watch forwards history and live samples until cancellation or a send error.
func (sampler *Sampler) Watch(ctx context.Context, send func(Vitals) error) {
	sampler.WatchMetrics(ctx, nil, send)
}

// MetricsWatcher is what a service offers a consumer whose needs change while it watches.
type MetricsWatcher interface {
	WatchMetrics(context.Context, func() Detail, func(Vitals) error)
}

// WatchMetrics accepts a concurrent, non-blocking detail request. Nil requests all metrics.
func (sampler *Sampler) WatchMetrics(ctx context.Context, detail func() Detail, send func(Vitals) error) {
	history, ch, unsubscribe := sampler.subscribe(detail)
	defer unsubscribe()
	for _, v := range history {
		if send(v) != nil {
			return
		}
	}
	forward(ctx, ch, send)
}

// WatchLight forwards live samples with nothing more than Indicators asked for, until cancellation or a send error.
func (sampler *Sampler) WatchLight(ctx context.Context, send func(Vitals) error) {
	_, ch, unsubscribe := sampler.subscribe(func() Detail { return Indicators })
	defer unsubscribe()
	forward(ctx, ch, send)
}

func forward(ctx context.Context, ch <-chan Vitals, send func(Vitals) error) {
	for {
		select {
		case <-ctx.Done():
			return
		case v, ok := <-ch:
			if !ok || send(v) != nil {
				return
			}
		}
	}
}
