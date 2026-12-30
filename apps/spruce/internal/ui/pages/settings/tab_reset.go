package settings

import (
	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/kit"
)

// resetText is what 恢复默认设置 says it does, on its row and in its dialog.
const resetText = "所有设置回到初始值，排除的文件夹和查找位置会清空或恢复默认，「登录时启动」和自动清理规则会关闭。操作历史不受影响。"

// resetGroup is the row of 恢复默认设置, whose button (resetRef) asks first through onReset.
func resetGroup(resetRef *core.Ref, onReset func()) core.Node {
	return group("", "section-reset",
		row{Label: "恢复默认设置", Description: resetText, TestID: "reset-row",
			Control: []core.Node{kit.Button{Text: "恢复默认设置…", Label: "恢复默认设置", Variant: kit.ButtonGhost, Ref: resetRef, TestID: "reset", OnPress: onReset}}},
	)
}
