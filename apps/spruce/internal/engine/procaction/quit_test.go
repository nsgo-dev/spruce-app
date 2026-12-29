package procaction

import (
	"context"
	"os"
	"testing"

	"spruce/apps/spruce/internal/engine/sysinfo"
)

func TestRejectsUnsafeTargets(t *testing.T) {
	for _, pid := range []int32{-1, 0, 1, int32(os.Getpid())} {
		for _, force := range []bool{false, true} {
			if err := Quit(t.Context(), sysinfo.ProcessUsage{PID: pid, Created: 1, Executable: "invalid"}, force); err != errUnsafe {
				t.Fatalf("pid %d: %v", pid, err)
			}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Quit(ctx, sysinfo.ProcessUsage{PID: 42, Created: 1, Executable: "invalid"}, true); err != context.Canceled {
		t.Fatal(err)
	}
}
