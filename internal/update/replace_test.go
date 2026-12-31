package update

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(content)
}

func TestReplaceExecutable(t *testing.T) {
	t.Run("a new file over the old one", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "miner")
		downloaded := filepath.Join(dir, "miner-update-1")
		writeFile(t, target, "old binary")
		writeFile(t, downloaded, "new binary")

		err := replaceExecutable(target, downloaded)

		if err != nil {
			t.Fatalf("replaceExecutable: %v", err)
		}
		if got := readFile(t, target); got != "new binary" {
			t.Errorf("executable holds %q, want %q", got, "new binary")
		}
		if got := readFile(t, target+".old"); got != "old binary" {
			t.Errorf("backup holds %q, want %q", got, "old binary")
		}
		if got, want := filesIn(t, dir), []string{"miner", "miner.old"}; !reflect.DeepEqual(got, want) {
			t.Errorf("folder holds %q, want %q", got, want)
		}
	})

	t.Run("no old file", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "miner")
		downloaded := filepath.Join(dir, "miner-update-1")
		writeFile(t, downloaded, "new binary")

		err := replaceExecutable(target, downloaded)

		if err != nil {
			t.Fatalf("replaceExecutable: %v", err)
		}
		if got := readFile(t, target); got != "new binary" {
			t.Errorf("executable holds %q, want %q", got, "new binary")
		}
	})

	t.Run("no new file", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "miner")
		writeFile(t, target, "old binary")

		err := replaceExecutable(target, filepath.Join(dir, "miner-update-1"))

		if err == nil || !strings.HasPrefix(err.Error(), "chmod new executable: ") || !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("error = %v, want \"chmod new executable: \" wrapping %v", err, fs.ErrNotExist)
		}
		if got := readFile(t, target); got != "old binary" {
			t.Errorf("executable holds %q, want %q", got, "old binary")
		}
	})

	t.Run("a target folder that does not exist", func(t *testing.T) {
		dir := t.TempDir()
		downloaded := filepath.Join(dir, "miner-update-1")
		writeFile(t, downloaded, "new binary")

		err := replaceExecutable(filepath.Join(dir, "missing", "miner"), downloaded)

		if err == nil || !strings.HasPrefix(err.Error(), "swap executable: ") || !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("error = %v, want \"swap executable: \" wrapping %v", err, fs.ErrNotExist)
		}
		if got := readFile(t, downloaded); got != "new binary" {
			t.Errorf("download holds %q, want %q", got, "new binary")
		}
	})
}

// helperEnv makes this test binary act as the program being replaced.
const helperEnv = "UPDATE_TEST_HELPER"

// folderEnv makes the helper write the folder it was started in to this file.
const folderEnv = "UPDATE_TEST_FOLDER"

func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) != "" {
		if path := os.Getenv(folderEnv); path != "" {
			dir, _ := os.Getwd()
			_ = os.WriteFile(path+".part", []byte(dir), 0o644)
			_ = os.Rename(path+".part", path)
			return
		}
		// Runs until its input is closed.
		fmt.Println("running")
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	os.Exit(m.Run())
}

// startRunning starts a copy of this test binary at path.
func startRunning(t *testing.T, path string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, program, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path)
	cmd.Env = append(os.Environ(), helperEnv+"=1")
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		input.Close()
		_ = cmd.Wait()
	})
	if _, err := io.ReadFull(output, make([]byte, len("running"))); err != nil {
		t.Fatalf("the program did not start: %v", err)
	}
}

func TestReplaceExecutable_running(t *testing.T) {
	// A folder name that means something to a Windows command line.
	dir := filepath.Join(t.TempDir(), "R&D ^100% Górnik")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "miner.exe")
	startRunning(t, target)

	t.Run("a running program can be put back", func(t *testing.T) {
		before := len(readFile(t, target))
		if err := os.Rename(target, backupPath(target)); err != nil {
			t.Fatalf("a running program can't be renamed: %v", err)
		}

		if err := restoreExecutable(target); err != nil {
			t.Fatalf("restoreExecutable: %v", err)
		}

		if got := len(readFile(t, target)); got != before {
			t.Errorf("executable has %d bytes, want %d as before", got, before)
		}
	})

	t.Run("a new file over the running program", func(t *testing.T) {
		downloaded := filepath.Join(dir, "miner-update-1")
		writeFile(t, downloaded, "new binary")

		if err := replaceExecutable(target, downloaded); err != nil {
			t.Fatalf("replaceExecutable: %v", err)
		}

		if got := readFile(t, target); got != "new binary" {
			t.Errorf("executable holds %q, want %q", got, "new binary")
		}
	})
}

func TestInstallAndRelaunch_cannotStart(t *testing.T) {
	dir := t.TempDir()
	target, downloaded := filepath.Join(dir, "miner.exe"), filepath.Join(dir, "miner-update-1")
	writeFile(t, target, "old binary")
	writeFile(t, downloaded, "this is no program")

	exit, err := installAndRelaunch(target, downloaded, "")

	if exit || err == nil {
		t.Errorf("installAndRelaunch = %t, %v, want false and an error", exit, err)
	}
	if got := readFile(t, target); got != "old binary" {
		t.Errorf("executable holds %q, want %q", got, "old binary")
	}
}

func TestRelaunch_startDir(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the new program would take over this test's process")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	startDir, answer := t.TempDir(), filepath.Join(t.TempDir(), "folder")
	t.Setenv(helperEnv, "1")
	t.Setenv(folderEnv, answer)

	if err := relaunch(self, nil, startDir); err != nil {
		t.Fatalf("relaunch: %v", err)
	}

	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(answer); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the new program did not answer")
		}
	}
	got, _ := os.Stat(readFile(t, answer))
	want, _ := os.Stat(startDir)
	if !os.SameFile(got, want) {
		t.Errorf("started in %s, want %s", readFile(t, answer), startDir)
	}
}
