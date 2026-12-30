package systemjunk

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/devcaches"
	"spruce/apps/spruce/internal/engine/msg"
)

// appBundleID is Spruce's own bundle identifier (the id in nsgo.yaml); its caches are in use while the scan runs.
const appBundleID = "ai.yldm.spruce"

// Ages below which entries are not offered.
const (
	// downloadMinAge: a download untouched for a day is not coming back; a younger one may still be running or resumable.
	downloadMinAge = 24 * time.Hour
	// tempMinAge: a temporary file written within a day may belong to a program or installer that is still running.
	tempMinAge = 24 * time.Hour
)

// incompleteExts are the extensions browsers give a download in progress: Chrome and Edge .crdownload, Firefox .part, Safari .download (a folder), and .partial of Edge Legacy and some download managers.
var incompleteExts = []string{".crdownload", ".part", ".download", ".partial"}

// appleDenylist are children of ~/Library/Caches that are not offered although they are caches, because deleting them breaks something, costs the user work, or is undone at once (lower case):
//
//   - account and identity state (com.apple.akd is AuthKit, appleaccountd, amsaccountsd, ids, identityservicesd, imfoundation): losing it can sign the user out of their Apple ID, iMessage or FaceTime;
//   - iCloud and CloudKit sync state (CloudKit, com.apple.bird is iCloud Drive, cloudd, every com.apple.*cloud*): deleting it makes the daemons re-sync or re-download and can leave sync stuck;
//   - keychain, certificate trust and security caches (trustd, every com.apple.*keychain* and *security*);
//   - Family Sharing (FamilyCircle, familycircled), Home (com.apple.HomeKit, homed), Wallet (passd, PassKit) and Find My (com.apple.findmy*, fmfd);
//   - downloads and purchases in flight (nsurlsessiond holds background transfers, appstoreagent, storekitagent, commerce);
//   - Safari Safe Browsing (com.apple.Safari.SafeBrowsing), which would leave fraud protection without data until it re-downloads;
//   - containermanagerd and cache_delete (CacheDelete), which track sandbox containers and purgeable space themselves;
//   - photoanalysisd and mediaanalysisd, whose results took hours of background analysis to compute;
//   - Messages (com.apple.messages, com.apple.mobilesms), whose caches hold attachment previews of the user's conversations.
var appleDenylist = []string{
	"cloudkit", "familycircle", "familycircled", "passkit",
	"com.apple.akd", "com.apple.appleaccountd", "com.apple.amsaccountsd", "com.apple.ids", "com.apple.identityservicesd", "com.apple.imfoundation",
	"com.apple.bird", "com.apple.cloudd",
	"com.apple.trustd",
	"com.apple.homekit", "com.apple.homed", "com.apple.passd", "com.apple.fmfd",
	"com.apple.nsurlsessiond", "com.apple.appstoreagent", "com.apple.appstore", "com.apple.storekitagent", "com.apple.commerce",
	"com.apple.safari.safebrowsing",
	"com.apple.containermanagerd", "com.apple.cache_delete",
	"com.apple.photoanalysisd", "com.apple.mediaanalysisd",
	"com.apple.messages", "com.apple.mobilesms",
}

// appleDenyWords: any com.apple.* cache whose name contains one of these is left out too (see appleDenylist).
var appleDenyWords = []string{"cloud", "keychain", "security", "findmy", "authkit", "identityservices"}

// appleDenied reports whether the cache folder name (lower case) is on the Apple denylist.
func appleDenied(lower string) bool {
	if slices.Contains(appleDenylist, lower) {
		return true
	}
	if !strings.HasPrefix(lower, "com.apple.") {
		return false
	}
	for _, w := range appleDenyWords {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return strings.HasPrefix(lower, "com.apple.ids.")
}

// ownCache reports whether the folder name (lower case) in the caches or the logs is Spruce's. Its log folder holds the log being written and its crash reports, which are what a bug report needs.
func ownCache(lower string) bool {
	return lower == appBundleID || strings.HasPrefix(lower, appBundleID+".")
}

// browser is where one browser keeps its caches.
type browser struct {
	name string
	// running are the bundle IDs (macOS) or executable names (Windows) of the browser.
	running []string
	// chromium are user data folders of a Chromium browser: profiles are the folder itself and its Default, Profile N, Guest Profile and System Profile children.
	chromium []string
	// firefox are Firefox Profiles folders, whose children each have a cache2 folder.
	firefox []string
	// flat are folders whose every child is cache (Safari's).
	flat []string
}

// roots are the browser's folders, which are the allowed roots of its items.
func (b browser) roots() []string {
	return slices.Concat(b.chromium, b.firefox, b.flat)
}

// Cache folders of a Chromium profile, and of the user data folder as a whole (GPU shader caches). Everything else there (Cookies, History, Login Data, Local Storage, IndexedDB, Service Worker …) is the user's data and never offered.
var (
	chromiumProfileCaches = []string{"Cache", "Code Cache", "GPUCache"}
	chromiumSharedCaches  = []string{"GrShaderCache", "ShaderCache", "GraphiteDawnCache"}
)

// isChromiumProfile reports whether a child of a user data folder is a profile.
func isChromiumProfile(name string) bool {
	return name == "Default" || strings.HasPrefix(name, "Profile ") || name == "Guest Profile" || name == "System Profile"
}

// browserCaches finds the cache folders of browsers; the items of a running browser are busy.
func browserCaches(browsers []browser) func(context.Context, *scanCtx) []candidate {
	return func(ctx context.Context, sc *scanCtx) []candidate {
		var out []candidate
		for _, b := range browsers {
			if ctx.Err() != nil {
				return out
			}
			busy := sc.running.anyOf(b.running)
			add := func(path string, note msg.Msg) {
				info, ok := lstatDir(path)
				if !ok {
					return
				}
				if busy {
					note = browserRunning(note)
				}
				out = append(out, candidate{path: path, info: info, note: note, label: b.name, busy: busy})
			}
			for _, base := range b.chromium {
				if _, ok := lstatDir(base); !ok {
					continue
				}
				for _, name := range chromiumSharedCaches {
					add(filepath.Join(base, name), msg.Raw(b.name))
				}
				profiles := []entry{{path: base}}
				for _, e := range sc.entries(base, false) {
					if e.info.IsDir() && isChromiumProfile(e.name) {
						profiles = append(profiles, e)
					}
				}
				for _, p := range profiles {
					note := b.name
					if p.name != "" {
						note += " · " + p.name
					}
					for _, name := range chromiumProfileCaches {
						add(filepath.Join(p.path, name), msg.Raw(note))
					}
				}
			}
			for _, dir := range b.firefox {
				for _, e := range sc.entries(dir, false) {
					if e.info.IsDir() {
						add(filepath.Join(e.path, "cache2"), msg.Raw(b.name+" · "+e.name))
					}
				}
			}
			for _, dir := range b.flat {
				// Safari's cache folder needs Full Disk Access; without it Safari is left out quietly.
				for _, e := range sc.entries(dir, true) {
					if strings.HasPrefix(e.name, ".") {
						continue
					}
					note := msg.Raw(b.name)
					if busy {
						note = browserRunning(note)
					}
					out = append(out, candidate{path: e.path, info: e.info, note: note, label: b.name, busy: busy})
				}
			}
		}
		return out
	}
}

// browserRunning is note, a browser's name or its name and a profile's, saying that the browser has to quit first.
func browserRunning(note msg.Msg) msg.Msg {
	return msg.New("cleaners.browserRunning", msg.Args{"browser": note})
}

// Category templates shared by both platforms.
func appCachesCategory(desc msg.Msg, roots []string) cleanup.Category {
	return cleanup.Category{
		ID: catAppCaches, Title: cleanup.CategoryText(catAppCaches, "Title"), Description: desc,
		Icon: "cache", Kind: cleanup.KindCache, Deletion: cleanup.DeletePermanent, Selected: true, Roots: roots,
	}
}

func browserCategories(roots []string) (cleanup.Category, *cleanup.Category) {
	main := cleanup.Category{
		ID: catBrowserCaches, Title: cleanup.CategoryText(catBrowserCaches, "Title"), Description: cleanup.CategoryText(catBrowserCaches, "Description"),
		Icon: "browser", Kind: cleanup.KindCache, Deletion: cleanup.DeletePermanent, Selected: true, Roots: roots,
	}
	busy := main
	busy.ID, busy.Title, busy.Selected = catBrowserRunning, cleanup.CategoryText(catBrowserRunning, "Title"), false
	busy.Warning = cleanup.CategoryText(catBrowserRunning, "Warning")
	return main, &busy
}

func incompleteCategory(downloads string) cleanup.Category {
	return cleanup.Category{
		ID: catIncompleteDownload, Title: cleanup.CategoryText(catIncompleteDownload, "Title"), Description: cleanup.CategoryText(catIncompleteDownload, "Description"),
		Icon: "file", Kind: cleanup.KindCache, Deletion: cleanup.DeleteTrash, Selected: true, Roots: []string{downloads},
	}
}

// darwinSpecs is the plan on macOS.
func darwinSpecs(env Env) []spec {
	lib := filepath.Join(env.Home, "Library")
	caches := filepath.Join(lib, "Caches")
	support := filepath.Join(lib, "Application Support")
	logs := filepath.Join(lib, "Logs")
	reports := filepath.Join(logs, "DiagnosticReports")

	chromium := func(name, id, rel string) browser {
		return browser{name: name, running: []string{id}, chromium: []string{filepath.Join(caches, rel), filepath.Join(support, rel)}}
	}
	browsers := []browser{
		chromium("Google Chrome", "com.google.Chrome", filepath.Join("Google", "Chrome")),
		chromium("Microsoft Edge", "com.microsoft.edgemac", "Microsoft Edge"),
		chromium("Brave", "com.brave.Browser", filepath.Join("BraveSoftware", "Brave-Browser")),
		chromium("Arc", "company.thebrowser.Browser", filepath.Join("Arc", "User Data")),
		chromium("Opera", "com.operasoftware.Opera", "com.operasoftware.Opera"),
		{name: "Firefox", running: []string{"org.mozilla.firefox"}, firefox: []string{filepath.Join(caches, "Firefox", "Profiles")}},
		{name: "Safari", running: []string{"com.apple.Safari"}, flat: []string{filepath.Join(caches, "com.apple.Safari")}},
	}
	var browserRoots []string
	// The top-level cache folders that hold browser caches belong to 浏览器缓存, not 应用缓存.
	browserOwned := map[string]bool{}
	for _, b := range browsers {
		for _, r := range b.roots() {
			browserRoots = append(browserRoots, r)
			if rel, err := filepath.Rel(caches, r); err == nil && !strings.HasPrefix(rel, "..") {
				browserOwned[strings.ToLower(strings.Split(rel, string(filepath.Separator))[0])] = true
			}
		}
	}

	apps := appCachesCategory(cleanup.CategoryText(catAppCaches, "Description"), []string{caches})
	appsBusy := apps
	appsBusy.ID, appsBusy.Title, appsBusy.Selected = catAppCachesRunning, cleanup.CategoryText(catAppCachesRunning, "Title"), false
	appsBusy.Warning = cleanup.CategoryText(catAppCachesRunning, "Warning")
	browserMain, browserBusy := browserCategories(browserRoots)

	return []spec{
		{cat: apps, busy: &appsBusy, collect: func(_ context.Context, sc *scanCtx) []candidate {
			var out []candidate
			for _, e := range sc.entries(caches, false) {
				lower := strings.ToLower(e.name)
				if strings.HasPrefix(e.name, ".") || browserOwned[lower] || devcaches.Owned(e.name) || appleDenied(lower) || ownCache(lower) {
					continue
				}
				c := candidate{path: e.path, info: e.info}
				if sc.running.owns(e.name) {
					c.busy, c.note = true, msg.New("cleaners.appRunning", nil)
				}
				out = append(out, c)
			}
			return out
		}},
		{cat: browserMain, busy: browserBusy, collect: browserCaches(browsers)},
		{cat: cleanup.Category{
			ID: catLogs, Title: cleanup.CategoryText(catLogs, "Title"), Description: cleanup.CategoryText(catLogs, "Description"),
			Icon: "log", Kind: cleanup.KindLog, Deletion: cleanup.DeletePermanent, Selected: true, Roots: []string{logs},
		}, collect: children([]string{logs}, msg.Msg{}, func(sc *scanCtx, e entry) bool {
			return notHidden(sc, e) && !strings.EqualFold(e.name, "DiagnosticReports") && !ownCache(strings.ToLower(e.name))
		})},
		{cat: cleanup.Category{
			ID: catCrashReports, Title: cleanup.CategoryText(catCrashReports, "Title"), Description: cleanup.CategoryText(catCrashReports, "Description"),
			Icon: "crash", Kind: cleanup.KindLog, Deletion: cleanup.DeletePermanent, Selected: true, Roots: []string{reports},
		}, collect: children([]string{reports}, msg.Msg{}, notHidden)},
		{cat: incompleteCategory(env.Downloads), collect: incomplete(env.Downloads, incompleteExts, downloadMinAge)},
	}
}

// appCacheWindows is one cache folder under %LOCALAPPDATA% whose children 应用缓存 offers.
type appCacheWindows struct {
	rel  string
	note msg.Msg
}

// shaderCache is the note on a shader cache of the graphics driver or library maker.
func shaderCache(maker string) msg.Msg {
	return msg.New("cleaners.shaderCache", msg.Args{"maker": maker})
}

// appCachesWindows are the caches 应用缓存 offers on Windows, all rebuilt on demand and the ones Disk Cleanup itself clears: Internet temporary files of WinINet (INetCache) and the GPU shader caches of DirectX, NVIDIA and AMD. Left out on purpose: Microsoft\Windows\Explorer (thumbnail and icon caches, which the 维护 page rebuilds safely), Microsoft\Windows\WebCache (an ESE database that dllhost and taskhostw keep open; deleting files under it corrupts it), INetCookies (cookies), Package Cache (installers that repair and uninstall need), and Packages (Store app data, not only caches). CrashDumps are crash reports and belong to 错误报告.
var appCachesWindows = []appCacheWindows{
	{`Microsoft\Windows\INetCache`, msg.New("cleaners.internetTemporaryFiles", nil)},
	{`D3DSCache`, shaderCache("DirectX")},
	{`NVIDIA\DXCache`, shaderCache("NVIDIA")},
	{`NVIDIA\GLCache`, shaderCache("NVIDIA")},
	{`AMD\DxCache`, shaderCache("AMD")},
	{`AMD\DxcCache`, shaderCache("AMD")},
	{`AMD\GLCache`, shaderCache("AMD")},
	{`AMD\VkCache`, shaderCache("AMD")},
}

// winPath joins a Windows-style relative path (with backslashes) onto base with the platform's separator, so the plan builds the same paths on Windows and in tests on macOS.
func winPath(base, rel string) string {
	return filepath.Join(append([]string{base}, strings.Split(rel, `\`)...)...)
}

// within reports whether p is inside or equal to dir, ignoring case (Windows paths are case-insensitive).
func within(p, dir string) bool {
	rel, err := filepath.Rel(strings.ToLower(dir), strings.ToLower(p))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// tempDirsWindows are %TEMP%, %TMP% and %LOCALAPPDATA%\Temp, deduplicated, and only those inside the user's profile: a temporary folder elsewhere (C:\Windows\Temp when it is set for a service) needs administrator rights.
func tempDirsWindows(env Env, local string) []string {
	var out []string
	for _, d := range []string{env.Getenv("TEMP"), env.Getenv("TMP"), winPath(local, "Temp")} {
		if d == "" || !filepath.IsAbs(d) || local == "" {
			continue
		}
		d = filepath.Clean(d)
		if !within(d, env.Home) || slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, d) }) {
			continue
		}
		out = append(out, d)
	}
	return out
}

// windowsSpecs is the plan on Windows. It reads %LOCALAPPDATA%, %TEMP% and %TMP% through env.Getenv; without LOCALAPPDATA only the downloads are scanned.
func windowsSpecs(env Env) []spec {
	local := env.Getenv("LOCALAPPDATA")
	if local != "" && !filepath.IsAbs(local) {
		local = ""
	}
	var specs []spec
	if local != "" {
		temps := tempDirsWindows(env, local)
		oldTemp := olderThan(tempMinAge)
		specs = append(specs, spec{cat: cleanup.Category{
			ID: catTempFiles, Title: cleanup.CategoryText(catTempFiles, "Title"), Description: cleanup.CategoryText(catTempFiles, "Description"),
			Icon: "temp", Kind: cleanup.KindCache, Deletion: cleanup.DeletePermanent, Selected: true, Roots: temps,
		}, collect: children(temps, msg.Msg{}, func(sc *scanCtx, e entry) bool {
			// %LOCALAPPDATA%\ai.yldm.spruce holds Spruce's logs, and TEMP can be set to %LOCALAPPDATA% itself.
			return oldTemp(sc, e) && !ownCache(strings.ToLower(e.name))
		})})

		var cacheRoots []string
		var collectors []func(context.Context, *scanCtx) []candidate
		for _, ac := range appCachesWindows {
			dir := winPath(local, ac.rel)
			cacheRoots = append(cacheRoots, dir)
			collectors = append(collectors, children([]string{dir}, ac.note, nil))
		}
		specs = append(specs, spec{
			cat:     appCachesCategory(cleanup.CategoryText(catAppCaches, "DescriptionWindows"), cacheRoots),
			collect: concat(collectors...),
		})

		chromium := func(name, exe, rel string) browser {
			return browser{name: name, running: []string{exe}, chromium: []string{winPath(local, rel)}}
		}
		browsers := []browser{
			chromium("Google Chrome", "chrome.exe", `Google\Chrome\User Data`),
			chromium("Microsoft Edge", "msedge.exe", `Microsoft\Edge\User Data`),
			chromium("Brave", "brave.exe", `BraveSoftware\Brave-Browser\User Data`),
			chromium("Opera", "opera.exe", `Opera Software\Opera Stable`),
			{name: "Firefox", running: []string{"firefox.exe"}, firefox: []string{winPath(local, `Mozilla\Firefox\Profiles`)}},
		}
		var roots []string
		for _, b := range browsers {
			roots = append(roots, b.roots()...)
		}
		main, busy := browserCategories(roots)
		specs = append(specs, spec{cat: main, busy: busy, collect: browserCaches(browsers)})

		archive := winPath(local, `Microsoft\Windows\WER\ReportArchive`)
		queue := winPath(local, `Microsoft\Windows\WER\ReportQueue`)
		dumps := winPath(local, "CrashDumps")
		specs = append(specs, spec{cat: cleanup.Category{
			ID: catErrorReports, Title: cleanup.CategoryText(catErrorReports, "Title"), Description: cleanup.CategoryText(catErrorReports, "Description"),
			Icon: "crash", Kind: cleanup.KindLog, Deletion: cleanup.DeletePermanent, Selected: true, Roots: []string{archive, queue, dumps},
		}, collect: concat(
			children([]string{archive, queue}, msg.New("cleaners.windowsErrorReport", nil), nil),
			children([]string{dumps}, msg.New("cleaners.crashDump", nil), nil),
		)})
	}
	specs = append(specs, spec{cat: incompleteCategory(env.Downloads), collect: incomplete(env.Downloads, incompleteExts, downloadMinAge)})
	return specs
}

// concat runs collectors one after another.
func concat(collectors ...func(context.Context, *scanCtx) []candidate) func(context.Context, *scanCtx) []candidate {
	return func(ctx context.Context, sc *scanCtx) []candidate {
		var out []candidate
		for _, c := range collectors {
			out = append(out, c(ctx, sc)...)
		}
		return out
	}
}
