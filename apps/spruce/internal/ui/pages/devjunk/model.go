package devjunk

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"spruce/apps/spruce/internal/engine/cleanup"
	engdev "spruce/apps/spruce/internal/engine/devjunk"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/ui/cleanflow"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/pages/devjunk/locales"
)

// SplitGroups splits a scan into the page's two sections: the tool caches (every kind but KindProjectArtifact) and the build output found in projects (KindProjectArtifact), each in scan order.
func SplitGroups(categories []cleanup.Category) (tools, projects []cleanup.Category) {
	for _, c := range categories {
		if c.Kind == cleanup.KindProjectArtifact {
			projects = append(projects, c)
		} else {
			tools = append(tools, c)
		}
	}
	return tools, projects
}

// ProjectPlan is the checked build output of projects in categories by what happens to it, a line per project that names the folders that go.
func ProjectPlan(projects []engdev.Project, categories []cleanup.Category, sel cleanflow.Selection) cleanflow.Plan {
	var plan cleanflow.Plan
	idx := artifactIndex(categories)
	for _, p := range projects {
		var permanent, trash cleanflow.PlanLine
		for _, a := range idx.of(p) {
			if !sel.Has(a.Category.ID, a.Item.ID) {
				continue
			}
			line := &permanent
			if a.Category.Deletion == cleanup.DeleteTrash {
				line = &trash
			}
			if line.Count > 0 {
				line.Detail += " · "
			}
			line.Detail += format.BaseName(a.Item.Path)
			line.Count++
			line.Bytes += a.Item.Size
		}
		permanent.ID, permanent.Name = p.ID, filepath.Base(p.Path)
		trash.ID, trash.Name = permanent.ID, permanent.Name
		if permanent.Count > 0 {
			plan.Permanent = append(plan.Permanent, permanent)
		}
		if trash.Count > 0 {
			plan.Trash = append(plan.Trash, trash)
		}
	}
	return plan
}

// OverlaySub is the line under the cleaning overlay's title in lang: the count, and when a command runs, that stopping lets it finish first.
func OverlaySub(lang string, p cleanflow.Plan) string {
	if len(p.Commands) > 0 {
		return locales.In(lang).OverlayItemsCommand(p.Count())
	}
	return locales.In(lang).OverlayItems(p.Count())
}

// DeniedNotice is the warning in lang above the results, or above the empty state, when the scan could not read denied places; empty when it read them all.
func DeniedNotice(lang string, denied int64) string {
	if denied <= 0 {
		return ""
	}
	return locales.In(lang).Denied(int(denied))
}

// ProjectFilter is a chip of the 项目 tab.
type ProjectFilter string

const (
	FilterAll   ProjectFilter = "all"
	FilterIdle  ProjectFilter = "idle"
	FilterDirty ProjectFilter = "dirty"
)

// IdleLabel is the 闲置 chip in lang for projects idle at least days days.
func IdleLabel(lang string, days int) string { return locales.In(lang).FilterIdle(days) }

// Idle reports whether p was last active at least days days before now; a project whose activity is unknown is not.
func Idle(p engdev.Project, days int, now time.Time) bool {
	return !p.LastActive.IsZero() && now.Sub(p.LastActive) >= time.Duration(days)*24*time.Hour
}

// FilterProjects keeps the projects of the filter f, in their order (largest first).
func FilterProjects(projects []engdev.Project, f ProjectFilter, days int, now time.Time) []engdev.Project {
	out := []engdev.Project{}
	for _, p := range projects {
		switch {
		case f == FilterIdle && !Idle(p, days, now):
		case f == FilterDirty && p.Git != cleanup.GitDirty:
		default:
			out = append(out, p)
		}
	}
	return out
}

// ProjectSort is the order of the 项目 tab.
type ProjectSort string

const (
	SortSize   ProjectSort = "size"
	SortActive ProjectSort = "active"
)

// SortProjects orders projects (largest first, as the check groups them) by s: as they are for SortSize, by last activity, most recent first, for SortActive, a project whose activity is unknown last and ties kept largest first.
func SortProjects(projects []engdev.Project, s ProjectSort) []engdev.Project {
	if s != SortActive {
		return projects
	}
	out := slices.Clone(projects)
	slices.SortStableFunc(out, func(a, b engdev.Project) int { return b.LastActive.Compare(a.LastActive) })
	return out
}

// GitLabel is a project row's Git status: nothing for a clean project, a warning badge for uncommitted changes, otherwise a quiet line.
type GitLabel struct {
	Text  string
	Badge bool
}

// GitLabelOf words p's Git status in lang; a project held for tracked files in its build output says so.
func GitLabelOf(lang string, p engdev.Project) GitLabel {
	m := locales.In(lang)
	switch {
	case p.Git == cleanup.GitDirty:
		return GitLabel{Text: m.GitDirty(), Badge: true}
	case !p.Hold.IsZero():
		return GitLabel{Text: m.GitTracked()}
	case p.Git == cleanup.GitUnknown:
		return GitLabel{Text: m.GitUnknown()}
	case p.Git == cleanup.GitNone:
		return GitLabel{Text: m.GitNone()}
	}
	return GitLabel{}
}

// HoldTip is why, in lang, a held project cannot be checked, "" for one that can.
func HoldTip(lang string, p engdev.Project) string {
	switch {
	case p.Hold.IsZero():
		return ""
	case p.Git == cleanup.GitDirty:
		return locales.In(lang).HoldDirty()
	}
	return locales.In(lang).HoldTracked()
}

// ProjectItems are the build output items of p in categories (a merged scan's), in p's order, each with its category; items no longer there are left out.
func ProjectItems(p engdev.Project, categories []cleanup.Category) []ProjectArtifact {
	return artifactIndex(categories).of(p)
}

// ArtifactsByProject is ProjectItems of each of projects, by project ID, from one look through categories: what the 项目 rows read, so each row's state takes only its own project's items.
func ArtifactsByProject(projects []engdev.Project, categories []cleanup.Category) map[string][]ProjectArtifact {
	idx := artifactIndex(categories)
	out := make(map[string][]ProjectArtifact, len(projects))
	for _, p := range projects {
		out[p.ID] = idx.of(p)
	}
	return out
}

// artifacts is categories' items by category ID and item ID, with their category.
type artifacts map[[2]string]ProjectArtifact

func artifactIndex(categories []cleanup.Category) artifacts {
	idx := artifacts{}
	for _, c := range categories {
		for _, it := range c.Items {
			idx[[2]string{c.ID, it.ID}] = ProjectArtifact{Category: c, Item: it}
		}
	}
	return idx
}

// of are p's items in idx, in p's order.
func (idx artifacts) of(p engdev.Project) []ProjectArtifact {
	var out []ProjectArtifact
	for _, ref := range p.Items {
		if a, ok := idx[[2]string{ref.CategoryID, ref.ItemID}]; ok {
			out = append(out, a)
		}
	}
	return out
}

// ProjectArtifact is one build output folder of a project with the category it is in.
type ProjectArtifact struct {
	Category cleanup.Category
	Item     cleanup.Item
}

// WithoutLabel is it for the list of its own project: its note without the project's name (cleanup.Item.Label), which the engine puts first and the row over the list already says.
func WithoutLabel(it cleanup.Item) cleanup.Item {
	it.Note = noteWithout(it.Note, msg.Raw(it.Label))
	return it
}

// noteWithout is the note n, which joins notes in pairs (cleaners.notes), without first when that is where it starts.
func noteWithout(n, first msg.Msg) msg.Msg {
	if n.Equal(first) {
		return msg.Msg{}
	}
	head, ok := n.Args["first"].(msg.Msg)
	second, ok2 := n.Args["second"].(msg.Msg)
	if !ok || !ok2 {
		return n
	}
	if head = noteWithout(head, first); head.IsZero() {
		return second
	}
	return msg.New(n.Key, msg.Args{"first": head, "second": second})
}

// ProjectState is how much of a project's build output arts (ProjectItems) that may be checked is checked; a project with nothing that may be is CheckNone.
func ProjectState(arts []ProjectArtifact, sel cleanflow.Selection) cleanflow.CheckState {
	n, all := 0, 0
	for _, a := range arts {
		if !a.Item.Hold.IsZero() {
			continue
		}
		all++
		if sel.Has(a.Category.ID, a.Item.ID) {
			n++
		}
	}
	switch {
	case n == 0 || all == 0:
		return cleanflow.CheckNone
	case n == all:
		return cleanflow.CheckAll
	}
	return cleanflow.CheckSome
}

// Checkable reports whether any of p's build output arts (ProjectItems) may be checked.
func Checkable(p engdev.Project, arts []ProjectArtifact) bool {
	if !p.Hold.IsZero() {
		return false
	}
	for _, a := range arts {
		if a.Item.Hold.IsZero() {
			return true
		}
	}
	return false
}

// SetProjects checks or unchecks the build output of projects; held items stay unchecked.
func SetProjects(sel cleanflow.Selection, projects []engdev.Project, categories []cleanup.Category, on bool) cleanflow.Selection {
	for _, p := range projects {
		if on && !p.Hold.IsZero() {
			continue
		}
		for _, a := range ProjectItems(p, categories) {
			sel = cleanflow.SetItem(sel, a.Category, a.Item.ID, on)
		}
	}
	return sel
}

// ArtifactsOf is categories with only the build output of projects, in scan order, leaving out categories with none: what the 项目 tab shows under its filter, so its totals and its clean never reach a project the filter hides.
func ArtifactsOf(projects []engdev.Project, categories []cleanup.Category) []cleanup.Category {
	refs := map[string]map[string]bool{}
	for _, p := range projects {
		for _, ref := range p.Items {
			if refs[ref.CategoryID] == nil {
				refs[ref.CategoryID] = map[string]bool{}
			}
			refs[ref.CategoryID][ref.ItemID] = true
		}
	}
	var out []cleanup.Category
	for _, c := range categories {
		ids := refs[c.ID]
		if len(ids) == 0 {
			continue
		}
		cat := c
		cat.Items, cat.Size = nil, 0
		for _, it := range c.Items {
			if ids[it.ID] {
				cat.Items = append(cat.Items, it)
				cat.Size += it.Size
			}
		}
		if len(cat.Items) > 0 {
			out = append(out, cat)
		}
	}
	return out
}

// SelectedProjects counts the projects with any build output checked.
func SelectedProjects(projects []engdev.Project, sel cleanflow.Selection) int {
	n := 0
	for _, p := range projects {
		for _, ref := range p.Items {
			if sel.Has(ref.CategoryID, ref.ItemID) {
				n++
				break
			}
		}
	}
	return n
}

// ProjectSub is the line under a project's name: its path under its root when that says more than the name, and its kinds of build output.
func ProjectSub(p engdev.Project) string {
	var parts []string
	if p.Label != "" && p.Label != filepath.Base(p.Path) {
		parts = append(parts, p.Label)
	}
	if len(p.Kinds) > 0 {
		parts = append(parts, strings.Join(p.Kinds, " · "))
	}
	return strings.Join(parts, " · ")
}
