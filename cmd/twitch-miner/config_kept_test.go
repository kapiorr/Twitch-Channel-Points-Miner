package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// denyRead makes a file unreadable while its folder stays writable, and
// returns what lets it be read again.
func denyRead(t *testing.T, path string) (allow func()) {
	t.Helper()
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		allow = func() { _ = os.Chmod(path, 0o600) }
	} else {
		if out, err := exec.Command("icacls", path, "/deny", "*S-1-1-0:(RD)").CombinedOutput(); err != nil {
			t.Skipf("icacls: %v %s", err, out)
		}
		allow = func() { _ = exec.Command("icacls", path, "/remove:d", "*S-1-1-0").Run() }
	}
	if _, err := os.ReadFile(path); err == nil {
		t.Skip("the file can be read all the same, as root can")
	}
	return allow
}

func TestLoadOrCreateConfig_unreadable(t *testing.T) {
	const saved = `{"username": "alice", "streamers": ["bob"]}`
	path := filepath.Join(t.TempDir(), "config.json")
	writeFile(t, path, saved)
	allow := denyRead(t, path)

	cfg, err := loadOrCreateConfig(path)

	if err == nil {
		t.Errorf("loaded username %q from a file that can't be read, want an error", cfg.Username)
	}
	allow()
	if raw, err := os.ReadFile(path); err != nil || string(raw) != saved {
		t.Errorf("the file holds %q (%v), want it as it was", raw, err)
	}
}

func TestLoadOrCreateConfig_null(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	writeFile(t, path, "null")

	_, err := loadOrCreateConfig(path)

	if want := "invalid config: the file holds null instead of settings"; err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

func TestConfigMode(t *testing.T) {
	modeOf := func(t *testing.T, mode os.FileMode) os.FileMode {
		path := filepath.Join(t.TempDir(), "config.json")
		writeFile(t, path, "{}")
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		return configMode(os.Stat(path))
	}

	t.Run("a new file", func(t *testing.T) {
		if got := configMode(os.Stat(filepath.Join(t.TempDir(), "config.json"))); got != 0o600 {
			t.Errorf("mode = %o, want 600", got)
		}
	})
	if runtime.GOOS == "windows" {
		t.Skip("Windows files have no such modes")
	}
	for _, row := range []struct{ existing, want os.FileMode }{
		{0o644, 0o640},
		{0o600, 0o600},
		{0o400, 0o400},
	} {
		if got := modeOf(t, row.existing); got != row.want {
			t.Errorf("mode of a file that had %o = %o, want %o", row.existing, got, row.want)
		}
	}
}
