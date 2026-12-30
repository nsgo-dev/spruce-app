package app

import "golang.org/x/sys/windows"

// unwritableCauses are the errors besides fs.ErrPermission (which ERROR_ACCESS_DENIED is) of a disk that takes no more writes: write-protected, full, or past the user's quota.
var unwritableCauses = []error{windows.ERROR_WRITE_PROTECT, windows.ERROR_DISK_FULL, windows.ERROR_HANDLE_DISK_FULL, windows.ERROR_DISK_QUOTA_EXCEEDED}
