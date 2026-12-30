package shell

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/updater"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/ui/pages/uninstall"
	"spruce/apps/spruce/internal/ui/store"
)

// taskProgress shows on the Dock icon or the taskbar button how far what the user started has gone: a clean, an uninstall or a check. Scheduled checks and the automatic rules show nothing. An update's download shows through the same call of NSGo's, so nothing is said until it ends.
func taskProgress(cx *core.Scope, o *store.Overview) {
	cx.Effect(func() {
		if phase := updater.Status(cx).Phase; phase == updater.PhaseDownloading || phase == updater.PhaseInstalling {
			return
		}
		cx.SetTaskProgress(progressOf(cx, o))
	})
}

func progressOf(cx *core.Scope, o *store.Overview) core.TaskProgress {
	if _, on := o.Running(); on {
		return itemsDone(o.CleanProgress())
	}
	if p, on := uninstall.Removing(cx); on {
		return itemsDone(p)
	}
	if st := o.State(); st.Phase == app.OverviewChecking && st.Foreground {
		return core.TaskProgress{State: core.TaskProgressIndeterminate}
	}
	return core.TaskProgress{}
}

// itemsDone is p as a fraction. A single item, or a total not known yet, has none.
func itemsDone(p cleanup.Progress) core.TaskProgress {
	if p.Total <= 1 {
		return core.TaskProgress{State: core.TaskProgressIndeterminate}
	}
	return core.TaskProgress{State: core.TaskProgressNormal, Value: float64(p.Done) / float64(p.Total)}
}
