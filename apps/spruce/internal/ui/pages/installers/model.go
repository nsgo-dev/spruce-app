package installers

import "spruce/apps/spruce/internal/ui/pages/installers/locales"

// ScanDescription is what the check looks for, in the language of m, as the engine (internal/engine/installers) classifies files on each system.
func ScanDescription(m locales.Messages, windows bool) string {
	if windows {
		return m.ScanWindows()
	}
	return m.ScanMac()
}

// TrashLine says where cleaned installers go: the Trash on macOS, the Recycle Bin on Windows.
func TrashLine(m locales.Messages, windows bool) string {
	if windows {
		return m.TrashLineWindows()
	}
	return m.TrashLineMac()
}

// Notice is the line above the results: where the installers go and which ones are left unchecked.
func Notice(m locales.Messages, windows bool) string {
	if windows {
		return m.NoticeWindows(TrashLine(m, true))
	}
	return m.NoticeMac(TrashLine(m, false))
}
