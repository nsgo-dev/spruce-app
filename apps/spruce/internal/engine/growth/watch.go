package growth

import (
	"path/filepath"
	"strconv"
	"strings"

	"spruce/apps/spruce/internal/engine/msg"
)

// known is a watched location's friendly name and tile by Watch.ID; Diff names what grew from it, since snapshots keep only IDs and paths.
type known struct {
	label msg.Msg
	icon  string
	// children names some children of the location by folder name.
	children map[string]msg.Msg
	// appData marks the folders of other apps' data, read only with Full Disk Access.
	appData bool
}

// knownIDs are the watches DefaultWatches makes, by ID; a project root ("dev-root:<n>") is not among them.
var knownIDs = map[string]known{
	"library-caches":              {icon: "cache"},
	"library-application-support": {icon: "folder"},
	"library-developer": {icon: "xcode", children: map[string]msg.Msg{
		"Xcode": msg.Raw("Xcode"), "CoreSimulator": msg.New("cleaners.placeSimulators", nil),
	}},
	"xcode-derived-data":       {label: msg.New("cleaners.toolXcodeDerivedDataTitle", nil), icon: "xcode"},
	"library-containers":       {icon: "folder", appData: true},
	"library-group-containers": {icon: "folder", appData: true},
	"downloads":                {label: msg.New("cleaners.placeDownloads", nil), icon: "installer"},
	"desktop":                  {label: msg.New("cleaners.placeDesktop", nil), icon: "folder"},
	"documents":                {label: msg.New("cleaners.placeDocuments", nil), icon: "folder"},
	"movies":                   {label: msg.New("cleaners.placeMovies", nil), icon: "video"},
	"music":                    {label: msg.New("cleaners.placeMusic", nil), icon: "folder"},
	"pictures":                 {label: msg.New("cleaners.placePictures", nil), icon: "folder"},
	"trash":                    {label: msg.New("cleaners.placeTrash", nil), icon: "trash"},
	"npm":                      {label: msg.New("cleaners.toolNpmTitle", nil), icon: "node"},
	"cargo":                    {label: msg.Raw("Cargo"), icon: "package"},
	"go":                       {label: msg.Raw("Go"), icon: "package"},
	"gradle":                   {label: msg.Raw("Gradle"), icon: "package"},
	"maven":                    {label: msg.Raw("Maven"), icon: "package"},
	"nuget":                    {label: msg.Raw("NuGet"), icon: "package"},
	"local-appdata":            {icon: "folder"},
	"roaming-appdata":          {icon: "folder"},
	"temp":                     {label: msg.New("cleaners.tempFilesTitle", nil), icon: "temp"},
}

// devRootPrefix starts the ID of a project root's watch: "dev-root:0", "dev-root:1" …
const devRootPrefix = "dev-root:"

// describe returns the label and tile of the location id, or of its child named child ("" for the location itself). A child the table does not name has no label and the location's tile.
func describe(id, child string) (label msg.Msg, icon string) {
	k, ok := knownIDs[id]
	switch {
	case ok:
		icon = k.icon
	case strings.HasPrefix(id, devRootPrefix):
		icon = "build"
	default:
		icon = "folder"
	}
	if child == "" {
		return k.label, icon
	}
	return k.children[child], icon
}

// AppDataWatch reports whether w is a folder of other apps' data (~/Library/Containers, ~/Library/Group Containers), which Take reads only with Full Disk Access.
func AppDataWatch(w Watch) bool { return knownIDs[w.ID].appData }

// watch makes the Watch id of path, named from the table.
func watch(id, path string, children bool) Watch {
	label, icon := describe(id, "")
	return Watch{ID: id, Label: label, Icon: icon, Path: path, Children: children}
}

// DefaultWatches are the locations snapshots measure on goos for home: the caches, app data and developer folders, the user's folders, the tools' caches and the project roots (devRoots, from settings). folders, by watch ID ("downloads", "desktop", "documents"), are where the user's folders really are when they are not in the home folder (UserFolders on Windows); a missing one is the home folder's own. It does no I/O: Take leaves out what does not exist. A project root that is the home folder or holds it is left out (it would measure everything), and so is one listed twice. Pure.
func DefaultWatches(goos, home string, getenv func(string) string, folders map[string]string, devRoots []string) []Watch {
	if home == "" {
		return nil
	}
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	in := func(parts ...string) string { return filepath.Join(append([]string{home}, parts...)...) }
	user := func(id, name string) string { return orDefault(folders[id], in(name)) }
	var out []Watch
	if goos == "windows" {
		local := orDefault(getenv("LOCALAPPDATA"), in("AppData", "Local"))
		roaming := orDefault(getenv("APPDATA"), in("AppData", "Roaming"))
		temp := orDefault(getenv("TEMP"), filepath.Join(local, "Temp"))
		profile := orDefault(getenv("USERPROFILE"), home)
		out = append(out,
			watch("local-appdata", local, true),
			watch("roaming-appdata", roaming, true),
			watch("temp", temp, false),
			watch("downloads", user("downloads", "Downloads"), true),
			watch("desktop", user("desktop", "Desktop"), true),
			watch("documents", user("documents", "Documents"), true),
			watch("nuget", filepath.Join(profile, ".nuget"), false),
			watch("gradle", filepath.Join(profile, ".gradle"), false),
			watch("maven", filepath.Join(profile, ".m2"), false),
			watch("cargo", filepath.Join(profile, ".cargo"), false),
			watch("go", filepath.Join(profile, "go"), false),
		)
	} else {
		out = append(out,
			watch("library-caches", in("Library", "Caches"), true),
			watch("library-application-support", in("Library", "Application Support"), true),
			watch("library-developer", in("Library", "Developer"), true),
			watch("xcode-derived-data", in("Library", "Developer", "Xcode", "DerivedData"), false),
			watch("library-containers", in("Library", "Containers"), true),
			watch("library-group-containers", in("Library", "Group Containers"), true),
			watch("downloads", user("downloads", "Downloads"), true),
			watch("desktop", user("desktop", "Desktop"), true),
			watch("documents", user("documents", "Documents"), true),
			watch("movies", in("Movies"), false),
			watch("music", in("Music"), false),
			watch("pictures", in("Pictures"), false),
			watch("trash", in(".Trash"), false),
			watch("npm", in(".npm"), false),
			watch("cargo", in(".cargo"), false),
			watch("go", in("go"), false),
			watch("gradle", in(".gradle"), false),
			watch("maven", in(".m2"), false),
		)
	}
	cleanHome := filepath.Clean(home)
	seen := map[string]bool{}
	for _, r := range devRoots {
		if r == "" {
			continue
		}
		r = filepath.Clean(r)
		if seen[r] || within(cleanHome, r) {
			continue
		}
		seen[r] = true
		out = append(out, watch(devRootPrefix+strconv.Itoa(len(seen)-1), r, true))
	}
	return out
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return filepath.Clean(v)
}

// within reports whether path is dir or lies inside it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
