// Package systemjunk is the 系统垃圾 drill-down view of 概览: the system-junk categories of 概览's latest check, to look through and clean in part. It never scans; its list, its clean and its toast are the shared drill-down view's (cleanflow.DrillPage) over store.Overview.
package systemjunk

import (
	"runtime"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/cleanflow"
	flow "spruce/apps/spruce/internal/ui/cleanflow/locales"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/overview"
	"spruce/apps/spruce/internal/ui/pages/systemjunk/locales"
)

// ScanDescription is what the check looks at, in the language of m, as the engine (internal/engine/systemjunk) lists its categories on each system.
func ScanDescription(m locales.Messages, windows bool) string {
	if windows {
		return m.ScanWindows()
	}
	return m.ScanMac()
}

// Page is the 系统垃圾 view. Its header says what it is for; what the check looks at (ScanDescription) shows only when it found nothing, where it tells how far the check looked.
func Page(cx *core.Scope) core.Node {
	deps := DepsKey.Use(cx)
	return cleanflow.DrillPage{
		Route:            nav.SystemJunk,
		Toast:            overview.CleanToast,
		ListLabel:        locales.ListLabel,
		SizeLabel:        flow.SelectedSize,
		EmptyTitle:       locales.EmptyTitle,
		EmptyDescription: func(cx *core.Scope) string { return ScanDescription(locales.For(cx), runtime.GOOS == "windows") },
		Reveal:           revealer(deps.Files),
	}
}
