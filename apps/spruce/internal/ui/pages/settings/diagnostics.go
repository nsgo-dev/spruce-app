package settings

import (
	"context"
	"io"
	"log/slog"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
)

// Diagnostics makes the diagnostics export: *app.Diagnostics.
type Diagnostics interface {
	Bundle(ctx context.Context, crashes []app.DiagnosticsCrash, notifications string) ([]byte, error)
}

// diagnosticsRow is the row 诊断信息: 导出… asks first, saying what the export holds, saves the export where the user chooses and then offers to show it.
func diagnosticsRow(cx *core.Scope, ctx context.Context, deps Deps, notify *notifyPermission) core.Node {
	asking, busy := core.NewSignal(cx, false), core.NewSignal(cx, false)
	// notSaved is why the export was not saved, notShown why the saved one was not shown.
	notSaved, notShown, saved := core.NewSignal[error](cx, nil), core.NewSignal[error](cx, nil), core.NewSignal(cx, "")
	button := new(core.Ref)
	export := func() {
		asking.Set(false)
		busy.Set(true)
		notSaved.Set(nil)
		notShown.Set(nil)
		saved.Set("")
		// A list that cannot be read leaves the reports out; the rest is still worth having.
		pending, _ := cx.CrashReports()
		crashes := make([]app.DiagnosticsCrash, len(pending))
		for i, r := range pending {
			crashes[i] = app.DiagnosticsCrash{Time: r.Time, Open: func() (io.ReadCloser, error) { return r.Open() }}
		}
		permission := permissionName(notify.state.GetUntracked())
		async.Do(cx, ctx, func(ctx context.Context) ([]byte, error) { return deps.Diagnostics.Bundle(ctx, crashes, permission) },
			func(b []byte, err error) {
				if err != nil {
					busy.Set(false)
					notSaved.Set(err)
					return
				}
				name := "Spruce-diagnostics-" + cx.WallTime().Format("2006-01-02") + ".zip"
				cx.SaveFile(core.SaveOptions{Name: name, MIME: "application/zip", Data: b}, func(ok bool, path string, err error) {
					busy.Set(false)
					if err != nil {
						notSaved.Set(err)
					} else if ok {
						saved.Set(path)
						// The user has them now, so the next start does not bring them up again.
						for _, r := range pending {
							if err := r.Acknowledge(); err != nil {
								slog.Warn("remove crash report", "component", "settings", "err", err)
							}
						}
					}
				})
			})
	}
	reveal := func() {
		path := saved.GetUntracked()
		async.Do(cx, ctx, func(ctx context.Context) (struct{}, error) { return struct{}{}, deps.Files.Reveal(ctx, path) },
			func(_ struct{}, err error) {
				if err != nil {
					notShown.Set(err)
				}
			})
	}
	return core.Group{
		row{Label: locales.DiagnosticsLabel, TestID: "diagnostics",
			Error: func() string {
				if err := notSaved.Get(); err != nil {
					return locales.DiagnosticsFailed(cx, errorText(cx, err))
				}
				return errorText(cx, notShown.Get())
			},
			Description: func(cx *core.Scope) string {
				if p := saved.Get(); p != "" {
					return locales.DiagnosticsSaved(cx, p)
				}
				return locales.DiagnosticsDescription(cx)
			},
			Control: []core.Node{
				core.Show{When: func() bool { return saved.Get() != "" }, Then: func(cx *core.Scope) core.Node {
					return kit.Button{TextFunc: text(showInFileManager).in(cx), Variant: kit.ButtonGhost, TestID: "reveal-diagnostics", OnPress: reveal}
				}},
				kit.Button{TextFunc: text(locales.DiagnosticsExport).in(cx), Variant: kit.ButtonGhost, Ref: button, Busy: busy.Get, TestID: "export-diagnostics", OnPress: func() { asking.Set(true) }},
			}},
		inLanguage(func(cx *core.Scope) core.Node {
			return kit.ConfirmDialog{Open: asking.Get, Title: locales.DiagnosticsTitle(cx), Lines: []string{locales.DiagnosticsMessage(cx)}, ConfirmLabel: locales.DiagnosticsExport(cx), ReturnFocus: button, TestID: "diagnostics-dialog",
				OnConfirm: export, OnCancel: func() { asking.Set(false) }}
		}),
	}
}

// showInFileManager is what the buttons say that show a file or a folder in Finder or File Explorer.
func showInFileManager(cx *core.Scope) string {
	return locales.ShowInFileManager(cx, format.For(cx).FileManager())
}

func permissionName(p core.NotificationPermission) string {
	switch p {
	case core.NotificationsGranted:
		return "granted"
	case core.NotificationsDenied:
		return "denied"
	}
	return "notAsked"
}
