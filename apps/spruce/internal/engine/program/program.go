// Package program names a program by where it lies and, on macOS, lists the ones that run.
package program

import (
	"path"
	"regexp"
	"strings"
)

// version matches a file or folder named after a version, such as 2.1.358 or v20.1.0-rc.1.
var version = regexp.MustCompile(`^v?[0-9]+\.[0-9][0-9A-Za-z.+_-]*$`)

// Name is name, what the system calls the program at exe, unless that is a version: tools that keep several side by side, as Claude Code does in claude/versions/2.1.358, run under it, and the folder that holds the versions says what they are.
func Name(name, exe string) string {
	if !version.MatchString(name) {
		return name
	}
	for dir := path.Dir(exe); dir != "/" && dir != "."; dir = path.Dir(dir) {
		switch base := path.Base(dir); {
		case version.MatchString(base):
		case strings.EqualFold(base, "versions"), strings.EqualFold(base, "releases"), strings.EqualFold(base, "bin"):
		default:
			return base
		}
	}
	return name
}
