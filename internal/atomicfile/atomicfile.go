// Package atomicfile replaces a file in one step.
package atomicfile

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
)

// Write creates or replaces the file at path: a reader finds the old content or the new,
// never half of it, and after an error the old file is untouched. The file gets exactly
// this mode. fsync makes it hold through a power cut too, and costs the wait for the disk.
// The directory must exist; a symbolic link at path is replaced, not followed.
func Write(path string, data []byte, mode os.FileMode, fsync bool) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".inkycal-*")
	if err != nil {
		return err
	}
	err = cmp.Or(fill(tmp, data, mode, fsync), tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}

func fill(f *os.File, data []byte, mode os.FileMode, fsync bool) error {
	if mode != 0o600 { // CreateTemp's mode
		if err := f.Chmod(mode); err != nil {
			return err
		}
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	if fsync {
		return f.Sync()
	}
	return nil
}
