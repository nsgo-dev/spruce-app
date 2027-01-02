package fsx

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// list reads dir with read and loads every entry; errs holds the entries that could not be loaded.
func list(t *testing.T, dir string, read func(*os.File, func(*Entry)) error) (entries map[string]Entry, errs map[string]error) {
	t.Helper()
	f, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	entries, errs = map[string]Entry{}, map[string]error{}
	err = read(f, func(e *Entry) {
		if _, dup := entries[e.Name]; dup {
			t.Errorf("%s lists %q twice", dir, e.Name)
		}
		err := e.Load()
		got := *e
		got.stat = nil
		entries[e.Name] = got
		if err != nil {
			errs[e.Name] = err
		}
	})
	if err != nil {
		t.Errorf("%s: %v", dir, err)
	}
	return entries, errs
}

// compareReaders lists dir with both readers and fails on any difference in what the walks use.
func compareReaders(t *testing.T, dir string) map[string]Entry {
	t.Helper()
	bulk, bulkErrs := list(t, dir, ReadEntries)
	slow, slowErrs := list(t, dir, readDir)
	if len(bulk) != len(slow) {
		t.Errorf("%s: %d entries, ReadDir has %d", dir, len(bulk), len(slow))
	}
	for name, want := range slow {
		got, ok := bulk[name]
		if !ok {
			t.Errorf("%s: no %q", dir, name)
			continue
		}
		if want.Type != 0 {
			// Only a file's sizes and links are used and asked for.
			got.Size, got.Alloc, got.Linked = 0, 0, false
			want.Size, want.Alloc, want.Linked = 0, 0, false
		}
		if got.Type != want.Type || got.Size != want.Size || got.Alloc != want.Alloc || got.ID != want.ID || got.Linked != want.Linked || !got.ModTime.Equal(want.ModTime) {
			t.Errorf("%s: %q is\n%+v, ReadDir has\n%+v", dir, name, got, want)
		}
	}
	if !maps.EqualFunc(bulkErrs, slowErrs, func(a, b error) bool { return errors.Is(a, fs.ErrPermission) == errors.Is(b, fs.ErrPermission) }) {
		t.Errorf("%s: errors %v, ReadDir has %v", dir, bulkErrs, slowErrs)
	}
	return bulk
}

func TestReadEntriesMatchesReadDir(t *testing.T) {
	root := resolve(t, t.TempDir())
	write(t, filepath.Join(root, "empty.txt"), 0)
	write(t, filepath.Join(root, "plain.txt"), 5000)
	write(t, filepath.Join(root, "sub", "inner.txt"), 10)
	write(t, filepath.Join(root, "資料 café e\u0301 🗂.txt"), 20)
	write(t, filepath.Join(root, strings.Repeat("n", 255)), 30)
	write(t, filepath.Join(root, "first.bin"), 9000)
	if err := os.Link(filepath.Join(root, "first.bin"), filepath.Join(root, "sub", "second.bin")); err != nil {
		t.Fatal(err)
	}
	symlink(t, filepath.Join(root, "sub"), filepath.Join(root, "link-to-folder"))
	symlink(t, "nowhere", filepath.Join(root, "broken-link"))
	if err := unix.Mkfifo(filepath.Join(root, "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(filepath.Join(root, "empty.txt"), 4<<20); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "forked.txt"), 100)
	if err := unix.Setxattr(filepath.Join(root, "forked.txt"), "com.apple.ResourceFork", make([]byte, 20_000), 0); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "text"), 300_000)
	if out, err := exec.CommandContext(t.Context(), "/usr/bin/ditto", "--noclone", "--hfsCompression", filepath.Join(root, "text"), filepath.Join(root, "compressed")).CombinedOutput(); err != nil {
		t.Fatalf("ditto: %v: %s", err, out)
	}
	when := time.Date(2026, 1, 2, 3, 4, 5, 123_456_789, time.UTC)
	before1970 := time.Date(1965, 1, 2, 3, 4, 5, 987_654_321, time.UTC)
	for name, at := range map[string]time.Time{"plain.txt": when, "sub": when, "forked.txt": before1970} {
		if err := os.Chtimes(filepath.Join(root, name), at, at); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"empty", "locked", "listable"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(root, "listable", "a.txt"), 10)
	write(t, filepath.Join(root, "listable", "b", "c.txt"), 10)

	all := compareReaders(t, root)
	if e := all["first.bin"]; !e.Linked || e.Size != 9000 || e.ID.Ino == 0 {
		t.Errorf("first.bin %+v, want a linked file of 9000 bytes", e)
	}
	if e := all["plain.txt"]; e.Linked || !e.ModTime.Equal(when) {
		t.Errorf("plain.txt %+v, want one link and %v", e, when)
	}
	if e := all["compressed"]; e.Size != 300_000 || e.Alloc >= e.Size {
		t.Errorf("compressed %+v, want 300000 bytes in less space", e)
	}
	if second := compareReaders(t, filepath.Join(root, "sub"))["second.bin"]; second.ID != all["first.bin"].ID {
		t.Errorf("the hard links are %+v and %+v", second.ID, all["first.bin"].ID)
	}
	if got := compareReaders(t, filepath.Join(root, "empty")); len(got) != 0 {
		t.Errorf("the empty folder lists %v", got)
	}

	if os.Getuid() == 0 {
		t.Skip("root reads every folder")
	}
	for name, mode := range map[string]fs.FileMode{"locked": 0, "listable": 0o444} {
		dir := filepath.Join(root, name)
		if err := os.Chmod(dir, mode); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	}
	compareReaders(t, root)
	// A folder that may be listed but not searched names its entries and refuses the rest.
	if _, errs := list(t, filepath.Join(root, "listable"), ReadEntries); len(errs) != 2 {
		t.Errorf("errors %v, want one for each of 2 entries", errs)
	}
	compareReaders(t, filepath.Join(root, "listable"))
	res, err := DirSize(t.Context(), root, SizeOptions{})
	if err != nil || res.Denied != 3 || res.Errors != 0 {
		t.Errorf("DirSize %+v, %v; want the locked folder and the 2 entries of the other denied", res, err)
	}
}

// TestReadBulkAnswers fails when the kernel refuses the call, which ReadEntries would hide by reading every folder the slow way.
func TestReadBulkAnswers(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a.txt"), 10)
	write(t, filepath.Join(root, "b", "c.txt"), 10)
	f, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	buf := make([]byte, 4<<10)
	n, err := readBulk(f, buf)
	if err != nil || n != 2 {
		t.Fatalf("%d entries and %v, want 2", n, err)
	}
	if err := parseBulk(root, buf, n, func(e *Entry) {
		if e.stat != nil {
			t.Errorf("%q still needs an lstat", e.Name)
		}
	}); err != nil {
		t.Error(err)
	}
	if n, err := readBulk(f, buf); n != 0 || err != nil {
		t.Errorf("%d entries and %v after the last, want none", n, err)
	}
}

// TestReadEntriesOverSeveralReads lists a folder whose names alone are more than one buffer holds, and one that fails between two reads.
func TestReadEntriesOverSeveralReads(t *testing.T) {
	root := resolve(t, t.TempDir())
	const files = 1200
	for i := range files {
		write(t, filepath.Join(root, strings.Repeat("x", 100)+strconv.Itoa(i)), i%3)
	}
	if got := compareReaders(t, root); len(got) != files {
		t.Errorf("%d entries, want %d", len(got), files)
	}

	f, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	err = ReadEntries(f, func(e *Entry) {
		if seen[e.Name] {
			t.Errorf("%q came twice", e.Name)
		}
		seen[e.Name] = true
		f.Close()
	})
	if err == nil || len(seen) == 0 || len(seen) >= files {
		t.Errorf("%d entries and %v from a folder that failed halfway", len(seen), err)
	}
}

// TestReadEntriesSeesMountedVolumes checks the volumes of mount points, for which getattrlistbulk names the volume of the covered folder, and the firmlinks of the startup disk.
func TestReadEntriesSeesMountedVolumes(t *testing.T) {
	compareReaders(t, "/System/Volumes")
	top, err := Lstat("/")
	if err != nil {
		t.Fatal(err)
	}
	if dev := compareReaders(t, "/")["dev"]; dev.Type != fs.ModeDir || dev.ID.Dev == top.ID.Dev {
		t.Errorf("/dev %+v is on the volume of / (%d)", dev, top.ID.Dev)
	}
}

// packed builds an entry as getattrlistbulk packs it: the sets returned, fields and the name after them. nameAt is the index of the name's reference in fields.
func packed(common, dir, file uint32, fields []uint32, nameAt int, name string) []byte {
	fields[nameAt] = uint32(4 * (len(fields) - nameAt))
	fields[nameAt+1] = uint32(len(name) + 1)
	size := 4 + 20 + 4*len(fields) + (len(name)+4)/4*4
	b := binary.NativeEndian.AppendUint32(nil, uint32(size))
	for _, v := range append([]uint32{common, 0, dir, file, 0}, fields...) {
		b = binary.NativeEndian.AppendUint32(b, v)
	}
	return append(append(b, name...), make([]byte, size-len(b)-len(name))...)
}

// TestParseBulkPartialEntries reads the entries the kernel could not describe in full, which no folder here brings about.
func TestParseBulkPartialEntries(t *testing.T) {
	dir := resolve(t, t.TempDir())
	write(t, filepath.Join(dir, "file"), 1234)
	if err := os.Mkdir(filepath.Join(dir, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	const regular, folder = 1, 2
	var buf []byte
	for _, b := range [][]byte{
		packed(attrReturnedAttrs|attrError|attrName|attrObjType, 0, 0, []uint32{uint32(syscall.EACCES), 0, 0, regular}, 1, "denied"),
		packed(attrReturnedAttrs|attrError|attrName, 0, 0, []uint32{uint32(syscall.EIO), 0, 0}, 1, "broken"),
		packed(attrReturnedAttrs|attrName|attrObjType, 0, 0, []uint32{0, 0, regular}, 0, "file"),
		packed(attrReturnedAttrs|attrName, 0, 0, []uint32{0, 0}, 0, "folder"),
		packed(attrReturnedAttrs|attrName, 0, 0, []uint32{0, 0}, 0, "gone"),
	} {
		buf = append(buf, b...)
	}
	got, errs := list(t, dir, func(_ *os.File, yield func(*Entry)) error { return parseBulk(dir, buf, 5, yield) })
	if len(got) != 5 || len(errs) != 3 || !errors.Is(errs["denied"], fs.ErrPermission) || !errors.Is(errs["broken"], syscall.EIO) || !errors.Is(errs["gone"], fs.ErrNotExist) {
		t.Errorf("entries %+v, errors %v", got, errs)
	}
	if got["broken"].Type != 0 || got["gone"].Type != 0 {
		t.Error("an entry without a type is not one the walks count as failed")
	}
	for _, name := range []string{"file", "folder"} {
		want, err := Lstat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if e := got[name]; e.Type != want.Type || e.Size != want.Size || e.Alloc != want.Alloc || e.ID != want.ID {
			t.Errorf("%s %+v, want %+v", name, e, want)
		}
	}

	nameless := packed(attrReturnedAttrs|attrObjType, 0, 0, []uint32{0, 0, folder}, 0, "")
	if err := parseBulk(dir, nameless, 1, func(e *Entry) { t.Errorf("yielded %+v", e) }); err == nil {
		t.Error("an entry without a name was read")
	}
}
