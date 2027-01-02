package fsx

import (
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// The attributes asked for, from sys/attr.h. The kernel packs them in the order of their bits, after the set it returned and the error.
const (
	attrName          = 0x00000001
	attrDevID         = 0x00000002
	attrObjType       = 0x00000008
	attrModTime       = 0x00000400
	attrFlags         = 0x00040000
	attrFileID        = 0x02000000
	attrError         = 0x20000000
	attrReturnedAttrs = 0x80000000

	attrDirMountStatus = 0x00000004

	attrFileLinkCount = 0x00000001
	attrFileAllocSize = 0x00000004
	// The data fork alone, as st_size counts; ATTR_FILE_TOTALSIZE adds the resource fork.
	attrFileDataLength = 0x00000200

	// sfFirmlink is SF_FIRMLINK of sys/stat.h: a folder of the system volume that leads to one of the data volume, as /Users does.
	sfFirmlink = 0x00800000

	commonAttrs = attrDevID | attrObjType | attrModTime | attrFlags | attrFileID
	fileAttrs   = attrFileLinkCount | attrFileAllocSize | attrFileDataLength
)

// attrList is struct attrlist.
type attrList struct {
	bitmapCount, _                 uint16
	common, volume, dir, file, ext uint32
}

// bulkTypes maps the fsobj_type_t of sys/vnode.h (VNON, VREG, VDIR, VBLK, VCHR, VLNK, VSOCK, VFIFO).
var bulkTypes = [...]fs.FileMode{fs.ModeIrregular, 0, fs.ModeDir, fs.ModeDevice, fs.ModeDevice | fs.ModeCharDevice, fs.ModeSymlink, fs.ModeSocket, fs.ModeNamedPipe}

// bulkBuffers holds the buffers of the walks going on. One holds the entries of several hundred files.
var bulkBuffers = sync.Pool{New: func() any { return new([64 << 10]byte) }}

var loadGetattrlistbulk = sync.OnceValues(func() (uintptr, error) {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY)
	if err != nil {
		return 0, err
	}
	return purego.Dlsym(lib, "getattrlistbulk")
})

// ReadEntries calls yield for every entry of the open folder f, which must not have been read yet. An error means the list is not complete; the entries before it have been yielded. The entry is only valid during the call.
//
// It reads names and attributes together with getattrlistbulk, which neither opens nor downloads a file, and takes a folder that call fails on (some file systems, a folder that may be listed but not searched) the slow way.
func ReadEntries(f *os.File, yield func(*Entry)) error {
	buf := bulkBuffers.Get().(*[64 << 10]byte)
	defer bulkBuffers.Put(buf)
	for first := true; ; first = false {
		n, err := readBulk(f, buf[:])
		if err != nil {
			if !first {
				// Starting again would yield the entries so far twice.
				return err
			}
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				return err
			}
			return readDir(f, yield)
		}
		if n == 0 {
			return nil
		}
		if err := parseBulk(f.Name(), buf[:], n, yield); err != nil {
			return err
		}
	}
}

// readBulk fills buf with the next entries of f and returns their number, 0 after the last.
func readBulk(f *os.File, buf []byte) (int, error) {
	fn, err := loadGetattrlistbulk()
	if err != nil {
		return 0, err
	}
	list := attrList{
		bitmapCount: 5, // ATTR_BIT_MAP_COUNT
		common:      attrReturnedAttrs | attrError | attrName | commonAttrs,
		dir:         attrDirMountStatus,
		file:        fileAttrs,
	}
	for {
		n, _, errno := purego.SyscallN(fn, f.Fd(), uintptr(unsafe.Pointer(&list)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
		runtime.KeepAlive(f)
		switch {
		case int32(n) >= 0:
			return int(int32(n)), nil
		case syscall.Errno(errno) != unix.EINTR:
			return 0, os.NewSyscallError("getattrlistbulk", syscall.Errno(errno))
		}
	}
}

// parseBulk yields the n entries of the folder dir that getattrlistbulk put in buf. Each field is there only when its bit is in the set the entry begins with; an entry that lacks one the walk needs, or is a mount point or a firmlink, for which the kernel describes the folder underneath, gets a stat.
func parseBulk(dir string, buf []byte, n int, yield func(*Entry)) error {
	var e Entry
	for range n {
		size := binary.NativeEndian.Uint32(buf)
		r := fieldReader(buf[4:size])
		buf = buf[size:]
		common, _, dirSet, fileSet, _ := r.u32(), r.u32(), r.u32(), r.u32(), r.u32()

		e = Entry{}
		var failed error
		if common&attrError != 0 {
			if errno := r.u32(); errno != 0 {
				failed = syscall.Errno(errno)
			}
		}
		if common&attrName == 0 {
			return errors.New("fsx: getattrlistbulk returned an entry without a name")
		}
		ref := r
		start, length := r.u32(), r.u32()
		e.Name = string(ref[start : start+length-1])
		if common&attrDevID != 0 {
			e.ID.Dev = uint64(int32(r.u32()))
		}
		if common&attrObjType != 0 {
			e.Type = fs.ModeIrregular
			if t := r.u32(); int(t) < len(bulkTypes) {
				e.Type = bulkTypes[t]
			}
		}
		if common&attrModTime != 0 {
			sec, nsec := r.u64(), r.u64()
			e.ModTime = time.Unix(int64(sec), int64(nsec))
		}
		var flags uint32
		if common&attrFlags != 0 {
			flags = r.u32()
		}
		if common&attrFileID != 0 {
			e.ID.Ino = r.u64()
		}
		covered := flags&sfFirmlink != 0
		if dirSet&attrDirMountStatus == 0 || r.u32() != 0 {
			covered = true
		}
		if fileSet&attrFileLinkCount != 0 {
			e.Linked = r.u32() > 1
		}
		if fileSet&attrFileAllocSize != 0 {
			// st_blocks counts whole blocks of 512 bytes.
			e.Alloc = (int64(r.u64()) + 511) / 512 * 512
		}
		if fileSet&attrFileDataLength != 0 {
			e.Size = int64(r.u64())
		}

		switch {
		case failed != nil:
			err := failed
			e.stat = func() (fs.FileInfo, error) { return nil, err }
		case common&commonAttrs != commonAttrs, e.Type == fs.ModeDir && covered, e.Type == 0 && fileSet&fileAttrs != fileAttrs:
			path := filepath.Join(dir, e.Name)
			e.stat = func() (fs.FileInfo, error) { return os.Lstat(path) }
			if common&attrObjType == 0 {
				// Without its type nobody knows whether to load it. When this fails the entry stays a regular file, and loading it fails again.
				_ = e.Load()
			}
		}
		yield(&e)
	}
	return nil
}

// fieldReader takes the packed fields of one entry one after another.
type fieldReader []byte

func (r *fieldReader) u32() uint32 {
	v := binary.NativeEndian.Uint32(*r)
	*r = (*r)[4:]
	return v
}

func (r *fieldReader) u64() uint64 {
	v := binary.NativeEndian.Uint64(*r)
	*r = (*r)[8:]
	return v
}
