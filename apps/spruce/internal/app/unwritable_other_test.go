//go:build !windows

package app

import "syscall"

// lockCauses are what the system answers when the clean lock cannot be opened, and whether that means the data folder cannot be written.
var lockCauses = map[error]bool{
	syscall.EACCES:  true,
	syscall.EPERM:   true,
	syscall.EROFS:   true,
	syscall.ENOSPC:  true,
	syscall.EDQUOT:  true,
	syscall.EIO:     false,
	syscall.ENOTDIR: false,
	syscall.EMFILE:  false,
	syscall.ENOLCK:  false,
}
