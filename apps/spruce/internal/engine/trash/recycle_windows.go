package trash

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	ole32                           = windows.NewLazySystemDLL("ole32.dll")
	procCoCreateInstance            = ole32.NewProc("CoCreateInstance")
	procSHCreateItemFromParsingName = shell32.NewProc("SHCreateItemFromParsingName")

	clsidFileOperation           = windows.GUID{Data1: 0x3AD05575, Data2: 0x8857, Data3: 0x4850, Data4: [8]byte{0x92, 0x77, 0x11, 0xB8, 0x5B, 0xDB, 0x8E, 0x09}}
	iidFileOperation             = windows.GUID{Data1: 0x947AAB5F, Data2: 0x0A5C, Data3: 0x4C13, Data4: [8]byte{0xB4, 0xD6, 0x4B, 0xF7, 0x83, 0x6F, 0xC9, 0xF8}}
	iidFileOperationProgressSink = windows.GUID{Data1: 0x04B0F1A7, Data2: 0x9490, Data3: 0x44BC, Data4: [8]byte{0x96, 0xE1, 0x42, 0x96, 0xA3, 0x12, 0x52, 0xE2}}
	iidShellItem                 = windows.GUID{Data1: 0x43826D1E, Data2: 0xE718, Data3: 0x42EE, Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
	iidUnknown                   = windows.GUID{Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

// shobjidl_core.h constants: the places of the methods called here in their vtables, and the flags.
const (
	comRelease = 2

	shellItemGetDisplayName = 5

	fileOperationSetOperationFlags = 5
	fileOperationDeleteItem        = 18
	fileOperationPerformOperations = 21

	clsctxInprocServer = 0x1
	sigdnFileSysPath   = 0x80058000

	fofAllowUndo        = 0x0040
	fofNoUI             = 0x0004 | 0x0010 | 0x0200 | 0x0400 // FOF_SILENT, FOF_NOCONFIRMATION, FOF_NOCONFIRMMKDIR and FOF_NOERRORUI
	fofxRecycleOnDelete = 0x00080000

	tsfDeleteRecycleIfPossible = 0x80
)

const (
	hrOK          = 0
	hrAbort       = uintptr(windows.E_ABORT)
	hrNoInterface = uintptr(windows.E_NOINTERFACE)
)

// failed reports whether hr, an HRESULT in a register whose upper half is undefined, is an error.
func failed(hr uintptr) bool { return int32(hr) < 0 }

// comObject is what a COM interface pointer points to: its vtable first. The array's length only bounds the methods called here.
type comObject struct {
	vtbl *[fileOperationPerformOperations + 1]uintptr
}

// call calls method on o. The arguments may be Go pointers converted to uintptr, which the directive keeps on the heap during the call.
//
//go:uintptrescapes
func (o *comObject) call(method int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.vtbl[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return r
}

func (o *comObject) release() { o.call(comRelease) }

// shellMover moves items to the Recycle Bin with IFileOperation.
type shellMover struct {
	// capacity is how many bytes the Recycle Bin of the volume an open item is on holds, 0 when that cannot be told or the volume has none; tests replace binCapacity.
	capacity func(item windows.Handle) uint64
}

// move sends one path to the Recycle Bin, or leaves it where it is and returns ErrDoesNotFit when the bin may not keep it. Both checks are needed: Windows deletes a single file over the bin's size for good although the operation's sink is told it will be recycled, so its size is compared first, while a folder over that size and an item the user's settings delete at once are only known to the sink.
func (m shellMover) move(path string) (string, error) {
	if err := m.check(path); err != nil {
		return "", err
	}
	var at string
	err := errors.New("COM could not be initialized as single-threaded")
	withCOM(func(singleThreaded bool) {
		// On a multithreaded thread the shell would call the sink through a proxy; leaving the item in place is safer.
		if singleThreaded {
			at, err = recycle(path)
		}
	})
	return at, err
}

// check returns ErrDoesNotFit when the Recycle Bin may not keep the item at path, or why the item could not be read.
func (m shellMover) check(path string) error {
	h, info, err := openItem(path)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	dir := info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0
	if !binKeeps(dir, uint64(info.FileSizeHigh)<<32|uint64(info.FileSizeLow), m.capacity(h)) {
		return ErrDoesNotFit
	}
	return nil
}

// binKeeps reports whether a Recycle Bin of capacity bytes keeps an item: never without a capacity; a file when it is smaller, a byte stricter than Windows 11, which compares the file's length with the whole bin rather than its free room. A folder's size is left to the operation's sink.
func binKeeps(dir bool, size, capacity uint64) bool {
	return capacity > 0 && (dir || size < capacity)
}

// openItem opens the item at path itself, not what a link there points to, only to ask about it. The caller closes the handle.
func openItem(path string) (windows.Handle, windows.ByHandleFileInformation, error) {
	var info windows.ByHandleFileInformation
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, info, err
	}
	h, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, info, err
	}
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		windows.CloseHandle(h)
		return 0, info, err
	}
	return h, info, nil
}

// identify returns the volume serial number and file index of the item at path, zero when it cannot be read.
func identify(path string) (dev, ino uint64) {
	h, info, err := openItem(path)
	if err != nil {
		return 0, 0
	}
	windows.CloseHandle(h)
	return uint64(info.VolumeSerialNumber), uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow)
}

// binCapacity reads the size Explorer keeps for the Recycle Bin of the volume item is on, through junctions, mounted folders and subst drives. A network share has no volume GUID, and Explorer keeps no size for a volume without a bin or one whose bin it has not set up: both answer 0.
func binCapacity(item windows.Handle) uint64 {
	const volumeNameGUID = 0x1 // VOLUME_NAME_GUID
	name := make([]uint16, windows.MAX_PATH)
	for {
		n, err := windows.GetFinalPathNameByHandle(item, &name[0], uint32(len(name)), volumeNameGUID)
		if err != nil {
			return 0
		}
		if int(n) < len(name) {
			break
		}
		// n is the length it needs, with the terminating NUL.
		name = make([]uint16, n)
	}
	root, guid, ok := volumeOf(windows.UTF16ToString(name))
	if !ok {
		return 0
	}
	maxMB, ok := regDWORD(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\BitBucket\Volume\`+guid, "MaxCapacity")
	if !ok {
		return 0
	}
	percent := uint32(100)
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		if v, ok := regDWORD(hive, `Software\Microsoft\Windows\CurrentVersion\Policies\Explorer`, "RecycleBinSize"); ok {
			percent = min(percent, v)
		}
	}
	rootName, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return 0
	}
	var free, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(rootName, &free, &total, &totalFree); err != nil {
		return 0
	}
	return capacityOf(maxMB, percent, total)
}

// capacityOf is the size of a Recycle Bin of maxMB megabytes (MaxCapacity) capped at the policy's percent of a volume of total bytes.
func capacityOf(maxMB, percent uint32, total uint64) uint64 {
	return min(uint64(maxMB)<<20, total/100*uint64(percent))
}

// volumeOf splits the volume off a path GetFinalPathNameByHandleW wrote with VOLUME_NAME_GUID: \\?\Volume{GUID}\ and {GUID}.
func volumeOf(final string) (root, guid string, ok bool) {
	const prefix = `\\?\Volume`
	rest, found := strings.CutPrefix(final, prefix)
	end := strings.IndexByte(rest, '}')
	if !found || !strings.HasPrefix(rest, "{") || end < 0 {
		return "", "", false
	}
	guid = rest[:end+1]
	return prefix + guid + `\`, guid, true
}

func regDWORD(hive registry.Key, path, name string) (uint32, bool) {
	k, err := registry.OpenKey(hive, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer k.Close()
	v, kind, err := k.GetIntegerValue(name)
	if err != nil || kind != registry.DWORD {
		return 0, false
	}
	return uint32(v), true
}

// recycle has the shell move the item at path to the Recycle Bin without any dialog and returns where it went. It runs on a thread with COM initialized as single-threaded, on which the shell also calls the sink.
func recycle(path string) (string, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	sink := &recycleSink{vtbl: recycleSinkVtbl()}
	// The operation holds the sink, which the garbage collector cannot see, until the deferred release below, which runs first.
	defer runtime.KeepAlive(sink)
	var op, item *comObject
	if hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOperation)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidFileOperation)), uintptr(unsafe.Pointer(&op))); failed(hr) || op == nil {
		return "", shellError("CoCreateInstance", hr)
	}
	defer op.release()
	if hr, _, _ := procSHCreateItemFromParsingName.Call(uintptr(unsafe.Pointer(name)), 0,
		uintptr(unsafe.Pointer(&iidShellItem)), uintptr(unsafe.Pointer(&item))); failed(hr) || item == nil {
		return "", shellError("SHCreateItemFromParsingName", hr)
	}
	defer item.release()
	if hr := op.call(fileOperationSetOperationFlags, fofAllowUndo|fofNoUI|fofxRecycleOnDelete); failed(hr) {
		return "", shellError("SetOperationFlags", hr)
	}
	if hr := op.call(fileOperationDeleteItem, uintptr(unsafe.Pointer(item)), uintptr(unsafe.Pointer(sink))); failed(hr) {
		return "", shellError("DeleteItem", hr)
	}
	hr := op.call(fileOperationPerformOperations)
	return sink.at, sink.outcome(hr)
}

// recycleSink is the IFileOperationProgressSink of one recycle. Its memory is Go's, so releasing it frees nothing.
type recycleSink struct {
	vtbl *[19]uintptr
	refs atomic.Int32
	// refused is whether an item would have been deleted for good.
	refused bool
	// deleted is whether the shell reported a delete, with its HRESULT, whether the item is in the Recycle Bin and its path there.
	deleted, recycled bool
	result            uintptr
	at                string
}

// outcome is the error of the operation that ended with hr. What the sink saw counts first: PerformOperations answers a cancellation for an item the sink refused.
func (s *recycleSink) outcome(hr uintptr) error {
	switch {
	case s.refused:
		return ErrDoesNotFit
	case s.deleted && failed(s.result):
		return shellError("DeleteItem", s.result)
	case s.deleted && s.recycled:
		return nil
	case s.deleted:
		return ErrDeleted
	}
	return shellError("PerformOperations", hr)
}

// recycleSinkVtbl is the sink's vtable. Windows callbacks are never freed and their number is limited, so it is made once per process. Every method the package does not use accepts what it is told.
var recycleSinkVtbl = sync.OnceValue(func() *[19]uintptr {
	return &[19]uintptr{
		windows.NewCallback((*recycleSink).queryInterface),
		windows.NewCallback((*recycleSink).addRef),
		windows.NewCallback((*recycleSink).release),
		windows.NewCallback(func(s *recycleSink) uintptr { return hrOK }),                                                       // StartOperations
		windows.NewCallback(func(s *recycleSink, hr uintptr) uintptr { return hrOK }),                                           // FinishOperations
		windows.NewCallback(func(s *recycleSink, flags, item, name uintptr) uintptr { return hrOK }),                            // PreRenameItem
		windows.NewCallback(func(s *recycleSink, flags, item, name, hr, created uintptr) uintptr { return hrOK }),               // PostRenameItem
		windows.NewCallback(func(s *recycleSink, flags, item, dest, name uintptr) uintptr { return hrOK }),                      // PreMoveItem
		windows.NewCallback(func(s *recycleSink, flags, item, dest, name, hr, created uintptr) uintptr { return hrOK }),         // PostMoveItem
		windows.NewCallback(func(s *recycleSink, flags, item, dest, name uintptr) uintptr { return hrOK }),                      // PreCopyItem
		windows.NewCallback(func(s *recycleSink, flags, item, dest, name, hr, created uintptr) uintptr { return hrOK }),         // PostCopyItem
		windows.NewCallback((*recycleSink).preDeleteItem),                                                                       // PreDeleteItem
		windows.NewCallback((*recycleSink).postDeleteItem),                                                                      // PostDeleteItem
		windows.NewCallback(func(s *recycleSink, flags, dest, name uintptr) uintptr { return hrOK }),                            // PreNewItem
		windows.NewCallback(func(s *recycleSink, flags, dest, name, template, attrs, hr, item uintptr) uintptr { return hrOK }), // PostNewItem
		windows.NewCallback(func(s *recycleSink, total, done uintptr) uintptr { return hrOK }),                                  // UpdateProgress
		windows.NewCallback(func(s *recycleSink) uintptr { return hrOK }),                                                       // ResetTimer
		windows.NewCallback(func(s *recycleSink) uintptr { return hrOK }),                                                       // PauseTimer
		windows.NewCallback(func(s *recycleSink) uintptr { return hrOK }),                                                       // ResumeTimer
	}
})

func (s *recycleSink) queryInterface(iid *windows.GUID, out *unsafe.Pointer) uintptr {
	if *iid != iidUnknown && *iid != iidFileOperationProgressSink {
		*out = nil
		return hrNoInterface
	}
	*out = unsafe.Pointer(s)
	s.refs.Add(1)
	return hrOK
}

func (s *recycleSink) addRef() uintptr { return uintptr(s.refs.Add(1)) }

func (s *recycleSink) release() uintptr { return uintptr(s.refs.Add(-1)) }

// preDeleteItem cancels the operation before an item the shell would delete instead of recycling: one on a volume without a Recycle Bin, any when the user has Windows remove files at once, and the items of a folder over the bin's size, which the shell deletes one by one. flags is a DWORD, whose register's upper half is undefined.
func (s *recycleSink) preDeleteItem(flags uintptr, item *comObject) uintptr {
	if uint32(flags)&tsfDeleteRecycleIfPossible == 0 {
		s.refused = true
		return hrAbort
	}
	return hrOK
}

// postDeleteItem records the delete's HRESULT and the item now in the Recycle Bin, nil when it was deleted for good.
func (s *recycleSink) postDeleteItem(flags uintptr, item *comObject, hr uintptr, created *comObject) uintptr {
	s.deleted, s.result, s.recycled = true, hr, created != nil
	if created == nil {
		return hrOK
	}
	var name *uint16
	if !failed(created.call(shellItemGetDisplayName, sigdnFileSysPath, uintptr(unsafe.Pointer(&name)))) && name != nil {
		s.at = windows.UTF16PtrToString(name)
		windows.CoTaskMemFree(unsafe.Pointer(name))
	}
	return hrOK
}

// shellError is the error of a failed shell call, wrapping the Win32 error its HRESULT stands for so errors.Is matches fs.ErrNotExist and fs.ErrPermission. The 0x8027 codes are the shell's own (sherrors.h).
func shellError(call string, hr uintptr) error {
	code := uint32(hr)
	var cause error
	switch {
	case code>>16 == 0x8007: // HRESULT_FROM_WIN32
		cause = syscall.Errno(code & 0xFFFF)
	case code == 0x80270002, code == 0x80270021, code == 0x80270022: // COPYENGINE_E_REQUIRES_ELEVATION, _ACCESS_DENIED_SRC, _DEST
		cause = windows.ERROR_ACCESS_DENIED
	case code == 0x80270023: // COPYENGINE_E_PATH_NOT_FOUND_SRC
		cause = windows.ERROR_PATH_NOT_FOUND
	case code == 0x80270027, code == 0x80270028: // COPYENGINE_E_SHARING_VIOLATION_SRC, _DEST
		cause = windows.ERROR_SHARING_VIOLATION
	case code == 0x80270036, code == 0x80270037, code == 0x8027003A: // COPYENGINE_E_RECYCLE_FORCE_NUKE, _SIZE_TOO_BIG, _BIN_NOT_FOUND
		cause = ErrDoesNotFit
	default:
		return fmt.Errorf("%s failed with %#x", call, code)
	}
	return fmt.Errorf("%s %#x: %w", call, code, cause)
}
