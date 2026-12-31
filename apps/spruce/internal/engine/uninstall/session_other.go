//go:build !darwin

package uninstall

// systemSession is nil: Windows' uninstallers close the program themselves.
func systemSession() Session { return nil }
