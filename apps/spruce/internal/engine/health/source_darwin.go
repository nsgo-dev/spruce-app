package health

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/shirou/gopsutil/v4/process"

	"spruce/apps/spruce/internal/engine/program"
)

// displayName is AppName of the process, whose own name macOS keeps back when it is long and the process another user's. It is empty when the process is gone.
func displayName(ctx context.Context, p *process.Process) string {
	exe, _ := p.ExeWithContext(ctx)
	name, err := p.NameWithContext(ctx)
	if err != nil {
		if exe == "" {
			return ""
		}
		name = filepath.Base(exe)
	}
	return AppName(name, exe)
}

// AppName is what DisplayName gives a process called name that runs the program at exe: the name of the outermost .app bundle the program lies in, so helpers show as the app they belong to, or else the name of the program.
func AppName(name, exe string) string {
	if app := appBundleName(exe); app != "" {
		return app
	}
	return program.Name(name, exe)
}

// appBundleName returns "Xcode" for "/Applications/Xcode.app/Contents/MacOS/Xcode" and "Google Chrome" for a helper nested deeper inside Google Chrome.app; it is empty for executables outside any bundle.
func appBundleName(exe string) string {
	for part := range strings.SplitSeq(exe, "/") {
		if name, ok := strings.CutSuffix(part, ".app"); ok && name != "" {
			return name
		}
	}
	return ""
}
