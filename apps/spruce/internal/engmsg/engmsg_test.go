package engmsg

import (
	"slices"
	"strings"
	"testing"

	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/ui/format"
)

func TestRender(t *testing.T) {
	for _, c := range []struct {
		lang string
		m    msg.Msg
		want string
	}{
		{"en", msg.Raw("Google Chrome"), "Google Chrome"},
		{"zh-Hans", msg.Msg{}, ""},
		{"zh-Hans", msg.New("nowhere.nothing", nil), "没有更多信息"},
		{"en", msg.New("nowhere.nothing", nil), "No details available"},
		{"de", msg.New("nowhere.nothing", nil), "No details available"},
		{"en", msg.Msg{Key: "nowhere.nothing", Text: "stored"}, "stored"},
	} {
		if got := Render(c.lang, c.m); got != c.want {
			t.Errorf("Render(%s, %+v) = %q, want %q", c.lang, c.m, got, c.want)
		}
	}
}

func TestArguments(t *testing.T) {
	a := args{"zh-Hans", msg.New("k", msg.Args{"n": 3, "f": 4.0, "s": "x", "m": msg.Raw("y"), "l": []msg.Msg{msg.Raw("a"), msg.Raw("b")}})}
	if a.num("n") != 3 || a.num("f") != 4 || a.str("s") != "x" || a.str("m") != "y" || a.str("l") != "a、b" || a.str("trash") != format.In("zh-Hans").Trash() {
		t.Errorf("%d %d %q %q %q %q", a.num("n"), a.num("f"), a.str("s"), a.str("m"), a.str("l"), a.str("trash"))
	}
}

// Every message of every catalog has a writer, which go generate keeps.
func TestWritersAreNamedByArea(t *testing.T) {
	for key := range writers {
		if area, _, ok := strings.Cut(key, "."); !ok || !slices.Contains([]string{"advice", "app", "cleaners", "maintenance"}, area) {
			t.Errorf("key %q", key)
		}
	}
}
