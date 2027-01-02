// Linux runs the monitor without linking the cleanup or elevation services.
package main

import (
	"context"
	"encoding/base64"
	"log"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/updater"

	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/procaction"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/health"
)

func main() {
	runner := execx.OSRunner{}
	sampler, err := sysinfo.New(sysinfo.DefaultConfig(), sysinfo.NewSource(runner), nil)
	if err != nil {
		log.Fatal(err)
	}
	// The monitor has no settings to turn daily update checks off in.
	if err := updater.Configure(updater.Config{Schedule: &updater.Schedule{}}); err != nil {
		log.Fatal(err)
	}
	nsgo.Run(func(app *core.Scope) {
		n := nav.NewNavigator(app, nav.Health)
		nav.Key.Provide(app, n)
		health.Provide(app, health.Deps{Sysinfo: sampler, Runner: runner, Quit: procaction.Quit, Icon: linuxIcon})
		nsgo.SetMainView(app, func(cx *core.Scope) core.Node {
			health.WatchSidebar(cx)
			return core.Dynamic(func(cx *core.Scope) core.Node {
				_ = cx.Dark()
				blocked := core.NewSignal(cx, false)
				kit.BlockerKey.Provide(cx, linuxBlock{blocked})
				return kit.PageBackground{Children: []core.Node{
					kit.Navigation{Nav: n, Blocked: blocked.Get, MonitorOnly: true},
					core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Overflow: core.Hidden}, Children: []core.Node{
						core.Dynamic(func(*core.Scope) core.Node { return core.Func(health.Pages[n.Current()]) }),
					}},
				}}
			})
		})
	}, nsgo.WindowSize(1280, 820), nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 960, MinHeight: 680}), nsgo.Fonts("fonts/Inter-Regular.ttf", "fonts/Inter-Medium.ttf", "fonts/Inter-SemiBold.ttf", "fonts/Inter-Bold.ttf"))
}

type linuxBlock struct{ active *core.Signal[bool] }

func (b linuxBlock) Hold(cx *core.Scope) {
	b.active.Set(true)
	cx.Cleanup(func() { b.active.Set(false) })
}

func linuxIcon(_ context.Context, exe string) string {
	name := filepath.Base(exe)
	for _, path := range []string{"/usr/share/icons/hicolor/48x48/apps/", "/usr/share/pixmaps/"} {
		file := path + name + ".png"
		if fi, err := os.Stat(file); err == nil && fi.Mode().IsRegular() && fi.Size() < 1<<20 {
			if data, err := os.ReadFile(file); err == nil {
				return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
			}
		}
	}
	return ""
}
