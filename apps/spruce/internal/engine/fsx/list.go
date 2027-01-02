package fsx

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"time"
)

// FileID identifies a file across hard links (device and inode); it is zero on Windows, where neither is known without opening the file.
type FileID struct{ Dev, Ino uint64 }

// Entry is one entry of a folder as ReadEntries lists it. Name and Type are always set, the rest only after Load.
type Entry struct {
	Name string
	// Type holds the type bits of the entry, as fs.DirEntry.Type: 0 for a regular file, fs.ModeDir for a folder.
	Type fs.FileMode
	// Size is a file's size, Alloc the space it takes on disk (see usage).
	Size, Alloc int64
	ModTime     time.Time
	// ID.Dev is the volume the entry is on, for a mount point the mounted one.
	ID FileID
	// Linked is set on a file with other hard links.
	Linked bool

	// stat reads what the listing left out; nil when it left out nothing.
	stat func() (fs.FileInfo, error)
}

// Load reads what the listing of the folder did not tell about the entry. It is a call of its own so that an entry the walk skips is never looked at.
func (e *Entry) Load() error {
	if e.stat == nil {
		return nil
	}
	info, err := e.stat()
	if err != nil {
		return err
	}
	e.stat = nil
	e.fill(info)
	return nil
}

func (e *Entry) fill(info fs.FileInfo) {
	e.Type, e.Size, e.ModTime = info.Mode().Type(), info.Size(), info.ModTime()
	e.Alloc, e.ID, e.Linked = usage(info)
}

// Lstat returns the entry at path itself, never what a symlink there points to.
func Lstat(path string) (Entry, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return Entry{}, err
	}
	e := Entry{Name: info.Name()}
	e.fill(info)
	return e, nil
}

// readDir is ReadEntries over os.File.ReadDir, with a stat for every entry that is loaded.
func readDir(f *os.File, yield func(*Entry)) error {
	for {
		entries, err := f.ReadDir(512)
		for _, d := range entries {
			yield(&Entry{Name: d.Name(), Type: d.Type(), stat: d.Info})
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
