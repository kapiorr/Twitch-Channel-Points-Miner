package logging

import (
	"os"
	"sync"
)

// maxLogFileSize is how large a log file grows before it is set aside. With
// the one set aside before it, a log takes twice this at most.
const maxLogFileSize = 20 << 20

// rotatingFile is a log file that starts again once it is full. The full one
// is kept next to it with ".1" added to its name, replacing the one before.
type rotatingFile struct {
	mu    sync.Mutex
	path  string
	limit int64
	size  int64
	// file is nil once closed, and while a full one could not be replaced.
	file   *os.File
	closed bool
}

func openRotatingFile(path string, limit int64) (*rotatingFile, error) {
	f := &rotatingFile{path: path, limit: limit}
	if err := f.open(); err != nil {
		return nil, err
	}
	return f, nil
}

func (f *rotatingFile) Write(line []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return 0, os.ErrClosed
	}
	if f.file == nil {
		if err := f.open(); err != nil {
			return 0, err
		}
	}
	if f.size > 0 && f.size+int64(len(line)) > f.limit {
		if err := f.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := f.file.Write(line)
	f.size += int64(n)
	return n, err
}

func (f *rotatingFile) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return f.close()
}

// rotate sets the full file aside. A file that can't be renamed, because
// something else has it open, just keeps growing.
func (f *rotatingFile) rotate() error {
	if err := f.close(); err != nil {
		return err
	}
	_ = os.Rename(f.path, f.path+".1")
	return f.open()
}

func (f *rotatingFile) open() error {
	file, err := os.OpenFile(f.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return err
	}
	f.file, f.size = file, info.Size()
	return nil
}

func (f *rotatingFile) close() error {
	if f.file == nil {
		return nil
	}
	err := f.file.Close()
	f.file = nil
	return err
}
