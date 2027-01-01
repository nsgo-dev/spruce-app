package program

import "testing"

func TestName(t *testing.T) {
	for _, c := range []struct{ name, exe, want string }{
		{"2.1.358", "/Users/me/.local/share/claude/versions/2.1.358", "claude"},
		{"v1.4.0-rc.1", "/opt/tool/releases/v1.4.0-rc.1", "tool"},
		{"1.2", "/opt/tool/1.2/bin/1.2", "tool"},
		{"claude", "/Users/me/.local/share/claude/versions/2.1.358", "claude"},
		{"node", "/opt/homebrew/Cellar/node/26.15.1/bin/node", "node"},
		{"7zz", "/opt/homebrew/bin/7zz", "7zz"},
		{"python3.15", "/opt/homebrew/bin/python3.15", "python3.15"},
		{"2.1.358", "", "2.1.358"},
		{"2.1.358", "/2.1.358", "2.1.358"},
		{"", "", ""},
	} {
		if got := Name(c.name, c.exe); got != c.want {
			t.Errorf("Name(%q, %q) = %q, want %q", c.name, c.exe, got, c.want)
		}
	}
}
