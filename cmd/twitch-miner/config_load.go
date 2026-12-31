package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// loadOrCreateConfig reads the config, converts the settings of an older
// version, adds any key a newer version introduced, and writes the file back
// when it was missing, incomplete, converted or not laid out the way the
// program writes it.
func loadOrCreateConfig(path string) (config, error) {
	settings, onDisk, err := readSettings(path)
	if err != nil {
		return config{}, err
	}
	// A converted file no longer matches what is on disk, so it is written back
	// below the way a file in another layout is.
	migrateSettings(settings)
	restoreDelayModes(settings)
	added := fillMissing(settings, defaultConfig())
	if onDisk == nil || added {
		if err := writeSettings(path, settings); err != nil {
			return config{}, err
		}
	} else {
		tidySettings(path, settings, onDisk)
	}
	cfg, err := decodeConfig(settings)
	if err != nil {
		return config{}, err
	}
	if err := validateConfig(cfg); err != nil {
		return config{}, err
	}
	return cfg, nil
}

// tidySettings rewrites a complete config that differs from the file on disk
// only in its layout or in settings converted from an older version.
// Nothing depends on it, so a file that cannot be written is left as it is.
func tidySettings(path string, settings map[string]interface{}, onDisk []byte) {
	formatted, err := formatSettings(settings)
	if err != nil || bytes.Equal(formatted, bytes.ReplaceAll(onDisk, []byte("\r\n"), []byte("\n"))) {
		return
	}
	_ = writeSettings(path, settings)
}

// unreadableConfigError is a config file that is there but can't be read. Its
// settings are unknown, so nothing may be written or used in its place.
type unreadableConfigError struct{ err error }

func (e unreadableConfigError) Error() string { return e.err.Error() }
func (e unreadableConfigError) Unwrap() error { return e.err }

// readSettings returns the file as a map, with its bytes as they are on disk:
// nil bytes for a file that doesn't exist. One that can't be read, or that
// holds anything but a JSON object, is an error.
func readSettings(path string) (settings map[string]interface{}, onDisk []byte, err error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]interface{}{}, nil, nil
	}
	if err != nil {
		return nil, nil, unreadableConfigError{err}
	}
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil, nil, fmt.Errorf("invalid config: %w", err)
	}
	if settings == nil {
		return nil, nil, errors.New("invalid config: the file holds null instead of settings")
	}
	return settings, raw, nil
}
