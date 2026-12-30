package shell_test

import (
	"errors"
	"testing"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/ui/shell"
	"spruce/apps/spruce/internal/ui/testlang"
)

func TestStartupFailureSaysWhyAndQuits(t *testing.T) {
	for _, c := range []struct {
		name, dir, want string
	}{
		{"the data folder", "/Users/me/Library/Application Support/Spruce", "无法使用数据文件夹：/Users/me/Library/Application Support/Spruce。请检查磁盘空间和文件夹权限。"},
		{"anything else", "", "启动时出错：no home。"},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := testlang.Start(t, shell.StartupFailure(errors.New("no home"), c.dir), nsgotest.Size(shell.FailureWidth, shell.FailureHeight))
			a.WaitFor("id:startup-failure >> text:Spruce 无法启动", wait)
			a.Find("id:startup-failure >> text:" + c.want)
			if got := len(a.Query("role:button")); got != 1 {
				t.Errorf("%d buttons, want 退出 alone", got)
			}
			if a.Quits != 0 {
				t.Fatalf("quit %d times by itself", a.Quits)
			}
			a.Press("id:startup-quit")
			if a.Quits != 1 {
				t.Errorf("退出 quit %d times", a.Quits)
			}
		})
	}
}
