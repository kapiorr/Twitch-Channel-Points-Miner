package dashboard

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const (
	// maxLine is the longest line that is read, in bytes. A longer one is
	// damage, and is skipped.
	maxLine = 1 << 20
	// readSize is how much is read at a time, in bytes.
	readSize = 16 << 10
	// searchSpan is how close, in bytes, linesSince looks for its first line.
	searchSpan = 64 << 10
)

// linesSince calls fn for the lines of a file from the last one before since
// on, or a little earlier. Every line holds its time under "t", and lines are
// only ever added at the end, so what is older is found without reading it.
// History written while the clock was behind can be missed that way. A
// missing file is not an error, and a damaged line fails to parse in fn.
func linesSince(path string, since int64, fn func(line []byte)) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	start, end := int64(0), info.Size()
	for end-start > searchSpan {
		middle := start + (end-start)/2
		at, t, ok, err := firstTimeAfter(f, middle, end)
		if err != nil {
			return err
		}
		if ok && t < since {
			start = at
		} else {
			end = middle
		}
	}
	return eachLine(f, start, func(_ int64, line []byte) bool {
		fn(line)
		return true
	})
}

// firstTimeAfter finds the first line that starts after offset and before end
// and has a time, and returns where it starts and that time.
func firstTimeAfter(f io.ReadSeeker, offset, end int64) (at, t int64, ok bool, err error) {
	first := true
	err = eachLine(f, offset, func(start int64, line []byte) bool {
		// offset is somewhere inside the first line.
		if first {
			first = false
			return true
		}
		if start >= end {
			return false
		}
		var stamped struct {
			T int64 `json:"t"`
		}
		if json.Unmarshal(line, &stamped) == nil && stamped.T != 0 {
			at, t, ok = start, stamped.T, true
		}
		return !ok
	})
	return at, t, ok, err
}

// eachLine calls fn with every line from offset on and where it starts, until
// fn returns false. A line over maxLine is passed as an empty one.
func eachLine(f io.ReadSeeker, offset int64, fn func(start int64, line []byte) bool) error {
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	reader := bufio.NewReaderSize(f, readSize)
	var long []byte
	for {
		start := offset
		line, err := reader.ReadSlice('\n')
		offset += int64(len(line))
		if errors.Is(err, bufio.ErrBufferFull) {
			long = append(long[:0], line...)
			for errors.Is(err, bufio.ErrBufferFull) {
				line, err = reader.ReadSlice('\n')
				offset += int64(len(line))
				if len(long) <= maxLine {
					long = append(long, line...)
				}
			}
			if line = long; len(line) > maxLine {
				line = nil
			}
		}
		if err != nil && err != io.EOF {
			return err
		}
		if err == io.EOF && offset == start {
			return nil
		}
		if !fn(start, line) || err == io.EOF {
			return nil
		}
	}
}

// appendLine adds v to a file. A file that ends in half a line, as a crash or
// a full disk leaves it, gets a line break first.
func (s *Store) appendLine(file string, v interface{}) {
	line, err := json.Marshal(v)
	if err != nil {
		return
	}
	if err := s.writeLine(filepath.Join(s.dir, file), append(line, '\n')); err != nil {
		if !s.failing && s.logf != nil {
			s.logf("dashboard: history is not being saved: %v", err)
		}
		s.failing = true
		return
	}
	s.failing = false
}

func (s *Store) writeLine(path string, line []byte) error {
	if !s.whole[path] && endsMidLine(path) {
		line = append([]byte{'\n'}, line...)
	}
	// Opened for writing only: with reading as well, Windows takes many times
	// as long for each line.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(line); err != nil {
		// Part of it may have been written.
		delete(s.whole, path)
		return err
	}
	s.whole[path] = true
	return nil
}

func endsMidLine(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return false
	}
	last := make([]byte, 1)
	_, err = f.ReadAt(last, info.Size()-1)
	return err == nil && last[0] != '\n'
}
