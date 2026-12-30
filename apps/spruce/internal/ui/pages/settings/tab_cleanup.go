package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/store"
)

func cleanupTab(st *store.Settings) []core.Node {
	limits := st.Limits()
	return []core.Node{
		group("所有清理", "section-cleanup",
			folderListSetting{Field: FieldExclusions, Label: "排除的文件夹", Description: "任何清理功能都不会删除这些位置里的内容。",
				MaxPaths: limits.MaxPaths, TestID: "exclusions"},
		),
		group("开发者", "section-dev-junk",
			folderListSetting{Field: FieldDevProjectRoots, Label: "项目所在文件夹", Description: "在这些文件夹里查找项目的构建产物。",
				MaxPaths: limits.MaxPaths, TestID: "dev-project-roots"},
			numberSetting{Field: FieldDevArtifactMinAgeDays, Label: "最少闲置天数", Description: "项目超过这么多天没有改动，才会列出它的构建产物。",
				Range: limits.DevArtifactMinAgeDays, Unit: "天", TestID: "dev-artifact-min-age"},
		),
		group("安装包", "section-installers",
			folderListSetting{Field: FieldInstallerRoots, Label: "查找位置", Description: "在这些文件夹和它们的下一层子文件夹里查找安装包和磁盘映像。",
				MaxPaths: limits.MaxPaths, TestID: "installer-roots"},
		),
		group("空间透视", "section-space",
			numberSetting{Field: FieldLargeFileMinMB, Label: "大文件阈值", Description: "不小于这个大小的文件算作大文件。",
				Range: limits.LargeFileMinMB, Unit: "MB", TestID: "large-file-min"},
		),
	}
}
