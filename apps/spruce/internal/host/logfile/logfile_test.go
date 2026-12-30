package logfile

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestNothingIsMadeBeforeTheFirstWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Logs", "app")
	l := New(dir, &bytes.Buffer{})
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Dir(dir)) {
		t.Fatal("the folder was made without a write")
	}
	if n, err := l.Write([]byte("one\n")); n != 4 || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
	defer l.Close()
	if got := read(t, filepath.Join(dir, "spruce.log")); got != "one\n" {
		t.Errorf("log %q", got)
	}
	if runtime.GOOS == "windows" {
		return
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
		t.Errorf("folder mode %v", info.Mode().Perm())
	}
	if info, _ := os.Stat(filepath.Join(dir, "spruce.log")); info.Mode().Perm() != 0o600 {
		t.Errorf("file mode %v", info.Mode().Perm())
	}
}

func TestRotationKeepsTwoOldFiles(t *testing.T) {
	dir := t.TempDir()
	l := New(dir, &bytes.Buffer{})
	l.max = 10
	for i := range 5 {
		_, _ = fmt.Fprintf(l, "record %d\n", i)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{"spruce.log": "record 4\n", "spruce.log.1": "record 3\n", "spruce.log.2": "record 2\n"} {
		if got := read(t, filepath.Join(dir, file)); got != want {
			t.Errorf("%s = %q, want %q", file, got, want)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 3 {
		t.Errorf("%d files, want 3", len(entries))
	}

	// The size counts what an earlier run wrote.
	again := New(dir, &bytes.Buffer{})
	again.max = 10
	_, _ = again.Write([]byte("next run\n"))
	defer again.Close()
	if got := read(t, filepath.Join(dir, "spruce.log.1")); got != "record 4\n" {
		t.Errorf("the next run appended past the limit: spruce.log.1 = %q", got)
	}
}

func TestSizeLimit(t *testing.T) {
	if l := New(t.TempDir(), nil); l.max != 2<<20 {
		t.Errorf("rotates at %d bytes, want 2 MB", l.max)
	}
}

func TestARotationThatFailsKeepsLogging(t *testing.T) {
	dir := t.TempDir()
	// A folder with something in it cannot be replaced by a file.
	if err := os.MkdirAll(filepath.Join(dir, "spruce.log.1", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "spruce.log.2", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	var warn bytes.Buffer
	l := New(dir, &warn)
	l.max = 10
	for i := range 3 {
		_, _ = fmt.Fprintf(l, "record %d\n", i)
	}
	defer l.Close()
	if got := read(t, filepath.Join(dir, "spruce.log")); got != "record 0\nrecord 1\nrecord 2\n" {
		t.Errorf("log %q", got)
	}
}

func TestConcurrentWriters(t *testing.T) {
	dir := t.TempDir()
	l := New(dir, &bytes.Buffer{})
	l.max = 2000
	const writers, each = 8, 20
	var wg sync.WaitGroup
	for w := range writers {
		wg.Go(func() {
			for i := range each {
				_, _ = fmt.Fprintf(l, "writer %d record %02d\n", w, i)
			}
		})
	}
	wg.Wait()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	all := read(t, filepath.Join(dir, "spruce.log.1")) + read(t, filepath.Join(dir, "spruce.log"))
	lines := strings.Split(strings.TrimSuffix(all, "\n"), "\n")
	seen := map[string]bool{}
	for _, line := range lines {
		var w, i int
		if n, err := fmt.Sscanf(line, "writer %d record %d", &w, &i); n != 2 || err != nil {
			t.Fatalf("torn record %q", line)
		}
		seen[line] = true
	}
	if len(seen) != writers*each {
		t.Errorf("%d records, want %d", len(seen), writers*each)
	}
}

func TestAFolderThatCannotBeMadeWarnsOnce(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{filepath.Join(blocked, "Logs"), ""} {
		var warn bytes.Buffer
		l := New(dir, &warn)
		for range 3 {
			if n, err := l.Write([]byte("lost\n")); n != 5 || err != nil {
				t.Errorf("dir %q: Write = %d, %v; it must not fail the writers after it", dir, n, err)
			}
		}
		if got := strings.Count(warn.String(), "\n"); got != 1 {
			t.Errorf("dir %q: %d warnings, want 1: %q", dir, got, warn.String())
		}
	}

	// It logs again once the folder can be made.
	l := New(filepath.Join(blocked, "Logs"), &bytes.Buffer{})
	_, _ = l.Write([]byte("lost\n"))
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	_, _ = l.Write([]byte("kept\n"))
	defer l.Close()
	if got := read(t, filepath.Join(blocked, "Logs", "spruce.log")); got != "kept\n" {
		t.Errorf("log %q", got)
	}
}
