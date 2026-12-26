package builder

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The builder shows the text of an error answer as it is, so each one is a plain line that
// says what is wrong; everything else is JSON.
func TestAnswers(t *testing.T) {
	const plain, jsonType = "text/plain; charset=utf-8", "application/json"
	s, path := newTestServer(t, gridSettings)
	font, err := os.ReadFile("../render/testdata/ascii.ttf")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path, body string
		status             int
		contentType, want  string // want is the whole answer
	}{
		{"GET", "/api/settings", "", 200, jsonType, gridSettings},
		{"PUT", "/api/settings", gridSettings, 200, jsonType, `{"saved":"` + path + "\"}\n"},
		{"PUT", "/api/settings", `{"model": "nope", "modules": []}`, 400, plain, "display model \"nope\" not supported\n"},
		{"PUT", "/api/settings", strings.Repeat(" ", maxSettings+1), 413, plain, "settings larger than 1 MiB\n"},
		{"POST", "/api/preview", `{"model": "nope", "modules": []}`, 400, plain, "display model \"nope\" not supported\n"},
		{"GET", "/api/fonts", "", 200, jsonType, "[]\n"},
		{"PUT", "/api/fonts/a.ttf", string(font), 200, jsonType, `{"name":"a.ttf","path":"fonts/a.ttf","coverage":null}` + "\n"},
		{"PUT", "/api/fonts/a.exe", "", 400, plain, "font name: letters, digits, . _ - and .ttf or .otf\n"},
		{"PUT", "/api/fonts/a.ttf", "hello", 400, plain, "not a TrueType or OpenType font: sfnt: invalid bounds\n"},
		{"PUT", "/api/fonts/a.ttf", strings.Repeat(" ", maxFont+1), 413, plain, "font larger than 5 MiB\n"},
		{"GET", "/api/geocode?q=+", "", 400, plain, "type a place name\n"},
		{"POST", "/api/test-calendar", "{}", 400, plain, "send {\"url\": \"…\"}\n"},
		{"POST", "/api/test-calendar", "nonsense", 400, plain, "send {\"url\": \"…\"}\n"},
	} {
		rec := do(t, s, tc.method, tc.path, tc.body, true)
		if rec.Code != tc.status || rec.Header().Get("Content-Type") != tc.contentType || rec.Body.String() != tc.want {
			t.Errorf("%s %s %.40q:\n got %d %s %q\nwant %d %s %q", tc.method, tc.path, tc.body,
				rec.Code, rec.Header().Get("Content-Type"), rec.Body, tc.status, tc.contentType, tc.want)
		}
	}
	if rec := do(t, s, "GET", "/api/settings", "", false); rec.Code != 401 ||
		rec.Body.String() != "missing or wrong token: open the address the builder printed\n" {
		t.Errorf("no token: %d %q", rec.Code, rec.Body)
	}

	// settings.json cannot be read or replaced: a folder is in its place
	if err := errors.Join(os.Remove(path), os.MkdirAll(filepath.Join(path, "x"), 0o755)); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"GET", "PUT"} {
		rec := do(t, s, method, "/api/settings", gridSettings, true)
		if rec.Code != 500 || rec.Header().Get("Content-Type") != plain || !strings.Contains(rec.Body.String(), "settings.json") {
			t.Errorf("%s: %d %s %q", method, rec.Code, rec.Header(), rec.Body)
		}
	}
}
