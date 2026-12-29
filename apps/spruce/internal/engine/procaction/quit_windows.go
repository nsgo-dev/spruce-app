package procaction

import (
	"context"
	"errors"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"spruce/apps/spruce/internal/engine/sysinfo"
)

var postMessage = windows.NewLazySystemDLL("user32.dll").NewProc("PostMessageW")
var isCritical = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessCritical")

type closeRequest struct {
	pid  uint32
	sent bool
}

var closeWindow = windows.NewCallback(func(hwnd windows.HWND, data *closeRequest) uintptr {
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err == nil && pid == data.pid {
		const wmClose = 0x10
		if ok, _, _ := postMessage.Call(uintptr(hwnd), wmClose, 0, 0); ok != 0 {
			data.sent = true
		}
	}
	return 1
})

func quit(ctx context.Context, t sysinfo.ProcessUsage, force bool) error {
	rights := uint32(windows.PROCESS_QUERY_LIMITED_INFORMATION)
	if force {
		rights |= windows.PROCESS_TERMINATE
	}
	h, err := windows.OpenProcess(rights, false, uint32(t.PID))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	var critical uint32
	if isCritical.Find() != nil {
		return errUnsafe
	}
	if ok, _, _ := isCritical.Call(uintptr(h), uintptr(unsafe.Pointer(&critical))); ok == 0 || critical != 0 {
		return errUnsafe
	}
	var token windows.Token
	if windows.OpenProcessToken(h, windows.TOKEN_QUERY, &token) != nil {
		return errUnsafe
	}
	defer token.Close()
	owner, err := token.GetTokenUser()
	if err != nil {
		return errUnsafe
	}
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || !me.User.Sid.Equals(owner.User.Sid) {
		return errUnsafe
	}
	var start, exit, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &start, &exit, &kernel, &user) != nil || start.Nanoseconds()/1e6 != t.Created {
		return errUnsafe
	}
	path := make([]uint16, 32768)
	n := uint32(len(path))
	if windows.QueryFullProcessImageName(h, 0, &path[0], &n) != nil || !strings.EqualFold(windows.UTF16ToString(path[:n]), t.Executable) || ctx.Err() != nil {
		return errUnsafe
	}
	if force {
		return windows.TerminateProcess(h, 1)
	}
	request := closeRequest{pid: uint32(t.PID)}
	if err := windows.EnumWindows(closeWindow, unsafe.Pointer(&request)); err != nil {
		return err
	}
	if !request.sent {
		return errors.New("no window accepted WM_CLOSE")
	}
	return nil
}
