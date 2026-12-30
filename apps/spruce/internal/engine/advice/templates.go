package advice

import (
	"path/filepath"
	"slices"
	"strings"

	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/msg"
)

// Card IDs that are not "tool-<id>".
const (
	IDInstallers          = "installers"
	IDIncompleteDownloads = "incomplete-downloads"
	IDAppCaches           = "app-caches"
	IDBrowserCaches       = "browser-caches"
	IDLogs                = "logs"
	IDTempFiles           = "temp-files"
	IDDerivedData         = "tool-xcode-derived-data"
	IDDeviceSupport       = "tool-xcode-device-support"
	IDSimulators          = "tool-xcode-simulators"
	IDProjectsIdle        = "projects-idle"
	IDSmall               = "small"
)

// Sources of a merged scan: the prefix of its category IDs.
const (
	SourceSystemJunk = "system-junk"
	SourceDevJunk    = "dev-junk"
	SourceInstallers = "installers"
)

// Prefixes of the merged category IDs of tool caches and of build output.
const (
	toolPrefix     = SourceDevJunk + ":tool-"
	artifactPrefix = SourceDevJunk + ":artifact-"
)

// template is how one card is worded: its ID, the automatic rule that covers it and build, which fills in the title, reason and consequence of c.
type template struct {
	id    string
	rule  string
	build func(c *card, in Inputs)
}

// fixed are the templates of the categories with a card of their own, by merged category ID.
var fixed = map[string]*template{}

func init() {
	installers := &template{id: IDInstallers, rule: "installers", build: buildInstallers}
	for _, id := range []string{"disk-images", "installer-packages", "archives", "system-images"} {
		fixed[SourceInstallers+":"+id] = installers
	}
	fixed[SourceSystemJunk+":incomplete-downloads"] = &template{id: IDIncompleteDownloads, rule: "incomplete-downloads", build: buildIncomplete}
	fixed[SourceSystemJunk+":app-caches"] = &template{id: IDAppCaches, rule: "app-caches", build: buildAppCaches}
	fixed[SourceSystemJunk+":browser-caches"] = &template{id: IDBrowserCaches, build: buildBrowserCaches}
	logs := &template{id: IDLogs, build: buildLogs}
	for _, id := range []string{"logs", "crash-reports", "error-reports"} {
		fixed[SourceSystemJunk+":"+id] = logs
	}
	fixed[SourceSystemJunk+":temp-files"] = &template{id: IDTempFiles, build: buildTempFiles}
	fixed[toolPrefix+"xcode-derived-data"] = &template{id: IDDerivedData, build: buildDerivedData}
	fixed[toolPrefix+"xcode-device-support"] = &template{id: IDDeviceSupport, build: buildDeviceSupport}
	fixed[toolPrefix+"xcode-simulators"] = &template{id: IDSimulators, build: buildSimulators}
}

// projectsIdle covers every kind of build output, the Trash variants included.
var projectsIdle = &template{id: IDProjectsIdle, rule: "build-output", build: buildProjects}

// small is the card of the categories too small for one of their own.
var small = &template{id: IDSmall, build: buildSmall}

// templateFor returns the card ID and template of a merged category ID; nil for a category no card covers (the Trash itself, apps' caches while they run, recent installers …).
func templateFor(categoryID string) (string, *template) {
	if t := fixed[categoryID]; t != nil {
		return t.id, t
	}
	if strings.HasPrefix(categoryID, artifactPrefix) {
		return projectsIdle.id, projectsIdle
	}
	if id, ok := strings.CutPrefix(categoryID, toolPrefix); ok && id != "" {
		return "tool-" + id, &template{id: "tool-" + id, build: buildTool}
	}
	return "", nil
}

// movesToTrash is the consequence of moving to the Trash: undone with 放回原处 on macOS, restored from the Recycle Bin by hand on Windows.
func movesToTrash(in Inputs) msg.Msg {
	if in.Windows {
		return msg.New("advice.movesToTrashWindows", nil)
	}
	return msg.New("advice.movesToTrashMac", nil)
}

// deletes words a card whose items are deleted for good: effect is what that does, no text for nothing to say.
func (c *card) deletes(effect msg.Msg) {
	c.rec.Consequence, c.rec.Effect = msg.New("advice.deletes", nil), effect
	if !effect.IsZero() {
		c.rec.Consequence = msg.New("advice.deletesEffect", msg.Args{"effect": effect})
	}
}

// trash is the "trash" argument of a message: the Trash of in's platform, which engmsg would otherwise fill in for the one it runs on.
func trash(in Inputs) msg.Msg {
	if in.Windows {
		return msg.New("advice.trashWindows", nil)
	}
	return msg.New("advice.trashMac", nil)
}

func buildInstallers(c *card, in Inputs) {
	downloads := in.Downloads
	if downloads == "" && in.Home != "" {
		downloads = filepath.Join(in.Home, "Downloads")
	}
	inDownloads, matched := downloads != "", in.InstalledApps != nil
	for _, p := range c.items {
		inDownloads = inDownloads && within(p.item.Path, downloads)
		matched = matched && MatchInstalled(filepath.Base(p.item.Path), in.InstalledApps)
	}
	c.rec.Title = msg.New("advice.installersTitle", nil)
	if inDownloads {
		c.rec.Title = msg.New("advice.installersInDownloadsTitle", nil)
	}
	args := msg.Args{"n": len(c.items)}
	folders := installerFolders(c, in, downloads)
	if len(folders) > 0 {
		args["folders"] = folders
	}
	switch {
	case matched && len(folders) > 0:
		c.rec.Reason = msg.New("advice.installersInstalledIn", args)
	case matched:
		c.rec.Reason = msg.New("advice.installersInstalled", args)
	case len(folders) > 0:
		c.rec.Reason = msg.New("advice.installersOldIn", args)
	default:
		c.rec.Reason = msg.New("advice.installersOld", args)
	}
	c.rec.Consequence = movesToTrash(in)
}

// installerFolders names the folders the card's items are in: the installer root holding each (the innermost), else its own folder; 下载, 桌面 and 文稿 by those names in the reader's language, others by their folder name; in the order of the roots.
func installerFolders(c *card, in Inputs, downloads string) []msg.Msg {
	var roots []string
	for _, p := range c.items {
		root := ""
		for _, r := range in.InstallerRoots {
			if within(p.item.Path, r) && len(r) > len(root) {
				root = r
			}
		}
		if root == "" {
			root = filepath.Dir(p.item.Path)
		}
		root = filepath.Clean(root)
		if !slices.Contains(roots, root) {
			roots = append(roots, root)
		}
	}
	rank := func(r string) int {
		for i, ir := range in.InstallerRoots {
			if filepath.Clean(ir) == r {
				return i
			}
		}
		return len(in.InstallerRoots)
	}
	slices.SortStableFunc(roots, func(a, b string) int { return rank(a) - rank(b) })
	documents := msg.New("advice.folderDocumentsMac", nil)
	if in.Windows {
		documents = msg.New("advice.folderDocumentsWindows", nil)
	}
	var names []msg.Msg
	for _, r := range roots {
		name := msg.Raw(filepath.Base(r))
		switch {
		case downloads != "" && r == filepath.Clean(downloads):
			name = msg.New("advice.folderDownloads", nil)
		case in.Home != "" && r == filepath.Join(in.Home, "Desktop"):
			name = msg.New("advice.folderDesktop", nil)
		case in.Home != "" && r == filepath.Join(in.Home, "Documents"):
			name = documents
		}
		if !slices.ContainsFunc(names, name.Equal) {
			names = append(names, name)
		}
	}
	return names
}

func buildIncomplete(c *card, in Inputs) {
	c.rec.Title = msg.New("advice.incompleteTitle", nil)
	c.rec.Reason = msg.New("advice.incompleteReason", msg.Args{"n": len(c.items)})
	c.rec.Consequence = msg.New("advice.incompleteConsequence", msg.Args{"trash": trash(in)})
}

func buildAppCaches(c *card, _ Inputs) {
	c.rec.Title = msg.New("advice.appCachesTitle", nil)
	c.rec.Reason = msg.New("advice.appCachesReason", msg.Args{"n": len(c.items), "largest": filepath.Base(c.largest().Path)})
	c.deletes(msg.New("advice.appCachesEffect", nil))
}

func buildBrowserCaches(c *card, _ Inputs) {
	var names []msg.Msg
	for _, p := range c.items {
		if name := msg.Raw(p.item.Label); !name.IsZero() && !slices.ContainsFunc(names, name.Equal) {
			names = append(names, name)
		}
	}
	c.rec.Title = msg.New("advice.browserCachesTitle", nil)
	c.rec.Reason = msg.New("advice.browserCachesReasonAny", nil)
	if len(names) > 0 {
		c.rec.Reason = msg.New("advice.browserCachesReason", msg.Args{"browsers": names})
	}
	c.deletes(msg.New("advice.browserCachesEffect", nil))
}

func buildLogs(c *card, in Inputs) {
	c.rec.Title = msg.New("advice.logsTitleMac", nil)
	if in.Windows {
		c.rec.Title = msg.New("advice.logsTitleWindows", nil)
	}
	var oldest cleanup.Item
	for _, p := range c.items {
		if !p.item.ModTime.IsZero() && (oldest.ModTime.IsZero() || p.item.ModTime.Before(oldest.ModTime)) {
			oldest = p.item
		}
	}
	if oldest.ModTime.IsZero() {
		c.rec.Reason = msg.New("advice.logsReasonNoTime", msg.Args{"n": len(c.items)})
	} else {
		c.rec.Reason = msg.New("advice.logsReason", msg.Args{"n": len(c.items), "time": timeToken})
		c.rec.ReasonTime, c.rec.ReasonTimeKind = oldest.ModTime, TimeDate
	}
	c.deletes(msg.New("advice.logsEffect", nil))
}

func buildTempFiles(c *card, _ Inputs) {
	c.rec.Title = msg.New("advice.tempFilesTitle", nil)
	c.rec.Reason = msg.New("advice.tempFilesReason", msg.Args{"n": len(c.items)})
	c.deletes(msg.New("advice.tempFilesEffect", nil))
}

func buildDerivedData(c *card, in Inputs) {
	c.rec.Title = msg.New("advice.derivedDataTitle", nil)
	if d := days(in.Now, c.rec.Newest); d < 1 {
		c.rec.Reason = msg.New("advice.derivedDataReasonToday", nil)
	} else {
		c.rec.Reason = msg.New("advice.derivedDataReason", msg.Args{"days": d})
	}
	c.deletes(msg.New("advice.derivedDataEffect", nil))
}

func buildDeviceSupport(c *card, _ Inputs) {
	c.rec.Title = msg.New("advice.deviceSupportTitle", nil)
	c.rec.Reason = msg.New("advice.deviceSupportReason", msg.Args{"n": len(c.items)})
	c.deletes(msg.New("advice.deviceSupportEffect", nil))
}

func buildSimulators(c *card, _ Inputs) {
	c.rec.Title = msg.New("advice.simulatorsTitle", nil)
	note := c.items[0].item.Note
	note.Text = strings.TrimSpace(note.Text)
	if note.IsZero() {
		note = c.rec.Title
	}
	c.rec.Reason = msg.New("advice.simulatorsReason", msg.Args{"note": note})
	c.rec.Consequence = msg.New("advice.simulatorsConsequence", msg.Args{"command": "xcrun simctl delete unavailable"})
}

// buildTool words a tool cache: one cleaned by its command, or one whose entries are deleted.
func buildTool(c *card, in Inputs) {
	cat := c.cats[0]
	c.rec.Title = cat.Title
	if cat.Command != "" {
		if c.rec.ID == "tool-homebrew" {
			c.rec.Reason = msg.New("advice.homebrewReason", nil)
		} else {
			c.rec.Reason = msg.New("advice.toolCommandReason", msg.Args{"time": timeToken})
			c.rec.ReasonTime, c.rec.ReasonTimeKind = c.rec.Newest, TimeRelative
		}
		args := msg.Args{"command": cat.Command}
		if !cat.Effect.IsZero() {
			args["effect"] = cat.Effect
		}
		switch slower := c.rec.ID == "tool-go-build"; {
		case slower && !cat.Effect.IsZero():
			c.rec.Consequence = msg.New("advice.runsEffectSlowerBuild", args)
		case slower:
			c.rec.Consequence = msg.New("advice.runsSlowerBuild", args)
		case !cat.Effect.IsZero():
			c.rec.Consequence = msg.New("advice.runsEffect", args)
		default:
			c.rec.Consequence = msg.New("advice.runs", args)
		}
		return
	}
	c.rec.Reason = msg.New("advice.toolReason", msg.Args{"n": len(c.items), "time": timeToken})
	c.rec.ReasonTime, c.rec.ReasonTimeKind = c.rec.Newest, TimeRelative
	if cat.Deletion == cleanup.DeleteTrash {
		c.rec.Consequence = movesToTrash(in)
		return
	}
	c.deletes(cat.Effect)
}

func buildProjects(c *card, in Inputs) {
	sizes := map[string]int64{}
	var order []string
	idle := -1
	trashed := 0
	for _, p := range c.items {
		project := projectOf(p.item)
		if _, ok := sizes[project]; !ok {
			order = append(order, project)
		}
		sizes[project] += p.item.Size
		if !p.item.ModTime.IsZero() {
			if d := days(in.Now, p.item.ModTime); idle < 0 || d < idle {
				idle = d
			}
		}
		if p.cat.Deletion == cleanup.DeleteTrash {
			trashed++
		}
	}
	largest := order[0]
	for _, p := range order[1:] {
		if sizes[p] > sizes[largest] {
			largest = p
		}
	}
	c.rec.Title = msg.New("advice.projectsTitle", nil)
	if idle >= 1 {
		c.rec.Reason = msg.New("advice.projectsReasonIdle", msg.Args{"n": len(order), "days": idle, "largest": filepath.Base(largest)})
	} else {
		c.rec.Reason = msg.New("advice.projectsReason", msg.Args{"n": len(order), "largest": filepath.Base(largest)})
	}
	if n := c.dirtyProjects; n > 0 {
		c.rec.Reason2 = msg.New("advice.projectsDirty", msg.Args{"n": n})
	}
	switch {
	case trashed == 0:
		c.rec.Consequence = msg.New("advice.projectsConsequence", nil)
	case in.Windows:
		c.rec.Consequence = msg.New("advice.projectsConsequencePartlyWindows", msg.Args{"n": trashed})
	default:
		c.rec.Consequence = msg.New("advice.projectsConsequencePartlyMac", msg.Args{"n": trashed})
	}
}

// projectOf is the project of a build output item: Item.Project, or for a scan without it the folder that holds it.
func projectOf(it cleanup.Item) string {
	if it.Project != "" {
		return it.Project
	}
	return filepath.Dir(it.Path)
}

func buildSmall(c *card, in Inputs) {
	c.rec.Title = msg.New("advice.smallTitle", nil)
	c.rec.Reason = msg.New("advice.smallReason", msg.Args{"n": len(c.cats)})
	// Caches come back on demand; logs and crash reports do not.
	isLog := func(cat *cleanup.Category) bool { return cat.Kind == cleanup.KindLog }
	logs := slices.ContainsFunc(c.cats, isLog)
	onlyLogs := logs && !slices.ContainsFunc(c.cats, func(cat *cleanup.Category) bool { return !isLog(cat) })
	switch {
	case c.rec.Action == ActionTrash:
		c.rec.Consequence = movesToTrash(in)
	case c.rec.Action == ActionDelete && onlyLogs:
		c.deletes(msg.New("advice.logsEffect", nil))
	case c.rec.Action == ActionDelete && logs:
		c.deletes(msg.New("advice.smallLogsEffect", nil))
	case c.rec.Action == ActionDelete:
		c.deletes(msg.New("advice.smallCachesEffect", nil))
	case logs:
		c.rec.Consequence = msg.New("advice.smallMixedLogs", msg.Args{"trash": trash(in)})
	default:
		c.rec.Consequence = msg.New("advice.smallMixed", msg.Args{"trash": trash(in)})
	}
}
