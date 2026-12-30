package shell

import (
	"cmp"
	"context"
	"io"
	"log/slog"
	"runtime"
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	enginesettings "spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/links"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/settings"
	"spruce/apps/spruce/internal/ui/shell/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// startupNotice is one of the dialogs about what went wrong before this start, shown one after the other.
type startupNotice uint8

const (
	noticeNone startupNotice = iota
	// noticeCorrupt and noticeUnreadable: the settings are the defaults (enginesettings.LoadProblem).
	noticeCorrupt
	noticeUnreadable
	// noticeCrashed: Spruce ended unexpectedly; noticeReport shows the newest report.
	noticeCrashed
	noticeReport
)

// crashReport is a core.CrashReport.
type crashReport interface {
	Open() (io.ReadCloser, error)
	Acknowledge() error
}

// maxReport is how much of a crash report the dialog shows; the panic and the goroutine that caused it come first.
const maxReport = 64 << 10

// startupNotices tells the user, once a window shows, that the settings could not be used and then that Spruce crashed. It lives with the app, so a window opened again does not ask again.
type startupNotices struct {
	app     *core.Scope
	log     *slog.Logger
	stores  *store.Stores
	nav     *nav.Navigator
	files   settings.Files
	open    func(url string)
	crashes func() ([]crashReport, error)

	begun   bool
	showing *core.Signal[startupNotice]
	// reports are the pending crash reports, oldest first; text is the newest one's, "" when it could not be read.
	reports []crashReport
	text    *core.Signal[string]
}

func newStartupNotices(app *core.Scope, d Deps, stores *store.Stores, n *nav.Navigator, log *slog.Logger) *startupNotices {
	s := &startupNotices{app: app, log: log, stores: stores, nav: n, files: d.Settings.Files, open: opener(app, stores.Toasts), crashes: d.crashes,
		showing: core.NewSignal(app, noticeNone), text: core.NewSignal(app, "")}
	if s.crashes == nil {
		s.crashes = func() ([]crashReport, error) {
			pending, err := app.CrashReports()
			reports := make([]crashReport, len(pending))
			for i, r := range pending {
				reports[i] = r
			}
			return reports, err
		}
	}
	return s
}

// begin shows the first notice; the root view calls it as a window shows.
func (s *startupNotices) begin() {
	if s.begun {
		return
	}
	s.begun = true
	switch s.stores.Settings.Problem().Kind {
	case enginesettings.LoadCorrupt:
		s.showing.Set(noticeCorrupt)
	case enginesettings.LoadUnreadable:
		s.showing.Set(noticeUnreadable)
	default:
		s.crashed()
	}
}

// crashed goes on to the crash reports, if there are any.
func (s *startupNotices) crashed() {
	s.showing.Set(noticeNone)
	reports, err := s.crashes()
	if err != nil {
		s.log.Warn("read crash reports", "err", err)
	}
	if len(reports) > 0 {
		s.reports = reports
		s.showing.Set(noticeCrashed)
	}
}

// settled stores the settings in use, so the corrupt file, of which a copy was kept, is not reported at every start.
func (s *startupNotices) settled() {
	s.stores.Settings.Save(core.Untracked(s.app, s.stores.Settings.Value), func(_ enginesettings.AppSettings, err error) {
		if err != nil {
			s.stores.Toasts.ShowLater(store.ErrorToast(err))
		}
	})
	s.crashed()
}

// revealData shows the data folder in Finder or Explorer.
func (s *startupNotices) revealData() {
	if s.files != nil {
		async.Do(s.app, s.app.Context(), func(ctx context.Context) (struct{}, error) {
			return struct{}{}, s.files.Reveal(ctx, s.stores.Settings.About().DataDir)
		}, func(_ struct{}, err error) {
			if err != nil {
				s.stores.Toasts.ShowLater(store.ErrorToast(err))
			}
		})
	}
	s.crashed()
}

// showReport shows the newest report.
func (s *startupNotices) showReport() {
	s.text.Set(readReport(s.reports[len(s.reports)-1]))
	s.showing.Set(noticeReport)
}

// readReport returns what r says, "" when it cannot be read.
func readReport(r crashReport) string {
	f, err := r.Open()
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxReport))
	if err != nil && len(b) == 0 {
		return ""
	}
	return strings.ToValidUTF8(string(b), "")
}

// acknowledge ends the crash notice for good: NSGo removes the reports listed.
func (s *startupNotices) acknowledge() {
	for _, r := range s.reports {
		if err := r.Acknowledge(); err != nil {
			s.log.Warn("remove crash report", "err", err)
		}
	}
	s.reports = nil
	s.showing.Set(noticeNone)
}

// report opens the form for a problem, which carries nothing of the crash report: the user decides what to paste into it, or exports it in 设置 → 关于. The reports stay until then, or until the notice of the next start is ignored.
func (s *startupNotices) report() {
	s.open(links.NewIssue(s.stores.Settings.About().Version, settings.SystemName(runtime.GOOS), runtime.GOARCH))
	s.showing.Set(noticeNone)
}

// dialogs are the notices over the pages, in the language of msgs.
func (s *startupNotices) dialogs(msgs locales.Messages) core.Node {
	on := func(n startupNotice) func() bool { return func() bool { return s.showing.Get() == n } }
	text := func(t string) []core.Node {
		return []core.Node{core.Func(func(cx *core.Scope) core.Node {
			return core.Text{Content: t, Style: core.Style{MaxWidth: core.Pt(380), FontSize: kit.FontSubheading, LineHeightMultiple: 1.6, Color: kit.PaletteOf(cx).TextNavFooter}}
		})}
	}
	back := func() { s.showing.Set(noticeCrashed) }
	return core.Group{
		kit.Dialog{Title: msgs.CorruptTitle(), Open: on(noticeCorrupt), OnClose: s.settled, TestID: "settings-corrupt",
			Children: text(msgs.CorruptText()),
			Actions: []kit.DialogAction{
				{Text: msgs.NoticeOK(), Variant: kit.ButtonGhost, OnPress: s.settled, TestID: "settings-corrupt-ok"},
				{Text: msgs.CorruptExclusions(), Variant: kit.ButtonLight, Initial: true, TestID: "settings-corrupt-exclusions", OnPress: func() {
					s.nav.GoSettings(nav.SettingsCleanup)
					s.settled()
				}},
			}},
		kit.Dialog{Title: msgs.UnreadableTitle(), Open: on(noticeUnreadable), OnClose: s.crashed, TestID: "settings-unreadable",
			Children: text(msgs.UnreadableText()),
			Actions: []kit.DialogAction{
				{Text: msgs.NoticeOK(), Variant: kit.ButtonGhost, OnPress: s.crashed, TestID: "settings-unreadable-ok"},
				{Text: msgs.UnreadableOpen(), Variant: kit.ButtonLight, Initial: true, OnPress: s.revealData, TestID: "settings-unreadable-open"},
			}},
		kit.Dialog{Title: msgs.CrashedTitle(), Open: on(noticeCrashed), OnClose: s.acknowledge, TestID: "crashed",
			Children: text(msgs.CrashedText()),
			Actions: []kit.DialogAction{
				{Text: msgs.CrashedIgnore(), Variant: kit.ButtonGhost, OnPress: s.acknowledge, TestID: "crashed-ignore"},
				{Text: msgs.CrashedView(), Variant: kit.ButtonGhost, OnPress: s.showReport, TestID: "crashed-view"},
				{Text: msgs.CrashedReport(), Variant: kit.ButtonLight, Initial: true, OnPress: s.report, TestID: "crashed-report"},
			}},
		kit.Dialog{Title: msgs.CrashReportTitle(), Open: on(noticeReport), OnClose: back, TestID: "crash-report",
			Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
				p := kit.PaletteOf(cx)
				return core.Scroll{Style: core.Style{FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), AlignSelf: core.AlignStretch, MaxHeight: core.Pt(360),
					Padding: core.All(12), CornerRadius: 8, Background: p.SurfaceList},
					Children: []core.Node{core.Text{ContentFunc: func() string { return cmp.Or(s.text.Get(), msgs.CrashReportUnreadable()) }, Selectable: core.SelectableOn, TestID: "crash-report-text",
						Style: core.Style{FontFamily: core.FontMonospace, FontSize: kit.FontSmall, TextAlign: core.TextAlignLeft, Color: p.TextSecondary}}}}
			})},
			Actions: []kit.DialogAction{{Text: msgs.CrashReportBack(), Variant: kit.ButtonLight, Initial: true, OnPress: back, TestID: "crash-report-back"}}},
	}
}

// opener returns what shows an address in the browser, with a toast when none opened.
func opener(app *core.Scope, toasts *store.Toasts) func(url string) {
	return func(url string) {
		app.OpenURL(url, func(opened bool) {
			if !opened {
				toasts.ShowLater(store.BrowserFailedToast())
			}
		})
	}
}
