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
)

// Diagnostics makes the diagnostics export: *app.Diagnostics.
type Diagnostics interface {
	Bundle(ctx context.Context, crashes []app.DiagnosticsCrash, notifications string) ([]byte, error)
}

// diagnosticsText says what the export holds before it is made.
const diagnosticsText = "会保存 Spruce 的版本、系统信息、设置、最近的日志和崩溃报告。其中可能包含文件路径和应用名称。文件只保存到你选择的位置，不会上传。"

// diagnosticsRow is the row 诊断信息: 导出… asks first, saves the export where the user chooses and then offers to show it.
func diagnosticsRow(cx *core.Scope, ctx context.Context, deps Deps, notify *notifyPermission) core.Node {
	asking, busy := core.NewSignal(cx, false), core.NewSignal(cx, false)
	failed, saved := core.NewSignal(cx, ""), core.NewSignal(cx, "")
	button := new(core.Ref)
	fail := func(err error) { failed.Set("没能保存诊断信息：" + err.Error()) }
	export := func() {
		asking.Set(false)
		busy.Set(true)
		failed.Set("")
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
					fail(err)
					return
				}
				name := "Spruce-diagnostics-" + cx.WallTime().Format("2006-01-02") + ".zip"
				cx.SaveFile(core.SaveOptions{Name: name, MIME: "application/zip", Data: b}, func(ok bool, path string, err error) {
					busy.Set(false)
					if err != nil {
						fail(err)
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
					failed.Set(err.Error())
				}
			})
	}
	return core.Group{
		row{Label: "诊断信息", TestID: "diagnostics", Error: failed.Get,
			DescriptionFunc: func() string {
				if p := saved.Get(); p != "" {
					return "已保存到 " + p
				}
				return "报告问题时可以附上。"
			},
			Control: []core.Node{
				core.Show{When: func() bool { return saved.Get() != "" }, Then: func(*core.Scope) core.Node {
					return kit.Button{Text: "在" + format.FileManagerName() + "中显示", Variant: kit.ButtonGhost, TestID: "reveal-diagnostics", OnPress: reveal}
				}},
				kit.Button{Text: "导出…", Variant: kit.ButtonGhost, Ref: button, Busy: busy.Get, TestID: "export-diagnostics", OnPress: func() { asking.Set(true) }},
			}},
		kit.ConfirmDialog{Open: asking.Get, Title: "导出诊断信息？", Lines: []string{diagnosticsText}, ConfirmLabel: "导出…", ReturnFocus: button, TestID: "diagnostics-dialog",
			OnConfirm: export, OnCancel: func() { asking.Set(false) }},
	}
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
