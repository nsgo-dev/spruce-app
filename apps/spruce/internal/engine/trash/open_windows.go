package trash

import (
	"context"
	"fmt"
	"runtime"
	"syscall"

	"golang.org/x/sys/windows"
)

// Open shows the Recycle Bin in Explorer, through the shell's own name for its folder.
func Open(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return fmt.Errorf("trash: open the Recycle Bin: %w", err)
	}
	folder, err := windows.UTF16PtrFromString("shell:RecycleBinFolder")
	if err != nil {
		return fmt.Errorf("trash: open the Recycle Bin: %w", err)
	}
	// ShellExecute may hand the launch to shell extensions, which need COM initialized on the calling thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE (already initialized on this thread) also needs a matching CoUninitialize; RPC_E_CHANGED_MODE (initialized as multithreaded) does not, and ShellExecute works there too.
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err == nil || err == syscall.Errno(windows.S_FALSE) {
		defer windows.CoUninitialize()
	}
	if err := windows.ShellExecute(0, verb, folder, nil, nil, windows.SW_SHOWNORMAL); err != nil {
		return fmt.Errorf("trash: open the Recycle Bin: %w", err)
	}
	return nil
}
