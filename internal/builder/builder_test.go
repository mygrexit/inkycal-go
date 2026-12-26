package builder

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"inkycal/internal/app"
	"inkycal/internal/config"
	"inkycal/internal/epd"
	"inkycal/internal/fetch"
	"inkycal/internal/layout"
	"inkycal/internal/modules"
	"inkycal/internal/problem"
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

func TestCatalog(t *testing.T) {
	s, _ := newTestServer(t, gridSettings)
	rec := do(t, s, "GET", "/api/catalog", "", true)
	var got struct {
		Panels      map[string]epd.Panel `json:"panels"`
		Modules     []modules.Meta       `json:"modules"`
		Grid        struct{ Columns, Rows int }
		TilePadding [2]int           `json:"tile_padding"`
		FontRule    modules.FontRule `json:"font_rule"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Panels["epd_12_in_48_colour_V2"].W != 1304 || len(got.Modules) != 2 || got.Grid.Columns != 12 {
		t.Errorf("catalog %+v", got)
	}
	// what tile.js makes new tiles with
	if got.TilePadding != [2]int{tilePadX, tilePadY} || got.FontRule != modules.AutoFont {
		t.Errorf("tile_padding %v font_rule %+v", got.TilePadding, got.FontRule)
	}
}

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
		{"PUT", "/api/settings", strings.Repeat(" ", maxBody+1), 413, plain, "settings larger than 1 MiB\n"},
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

func TestPreviewRendersPageAndReportsErrors(t *testing.T) {
	s, _ := newTestServer(t, gridSettings)
	rec := do(t, s, "POST", "/api/preview", gridSettings, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var got struct {
		Image         string `json:"image"`
		Width, Height int
		Errors        []struct {
			Position int    `json:"position"`
			Error    string `json:"error"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	b64, ok := strings.CutPrefix(got.Image, "data:image/png;base64,")
	if !ok {
		t.Fatalf("image %.40q", got.Image)
	}
	raw, _ := base64.StdEncoding.DecodeString(b64)
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	// 7.5" panel is 800×480: the page is portrait, 480 wide.
	if b := img.Bounds(); b.Dx() != 480 || b.Dy() != 800 || got.Width != 480 || got.Height != 800 {
		t.Errorf("image %v, reported %dx%d", b, got.Width, got.Height)
	}
	if r, g, _, _ := img.At(120, 400).RGBA(); r>>8 < 150 || g>>8 > 60 {
		t.Error("no red dot in the left module")
	}
	if len(got.Errors) != 1 || got.Errors[0].Position != 2 {
		t.Fatalf("errors %+v", got.Errors)
	}
	if strings.Contains(got.Errors[0].Error, "SECRET") {
		t.Errorf("secret leaked: %s", got.Errors[0].Error)
	}
	if rec := do(t, s, "POST", "/api/preview", `{"model": "nope", "modules": []}`, true); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown model: %d", rec.Code)
	}
	if _, err := io.ReadAll(rec.Body); err != nil {
		t.Fatal(err)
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

// A b/w panel prints the colour layer black: the preview must not show red there,
// and a yellow colour ink shows yellow.
func TestPreviewUsesThePanelsInks(t *testing.T) {
	s, _ := newTestServer(t, gridSettings)
	pixel := func(settings string) (r, g, b uint32) {
		rec := do(t, s, "POST", "/api/preview", settings, true)
		var got struct{ Image string }
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("%v: %s", err, rec.Body)
		}
		raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(got.Image, "data:image/png;base64,"))
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%v: %s", err, rec.Body)
		}
		r, g, b, _ = img.At(120, 400).RGBA()
		return r >> 8, g >> 8, b >> 8
	}
	if r, g, b := pixel(strings.Replace(gridSettings, "epd_7_in_5_v2_colour", "epd_7_in_5_v2", 1)); r != 0 || g != 0 || b != 0 {
		t.Errorf("b/w panel dot = %d,%d,%d, want black", r, g, b)
	}
	if r, g, _ := pixel(strings.Replace(gridSettings, `"keep": "me"`, `"colour_ink": "yellow"`, 1)); r < 200 || g < 150 {
		t.Errorf("yellow colour ink dot = %d,%d", r, g)
	}
	rec := do(t, s, "GET", "/api/catalog", "", true)
	if !strings.Contains(rec.Body.String(), `"epd_7_in_5_v2":{"model":"epd_7_in_5_v2","name":"Waveshare 7.5″ V2 · black, white","inches":7.5,"inks":"bw"`) {
		t.Errorf("catalog panels missing: %.300s", rec.Body.String())
	}
}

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

func TestCatalogFormatExamples(t *testing.T) {
	s, _ := newTestServer(t, gridSettings)
	s.cfg.Catalog = []modules.Meta{{Name: "Dot", Title: "Dot", Fields: []modules.Field{
		{Key: "date_format", Kind: modules.KindSelect, Options: []any{"D MMM", "ddd, D. MMM"}, Custom: true},
	}}}
	rec := do(t, s, "GET", "/api/catalog", "", true)
	var got struct {
		Examples map[string]map[string]string `json:"examples"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Examples["de"]["ddd, D. MMM"] != "Di, 13. Okt" || got.Examples["en"]["D MMM"] != "13 Oct" {
		t.Errorf("examples %v", got.Examples)
	}
}

func TestExplainErrors(t *testing.T) {
	for kind := problem.UnknownModule; kind.String() != "unknown"; kind++ {
		if explain(problem.Mark(kind, errors.New("x"))) == "" {
			t.Errorf("%v: no advice", kind)
		}
	}
	if got := explain(errors.New("weird")); got != "" {
		t.Errorf("unknown error got advice %q", got)
	}
	msg, hint := userError(fmt.Errorf("weather: %w", &fetch.StatusError{URL: "https://x/w?appid=SECRET", Code: 401}))
	if strings.Contains(msg, "SECRET") || !strings.Contains(hint, "key") {
		t.Errorf("userError: %q / %q", msg, hint)
	}
}

func TestGeocode(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		testkit.Reply(w, `{"results":[{"name":"Berlin","latitude":52.52,"longitude":13.41,"country":"Deutschland","country_code":"DE","admin1":"Berlin"},
			{"name":"Berlin","latitude":44.47,"longitude":-71.18,"country":"United States","country_code":"US","admin1":"New Hampshire"}]}`)
	}))
	defer srv.Close()
	old := geocodeURL
	geocodeURL = srv.URL
	defer func() { geocodeURL = old }()
	s, _ := newTestServer(t, gridSettings)
	rec := do(t, s, "GET", "/api/geocode?q=Berlin&lang=de", "", true)
	var places []struct {
		Name     string  `json:"name"`
		Label    string  `json:"label"`
		Location string  `json:"location"`
		Lat      float64 `json:"latitude"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &places); err != nil || len(places) != 2 {
		t.Fatalf("%v %s", err, rec.Body)
	}
	if places[0].Label != "Berlin, Berlin, Deutschland" || places[0].Location != "Berlin,DE" || places[0].Lat != 52.52 {
		t.Errorf("place %+v", places[0])
	}
	if !strings.Contains(gotQuery, "name=Berlin") || !strings.Contains(gotQuery, "language=de") {
		t.Errorf("query %s", gotQuery)
	}
	if rec := do(t, s, "GET", "/api/geocode?q=", "", true); rec.Code != http.StatusBadRequest {
		t.Errorf("empty query: %d", rec.Code)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A place search that gets no answer ends after lookupTimeout, retries included.
func TestGeocodeGivesUp(t *testing.T) {
	s, _ := newTestServer(t, gridSettings)
	s.cached.Attempts = 1
	s.cached.HTTP.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if at, ok := r.Context().Deadline(); !ok || time.Until(at) > lookupTimeout {
			t.Errorf("deadline in %v, want at most %v", time.Until(at), lookupTimeout)
		}
		return nil, context.DeadlineExceeded
	})
	if rec := do(t, s, "GET", "/api/geocode?q=Berlin", "", true); rec.Code != http.StatusBadGateway {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func TestCalendarTest(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:1\r\nDTSTART:" + time.Now().Add(48*time.Hour).UTC().Format("20060102T150405Z") +
		"\r\nDTEND:" + time.Now().Add(49*time.Hour).UTC().Format("20060102T150405Z") + "\r\nSUMMARY:Elternabend\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	down := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		switch r.URL.Path {
		case "/good.ics":
			testkit.Reply(w, ics)
		case "/login":
			testkit.Reply(w, "<html><body>Please sign in</body></html>")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s, _ := newTestServer(t, gridSettings)
	check := func(path string) (res struct {
		OK     bool `json:"ok"`
		Events int  `json:"events"`
		Next   []struct{ Date, Title string }
		Error  string `json:"error"`
		Hint   string `json:"hint"`
	}, body string) {
		rec := do(t, s, "POST", "/api/test-calendar", `{"url":"`+srv.URL+path+`"}`, true)
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("%v: %s", err, rec.Body)
		}
		return res, rec.Body.String()
	}
	if r, b := check("/good.ics?token=SECRET"); !r.OK || r.Events != 1 || len(r.Next) != 1 || r.Next[0].Title != "Elternabend" {
		t.Errorf("good: %s", b)
	}
	if r, b := check("/login?token=SECRET"); r.OK || !strings.Contains(r.Hint, "login page") || strings.Contains(b, "SECRET") {
		t.Errorf("login page: %s", b)
	}
	if r, b := check("/gone.ics"); r.OK || !strings.Contains(r.Hint, "not found") {
		t.Errorf("404: %s", b)
	}
	// it worked before, now the server is down: the cached copy must not count
	down = true
	s.live.Backoff = time.Millisecond
	if r, b := check("/good.ics?token=SECRET"); r.OK || !strings.Contains(r.Error, "503") {
		t.Errorf("server down: %s", b)
	}
	rec := do(t, s, "GET", "/api/catalog", "", true)
	if !strings.Contains(rec.Body.String(), `"guides"`) || !strings.Contains(rec.Body.String(), "Google") {
		t.Error("catalog has no calendar guides")
	}
}

// Every template is a valid grid that gives each module at least its minimum size on
// the common displays.
func TestTemplatesFit(t *testing.T) {
	metas := map[string]modules.Meta{}
	for _, m := range app.Catalog {
		metas[m.Name] = m
	}
	for _, tpl := range templates {
		for _, model := range []string{"epd_7_in_5_v2_colour", "epd_12_in_48_colour_V2"} {
			panel, _ := epd.Find(model)
			pageW, areaH := panel.H, panel.W
			var cells []layout.Cell
			for _, m := range tpl.Modules {
				meta, ok := metas[m.Name]
				if !ok {
					t.Fatalf("%s: unknown module %s", tpl.ID, m.Name)
				}
				r := layout.Default.Rect(m.Cell, pageW, areaH)
				if r.W-2*tilePadX < meta.MinW || r.H-2*tilePadY < meta.MinH {
					t.Errorf("%s on %s: %s gets %dx%d, needs %dx%d", tpl.ID, model, m.Name, r.W-2*tilePadX, r.H-2*tilePadY, meta.MinW, meta.MinH)
				}
				cells = append(cells, m.Cell)
			}
			if err := layout.Default.Validate(cells); err != nil {
				t.Errorf("%s: %v", tpl.ID, err)
			}
		}
	}
}

// Modules without settings (Greek, Jokes) send "fields": [], never null.
func TestCatalogFieldsAreLists(t *testing.T) {
	s, _ := newTestServer(t, gridSettings)
	s.cfg.Catalog = []modules.Meta{{Name: "Dot", Title: "Dot"}}
	if rec := do(t, s, "GET", "/api/catalog", "", true); strings.Contains(rec.Body.String(), `"fields":null`) {
		t.Errorf("%.200s", rec.Body)
	}
}

// The builder sizes text in JS with the rule the catalog sends; both sides check the
// same table, so a change on one side fails the other's tests.
func TestAutoFontFixture(t *testing.T) {
	data, err := os.ReadFile("ui/testdata/autofont.json")
	if err != nil {
		t.Fatal(err)
	}
	var fx struct {
		Rule  modules.FontRule `json:"rule"`
		Cases [][3]int         `json:"cases"`
	}
	if err := json.Unmarshal(data, &fx); err != nil {
		t.Fatal(err)
	}
	if fx.Rule != modules.AutoFont {
		t.Errorf("fixture rule %+v, Go has %+v: update ui/testdata/autofont.json (and autoFont in ui/grid.js if the formula changed)", fx.Rule, modules.AutoFont)
	}
	for _, c := range fx.Cases {
		if got := modules.AutoFontSize(c[0], c[1]); got != c[2] {
			t.Errorf("AutoFontSize(%d, %d) = %d, fixture says %d", c[0], c[1], got, c[2])
		}
	}
}
