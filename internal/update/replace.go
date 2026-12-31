package update

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

// installAndRelaunch puts the downloaded file in the executable's place and
// starts it with this process's arguments in startDir. When either fails the old
// executable is back in its place and the running program can carry on.
func installAndRelaunch(exePath, newPath, startDir string) (bool, error) {
	if err := replaceExecutable(exePath, newPath); err != nil {
		return false, err
	}
	if err := relaunch(exePath, os.Args[1:], startDir); err != nil {
		return false, errors.Join(err, restoreExecutable(exePath))
	}
	return true, nil
}

// backupPath is where the executable that was replaced last is kept.
func backupPath(exePath string) string {
	return exePath + ".old"
}

// replaceExecutable moves the old executable aside, as a backup, and the new
// one into its place. Windows too allows a running program to be renamed,
// though not to be overwritten.
func replaceExecutable(targetPath, newPath string) error {
	if err := os.Chmod(newPath, 0o755); err != nil && !errors.Is(err, os.ErrPermission) {
		return fmt.Errorf("chmod new executable: %w", err)
	}
	if err := os.Rename(targetPath, backupPath(targetPath)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("back up executable: %w", err)
	}
	if err := os.Rename(newPath, targetPath); err != nil {
		return errors.Join(fmt.Errorf("swap executable: %w", err), restoreExecutable(targetPath))
	}
	return nil
}

// restoreExecutable puts the backup back, if there is one.
func restoreExecutable(targetPath string) error {
	if err := os.Rename(backupPath(targetPath), targetPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("restore executable: %w", err)
	}
	return nil
}

// relaunch starts the new executable in dir. Outside Windows it takes over this very
// process, so whatever supervises the program does not see it stop, and
// relaunch only returns when that failed.
func relaunch(targetPath string, args []string, dir string) error {
	if runtime.GOOS != "windows" {
		return execIn(dir, targetPath, args)
	}
	cmd := exec.Command(targetPath, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	return cmd.Start()
}

func execIn(dir, targetPath string, args []string) error {
	if dir != "" {
		before, err := os.Getwd()
		if err != nil {
			return err
		}
		if err := os.Chdir(dir); err != nil {
			return err
		}
		// Reached only when the new executable could not be started.
		defer func() { _ = os.Chdir(before) }()
	}
	return syscall.Exec(targetPath, append([]string{targetPath}, args...), os.Environ())
}
