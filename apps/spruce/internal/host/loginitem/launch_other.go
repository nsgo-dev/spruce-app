//go:build !darwin

package loginitem

import "os"

// WatchLaunch does nothing outside macOS: the command line tells a login start apart.
func WatchLaunch() {}

// LaunchedAtLogin reports whether the system started this run at login, which the Run value says with LoginArg; it is known at once.
func LaunchedAtLogin() (atLogin, known bool) { return atLoginArg(os.Args[1:]), true }
