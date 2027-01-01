package health

import (
	"testing"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/kit/icons"
)

func TestProgramGlyph(t *testing.T) {
	for _, c := range []struct {
		path, command, want string
	}{
		{"/opt/homebrew/bin/everyapi", "everyapi", "terminal"},
		{"/usr/bin/ssh", "ssh", "terminal"},
		{"/bin/zsh", "zsh", "terminal"},
		{"/opt/homebrew/bin/node", "node", "category/node"},
		{"/Users/a/.local/bin/claude", "claude", "category/build"},
		{"/usr/libexec/logd", "logd", "service"},
		{"/System/Library/PrivateFrameworks/SkyLight.framework/Resources/WindowServer", "WindowServer", "service"},
		{"/System/Library/CoreServices/WiFiAgent.app/Contents/MacOS/WiFiAgent", "WiFiAgent", "service"},
		{"/System/iOSSupport/System/Library/ExtensionKit/Extensions/SiriAUSP.appex/Contents/MacOS/SiriAUSP", "SiriAUSP", "service"},
		{"/System/Applications/Foo.app/Contents/MacOS/Foo", "Foo", "app"},
		{"/Applications/Foo.app/Contents/MacOS/Foo", "Foo", "app"},
		{`C:\Tools\foo.exe`, "foo.exe", "app"},
		{"", "launchd", "app"},
	} {
		got := program{Path: c.path, Command: c.command}.glyph()
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.path, got, c.want)
		}
		if !icons.Has(got) {
			t.Errorf("%s: no glyph %q", c.path, got)
		}
	}
}

// TestTogetherKeepsACommonOwner checks a row of helpers that work for several apps does not take one's icon for all.
func TestTogetherKeepsACommonOwner(t *testing.T) {
	safari := sysinfo.ProcessUsage{PID: 2, Owner: "/Applications/Safari.app"}
	other := sysinfo.ProcessUsage{PID: 3, Owner: "/Applications/Raycast.app"}
	if got := together([]sysinfo.ProcessUsage{safari, safari}).Owner; got != safari.Owner {
		t.Errorf("owner %q", got)
	}
	for _, list := range [][]sysinfo.ProcessUsage{{safari, other}, {safari, other, safari}, {safari, {PID: 4}}} {
		if got := together(list).Owner; got != "" {
			t.Errorf("owner %q of a mixed row", got)
		}
	}
}
