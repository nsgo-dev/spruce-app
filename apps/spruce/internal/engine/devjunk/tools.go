package devjunk

import (
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/msg"
)

// Timeouts of the commands this package runs.
const (
	// queryTimeout bounds a command that only answers a question (go env, brew --cache, simctl list).
	queryTimeout = 30 * time.Second
	// cleanTimeout bounds a clean command; brew cleanup on a large cellar and go clean -modcache take minutes.
	cleanTimeout = 15 * time.Minute
)

// env is the platform and environment a catalog is built for. Everything platform specific in this file reads it rather than runtime.GOOS or os.Getenv, so the Windows catalog is tested on macOS.
type env struct {
	goos   string
	home   string
	getenv func(string) string
}

func (e env) windows() bool { return e.goos == "windows" }

// isAbs reports whether p is absolute on e's platform: a drive or UNC path on Windows, a path from / elsewhere.
func (e env) isAbs(p string) bool {
	if !e.windows() {
		return strings.HasPrefix(p, "/")
	}
	if strings.HasPrefix(p, `\\`) {
		return true
	}
	return len(p) >= 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') && (p[0]|0x20 >= 'a' && p[0]|0x20 <= 'z')
}

// dirVar is the folder named by the environment variable name, or fallback when it is unset or not absolute.
func (e env) dirVar(name, fallback string) string {
	if v := strings.TrimSpace(e.getenv(name)); v != "" && e.isAbs(v) {
		return filepath.Clean(v)
	}
	return fallback
}

// localAppData is %LOCALAPPDATA% (Windows).
func (e env) localAppData() string {
	return e.dirVar("LOCALAPPDATA", filepath.Join(e.home, "AppData", "Local"))
}

// appData is %APPDATA% (Windows).
func (e env) appData() string {
	return e.dirVar("APPDATA", filepath.Join(e.home, "AppData", "Roaming"))
}

// profile is %USERPROFILE% on Windows and the home folder elsewhere.
func (e env) profile() string {
	if e.windows() {
		return e.dirVar("USERPROFILE", e.home)
	}
	return e.home
}

// caches is ~/Library/Caches (macOS).
func (e env) caches() string { return filepath.Join(e.home, "Library", "Caches") }

// cargoHome is $CARGO_HOME or ~/.cargo.
func (e env) cargoHome() string { return e.dirVar("CARGO_HOME", filepath.Join(e.profile(), ".cargo")) }

// gradleHome is $GRADLE_USER_HOME or ~/.gradle.
func (e env) gradleHome() string {
	return e.dirVar("GRADLE_USER_HOME", filepath.Join(e.profile(), ".gradle"))
}

// pathList joins PATH entries with the platform's separator.
func (e env) pathList(dirs ...string) string {
	sep := ":"
	if e.windows() {
		sep = ";"
	}
	var keep []string
	for _, d := range dirs {
		if d != "" {
			keep = append(keep, d)
		}
	}
	return strings.Join(keep, sep)
}

// dirOf is the folder of a binary's path on e's platform.
func (e env) dirOf(p string) string {
	seps := "/"
	if e.windows() {
		seps = `\/`
	}
	if i := strings.LastIndexAny(p, seps); i > 0 {
		return p[:i]
	}
	return ""
}

// located is what locate found out by asking the system: the tools' binaries and the folders the tools report.
type located struct {
	// bins maps a tool name (brew, npm, pnpm, go, pip) to its binary's absolute path; a missing tool has no entry.
	bins map[string]string
	// goCache and goModCache are go env GOCACHE and GOMODCACHE ("" without go).
	goCache    string
	goModCache string
	// pnpmStore is pnpm store path ("" without pnpm).
	pnpmStore string
	// brewCache is brew --cache ("" without brew).
	brewCache string
	// xcrun is /usr/bin/xcrun when the selected developer folder has simctl (Xcode, not only the Command Line Tools); "" otherwise.
	xcrun string
	// vscodeRunning is set while VS Code runs.
	vscodeRunning bool
}

// cacheDir is a folder whose entries are offered.
type cacheDir struct {
	path string
	// off leaves its entries unchecked when the tool is checked.
	off bool
}

// lister lists a tool's items itself, for tools whose entries need picking (keep the newest version …).
type lister func(t *tool) ([]entry, error)

// entry is one candidate item before it is measured.
type entry struct {
	path string
	// root is the allowed root for deleting it.
	root     string
	info     fs.FileInfo
	selected bool
	note     msg.Msg
}

// tool is one tool cache: one category of the page.
type tool struct {
	// id also names the texts of the category (cleanup.CategoryText): Title, and Description unless commandOnly is set.
	id string
	// effect is whether an Effect says what deleting the items does (cleanup.Category.Effect); without one Description says it whole.
	effect bool
	icon   string
	// warns is whether the category has a Warning.
	warns bool
	// selected is whether the category starts checked.
	selected bool
	// trash moves the items to the Trash instead of deleting them.
	trash bool
	dirs  []cacheDir
	// list replaces the default listing (the entries of dirs).
	list lister

	// command, when set, cleans the tool as one item by running it; the item is the first of dirs. CommandDescription and CommandEffect then replace Description and Effect.
	command *execx.Command
	// commandOnly: without the command (or when an exclusion lies inside its folder) the tool is not offered.
	commandOnly bool
	// simulators marks the unavailable-simulators tool, which measures the devices simctl reports.
	simulators bool
}

// deletion is how the tool's items go.
func (t *tool) deletion() cleanup.DeletionMode {
	if t.trash {
		return cleanup.DeleteTrash
	}
	return cleanup.DeletePermanent
}

// commandFor builds the clean command for the tool name, or nil when its binary was not found. The binary's folder goes first on PATH, since npm and pnpm are scripts run by the node next to them and a GUI app's PATH does not have it.
func (e env) commandFor(l located, name string, args ...string) *execx.Command {
	bin := l.bins[name]
	if bin == "" {
		return nil
	}
	cmd := &execx.Command{Name: bin, Args: args, Timeout: cleanTimeout, Env: []string{"PATH=" + e.pathList(e.dirOf(bin), e.getenv("PATH"))}}
	if name == "go" {
		// Never download a toolchain to answer or clean.
		cmd.Env = append(cmd.Env, "GOTOOLCHAIN=local")
	}
	return cmd
}

// dirs makes cacheDirs that are all checked with their tool.
func dirs(paths ...string) []cacheDir {
	out := make([]cacheDir, 0, len(paths))
	for _, p := range paths {
		if p != "" {
			out = append(out, cacheDir{path: p})
		}
	}
	return out
}

// firstNonEmpty returns the first of values that is not "".
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// catalog lists the tool caches of e's platform, in the order the page shows them.
func catalog(e env, l located) []*tool {
	var ts []*tool
	add := func(t *tool) { ts = append(ts, t) }
	home := e.home

	if !e.windows() {
		xcode := filepath.Join(home, "Library", "Developer", "Xcode")
		add(&tool{
			id: "xcode-derived-data", icon: "xcode", selected: true, effect: true,
			dirs: dirs(filepath.Join(xcode, "DerivedData")),
		})
		add(&tool{
			id: "xcode-archives", icon: "archive", trash: true, warns: true,
			dirs: dirs(filepath.Join(xcode, "Archives")),
		})
		add(&tool{
			id: "xcode-device-support", icon: "simulator", selected: true, effect: true,
			list: func(*tool) ([]entry, error) { return listDeviceSupport(xcode) },
		})
		add(&tool{
			id: "xcode-simulators", icon: "simulator", selected: true, simulators: true, commandOnly: true,
			dirs:    dirs(filepath.Join(home, "Library", "Developer", "CoreSimulator", "Devices")),
			command: simctlCommand(l),
		})
		add(&tool{
			id: "simulator-caches", icon: "simulator", selected: true, effect: true,
			dirs: dirs(filepath.Join(home, "Library", "Developer", "CoreSimulator", "Caches")),
		})
		add(&tool{
			id: "xcode-cache", icon: "xcode", selected: true, effect: true,
			dirs: dirs(filepath.Join(e.caches(), "com.apple.dt.Xcode"), filepath.Join(e.caches(), "com.apple.dt.xcodebuild")),
		})
		add(&tool{
			id: "homebrew", icon: "package", selected: true, effect: true,
			dirs:    dirs(firstNonEmpty(l.brewCache, filepath.Join(e.caches(), "Homebrew"))),
			command: e.commandFor(l, "brew", "cleanup", "-s", "--prune=all"),
		})
	}

	npmCache := filepath.Join(home, ".npm", "_cacache")
	if e.windows() {
		npmCache = filepath.Join(e.localAppData(), "npm-cache", "_cacache")
	}
	add(&tool{
		id: "npm", icon: "node", selected: true, effect: true,
		dirs:    dirs(npmCache),
		command: e.commandFor(l, "npm", "cache", "clean", "--force"),
	})
	add(&tool{
		id: "yarn", icon: "node", selected: true, effect: true,
		dirs: dirs(e.pick(filepath.Join(e.caches(), "Yarn"), filepath.Join(e.localAppData(), "Yarn", "Cache"))),
	})
	add(&tool{
		id: "pnpm", icon: "node", selected: true, commandOnly: true,
		dirs:    dirs(l.pnpmStore),
		command: e.commandFor(l, "pnpm", "store", "prune"),
	})
	add(&tool{
		id: "pnpm-cache", icon: "node", selected: true, effect: true,
		dirs: dirs(e.pick(filepath.Join(e.caches(), "pnpm"), filepath.Join(e.localAppData(), "pnpm-cache"))),
	})
	add(&tool{
		id: "bun", icon: "package", selected: true, effect: true,
		dirs: dirs(filepath.Join(e.profile(), ".bun", "install", "cache")),
	})
	add(&tool{
		id: "node-gyp", icon: "node", selected: true, effect: true,
		dirs: dirs(e.pick(filepath.Join(e.caches(), "node-gyp"), filepath.Join(e.localAppData(), "node-gyp", "Cache"))),
	})
	add(&tool{
		id: "playwright", icon: "browser", warns: true,
		dirs: dirs(e.userCache("ms-playwright"), e.userCache("ms-playwright-go")),
	})
	add(&tool{
		id: "cypress", icon: "browser", warns: true,
		dirs: dirs(e.pick(filepath.Join(e.caches(), "Cypress"), filepath.Join(e.localAppData(), "Cypress", "Cache"))),
	})
	add(&tool{
		id: "electron", icon: "package", selected: true, effect: true,
		dirs: dirs(e.pick(filepath.Join(e.caches(), "electron"), filepath.Join(e.localAppData(), "electron", "Cache"))),
	})
	add(&tool{
		id: "electron-builder", icon: "build", selected: true, effect: true,
		dirs: dirs(e.pick(filepath.Join(e.caches(), "electron-builder"), filepath.Join(e.localAppData(), "electron-builder", "Cache"))),
	})
	add(&tool{
		id: "typescript", icon: "cache", selected: true, effect: true,
		dirs: dirs(e.pick(filepath.Join(e.caches(), "typescript"), filepath.Join(e.localAppData(), "Microsoft", "TypeScript"))),
	})
	add(&tool{
		id: "deno", icon: "package", selected: true, effect: true,
		dirs: dirs(e.pick(filepath.Join(e.caches(), "deno"), filepath.Join(e.localAppData(), "deno"))),
	})

	goCache := firstNonEmpty(l.goCache, e.dirVar("GOCACHE", e.pick(filepath.Join(e.caches(), "go-build"), filepath.Join(e.localAppData(), "go-build"))))
	add(&tool{
		id: "go-build", icon: "build", selected: true, effect: true,
		dirs:    dirs(goCache),
		command: e.commandFor(l, "go", "clean", "-cache"),
	})
	add(&tool{
		id: "go-mod", icon: "package", commandOnly: true, warns: true,
		dirs:    dirs(l.goModCache),
		command: e.commandFor(l, "go", "clean", "-modcache"),
	})

	add(&tool{
		id: "go-tools", icon: "build", selected: true, effect: true,
		dirs: dirs(e.userCache("gopls"), e.userCache("go"), e.userCache("goimports"), e.userCache("golangci-lint"), e.userCache("staticcheck")),
	})

	cargo := e.cargoHome()
	add(&tool{
		id: "cargo", icon: "package", selected: true, effect: true,
		dirs: []cacheDir{
			{path: filepath.Join(cargo, "registry", "cache")},
			{path: filepath.Join(cargo, "registry", "src")},
			{path: filepath.Join(cargo, "git", "checkouts"), off: true},
		},
	})

	add(&tool{
		id: "rust-tools", icon: "build", selected: true, effect: true,
		dirs: dirs(e.pick(filepath.Join(e.caches(), "Mozilla.sccache"), filepath.Join(e.localAppData(), "Mozilla", "sccache")), e.userCache("rust-analyzer")),
	})

	pipName := "pip3"
	if e.windows() {
		pipName = "pip"
	}
	add(&tool{
		id: "pip", icon: "package", selected: true, effect: true,
		dirs:    dirs(e.pick(filepath.Join(e.caches(), "pip"), filepath.Join(e.localAppData(), "pip", "Cache"))),
		command: e.commandFor(l, pipName, "cache", "purge"),
	})
	// uv keeps its cache in ~/.cache/uv on macOS; versions before 0.2 used ~/Library/Caches/uv.
	add(&tool{
		id: "uv", icon: "package", selected: true, effect: true,
		dirs: dirs(e.pick(filepath.Join(home, ".cache", "uv"), filepath.Join(e.localAppData(), "uv", "cache")), e.pick(filepath.Join(e.caches(), "uv"), "")),
	})
	poetry := e.pick(filepath.Join(e.caches(), "pypoetry"), filepath.Join(e.localAppData(), "pypoetry", "Cache"))
	add(&tool{
		id: "poetry", icon: "package", selected: true, effect: true,
		dirs: []cacheDir{
			{path: filepath.Join(poetry, "cache")},
			{path: filepath.Join(poetry, "artifacts")},
			{path: filepath.Join(poetry, "virtualenvs"), off: true},
		},
	})

	gradle := e.gradleHome()
	add(&tool{
		id: "gradle-caches", icon: "build", selected: true, effect: true,
		dirs: dirs(filepath.Join(gradle, "caches")),
	})
	add(&tool{
		id: "gradle-wrapper", icon: "build", effect: true, warns: true,
		list: func(*tool) ([]entry, error) { return listGradleDists(filepath.Join(gradle, "wrapper", "dists")) },
	})
	add(&tool{
		id: "maven", icon: "package", warns: true,
		dirs: dirs(filepath.Join(e.profile(), ".m2", "repository")),
	})

	if !e.windows() {
		add(&tool{
			id: "cocoapods", icon: "package", selected: true, effect: true,
			dirs: dirs(filepath.Join(e.caches(), "CocoaPods")),
		})
		add(&tool{
			id: "swiftpm", icon: "package", selected: true, effect: true,
			dirs: dirs(filepath.Join(e.caches(), "org.swift.swiftpm")),
		})
	}

	jetBrains := e.pick(filepath.Join(e.caches(), "JetBrains"), filepath.Join(e.localAppData(), "JetBrains"))
	add(&tool{
		id: "jetbrains", icon: "cache", selected: true, effect: true,
		list: func(*tool) ([]entry, error) { return listJetBrains(jetBrains, e.windows()) },
	})

	code := e.pick(filepath.Join(home, "Library", "Application Support", "Code"), filepath.Join(e.appData(), "Code"))
	vscode := &tool{
		id: "vscode", icon: "cache", selected: !l.vscodeRunning, effect: true,
		dirs: dirs(filepath.Join(code, "Cache"), filepath.Join(code, "CachedData"), filepath.Join(code, "CachedExtensionVSIXs")),
	}
	if l.vscodeRunning {
		vscode.warns = true
	}
	add(vscode)

	if !e.windows() {
		add(&tool{
			id: "bazel", icon: "build", warns: true,
			dirs: dirs(filepath.Join(e.caches(), "bazel")),
		})
		add(&tool{
			id: "xcodes", icon: "xcode", selected: true, effect: true,
			dirs: dirs(filepath.Join(e.caches(), "com.github.xcodes")),
		})
		add(&tool{
			id: "mise", icon: "package", selected: true, effect: true,
			dirs: dirs(filepath.Join(e.caches(), "mise")),
		})
	}

	if e.windows() {
		nuget := filepath.Join(e.localAppData(), "NuGet")
		add(&tool{
			id: "nuget-cache", icon: "package", selected: true, effect: true,
			dirs: dirs(filepath.Join(nuget, "v3-cache"), filepath.Join(nuget, "plugins-cache")),
		})
		add(&tool{
			id: "nuget-packages", icon: "package", warns: true,
			dirs: dirs(filepath.Join(e.profile(), ".nuget", "packages")),
		})
	}
	return ts
}

// userCache is a tool's folder in the user cache folder (Go's os.UserCacheDir): ~/Library/Caches on macOS, %LOCALAPPDATA% on Windows.
func (e env) userCache(name string) string {
	return filepath.Join(e.pick(e.caches(), e.localAppData()), name)
}

// pick returns mac on macOS and win on Windows.
func (e env) pick(mac, win string) string {
	if e.windows() {
		return win
	}
	return mac
}

// simctlCommand is xcrun simctl delete unavailable, when Xcode is installed.
func simctlCommand(l located) *execx.Command {
	if l.xcrun == "" {
		return nil
	}
	return &execx.Command{Name: l.xcrun, Args: []string{"simctl", "delete", "unavailable"}, Timeout: cleanTimeout}
}

// ToolIDs returns the ID of every tool cache this package knows, on either platform, in catalog order: the category of a tool is "tool-" followed by its ID.
func ToolIDs() []string {
	var out []string
	for _, goos := range []string{"darwin", "windows"} {
		e := env{goos: goos, home: string(filepath.Separator), getenv: func(string) string { return "" }}
		for _, t := range catalog(e, located{bins: map[string]string{}}) {
			if !slices.Contains(out, t.id) {
				out = append(out, t.id)
			}
		}
	}
	return out
}
