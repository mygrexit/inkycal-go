// Package testkit holds what the tests of several packages need. It knows nothing of
// the other packages, so any of them can use it; see also fetchtest, forecasttest and
// modulestest.
package testkit

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // Berlin must exist on any machine
)

// Update reports whether recorded results are to be written instead of compared
// (INKYCAL_UPDATE_GOLDEN=1): only for a change that is meant to alter the output, and the
// diff belongs in the review.
func Update() bool { return os.Getenv("INKYCAL_UPDATE_GOLDEN") == "1" }

// Golden compares got with the file testdata/name and reports the first line that
// differs. With Update it writes the file instead.
func Golden(t testing.TB, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", filepath.FromSlash(name))
	if Update() {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		WriteFile(t, path, got)
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("golden file missing: %v", err)
	}
	if string(want) == got {
		return
	}
	w, g := strings.Split(string(want), "\n"), strings.Split(got, "\n")
	for i := range min(len(w), len(g)) {
		if w[i] != g[i] {
			t.Errorf("%s line %d:\n got %q\nwant %q", path, i+1, g[i], w[i])
			return
		}
	}
	t.Errorf("%s: %d lines, want %d", path, len(g), len(w))
}

// Berlin is the time zone most fixtures are written for.
func Berlin(t testing.TB) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// WriteFile creates or replaces a file of the test.
func WriteFile(t testing.TB, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Answer is a handler that sends body to every request.
func Answer(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { Reply(w, body) }
}

// Reply sends body from a handler. When that fails it cuts the connection, so the
// client under test sees an error instead of a short answer.
func Reply(w io.Writer, body string) {
	if _, err := io.WriteString(w, body); err != nil {
		panic(http.ErrAbortHandler)
	}
}
