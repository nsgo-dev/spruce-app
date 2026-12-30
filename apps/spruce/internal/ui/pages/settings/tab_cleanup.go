package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/settings/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// cleanupTab is 设置 → 清理: what every cleaning feature leaves alone, then a group per page of what it looks for, titled as that page is.
func cleanupTab(st *store.Settings) []core.Node {
	limits := st.Limits()
	return []core.Node{
		group(locales.AllCleanupsSection, "section-cleanup",
			folderListSetting{Field: FieldExclusions, Label: locales.ExclusionsLabel, Description: locales.ExclusionsDescription,
				MaxPaths: limits.MaxPaths, TestID: "exclusions"},
		),
		group(nav.DevJunk.Title, "section-dev-junk",
			folderListSetting{Field: FieldDevProjectRoots, Label: locales.ProjectRootsLabel, Description: locales.ProjectRootsDescription,
				MaxPaths: limits.MaxPaths, TestID: "dev-project-roots"},
			numberSetting{Field: FieldDevArtifactMinAgeDays, Label: locales.IdleDaysLabel, Description: locales.IdleDaysDescription,
				Range: limits.DevArtifactMinAgeDays, Unit: days, TestID: "dev-artifact-min-age"},
		),
		group(nav.Installers.Title, "section-installers",
			folderListSetting{Field: FieldInstallerRoots, Label: locales.InstallerRootsLabel, Description: locales.InstallerRootsDescription,
				MaxPaths: limits.MaxPaths, TestID: "installer-roots"},
		),
		group(nav.Space.Title, "section-space",
			numberSetting{Field: FieldLargeFileMinMB, Label: locales.LargeFileLabel, Description: locales.LargeFileDescription,
				Range: limits.LargeFileMinMB, Unit: sizeUnit("MB"), TestID: "large-file-min"},
		),
	}
}
