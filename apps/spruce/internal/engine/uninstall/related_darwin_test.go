package uninstall

import "testing"

func TestRelatedApp(t *testing.T) {
	app := func(name, id string) App {
		return App{Path: "/Applications/" + name + ".app", BundleID: id, names: []string{name}}
	}
	apps := []App{
		app("Claude", "com.anthropic.claudefordesktop"), app("Kaji", "dev.yldm.kaji"), app("EveryAPI Connect", "ai.everyapi.connect"),
		app("Tailscale", "io.tailscale.ipn.macsys"), app("Rex", "com.superlogical.rex"), app("Raycast", "com.raycast.macos"), app("Raycast Beta", "com.raycast.macos.beta"),
		app("SSH Files", "com.example.files"), app("Odd", ""), app("Short", "com"),
	}
	for exe, want := range map[string]string{
		"/Users/me/.local/share/claude/versions/2.1.358":             "Claude",
		"/Users/me/.kaji/daemon-builds/versions/0.2.6-9ec4/kaji-cli": "Kaji",
		"/opt/homebrew/bin/everyapi":                                 "EveryAPI Connect",
		"/Library/SystemExtensions/8216C3DA/io.tailscale.ipn.macsys.network-extension.systemextension/Contents/MacOS/io.tailscale.ipn.macsys.network-extension": "Tailscale",
		"/Users/me/Library/Application Support/com.raycast.macos/node/bin/node":                                                                                 "Raycast",
		"/Users/me/Library/Application Support/com.raycast.macos.beta/node/bin/node":                                                                            "Raycast Beta",
		"/Users/me/Library/Application Support/com.raycast.macosx/node":                                                                                         "",
		"/opt/homebrew/bin/ssh":  "",
		"/opt/homebrew/bin/node": "",
		"/opt/homebrew/bin/com":  "",
		"":                       "",
	} {
		got, ok := relatedApp(apps, exe)
		if name := got.Path; ok != (want != "") || ok && name != "/Applications/"+want+".app" {
			t.Errorf("%s: %q, want %q", exe, name, want)
		}
	}
}
