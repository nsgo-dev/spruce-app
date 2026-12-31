package updates

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/updater"

	"spruce/apps/spruce/internal/ui/kit"
)

// Updating reports whether an update is being downloaded or installed; reading it subscribes.
func Updating(cx *core.Scope) bool {
	phase := updater.Status(cx).Phase
	return phase == updater.PhaseDownloading || phase == updater.PhaseInstalling
}

// Percent is how much of the update has been downloaded, and whether that is known: the installation that follows has no measure. Reading it subscribes.
func Percent(cx *core.Scope) (percent int, known bool) {
	st := updater.Status(cx)
	if st.Phase != updater.PhaseDownloading || st.Total <= 0 {
		return 0, false
	}
	return int(st.Fraction() * 100), true
}

// Meter is the bar of an update being downloaded or installed, called label for assistive technology. It fills with the download and moves without a measure while none is known.
func Meter(cx *core.Scope, label, testID string) core.Node {
	known := func() bool { _, known := Percent(cx); return known }
	return kit.Meter{Label: label, TestID: testID, Height: 4, Active: func() bool { return Updating(cx) && !known() },
		Value: func() float64 {
			if st := updater.Status(cx); st.Phase != updater.PhaseInstalling {
				return st.Fraction()
			}
			return 1
		}}
}
