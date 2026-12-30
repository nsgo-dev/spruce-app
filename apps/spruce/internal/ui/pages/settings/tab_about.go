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
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
	"spruce/apps/spruce/internal/ui/store"
	"spruce/apps/spruce/internal/ui/updates"
)

// aboutTab is 设置 → 关于: the version and the project's links, the updates, the folders Spruce keeps its files in and the diagnostics export, privacy and the licences.
func aboutTab(cx *core.Scope, ctx context.Context, st *store.Settings, deps Deps, notify *notifyPermission) []core.Node {
	about := st.About()
	folders := []core.Node{folderReveal(cx, ctx, deps.Files, locales.DataFolder, about.DataDir, "data-dir")}
	if deps.LogsDir != "" {
		folders = append(folders, folderReveal(cx, ctx, deps.Files, locales.LogsFolder, deps.LogsDir, "logs-dir"))
	}
	if deps.Diagnostics != nil {
		folders = append(folders, diagnosticsRow(cx, ctx, deps, notify))
	}
	return []core.Node{
		core.View{TestID: "section-about", Style: core.Style{Gap: 22}, Children: []core.Node{
			aboutHero(cx, about.Version, deps),
			updatesGroup(cx),
			group(nil, "section-data", folders...),
			group(locales.PrivacySection, "section-privacy",
				row{Label: locales.PrivacyLabel, Description: locales.PrivacyDescription, TestID: "privacy"}),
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
	failed := core.NewSignal(cx, false)
	link := func(label text, url, testID string) core.Node {
		return kit.Link{Text: label.in(cx), TestID: testID, OnPress: func() { openLink(cx, url, failed) }}
	}
	return core.View{TestID: "version", Style: core.Style{AlignItems: core.AlignCenter, Gap: 6, Padding: core.Edges{Top: 8, Bottom: 6}},
		Children: []core.Node{
			icon,
			core.View{Style: core.Style{Height: core.Pt(6)}},
			core.Text{Content: "Spruce", Role: core.RoleHeader, Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontTitle,
				FontWeight: kit.Bold, Color: p.Text}},
			kit.Tabular(kit.TextFunc(func() string { return Version(locales.For(cx), version) }, kit.FontBody, kit.Regular, p.TextSecondary)),
			kit.TextFunc(text(locales.AboutTagline).in(cx), kit.FontBody, kit.Regular, p.TextMuted),
			core.View{TestID: "about-links", Style: core.Style{Direction: core.Row, Gap: 14}, Children: []core.Node{
				link(locales.LinkSite, links.Site, "link-site"),
				link(locales.LinkReleaseNotes, links.Release(version), "link-release-notes"),
				link(locales.LinkReport, links.NewIssue(version, SystemName(cmp.Or(deps.GOOS, runtime.GOOS)), runtime.GOARCH), "link-new-issue"),
			}},
			kit.ErrorLine{Text: browserError(cx, failed), TestID: "about-links-error"},
			kit.Text("© 2026 Spruce contributors · MIT", kit.FontSmall, kit.Regular, p.TextMuted),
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

// updatesGroup is 更新: 检查更新… and, where this copy finds its updates itself, what the updater knows, 重新启动并更新 once one is ready, and the switches of the automatic checks and downloads, which NSGo keeps. A copy that only opens a new version's page downloads nothing, so it has no switch for that.
func updatesGroup(cx *core.Scope) core.Node {
	managed := core.Untracked(cx, func() updater.Managed { return updater.CapabilityOf(cx).Managed })
	busy := func() bool { return updates.Busy(cx) }
	installFailed := func() bool { return updates.InstallFailed(cx) }
	pageFailed := core.NewSignal(cx, false)
	check := kit.Button{TextFunc: text(locales.CheckForUpdates).in(cx), Variant: kit.ButtonGhost, TestID: "check-updates", Disabled: busy, OnPress: func() {
		pageFailed.Set(false)
		updates.Check(cx)
	}}
	if !core.Untracked(cx, func() bool { return updates.Supported(cx) }) {
		return group(locales.UpdatesSection, "section-updates", row{Label: locales.NewVersion, TestID: "updates", Control: []core.Node{check}})
	}

	status := row{Label: locales.NewVersion, TestID: "updates",
		Description: func(cx *core.Scope) string {
			return UpdateStatusText(locales.For(cx), format.For(cx), updater.Status(cx), updates.Checking(cx), cx.WallTime())
		},
		Error: func() string {
			if s := browserError(cx, pageFailed)(); s != "" {
				return s
			}
			if installFailed() {
				return locales.UpdateInstallFailed(cx)
			}
			return ""
		},
		Control: []core.Node{
			core.Show{When: installFailed, Then: func(*core.Scope) core.Node {
				return kit.Button{TextFunc: text(locales.OpenDownloadPage).in(cx), Variant: kit.ButtonGhost, TestID: "open-release-page",
					OnPress: func() { openLink(cx, updates.ReleasePage(updater.Status(cx).Available.Version), pageFailed) }}
			}},
			core.Show{When: func() bool { return updater.Status(cx).Phase == updater.PhaseReady }, Then: func(*core.Scope) core.Node {
				return kit.Button{TextFunc: text(locales.InstallUpdate).in(cx), Variant: kit.ButtonAccent, TestID: "install-update", Disabled: busy, OnPress: func() {
					pageFailed.Set(false)
					updates.Install(cx)
				}}
			}},
			check,
		}}

	checksOff := func() bool { return !updater.Status(cx).AutomaticChecks }
	rows := []core.Node{status,
		row{Label: locales.AutoCheckLabel, Description: locales.AutoCheckDescription, TestID: "auto-check",
			Control: []core.Node{inLanguage(func(cx *core.Scope) core.Node {
				return kit.Switch{Label: locales.AutoCheckLabel(cx), TestID: "auto-check-switch",
					Checked:  func() bool { return updater.Status(cx).AutomaticChecks },
					OnChange: func(on bool) { updater.SetAutomaticChecks(cx, on) }}
			})}},
	}
	if managed == updater.ManagedSelf {
		rows = append(rows, row{Label: locales.AutoDownloadLabel, TestID: "auto-download", Disabled: checksOff,
			Control: []core.Node{inLanguage(func(cx *core.Scope) core.Node {
				return kit.Switch{Label: locales.AutoDownloadLabel(cx), TestID: "auto-download-switch", Disabled: checksOff,
					Checked:  func() bool { return updater.Status(cx).AutomaticDownloads },
					OnChange: func(on bool) { updater.SetAutomaticDownloads(cx, on) }}
			})}})
	}
	return group(locales.UpdatesSection, "section-updates", rows...)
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

// licensesGroup is 开源许可: each library with its licence, and the full texts nsgo build collects, which a development build does not carry.
func licensesGroup(cx *core.Scope) core.Node {
	p := kit.PaletteOf(cx)
	rows := make([]core.Node, len(Licenses), len(Licenses)+1)
	for i, l := range Licenses {
		name := verbatim(l.Name)
		if l.Font {
			name = func(cx *core.Scope) string { return locales.FontName(cx, l.Name) }
		}
		rows[i] = core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween, Gap: 12,
			MinHeight: core.Pt(40), Padding: core.Symmetric(8, 18)},
			Children: []core.Node{
				kit.TextFunc(name.in(cx), kit.FontBody, kit.Regular, p.Text),
				kit.Text(l.License, kit.FontSmall, kit.Regular, p.TextMuted),
			}}
	}
	notices := core.ThirdPartyNotices()
	if notices == "" {
		return group(locales.LicensesTitle, "license-list", rows...)
	}
	open, button := core.NewSignal(cx, false), new(core.Ref)
	closeNotices := func() { open.Set(false) }
	rows = append(rows, core.View{Style: core.Style{Direction: core.Row, Padding: rowPadding}, Children: []core.Node{
		kit.Button{TextFunc: text(locales.LicensesFull).in(cx), Variant: kit.ButtonGhost, Ref: button, TestID: "show-notices", OnPress: func() { open.Set(true) }}}})
	return core.Group{
		group(locales.LicensesTitle, "license-list", rows...),
		inLanguage(func(cx *core.Scope) core.Node {
			return kit.Dialog{Open: open.Get, Title: locales.LicensesTitle(cx), TestID: "notices-dialog", ReturnFocus: button, OnClose: closeNotices,
				Children: []core.Node{noticesText(p, notices)},
				Actions:  []kit.DialogAction{{Text: locales.LicensesClose(cx), Variant: kit.ButtonLight, Initial: true, TestID: "notices-close", OnPress: closeNotices}}}
		}),
	}
}

// noticesText is the licences' full texts, a paragraph per row, so only those in sight are laid out: there are thousands of lines.
func noticesText(p kit.Palette, notices string) core.Node {
	paragraphs := strings.Split(strings.TrimSpace(strings.ReplaceAll(notices, "\r\n", "\n")), "\n\n")
	return core.List{TestID: "notices-text", Count: func() int { return len(paragraphs) }, EstimatedSize: 60,
		Style: core.Style{Width: core.Pt(400), Height: core.Pt(420), FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)},
		Row: func(_ *core.Scope, r core.ListRow) core.Node {
			return core.Text{ContentFunc: func() string { return strings.Trim(paragraphs[r.Index()], "\n") },
				Style: core.Style{FontFamily: kit.FontSans(), FontSize: kit.FontSmall, LineHeightMultiple: 1.4, Color: p.TextSecondary,
					TextAlign: core.TextAlignLeft, Padding: core.Edges{Bottom: 10}}}
		}}
}
