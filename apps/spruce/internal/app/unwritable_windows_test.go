package app

import "golang.org/x/sys/windows"

// lockCauses are what the system answers when the clean lock cannot be opened, and whether that means the data folder cannot be written.
var lockCauses = map[error]bool{
	windows.ERROR_ACCESS_DENIED:       true,
	windows.ERROR_WRITE_PROTECT:       true,
	windows.ERROR_DISK_FULL:           true,
	windows.ERROR_HANDLE_DISK_FULL:    true,
	windows.ERROR_DISK_QUOTA_EXCEEDED: true,
	windows.ERROR_SHARING_VIOLATION:   false,
	windows.ERROR_NOT_READY:           false,
	windows.ERROR_TOO_MANY_OPEN_FILES: false,
}
