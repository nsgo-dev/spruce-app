package fsx

import (
	"io/fs"
	"syscall"
)

// usage returns the space a file takes on disk (its allocated 512-byte blocks), its identity and whether it has other hard links, which DirSize must count once and SafeRemove frees only with the last link.
func usage(info fs.FileInfo) (alloc int64, id FileID, linked bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.Size(), FileID{}, false
	}
	return st.Blocks * 512, FileID{Dev: uint64(st.Dev), Ino: st.Ino}, st.Nlink > 1
}
