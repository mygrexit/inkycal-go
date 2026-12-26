package atomicfile

import (
	"os"
	"path/filepath"
	"testing"

	"inkycal/internal/testkit"
)

// onlyFile fails unless name is all there is in dir (no temporary file left) and holds want.
func onlyFile(t *testing.T, dir, name, want string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != name {
		t.Errorf("in the directory: %v %v, want only %s", entries, err, name)
	}
	if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != want {
		t.Errorf("%s holds %q (%v), want %q", name, got, err, want)
	}
}

// The mode is the one asked for, whatever the old file had.
func TestWriteSetsContentAndMode(t *testing.T) {
	for _, fsync := range []bool{false, true} {
		dir := t.TempDir()
		path := filepath.Join(dir, "a.json")
		for _, mode := range []os.FileMode{0o600, 0o644, 0o600, 0o640} {
			if err := Write(path, []byte(mode.String()), mode, fsync); err != nil {
				t.Fatal(err)
			}
			onlyFile(t, dir, "a.json", mode.String())
			if st, err := os.Stat(path); err != nil || st.Mode().Perm() != mode {
				t.Errorf("fsync %v: %v %v, want mode %v", fsync, st, err, mode)
			}
		}
	}
}

func TestWriteReplacesALink(t *testing.T) {
	target := filepath.Join(t.TempDir(), "target")
	testkit.WriteFile(t, target, "old")
	dir := t.TempDir()
	path := filepath.Join(dir, "a.json")
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, []byte("new"), 0o600, false); err != nil {
		t.Fatal(err)
	}
	onlyFile(t, dir, "a.json", "new")
	onlyFile(t, filepath.Dir(target), "target", "old")
}

// A failed rename (here onto a directory that is not empty) leaves what was there and no
// temporary file.
func TestErrorLeavesTheOldFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "taken")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	testkit.WriteFile(t, filepath.Join(path, "a.json"), "old")
	if err := Write(path, []byte("new"), 0o600, false); err == nil {
		t.Error("no error")
	}
	onlyFile(t, path, "a.json", "old")
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Errorf("left behind: %v %v", entries, err)
	}
}

// Write renames only what fill has finished, so fill has to report each failure.
func TestFillReportsErrors(t *testing.T) {
	for _, mode := range []os.FileMode{0o600, 0o644} {
		f, err := os.Create(filepath.Join(t.TempDir(), "a"))
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if err := fill(f, []byte("x"), mode, false); err == nil {
			t.Errorf("mode %v: no error", mode)
		}
	}
}

func TestMissingDirectory(t *testing.T) {
	if err := Write(filepath.Join(t.TempDir(), "no", "a.json"), nil, 0o600, false); !os.IsNotExist(err) {
		t.Errorf("err = %v, want not exist", err)
	}
}
