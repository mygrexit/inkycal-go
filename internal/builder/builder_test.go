package builder

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/modules"
	"inkycal/internal/render"
	"inkycal/internal/testkit"
)

type dot struct{ c config.Common }

func (d dot) Generate(context.Context, *modules.Env) (*render.Canvas, error) {
	w, h := d.c.InnerSize()
	c := render.NewCanvas(w, h, render.FontDefault, 14)
	c.FillCircle(w/2, h/2, 5, render.InkColour)
	return c, nil
}

type fail struct{}

func (fail) Generate(context.Context, *modules.Env) (*render.Canvas, error) {
	return nil, errors.New("GET https://api.example.com/x?appid=SECRET: HTTP 401")
}

var testMeta = []modules.Meta{
	{Name: "Dot", Title: "Dot", MinW: 10, MinH: 10},
	{Name: "Fail", Title: "Fail", MinW: 10, MinH: 10},
}

func newTestServer(t *testing.T, settings string) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if settings != "" {
		testkit.WriteFile(t, path, settings)
	}
	s, err := New(Config{
		SettingsPath: path,
		StateDir:     dir,
		Registry: map[string]modules.Factory{
			"Dot":  func(c config.Common, _ json.RawMessage) (modules.Module, error) { return dot{c}, nil },
			"Fail": func(config.Common, json.RawMessage) (modules.Module, error) { return fail{}, nil },
		},
		Catalog: testMeta,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, path
}

func do(t *testing.T, s *Server, method, path, body string, token bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if token {
		req.Header.Set("X-Inkycal-Token", s.Token())
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

const gridSettings = `{"model": "epd_7_in_5_v2_colour", "info_section": false, "keep": "me",
  "grid": {"columns": 2, "rows": 2},
  "modules": [
    {"position": 1, "name": "Dot", "config": {"cell": [0, 0, 1, 2], "padding_x": 10, "padding_y": 10}},
    {"position": 2, "name": "Fail", "config": {"cell": [1, 0, 1, 2], "padding_x": 10, "padding_y": 10}}
  ]}`

// Every place search and test address leaves an answer in the cache, on a computer
// without a panel nothing else removes them.
func TestStartRemovesOldAnswers(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(dir, "http")
	if err := os.Mkdir(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, age := range map[string]time.Duration{"old": 15 * 24 * time.Hour, "recent": 13 * 24 * time.Hour} {
		testkit.WriteFile(t, filepath.Join(cache, name), "x")
		at := time.Now().Add(-age)
		if err := os.Chtimes(filepath.Join(cache, name), at, at); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := New(Config{SettingsPath: filepath.Join(dir, "settings.json"), StateDir: dir}); err != nil {
		t.Fatal(err)
	}
	left, err := os.ReadDir(cache)
	if err != nil || len(left) != 1 || left[0].Name() != "recent" {
		t.Errorf("cache after start: %v %v", left, err)
	}
}
