package datadir

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// configDir points os.UserConfigDir into a temporary folder and returns it.
func configDir(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	t.Setenv("HOME", base)
	t.Setenv("AppData", base)
	t.Setenv("XDG_CONFIG_HOME", "")
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestPathCreatesNothing(t *testing.T) {
	base := configDir(t)
	dir, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(base, "Spruce") {
		t.Errorf("dir = %q", dir)
	}
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Path made the folder: %v", err)
	}
}

func TestEnsureCreatesTheFolder(t *testing.T) {
	configDir(t)
	want, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := Ensure()
	if err != nil || dir != want {
		t.Fatalf("Ensure = %q, %v; want %q", dir, err, want)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Fatalf("folder not created: %v", err)
	}
	// A second call finds it.
	if again, err := Ensure(); err != nil || again != dir {
		t.Errorf("second call = %q, %v", again, err)
	}
}

func TestEnsureFailsWhereNoFolderFits(t *testing.T) {
	base := configDir(t)
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "Spruce"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if dir, err := Ensure(); err == nil {
		t.Errorf("Ensure = %q over a file", dir)
	}
}

func TestPathFallsBackToUserProfileWhenAppDataIsUnset(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows environment fallback")
	}
	base := t.TempDir()
	t.Setenv("AppData", "")
	t.Setenv("USERPROFILE", base)
	t.Setenv("HOME", "")

	dir, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(base, "AppData", "Roaming", "Spruce")
	if dir != want {
		t.Fatalf("Path = %q, want %q", dir, want)
	}
}
