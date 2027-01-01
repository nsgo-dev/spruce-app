package sysinfo

import "strings"

// isHelper reports whether the program at exe is a service or an extension that lies outside every app, as WebKit's processes do, so that only the system can tell whose it is.
func isHelper(exe string) bool {
	return !strings.Contains(exe, ".app/") && (strings.Contains(exe, ".xpc/") || strings.Contains(exe, ".appex/"))
}

// appBundle is the outermost app bundle the program at exe is in, "" for none.
func appBundle(exe string) string {
	bundle, _, ok := strings.Cut(exe, ".app/")
	if !ok {
		return ""
	}
	return bundle + ".app"
}
