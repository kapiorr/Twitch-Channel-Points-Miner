package privacy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"testing"
)

func TestAnonymizer_WithoutPaths(t *testing.T) {
	read := &fs.PathError{Op: "open", Path: "cookies/alice.json", Err: fs.ErrPermission}
	moved := &os.LinkError{Op: "rename", Old: "log/alice.tmp", New: "log/alice.json", Err: fs.ErrPermission}
	for _, tt := range []struct {
		name      string
		anonymise bool
		err       error
		want      string
	}{
		{"a file that can't be read", true, fmt.Errorf("saved login: %w", read), "saved login: open [hidden]: permission denied"},
		{"a file that can't be moved", true, moved, "rename [hidden] [hidden]: permission denied"},
		{"an error without a file", true, errors.New("503"), "503"},
		{"logs that show names", false, read, "open cookies/alice.json: permission denied"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := New(tt.anonymise).WithoutPaths(tt.err)

			if got.Error() != tt.want {
				t.Errorf("WithoutPaths = %q, want %q", got, tt.want)
			}
			if errors.Is(tt.err, fs.ErrPermission) && !errors.Is(got, fs.ErrPermission) {
				t.Error("the cause is lost")
			}
		})
	}

	t.Run("no error", func(t *testing.T) {
		if got := New(true).WithoutPaths(nil); got != nil {
			t.Errorf("WithoutPaths(nil) = %v, want nil", got)
		}
	})
}
