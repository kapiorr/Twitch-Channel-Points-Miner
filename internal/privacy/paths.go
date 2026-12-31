package privacy

import (
	"errors"
	"io/fs"
	"os"
	"strings"
)

// hiddenPaths is an error worded without the files it is about.
type hiddenPaths struct {
	text string
	err  error
}

func (e hiddenPaths) Error() string { return e.text }
func (e hiddenPaths) Unwrap() error { return e.err }

// WithoutPaths hides which files an error is about while logs are anonymised:
// the account's files are named after it.
func (a *Anonymizer) WithoutPaths(err error) error {
	if err == nil || !a.Enabled() {
		return err
	}
	var paths []string
	var file *fs.PathError
	if errors.As(err, &file) {
		paths = append(paths, file.Path)
	}
	var move *os.LinkError
	if errors.As(err, &move) {
		paths = append(paths, move.Old, move.New)
	}
	text := err.Error()
	for _, path := range paths {
		if path != "" {
			text = strings.ReplaceAll(text, path, "[hidden]")
		}
	}
	return hiddenPaths{text, err}
}
