package devjunk_test

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"spruce/apps/spruce/internal/engine/cleanup"
	engdev "spruce/apps/spruce/internal/engine/devjunk"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/ui/cleanflow"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/pages/devjunk"
)

// modelCategory is devJunk.test.ts's category: one item of 100 B per name.
func modelCategory(id string, kind cleanup.CategoryKind, deletion cleanup.DeletionMode, items ...string) cleanup.Category {
	c := cleanup.Category{ID: id, Title: msg.Raw(id), Icon: "cache", Kind: kind, Deletion: deletion, Size: int64(len(items)) * 100}
	for _, i := range items {
		c.Items = append(c.Items, cleanup.Item{ID: i, Path: "/x/" + i, Size: 100})
	}
	return c
}

// modelCategories are devJunk.test.ts's CATEGORIES.
func modelCategories() []cleanup.Category {
	npm := modelCategory("tool-npm", cleanup.KindDevCache, cleanup.DeletePermanent, "npm")
	npm.Command = "npm cache clean --force"
	return []cleanup.Category{
		npm,
		modelCategory("tool-xcode-device-support", cleanup.KindDevCache, cleanup.DeletePermanent, "ios16", "ios17"),
		modelCategory("tool-xcode-archives", cleanup.KindDevCache, cleanup.DeleteTrash, "arch"),
		modelCategory("artifact-node-modules", cleanup.KindProjectArtifact, cleanup.DeletePermanent, "nm-old", "nm-new"),
		modelCategory("artifact-node-modules-trash", cleanup.KindProjectArtifact, cleanup.DeleteTrash, "nm-docs"),
	}
}

// selectionFromIDs checks exactly the items whose IDs are in ids, which may check a category in part.
func selectionFromIDs(categories []cleanup.Category, ids ...string) cleanflow.Selection {
	sel := cleanflow.Selection{}
	for _, c := range categories {
		for _, it := range c.Items {
			if slices.Contains(ids, it.ID) {
				if sel[c.ID] == nil {
					sel[c.ID] = map[string]struct{}{}
				}
				sel[c.ID][it.ID] = struct{}{}
			}
		}
	}
	return sel
}

func ids(categories []cleanup.Category) []string {
	out := make([]string, len(categories))
	for i, c := range categories {
		out[i] = c.ID
	}
	return out
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Ported from devJunk.test.ts: puts tool caches and project build output apart.
func TestSplitGroups(t *testing.T) {
	tools, projects := devjunk.SplitGroups(modelCategories())
	if got := ids(tools); !reflect.DeepEqual(got, []string{"tool-npm", "tool-xcode-device-support", "tool-xcode-archives"}) {
		t.Errorf("tools %v", got)
	}
	if got := ids(projects); !reflect.DeepEqual(got, []string{"artifact-node-modules", "artifact-node-modules-trash"}) {
		t.Errorf("projects %v", got)
	}
}

// Ported from devJunk.test.ts: withinGroup changes one section and keeps the other's checks.
func TestWithinGroup(t *testing.T) {
	cats := modelCategories()
	tools, projects := devjunk.SplitGroups(cats)
	all := selectionFromIDs(cats, "npm", "nm-old")
	// 全不选 in the projects list sends the empty selection.
	next := cleanflow.WithinGroup(all, projects, cleanflow.NothingSelected)
	if got := keys(next); !reflect.DeepEqual(got, []string{"tool-npm"}) {
		t.Errorf("after 全不选 %v", got)
	}
	// 全选 in the tools list sends only the tools.
	again := cleanflow.WithinGroup(all, tools, cleanflow.SelectAll(cleanflow.NothingSelected, tools))
	want := []string{"artifact-node-modules", "tool-npm", "tool-xcode-archives", "tool-xcode-device-support"}
	if got := keys(again); !reflect.DeepEqual(got, want) {
		t.Errorf("after 全选 %v", got)
	}
	if got := keys(again["artifact-node-modules"]); !reflect.DeepEqual(got, []string{"nm-old"}) {
		t.Errorf("node_modules %v", got)
	}
}

// The plan of 项目 has a line per project, which names the folders that go, apart by what happens to them.
func TestProjectPlan(t *testing.T) {
	trash := modelCategory("nm-trash", cleanup.KindProjectArtifact, cleanup.DeleteTrash, "c")
	cats := []cleanup.Category{
		modelCategory("nm", cleanup.KindProjectArtifact, cleanup.DeletePermanent, "a", "b"),
		modelCategory("next", cleanup.KindProjectArtifact, cleanup.DeletePermanent, "d"), trash,
	}
	project := func(path string, refs ...engdev.ProjectItem) engdev.Project {
		return engdev.Project{ID: path, Path: path, Items: refs}
	}
	a := project("/w/a", engdev.ProjectItem{CategoryID: "nm", ItemID: "a"}, engdev.ProjectItem{CategoryID: "next", ItemID: "d"}, engdev.ProjectItem{CategoryID: "nm-trash", ItemID: "c"})
	b := project("/w/b", engdev.ProjectItem{CategoryID: "nm", ItemID: "b"})
	base := func(c, i int) string { return format.BaseName(cats[c].Items[i].Path) }
	got := devjunk.ProjectPlan([]engdev.Project{a, b}, cats, cleanflow.Selection{"nm": {"a": {}}, "next": {"d": {}}, "nm-trash": {"c": {}}})
	want := cleanflow.Plan{
		Permanent: []cleanflow.PlanLine{{ID: "/w/a", Name: "a", Detail: base(0, 0) + " · " + base(1, 0), Count: 2, Bytes: 200}},
		Trash:     []cleanflow.PlanLine{{ID: "/w/a", Name: "a", Detail: base(2, 0), Count: 1, Bytes: 100}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("plan %+v", got)
	}
}

// A project's own list leaves its name out of the notes and keeps the rest.
func TestWithoutLabel(t *testing.T) {
	name, recent, dirty := msg.Raw("shop"), msg.Raw("最近有改动"), msg.Raw("有未提交的改动")
	join := func(a, b msg.Msg) msg.Msg { return msg.New("cleaners.notes", msg.Args{"first": a, "second": b}) }
	for _, c := range []struct{ note, want msg.Msg }{
		{name, msg.Msg{}}, {join(name, recent), recent}, {join(join(name, recent), dirty), join(recent, dirty)}, {recent, recent}, {msg.Msg{}, msg.Msg{}},
	} {
		if got := devjunk.WithoutLabel(cleanup.Item{Label: "shop", Note: c.note}).Note; !got.Equal(c.want) {
			t.Errorf("%v: %v, want %v", c.note, got, c.want)
		}
	}
}

func TestOverlaySub(t *testing.T) {
	if got := devjunk.OverlaySub("zh-Hans", cleanflow.Plan{Commands: []cleanflow.PlanLine{{Count: 3, Command: "npm cache clean --force"}}}); got != "共 3 项；停止后，正在运行的命令会先完成" {
		t.Errorf("with a command %q", got)
	}
	if got := devjunk.OverlaySub("zh-Hans", cleanflow.Plan{Trash: []cleanflow.PlanLine{{Count: 2}}}); got != "共 2 项" {
		t.Errorf("without %q", got)
	}
}

func TestDeniedNotice(t *testing.T) {
	if got := devjunk.DeniedNotice("zh-Hans", 0); got != "" {
		t.Errorf("none denied: %q", got)
	}
	if got := devjunk.DeniedNotice("zh-Hans", 2); got != "有 2 个位置没有权限读取，结果可能不完整。" {
		t.Errorf("two denied: %q", got)
	}
}

// projectScan is build output of four projects, as a merged scan holds it: clean and idle, dirty (held), unknown, and one whose output holds tracked files (held), the first two with two folders.
func projectScan(now time.Time) cleanup.ScanResult {
	art := func(project, name string, size int64, git cleanup.GitState, hold string, idle time.Duration) cleanup.Item {
		p := project + "/" + name
		return cleanup.Item{ID: cleanup.ItemID(p), Path: p, Size: size, ModTime: now.Add(-idle), Project: project, Git: git, Hold: msg.Raw(hold), Selected: hold == "" && git != cleanup.GitUnknown,
			Note: msg.Raw(projectNote(project)), Label: projectNote(project)}
	}
	day := 24 * time.Hour
	nm := cleanup.Category{ID: "dev-junk:artifact-node-modules", Source: "dev-junk", Title: msg.Raw("node_modules"), Kind: cleanup.KindProjectArtifact, Deletion: cleanup.DeletePermanent, Items: []cleanup.Item{
		art("/w/shop", "node_modules", 500, cleanup.GitClean, "", 100*day),
		art("/w/blog", "node_modules", 400, cleanup.GitDirty, "项目有未提交的改动", 100*day),
		art("/w/tool", "node_modules", 300, cleanup.GitUnknown, "", 5*day),
		art("/w/lib", "node_modules", 50, cleanup.GitClean, "构建产物文件夹里有纳入版本控制的文件", 200*day),
	}}
	next := cleanup.Category{ID: "dev-junk:artifact-next", Source: "dev-junk", Title: msg.Raw(".next"), Kind: cleanup.KindProjectArtifact, Deletion: cleanup.DeletePermanent, Items: []cleanup.Item{
		art("/w/shop", ".next", 200, cleanup.GitClean, "", 100*day),
		art("/w/blog", ".next", 100, cleanup.GitDirty, "项目有未提交的改动", 100*day),
	}}
	return cleanup.NewResult([]cleanup.Category{nm, next}, now)
}

func projectNote(project string) string {
	if project == "/w/lib" {
		return "packages/lib"
	}
	return project[len("/w/"):]
}

// The 项目 helpers: filters, the Git line, why a project is held, its check state, and checking projects never checks held output.
func TestProjects(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	res := projectScan(now)
	ps := engdev.GroupProjects(res)
	byPath := map[string]engdev.Project{}
	for _, p := range ps {
		byPath[p.Path] = p
	}
	names := func(list []engdev.Project) []string {
		var out []string
		for _, p := range list {
			out = append(out, p.Path)
		}
		return out
	}
	if got := names(devjunk.FilterProjects(ps, devjunk.FilterAll, 30, now)); !reflect.DeepEqual(got, []string{"/w/shop", "/w/blog", "/w/tool", "/w/lib"}) {
		t.Errorf("all %v", got)
	}
	if got := names(devjunk.FilterProjects(ps, devjunk.FilterIdle, 30, now)); !reflect.DeepEqual(got, []string{"/w/shop", "/w/blog", "/w/lib"}) {
		t.Errorf("idle %v", got)
	}
	if got := names(devjunk.FilterProjects(ps, devjunk.FilterDirty, 30, now)); !reflect.DeepEqual(got, []string{"/w/blog"}) {
		t.Errorf("dirty %v", got)
	}
	if devjunk.IdleLabel("zh-Hans", 30) != "闲置超过 30 天" || devjunk.Idle(engdev.Project{}, 0, now) {
		t.Error("idle label or a project without activity")
	}
	for path, want := range map[string]devjunk.GitLabel{
		"/w/shop": {}, "/w/blog": {Text: "有未提交的改动", Badge: true}, "/w/tool": {Text: "无法确定 Git 状态"}, "/w/lib": {Text: "构建产物里有纳入版本控制的文件"},
	} {
		if got := devjunk.GitLabelOf("zh-Hans", byPath[path]); got != want {
			t.Errorf("%s git %+v", path, got)
		}
	}
	if got := devjunk.GitLabelOf("zh-Hans", engdev.Project{Git: cleanup.GitNone}); got.Text != "不是 Git 仓库" {
		t.Errorf("none %+v", got)
	}
	if devjunk.HoldTip("zh-Hans", byPath["/w/blog"]) != "有未提交的改动。提交或丢弃改动后才能清理。" ||
		devjunk.HoldTip("zh-Hans", byPath["/w/lib"]) != "构建产物文件夹里有纳入版本控制的文件，删除后仓库会出现改动。" || devjunk.HoldTip("zh-Hans", byPath["/w/tool"]) != "" {
		t.Error("hold tips")
	}
	arts := devjunk.ArtifactsByProject(ps, res.Categories)
	for _, p := range ps {
		if got, want := arts[p.ID], devjunk.ProjectItems(p, res.Categories); !reflect.DeepEqual(got, want) {
			t.Errorf("%s artifacts %+v, want %+v", p.Path, got, want)
		}
	}
	of := func(path string) []devjunk.ProjectArtifact { return arts[byPath[path].ID] }
	if devjunk.Checkable(byPath["/w/blog"], of("/w/blog")) || !devjunk.Checkable(byPath["/w/tool"], of("/w/tool")) {
		t.Error("checkable")
	}

	sel := cleanflow.DefaultSelection(res.Categories)
	if devjunk.ProjectState(of("/w/shop"), sel) != cleanflow.CheckAll || devjunk.ProjectState(of("/w/tool"), sel) != cleanflow.CheckNone {
		t.Error("default states")
	}
	if devjunk.SelectedProjects(ps, sel) != 1 {
		t.Errorf("selected %d", devjunk.SelectedProjects(ps, sel))
	}
	all := devjunk.SetProjects(sel, ps, res.Categories, true)
	if devjunk.SelectedProjects(ps, all) != 2 || devjunk.ProjectState(of("/w/blog"), all) != cleanflow.CheckNone {
		t.Errorf("checking every project checked held output: %v", all)
	}
	part := cleanflow.SetItem(all, res.Categories[1], cleanup.ItemID("/w/shop/.next"), false)
	if devjunk.ProjectState(of("/w/shop"), part) != cleanflow.CheckSome {
		t.Error("part of a project")
	}
	if got := devjunk.SetProjects(all, ps, res.Categories, false); len(got) != 0 {
		t.Errorf("unchecking every project %v", got)
	}
	if got := devjunk.ProjectSub(byPath["/w/shop"]); got != "node_modules · .next" {
		t.Errorf("sub %q", got)
	}
	if got := devjunk.ProjectSub(byPath["/w/lib"]); got != "packages/lib · node_modules" {
		t.Errorf("sub of a nested project %q", got)
	}
	if got := devjunk.ProjectItems(byPath["/w/shop"], res.Categories[:1]); len(got) != 1 || got[0].Item.Path != "/w/shop/node_modules" {
		t.Errorf("items %+v", got)
	}
}

// ArtifactsOf keeps only the build output of the projects given.
func TestArtifactsOf(t *testing.T) {
	cats := []cleanup.Category{
		modelCategory("nm", cleanup.KindProjectArtifact, cleanup.DeletePermanent, "a", "b", "c"),
		modelCategory("next", cleanup.KindProjectArtifact, cleanup.DeletePermanent, "d"),
	}
	project := func(path string, refs ...engdev.ProjectItem) engdev.Project {
		return engdev.Project{ID: path, Path: path, Items: refs}
	}
	a := project("/w/a", engdev.ProjectItem{CategoryID: "nm", ItemID: "a"}, engdev.ProjectItem{CategoryID: "next", ItemID: "d"})
	b := project("/w/b", engdev.ProjectItem{CategoryID: "nm", ItemID: "b"})
	got := devjunk.ArtifactsOf([]engdev.Project{b}, cats)
	if len(got) != 1 || got[0].ID != "nm" || len(got[0].Items) != 1 || got[0].Items[0].ID != "b" || got[0].Size != 100 {
		t.Errorf("artifacts of b %+v", got)
	}
	if got := devjunk.ArtifactsOf([]engdev.Project{a, b}, cats); len(got) != 2 || len(got[0].Items) != 2 {
		t.Errorf("artifacts of a and b %+v", got)
	}
}

// 最近活动 puts the most recently active first and a project of unknown activity last; ties keep the larger first, as 大小 does.
func TestSortProjects(t *testing.T) {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	ps := []engdev.Project{{ID: "big", LastActive: at}, {ID: "unknown"}, {ID: "tie", LastActive: at}, {ID: "recent", LastActive: at.Add(time.Hour)}}
	ids := func(ps []engdev.Project) []string {
		out := make([]string, len(ps))
		for i, p := range ps {
			out[i] = p.ID
		}
		return out
	}
	if got := ids(devjunk.SortProjects(ps, devjunk.SortSize)); !slices.Equal(got, []string{"big", "unknown", "tie", "recent"}) {
		t.Errorf("by size %v", got)
	}
	if got := ids(devjunk.SortProjects(ps, devjunk.SortActive)); !slices.Equal(got, []string{"recent", "big", "tie", "unknown"}) {
		t.Errorf("by activity %v", got)
	}
	if ps[0].ID != "big" {
		t.Error("sorting changed the check's projects")
	}
}
