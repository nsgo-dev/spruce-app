package settings

import (
	"cmp"
	"context"
	"runtime"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/updater"

	"spruce/apps/spruce/internal/ui/async"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/links"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/store"
	"spruce/apps/spruce/internal/ui/updates"
)

// aboutTab is 设置 → 关于: the version and the project's links, the updates, the folders Spruce keeps its files in and the diagnostics export, privacy and the licences.
func aboutTab(cx *core.Scope, ctx context.Context, st *store.Settings, deps Deps, notify *notifyPermission) []core.Node {
	about := st.About()
	folders := []core.Node{folderReveal(cx, ctx, deps.Files, "数据文件夹", about.DataDir, "data-dir")}
	if deps.LogsDir != "" {
		folders = append(folders, folderReveal(cx, ctx, deps.Files, "日志", deps.LogsDir, "logs-dir"))
	}
	if deps.Diagnostics != nil {
		folders = append(folders, diagnosticsRow(cx, ctx, deps, notify))
	}
	return []core.Node{
		core.View{TestID: "section-about", Style: core.Style{Gap: 22}, Children: []core.Node{
			aboutHero(cx, about.Version, deps),
			updatesGroup(cx),
			group("", "section-data", folders...),
			group("隐私", "section-privacy",
				row{Label: "设置和历史只保存在这台电脑上，不会上传", Description: "检查更新时会访问 GitHub。", TestID: "privacy"}),
			licensesGroup(cx),
		}},
	}
}

// aboutHero is the icon over the name, the version, the links to the website, the release notes and a new problem report, a line saying the browser did not open, and the copyright.
func aboutHero(cx *core.Scope, version string, deps Deps) core.Node {
	var icon core.Node = kit.IconTile{Tone: nav.Settings.Meta().Tone, Size: 72, GlyphSize: 36, Glyph: nav.Settings.Meta().Glyph, Radius: 18}
	if len(deps.Icon) > 0 {
		icon = core.Image{Source: core.ImageSource{Data: deps.Icon}, ElementsHidden: true, Style: core.Style{Width: core.Pt(88), Height: core.Pt(88)}}
	}
	p := kit.PaletteOf(cx)
	failed := core.NewSignal(cx, "")
	link := func(text, url, testID string) core.Node {
		return kit.Link{Text: func() string { return text }, TestID: testID, OnPress: func() { openLink(cx, url, failed) }}
	}
	return core.View{TestID: "version", Style: core.Style{AlignItems: core.AlignCenter, Gap: 6, Padding: core.Edges{Top: 8, Bottom: 6}},
		Children: []core.Node{
			icon,
			core.View{Style: core.Style{Height: core.Pt(6)}},
			core.Text{Content: "Spruce", Role: core.RoleHeader, Style: core.Style{FontFamily: kit.FontFace(kit.Bold), FontSize: kit.FontTitle,
				FontWeight: kit.FaceWeight(kit.Bold), Color: p.Text}},
			kit.Tabular(kit.Text(Version(version), kit.FontBody, kit.Regular, p.TextSecondary)),
			kit.Text("清理磁盘、保养系统的桌面工具。", kit.FontBody, kit.Regular, p.TextMuted),
			core.View{TestID: "about-links", Style: core.Style{Direction: core.Row, Gap: 14}, Children: []core.Node{
				link("官方网站", links.Site, "link-site"),
				link("更新日志", links.Release(version), "link-release-notes"),
				link("报告问题", links.NewIssue(version, SystemName(cmp.Or(deps.GOOS, runtime.GOOS)), runtime.GOARCH), "link-new-issue"),
			}},
			kit.ErrorLine{Text: failed.Get, TestID: "about-links-error"},
			kit.Text("© 2026 Spruce contributors · MIT", kit.FontSmall, kit.Regular, p.TextMuted),
		}}
}

// openLink opens url in the browser, or has failed say it did not open.
func openLink(cx *core.Scope, url string, failed *core.Signal[string]) {
	failed.Set("")
	cx.OpenURL(url, func(opened bool) {
		if !opened {
			failed.Set("无法打开浏览器")
		}
	})
}

// updatesGroup is 更新: 检查更新… and, where this copy finds its updates itself, what the updater knows, 重新启动并更新 once one is ready, and the switches of the automatic checks and downloads, which NSGo keeps. A copy that only opens a new version's page downloads nothing, so it has no switch for that.
func updatesGroup(cx *core.Scope) core.Node {
	managed := core.Untracked(cx, func() updater.Managed { return updater.CapabilityOf(cx).Managed })
	busy := func() bool { return updates.Busy(cx) }
	installFailed := func() bool { return updates.InstallFailed(cx) }
	pageFailed := core.NewSignal(cx, "")
	check := kit.Button{Text: "检查更新…", Variant: kit.ButtonGhost, TestID: "check-updates", Disabled: busy, OnPress: func() {
		pageFailed.Set("")
		updates.Check(cx)
	}}
	if !core.Untracked(cx, func() bool { return updates.Supported(cx) }) {
		return group("更新", "section-updates", row{Label: "新版本", TestID: "updates", Control: []core.Node{check}})
	}

	status := row{Label: "新版本", TestID: "updates",
		DescriptionFunc: func() string {
			return UpdateStatusText(updater.Status(cx), updates.Checking(cx), cx.WallTime())
		},
		Error: func() string {
			if s := pageFailed.Get(); s != "" {
				return s
			}
			if installFailed() {
				return "更新没有安装成功，请到下载页面手动更新"
			}
			return ""
		},
		Control: []core.Node{
			core.Show{When: installFailed, Then: func(*core.Scope) core.Node {
				return kit.Button{Text: "打开下载页面", Variant: kit.ButtonGhost, TestID: "open-release-page",
					OnPress: func() { openLink(cx, updates.ReleasePage(updater.Status(cx).Available.Version), pageFailed) }}
			}},
			core.Show{When: func() bool { return updater.Status(cx).Phase == updater.PhaseReady }, Then: func(*core.Scope) core.Node {
				return kit.Button{Text: "重新启动并更新", Variant: kit.ButtonAccent, TestID: "install-update", Disabled: busy, OnPress: func() {
					pageFailed.Set("")
					updates.Install(cx)
				}}
			}},
			check,
		}}

	checksOff := func() bool { return !updater.Status(cx).AutomaticChecks }
	rows := []core.Node{status,
		row{Label: "自动检查更新", Description: "每天向 GitHub 查询一次新版本，不会上传任何数据。", TestID: "auto-check",
			Control: []core.Node{kit.Switch{Label: "自动检查更新", TestID: "auto-check-switch",
				Checked:  func() bool { return updater.Status(cx).AutomaticChecks },
				OnChange: func(on bool) { updater.SetAutomaticChecks(cx, on) }}}},
	}
	if managed == updater.ManagedSelf {
		rows = append(rows, row{Label: "自动下载并在退出时安装", TestID: "auto-download", Disabled: checksOff,
			Control: []core.Node{kit.Switch{Label: "自动下载并在退出时安装", TestID: "auto-download-switch", Disabled: checksOff,
				Checked:  func() bool { return updater.Status(cx).AutomaticDownloads },
				OnChange: func(on bool) { updater.SetAutomaticDownloads(cx, on) }}}})
	}
	return group("更新", "section-updates", rows...)
}

// folderReveal is the row of a folder with its path and the button that shows it in the file manager.
func folderReveal(cx *core.Scope, ctx context.Context, files Files, label, path, testID string) core.Node {
	failed := core.NewSignal(cx, "")
	reveal := func() {
		failed.Set("")
		async.Do(cx, ctx, func(ctx context.Context) (struct{}, error) { return struct{}{}, files.Reveal(ctx, path) },
			func(_ struct{}, err error) {
				if err != nil {
					failed.Set(err.Error())
				}
			})
	}
	return row{Label: label, Description: path, Error: failed.Get, TestID: testID,
		Control: []core.Node{kit.Button{Text: "在" + format.FileManagerName() + "中显示", Variant: kit.ButtonGhost, TestID: "reveal-" + testID,
			Disabled: func() bool { return path == "" }, OnPress: reveal}}}
}

// licensesGroup is 开源许可: each library with its licence, and the full texts nsgo build collects, which a development build does not carry.
func licensesGroup(cx *core.Scope) core.Node {
	p := kit.PaletteOf(cx)
	rows := make([]core.Node, len(Licenses), len(Licenses)+1)
	for i, l := range Licenses {
		rows[i] = core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 12,
			MinHeight: core.Pt(40), Padding: core.Symmetric(8, 18)},
			Children: []core.Node{
				kit.Text(l.Name, kit.FontBody, kit.Regular, p.Text),
				kit.Text(l.License, kit.FontSmall, kit.Regular, p.TextMuted),
			}}
	}
	notices := core.ThirdPartyNotices()
	if notices == "" {
		return group("开源许可", "license-list", rows...)
	}
	open, button := core.NewSignal(cx, false), new(core.Ref)
	closeNotices := func() { open.Set(false) }
	rows = append(rows, core.View{Style: core.Style{Direction: core.Row, Padding: rowPadding}, Children: []core.Node{
		kit.Button{Text: "查看许可全文", Variant: kit.ButtonGhost, Ref: button, TestID: "show-notices", OnPress: func() { open.Set(true) }}}})
	return core.Group{
		group("开源许可", "license-list", rows...),
		kit.Dialog{Open: open.Get, Title: "开源许可", TestID: "notices-dialog", ReturnFocus: button, OnClose: closeNotices,
			Children: []core.Node{noticesText(p, notices)},
			Actions:  []kit.DialogAction{{Text: "关闭", Variant: kit.ButtonLight, Initial: true, TestID: "notices-close", OnPress: closeNotices}}},
	}
}

// noticesText is the licences' full texts, a paragraph per row, so only those in sight are laid out: there are thousands of lines.
func noticesText(p kit.Palette, notices string) core.Node {
	paragraphs := strings.Split(strings.TrimSpace(strings.ReplaceAll(notices, "\r\n", "\n")), "\n\n")
	return core.List{TestID: "notices-text", Count: func() int { return len(paragraphs) }, EstimatedSize: 60,
		Style: core.Style{Width: core.Pt(400), Height: core.Pt(420), FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)},
		Row: func(_ *core.Scope, r core.ListRow) core.Node {
			return core.Text{ContentFunc: func() string { return strings.Trim(paragraphs[r.Index()], "\n") },
				Style: core.Style{FontFamily: kit.FontSans, FontSize: kit.FontSmall, LineHeightMultiple: 1.4, Color: p.TextSecondary,
					TextAlign: core.TextAlignLeft, Padding: core.Edges{Bottom: 10}}}
		}}
}
