package health

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/nav"
)

// Service is the dashboard's sampler: *app.Sysinfo.
type Service interface {
	Info(ctx context.Context) sysinfo.SystemInfo
	Watch(ctx context.Context, send func(sysinfo.Vitals) error)
}

// Deps are what the page reads, provided by the shell with DepsKey.
type Deps struct {
	Sysinfo Service
	Runner  execx.Runner
	Quit    func(context.Context, sysinfo.ProcessUsage, bool) error
	Icon    func(context.Context, string) string
	// Reveal shows a file in Finder or Explorer; nil where the app has no way to.
	Reveal func(ctx context.Context, path string) error
	// Volumes lists what is mounted; nil for sysinfo.Volumes.
	Volumes func(context.Context) []sysinfo.Volume
}

// DepsKey provides the page's Deps.
var DepsKey = core.NewKey[Deps]("spruce.health", Deps{})

var Pages = map[nav.Route]func(*core.Scope) core.Node{
	nav.Health:      Page,
	nav.Processes:   ProcessesPage,
	nav.Connections: ConnectionsPage,
	nav.CPU:         CPUPage,
	nav.Memory:      MemoryPage,
	nav.GPU:         GPUPage,
	nav.Disk:        DiskPage,
	nav.Network:     NetworkPage,
	nav.Energy:      EnergyPage,
	nav.About:       AboutPage,
}
