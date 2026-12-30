package shell

import (
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/app"
	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/shell/locales"
)

// TrayState is what the menu bar icon's menu shows and does, read as the user clicks the icon.
type TrayState struct {
	// Disk is the system volume's space; nil until the controller first reads it.
	Disk *app.DiskState
	// Checking is set while a check runs; Cleaning while a clean runs, 概览's or any other of this process.
	Checking, Cleaning bool
	// HasResult is set once a check has a conclusion; Headline is what it says can be freed.
	HasResult bool
	Headline  int64
	// RulesOn counts the automatic rules turned on.
	RulesOn int

	// NewVersion is a newer version found while the window was out of sight, "" for none; Update offers it.
	NewVersion string

	// Open shows the window as it was; Overview shows it on 概览; Check starts a foreground check; Auto shows 设置 → 自动清理; Quit ends Spruce.
	Open, Overview, Check, Auto, Quit, Update func()
}

// TrayMenu is the menu bar icon's menu for s in lang, a BCP 47 tag: the free space, the conclusion, 打开 Spruce and 立即检查, the automatic rules, and 退出 Spruce, which says what happens to a clean that runs. No item cleans anything: they open the window or start a read-only check.
func TrayMenu(lang string, s TrayState) []desktop.MenuItem {
	msgs := locales.In(lang)
	sep := desktop.MenuItem{Separator: true}
	var items []desktop.MenuItem
	if d := s.Disk; d != nil {
		label := msgs.TrayDisk(format.Bytes(d.Free), format.Bytes(d.Total))
		if d.Low {
			label = msgs.TrayDiskLow(format.Bytes(d.Free))
		}
		items = append(items, desktop.MenuItem{Label: label, Disabled: true})
	}
	switch {
	case s.HasResult && s.Headline > 0:
		items = append(items, desktop.MenuItem{Label: msgs.TrayHeadline(format.Bytes(s.Headline)), OnSelect: s.Overview})
	case s.Checking:
		items = append(items, desktop.MenuItem{Label: msgs.TrayChecking(), Disabled: true})
	case s.HasResult:
		items = append(items, desktop.MenuItem{Label: msgs.TrayNothing(), Disabled: true})
	default:
		items = append(items, desktop.MenuItem{Label: msgs.TrayResult(), OnSelect: s.Overview})
	}
	auto := msgs.TrayAutoOff()
	if s.RulesOn > 0 {
		auto = msgs.TrayAutoOn(s.RulesOn)
	}
	quit := msgs.MenuQuit()
	if s.Cleaning {
		quit = msgs.TrayQuitCleaning()
	}
	if s.NewVersion != "" {
		items = append(items, desktop.MenuItem{Label: msgs.TrayUpdate(s.NewVersion), OnSelect: s.Update})
	}
	return append(items, sep,
		desktop.MenuItem{Label: msgs.TrayOpen(), OnSelect: s.Open},
		desktop.MenuItem{Label: msgs.CheckNow(), Disabled: s.Checking || s.Cleaning, OnSelect: s.Check},
		sep,
		desktop.MenuItem{Label: auto, OnSelect: s.Auto},
		sep,
		desktop.MenuItem{Label: quit, OnSelect: s.Quit},
	)
}

// trayTooltip is what shows, in lang, as the pointer rests on the icon: that a check runs (checking), else the free space, or that it is low.
func trayTooltip(lang string, d *app.DiskState, checking bool) string {
	msgs := locales.In(lang)
	switch {
	case checking:
		return msgs.TrayTipChecking()
	case d == nil:
		return "Spruce"
	case d.Low:
		return msgs.TrayTipLow(format.Bytes(d.Free))
	}
	return msgs.TrayTip(format.Bytes(d.Free))
}

// trayAppPresentation returns the icon key, icon bytes and status bar title for the Spruce menu bar icon according to style and disk state, the title in lang.
func trayAppPresentation(lang, style string, d *app.DiskState, icon, alertIcon []byte) (iconKey string, img []byte, title string) {
	pickIcon := func() (string, []byte) {
		if d != nil && d.Low && len(alertIcon) > 0 {
			return "alert", alertIcon
		}
		return "normal", icon
	}
	switch style {
	case enginesettings.TrayAppIconSpace:
		k, b := pickIcon()
		if d != nil {
			title = " " + format.Bytes(d.Free)
		}
		return k, b, title
	case enginesettings.TrayAppSpace:
		if d == nil {
			return "none", nil, "Spruce"
		}
		if d.Low {
			return "none", nil, locales.In(lang).TrayTitleLow(format.Bytes(d.Free))
		}
		return "none", nil, locales.In(lang).TrayTitle(format.Bytes(d.Free))
	default:
		k, b := pickIcon()
		return k, b, ""
	}
}
