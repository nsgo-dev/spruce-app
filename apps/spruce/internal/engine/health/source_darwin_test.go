package health

import (
	"testing"

	"github.com/shirou/gopsutil/v4/process"
)

func TestAppBundleName(t *testing.T) {
	cases := map[string]string{
		"/Applications/Xcode.app/Contents/MacOS/Xcode": "Xcode",
		"/Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Framework.framework/Versions/131/Helpers/Google Chrome Helper (Renderer).app/Contents/MacOS/Google Chrome Helper (Renderer)": "Google Chrome",
		"/Applications/Xcode.app/Contents/Developer/Toolchains/XcodeDefault.xctoolchain/usr/bin/sourcekit-lsp":                                                                                          "Xcode",
		"/System/Library/PrivateFrameworks/SkyLight.framework/Versions/A/Resources/WindowServer":                                                                                                        "",
		"/usr/libexec/logd": "",
		"/opt/.app/bin/x":   "",
		"":                  "",
	}
	for exe, want := range cases {
		if got := appBundleName(exe); got != want {
			t.Errorf("appBundleName(%q) = %q, want %q", exe, got, want)
		}
	}
}

func TestAppName(t *testing.T) {
	for _, c := range []struct{ name, exe, want string }{
		{"Google Chrome Helper", "/Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Helper.app/Contents/MacOS/Google Chrome Helper", "Google Chrome"},
		{"2.1.358", "/Users/me/.local/share/claude/versions/2.1.358", "claude"},
		{"logd", "/usr/libexec/logd", "logd"},
		{"logd", "", "logd"},
	} {
		if got := AppName(c.name, c.exe); got != c.want {
			t.Errorf("AppName(%q, %q) = %q, want %q", c.name, c.exe, got, c.want)
		}
	}
}

// TestDisplayNameWithoutArguments names a process whose arguments macOS keeps back, which takes them to tell a long name.
func TestDisplayNameWithoutArguments(t *testing.T) {
	procs, err := process.ProcessesWithContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range procs {
		if _, err := p.NameWithContext(t.Context()); err == nil {
			continue
		}
		if exe, err := p.ExeWithContext(t.Context()); err == nil {
			if got := DisplayName(t.Context(), p); got == "" {
				t.Errorf("no name for %s", exe)
			}
			return
		}
	}
	t.Skip("every process tells its name")
}
