package uninstall

import (
	"context"
	"path"
	"strings"
	"time"

	"spruce/apps/spruce/internal/engine/program"
)

// relatedFor is how long the installed apps listed for relatedTo stay in use.
const relatedFor = time.Minute

// relatedTo is the installed app the program at exe belongs to though it lies outside the app: an app's extension or what it keeps under its identifier, else the command of the same name. What macOS brings along belongs to none.
func (e *Engine) relatedTo(ctx context.Context, exe string) (App, bool) {
	for _, dir := range []string{"/System/", "/usr/bin/", "/usr/sbin/", "/usr/libexec/", "/bin/", "/sbin/", "/Library/Apple/", "/private/var/run/"} {
		if strings.HasPrefix(exe, dir) {
			return App{}, false
		}
	}
	e.related.Lock()
	defer e.related.Unlock()
	if e.related.at.IsZero() || time.Since(e.related.at) > relatedFor {
		apps, err := e.listApps(ctx)
		if err != nil {
			return App{}, false
		}
		e.related.apps, e.related.at = apps, time.Now()
	}
	return relatedApp(e.related.apps, exe)
}

func relatedApp(apps []App, exe string) (App, bool) {
	var found App
	for part := range strings.SplitSeq(exe, "/") {
		for _, a := range apps {
			// The longest identifier: an app may lie under the identifier of another.
			if rest, ok := strings.CutPrefix(part, a.BundleID); ok && strings.Count(a.BundleID, ".") >= 2 && (rest == "" || rest[0] == '.') && len(a.BundleID) > len(found.BundleID) {
				found = a
			}
		}
	}
	if found.Path != "" {
		return found, true
	}
	command := strings.TrimSuffix(program.Name(path.Base(exe), exe), "-cli")
	for _, a := range apps {
		for _, name := range a.names {
			if strings.EqualFold(name, command) {
				return a, true
			}
		}
	}
	// An app of several words, as EveryAPI Connect is to everyapi, when its identifier says the same.
	for _, a := range apps {
		for _, name := range a.names {
			if first, _, ok := strings.Cut(name, " "); ok && strings.EqualFold(first, command) && hasPart(a.BundleID, command) {
				return a, true
			}
		}
	}
	return App{}, false
}

// hasPart reports whether one of the parts of the bundle identifier id is name.
func hasPart(id, name string) bool {
	for part := range strings.SplitSeq(id, ".") {
		if strings.EqualFold(part, name) {
			return true
		}
	}
	return false
}
