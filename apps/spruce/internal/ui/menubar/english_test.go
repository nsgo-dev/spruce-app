package menubar

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit/kittest"
	"spruce/apps/spruce/internal/ui/menubar/locales"
)

func TestPanelsInEnglish(t *testing.T) {
	a := startPanels(t, nsgotest.Locale("en"))
	for _, text := range []string{"Processor", "Active", "Core load", "Efficiency 85% · Performance 55%", "Load (1/5/15 min)", "1 day 2 hr", "Normal pressure",
		"Network throughput", "System disk", "View Health", "Highest temperature"} {
		if !a.Exists("text:" + text) {
			t.Errorf("the panels do not say %q", text)
		}
	}
	kittest.Fits(t, a, "id:panels", 360)
}

// A longer language wraps in the panels, which are as wide as they are.
func TestPanelsFitLongTexts(t *testing.T) {
	kittest.Fits(t, startPanels(t, nsgotest.Locale("en-XA")), "id:panels", 360)
}

func TestIndicatorTextsInEnglish(t *testing.T) {
	msgs := locales.In("en")
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	for ago, want := range map[time.Duration]string{20 * time.Second: "1 min", 3*time.Hour + 25*time.Minute: "3 hr 25 min", 34 * time.Hour: "1 day 10 hr", 58 * time.Hour: "2 days 10 hr"} {
		if got := formatUptime(msgs, now.Add(-ago), now); got != want {
			t.Errorf("up for %v is %q, want %q", ago, got, want)
		}
	}
	for n, want := range map[int]string{1: "1 logical core", 8: "8 logical cores"} {
		if got := msgs.CoreCount(n); got != want {
			t.Errorf("CoreCount(%d) = %q, want %q", n, got, want)
		}
	}
	if got := indicatorTooltip(msgs, KindTemperature); got != "Spruce · Temperature" {
		t.Errorf("tooltip %q", got)
	}
	var titles []string
	for _, kind := range []Kind{KindCPU, KindMemory, KindNetwork, KindTemperature, KindDisk} {
		titles = append(titles, renderTrayPresentation(msgs, kind, enginesettings.TrayStyleText, []sysinfo.Vitals{{CPU: &sysinfo.CPUStats{Percent: 42}, Memory: &sysinfo.MemoryStats{Percent: 62.4}}}).title)
	}
	if want := []string{"CPU 42%", "Memory 62%", "Network —", "Temp —", "Disk —"}; !slices.Equal(titles, want) {
		t.Errorf("titles %q, want %q", titles, want)
	}
	var labels []string
	for _, it := range indicatorMenu(msgs, nil, nil, nil, nil) {
		if !it.Separator {
			labels = append(labels, it.Label)
		}
	}
	if want := []string{"Open Health", "Hide this indicator", "Menu bar settings…", "Quit Spruce"}; !slices.Equal(labels, want) {
		t.Errorf("menu %q, want %q", labels, want)
	}
}

// A panel stays open, hidden, while its indicator is on, so it takes its texts again when the language changes.
func TestPanelsFollowTheLanguage(t *testing.T) {
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Locale: "zh-Hans"}
	a := nsgotest.Start(t, followAppearance(func(cx *core.Scope) core.Node {
		return cpuPanel(cx, newState(cx), nil, nil)
	}), nsgotest.Environment(env), nsgotest.Size(360, 700))
	a.WaitFor("text:处理器", 5*time.Second)
	env.Locale = "en"
	a.SetEnvironment(env)
	a.WaitFor("text:Processor", 5*time.Second)
}
