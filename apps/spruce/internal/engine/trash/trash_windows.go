package trash

import (
	"context"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32                = windows.NewLazySystemDLL("shell32.dll")
	procSHQueryRecycleBinW = shell32.NewProc("SHQueryRecycleBinW")
	procSHEmptyRecycleBinW = shell32.NewProc("SHEmptyRecycleBinW")
)

// shellapi.h constants.
const (
	sherbNoConfirmation = 0x1
	sherbNoProgressUI   = 0x2
	sherbNoSound        = 0x4
)

// shQueryRBInfo is SHQUERYRBINFO.
type shQueryRBInfo struct {
	cbSize      uint32
	i64Size     int64
	i64NumItems int64
}

// withCOM runs fn on one OS thread with COM initialized as single-threaded, as shell file operations require, and tells it whether that succeeded.
func withCOM(fn func(singleThreaded bool)) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE (already initialized on this thread) also needs a matching CoUninitialize; RPC_E_CHANGED_MODE (initialized as multithreaded) does not.
	err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE)
	singleThreaded := err == nil || err == syscall.Errno(windows.S_FALSE)
	if singleThreaded {
		defer windows.CoUninitialize()
	}
	fn(singleThreaded)
}

type windowsBin struct{ mover mover }

func systemBin() Bin { return &windowsBin{mover: shellMover{capacity: binCapacity}} }

func (b *windowsBin) MoveToTrash(ctx context.Context, paths []string) ([]Outcome, error) {
	out, err := moveAll(ctx, b.mover, paths)
	for i := range out {
		if out[i].Err == nil && out[i].TrashedPath != "" {
			out[i].Dev, out[i].Ino = identify(out[i].TrashedPath)
		}
	}
	return out, err
}

func (b *windowsBin) Size(ctx context.Context) (TrashUsage, error) {
	if err := ctx.Err(); err != nil {
		return TrashUsage{}, err
	}
	info := shQueryRBInfo{cbSize: uint32(unsafe.Sizeof(shQueryRBInfo{}))}
	if hr, _, _ := procSHQueryRecycleBinW.Call(0, uintptr(unsafe.Pointer(&info))); hr != 0 {
		return TrashUsage{}, fmt.Errorf("trash: SHQueryRecycleBinW: %w", syscall.Errno(hr))
	}
	return TrashUsage{Bytes: info.i64Size, Items: info.i64NumItems}, nil
}

func (b *windowsBin) Empty(ctx context.Context) (TrashUsage, error) {
	before, err := b.Size(ctx)
	if err != nil {
		return TrashUsage{}, err
	}
	if before.Items == 0 {
		return TrashUsage{}, nil
	}
	var hr uintptr
	// Emptying works on a multithreaded thread too.
	withCOM(func(bool) {
		hr, _, _ = procSHEmptyRecycleBinW.Call(0, 0, sherbNoConfirmation|sherbNoProgressUI|sherbNoSound)
	})
	if hr != 0 {
		return TrashUsage{}, fmt.Errorf("trash: SHEmptyRecycleBinW: %w", syscall.Errno(hr))
	}
	after, err := b.Size(ctx)
	if err != nil {
		return before, nil
	}
	return TrashUsage{Bytes: max(0, before.Bytes-after.Bytes), Items: max(0, before.Items-after.Items)}, nil
}
