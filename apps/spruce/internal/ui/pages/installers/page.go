// Package installers is the 安装包 drill-down view of 概览: the installers and disk images 概览's latest check found in the folders set in 设置, to look through and move to the Trash in part. It never scans; its list, its clean and its toast are the shared drill-down view's (cleanflow.DrillPage) over store.Overview.
package installers

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/cleanflow"
	flow "spruce/apps/spruce/internal/ui/cleanflow/locales"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/installers/locales"
	"spruce/apps/spruce/internal/ui/pages/overview"
	"spruce/apps/spruce/internal/ui/store"
)

// Page is the 安装包 view.
func Page(cx *core.Scope) core.Node {
	deps := DepsKey.Use(cx)
	set := store.Use(cx).Settings
	return cleanflow.DrillPage{
		Route:            nav.Installers,
		Toast:            overview.CleanToast,
		ListLabel:        locales.ListLabel,
		SizeLabel:        flow.SelectedSize,
		EmptyTitle:       locales.EmptyTitle,
		EmptyDescription: locales.EmptyDescription,
		// With no folder to search there is nothing to find until one is added.
		Empty: func(cx *core.Scope, d *cleanflow.Drill) core.Node {
			if !set.Loaded() || len(set.Value().Cleanup.InstallerRoots) > 0 {
				return nil
			}
			return cleanflow.NoFolders{Drill: d, Title: locales.NoFolders(cx), TestID: "drill-no-folders", Add: func(s settings.AppSettings, path string) settings.AppSettings {
				s.Cleanup.InstallerRoots = []string{path}
				return s
			}}
		},
		Reveal: revealer(deps.Files),
	}
}
