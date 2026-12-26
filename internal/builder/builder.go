// Package builder serves the visual dashboard editor: the page, the module catalog,
// settings load/save and live previews rendered by the same code as the panel.
package builder

import (
	"embed"
	"io/fs"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"inkycal/internal/fetch"
	"inkycal/internal/modules"
	"inkycal/internal/render"
)

//go:embed ui/*.html ui/*.css ui/*.js ui/*.svg ui/tiles ui/templates
var uiFiles embed.FS

const (
	lookupTimeout = 15 * time.Second // place search, calendar test: with all their retries
	freshFor      = 10 * time.Minute // live data in previews is at most this old
)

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
	now      func() time.Time
}

func New(cfg Config) (*Server, error) {
	token, err := loadToken(filepath.Join(cfg.StateDir, "builder-token"))
	if err != nil {
		return nil, err
	}
	cache := filepath.Join(cfg.StateDir, "http")
	s := &Server{cfg: cfg, token: token, cached: fetch.New(cache), live: fetch.New(cache), now: time.Now}
	s.cached.FreshFor = freshFor
	s.cached.Prune(14 * 24 * time.Hour) // as the panel does after each update
	return s, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	ui, _ := fs.Sub(uiFiles, "ui")
	static := http.FileServerFS(ui)
	panelFonts := http.FileServerFS(render.Fonts()) // the page is set in the panel's own type
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self'")
		static.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /fonts/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=86400")
		panelFonts.ServeHTTP(w, r)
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
