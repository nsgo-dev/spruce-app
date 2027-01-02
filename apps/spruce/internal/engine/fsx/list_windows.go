package fsx

import "os"

// ReadEntries calls yield for every entry of the open folder f, which must not have been read yet. An error means the list is not complete; the entries before it have been yielded. The entry is only valid during the call.
func ReadEntries(f *os.File, yield func(*Entry)) error {
	return readDir(f, yield)
}
