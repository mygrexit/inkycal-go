package builder

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFontUploadAndList(t *testing.T) {
	s, path := newTestServer(t, gridSettings)
	font, err := os.ReadFile("../render/testdata/ascii.ttf")
	if err != nil {
		t.Fatal(err)
	}
	if rec := do(t, s, "PUT", "/api/fonts/My-Font_1.ttf", string(font), true); rec.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	// next to settings.json, and readable: fonts are no secret
	if st, err := os.Stat(filepath.Join(filepath.Dir(path), "fonts", "My-Font_1.ttf")); err != nil || st.Mode().Perm() != 0o644 {
		t.Fatalf("stored font: %v %v", st, err)
	}
	rec := do(t, s, "GET", "/api/fonts", "", true)
	var list []struct {
		Name     string          `json:"name"`
		Path     string          `json:"path"`
		Coverage map[string]bool `json:"coverage"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 1 {
		t.Fatalf("list: %v %s", err, rec.Body)
	}
	if list[0].Path != "fonts/My-Font_1.ttf" || !list[0].Coverage["latin"] || list[0].Coverage["german"] || list[0].Coverage["greek"] {
		t.Errorf("entry %+v", list[0])
	}
}

func TestFontUploadRefusesBadNamesAndData(t *testing.T) {
	s, path := newTestServer(t, gridSettings)
	font, _ := os.ReadFile("../render/testdata/ascii.ttf")
	for _, name := range []string{"..%2Fevil.ttf", "evil.exe", "a%2Fb.ttf", ".ttf", strings.Repeat("a", 70) + ".ttf"} {
		if rec := do(t, s, "PUT", "/api/fonts/"+name, string(font), true); rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	if rec := do(t, s, "PUT", "/api/fonts/notafont.ttf", "hello", true); rec.Code != http.StatusBadRequest {
		t.Errorf("non-font: %d", rec.Code)
	}
	if rec := do(t, s, "PUT", "/api/fonts/huge.ttf", strings.Repeat("x", 6<<20), true); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("huge: %d", rec.Code)
	}
	if rec := do(t, s, "PUT", "/api/fonts/x.ttf", string(font), false); rec.Code != http.StatusUnauthorized {
		t.Errorf("no token: %d", rec.Code)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range entries {
		if e.Name() != "settings.json" && e.Name() != "fonts" && e.Name() != "http" && e.Name() != "builder-token" {
			t.Errorf("unexpected file %s", e.Name())
		}
	}
}

func TestFontUploadAcceptsUppercaseExtension(t *testing.T) {
	s, _ := newTestServer(t, gridSettings)
	font, _ := os.ReadFile("../render/testdata/ascii.ttf")
	if rec := do(t, s, "PUT", "/api/fonts/ARIAL.TTF", string(font), true); rec.Code != http.StatusOK {
		t.Errorf("ARIAL.TTF: %d %s", rec.Code, rec.Body)
	}
}
