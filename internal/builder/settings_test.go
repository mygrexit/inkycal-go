package builder

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"inkycal/internal/testkit"
)

func TestSettingsRoundTripKeepsUnknownKeysAndBackup(t *testing.T) {
	s, path := newTestServer(t, gridSettings)
	rec := do(t, s, "GET", "/api/settings", "", true)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"keep": "me"`) {
		t.Fatalf("get: %d %s", rec.Code, rec.Body)
	}
	changed := strings.Replace(gridSettings, `"info_section": false`, `"info_section": true`, 1)
	if rec := do(t, s, "PUT", "/api/settings", changed, true); rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), `"info_section": true`) || !strings.Contains(string(data), `"keep": "me"`) {
		t.Errorf("saved file:\n%s", data)
	}
	if bak, _ := os.ReadFile(path + ".bak"); !strings.Contains(string(bak), `"info_section": false`) {
		t.Errorf("backup:\n%s", bak)
	}
}

func TestSettingsRejectsInvalid(t *testing.T) {
	s, path := newTestServer(t, gridSettings)
	overlap := strings.Replace(gridSettings, `[1, 0, 1, 2]`, `[0, 1, 1, 1]`, 1)
	for name, body := range map[string]string{"json": `{"model": `, "overlap": overlap} {
		rec := do(t, s, "PUT", "/api/settings", body, true)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", name, rec.Code)
		}
		if name == "overlap" && !strings.Contains(rec.Body.String(), "move or resize") {
			t.Errorf("overlap: no advice in %q", rec.Body.String())
		}
		if name == "json" && (strings.Contains(rec.Body.String(), "address") || !strings.Contains(rec.Body.String(), "format")) {
			t.Errorf("broken JSON: wrong advice in %q", rec.Body.String())
		}
	}
	if rec := do(t, s, "PUT", "/api/settings", "{"+strings.Repeat(" ", 2<<20)+"}", true); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("huge body: %d", rec.Code)
	}
	data, _ := os.ReadFile(path)
	if string(data) != gridSettings {
		t.Error("invalid settings were written")
	}
}

func TestSettingsMissingFileStartsNew(t *testing.T) {
	s, _ := newTestServer(t, "")
	rec := do(t, s, "GET", "/api/settings", "", true)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Inkycal-New") != "1" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	var v map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil || v["model"] == "" {
		t.Errorf("template %s", rec.Body)
	}
}

// settings.json holds API keys: a save keeps the file's mode, and a new file and the
// backup (also over an older, readable one) are readable by the owner only.
func TestSaveKeepsSettingsPrivate(t *testing.T) {
	for _, mode := range []os.FileMode{0o600, 0o640} {
		s, path := newTestServer(t, gridSettings)
		testkit.WriteFile(t, path+".bak", "older")
		if err := errors.Join(os.Chmod(path, mode), os.Chmod(path+".bak", 0o644)); err != nil {
			t.Fatal(err)
		}
		if rec := do(t, s, "PUT", "/api/settings", gridSettings, true); rec.Code != http.StatusOK {
			t.Fatalf("put: %d %s", rec.Code, rec.Body)
		}
		for p, want := range map[string]os.FileMode{path: mode, path + ".bak": 0o600} {
			if st, err := os.Stat(p); err != nil || st.Mode().Perm() != want {
				t.Errorf("%s: %v %v, want mode %v", p, st, err, want)
			}
		}
	}
	fresh, newPath := newTestServer(t, "")
	if rec := do(t, fresh, "PUT", "/api/settings", gridSettings, true); rec.Code != http.StatusOK {
		t.Fatalf("put new: %d", rec.Code)
	}
	if st, _ := os.Stat(newPath); st.Mode().Perm() != 0o600 {
		t.Errorf("new file mode %v", st.Mode().Perm())
	}
}

// settings.json may be a link, e.g. to the boot partition: saving must change the file
// the panel reads, not put another one in the place of the link.
func TestSaveWritesThroughLink(t *testing.T) {
	s, link := newTestServer(t, "")
	target := filepath.Join(t.TempDir(), "settings.json")
	testkit.WriteFile(t, target, gridSettings)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(gridSettings, `"info_section": false`, `"info_section": true`, 1)
	if rec := do(t, s, "PUT", "/api/settings", changed, true); rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	if got, err := os.Readlink(link); err != nil || got != target {
		t.Errorf("link: %q %v, want %q", got, err, target)
	}
	if data, _ := os.ReadFile(target); !strings.Contains(string(data), `"info_section": true`) {
		t.Errorf("linked file not changed:\n%s", data)
	}
	if bak, _ := os.ReadFile(link + ".bak"); !strings.Contains(string(bak), `"info_section": false`) {
		t.Errorf("backup:\n%s", bak)
	}
}

// A file that is no JSON is refused with its name and the place of the mistake: the page
// can show no more than that.
func TestSettingsSaysWhereAFileIsBroken(t *testing.T) {
	s, path := newTestServer(t, "{\n  \"model\": \"epd_7_in_5_v2_colour\",\n  \"modules\": [],\n}\n")
	rec := do(t, s, "GET", "/api/settings", "", true)
	if body := rec.Body.String(); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, path) || !strings.Contains(body, "line 4, column 1") {
		t.Errorf("%d %s", rec.Code, body)
	}
	// a byte order mark is no mistake: the panel skips it too
	s, _ = newTestServer(t, "\ufeff"+gridSettings)
	if rec := do(t, s, "GET", "/api/settings", "", true); rec.Code != http.StatusOK {
		t.Errorf("byte order mark: %d %s", rec.Code, rec.Body)
	}
}
