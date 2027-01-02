package fsx

import "errors"

// finalPath has nothing to add to filepath.EvalSymlinks on macOS.
func finalPath(string) (string, error) { return "", errors.ErrUnsupported }
