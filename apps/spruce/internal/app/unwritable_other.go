//go:build !windows

package app

import "syscall"

// unwritableCauses are the errors besides fs.ErrPermission of a disk that takes no more writes: read-only, full, or past the user's quota.
var unwritableCauses = []error{syscall.EROFS, syscall.ENOSPC, syscall.EDQUOT}
