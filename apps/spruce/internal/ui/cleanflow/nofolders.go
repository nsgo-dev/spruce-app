package cleanflow

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/ui/cleanflow/locales"
	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/store"
)

// NoFolders is a drill-down view, or a tab of one, whose source has no folder to look in: Title, the button that adds one with the system's picker and checks again, and the way to 设置, where the folders are kept.
type NoFolders struct {
	Drill *Drill
	Title string
	// Add returns s with the folder path added.
	Add    func(s settings.AppSettings, path string) settings.AppSettings
	TestID string
}

// Render implements core.Node.
func (n NoFolders) Render(cx *core.Scope) core.Node {
	set, meta := store.Use(cx).Settings, nav.Route(n.Drill.Source).Meta()
	choosing, problem := core.NewSignal(cx, false), core.NewSignal(cx, "")
	choose := func() {
		problem.Set("")
		choosing.Set(true)
		cx.PickDirectories(core.PickDirectoriesOptions{}, func(dirs []core.Directory, err error) {
			choosing.Set(false)
			switch {
			case err != nil:
				problem.Set(locales.FolderPickerFailed(cx))
				return
			case len(dirs) == 0 || dirs[0].Path == "":
				return
			}
			d, lang := n.Drill, i18n.Language(cx)
			set.Save(n.Add(set.Value(), dirs[0].Path), func(_ settings.AppSettings, err error) {
				if err != nil {
					problem.Set(app.ErrorText(lang, err))
					return
				}
				// The view looks in the folder as soon as it is kept; nothing else checks while 概览 does not show.
				d.CheckNow()
			})
		})
	}
	return kit.EmptyState{Title: n.Title, Tone: meta.Tone, Glyph: meta.Glyph, TestID: n.TestID, Action: core.View{
		Style: core.Style{AlignItems: core.AlignCenter, Gap: 10, Margin: core.Edges{Top: 6}}, Children: []core.Node{
			kit.Button{Text: locales.FolderAdd(cx), Variant: kit.ButtonLight, TestID: "drill-add-folder", OnPress: choose,
				Disabled: func() bool { return choosing.Get() || n.Drill.Busy() || !set.Loaded() }},
			kit.Button{Text: locales.GoToSettings(cx), Variant: kit.ButtonLink, Quiet: true, TestID: "drill-settings-link", OnPress: func() {
				if to := nav.Use(cx); to != nil {
					to.GoSettings(nav.SettingsCleanup)
				}
			}},
			kit.ErrorLine{Text: problem.Get, TestID: "drill-folder-error"},
		}}}
}
