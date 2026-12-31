package installers

import "spruce/apps/spruce/internal/ui/pages/installers/locales"

// ScanDescription is what the check looks for, in the language of m, as the engine (internal/engine/installers) classifies files on each system.
func ScanDescription(m locales.Messages, windows bool) string {
	if windows {
		return m.ScanWindows()
	}
	return m.ScanMac()
}
