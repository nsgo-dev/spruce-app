package devjunk_test

import (
	"runtime"
	"testing"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"spruce/apps/spruce/internal/engine/cleanup"
	engdev "spruce/apps/spruce/internal/engine/devjunk"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/ui/cleanflow"
	"spruce/apps/spruce/internal/ui/nav"
	"spruce/apps/spruce/internal/ui/pages/devjunk"
)

// Stopping a clean with a command lets it finish first, in English.
func TestOverlaySubInEnglish(t *testing.T) {
	command := cleanflow.Plan{Commands: []cleanflow.PlanLine{{Count: 1, Command: "npm cache clean --force"}}}
	if got := devjunk.OverlaySub("en", command); got != "1 item. If you stop, the command that is running finishes first." {
		t.Errorf("overlay with a command %q", got)
	}
	if got := devjunk.OverlaySub("en", cleanflow.Plan{Trash: []cleanflow.PlanLine{{Count: 2}}}); got != "2 items" {
		t.Errorf("overlay %q", got)
	}
}

// Why a project cannot be checked, and its Git status, in English.
func TestProjectTextsInEnglish(t *testing.T) {
	dirty, tracked := engdev.Project{Git: cleanup.GitDirty, Hold: msg.Raw("x")}, engdev.Project{Git: cleanup.GitClean, Hold: msg.Raw("x")}
	for got, want := range map[string]string{
		devjunk.HoldTip("en", dirty):           "This project has uncommitted changes. Commit or discard them before you clean it.",
		devjunk.HoldTip("en", tracked):         "The build output folders have files under version control. Deleting them would leave changes in the repository.",
		devjunk.GitLabelOf("en", dirty).Text:   "Uncommitted changes",
		devjunk.GitLabelOf("en", tracked).Text: "Tracked files in build output",
		devjunk.IdleLabel("en", 1):             "Idle for more than 1 day",
		devjunk.IdleLabel("en", 30):            "Idle for more than 30 days",
		devjunk.DeniedNotice("en", 1):          "Spruce doesn't have permission to read 1 location, so the results may be incomplete.",
		devjunk.DeniedNotice("en", 2):          "Spruce doesn't have permission to read 2 locations, so the results may be incomplete.",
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
	if got := p.Find("id:plan-message").Text; got != "This will clean up 3 items, 10 KB in total. Once deleted, they can't be recovered." {
		t.Errorf("message %q", got)
	}
	p.Find("role:region Delete permanently >> text:shop")
	p.Find("role:region Delete permanently >> text:tool")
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
