package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"inkycal/internal/config"
	"inkycal/internal/fetch"
	"inkycal/internal/i18n"
	"inkycal/internal/problem"
)

func TestNoModulesShowsAHint(t *testing.T) {
	o, d, _, _ := testOptions(t, "Dot")
	o.Settings.Modules = nil
	o.Settings.InfoSection = false // only the hint may ink the panel
	mustCycle(t, o)
	inked := slices.ContainsFunc(d.last.Black, func(b byte) bool { return b != 0xFF })
	if d.shows != 1 || !inked {
		t.Errorf("shows=%d inked=%v: an empty settings.json must not leave a blank panel", d.shows, inked)
	}
}

func TestRunCycleBadModuleSizeDoesNotPanic(t *testing.T) {
	o, d, _, _ := testOptions(t, "Dot", "Dot")
	o.Settings.Modules[1].Config = json.RawMessage(`{"size":[480,10],"padding_x":10,"padding_y":10}`)
	o.Settings.Modules = append(o.Settings.Modules, config.ModuleEntry{Position: 3, Name: "Dot", Config: json.RawMessage(`{"padding_x":10}`)})
	res := mustCycle(t, o)
	if len(res.ModuleErrors) != 2 || d.shows != 1 || !res.PowerOff {
		t.Errorf("errors=%v shows=%d poweroff=%v", res.ModuleErrors, d.shows, res.PowerOff)
	}
}

func TestErrorHint(t *testing.T) {
	for _, c := range []struct {
		name       string
		err        error
		lang, want string
	}{
		{"Todoist", &fetch.StatusError{URL: "https://api.todoist.com/…", Code: 401, Body: `{"error":"Unauthorized"}`}, "de", "Todoist: Zugang abgelehnt – API-Schlüssel in settings.json prüfen"},
		{"Weather", fmt.Errorf("weather: current: %w", &net.DNSError{Err: "no such host", Name: "api.openweathermap.org", IsNotFound: true}), "de", "Wetter: keine Verbindung"},
		{"Weather", fmt.Errorf("weather: %w", context.DeadlineExceeded), "de", "Wetter: Dienst antwortet nicht – nächster Versuch beim nächsten Aufwachen"},
		{"Calendar", errors.New("calendar: calendar 2: boom"), "de", "Kalender: Fehler – Details mit journalctl -u inkycal-go"},
		{"Calendar", errors.New("boom"), "en", "Calendar: error – see journalctl -u inkycal-go"},
		{"Fullweather", problem.Mark(problem.Missing, errors.New("fullweather: latitude and longitude are required")), "en", "Fullweather: not set up yet – fill it in with the builder"},
		{"Widget", problem.Mark(problem.UnknownModule, errors.New(`unknown module "Widget"`)), "de", "Widget: dieses Modul gibt es nicht mehr – Kachel entfernen"},
		{"Weather", problem.Mark(problem.Padding, errors.New("module size [40 40] too small for padding 30/30")), "de", "Wetter: Innenabstand größer als die Kachel – im Builder verkleinern"},
	} {
		if got := errorHint(c.name, c.err, c.lang); got != c.want {
			t.Errorf("%s %q:\n got %q\nwant %q", c.name, c.err, got, c.want)
		}
	}
}

// Every kind with a panel hint has its text; a missing key would print the key itself.
func TestHintKeysHaveTexts(t *testing.T) {
	for kind, key := range hintKeys {
		if i18n.T("en", key, "X") == key { // German: TestGermanCoversHints in i18n
			t.Errorf("%v: %s has no text", kind, key)
		}
	}
}

func TestFailedModuleShowsHint(t *testing.T) {
	o, _, _, _ := testOptions(t, "Dot", "Fail", "Missing", "Panic")
	out := runModules(t.Context(), o.composeOptions(), o.Now(), pageTiles(t, o))
	for i := 1; i < len(out); i++ {
		img := out[i].img
		inked, _ := inkOn(img)
		if out[i].err == nil || !inked {
			t.Errorf("module %d: err=%v, hint drawn=%v", i, out[i].err, inked)
		}
	}
}

// A tile Load could not use fails on its own: the rest of the page is still shown.
func TestBrokenTileDoesNotStopThePanel(t *testing.T) {
	s := loadSettings(t, `{"model":"epd_7_in_5_v2_colour","modules":[
		{"position":1,"name":"Dot","config":{"cell":[0,0,12,4],"padding_x":10,"padding_y":10}},
		{"position":2,"name":"Dot","config":{"cell":[0,4,12,4],"padding_x":10,"padding_y":10,"style":{"scale":3}}},
		{"position":3,"name":"Dot","config":{"cell":[0,2,12,4],"padding_x":10,"padding_y":10}}]}`)
	o, d, _, _ := testOptions(t)
	o.Settings = s
	res := mustCycle(t, o)
	if d.shows != 1 || len(res.ModuleErrors) != 2 {
		t.Fatalf("shows %d, module errors %q", d.shows, res.ModuleErrors)
	}
	if !strings.Contains(res.ModuleErrors[0], "style") || !strings.Contains(res.ModuleErrors[1], "overlaps") {
		t.Errorf("module errors %q", res.ModuleErrors)
	}
}

// Nothing placeable: the panel says so instead of going blank.
func TestNoPlaceableTileShowsHint(t *testing.T) {
	s := loadSettings(t, `{"model":"epd_7_in_5_v2_colour","modules":[
		{"position":1,"name":"Dot","config":{"cell":[0,0,99,4]}}]}`)
	o, _, _, _ := testOptions(t)
	o.Settings = s
	c, err := Compose(t.Context(), o.composeOptions(), o.Now())
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := inkOn(c.Canvas); !b {
		t.Error("blank page: want a hint")
	}
}

// A broken style is not applied to the error tile: its colours could paint the tile red.
func TestBrokenStyleIsNotApplied(t *testing.T) {
	s := loadSettings(t, `{"model":"epd_7_in_5_v2_colour","modules":[
		{"position":1,"name":"Dot","config":{"cell":[0,0,12,8],"padding_x":10,"padding_y":10,"style":{"font":"comic","colors":{"paper":"colour"}}}}]}`)
	o, _, _, _ := testOptions(t)
	o.Settings = s
	c, err := Compose(t.Context(), o.composeOptions(), o.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, colour := inkOn(c.Canvas); colour {
		t.Error("the broken style's colour paper was applied")
	}
}

// pageTiles resolves o's tiles on the test panel's page (480×760 below the info line).
func pageTiles(t *testing.T, o *Options) []tile {
	t.Helper()
	tiles, err := resolveTiles(o.Settings, 480, 760)
	if err != nil {
		t.Fatal(err)
	}
	return tiles
}

// In the stacked layout a tile whose settings are broken shows its hint too, as on a grid.
func TestStackedBrokenTileShowsHint(t *testing.T) {
	s := loadSettings(t, `{"model":"epd_7_in_5_v2_colour","modules":[
		{"position":1,"name":"Dot","config":{"size":[480,200],"padding_x":10,"padding_y":10,"style":{"scale":3}}}]}`)
	o, _, _, _ := testOptions(t)
	o.Settings = s
	out := runModules(t.Context(), o.composeOptions(), o.Now(), pageTiles(t, o))
	if out[0].err == nil {
		t.Fatal("want the style error")
	}
	if b, _ := inkOn(out[0].img); !b {
		t.Error("blank tile: want the hint")
	}
}

// The kinds runModules itself produces, from the real code path.
func TestRunModulesErrorKinds(t *testing.T) {
	o, _, _, _ := testOptions(t, "Widget", "Wait")
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond) // stands in for the 60 s module limit
	defer cancel()
	out := runModules(ctx, o.composeOptions(), o.Now(), pageTiles(t, o))
	if got := problem.Classify(out[0].err); got != problem.UnknownModule {
		t.Errorf("unknown module: %v (%v)", got, out[0].err)
	}
	if got := problem.Classify(out[1].err); got != problem.Timeout {
		t.Errorf("module limit: %v (%v)", got, out[1].err)
	}
}

// Padding larger than the tile leaves no inner area: the hint uses the whole section.
func TestStackedPaddingErrorShowsHint(t *testing.T) {
	o, _, _, _ := testOptions(t)
	o.Settings.Modules = []config.ModuleEntry{{Position: 1, Name: "Dot", Config: json.RawMessage(`{"size":[480,60],"padding_x":250,"padding_y":40}`)}}
	out := runModules(t.Context(), o.composeOptions(), o.Now(), pageTiles(t, o))
	if problem.Classify(out[0].err) != problem.Padding {
		t.Fatalf("err %v", out[0].err)
	}
	if b, _ := inkOn(out[0].img); !b {
		t.Error("blank section: want the padding hint")
	}
}
