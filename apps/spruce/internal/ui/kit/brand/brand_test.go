package brand

import (
	"maps"
	"slices"
	"testing"

	_ "github.com/nsgo-dev/nsgo" // Link the native host for macOS window tests.
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	ailogo "github.com/yldm-ai/ai-logo/nsgo"

	"spruce/apps/spruce/internal/ui/kit"
	"spruce/apps/spruce/internal/ui/testlang"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func commands() []string {
	list := append(slices.Collect(maps.Keys(marks)), slices.Collect(maps.Keys(plain))...)
	slices.Sort(list)
	return list
}

func TestEveryCommandHasItsMark(t *testing.T) {
	for _, command := range commands() {
		if Of(command, "") == nil {
			t.Errorf("no mark %q for %s", markOf(command), command)
		}
	}
	for id := range inked {
		if _, err := ailogo.Parse(id, ailogo.Mono); err != nil {
			t.Error(err)
		}
	}
}

func TestMarkOf(t *testing.T) {
	for name, want := range map[string]string{
		"node": "nodejs", "Node.exe": "nodejs", "python3.14": "python", "Python": "python", "-zsh": "zsh", "sqlite3": "sqlite", "go1.27.5": "go",
		"": "", "-": "", "2.1.358": "", "logd": "", "apple": "", "warp": "", "gopher": "", "make": "", "apache2": "apache", "pm2": "pm2", "k3s": "k3s", "metro": "", "puma": "", "flux": "",
	} {
		if got := markOf(name); got != want {
			t.Errorf("%q has the mark %q, want %q", name, got, want)
		}
	}
	if Of("2.1.358", "/opt/claude/bin/claude") == nil || Of("", `C:\Program Files\nodejs\node.exe`) == nil {
		t.Error("the file does not tell the mark")
	}
	if Of("logd", "/usr/libexec/logd") != nil {
		t.Error("a part of the system has a mark")
	}
}

// Every mark on the ground of a list, light and dark.
func TestMarksScreen(t *testing.T) {
	for name, appearance := range map[string]core.Appearance{"light": core.AppearanceLight, "dark": core.AppearanceDark} {
		t.Run(name, func(t *testing.T) {
			a := testlang.Start(t, func(cx *core.Scope) core.Node {
				cx.SetAppearance(appearance)
				return core.Dynamic(func(cx *core.Scope) core.Node {
					p := kit.PaletteOf(cx)
					grid := core.View{TestID: "marks", Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, Padding: core.All(12), Background: p.SurfaceCard, FlexGrow: 1, AlignContent: core.AlignStart}}
					seen := map[string]bool{}
					for _, command := range commands() {
						id := markOf(command)
						if seen[id] {
							continue
						}
						seen[id] = true
						grid.Children = append(grid.Children, core.HStack(core.Style{Width: core.Pt(118), Gap: 8, AlignItems: core.AlignCenter}, Mark(Of(command, ""), 20, p.Text), kit.Text(id, 12, kit.Regular, p.Text)))
					}
					return grid
				})
			}, nsgotest.Size(1060, 720))
			a.Settle()
			a.Screenshot("marks-" + name)
		})
	}
}
