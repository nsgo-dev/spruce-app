// Package datadir locates Spruce's data folder: filepath.Join(os.UserConfigDir(), "Spruce"), which holds history.jsonl, settings.json, window.json, app-icons/ and the single-instance lock. It is the folder earlier builds of Spruce used (their framework's user data path, the same join), so existing data stays where it is.
package datadir

import (
	"fmt"
	"os"
	"path/filepath"
)

// name is the folder's name under the user's config folder.
const name = "Spruce"

// Path returns the data folder without making it.
func Path() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("datadir: %w", err)
	}
	return filepath.Join(base, name), nil
}

// Ensure returns the data folder, making it when missing.
func Ensure() (string, error) {
	dir, err := Path()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("datadir: %w", err)
	}
	return dir, nil
}
