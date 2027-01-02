package fsx

import "io/fs"

// usage returns a file's size: Windows reports no allocation size without opening the file, and Explorer's sizes are file sizes too. Hard links are not detected (that needs a handle per file), so linked files count once per link. No volume is reported either: another one is reachable only through a mount point, a reparse point the walk never follows.
func usage(info fs.FileInfo) (alloc int64, id FileID, linked bool) {
	return info.Size(), FileID{}, false
}
