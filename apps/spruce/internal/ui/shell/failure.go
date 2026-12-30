package shell

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"spruce/apps/spruce/internal/ui/kit"
)

// FailureWidth and FailureHeight are the size of the window StartupFailure shows in.
const (
	FailureWidth  core.Points = 520
	FailureHeight core.Points = 340
)

// StartupFailure is the root view of a start that failed with err: what went wrong and 退出, nothing else, since neither the data folder nor the stores can be counted on. dir is the data folder when it is what cannot be used, "" for any other cause. It fixes the window at its own size, which may be the main window's (on Windows the start fails inside the app function).
func StartupFailure(err error, dir string) func(cx *core.Scope) core.Node {
	text := fmt.Sprintf("启动时出错：%v。", err)
	if dir != "" {
		text = fmt.Sprintf("无法使用数据文件夹：%s。请检查磁盘空间和文件夹权限。", dir)
	}
	return func(cx *core.Scope) core.Node {
		desktop.SetWindowConstraints(cx, core.WindowConstraints{MinWidth: FailureWidth, MinHeight: FailureHeight, MaxWidth: FailureWidth, MaxHeight: FailureHeight, NoMaximize: true})
		return core.Dynamic(func(cx *core.Scope) core.Node {
			_, _ = cx.Dark(), cx.Env().IncreaseContrast()
			return kit.PageBackground{Children: []core.Node{kit.EmptyState{Title: "Spruce 无法启动", Description: text, Tone: kit.ToneRed, Glyph: "error",
				Action: kit.Button{Text: "退出", Variant: kit.ButtonLight, OnPress: cx.Quit, TestID: "startup-quit"}, TestID: "startup-failure"}}}
		})
	}
}
