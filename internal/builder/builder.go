// Package builder serves the visual dashboard editor: the page, the module catalog,
// settings load/save and live previews rendered by the same code as the panel.
package builder

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"inkycal/internal/app"
	"inkycal/internal/atomicfile"
	"inkycal/internal/config"
	"inkycal/internal/epd"
	"inkycal/internal/fetch"
	"inkycal/internal/layout"
	"inkycal/internal/modules"
	"inkycal/internal/timefmt"
)

//go:embed ui/*.html ui/*.css ui/*.js ui/*.svg
var uiFiles embed.FS

const maxSettings = 1 << 20

const previewTimeout = 20 * time.Second

const (
	lookupTimeout = 15 * time.Second // place search, calendar test: with all their retries
	freshFor      = 10 * time.Minute // live data in previews is at most this old
)

// newSettings is what an empty builder starts from.
const newSettings = `{
    "model": "epd_7_in_5_v2_colour",
    "update_interval": 60,
    "orientation": 0,
    "info_section": false,
    "image_hash": true,
    "grid": {"columns": 12, "rows": 16},
    "modules": []
}
`

type Config struct {
	SettingsPath string
	StateDir     string // the token, and the HTTP cache for previews
	Registry     map[string]modules.Factory
	Catalog      []modules.Meta
}

type Server struct {
	cfg      Config
	token    string
	saveMu   sync.Mutex
	renderMu sync.Mutex
	cached   *fetch.Client // FreshFor: previews while editing
	live     *fetch.Client // "refresh data"
}

func New(cfg Config) (*Server, error) {
	token, err := loadToken(filepath.Join(cfg.StateDir, "builder-token"))
	if err != nil {
		return nil, err
	}
	cache := filepath.Join(cfg.StateDir, "http")
	s := &Server{cfg: cfg, token: token, cached: fetch.New(cache), live: fetch.New(cache)}
	s.cached.FreshFor = freshFor
	s.cached.Prune(14 * 24 * time.Hour) // as the panel does after each update
	return s, nil
}

// catalogModules sends every module's fields as a list (JSON [] rather than null).
func catalogModules(ms []modules.Meta) []modules.Meta {
	out := make([]modules.Meta, len(ms))
	for i, m := range ms {
		if m.Fields == nil {
			m.Fields = []modules.Field{}
		}
		out[i] = m
	}
	return out
}

// formatExamples renders every date/time format option on a fixed day, so the builder can
// offer "Tue, 13 Oct" instead of "ddd, D MMM".
func (s *Server) formatExamples() map[string]map[string]string {
	at := time.Date(2026, 10, 13, 9, 30, 0, 0, time.UTC)
	out := map[string]map[string]string{"en": {}, "de": {}}
	for _, m := range s.cfg.Catalog {
		for _, f := range m.Fields {
			if f.Key != "date_format" && f.Key != "time_format" {
				continue
			}
			for _, o := range f.Options {
				if format, ok := o.(string); ok {
					for lang := range out {
						out[lang][format] = timefmt.Format(at, format, lang)
					}
				}
			}
		}
	}
	return out
}

// loadToken reuses the token of an earlier run, so the address printed at start stays
// the same; the first run creates it (owner-only, it guards settings with API keys).
func loadToken(path string) (string, error) {
	if data, err := os.ReadFile(path); err == nil {
		if tok := string(bytes.TrimSpace(data)); len(tok) == 32 {
			return tok, nil
		}
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(b)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	return tok, os.WriteFile(path, []byte(tok+"\n"), 0o600)
}

// Token must accompany every API request (header X-Inkycal-Token).
func (s *Server) Token() string { return s.token }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	ui, _ := fs.Sub(uiFiles, "ui")
	static := http.FileServerFS(ui)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self'")
		static.ServeHTTP(w, r)
	})
	mux.Handle("GET /api/catalog", handler(s.catalog))
	mux.Handle("GET /api/settings", handler(s.getSettings))
	mux.Handle("PUT /api/settings", handler(s.putSettings))
	mux.Handle("POST /api/preview", handler(s.preview))
	mux.Handle("GET /api/fonts", handler(s.listFonts))
	mux.Handle("PUT /api/fonts/{name}", handler(s.putFont))
	mux.Handle("GET /api/geocode", handler(s.geocode))
	mux.Handle("POST /api/test-calendar", handler(s.testCalendar))
	return s.auth(mux)
}

// auth guards /api/: a header (not a cookie), so other sites cannot send it for you.
func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := []byte(r.Header.Get("X-Inkycal-Token"))
		if strings.HasPrefix(r.URL.Path, "/api/") && subtle.ConstantTimeCompare(token, []byte(s.token)) != 1 {
			http.Error(w, "missing or wrong token: open the address the builder printed", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// handler answers an API request with the JSON it returns. An error is answered as plain
// text, which the page shows as it is.
type handler func(w http.ResponseWriter, r *http.Request) ([]byte, error)

func (h handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := h(w, r)
	if err != nil {
		status := http.StatusInternalServerError
		if ref, ok := errors.AsType[*refusal](err); ok {
			status = ref.status
		}
		http.Error(w, err.Error(), status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body) // it fails when the browser is gone: nobody left to tell
}

// refusal is an error answered with its own HTTP status; every other error is a 500.
type refusal struct {
	status int
	text   string
}

func (r *refusal) Error() string { return r.text }

func refuse(status int, text string) error { return &refusal{status, text} }

func toJSON(v any) ([]byte, error) {
	data, err := json.Marshal(v)
	return append(data, '\n'), err
}

// catalog sends what the page builds its forms from: displays, modules, templates, and
// the numbers the renderer works with.
func (s *Server) catalog(http.ResponseWriter, *http.Request) ([]byte, error) {
	list := epd.Panels()
	panels := make(map[string]epd.Panel, len(list))
	for _, p := range list {
		panels[p.Model] = p
	}
	return toJSON(map[string]any{
		"examples":     s.formatExamples(),
		"guides":       guides,
		"templates":    templates,
		"tile_padding": [2]int{tilePadX, tilePadY},
		"panels":       panels,
		"panel_list":   list,
		"modules":      catalogModules(s.cfg.Catalog),
		"grid":         layout.Default,
		"font_rule":    modules.AutoFont,
	})
}

func (s *Server) getSettings(w http.ResponseWriter, _ *http.Request) ([]byte, error) {
	data, err := os.ReadFile(s.cfg.SettingsPath)
	if errors.Is(err, os.ErrNotExist) {
		w.Header().Set("X-Inkycal-New", "1")
		return []byte(newSettings), nil
	}
	return data, err
}

// readSettings reads and validates a request body; the JSON is kept verbatim so keys
// this program does not know survive a save.
func (s *Server) readSettings(w http.ResponseWriter, r *http.Request) ([]byte, *config.Settings, error) {
	body, err := readBody(w, r, maxSettings, "settings larger than 1 MiB")
	if err != nil {
		return nil, nil, err
	}
	st, err := config.Parse(body, "settings")
	if err != nil {
		return nil, nil, refuse(http.StatusBadRequest, userMessage(err))
	}
	st.SetDir(filepath.Dir(s.cfg.SettingsPath)) // custom fonts are relative to settings.json
	if _, ok := epd.Find(st.Model); !ok {
		return nil, nil, refuse(http.StatusBadRequest, fmt.Sprintf("display model %q not supported", st.Model))
	}
	return body, st, nil
}

// readBody reads a request body of at most limit bytes; tooBig is the error beyond that.
func readBody(w http.ResponseWriter, r *http.Request, limit int64, tooBig string) ([]byte, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return nil, refuse(http.StatusRequestEntityTooLarge, tooBig)
	}
	if err != nil {
		return nil, refuse(http.StatusBadRequest, err.Error())
	}
	return body, nil
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	body, _, err := s.readSettings(w, r)
	if err != nil {
		return nil, err
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, body, "", "    "); err != nil {
		return nil, refuse(http.StatusBadRequest, err.Error())
	}
	pretty.WriteByte('\n')
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := saveFile(s.cfg.SettingsPath, pretty.Bytes()); err != nil {
		return nil, err
	}
	return toJSON(map[string]string{"saved": s.cfg.SettingsPath})
}

// saveFile replaces settings.json and keeps the previous one as .bak. It holds API keys:
// the file keeps its mode, a new one (and every backup) is owner-only. A link stays one:
// the file it points to is replaced, as that is what the panel reads.
func saveFile(path string, data []byte) error {
	mode := os.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	if old, err := os.ReadFile(path); err == nil {
		if err := atomicfile.Write(path+".bak", old, 0o600, false); err != nil {
			return err
		}
	}
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	return atomicfile.Write(path, data, mode, true)
}

// The colour layer as the panels show it (sampled from photos, not screen red).
var (
	colourRed    = color.RGBA{196, 22, 28, 255}
	colourYellow = color.RGBA{230, 190, 0, 255}
)

// userMessage is userError as one line for a plain-text error response.
func userMessage(err error) string {
	msg, hint := userError(err)
	if hint != "" {
		msg += " – " + hint
	}
	return msg
}

// userError is an error as the builder shows it: secrets in URLs hidden, plus advice.
func userError(err error) (msg, hint string) {
	return fetch.RedactText(err.Error()), explain(err)
}

type moduleError struct {
	Position int    `json:"position"` // 1-based index in settings order
	Name     string `json:"name"`
	Error    string `json:"error"`
	Hint     string `json:"hint,omitempty"` // what to do, in plain words
}

// preview draws the settings it is sent, without saving them.
func (s *Server) preview(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	_, st, err := s.readSettings(w, r)
	if err != nil {
		return nil, err
	}
	panel, _ := epd.Find(st.Model) // readSettings checked it
	client := s.cached
	if r.URL.Query().Get("refresh") == "1" {
		client = s.live
	}
	s.renderMu.Lock()
	defer s.renderMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), previewTimeout)
	defer cancel()
	start := time.Now()
	composed, err := app.Compose(ctx, app.ComposeOptions{
		Settings: st, PanelW: panel.W, PanelH: panel.H, Fetch: client, Loc: time.Local, Registry: s.cfg.Registry,
	}, start)
	if err != nil {
		return nil, refuse(http.StatusBadRequest, userMessage(err))
	}
	colour := colourRed
	if st.ColourInk == "yellow" {
		colour = colourYellow
	}
	var img bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&img, composed.Canvas.PreviewInks(panel.Inks, colour)); err != nil {
		return nil, err
	}
	errs := []moduleError{}
	for i, m := range composed.Modules {
		if m.Err != nil {
			msg, hint := userError(m.Err)
			errs = append(errs, moduleError{i + 1, st.Modules[i].Name, msg, hint})
		}
	}
	return toJSON(map[string]any{
		"image":   "data:image/png;base64," + base64.StdEncoding.EncodeToString(img.Bytes()),
		"width":   composed.Canvas.W,
		"height":  composed.Canvas.H,
		"errors":  errs,
		"took_ms": time.Since(start).Milliseconds(),
	})
}
