// Package state persists what must survive a power-off: last frame hash, counters, timings.
package state

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"inkycal/internal/atomicfile"
)

type State struct {
	LastHash        string    `json:"last_hash"`
	Counter         int       `json:"counter"` // successful cycles without module errors
	LastCalibration time.Time `json:"last_calibration"`
}

const fileName = "state.json"

// Load returns the zero State if no state file exists yet.
func Load(dir string) (State, error) {
	var s State
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(data, &s)
	return s, err
}

// Save replaces the state file and syncs its directory: the Pi may lose power right after
// and must find the new state, never a broken file.
func Save(dir string, s State) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := atomicfile.Write(filepath.Join(dir, fileName), data, 0o600, true); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	return cmp.Or(d.Sync(), d.Close())
}

// AppendTiming appends one CSV line to timings.csv (wake-time measurements).
func AppendTiming(dir, line string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "timings.csv"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(line + "\n")
	return cmp.Or(err, f.Close())
}
