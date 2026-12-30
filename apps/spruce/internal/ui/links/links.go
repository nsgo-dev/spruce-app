// Package links holds the web addresses Spruce opens in the browser. They are those of the website, apps/site/src/lib/site.ts, and change with it.
package links

import "net/url"

const (
	repo     = "https://github.com/nsgo-dev/spruce-app"
	releases = repo + "/releases"
)

const (
	// Site is the website.
	Site = "https://spruce.yldm.ai"
	// LatestRelease redirects to the newest published release.
	LatestRelease = releases + "/latest"
	// Issues lists the reported problems.
	Issues = repo + "/issues"
	// License is the text of Spruce's own licence.
	License = repo + "/blob/main/LICENSE"
)

// Release is the page of a released version ("0.4.0"), with its notes; for "", a development build, the list of releases.
func Release(version string) string {
	if version == "" {
		return releases
	}
	return releases + "/tag/v" + url.PathEscape(version)
}

// NewIssue is the form for reporting a problem, filled in with the version ("" in a development build), system and architecture. The address reaches GitHub before the user sends anything, so it carries nothing else: no path, name or log.
func NewIssue(version, os, arch string) string {
	if version == "" {
		version = "development"
	}
	body := "Version: " + version + "\nOS: " + os + "\nArchitecture: " + arch + "\n"
	return Issues + "/new?" + url.Values{"body": {body}}.Encode()
}
