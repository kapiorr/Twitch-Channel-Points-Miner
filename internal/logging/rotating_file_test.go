package logging

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestRotatingFile(t *testing.T) {
	open := func(t *testing.T, limit int64) (*rotatingFile, string) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "tester.log")
		file, err := openRotatingFile(path, limit)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = file.Close() })
		return file, path
	}
	write := func(t *testing.T, file *rotatingFile, line string) {
		t.Helper()
		if _, err := file.Write([]byte(line)); err != nil {
			t.Fatalf("Write(%q): %v", line, err)
		}
	}

	t.Run("below the limit", func(t *testing.T) {
		file, path := open(t, 12)

		write(t, file, "first\n")
		write(t, file, "other\n")

		if got, want := readFile(t, path), "first\nother\n"; got != want {
			t.Errorf("log file holds %q, want %q", got, want)
		}
		if _, err := os.Stat(path + ".1"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("older log file: %v, want none", err)
		}
	})

	t.Run("a line over the limit starts a new file", func(t *testing.T) {
		file, path := open(t, 12)

		for _, line := range []string{"line1\n", "line2\n", "line3\n", "line4\n", "line5\n"} {
			write(t, file, line)
		}

		if got, want := readFile(t, path), "line5\n"; got != want {
			t.Errorf("log file holds %q, want %q", got, want)
		}
		if got, want := readFile(t, path+".1"), "line3\nline4\n"; got != want {
			t.Errorf("older log file holds %q, want %q", got, want)
		}
	})

	t.Run("a file that was there before counts", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "tester.log")
		if err := os.WriteFile(path, []byte("earlier\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		file, err := openRotatingFile(path, 10)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()

		write(t, file, "later\n")

		if got, want := readFile(t, path), "later\n"; got != want {
			t.Errorf("log file holds %q, want %q", got, want)
		}
		if got, want := readFile(t, path+".1"), "earlier\n"; got != want {
			t.Errorf("older log file holds %q, want %q", got, want)
		}
	})

	t.Run("a write after closing", func(t *testing.T) {
		file, _ := open(t, 12)
		_ = file.Close()

		if _, err := file.Write([]byte("late\n")); err == nil {
			t.Error("Write = nil error, want one")
		}
	})
}

func TestRotatingFile_opensAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "miner.log")
	file, err := openRotatingFile(path, 100)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	// What a rotation that could not open the new file leaves behind.
	_ = file.close()

	_, err = file.Write([]byte("back\n"))

	if err != nil || readFile(t, path) != "back\n" {
		t.Errorf("Write error = %v, file %q, want the line written", err, readFile(t, path))
	}
}
