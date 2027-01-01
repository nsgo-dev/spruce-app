package sysinfo

import "testing"

func TestHelpersAndBundles(t *testing.T) {
	for _, c := range []struct {
		exe    string
		helper bool
		bundle string
	}{
		{"/System/Library/Frameworks/WebKit.framework/Versions/A/XPCServices/com.apple.WebKit.WebContent.xpc/Contents/MacOS/com.apple.WebKit.WebContent", true, ""},
		{"/System/Library/ExtensionKit/Extensions/KeyboardSettings.appex/Contents/MacOS/KeyboardSettings", true, ""},
		{"/Applications/Foo.app/Contents/XPCServices/Bar.xpc/Contents/MacOS/Bar", false, "/Applications/Foo.app"},
		{"/Applications/Foo.app/Contents/Helpers/Bar.app/Contents/MacOS/Bar", false, "/Applications/Foo.app"},
		{"/usr/libexec/logd", false, ""},
		{"", false, ""},
	} {
		if got := isHelper(c.exe); got != c.helper {
			t.Errorf("isHelper(%q) = %v", c.exe, got)
		}
		if got := appBundle(c.exe); got != c.bundle {
			t.Errorf("appBundle(%q) = %q", c.exe, got)
		}
	}
}
