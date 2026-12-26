package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/epd"
	"inkycal/internal/fetch"
	"inkycal/internal/render"
	"inkycal/internal/testkit"
)

// frameDisplay keeps the frame a cycle would send to the panel.
type frameDisplay struct {
	nullDisplay
	frame render.Frame
}

func (d *frameDisplay) Show(f render.Frame) error { d.frame = f; return nil }

// Everything a page can carry besides plain tiles: grid cells, page theme and own looks,
// borders, dividers, the info line, an unknown module, a tile too small for its module,
// one outside the grid, and the panel mounted upside down.
const themedSettings = `{
  "model": "epd_7_in_5_v3_colour", "orientation": 180, "image_hash": true,
  "info_section": true, "border_around_modules": true, "dividers": true,
  "grid": {"columns": 4, "rows": 6},
  "theme": {"font": "serif", "scale": 1.2, "colors": {"accent": "black"}},
  "modules": [
    {"position": 1, "name": "Greek", "config": {"cell": [0,0,4,1], "padding_x": 10, "padding_y": 10, "fontsize": 14, "language": "de"}},
    {"position": 2, "name": "Calendar", "config": {"cell": [0,1,4,2], "padding_x": 10, "padding_y": 10, "fontsize": 12, "language": "en",
      "ical_files": ["{{ICS}}"], "style": {"font": "mono", "scale": 0.8, "colors": {"accent": "colour"}}}},
    {"position": 3, "name": "TextToDisplay", "config": {"cell": [0,3,2,2], "padding_x": 10, "padding_y": 10, "fontsize": 14,
      "text": "# Einkauf\n- Milch\n- Brot und Käse für das Wochenende\n\nBis 18 Uhr!", "style": {"colors": {"paper": "black", "ink": "white"}}}},
    {"position": 4, "name": "Agenda", "config": {"cell": [2,3,2,2], "padding_x": 10, "padding_y": 10, "fontsize": 12, "language": "de",
      "ical_files": ["{{ICS}}"], "style": {"font": "sans", "colors": {"paper": "colour", "ink": "white"}}}},
    {"position": 5, "name": "Webshot", "config": {"cell": [0,5,2,1], "padding_x": 10, "padding_y": 10, "fontsize": 12}},
    {"position": 6, "name": "Weather", "config": {"cell": [2,5,1,1], "padding_x": 10, "padding_y": 10, "fontsize": 12, "api_key": "k", "location": "Berlin"}},
    {"position": 7, "name": "Greek", "config": {"cell": [3,5,4,1], "padding_x": 10, "padding_y": 10, "fontsize": 12}}
  ]
}`

// The frames whole pages send to the panel, from settings.json to packed bit planes.
func TestPages(t *testing.T) {
	loc := testkit.Berlin(t)
	morning, noon := time.Date(2026, 10, 13, 6, 5, 0, 0, loc), time.Date(2026, 10, 13, 12, 5, 0, 0, loc)
	bench := filepath.Join("..", "..", "tools", "wakebench")
	ics, err := filepath.Abs(filepath.Join(bench, "events.ics"))
	if err != nil {
		t.Fatal(err)
	}
	// offline runs a page that needs no network.
	offline := func(settings string) func(*frameDisplay) *Options {
		return func(d *frameDisplay) *Options {
			dir := t.TempDir()
			path := filepath.Join(dir, "settings.json")
			testkit.WriteFile(t, path, settings)
			s, err := config.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			d.w, d.h = 800, 480
			return &Options{Settings: s, StateDir: dir, Display: d, PiSugar: &fakePiSugar{}, System: &p2System{},
				Fetch: fetch.New(""), Loc: loc, Now: func() time.Time { return morning }, Registry: Registry}
		}
	}
	kitchen := func(now time.Time, todoistOK bool) func(*frameDisplay) *Options {
		return func(d *frameDisplay) *Options {
			d.w, d.h = 1304, 984
			return previewOptions(t, now, todoistOK, d)
		}
	}
	benchSettings, err := os.ReadFile(filepath.Join(bench, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, page := range []struct {
		name    string
		options func(*frameDisplay) *Options
		errors  int
	}{
		{"kitchen 06:05", kitchen(morning, true), 0},
		{"kitchen 12:05", kitchen(noon, true), 0},
		{"kitchen todoist 401", kitchen(morning, false), 1},
		{"wakebench", offline(strings.ReplaceAll(string(benchSettings), "tools/wakebench", filepath.Dir(ics))), 0},
		{"themed grid", offline(strings.ReplaceAll(themedSettings, "{{ICS}}", ics)), 3},
	} {
		d := &frameDisplay{}
		res, err := RunCycle(context.Background(), page.options(d))
		if err != nil {
			t.Fatalf("%s: %v", page.name, err)
		}
		if len(res.ModuleErrors) != page.errors {
			t.Errorf("%s: module errors %v, want %d", page.name, res.ModuleErrors, page.errors)
		}
		if dir := os.Getenv("INKYCAL_PREVIEW_DIR"); dir != "" {
			writeFrame(t, filepath.Join(dir, "page-"+strings.NewReplacer(" ", "-", ":", "").Replace(page.name)+".png"), d.frame)
		}
		out.WriteString(page.name + " " + d.frame.Hash() + "\n")
	}
	testkit.Golden(t, "pages.txt", out.String())
}

func writeFrame(t *testing.T, path string, f render.Frame) {
	t.Helper()
	if err := epd.NewPNG(path, f.W, f.H).Show(f); err != nil {
		t.Fatal(err)
	}
}
