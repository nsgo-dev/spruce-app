package fsx

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A profile whose AppData\Local\Programs is a junction to another drive stopped Spruce from starting.
func TestRealPathGoesThroughJunctions(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(base, "moved", "Programs")
	want := filepath.Join(target, "Spruce", "Spruce.exe")
	if err := os.MkdirAll(filepath.Dir(want), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(want, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	junction := filepath.Join(base, "Programs")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junction, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v %s", err, out)
	}
	if got, err := RealPath(filepath.Join(junction, "Spruce", "Spruce.exe")); err != nil || got != want {
		t.Errorf("RealPath = %q, %v; want %q", got, err, want)
	}
}

func TestWithoutPrefix(t *testing.T) {
	for path, want := range map[string]string{`\\?\D:\Apps\Spruce.exe`: `D:\Apps\Spruce.exe`, `\\?\UNC\nas\apps\Spruce.exe`: `\\nas\apps\Spruce.exe`} {
		if got := withoutPrefix(path); got != want {
			t.Errorf("withoutPrefix(%q) = %q, want %q", path, got, want)
		}
	}
}
