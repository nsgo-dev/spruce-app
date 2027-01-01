package health

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/testlang"
)

// TestProgramIconsOfManyPrograms checks every program on show gets its icon, the first ones too, and that each is read once: however many there are, and though the rows are drawn again for each icon found while the others are still being read.
func TestProgramIconsOfManyPrograms(t *testing.T) {
	const programs = 600
	reads := make(chan string, 10*programs)
	a := testlang.Start(t, func(cx *core.Scope) core.Node {
		DepsKey.Provide(cx, Deps{Icon: func(ctx context.Context, exe string) string {
			reads <- exe
			time.Sleep(time.Millisecond)
			if ctx.Err() != nil {
				return ""
			}
			return "icon:" + exe
		}})
		icons := newProgramIcons(cx)
		missing := core.NewMemo(cx, func() int {
			n := 0
			for i := range programs {
				if icons.url(fmt.Sprintf("/Applications/%d.app/Contents/MacOS/app", i)) == "" {
					n++
				}
			}
			return n
		})
		return core.Text{ContentFunc: func() string { return fmt.Sprintf("missing %d.", missing.Get()) }}
	})
	a.WaitFor("text:missing 0.", 5*time.Second)
	if n := len(reads); n != programs {
		t.Errorf("%d reads of %d icons", n, programs)
	}
}
