package fsx

import (
	"errors"
	"io/fs"
	"path/filepath"
)

// RealPath is path with its symlinks resolved and, on Windows, its junctions and mounted folders too, which filepath.EvalSymlinks fails on: a folder of the profile moved to another drive, such as AppData\Local\Programs, is reached through one. Its error names path.
func RealPath(path string) (string, error) {
	real, err := filepath.EvalSymlinks(path)
	if err == nil {
		return real, nil
	}
	if real, ferr := finalPath(path); ferr == nil {
		return real, nil
	}
	// EvalSymlinks gives Windows' errors without the path they are about.
	if _, ok := errors.AsType[*fs.PathError](err); !ok {
		err = &fs.PathError{Op: "resolve", Path: path, Err: err}
	}
	return "", err
}
