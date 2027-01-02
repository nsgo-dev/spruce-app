package fsx

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRealPathResolvesSymlinks(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(base, "app")
	if err := os.WriteFile(want, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(want, link); err != nil {
		t.Skip(err)
	}
	if got, err := RealPath(link); err != nil || got != want {
		t.Errorf("RealPath = %q, %v; want %q", got, err, want)
	}
}

func TestRealPathErrorNamesThePath(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	_, err := RealPath(missing)
	if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), "missing") {
		t.Errorf("error = %v", err)
	}
}
