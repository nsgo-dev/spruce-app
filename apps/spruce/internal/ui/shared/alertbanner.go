package shared

import (
	"math"
	"runtime"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/engine/health"
	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/shared/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// AlertTitle is the banner's title in lang, a BCP 47 tag, e.g. "Xcode has used 48% CPU for 12 minutes": the monitor alerts only after its sustain period, so at least 1 minute shows.
func AlertTitle(lang string, a health.Alert) string {
	return locales.In(lang).AlertTitle(a.Name, int(math.Round(a.CPUPercent)), max(1, int(a.Duration/time.Minute)))
}

// AlertSub is the banner's second line for an alert with others more alerts beside it, in lang, a BCP 47 tag, on goos. The alert's CPU percent is the share of one logical CPU, as Activity Monitor shows it; Task Manager shows the share of the whole machine, so on Windows the line says which unit it uses.
func AlertSub(lang string, others int, goos string) string {
	msgs, others := locales.In(lang), max(others, 0)
	if goos == "windows" {
		return msgs.AlertSubUnit(others, msgs.MonitorUnitWindows())
	}
	return msgs.AlertSub(others)
}

// AlertBanner warns about a process that has kept the CPU busy for a long time, and opens 进程 with it selected. Its close button hides that process until the app quits (Alerts.Ignore), so the next alert shows, or none. It is absent while there is no alert; screen readers hear it appear.
type AlertBanner struct{}

// Render implements core.Node.
func (AlertBanner) Render(cx *core.Scope) core.Node {
	alerts := store.Use(cx).Alerts
	lang := func() string { return i18n.Language(cx) }
	msgs := func() locales.Messages { return locales.For(cx) }
	return core.Show{When: func() bool { return len(alerts.List()) > 0 }, Then: func(cx *core.Scope) core.Node {
		p := kit.PaletteOf(cx)
		// The texts update once more as the last alert goes, before the Show takes the banner away (https://github.com/nsgo-dev/nsgo/issues/400: a Show's branch reruns its text functions after When turned false).
		top := func() health.Alert {
			if list := alerts.List(); len(list) > 0 {
				return list[0]
			}
			return health.Alert{}
		}
		return core.View{Role: core.RoleRegion, LabelFunc: func() string { return msgs().AlertRegion() }, LiveRegion: core.LiveRegionPolite, TestID: "alert-banner",
			Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 16, Padding: core.Symmetric(16, 20),
				CornerRadius: kit.RadiusCard, Background: p.SurfaceBanner, BorderWidth: 1, BorderColor: p.BorderBanner},
			Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pt(44), Height: core.Pt(44), CornerRadius: 22, FlexShrink: core.NoShrink, AlignItems: core.AlignCenter,
					JustifyContent: core.JustifyCenter, Background: p.SurfaceBannerIcon},
					Children: []core.Node{kit.Glyph{Name: "alert", Size: 22, Color: p.Warning}}},
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(280), Gap: 2}, Children: []core.Node{
					kit.TextFunc(func() string { return AlertTitle(lang(), top()) }, kit.FontCardTitle, kit.Semibold, p.Text),
					kit.TextFunc(func() string { return AlertSub(lang(), len(alerts.List())-1, runtime.GOOS) }, kit.FontBody, kit.Regular, p.TextSecondary),
				}},
				kit.Button{TextFunc: func() string { return msgs().AlertDetails() }, Variant: kit.ButtonGhost, TestID: "alert-open-monitor", OnPress: func() {
					a := top()
					nav.Use(cx).GoProcess(sysinfo.ProcessUsage{PID: a.PID, Name: a.Name})
				}},
				kit.IconButton{Glyph: "close", Label: msgs().AlertIgnore(), TestID: "alert-ignore", OnPress: func() {
					alerts.Ignore(top().Name)
				}},
			}}
	}}
}
