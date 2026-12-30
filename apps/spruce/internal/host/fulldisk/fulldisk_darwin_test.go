package fulldisk

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProbe(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads unreadable files")
	}
	tcc := filepath.Join("Library", "Application Support", "com.apple.TCC", "TCC.db")
	safari := filepath.Join("Library", "Safari")
	tests := []struct {
		name  string
		setup func(t *testing.T, home string)
		want  State
	}{
		{"nothing to read", func(*testing.T, string) {}, Unknown},
		{"TCC database readable", func(t *testing.T, home string) { writeFile(t, filepath.Join(home, tcc), 0o600) }, Granted},
		{"TCC database refused", func(t *testing.T, home string) { writeFile(t, filepath.Join(home, tcc), 0o000) }, Denied},
		{"Safari readable", func(t *testing.T, home string) { mkdir(t, filepath.Join(home, safari), 0o700) }, Granted},
		{"Safari refused", func(t *testing.T, home string) { mkdir(t, filepath.Join(home, safari), 0o000) }, Denied},
		{"TCC refusal wins over Safari", func(t *testing.T, home string) {
			writeFile(t, filepath.Join(home, tcc), 0o000)
			mkdir(t, filepath.Join(home, safari), 0o700)
		}, Denied},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			tt.setup(t, home)
			if got := probe(home); got != tt.want {
				t.Errorf("probe = %v, want %v", got, tt.want)
			}
		})
	}
}

func writeFile(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	mkdir(t, filepath.Dir(path), 0o700)
	if err := os.WriteFile(path, []byte("x"), mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
}

func mkdir(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o700) })
}
