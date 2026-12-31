package health

import "github.com/nsgo-dev/nsgo/core"

// Spruce for Linux has no CPU alert, and there is no one system monitor to open.

func cpuAlert() core.Node                                 { return core.Group{} }
func alertNote(*core.Scope) core.Node                     { return core.Group{} }
func systemMonitor(*core.Scope) (open, problem core.Node) { return nil, nil }
