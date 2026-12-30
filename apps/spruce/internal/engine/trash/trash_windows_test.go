package trash

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// TestShellStructLayout checks the struct against the size the 64-bit Windows SDK gives it, so a field change that breaks the ABI fails here rather than in the shell.
func TestShellStructLayout(t *testing.T) {
	if got := unsafe.Sizeof(shQueryRBInfo{}); got != 24 {
		t.Errorf("SHQUERYRBINFO is %d bytes, want 24", got)
	}
}

func TestBinKeeps(t *testing.T) {
	const mb = 1 << 20
	for name, c := range map[string]struct {
		dir            bool
		size, capacity uint64
		want           bool
	}{
		"small file":                {false, 3 * mb, 7167 * mb, true},
		"a byte under":              {false, mb - 1, mb, true},
		"exactly the bin's size":    {false, mb, mb, false},
		"a byte over":               {false, mb + 1, mb, false},
		"empty file, no capacity":   {false, 0, 0, false},
		"folder, sized by the sink": {true, 0, mb, true},
		"folder, no capacity":       {true, 0, 0, false},
	} {
		if got := binKeeps(c.dir, c.size, c.capacity); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestCapacityOf(t *testing.T) {
	const mb = 1 << 20
	for _, c := range []struct {
		maxMB, percent uint32
		total, want    uint64
	}{
		{7167, 100, 200_000 * mb, 7167 * mb},
		{0, 100, 200_000 * mb, 0},
		// The policy caps the bin at a part of the volume.
		{7167, 1, 100 * mb, mb},
		{7167, 0, 100 * mb, 0},
		{7167, 100, 0, 0},
		{0xFFFFFFFF, 100, 100 << 50, 0xFFFFFFFF * mb},
	} {
		if got := capacityOf(c.maxMB, c.percent, c.total); got != c.want {
			t.Errorf("capacityOf(%d, %d, %d) = %d, want %d", c.maxMB, c.percent, c.total, got, c.want)
		}
	}
}

func TestVolumeOf(t *testing.T) {
	const guid = "{01234567-89ab-cdef-0123-456789abcdef}"
	root, got, ok := volumeOf(`\\?\Volume` + guid + `\Users\me\a}.txt`)
	if !ok || root != `\\?\Volume`+guid+`\` || got != guid {
		t.Errorf("volumeOf = %q, %q, %v", root, got, ok)
	}
	for _, p := range []string{"", `C:\a`, `\\?\UNC\server\share\a}`, `\\?\Volume{0123`, `\\?\Volumes}`} {
		if root, _, ok := volumeOf(p); ok {
			t.Errorf("volumeOf(%q) = %q", p, root)
		}
	}
}

func TestSinkRefusesWhatWouldBeDeleted(t *testing.T) {
	var s recycleSink
	// The upper half of a DWORD's register is undefined.
	if hr := s.preDeleteItem(0xDEADBEEF<<32|tsfDeleteRecycleIfPossible, nil); hr != hrOK || s.refused {
		t.Errorf("an item to recycle: %#x, refused %v", hr, s.refused)
	}
	if hr := s.preDeleteItem(0xDEADBE80<<32|0x2, nil); uint32(hr) != 0x80004004 || !s.refused {
		t.Errorf("an item to delete: %#x, refused %v", hr, s.refused)
	}
	// The shell answers a cancellation for a refused item.
	if err := s.outcome(0x80270000); !errors.Is(err, ErrDoesNotFit) {
		t.Errorf("outcome %v", err)
	}
}

func TestSinkOutcome(t *testing.T) {
	const garbage = 0xDEADBEEF << 32
	recycled := recycleSink{deleted: true, recycled: true, result: garbage | 0x00270008} // COPYENGINE_S_DONT_PROCESS_CHILDREN
	if err := recycled.outcome(hrOK); err != nil {
		t.Errorf("recycled: %v", err)
	}
	for name, c := range map[string]struct {
		s    *recycleSink
		hr   uintptr
		want error
	}{
		"deleted for good":  {&recycleSink{deleted: true}, hrOK, ErrDeleted},
		"delete denied":     {&recycleSink{deleted: true, result: garbage | 0x80270021}, hrOK, fs.ErrPermission},
		"gone":              {&recycleSink{}, garbage | 0x80070002, fs.ErrNotExist},
		"in use":            {&recycleSink{deleted: true, result: 0x80270027}, hrOK, windows.ERROR_SHARING_VIOLATION},
		"over the bin size": {&recycleSink{deleted: true, result: 0x80270037}, hrOK, ErrDoesNotFit},
	} {
		if err := c.s.outcome(c.hr); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	// Nothing reported means nothing is known to have moved.
	if err := (&recycleSink{}).outcome(hrOK); err == nil {
		t.Error("an operation that reported no delete succeeded")
	}
}

func TestSinkVtable(t *testing.T) {
	vtbl := recycleSinkVtbl()
	if vtbl != recycleSinkVtbl() {
		t.Error("the vtable is made again; Windows callbacks are never freed")
	}
	// Called as the shell does, through the vtable.
	s := &recycleSink{vtbl: vtbl}
	ask := func(iid *windows.GUID) (uintptr, *recycleSink) {
		var out *recycleSink
		hr, _, _ := syscall.SyscallN(vtbl[0], uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
		return hr, out
	}
	if hr, got := ask(&iidFileOperationProgressSink); failed(hr) || got != s || s.refs.Load() != 1 {
		t.Errorf("QueryInterface(IFileOperationProgressSink) = %#x, %p, %d references", hr, got, s.refs.Load())
	}
	if hr, got := ask(&iidShellItem); uint32(hr) != 0x80004002 || got != nil {
		t.Errorf("QueryInterface(IShellItem) = %#x, %p", hr, got)
	}
	if hr, _, _ := syscall.SyscallN(vtbl[11], uintptr(unsafe.Pointer(s)), 0, 0); !failed(hr) || !s.refused {
		t.Errorf("PreDeleteItem without the recycle flag = %#x, refused %v", hr, s.refused)
	}
}

// The tests below move items they made in their own temporary folder to the real Recycle Bin of its volume, and take them out of it again. They need nothing beside the test binary.

// sized is a bin whose shell keeps capacity bytes as far as the check before the operation knows.
func sized(capacity uint64) Bin {
	return &windowsBin{mover: shellMover{capacity: func(windows.Handle) uint64 { return capacity }}}
}

const plenty = 1 << 40

func write(t *testing.T, path string, content []byte) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// moveOne moves path with b and, when it was recycled, removes it from the Recycle Bin after the test: the item ($R…) and the shell's record of it ($I…).
func moveOne(t *testing.T, b Bin, path string) Outcome {
	t.Helper()
	out, err := b.MoveToTrash(t.Context(), []string{path})
	if err != nil || len(out) != 1 {
		t.Fatalf("outcomes %+v, %v", out, err)
	}
	if at := out[0].TrashedPath; at != "" {
		t.Cleanup(func() {
			dir, base := filepath.Split(at)
			if !strings.Contains(strings.ToLower(dir), `\$recycle.bin\`) || !strings.HasPrefix(base, "$R") {
				t.Errorf("%s is not an item of the Recycle Bin; it is left there", at)
				return
			}
			for _, p := range []string{at, dir + "$I" + strings.TrimPrefix(base, "$R")} {
				if err := os.RemoveAll(p); err != nil {
					t.Error(err)
				}
			}
		})
	}
	return out[0]
}

// recycledFrom checks that o says path is in the Recycle Bin, that it is gone from path, and that the item there has the identity it had before.
func recycledFrom(t *testing.T, o Outcome, path string, dev, ino uint64) {
	t.Helper()
	if o.Err != nil {
		t.Fatal(o.Err)
	}
	if o.TrashedPath == "" {
		t.Fatal("the shell did not say where the item went")
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s is still there: %v", path, err)
	}
	if _, err := os.Lstat(o.TrashedPath); err != nil {
		t.Error(err)
	}
	if o.Ino == 0 || o.Dev != dev || o.Ino != ino {
		t.Errorf("identity %d/%d in the Recycle Bin, want %d/%d", o.Dev, o.Ino, dev, ino)
	}
}

// staysIn checks that o was refused and path still holds want.
func staysIn(t *testing.T, o Outcome, path string, want []byte) {
	t.Helper()
	if !errors.Is(o.Err, ErrDoesNotFit) || o.TrashedPath != "" || o.Ino != 0 {
		t.Errorf("outcome %+v, want ErrDoesNotFit", o)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s was touched: %d bytes, %v", path, len(got), err)
	}
}

func TestRecycleFile(t *testing.T) {
	content := []byte("recycled by a Spruce test")
	path := write(t, filepath.Join(t.TempDir(), "回收 测试.txt"), content)
	dev, ino := identify(path)
	o := moveOne(t, sized(plenty), path)
	recycledFrom(t, o, path, dev, ino)
	if got, err := os.ReadFile(o.TrashedPath); err != nil || !bytes.Equal(got, content) {
		t.Errorf("the recycled file holds %q, %v", got, err)
	}
}

func TestRecycleFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "folder")
	content := []byte("inside")
	write(t, filepath.Join(dir, "a.txt"), content)
	write(t, filepath.Join(dir, "sub", "b.txt"), content)
	dev, ino := identify(dir)
	o := moveOne(t, sized(plenty), dir)
	recycledFrom(t, o, dir, dev, ino)
	if got, err := os.ReadFile(filepath.Join(o.TrashedPath, "sub", "b.txt")); err != nil || !bytes.Equal(got, content) {
		t.Errorf("the recycled folder holds %q, %v", got, err)
	}
}

// TestRecycleWithSystemBin goes through the capacity Explorer keeps for the temporary folder's volume.
func TestRecycleWithSystemBin(t *testing.T) {
	path := write(t, filepath.Join(t.TempDir(), "a.txt"), []byte("a"))
	h, _, err := openItem(path)
	if err != nil {
		t.Fatal(err)
	}
	capacity := binCapacity(h)
	windows.CloseHandle(h)
	t.Logf("the Recycle Bin of the temporary folder's volume keeps %d bytes", capacity)
	if capacity == 0 {
		staysIn(t, moveOne(t, System(), path), path, []byte("a"))
		t.Skip("Explorer keeps no Recycle Bin size for this volume, so only the refusal was checked")
	}
	dev, ino := identify(path)
	recycledFrom(t, moveOne(t, System(), path), path, dev, ino)
}

func TestRecycleMissing(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{filepath.Join(dir, "gone.txt"), filepath.Join(dir, "no folder", "gone.txt")} {
		if o := moveOne(t, sized(plenty), p); !errors.Is(o.Err, fs.ErrNotExist) {
			t.Errorf("%s: %v, want fs.ErrNotExist", p, o.Err)
		}
	}
	// The shell's own answer, for an item that goes away after the check.
	withCOM(func(bool) {
		if _, err := recycle(filepath.Join(dir, "gone.txt")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("recycle: %v, want fs.ErrNotExist", err)
		}
	})
}

func TestRecycleRefusesBeforeTheOperation(t *testing.T) {
	content := []byte("0123456789")
	path := write(t, filepath.Join(t.TempDir(), "folder", "a.bin"), content)
	staysIn(t, moveOne(t, sized(9), path), path, content)
	staysIn(t, moveOne(t, sized(10), path), path, content)
	staysIn(t, moveOne(t, sized(0), path), path, content)
	staysIn(t, moveOne(t, sized(0), filepath.Dir(path)), path, content)
}

// TestRecycleWithoutBin reaches the temporary folder through the computer's own administrative share, which has no Recycle Bin, where an administrator may. With the check before the operation told there is room, only the sink keeps Windows from deleting the items.
func TestRecycleWithoutBin(t *testing.T) {
	dir := t.TempDir()
	drive := filepath.VolumeName(dir)
	if len(drive) != 2 {
		t.Skipf("the temporary folder %s is not on a drive letter", dir)
	}
	share := `\\localhost\` + drive[:1] + `$` + dir[2:]
	content := []byte("must stay")
	path := write(t, filepath.Join(dir, "folder", "a.txt"), content)
	if _, err := os.Stat(share); err != nil {
		t.Skipf("the administrative share cannot be read: %v", err)
	}
	remote := filepath.Join(share, "folder", "a.txt")
	for name, b := range map[string]Bin{"system": System(), "sink": sized(plenty)} {
		t.Run(name, func(t *testing.T) {
			staysIn(t, moveOne(t, b, remote), path, content)
			staysIn(t, moveOne(t, b, filepath.Dir(remote)), path, content)
		})
	}
}

// TestRecycleOverRealCapacity fills a small scratch volume named by SPRUCE_TEST_SMALL_VOLUME (such as X:\ on a virtual disk of 200 MB) past its Recycle Bin: a file over the bin's size and a folder whose files are only together over it must both stay. It is not run on an ordinary volume, whose bin would take gigabytes to exceed.
func TestRecycleOverRealCapacity(t *testing.T) {
	volume := os.Getenv("SPRUCE_TEST_SMALL_VOLUME")
	if volume == "" {
		t.Skip("SPRUCE_TEST_SMALL_VOLUME names no scratch volume")
	}
	dir, err := os.MkdirTemp(volume, "spruce-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	h, _, err := openItem(dir)
	if err != nil {
		t.Fatal(err)
	}
	capacity := binCapacity(h)
	windows.CloseHandle(h)
	if capacity == 0 || capacity > 256<<20 {
		t.Fatalf("the Recycle Bin of %s keeps %d bytes; the test needs one that Explorer has set up, of at most 256 MB", volume, capacity)
	}
	t.Logf("the Recycle Bin of %s keeps %d bytes", volume, capacity)
	part := bytes.Repeat([]byte("spruce.."), int(capacity/8*6/10))
	a, b := write(t, filepath.Join(dir, "folder", "a.bin"), part), write(t, filepath.Join(dir, "folder", "b.bin"), part)
	o := moveOne(t, System(), filepath.Join(dir, "folder"))
	staysIn(t, o, a, part)
	staysIn(t, o, b, part)
	if err := os.RemoveAll(filepath.Join(dir, "folder")); err != nil {
		t.Fatal(err)
	}
	whole := bytes.Repeat([]byte("spruce.."), int(capacity/8)+1)
	big := write(t, filepath.Join(dir, "big.bin"), whole)
	staysIn(t, moveOne(t, System(), big), big, whole)
	small := write(t, filepath.Join(dir, "small.bin"), []byte("fits"))
	dev, ino := identify(small)
	recycledFrom(t, moveOne(t, System(), small), small, dev, ino)
}
