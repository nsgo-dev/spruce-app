package fulldisk

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Check reports whether the app holds Full Disk Access.
func Check() State {
	home, err := os.UserHomeDir()
	if err != nil {
		return Unknown
	}
	return probe(home)
}

// probe tries to read files only apps with Full Disk Access may read, under the user's home folder home: TCC's own database of the user, then Safari's folder. A refusal of either means Denied; a read means Granted; anything else (neither exists) is Unknown.
func probe(home string) State {
	f, err := os.Open(filepath.Join(home, "Library", "Application Support", "com.apple.TCC", "TCC.db"))
	if err == nil {
		_ = f.Close()
		return Granted
	}
	if errors.Is(err, fs.ErrPermission) {
		return Denied
	}
	if _, err := os.ReadDir(filepath.Join(home, "Library", "Safari")); err == nil {
		return Granted
	} else if errors.Is(err, fs.ErrPermission) {
		return Denied
	}
	return Unknown
}
