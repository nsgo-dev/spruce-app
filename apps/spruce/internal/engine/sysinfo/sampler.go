package sysinfo

import (
	"context"
	"errors"
	"log/slog"
	"maps"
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

// Detail controls the most expensive parts of a reading. Requests are
// combined on every tick so opening a panel never resets the rate baseline.
type Detail uint32

const (
	Indicators    Detail = 0
	WithGPU       Detail = 1
	WithProcesses Detail = 2
	Full                 = WithGPU | WithProcesses
)

// Sampler samples the machine while anyone subscribes.
type Sampler struct {
	cfg Config
	src Source
	log *slog.Logger

	mu      sync.Mutex
	history *ring[Vitals]
	subs    map[chan Vitals]func() Detail
	prime   chan struct{}
	// gen counts sampling runs; a run publishes only while it is the current one, so a run that is still finishing a read after it was stopped never adds to the history of the next.
	gen  uint64
	stop context.CancelFunc
	// The battery reading samples reuse until it is BatteryEvery old.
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

// Subscribe starts sampling if nobody else listens and returns the samples kept from earlier (oldest first), a channel that receives every later sample, and a function that unsubscribes and closes the channel. Sampling stops when the last subscriber leaves; the history stays for the next one unless it is older than History intervals by then. A subscriber more than a few samples behind loses the oldest ones.
func (s *Sampler) Subscribe() (history []Vitals, samples <-chan Vitals, unsubscribe func()) {
	return s.subscribe(nil)
}

func (s *Sampler) subscribe(detail func() Detail) ([]Vitals, <-chan Vitals, func()) {
	ch := make(chan Vitals, subscriberBuffer)
	s.mu.Lock()
	if s.stop == nil {
		s.start()
	}
	s.subs[ch] = detail
	history := s.history.values()
	s.mu.Unlock()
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

func (s *Sampler) read(ctx context.Context, gen uint64) Readings {
	var r Readings
	if src, ok := s.src.(interface {
		read(context.Context, Detail) Readings
	}); ok {
		r = src.read(ctx, s.demand())
	} else {
		r = s.src.Read(ctx)
	}
	if r.Processes != nil && ctx.Err() == nil {
		s.mu.Lock()
		if gen == s.gen {
			s.processAt, s.processes = r.At, r.Processes
		}
		s.mu.Unlock()
	}
	return r
}

// Alerts reuses complete process readings at their original timestamp.
// The alert monitor keeps its own schedule even with every window closed.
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
		return a.fallback.Sample(ctx)
	}
	snap := health.Snapshot{At: at, Processes: make([]health.ProcessSample, 0, len(procs))}
	for _, p := range procs {
		if p.HasCPU && p.Created > 0 && p.Name != "" {
			snap.Processes = append(snap.Processes, health.ProcessSample{PID: p.PID, Name: p.Name, CPUTime: p.CPU, CreateTime: time.UnixMilli(p.Created)})
		}
	}
	return snap, ctx.Err()
}

// PrimeProcesses wakes the sampler after a change of visible metrics. Only
// the sampler may read the baseline, and only while a consumer needs rates.
func (s *Sampler) PrimeProcesses() {
	select {
	case s.prime <- struct{}{}:
	default:
	}
}

// Seed process deltas between ticks without publishing an extra chart point
// or changing the interval of the machine-wide counters.
func (s *Sampler) seedProcesses(ctx context.Context, prev *Readings) {
	if prev.skipped&WithProcesses == 0 || s.demand()&WithProcesses == 0 {
		return
	}
	src, ok := s.src.(interface {
		processes(context.Context) ([]ProcessSample, error)
	})
	if !ok {
		return
	}
	at := time.Now()
	if procs, err := src.processes(ctx); err == nil {
		prev.Processes = procs
		prev.processTime = at
		prev.skipped &^= WithProcesses
	}
}

// run reads a baseline, then a sample Interval/2 later and every Interval after that, until ctx is done.
func (s *Sampler) run(ctx context.Context, gen uint64) {
	defer s.runs.Done()
	prev := s.read(ctx, gen)
	s.noteErrors(prev.Errors)
	timer := time.NewTimer(s.cfg.Interval / 2)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.prime:
			s.seedProcesses(ctx, &prev)
			continue
		case <-timer.C:
		}
		// Reset before reading, so the cadence does not drift by the time a reading takes.
		timer.Reset(s.cfg.Interval)
		cur := s.read(ctx, gen)
		if ctx.Err() != nil {
			return
		}
		v := derive(&prev, cur, s.cfg.TopN)
		errs := cur.Errors
		v.Battery, errs = s.readBattery(ctx, cur.At, errs)
		s.noteErrors(errs)
		prev = cur
		s.publish(gen, v)
	}
}

// readBattery returns the battery reading for a sample taken at now, reading it again when the cached one is BatteryEvery old; a failure is added to errs.
func (s *Sampler) readBattery(ctx context.Context, now time.Time, errs map[string]error) (*BatteryStats, map[string]error) {
	s.mu.Lock()
	cached, at := s.battery, s.batteryAt
	s.mu.Unlock()
	if !at.IsZero() && now.Sub(at) < s.cfg.BatteryEvery && now.Sub(at) >= 0 {
		if cached == nil {
			// Still failing as of the last read: keep it logged as failing.
			errs = withError(errs, MetricBattery, errBatteryStale)
		}
		return cached, errs
	}
	b, err := s.src.Battery(ctx)
	var out *BatteryStats
	if err != nil {
		errs = withError(errs, MetricBattery, err)
	} else {
		out = &b
	}
	s.mu.Lock()
	s.battery, s.batteryAt = out, now
	s.mu.Unlock()
	return out, errs
}

// errBatteryStale stands in for the last battery error between reads, so noteErrors neither forgets nor re-logs it.
var errBatteryStale = errors.New("sysinfo: battery failed at its last read")

func withError(errs map[string]error, metric string, err error) map[string]error {
	out := make(map[string]error, len(errs)+1)
	maps.Copy(out, errs)
	out[metric] = err
	return out
}

// noteErrors logs each metric that starts failing, or fails differently, and forgets the ones that recovered.
func (s *Sampler) noteErrors(errs map[string]error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for metric := range s.failing {
		if errs[metric] == nil {
			delete(s.failing, metric)
		}
	}
	for metric, err := range errs {
		if err == nil || errors.Is(err, errBatteryStale) {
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
	for ch := range s.subs {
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
