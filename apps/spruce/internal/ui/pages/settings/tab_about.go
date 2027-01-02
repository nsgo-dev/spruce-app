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
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
	"spruce/apps/spruce/internal/ui/store"
	"spruce/apps/spruce/internal/ui/updates"
)

// aboutTab is 设置 → 关于: the version with its updates, the project's links with the diagnostics a report can hold, the folders Spruce keeps its files in, and what it keeps private with the licences.
func aboutTab(cx *core.Scope, ctx context.Context, st *store.Settings, deps Deps, notify *notifyPermission) []core.Node {
	about := st.About()
	folders := []core.Node{folderReveal(cx, ctx, deps.Files, locales.DataFolder, about.DataDir, "data-dir")}
	if deps.LogsDir != "" {
		folders = append(folders, folderReveal(cx, ctx, deps.Files, locales.LogsFolder, deps.LogsDir, "logs-dir"))
	}
	licences, notices := licensesRow(cx)
	return []core.Node{
		core.View{TestID: "section-about", Style: core.Style{Gap: 22}, Children: []core.Node{
			versionGroup(cx, about.Version, deps),
			linksGroup(cx, ctx, about.Version, deps, notify),
			group(nil, "section-data", folders...),
			group(nil, "section-privacy", row{Label: locales.PrivacyLabel, Description: locales.PrivacyDescription, TestID: "privacy"}, licences),
			core.View{Style: core.Style{AlignItems: core.AlignCenter}, Children: []core.Node{
				kit.Text("© 2026 Spruce contributors · MIT", kit.FontSmall, kit.Regular, kit.PaletteOf(cx).TextMuted)}},
			notices,
		}},
	}
}

// linksGroup is a row per page of the project on the web, the last of them the report the diagnostics under it are for, and a line under the group when the browser did not open.
func linksGroup(cx *core.Scope, ctx context.Context, version string, deps Deps, notify *notifyPermission) core.Node {
	failed := core.NewSignal(cx, false)
	link := func(label text, url, testID string) core.Node {
		return goRow{Label: label, Role: core.RoleLink, Glyph: "external", TestID: testID, OnPress: func() { openLink(cx, url, failed) }}
	}
	rows := []core.Node{
		link(locales.LinkSite, links.Site, "link-site"),
		link(locales.LinkReleaseNotes, links.Release(version), "link-release-notes"),
		link(locales.LinkReport, links.NewIssue(version, SystemName(cmp.Or(deps.GOOS, runtime.GOOS)), runtime.GOARCH), "link-new-issue"),
	}
	if deps.Diagnostics != nil {
		rows = append(rows, diagnosticsRow(cx, ctx, deps, notify))
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		group(nil, "about-links", rows...),
		kit.ErrorLine{Text: browserError(cx, failed), TestID: "about-links-error"},
	}}
}

// goRow is a row that is one press as a whole: it goes to what its label names, or opens it.
type goRow struct {
	Label   text
	Role    core.Role
	Glyph   string
	Ref     *core.Ref
	OnPress func()
	TestID  string
}

// Render implements core.Node.
func (r goRow) Render(cx *core.Scope) core.Node {
	p := kit.PaletteOf(cx)
	return core.View{Role: r.Role, LabelFunc: r.Label.in(cx), Ref: r.Ref, TestID: r.TestID,
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 24, MinHeight: core.Pt(46), Padding: core.Symmetric(8, 18),
			Cursor: core.CursorPointer, Hover: &core.Style{Background: p.SurfaceRowHover}, FocusVisible: kit.FocusRingOf(p, 2, -2)},
		OnPress: func(core.PressEvent) { r.OnPress() },
		Children: []core.Node{
			kit.TextFunc(r.Label.in(cx), kit.FontSubheading, kit.Medium, p.Text),
			kit.Glyph{Name: r.Glyph, Size: 16, Color: p.TextMuted},
		}}
}

// openLink opens url in the browser, or sets failed, whose sentence is browserError.
func openLink(cx *core.Scope, url string, failed *core.Signal[bool]) {
	failed.Set(false)
	cx.OpenURL(url, func(opened bool) {
		if !opened {
			failed.Set(true)
		}
	})
}

// browserError says that the browser did not open, "" while failed is not set.
func browserError(cx *core.Scope, failed *core.Signal[bool]) func() string {
	return func() string {
		if failed.Get() {
			return locales.BrowserNotOpened(cx)
		}
		return ""
	}
}

// versionGroup is the version running with 检查更新… and, where this copy finds its updates itself, what the updater knows, 更新… once it found a version, 重新启动并更新 once one is ready, and the switches of the automatic checks and downloads, which NSGo keeps. A copy that only opens a new version's page downloads nothing, so it has no switch for that.
func versionGroup(cx *core.Scope, version string, deps Deps) core.Node {
	managed := core.Untracked(cx, func() updater.Managed { return updater.CapabilityOf(cx).Managed })
	supported := core.Untracked(cx, func() bool { return updates.Supported(cx) })
	busy := func() bool { return updates.Busy(cx) }
	installFailed := func() bool { return updates.InstallFailed(cx) }
	pageFailed := core.NewSignal(cx, false)
	p := kit.PaletteOf(cx)
	icon := core.Node(kit.Logo(56))
	if len(deps.Icon) > 0 {
		icon = core.Image{Source: core.ImageSource{Data: deps.Icon}, ElementsHidden: true, Style: core.Style{Width: core.Pt(56), Height: core.Pt(56), FlexShrink: core.NoShrink}}
	}
	lines := []core.Node{
		core.Text{Content: "Spruce", Role: core.RoleHeader, Style: core.Style{FontFamily: kit.FontSans(), FontSize: 18, FontWeight: kit.Semibold, Color: p.Text}},
		kit.Tabular(kit.TextFunc(func() string { return Version(locales.For(cx), version) }, kit.FontBody, kit.Regular, p.TextSecondary)),
	}
	var actions []core.Node
	if supported {
		lines = append(lines,
			core.Text{ContentFunc: func() string {
				return UpdateStatusText(locales.For(cx), format.For(cx), updater.Status(cx), updates.Checking(cx), cx.WallTime())
			}, StyleFunc: func() core.Style {
				if s := updater.Status(cx); s.Available.Version != "" && !updates.Checking(cx) {
					return lineStyle(p.Accent)
				}
				return lineStyle(p.TextMuted)
			}},
			core.Show{When: func() bool { return updates.Updating(cx) }, Then: func(*core.Scope) core.Node {
				return core.View{Style: core.Style{MaxWidth: core.Pt(280), Margin: core.Edges{Top: 6}}, Children: []core.Node{inLanguage(func(cx *core.Scope) core.Node {
					return updates.Meter(cx, locales.UpdateDownloading(cx), "update-meter")
				})}}
			}},
			kit.ErrorLine{TestID: "updates-error", Text: func() string {
				if s := browserError(cx, pageFailed)(); s != "" {
					return s
				}
				if installFailed() {
					return locales.UpdateInstallFailed(cx)
				}
				return ""
			}})
		actions = append(actions,
			core.Show{When: installFailed, Then: func(*core.Scope) core.Node {
				return kit.Button{TextFunc: text(locales.OpenDownloadPage).in(cx), Variant: kit.ButtonGhost, TestID: "open-release-page",
					OnPress: func() { openLink(cx, updates.ReleasePage(updater.Status(cx).Available.Version), pageFailed) }}
			}},
			core.Show{When: func() bool { return updater.Status(cx).Phase == updater.PhaseReady }, Then: func(*core.Scope) core.Node {
				return kit.Button{TextFunc: text(locales.InstallUpdate).in(cx), Variant: kit.ButtonAccent, TestID: "install-update", Disabled: busy, OnPress: func() {
					pageFailed.Set(false)
					updates.Install(cx)
				}}
			}})
	}
	check := func() {
		pageFailed.Set(false)
		updates.Check(cx)
	}
	// offered is set while a version was found that nothing has been done about: looking again leads to it, so 更新… takes the place of 检查更新….
	offered := func() bool {
		st := updater.Status(cx)
		return st.Available.Version != "" && st.Phase == updater.PhaseIdle
	}
	actions = append(actions, core.Show{When: offered, Then: func(*core.Scope) core.Node {
		return kit.Button{TextFunc: text(locales.ShowUpdate).in(cx), Variant: kit.ButtonAccent, TestID: "show-update", Disabled: busy, OnPress: check}
	}, Else: func(*core.Scope) core.Node {
		return kit.Button{TextFunc: text(locales.CheckForUpdates).in(cx), Variant: kit.ButtonGhost, TestID: "check-updates", Disabled: busy, OnPress: check}
	}})
	rows := []core.Node{core.View{TestID: "updates", Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, AlignContent: core.AlignCenter, JustifyContent: core.JustifyEnd, Gap: 16, RowGap: 12, Padding: core.Symmetric(16, 18)}, Children: []core.Node{
		icon,
		core.View{TestID: "version", Style: core.Style{Gap: 2, FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(180), MinWidth: core.Pt(0)}, Children: lines},
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, JustifyContent: core.JustifyEnd, Gap: 10}, Children: actions},
	}}}
	if !supported {
		return namedGroup(locales.UpdatesSection, "section-updates", rows...)
	}

	checksOff := func() bool { return !updater.Status(cx).AutomaticChecks }
	rows = append(rows, row{Label: locales.AutoCheckLabel, Description: locales.AutoCheckDescription, TestID: "auto-check",
		Control: []core.Node{inLanguage(func(cx *core.Scope) core.Node {
			return kit.Switch{Label: locales.AutoCheckLabel(cx), TestID: "auto-check-switch",
				Checked:  func() bool { return updater.Status(cx).AutomaticChecks },
				OnChange: func(on bool) { updater.SetAutomaticChecks(cx, on) }}
		})}})
	if managed == updater.ManagedSelf {
		rows = append(rows, row{Label: locales.AutoDownloadLabel, TestID: "auto-download", Disabled: checksOff,
			Control: []core.Node{inLanguage(func(cx *core.Scope) core.Node {
				return kit.Switch{Label: locales.AutoDownloadLabel(cx), TestID: "auto-download-switch", Disabled: checksOff,
					Checked:  func() bool { return updater.Status(cx).AutomaticDownloads },
					OnChange: func(on bool) { updater.SetAutomaticDownloads(cx, on) }}
			})}})
	}
	return namedGroup(locales.UpdatesSection, "section-updates", rows...)
}

// folderReveal is the row of a folder with its path and the button that shows it in the file manager.
func folderReveal(cx *core.Scope, ctx context.Context, files Files, label text, path, testID string) core.Node {
	failed := core.NewSignal[error](cx, nil)
	reveal := func() {
		failed.Set(nil)
		async.Do(cx, ctx, func(ctx context.Context) (struct{}, error) { return struct{}{}, files.Reveal(ctx, path) },
			func(_ struct{}, err error) {
				if err != nil {
					failed.Set(err)
				}
			})
	}
	return row{Label: label, Description: verbatim(path), Error: func() string { return errorText(cx, failed.Get()) }, TestID: testID,
		Control: []core.Node{kit.Button{TextFunc: text(showInFileManager).in(cx), Variant: kit.ButtonGhost, TestID: "reveal-" + testID,
			Disabled: func() bool { return path == "" }, OnPress: reveal}}}
}

// licensesRow is the row 开源许可 and the dialog it opens: each library with its licence, then the full texts nsgo build collects, which a development build does not carry.
func licensesRow(cx *core.Scope) (row, dialog core.Node) {
	p := kit.PaletteOf(cx)
	open, ref := core.NewSignal(cx, false), new(core.Ref)
	closeNotices := func() { open.Set(false) }
	return goRow{Label: locales.LicensesTitle, Role: core.RoleButton, Glyph: "chevron-right", Ref: ref, TestID: "show-notices", OnPress: func() { open.Set(true) }},
		inLanguage(func(cx *core.Scope) core.Node {
			return kit.Dialog{Open: open.Get, Title: locales.LicensesTitle(cx), TestID: "notices-dialog", ReturnFocus: ref, OnClose: closeNotices,
				Children: []core.Node{noticesText(p, core.ThirdPartyNotices())},
				Actions:  []kit.DialogAction{{Text: locales.LicensesClose(cx), Variant: kit.ButtonLight, Initial: true, TestID: "notices-close", OnPress: closeNotices}}}
		})
}

// licenseList is each library with its licence.
func licenseList(cx *core.Scope, p kit.Palette) core.Node {
	rows := make([]core.Node, len(Licenses))
	for i, l := range Licenses {
		name := l.Name
		if l.Font {
			name = locales.FontName(cx, l.Name)
		}
		licence := kit.Text(l.License, kit.FontSmall, kit.Regular, p.TextMuted)
		licence.Style.FlexShrink, licence.Style.TextAlign = core.Shrink(1), core.TextAlignEnd
		rows[i] = core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 12, MinHeight: core.Pt(27)},
			Children: []core.Node{kit.Text(name, kit.FontBody, kit.Medium, p.Text), licence}}
	}
	return core.View{TestID: "license-list", Style: core.Style{Padding: core.Edges{Bottom: 14}}, Children: rows}
}

// noticesText is the libraries and under them the licences' full texts, a paragraph per row, so only those in sight are laid out: there are thousands of lines.
func noticesText(p kit.Palette, notices string) core.Node {
	var paragraphs []string
	if notices != "" {
		paragraphs = strings.Split(strings.TrimSpace(strings.ReplaceAll(notices, "\r\n", "\n")), "\n\n")
	}
	return core.List{TestID: "notices-text", Count: func() int { return 1 + len(paragraphs) }, EstimatedSize: 60,
		Style: core.Style{Width: core.Pt(400), Height: core.Pt(400), FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)},
		Row: func(cx *core.Scope, r core.ListRow) core.Node {
			return core.Dynamic(func(cx *core.Scope) core.Node {
				i := r.Index()
				if i == 0 {
					return licenseList(cx, p)
				}
				return core.Text{Content: strings.Trim(paragraphs[i-1], "\n"),
					Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontSmall, LineHeightMultiple: 1.4, Color: p.TextSecondary,
						TextAlign: core.TextAlignLeft, Padding: core.Edges{Bottom: 10}}}
			})
		}}
}
