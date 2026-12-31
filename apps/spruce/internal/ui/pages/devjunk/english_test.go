package devjunk_test

import (
	"reflect"
	"runtime"
	"testing"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/cleanup"
	engdev "spruce/apps/spruce/internal/engine/devjunk"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/ui/cleanflow"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/devjunk"
)

// The confirmation keeps commands, permanent deletion and the Trash apart in English, for one of each and for several.
func TestConfirmationLinesInEnglish(t *testing.T) {
	bin := format.In("en").Trash()
	for _, c := range []struct {
		plan    devjunk.Plan
		summary string
		lines   []string
	}{
		{devjunk.Plan{Count: 3, Bytes: 300, Commands: []string{"npm cache clean --force"}, Permanent: 1, Trashed: 1}, "This will clean up 3 items, 300 B in total.",
			[]string{"Run 1 cleanup command: npm cache clean --force", "Permanently delete 1 item. It can't be recovered.", "Move 1 item to the " + bin + ". It can be put back."}},
		{devjunk.Plan{Count: 7, Bytes: 700, Commands: []string{"npm cache clean --force", "go clean -cache"}, Permanent: 3, Trashed: 2}, "This will clean up 7 items, 700 B in total.",
			[]string{"Run 2 cleanup commands: npm cache clean --force, go clean -cache", "Permanently delete 3 items. They can't be recovered.", "Move 2 items to the " + bin + ". They can be put back."}},
	} {
		got := devjunk.ConfirmationLines("en", c.plan)
		if got.Summary != c.summary || !reflect.DeepEqual(got.Lines, c.lines) || !got.Danger {
			t.Errorf("%+v", got)
		}
	}
	command := devjunk.Plan{Count: 1, Commands: []string{"npm cache clean --force"}}
	if got := devjunk.OverlaySub("en", command); got != "1 item. If you stop, the command that is running finishes first." {
		t.Errorf("overlay with a command %q", got)
	}
	if got := devjunk.OverlaySub("en", devjunk.Plan{Count: 2}); got != "2 items" {
		t.Errorf("overlay %q", got)
	}
}

// Why a project cannot be checked, its Git status and the names in the question, in English.
func TestProjectTextsInEnglish(t *testing.T) {
	dirty, tracked := engdev.Project{Git: cleanup.GitDirty, Hold: msg.Raw("x")}, engdev.Project{Git: cleanup.GitClean, Hold: msg.Raw("x")}
	sel := cleanflow.Selection{"nm": {}}
	var ps []engdev.Project
	for _, n := range []string{"p1", "p2", "p3", "p4", "p5", "p6"} {
		ps = append(ps, engdev.Project{Path: "/w/" + n, Items: []engdev.ProjectItem{{CategoryID: "nm", ItemID: n}}})
		sel["nm"][n] = struct{}{}
	}
	for got, want := range map[string]string{
		devjunk.HoldTip("en", dirty):                    "This project has uncommitted changes. Commit or discard them before you clean it.",
		devjunk.HoldTip("en", tracked):                  "The build output folders have files under version control. Deleting them would leave changes in the repository.",
		devjunk.GitLabelOf("en", dirty).Text:            "Uncommitted changes",
		devjunk.GitLabelOf("en", tracked).Text:          "Tracked files in build output",
		devjunk.ProjectNames("en", ps[:1], sel):         "Project: p1",
		devjunk.ProjectNames("en", ps[:2], sel):         "Projects: p1, p2",
		devjunk.ProjectNames("en", ps, sel):             "6 projects, including p1, p2, p3, p4, p5",
		devjunk.IdleLabel("en", 1):                      "Idle for more than 1 day",
		devjunk.IdleLabel("en", 30):                     "Idle for more than 30 days",
		devjunk.DeniedNotice("en", 1):                   "Spruce doesn't have permission to read 1 location, so the results may be incomplete.",
		devjunk.DeniedNotice("en", 2):                   "Spruce doesn't have permission to read 2 locations, so the results may be incomplete.",
		devjunk.RootsNotice("en", nil, true):            "No project folders are set up, so Spruce didn't look for build output in projects.",
		devjunk.RootsNotice("en", []string{"/p"}, true): "No build output was found in the project folders.",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// Both tabs and the question speak English.
func TestPageInEnglish(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("expectations use the macOS wording and SI sizes")
	}
	english := func(a *nsgotest.App) {
		nsgotest.Size(1052, 1200)(a)
		nsgotest.Locale("en")(a)
	}
	p := startSized(t, ready(), roots, english, func(n *nav.Navigator) { n.Go(nav.DevJunk) })
	p.Find("id:tab-projects >> text:Projects")
	if got := p.stat("Selected"); got != "1 project" {
		t.Errorf("Selected %q", got)
	}
	p.Find(`text:"4 projects, 15 KB in total"`)
	p.Find("role:button Show shop in Finder")
	p.Press("role:button Expand shop")
	p.WaitFor("role:group Build output of shop", wait)
	p.Press(p.project("/Users/me/Workspace/tool") + "-check")
	if got := p.stat("Selected"); got != "2 projects" {
		t.Errorf("Selected %q", got)
	}
	p.Press("id:clean")
	p.WaitFor("id:confirm", wait)
	if got := p.Find("id:confirm-projects").Text; got != "Projects: shop, tool" {
		t.Errorf("projects %q", got)
	}
	if got := textOf(p.Find("id:confirm-line-0")); got != "•Permanently delete 3 items. They can't be recovered." {
		t.Errorf("line %q", got)
	}
	p.Press("id:confirm-cancel")
	p.WaitForGone("id:confirm", wait)
	p.Press("id:tab-tools")
	p.WaitFor("id:list-tools", wait)
	if got := p.Find("id:list-tools").Props.Label; got != "Tool caches" {
		t.Errorf("list %q", got)
	}
	if got := p.stat("Selected"); got != "2 items" {
		t.Errorf("Selected %q", got)
	}
}
