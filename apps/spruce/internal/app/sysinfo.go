package app

import (
	"context"

	"spruce/apps/spruce/internal/engine/sysinfo"
)

// Sysinfo is the controller behind the 健康监测 dashboard. The CPU alert on the same page comes from Health.
type Sysinfo struct {
	sampler *sysinfo.Sampler
}

// NewSysinfo returns the service over sampler.
func NewSysinfo(sampler *sysinfo.Sampler) *Sysinfo {
	return &Sysinfo{sampler: sampler}
}

// Info returns what does not change while the app runs: the OS, the model, the CPU and its cores, and the boot time. Fields that could not be read are empty.
func (s *Sysinfo) Info(ctx context.Context) sysinfo.SystemInfo {
	return s.sampler.Info(ctx)
}

// Watch sends the machine's vitals through send: first the samples kept from the last two minutes (oldest first), then a new one every two seconds, until ctx is done or send returns an error. Sampling runs only while at least one page watches. send runs on Watch's goroutine.
func (s *Sysinfo) Watch(ctx context.Context, send func(sysinfo.Vitals) error) {
	watch(ctx, s.sampler, send)
}

// WatchLight sends the vitals a glance needs, without details (see sysinfo.Vitals.Skipped), a new one every two seconds, until ctx is done or send returns an error. It is cheap enough for figures that show on every page; while a page uses Watch, it gets the same full samples. send runs on WatchLight's goroutine.
func (s *Sysinfo) WatchLight(ctx context.Context, send func(sysinfo.Vitals) error) {
	s.sampler.WatchLight(ctx, send)
}

// Points returns the figures of the last hour's samples for charts, oldest first; sysinfo.AppendPoint with sysinfo.PointOf continues them.
func (s *Sysinfo) Points() []sysinfo.Point {
	return s.sampler.Points()
}

// watch sends the history and then every new sample through send until ctx is done or send fails.
func watch(ctx context.Context, sampler *sysinfo.Sampler, send func(sysinfo.Vitals) error) {
	sampler.Watch(ctx, send)
}

// WatchMetrics is Watch for a consumer that needs only some details; detail is asked at every sample and must not block.
func (s *Sysinfo) WatchMetrics(ctx context.Context, detail func() sysinfo.Detail, send func(sysinfo.Vitals) error) {
	s.sampler.WatchMetrics(ctx, detail, send)
}

// PrimeProcesses tells the sampler that a WatchMetrics consumer now needs processes, so their rates are ready with the next sample.
func (s *Sysinfo) PrimeProcesses() { s.sampler.PrimeProcesses() }
