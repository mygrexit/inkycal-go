package builder

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAPINeedsToken(t *testing.T) {
	s, _ := newTestServer(t, gridSettings)
	for _, p := range []string{"/api/catalog", "/api/settings"} {
		if rec := do(t, s, "GET", p, "", false); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without token: %d", p, rec.Code)
		}
	}
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/api/catalog", nil)
	req.Header.Set("X-Inkycal-Token", "wrong")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("wrong token: %d", rec.Code)
	}
	// The page itself loads without a token (it reads the token from the URL fragment).
	if rec := do(t, s, "GET", "/", "", false); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<html") {
		t.Errorf("index: %d", rec.Code)
	}
}

// The token survives a restart (same address in the browser), and stays private.
func TestTokenIsKeptAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{SettingsPath: filepath.Join(dir, "settings.json"), StateDir: dir}
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	b, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if a.Token() != b.Token() || len(a.Token()) != 32 {
		t.Errorf("tokens %q and %q", a.Token(), b.Token())
	}
	if st, err := os.Stat(filepath.Join(dir, "builder-token")); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("token file: %v %v", st, err)
	}
}
