// Package logfile keeps the app's log on disk: spruce.log in the system's log folder for the app, with the two files before it beside it as spruce.log.1 and spruce.log.2. Only the app writes it: the command line and the elevated child log to stderr, so two processes never rotate one file.
package logfile

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

const (
	name     = "spruce.log"
	maxSize  = 2 << 20
	backups  = 2
	dirMode  = 0o700
	fileMode = 0o600
)

// File is the log file. It is safe for concurrent use.
type File struct {
	dir  string
	warn io.Writer
	max  int64

	mu     sync.Mutex
	f      *os.File
	size   int64
	warned bool
}

// New returns the log file in dir, touching nothing on disk until the first Write. The first failure to open or write the file is told to warn, later ones to nobody.
func New(dir string, warn io.Writer) *File {
	return &File{dir: dir, warn: warn, max: maxSize}
}

// Write appends p, one log record, starting a new file first when it would pass the size limit. It never fails: a log that cannot be written must not stop the other places the record goes (io.MultiWriter ends at the first error), so p is dropped after the one warning, and the next Write tries again.
func (l *File) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.write(p); err != nil && !l.warned {
		l.warned = true
		_, _ = fmt.Fprintf(l.warn, "spruce: the log file cannot be written: %v\n", err)
	}
	return len(p), nil
}

func (l *File) write(p []byte) error {
	if err := l.open(); err != nil {
		return err
	}
	if l.size > 0 && l.size+int64(len(p)) > l.max {
		if err := l.rotate(); err != nil {
			return err
		}
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	return err
}

// open opens the file unless it is open, making its folder.
func (l *File) open() error {
	if l.f != nil {
		return nil
	}
	if l.dir == "" {
		return errors.New("the system has no log folder")
	}
	if err := os.MkdirAll(l.dir, dirMode); err != nil {
		return err
	}
	f, err := os.OpenFile(l.path(0), os.O_WRONLY|os.O_CREATE|os.O_APPEND, fileMode)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		return errors.Join(err, f.Close())
	}
	l.f, l.size = f, info.Size()
	return nil
}

// rotate moves each file one number up, dropping the oldest, and opens a new one. A file that cannot move (on Windows, one another process has open) is kept and written on; the next try is a full file later.
func (l *File) rotate() error {
	_ = l.f.Close()
	l.f = nil
	var err error
	for i := backups; i > 0 && err == nil; i-- {
		if err = os.Rename(l.path(i-1), l.path(i)); errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	}
	if openErr := l.open(); openErr != nil {
		return openErr
	}
	if err != nil {
		l.size = 0
	}
	return nil
}

// path is the file n rotations old, 0 being the one written.
func (l *File) path(n int) string {
	return filepath.Join(l.dir, Names()[n])
}

// Names are the names of the log files, the one written first and the oldest last. Those after the first exist once the log has grown past its limit.
func Names() []string {
	names := []string{name}
	for i := range backups {
		names = append(names, fmt.Sprintf("%s.%d", name, i+1))
	}
	return names
}

// Close closes the file; a later Write opens it again.
func (l *File) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	err := l.f.Close()
	l.f = nil
	return err
}
